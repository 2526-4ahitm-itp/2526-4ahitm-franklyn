use anyhow::{Context, Result, anyhow};
use clap::{ArgAction, ArgGroup, Parser, Subcommand};
use tokio::select;
use tokio_util::sync::CancellationToken;
use tracing::{error, info, warn};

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
        .context("failed to make source")
        .map_err(|e| UserError::default())?;

    let (recorder, capture_rx, mut errors_rx) = RecorderV3::build::<JPegBase64>(source)
        .context("failed to acquire recorder")
        .map_err(|x| UserError::default())?;

    let cancel_token = CancellationToken::new();

    let ws_cancel_token = cancel_token.clone();

    let mut ws_task = tokio::spawn(async move {
        select! {
            _ = ws_cancel_token.cancelled() => {
                info!("cancelled, dropping websocket!");
                Err( WsError::CatchAll )
            },
            res = ws::connect_to_server_async(recorder, capture_rx, token.access_token, pin) => res,
        }
    });

    let recorder_err: Result<(), UserError> = loop {
        select! {
            joined = &mut ws_task => {
                return match joined {
                    Result::Ok(Ok(())) => Ok(()),
                    Result::Ok(Err(err)) => match err {
                        WsError::CatchAll => Err(UserError::new("asd", "kjahdflksf", "hfds".to_string())),
                    },
                    Err(join_err) => Err( UserError::new("asd", "asd", "asdsads".to_string())),
                };
            }

            Some(error) = errors_rx.recv() => match error {
                recorder_v3::RecorderError::NoFrames(seconds) if seconds < 60 => {
                    warn!("No frames coming: {}s", seconds);
                }
                fatal => break Err(UserError::new("asd", "asd", "asd".to_string())),
            },
        }
    };

    cancel_token.cancel();
    let _ = ws_task.await;

    recorder_err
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
            "Authentication Server unavailabel",
            "Maybe WiFi or Ethernet is disabled or you Teacher disabled\n\
                the internet."
                .to_string(),
        ),
        oidc::OidcError::Config(error) => UserError::new(
            "oidc-configuration-error",
            "Configuration Error",
            format!(
                "Make sure your configuration is correct:\n{}",
                config::config().to_kv_string().unwrap_or(format!(
                    "[failed to serialized app config, check your app configuration at {}\
                        for malformed configuration]",
                    config::config_path()
                        .to_str()
                        .unwrap_or("(failed to read config path)")
                ))
            ),
        ),
        oidc::OidcError::Internal(error) => UserError::internal().with_err(error),
    }
}
