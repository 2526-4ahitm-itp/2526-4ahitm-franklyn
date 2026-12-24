use std::{
    fs,
    path::{Path, PathBuf},
    sync::OnceLock,
};

use anyhow::{Context, Result, anyhow};
use config::{Config, Environment, File, FileFormat};
use directories::ProjectDirs;
use serde::{Deserialize, Serialize};
use tracing::info;

use crate::{ConfigAction, error::UserError};

pub static CONFIG: OnceLock<AppConfig> = OnceLock::new();

pub fn config() -> &'static AppConfig {
    CONFIG
        .get()
        .expect("CONFIG read before lib::run initialized it")
}

// When adding a new config field, document it in:
// hugo/content/guide/administrators/sentinel-configuration.md
#[derive(Debug, Serialize, Deserialize)]
pub struct AppConfig {
    pub api_url: String,
    pub oidc_url: String,
    pub oidc_realm: String,
    pub oidc_client_id: String,
    pub oidc_scopes: String,
    pub telemetry: Option<bool>,
}

#[derive(thiserror::Error, Debug)]
pub enum ConfigError {
    #[error("user configuration error")]
    User(#[source] anyhow::Error),

    #[error("system configuration error")]
    System(#[source] anyhow::Error),

    #[error("deserializing failed")]
    Deserialize(#[source] anyhow::Error),

    #[error("internal configuration error")]
    Internal(#[source] anyhow::Error),
}

impl AppConfig {
    pub fn load() -> Result<Self, ConfigError> {
        let mut config_builder = Config::builder();

        config_builder = config_builder.add_source(File::from_str(
            include_str!("../config/default.toml"),
            FileFormat::Toml,
        ));

        #[cfg(debug_assertions)]
        {
            config_builder = config_builder.add_source(File::from_str(
                include_str!("../config/dev.toml"),
                FileFormat::Toml,
            ));
        }

        config_builder = config_builder
            .add_source(File::from(system_config_path()).required(false))
            .add_source(File::from(config_path()).required(false))
            .add_source(Environment::with_prefix("FRANKLYN"));

        Ok(config_builder
            .build()
            .map_err(map_config_err)?
            .try_deserialize::<Self>()
            .context("internal error deserializing")
            .map_err(ConfigError::Deserialize)?)
    }

    pub fn to_kv_string(&self) -> Result<String, ConfigError> {
        let serde_json::Value::Object(map) = serde_json::to_value(self)
            .context("to_kv_string: converting to serde_json")
            .map_err(ConfigError::Internal)?
        else {
            return Err(ConfigError::Internal(anyhow!(
                "to_kv_string: the resulting json Value was not an Object"
            )));
        };
        Ok(map
            .into_iter()
            .map(|(k, v)| match v {
                serde_json::Value::String(s) => format!("{k} = {s}"),
                v => format!("{k} = {v}"),
            })
            .collect::<Vec<_>>()
            .join("\n"))
    }
}

static QUALIFIER: &str = "at";
static ORGANIZATION: &str = "htl-leonding";
static APPLICATION: &str = "franklyn";

fn map_config_err(e: config::ConfigError) -> ConfigError {
    match &e {
        config::ConfigError::FileParse { uri, .. }
        | config::ConfigError::Type { origin: uri, .. }
        | config::ConfigError::At { origin: uri, .. } => {
            if let Some(uri) = uri {
                if cmp_path(uri, config_path()) {
                    ConfigError::User(
                        anyhow::Error::from(e).context("user parsing failed while building"),
                    )
                } else if cmp_path(uri, system_config_path()) || uri == "the environment" {
                    ConfigError::System(
                        anyhow::Error::from(e).context("system parsing failed while building"),
                    )
                } else {
                    ConfigError::Internal(
                        anyhow::Error::from(e)
                            .context("internal unclassified parse error while building"),
                    )
                }
            } else {
                ConfigError::Internal(
                    anyhow::Error::from(e).context("internal parsing failed while building"),
                )
            }
        }
        _ => ConfigError::Internal(anyhow::Error::from(e).context("internal error while building")),
    }
}

fn cmp_path(str: &String, path: PathBuf) -> bool {
    matches!(
        (fs::canonicalize(str), fs::canonicalize(path)),
        (Ok(a), Ok(b)) if a == b
    )
}

pub fn config_path() -> PathBuf {
    ProjectDirs::from(QUALIFIER, ORGANIZATION, APPLICATION)
        .expect("no valid home directory")
        .config_dir()
        .join("config.toml")
}

pub fn system_config_path() -> PathBuf {
    if let Result::Ok(data_dir) = std::env::var("FRANKLYN_DATA_DIR") {
        return PathBuf::from(data_dir).join("config.toml");
    }

    #[cfg(target_os = "windows")]
    {
        let base = std::env::var("PROGRAMDATA").unwrap_or_else(|_| "C:\\ProgramData".to_string());
        PathBuf::from(base)
            .join(ORGANIZATION)
            .join(APPLICATION)
            .join("config.toml")
    }

    #[cfg(target_os = "macos")]
    {
        PathBuf::from("/Library/Application Support")
            .join(format!("{}.{}.{}", QUALIFIER, ORGANIZATION, APPLICATION))
            .join("config.toml")
    }

    #[cfg(not(any(target_os = "windows", target_os = "macos")))]
    {
        PathBuf::from("/etc").join(APPLICATION).join("config.toml")
    }
}

fn read_config() -> String {
    let path = config_path();
    if !path.exists() {
        std::fs::create_dir_all(path.parent().expect("config path has no parent"))
            .expect("create config dir");
        std::fs::write(&path, "").expect("create empty config file");
    }
    std::fs::read_to_string(path).expect("read config file")
}

pub fn run(action: &ConfigAction) {
    match action {
        ConfigAction::Get { key } => {
            let content = read_config();
            let doc = content
                .parse::<toml_edit::DocumentMut>()
                .expect("parse config as toml");
            match doc.get(key.as_str()) {
                Some(value) => println!("{}", value),
                None => println!("Key '{}' does not exist in the configuration.", key),
            }
        }
        ConfigAction::Set { key, value } => {
            let content = read_config();
            let mut doc = content
                .parse::<toml_edit::DocumentMut>()
                .expect("parse config as toml");
            doc[key.as_str()] = toml_edit::value(value.as_str());
            std::fs::write(config_path(), doc.to_string()).expect("write config file");
        }
        ConfigAction::List => {
            let cfg = &*config();
            if let serde_json::Value::Object(map) =
                serde_json::to_value(cfg).expect("serialize config")
            {
                let mut pairs: Vec<_> = map.into_iter().collect();
                pairs.sort_by_key(|(k, _)| k.clone());
                for (key, value) in pairs {
                    let display = match value {
                        serde_json::Value::String(s) => s,
                        other => other.to_string(),
                    };
                    println!("{} = {}", key, display);
                }
            }
        }
        ConfigAction::Unset { key } => {
            let content = read_config();
            let mut doc = content
                .parse::<toml_edit::DocumentMut>()
                .expect("parse config as toml");
            doc.remove(key.as_str());
            std::fs::write(config_path(), doc.to_string()).expect("write config file");
        }
        ConfigAction::Path => {
            println!("{}", config_path().display());
        }
        ConfigAction::Edit => {
            let editor = std::env::var("EDITOR").unwrap_or_else(|_| "vi".to_string());
            std::process::Command::new(editor)
                .arg(config_path())
                .status()
                .expect("open editor");
        }
    }
}
