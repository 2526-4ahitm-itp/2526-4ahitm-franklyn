use anyhow::anyhow;
use anyhow::{Context, Ok, bail};
use chrono::Utc;
use futures_util::stream::{Next, SplitSink};
use futures_util::{SinkExt, StreamExt};
use serde::{Deserialize, Serialize};
use tokio::net::TcpStream;
use tokio::select;
use tokio::sync::watch;
use tokio_tungstenite::tungstenite;
use tokio_tungstenite::tungstenite::Message;
use tokio_tungstenite::tungstenite::client::IntoClientRequest;
use tokio_tungstenite::tungstenite::protocol::frame::coding::CloseCode;
use tokio_tungstenite::{MaybeTlsStream, WebSocketStream};
use tracing::{debug, error, info, instrument, warn};
use uuid::Uuid;

use crate::api_version::{ApiVersion, CURRENT_API_VERSION, MIN_API_VERSION};
use crate::config::config;
use crate::recorder_v3::{JPegBase64, Recorder};

static WEBSOCKET_MAX_FRAME_SIZE: usize = 2usize.pow(16) - 1;

#[derive(Debug, thiserror::Error)]
pub enum WsError {
    #[error("rejected from server ({0:?}) because: {1}")]
    Rejected(RejectCode, String),

    #[error("tls failed: {0:#}")]
    Tls(
        #[source]
        #[from]
        native_tls::Error,
    ),

