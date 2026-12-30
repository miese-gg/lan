//! Publishing a new version of the client itself. An admin uploads the finished archives, and the hub
//! signs them (see "Publishing an uploaded client" in the spec's distribution/client.md).

use std::collections::BTreeMap;
use std::fs;
use std::path::{Path, PathBuf};

use reqwest::Method;
use serde::Serialize;
use serde_json::{Map, Value, json};

use crate::account::{Connection, blocking};
use crate::games::{fail, storage};
use crate::hub::{Body, Failure};
use crate::publish::{Format, Progress, measure, upload};
use crate::update::{GAME, offered};

const SYSTEMS: [(&str, &str, Format); 3] =
    [("windows", "windows.zip", Format::Zip), ("linux", "linux.tar.gz", Format::TarGz), ("macos", "macos.tar.gz", Format::TarGz)];

/// Finished archives by operating system.
#[derive(Debug, Clone, Default, PartialEq)]
pub struct Bundle(BTreeMap<&'static str, PathBuf>);

/// What the admin has just chosen. The interface sees only the names of the files.
#[derive(Debug, PartialEq, Serialize)]
pub struct BundleSummary {
    /// From the file VERSION next to the archives, or empty.
    version: String,
    files: BTreeMap<&'static str, String>,
}

impl Bundle {
    /// Reads a folder such as `release/hub`, as `scripts/release.sh` fills it.
    pub fn read(folder: &Path) -> Result<Self, Failure> {
        let files: BTreeMap<_, _> =
            SYSTEMS.into_iter().map(|(os, name, _)| (os, folder.join(name))).filter(|(_, path)| path.is_file()).collect();
        if files.is_empty() { fail("client_folder") } else { Ok(Self(files)) }
    }

    /// One archive for one system, with any name.
    pub fn single(system: &str, path: PathBuf) -> Result<Self, Failure> {
        let Some((os, ..)) = SYSTEMS.into_iter().find(|(os, ..)| *os == system) else { return fail("invalid_request") };
        Ok(Self(BTreeMap::from([(os, path)])))
    }

    pub fn summary(&self) -> BundleSummary {
        let folder = self.0.values().next().and_then(|path| path.parent());
        let version = folder.and_then(|folder| fs::read_to_string(folder.join("VERSION")).ok()).unwrap_or_default();
        let name = |path: &PathBuf| path.file_name().unwrap_or_default().to_string_lossy().into_owned();
        BundleSummary { version: version.trim().to_owned(), files: self.0.iter().map(|(os, path)| (*os, name(path))).collect() }
    }

    /// Adds the files of another choice, which replace earlier ones for the same system.
    pub fn add(&mut self, other: Self) {
        self.0.extend(other.0);
    }

    /// Uploads the archives for these systems and asks the hub to publish them. All other systems
    /// keep the file that the hub offers now. Returns the client's entry.
    pub async fn publish(
        &self,
        version: &str,
        systems: &[String],
        hub: &Connection,
        progress: impl Fn(Progress),
    ) -> Result<Value, Failure> {
        let mut archives = Vec::new();
        for system in systems {
            let known = SYSTEMS.into_iter().find(|(os, ..)| os == system);
            let (Some((os, _, format)), Some(path)) = (known, self.0.get(system.as_str())) else { return fail("invalid_request") };
            let measured = path.clone();
            let (size, sha256, _) = blocking(move || measure(&measured)).await.map_err(storage)?;
            archives.push((os, path, format, size, sha256));
        }
        if archives.is_empty() {
            return fail("invalid_request");
        }
        let mut hashes = current(hub).await?;
        let size = archives.iter().map(|archive| archive.3).sum();
        let mut before = 0;
        for (os, path, format, length, sha256) in archives {
            upload(hub, path, format, length, &sha256, |sent| progress(Progress::Uploading { sent: before + sent, size })).await?;
            before += length;
            hashes.insert(os.to_owned(), sha256.into());
        }
        progress(Progress::Finishing);
        let request = json!({ "version": version, "archives": hashes });
        hub.change(Method::POST, "/api/v1/admin/client", Body::Json(&request)).await
    }
}

/// The hashes of the archives that the hub offers now, by operating system.
async fn current(hub: &Connection) -> Result<Map<String, Value>, Failure> {
    let game = match hub.get(&format!("/api/v1/games/{GAME}")).await {
        Err(failure) if failure.code == "game_not_found" => return Ok(Map::new()),
        game => game?,
    };
    let Some((release_id, _)) = offered(&game) else { return Ok(Map::new()) };
    let release = hub.get(&format!("/api/v1/releases/{release_id}")).await?;
    let manifest: Value = release["manifest_json"].as_str().and_then(|text| serde_json::from_str(text).ok()).unwrap_or_default();
    let artifacts = manifest["artifacts"].as_array().map(Vec::as_slice).unwrap_or_default();
    Ok(artifacts.iter().filter_map(|file| Some((file["os"].as_str()?.to_owned(), file["sha256"].clone()))).collect())
}

#[cfg(test)]
mod tests {
    use super::*;
    use crate::account::tests::Folder;

    #[test]
    fn reads_what_the_release_script_writes_and_single_files() {
        let folder = Folder::new();
        fs::create_dir_all(&folder.0).unwrap();
        fs::write(folder.0.join("VERSION"), "0.1.0-dev.2\n").unwrap();
        assert_eq!(Bundle::read(&folder.0), Err(Failure::new("client_folder")));
        for name in ["macos.tar.gz", "windows.zip", "notes.txt"] {
            fs::write(folder.0.join(name), "x").unwrap();
        }
        let mut bundle = Bundle::read(&folder.0).unwrap();
        let files = |names: &[(&'static str, &str)]| names.iter().map(|(os, name)| (*os, (*name).to_owned())).collect();
        let want = files(&[("windows", "windows.zip"), ("macos", "macos.tar.gz")]);
        assert_eq!(bundle.summary(), BundleSummary { version: "0.1.0-dev.2".into(), files: want });

        // A single file may have any name and be anywhere.
        let single = Bundle::single("windows", folder.0.join("elsewhere/mine.zip")).unwrap();
        assert_eq!(single.summary(), BundleSummary { version: String::new(), files: files(&[("windows", "mine.zip")]) });
        bundle.add(single);
        assert_eq!(bundle.summary().files, files(&[("windows", "mine.zip"), ("macos", "macos.tar.gz")]));
        assert_eq!(Bundle::single("beos", PathBuf::new()), Err(Failure::new("invalid_request")));
    }
}
