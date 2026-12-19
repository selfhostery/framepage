//! The app's settings on this computer: the server's address, and the last
//! version whose update the user was told about.
//! A JSON file in the app's config folder (on Windows
//! `%APPDATA%\io.github.selfhostery.framepage\settings.json`).

use std::fs;
use std::io;
use std::path::{Path, PathBuf};

use serde::{Deserialize, Serialize};
use url::Url;

#[derive(Debug, Default, Clone, PartialEq, Serialize, Deserialize)]
#[serde(rename_all = "camelCase")]
pub struct Settings {
    /// The server's origin, `https://host:port/`; none until the first connect.
    #[serde(default)]
    pub server: Option<Url>,
    /// The version of the last update a notification told about: each new
    /// version is told once, not on every start.
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub update_told: Option<String>,
}

impl Settings {
    /// Reads the settings; a missing or unreadable file is a first run.
    pub fn load(path: &Path) -> Settings {
        fs::read(path)
            .ok()
            .and_then(|bytes| serde_json::from_slice(&bytes).ok())
            .unwrap_or_default()
    }

    /// Writes the settings: first to a file beside, then renamed over the old
    /// one, so a crash never leaves half a file.
    pub fn save(&self, path: &Path) -> io::Result<()> {
        if let Some(dir) = path.parent() {
            fs::create_dir_all(dir)?;
        }
        let tmp = path.with_extension("json.tmp");
        fs::write(&tmp, serde_json::to_vec_pretty(self)?)?;
        fs::rename(&tmp, path)
    }
}

pub fn file(config_dir: PathBuf) -> PathBuf {
    config_dir.join("settings.json")
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn saves_and_loads_the_server() {
        let dir = std::env::temp_dir().join(format!("framepage-settings-{}", std::process::id()));
        let path = file(dir.clone());
        assert_eq!(Settings::load(&path), Settings::default());

        let settings = Settings {
            server: Some(Url::parse("http://framepage.local:4080/").unwrap()),
            update_told: Some("0.4.0".to_owned()),
        };
        settings.save(&path).unwrap();
        assert_eq!(Settings::load(&path), settings);

        // A file of an older version of the app, without update_told.
        fs::write(&path, br#"{"server": "https://framepage.example.com/"}"#).unwrap();
        assert_eq!(Settings::load(&path).update_told, None);

        fs::write(&path, b"not json").unwrap();
        assert_eq!(Settings::load(&path), Settings::default());
        fs::remove_dir_all(dir).unwrap();
    }
}
