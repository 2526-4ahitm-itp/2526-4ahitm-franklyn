use anyhow::anyhow;
use anyhow::{Context, Ok, bail};
use base64::{Engine as _, engine::general_purpose::STANDARD};
use futures_util::stream::SplitSink;
use futures_util::{SinkExt, StreamExt};
use prost::Message as _;
use tokio::net::TcpStream;
use tokio::select;
use tokio::sync::watch;
use tokio_tungstenite::tungstenite::Message;
use tokio_tungstenite::tungstenite::client::IntoClientRequest;
use tokio_tungstenite::tungstenite::protocol::CloseFrame;
use tokio_tungstenite::{MaybeTlsStream, WebSocketStream};
use tracing::{debug, error, info, instrument, warn};

use crate::config::CONFIG;
use crate::proto::franklyn::common::v1::Uuid;
use crate::proto::franklyn::ws::v1::{
    Register, SentinelToServer, ServerToSentinel, Thumbnail, sentinel_to_server, server_to_sentinel,
};
use crate::recorder_v3::{JPegBase64, Recorder};

type WsWrite = SplitSink<WebSocketStream<MaybeTlsStream<TcpStream>>, Message>;

#[tracing::instrument(skip_all)]
pub(crate) async fn connect_to_server_async(
    recorder: Recorder,
    mut capture_rx: watch::Receiver<Option<JPegBase64>>,
    jwt: String,
    pin: u32,
) -> anyhow::Result<()> {
    let protocol_prefix = if cfg!(not(debug_assertions)) {
        "wss://"
    } else {
        "ws://"
    };
    let uri_string = format!("{}{}/ws/sentinel", protocol_prefix, CONFIG.api_url);

    info!("connecting to \"{}\"", uri_string);

    let request = uri_string.into_client_request()?;

    let (stream, _) = {
        #[cfg(debug_assertions)]
        {
            use tokio_tungstenite::connect_async_with_config;

            connect_async_with_config(request, None, false)
                .await
                .context("websocket connection failed")?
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
            .context("websocket connection failed (tls)")?
        }
    };

    let (mut ws_write, mut ws_read) = stream.split();

    let mut frame_index: i32 = 1;

    // session id assigned by the server on RegisterApproveSentinel
    let mut session_id: Option<Uuid> = None;

    let register_message = SentinelToServer {
        payload_oneof: Some(sentinel_to_server::PayloadOneof::Register(Register {
            jwt,
            pin: i32::try_from(pin).context("pin does not fit into i32")?,
        })),
    };

    ws_write
        .send(Message::Binary(register_message.encode_to_vec().into()))
        .await?;

    let res: anyhow::Result<()> = loop {
        select! {
            Result::Ok(_) = capture_rx.changed() => {
                if let Err(err) = handle_frame(
                    &mut capture_rx,
                    &mut ws_write,
                    &session_id,
                    &mut frame_index,
                ).await.context("frame handling failed") {
                    break Err(err);
                }
            }

            response = ws_read.next() => {
                match response {
                    Some(Result::Ok(msg)) => {
                       match handle_message(msg, &mut session_id, &mut ws_write).await {
                           Result::Ok(_) => {}
                           Result::Err(err) => break Err(err)
                       }
                    }

                    Some(Err(err)) => break Err(err.into()),
                    None => break Err(anyhow!("websocket stream ended"))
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

    res
}

/// Handles a WebSocket Message from the server, storing the session id once
/// the server approves the registration
#[instrument(skip(ws_write))]
async fn handle_message(
    msg: Message,
    session_id: &mut Option<Uuid>,
    ws_write: &mut WsWrite,
) -> anyhow::Result<()> {
    match msg {
        Message::Binary(bytes) => {
            let payload = ServerToSentinel::decode(bytes)?;
            debug!("websocket message received: {:?}", payload);

            match payload.payload_oneof {
                Some(server_to_sentinel::PayloadOneof::Error(err)) => {
                    error!(code = err.code, "server sent error: {}", err.message);
                    Ok(())
                }
                Some(server_to_sentinel::PayloadOneof::RegisterApproveSentinel(approve)) => {
                    let id = approve
                        .session
                        .and_then(|session| session.id)
                        .context("registration approved without a session id")?;
                    info!("received session id, now sending as {}", id.id);
                    *session_id = Some(id);
                    Ok(())
                }
                None => {
                    warn!("server message without payload");
                    Ok(())
                }
            }
        }
        Message::Close(close_data) => {
            bail!("websocket closed: {}", describe_close(close_data.as_ref()))
        }
        Message::Ping(bytes) => {
            debug!("ping received. sending {:?}", Message::Pong(bytes.clone()));
            ws_write.send(Message::Pong(bytes)).await?;
            Ok(())
        }
        msg => {
            debug!("unhandled websocket message: {:?}", msg);
            Ok(())
        }
    }
}

/// Maps the server's register close codes to a readable reason
fn describe_close(close_data: Option<&CloseFrame>) -> String {
    let Some(frame) = close_data else {
        return "no close frame".to_string();
    };

    let meaning = match u16::from(frame.code) {
        1008 => "policy violation (first message was not a register)",
        4400 => "bad request",
        4401 => "unauthenticated",
        4403 => "unauthorized",
        4404 => "exam not found",
        4409 => "conflict (exam not open or session already has a connected sentinel)",
        4500 => "internal server error",
        _ => "unknown",
    };

    format!("{} {} ({})", u16::from(frame.code), meaning, frame.reason)
}

#[instrument(skip(capture_rx, ws_write))]
async fn handle_frame(
    capture_rx: &mut watch::Receiver<Option<JPegBase64>>,
    ws_write: &mut WsWrite,
    session_id: &Option<Uuid>,
    frame_index: &mut i32,
) -> anyhow::Result<()> {
    if let Some(session_id) = &session_id {
        let frame = capture_rx.borrow_and_update().clone();

        if let Some(jpeg) = frame {
            let data = STANDARD
                .decode(jpeg.data)
                .context("failed to decode jpeg base64")?;

            let frame_message = SentinelToServer {
                payload_oneof: Some(sentinel_to_server::PayloadOneof::Thumbnail(Thumbnail {
                    session_id: Some(session_id.clone()),
                    index: *frame_index,
                    create_at: Some(std::time::SystemTime::now().into()),
                    data: data.into(),
                })),
            };

            ws_write
                .send(Message::Binary(frame_message.encode_to_vec().into()))
                .await?;

            *frame_index += 1;
        };
    }
    Ok(())
}
