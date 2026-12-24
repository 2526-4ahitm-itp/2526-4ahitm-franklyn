use anyhow::{Context, Result, anyhow};
use clap::{ArgAction, ArgGroup, Parser, Subcommand};
use tokio::select;
use tokio_util::sync::CancellationToken;
use tracing::{debug, error, info, warn};

use crate::{
    error::UserError,
    oidc::OidcError,
    recorder_v3::{JPegBase64, Recorder as RecorderV3, source::Source},
    ws::WsError,
};

pub static VERSION: &str = env!("FRANKLYN_VERSION");

pub mod api_version;
pub mod config;
pub mod error;
pub mod oidc;
pub mod proto;
#[cfg(not(debug_assertions))]
pub mod telemetry;
pub mod ws;

mod recorder_v3;

#[derive(Parser, Debug, Clone)]
#[command(about, long_about = None, arg_required_else_help = true)]
#[command(group = ArgGroup::new("exit_flags_group").args(&["licenses", "licenses_full", "version"]))]
pub struct Args {
    /// Shows list of per-project licenses
    #[arg(long)]
    pub licenses: bool,

    /// Shows all projects with their licenses in a pager
    #[arg(long)]
    pub licenses_full: bool,

    /// Print version
    #[arg(long, short = 'V')]
    pub version: bool,

    /// Print out changelog or open pager
    #[arg(long)]
    pub changelog: bool,

    /// Run with extra logging
    #[arg(long, short, action = ArgAction::Count, global = true)]
    pub verbose: u8,

    /// command action
    #[command(subcommand)]
    pub command: Option<Command>,
}

#[derive(Clone, Debug, Subcommand)]
pub enum Command {
    /// Read and edit configuration
    Config {
        #[command(subcommand)]
        action: ConfigAction,
    },
    /// Join an exam
    Join { pin: u32 },
}

#[derive(Clone, Debug, Subcommand)]
pub enum ConfigAction {
    /// get a configuration value
    Get { key: String },

    /// set a configuration value
    Set { key: String, value: String },

    /// remove a configuration key from the configuration file and reset it to
    /// default
    Unset { key: String },

    /// list all configuration
    List,

    /// show the path of the configuration file
    Path,

    /// opens and editor with the configuration file
    Edit,
}

#[tracing::instrument(skip_all)]
pub async fn run(pin: u32) -> Result<(), UserError> {
    let token =
        oidc::authenticate(Some(std::time::Duration::from_mins(1))).map_err(map_oidc_error)?;

    info!("token acquired: {}...", &token.access_token.as_str()[..20]);

    let source = Source::make()
        .await
        .map_err(|e| UserError::default())?;

    let (recorder, capture_rx, mut errors_rx) = RecorderV3::build::<JPegBase64>(source)
        .context("failed to acquire recorder")
        .map_err(|x| UserError::default())?;

    let cancel_token = CancellationToken::new();

    let ws_cancel_token = cancel_token.clone();

    let mut ws_task = tokio::spawn(async move {
        select! {
            _ = ws_cancel_token.cancelled() => {
                debug!("cancelled, dropping websocket!");
                Err( WsError::Disconnected(anyhow!("ws cancel token was cancelled")) )
            },
            res = ws::connect_to_server_async(recorder, capture_rx, token.access_token, pin) => res,
        }
    });

    let recorder_result: Result<(), UserError> = loop {
        select! {
            joined = &mut ws_task => {
                return match joined {
                    Result::Ok(Ok(())) => Ok(()),
                    Result::Ok(Err(err)) => Err(map_ws_error(err, pin)),
                    Err(join_err) => {
                        error!(error = &join_err as &dyn std::error::Error, "joining the ws task failed");
                        Err( UserError::internal("internal-ws-task-join").with_err(join_err))
                    },
                }
            }

            Some(error) = errors_rx.recv() => match error {
                recorder_v3::RecorderError::NoFrames(seconds) if seconds < 60 => {
                    warn!(seconds, "now new frames comin");
                }
                recorder_v3::RecorderError::NoFrames(seconds) => {
                    error!(seconds, "recorder got no frames for more than 60 seconds");
                    break Err(UserError::new(
                        "recorder-no-frames",
                        "Recorder failed to deliver frames for more than 60 seconds!",
                        format!(
                            "The recorder failed because the operating system did not\n\
                            deliver any frames for at least {seconds} seconds.\n\n\
                            Restart Franklyn! If this issue persists, please inform your system administrator"
                        )
                    ))
                },
                recorder_v3::RecorderError::BusEndOfStream => break Err(UserError::new(
                    "recorder-bus-end-of-stream",
                    "Recording failed",
                    "Try to restart franklyn!".to_string()
                )),
                recorder_v3::RecorderError::BusError(err) => {
                    error!(error = %err, "recorder failed because of bus error");
                    break Err(UserError::internal("internal-bus-error").with_err(anyhow!(err)));
                },
            },
        }
    };

    cancel_token.cancel();
    let _ = ws_task.await;

    recorder_result
}