    #[error("can't connect to server")]
    Unavailable(#[source] anyhow::Error),

    #[error("disconnected from the server")]
    Disconnected(#[source] anyhow::Error),

    #[error("configuration error")]
    Config(#[source] anyhow::Error),

    #[error("internal websocket error")]
    Internal(#[source] anyhow::Error),
}

#[tracing::instrument(skip_all)]
pub(crate) async fn connect_to_server_async(
    recorder: Recorder,
    mut capture_rx: watch::Receiver<Option<JPegBase64>>,
    jwt: String,
    pin: u32,
) -> Result<(), WsError> {
    let protocol_prefix = if cfg!(not(debug_assertions)) {
        "wss://"
    } else {
        "ws://"
    };
    let uri_string = format!("{}{}/ws/sentinel", protocol_prefix, config().api_url);

    info!("connecting to \"{}\"", uri_string);

    let request = uri_string
        .into_client_request()
        .map_err(map_tungstenite_error)?;

    let (stream, _) = {
        #[cfg(debug_assertions)]
        {
            use tokio_tungstenite::connect_async_with_config;

            connect_async_with_config(request, None, false)
                .await
                .map_err(map_tungstenite_error)?
        }

        #[cfg(not(debug_assertions))]
        {
            use native_tls::TlsConnector;
            use tokio_tungstenite::{Connector, connect_async_tls_with_config};

            connect_async_tls_with_config(
                request,
                None,
                false,
                Some(Connector::NativeTls(TlsConnector::new()?)),
            )
            .await
            .map_err(map_tungstenite_error)?
        }
    };

    let (mut ws_write, mut ws_read) = stream.split();

    let mut frame_index: u32 = 1;

    let mut sentinel_id: Option<Uuid> = None;

    let register_message = SentinelMessage {
        timestamp: Utc::now().timestamp(),
        payload: SentinelPayload::Register {
            pin,
            auth: jwt,
            min_api_version: MIN_API_VERSION,
            api_version: CURRENT_API_VERSION,
        },
    };

    let payload = serde_json::to_string(&register_message).unwrap();

    ws_write
        .send(Message::Text(payload.into()))
        .await
        .map_err(map_tungstenite_error)?;

    let res: WsError = loop {
        select! {
            Result::Ok(_) = capture_rx.changed() => {
                // TODO: decide when to fail the entire ws
                let _ = handle_frame(
                    &mut capture_rx,
                    &mut ws_write,
                    &sentinel_id,
                    &mut frame_index,
                ).await;
            }

            response = ws_read.next() => {
                match response {
                    Some(Result::Ok(msg)) => {
                       match handle_message(msg, &mut sentinel_id, &mut ws_write).await {
                           Result::Ok(shutdown) => {
                               if shutdown {
                                   return Result::Ok(())
                               }
                           }
                           Result::Err(err) => match err {
                               HandleMessageError::Recoverable(error) => {
                                   warn!("handle message error: {error:#}")
                               },
                               HandleMessageError::Rejected(reject_code, reason) => {
                                   return Err(WsError::Rejected(reject_code, reason))
                               }
                               err => return Err(WsError::Disconnected(
                                   anyhow::Error::from(err).context("handle message error"))
                               ),
                           }
                       };
                    }

                    Some(Err(err)) => break map_stream_error(err),
                    None => break WsError::Disconnected(anyhow!("websocket stream ended"))
                };
            }
        };
    };

    if let Err(err) = recorder.stop().await {
        error!(
            { error = &*err as &dyn std::error::Error },
            "failed to stop recorder"
        )
    }

    Err(res)
}

fn map_tungstenite_error(e: tungstenite::Error) -> WsError {
    match e {
        tungstenite::Error::Http(ref err) if err.status().is_server_error() => {
            WsError::Unavailable(e.into())
        }
        tungstenite::Error::Io(error) => WsError::Unavailable(error.into()),
        tungstenite::Error::Protocol(_)
        | tungstenite::Error::HttpFormat(_)
        | tungstenite::Error::Url(_)
        | tungstenite::Error::Http(_)
        | tungstenite::Error::Tls(_) => WsError::Config(e.into()),
        err => WsError::Internal(err.into()),
    }
}

fn map_stream_error(e: tungstenite::Error) -> WsError {
    match e {
        tungstenite::Error::Io(_)
        | tungstenite::Error::ConnectionClosed
        | tungstenite::Error::Protocol(_) => WsError::Disconnected(e.into()),
        _ => WsError::Internal(e.into()),
    }
}

#[derive(Debug, thiserror::Error)]
enum HandleMessageError {
    #[error("recoverable handle message error: {0:#}")]
    Recoverable(
        #[source]
        #[from]
        anyhow::Error,
    ),
    #[error("server rejected ({0:?}) because: {1}")]
    Rejected(RejectCode, String),

    #[error("server closed the connection {0:?}")]
    Close(Option<CloseCode>),
}

/// Handles a WebSocket Message from the server.
/// Returns Ok(true) when the connection is closed normally
#[instrument]
async fn handle_message(
    msg: Message,
    sentinel_id: &mut Option<Uuid>,
    ws_write: &mut SplitSink<WebSocketStream<MaybeTlsStream<TcpStream>>, Message>,
) -> Result<bool, HandleMessageError> {
    match msg {
        Message::Text(msg) => {
            let payload = serde_json::from_str::<ServerMessage>(msg.as_str())
                .context("failed to deserialize servers json message")?;
            debug!(
                "websocket message received at {}: {:?}",
                payload.timestamp, payload.payload
            );

            match payload.payload {
                ServerPayload::RegistrationReject { code, reason } => {
                    Err(HandleMessageError::Rejected(code, reason))
                }
                ServerPayload::RegistrationAck {
                    sentinel_id: id,
                    api_version,
                } => {
                    info!("server agreed on api version {api_version}");
                    info!("received sentinel_id, now sending as {}", id.braced());
                    *sentinel_id = Some(id);
                    Result::Ok(false)
                }
                ServerPayload::Resolution { max_side_px: _ } => Result::Ok(false),
            }
        }
        Message::Close(close_frame) => {
            if let Some(cf) = &close_frame
                && cf.code == CloseCode::Normal
            {
                Result::Ok(true)
            } else if let Some(cf) = &close_frame {
                Result::Err(HandleMessageError::Close(Some(cf.code)))
            } else {
                Result::Err(HandleMessageError::Close(None))
            }
        }
        Message::Ping(bytes) => {
            debug!("ping received. sending {:?}", Message::Pong(bytes.clone()));
            ws_write
                .send(Message::Pong(bytes))
                .await
                .context("failed to send pong")?;
            Result::Ok(false)
        }
        msg => {
            debug!("unhandled websocket message: {:?}", msg);
            Result::Ok(false)
        }
    }
}

#[derive(Debug, thiserror::Error)]
enum HandleFrameError {
    #[error("message could not be serialized")]
    SerializeError(#[source] anyhow::Error),

    #[error("failed to send frame message")]
    SendMessage(#[source] tungstenite::Error),
}

#[instrument(skip(capture_rx))]
async fn handle_frame(
    capture_rx: &mut watch::Receiver<Option<JPegBase64>>,
    ws_write: &mut SplitSink<WebSocketStream<MaybeTlsStream<TcpStream>>, Message>,
    sentinel_id: &Option<Uuid>,
    frame_index: &mut u32,
) -> Result<(), WsError> {
    if let Some(sentinel_id) = &sentinel_id {
        let frame = capture_rx.borrow_and_update().clone();

        if let Some(jpeg) = frame {
            let frame_message = SentinelMessage {
                timestamp: Utc::now().timestamp(),
                payload: SentinelPayload::Frame {
                    frames: vec![Frame {
                        frame_id: Uuid::new_v4(),
                        sentinel_id: *sentinel_id,
                        index: *frame_index as i64,
                        data: jpeg.data,
                    }],
                },
            };

            let frame_payload = serde_json::to_string(&frame_message)
                .context("failed to serialized frame message")
                .map_err(WsError::Internal)?;

            ws_write
                .send(Message::Text(frame_payload.into()))
                .await
                .map_err(map_stream_error)?;

            *frame_index += 1;
        };
    }
    Result::Ok(())
}

async fn send_large_string(
    ws_write: &mut SplitSink<WebSocketStream<MaybeTlsStream<TcpStream>>, Message>,
    data: String,
) -> Result<(), tungstenite::Error> {
    use tungstenite::Message;
    use tungstenite::protocol::frame::{Frame, coding::Data as OpData, coding::OpCode};

    let bytes = data.into_bytes();
    let chunks: Vec<&[u8]> = bytes.chunks(WEBSOCKET_MAX_FRAME_SIZE).collect();
    let total = chunks.len();
    debug!("sending large websocket message as multiple: {}", total);
    for (i, chunk) in chunks.iter().enumerate() {
        let is_first = i == 0;
        let is_last = i == total - 1;
        let opcode = if is_first {
            OpCode::Data(OpData::Text) // first frame: Text opcode
        } else {
            OpCode::Data(OpData::Continue) // subsequent frames: Continue opcode
        };
        let frame = Frame::message(chunk.to_vec(), opcode, is_last);
        ws_write.send(Message::Frame(frame)).await?;
    }
    Result::Ok(())
}

#[derive(Serialize, Deserialize, Debug)]
pub struct SentinelMessage {
    #[serde(flatten)]
    pub payload: SentinelPayload,
    pub timestamp: i64,
}

#[derive(Serialize, Deserialize, Debug)]
pub struct ServerMessage {
    #[serde(flatten)]
    pub payload: ServerPayload,
    pub timestamp: i64,
}

#[derive(Serialize, Deserialize, Debug)]
#[serde(tag = "type", content = "payload")]
pub enum SentinelPayload {
    #[serde(rename = "sentinel.register")]
    #[serde(rename_all = "camelCase")]
    Register {
        pin: u32,
        auth: String,
        min_api_version: ApiVersion,
        api_version: ApiVersion,
    },

    #[serde(rename = "sentinel.frame")]
    Frame { frames: Vec<Frame> },
}

#[derive(Serialize, Deserialize, Debug)]
#[serde(tag = "type", content = "payload")]
pub enum ServerPayload {
    #[serde(rename = "server.registration.ack")]
    #[serde(rename_all = "camelCase")]
    RegistrationAck {
        sentinel_id: Uuid,
        #[serde(default)]
        api_version: ApiVersion,
    },

    #[serde(rename = "server.registration.reject")]
    RegistrationReject {
        #[serde(default)]
        code: RejectCode,
        reason: String,
    },

    #[serde(rename = "server.set-resolution")]
    #[serde(rename_all = "camelCase")]
    Resolution { max_side_px: u32 },
}

#[derive(Serialize, Deserialize, Debug, Default, Clone, Copy, PartialEq, Eq)]
#[serde(rename_all = "SCREAMING_SNAKE_CASE")]
pub enum RejectCode {
    InvalidPayload,
    IncompatibleApiVersion,
    AuthInvalid,
    InsufficientPermissions,
    PinOutOfRange,
    ExamNotFound,

    #[default]
    #[serde(other)]
    Unknown,
}

#[derive(Serialize, Deserialize, Debug)]
#[serde(rename_all = "camelCase")]
pub struct Frame {
    /// UUID of the sentinel that the Frame belongs to
    pub sentinel_id: Uuid,
    /// UUID of the frame itself
    pub frame_id: Uuid,
    /// Index of the frame in the order it was created relative to other frames
    pub index: i64,
    /// Base64 encoded data of the image
    pub data: String,
}
