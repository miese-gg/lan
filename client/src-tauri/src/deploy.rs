//! Publishing a new version of the client itself. An admin uploads the finished archives, and the hub
//! signs them (see "Publishing an uploaded client" in the spec's distribution/client.md).

use std::fs;
use std::path::{Path, PathBuf};

use reqwest::Method;
use serde::Serialize;
use serde_json::{Map, Value, json};

use crate::account::{Connection, blocking};
use crate::games::{fail, storage};
use crate::hub::{Body, Failure};
use crate::publish::{Format, Progress, measure, upload};

const SYSTEMS: [(&str, &str, Format); 3] =
    [("windows", "windows.zip", Format::Zip), ("linux", "linux.tar.gz", Format::TarGz), ("macos", "macos.tar.gz", Format::TarGz)];

/// A folder such as `release/hub`, as `scripts/release.sh` fills it.
#[derive(Debug, Clone)]
pub struct Bundle {
    folder: PathBuf,
    version: String,
    systems: Vec<(&'static str, &'static str, Format)>,
}

#[derive(Debug, PartialEq, Serialize)]
pub struct BundleSummary {
    version: String,
    systems: Vec<&'static str>,
}

impl Bundle {
    pub fn read(folder: &Path) -> Result<Self, Failure> {
        let version = fs::read_to_string(folder.join("VERSION")).unwrap_or_default().trim().to_owned();
        let systems: Vec<_> = SYSTEMS.into_iter().filter(|(_, name, _)| folder.join(name).is_file()).collect();
        if version.is_empty() || systems.is_empty() {
            return fail("client_folder");
        }
        Ok(Self { folder: folder.to_owned(), version, systems })
    }

    pub fn summary(&self) -> BundleSummary {
        BundleSummary { version: self.version.clone(), systems: self.systems.iter().map(|(os, ..)| *os).collect() }
    }

    /// Uploads all archives and asks the hub to publish them. Returns the client's entry.
    pub async fn publish(self, hub: &Connection, progress: impl Fn(Progress)) -> Result<Value, Failure> {
        let mut archives = Vec::new();
        for (os, name, format) in &self.systems {
            let path = self.folder.join(name);
            let measured = path.clone();
            let (size, sha256, _) = blocking(move || measure(&measured)).await.map_err(storage)?;
            archives.push((*os, path, *format, size, sha256));
        }
        let size = archives.iter().map(|archive| archive.3).sum();
        let (mut before, mut hashes) = (0, Map::new());
        for (os, path, format, length, sha256) in archives {
            upload(hub, &path, format, length, &sha256, |sent| progress(Progress::Uploading { sent: before + sent, size })).await?;
            before += length;
            hashes.insert(os.to_owned(), sha256.into());
        }
        progress(Progress::Finishing);
        let request = json!({ "version": self.version, "archives": hashes });
        hub.change(Method::POST, "/api/v1/admin/client", Body::Json(&request)).await
    }
}

#[cfg(test)]
mod tests {
    use super::*;
    use crate::account::tests::Folder;

    #[test]
    fn reads_what_the_release_script_writes() {
        let folder = Folder::new();
        fs::create_dir_all(&folder.0).unwrap();
        let read = || Bundle::read(&folder.0).map(|bundle| bundle.summary());
        let missing = Err(Failure::new("client_folder"));
        assert_eq!(read(), missing);
        fs::write(folder.0.join("VERSION"), "0.1.0-dev.2\n").unwrap();
        assert_eq!(read(), missing);
        fs::write(folder.0.join("macos.tar.gz"), "x").unwrap();
        fs::write(folder.0.join("windows.zip"), "x").unwrap();
        fs::write(folder.0.join("notes.txt"), "x").unwrap();
        assert_eq!(read(), Ok(BundleSummary { version: "0.1.0-dev.2".into(), systems: vec!["windows", "macos"] }));
    }
}