fn map_ws_error(e: WsError, pin: u32) -> UserError {
    error!(error = &e as &dyn std::error::Error, "ws error");
    match e {
        WsError::Unavailable(error) => UserError::new(
            "ws-unavailable",
            "Franklyn Server is not available",
            "Try to start franklyn again and check your internet. \n\
            If this issue persits, contact your teacher or your system administrator!"
                .to_string(),
        )
        .with_err(error),
        WsError::Disconnected(error) => UserError::new(
            "ws-disconnected",
            "Franklyn suddenly disconnected from the server!",
            "Try to start franklyn again and check your internet. \n\
            If this issue persits, contact your teacher or your system administrator!"
                .to_string(),
        )
        .with_err(error),
        WsError::Config(error) => UserError::new(
            "ws-config",
            "Misconfigured Server!",
            format!(
                "Franklyn is misconfigured!\n\
            Try to fix the configuration server by running `franklyn config edit`"
            ),
        )
        .with_err(error),
        WsError::Internal(error) => UserError::internal("internal-ws-internal").with_err(error),
        WsError::Rejected(ws::RejectCode::PinOutOfRange, reason) => UserError::new(
            "ws-rejected-pin-out-of-range",
            "Entered wrong pin!",
            "Check that you have entered the correct pin provided by your teacher!".to_string(),
        )
        .with_err(anyhow!("server message: {reason}")),
        WsError::Rejected(ws::RejectCode::IncompatibleApiVersion, reason) => UserError::new(
            "ws-rejected-incompatible-api-version",
            "Your Franklyn is too old!",
            format!(
                "Your current version is {VERSION}\n\
            Try to update your franklny version by downloading the new one at\n\n\
            https://franklyn.htl-leonding.ac.at/en/guide/students/installation/"
            ),
        )
        .with_err(anyhow!("server message: {reason}")),
        WsError::Rejected(ws::RejectCode::InsufficientPermissions, reason) => UserError::new_short(
            "ws-rejected-insifficient-permissions",
            "You do not have enough permissions to join this exam!",
        )
        .with_err(anyhow!("server message: {reason}")),
        WsError::Rejected(ws::RejectCode::ExamNotFound, reason) => UserError::new(
            "ws-rejected-exam-not-found",
            "Exam not found!",
            format!(
                "An Exam with pin {pin} does not exist!\n\
            Check that you have entered the pin your teacher provided to you."
            ),
        )
        .with_err(anyhow!("server message: {reason}")),
        WsError::Rejected(ws::RejectCode::AuthInvalid, reason) => UserError::new(
            "ws-rejected-auth-invalid",
            "Failed to login!",
            "Try to start franklyn again and login again!".to_string(),
        )
        .with_err(anyhow!("server message: {reason}")),
        err => UserError::internal("internal-ws-error").with_err(err),
    }
}

fn map_oidc_error(e: OidcError) -> UserError {
    match e {
        oidc::OidcError::Timeout => UserError::new(
            "oidc-timeout",
            "Login timed out",
            "Login in the browser timed out.\
                    Try again by starting franklyn again and logging \
                    in in the freshly opened browser tab."
                .to_string(),
        ),
        oidc::OidcError::StateMismatch => UserError::new(
            "oidc-state-mismatch",
            "Try to log in again",
            // TODO: add a todo here
            "Try loggin in again.\nIf it fails again".to_string(),
        ),
        oidc::OidcError::Unavailable(error) => UserError::new(
            "oidc-unavailable",
            "Authentication Server unavailable",
            format!(
                "Maybe WiFi or Ethernet is disabled or you Teacher disabled the internet.\n\
                If enabling WiFi doesn't work contact your system administrator\n\n\
                Failed to connect to: {}",
                config::config().oidc_url.to_string(),
            ),
        )
        .with_err(error),
        oidc::OidcError::Config(error) => UserError::new(
            "oidc-configuration-error",
            "Configuration Error",
            format!(
                "Franklyn is misconfigured.\n\
                Please compare your configuration with others by running `franklyn config list`\n\
                on properly configured and working Franklyns.\n\
                Then editing the configuration on this machine with `franklyn config edit`\n\n\
                Currnet configuration:\n\n{}",
                config::config().to_kv_string().unwrap_or(format!(
                    "[failed to serialized app config, check your app configuration at {}\
                        for malformed configuration]",
                    config::config_path()
                        .to_str()
                        .unwrap_or("(failed to read config path)")
                ))
            ),
        )
        .with_err(error),
        oidc::OidcError::Internal(error) => UserError::internal("internal-oidc").with_err(error),
    }
}
