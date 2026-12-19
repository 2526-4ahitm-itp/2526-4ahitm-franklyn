use std::fmt;
use std::str::FromStr;

use serde::{Deserialize, Serialize};
use thiserror::Error;

pub const MIN_API_VERSION: ApiVersion = ApiVersion {
    stack: 0,
    version: 0,
};
pub const CURRENT_API_VERSION: ApiVersion = ApiVersion {
    stack: 0,
    version: 1,
};
pub const LEGACY_API_VERSION: ApiVersion = ApiVersion {
    stack: 0,
    version: 0,
};

#[derive(Debug, Clone, Copy, PartialEq, Eq, Serialize, Deserialize)]
#[serde(try_from = "String", into = "String")]
pub struct ApiVersion {
    stack: u32,
    version: u32,
}

#[derive(Debug, Clone, Error, PartialEq, Eq)]
#[error("malformed api version \"{0}\", expected \"STACK.LEVEL\"")]
pub struct MalformedApiVersion(String);

impl Default for ApiVersion {
    fn default() -> Self {
        LEGACY_API_VERSION
    }
}

impl FromStr for ApiVersion {
    type Err = MalformedApiVersion;

    fn from_str(text: &str) -> Result<Self, Self::Err> {
        let malformed = || MalformedApiVersion(text.to_owned());

        let (stack, version) = text.split_once('.').ok_or_else(malformed)?;

        Ok(Self {
            stack: parse_number(stack).ok_or_else(malformed)?,
            version: parse_number(version).ok_or_else(malformed)?,
        })
    }
}

fn parse_number(digits: &str) -> Option<u32> {
    let only_digits = !digits.is_empty() && digits.bytes().all(|byte| byte.is_ascii_digit());
    only_digits.then(|| digits.parse().ok()).flatten()
}

impl TryFrom<String> for ApiVersion {
    type Error = MalformedApiVersion;

    fn try_from(text: String) -> Result<Self, Self::Error> {
        text.parse()
    }
}

impl From<ApiVersion> for String {
    fn from(version: ApiVersion) -> Self {
        version.to_string()
    }
}

impl fmt::Display for ApiVersion {
    fn fmt(&self, f: &mut fmt::Formatter<'_>) -> fmt::Result {
        write!(f, "{}.{}", self.stack, self.version)
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    fn version(stack: u32, version: u32) -> ApiVersion {
        ApiVersion { stack, version }
    }

    #[test]
    fn parses_well_formed_versions() {
        assert_eq!("0.1".parse(), Ok(version(0, 1)));
        assert_eq!("0.0".parse(), Ok(version(0, 0)));
        assert_eq!("12.345".parse(), Ok(version(12, 345)));
    }

    #[test]
    fn rejects_malformed_versions() {
        for malformed in [
            "",
            "x.x",
            "1",
            "0.1.2",
            ".1",
            "1.",
            ".",
            "+1.0",
            "1.-0",
            " 0.1",
            "0.1 ",
            "0,1",
            "99999999999.0",
        ] {
            assert_eq!(
                malformed.parse::<ApiVersion>(),
                Err(MalformedApiVersion(malformed.to_owned())),
                "{malformed:?} should be malformed"
            );
        }
    }

    #[test]
    fn displays_in_wire_format() {
        assert_eq!(version(0, 1).to_string(), "0.1");
    }

    #[test]
    fn serializes_as_wire_string() {
        assert_eq!(serde_json::to_string(&version(0, 1)).unwrap(), "\"0.1\"");
        assert_eq!(
            serde_json::from_str::<ApiVersion>("\"0.1\"").unwrap(),
            version(0, 1)
        );
        assert!(serde_json::from_str::<ApiVersion>("\"x.x\"").is_err());
    }

    #[test]
    fn min_and_current_share_a_stack() {
        assert_eq!(MIN_API_VERSION.stack, CURRENT_API_VERSION.stack);
    }

    #[test]
    fn missing_version_defaults_to_legacy() {
        assert_eq!(ApiVersion::default(), LEGACY_API_VERSION);
    }
}
