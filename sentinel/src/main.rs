use std::env;
use std::fs;
use std::io::IsTerminal as _;
use std::path::PathBuf;

use chrono::Local;
use clap::Parser;
use franklyn_sentinel::Args;
use franklyn_sentinel::VERSION;
use franklyn_sentinel::config;
use franklyn_sentinel::config::AppConfig;
use franklyn_sentinel::config::CONFIG;
use franklyn_sentinel::config::ConfigError;
use franklyn_sentinel::config::config_path;
use franklyn_sentinel::config::system_config_path;
use franklyn_sentinel::error::UserError;
#[cfg(not(debug_assertions))]
use franklyn_sentinel::telemetry;
#[cfg(not(target_os = "windows"))]
use pager::Pager;
#[cfg(not(debug_assertions))]
use sentry::integrations::tracing::EventFilter;
use std::process::ExitCode;
use tracing::Level;
use tracing::error;
use tracing::info;
use tracing_appender::rolling::{RollingFileAppender, Rotation};
use tracing_subscriber::filter::Targets;
use tracing_subscriber::layer::SubscriberExt;
use tracing_subscriber::util::SubscriberInitExt;

const PROJECT_LICENSE: &str = include_str!(concat!(env!("OUT_DIR"), "/PROJECT_LICENSE.txt"));
const THIRDPARTY_SHORT: &str = include_str!(concat!(env!("OUT_DIR"), "/THIRDPARTY_SHORT.txt"));
const THIRDPARTY_FULL: &str = include_str!(concat!(env!("OUT_DIR"), "/THIRDPARTY_FULL.txt"));

const CHANGELOG: &str = include_str!(concat!(env!("OUT_DIR"), "/changelog.yaml"));

#[tokio::main]
async fn main() -> ExitCode {
    let args = Args::parse();

    if args.licenses {
        print_licenses();
        return ExitCode::SUCCESS;
    }

    if args.licenses_full {
        print_licenses_full();
        return ExitCode::SUCCESS;
    }

    if args.version {
        println!("Franklyn Sentinel v{VERSION}");
        return ExitCode::SUCCESS;
    };

    if args.changelog {
        print_changelog();
        return ExitCode::SUCCESS;
    }

    if let Some(franklyn_sentinel::Command::Config { action }) = &args.command {
        config::run(action);
        return ExitCode::SUCCESS;
    }

    match AppConfig::load() {
        Ok(cfg) => {
            if let Err(_) = CONFIG.set(cfg) {
                unreachable!("set global configuration once lock")
            }
        }
        Err(load_error) => {
            return report_error(match load_error {
                config::ConfigError::User(error) => UserError::new(
                    "config-load-user",
                    "Failed to load configuration!",
                    format!(
                        "Your Franklyn user configuration may be corrupted!\n\
                        Fix your configuration at:\n{}",
                        config_path()
                            .to_str()
                            .unwrap_or("[failed to display user config path]")
                    ),
                )
                .with_err(error),
                config::ConfigError::System(error) => UserError::new(
                    "config-load-system",
                    "Failed to load configuration!",
                    format!(
                        "Your franklyn system configuration may be corrupted!\n\
                        Contact your system administrator."
                    ),
                )
                .with_err(error),
                config::ConfigError::Deserialize(err) => UserError::new(
                    "config-deserialize",
                    "Configuration is invalid",
                    format!(
                        "Either your system configuration or user configuration is invalid.\n\
                        Try to fix them until franklyn starts again.\n\n\
                        user configuration: {}\n\
                        system configuration: {}",
                        config_path().to_string_lossy(),
                        system_config_path().to_string_lossy(),
                    ),
                )
                .with_err(err),
                config::ConfigError::Internal(error) => {
                    UserError::internal("config-internal").with_err(error)
                }
            });
        }
    };

    #[cfg(not(debug_assertions))]
    let _sentry = config::config()
        .telemetry
        .unwrap_or(true)
        .then(telemetry::init);

    let filter = match args.verbose {
        0 => Targets::new().with_target("franklyn_sentinel", Level::INFO),
        1 => Targets::new().with_target("franklyn_sentinel", Level::DEBUG),
        2 => Targets::new()
            .with_target("franklyn_sentinel", Level::TRACE)
            .with_default(Level::INFO),
        _ => Targets::new().with_default(Level::TRACE),
    };

    let filter = std::env::var("RUST_LOG")
        .ok()
        .and_then(|spec| spec.parse::<Targets>().ok())
        .unwrap_or(filter);

    let log_dir = get_log_dir();
    fs::create_dir_all(&log_dir).ok();

    let timestamp = Local::now().format("%Y%m%d_%H%M%S");
    let file_appender = RollingFileAppender::new(
        Rotation::HOURLY,
        &log_dir,
        format!("sentinel_{}.log", timestamp),
    );
    let (non_blocking, _guard) = tracing_appender::non_blocking(file_appender);

    let file_layer = tracing_subscriber::fmt::layer()
        .compact()
        .with_file(true)
        .with_line_number(true)
        .with_thread_ids(true)
        .with_target(false)
        .with_writer(non_blocking);

    let stdout_layer = tracing_subscriber::fmt::layer()
        .compact()
        .with_file(true)
        .with_line_number(true)
        .with_thread_ids(true)
        .with_target(false);

    #[cfg(not(debug_assertions))]
    {
        tracing_subscriber::registry()
            .with(filter)
            .with(file_layer)
            .with(stdout_layer)
            .with(
                sentry::integrations::tracing::layer().event_filter(|md| match *md.level() {
                    Level::ERROR => EventFilter::Event | EventFilter::Log,
                    _ => EventFilter::Log,
                }),
            )
            .init();
    }
    #[cfg(debug_assertions)]
    {
        tracing_subscriber::registry()
            .with(filter)
            .with(file_layer)
            .with(stdout_layer)
            .init();
    }

    info!("Initializing Franklyn Sentinel v{VERSION}");

    if let Some(cmd) = args.command {
        match cmd {
            franklyn_sentinel::Command::Join { pin } => {
                sentry::configure_scope(|scope| scope.set_tag("exam.pin", pin));
                if let Err(err) = franklyn_sentinel::run(pin).await {
                    return report_error(err);
                }
            }
            _ => return report_error(UserError::internal("cmd-already-handled")),
        }
    }

    ExitCode::SUCCESS
}

fn report_error(err: UserError) -> ExitCode {
    match &err.err {
        Some(cause) => error!(
            error = &**cause as &dyn std::error::Error,
            "USER ERROR: {}", err.code
        ),
        None => error!("USER ERROR: {}", err.code),
    }
    eprintln!("{}", err);
    return ExitCode::FAILURE;
}

fn get_log_dir() -> PathBuf {
    try_log_dir().unwrap_or_else(get_user_log_dir)
}

fn try_log_dir() -> Option<PathBuf> {
    let log_dir = if cfg!(target_os = "windows") {
        std::env::var("PROGRAMDATA")
            .map(PathBuf::from)
            .unwrap_or_else(|_| PathBuf::from(r"C:\ProgramData"))
            .join("franklyn-sentinel")
            .join("logs")
    } else if cfg!(target_os = "macos") {
        PathBuf::from("/Library/Logs/franklyn-sentinel")
    } else {
        PathBuf::from("/var/log/franklyn-sentinel")
    };

    std::fs::create_dir_all(&log_dir).ok()?;

    Some(log_dir)
}

fn get_user_log_dir() -> PathBuf {
    let log_dir = if cfg!(target_os = "macos") {
        if let Ok(home) = std::env::var("HOME") {
            PathBuf::from(home).join("Library/Logs/franklyn-sentinel")
        } else {
            std::env::temp_dir().join("franklyn-sentinel/logs")
        }
    } else if let Ok(home) = std::env::var("HOME") {
        PathBuf::from(home).join(".local/share/franklyn-sentinel/logs")
    } else {
        std::env::temp_dir().join("franklyn-sentinel/logs")
    };

    std::fs::create_dir_all(&log_dir).expect("failed to create log directory");

    log_dir
}

fn format_header() -> String {
    format!(
        "franklyn-sentinel v{VERSION}\n\n{PROJECT_LICENSE}\n{}",
        "=".repeat(80)
    )
}

fn print_licenses() {
    let bin = std::env::args()
        .next()
        .unwrap_or_else(|| "franklyn-sentinel".to_string());

    let content = format!(
        "{}\n{THIRDPARTY_SHORT}\nRun `{bin} --licenses-full` to read the complete license texts.\n",
        format_header()
    );

    page(&content);
}

fn print_licenses_full() {
    let content = format!("{}\n{THIRDPARTY_FULL}", format_header());
    page(&content);
}

fn print_changelog() {
    page(&CHANGELOG)
}

fn page(content: &str) {
    #[cfg(not(target_os = "windows"))]
    {
        Pager::with_env("PAGER").setup();
    }
    print!("{content}");
}
