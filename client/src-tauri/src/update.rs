//! Updating the client itself, following the spec's distribution/client.md. The hub offers it like a
//! game, and it replaces its own files.
//!
//! A new version is unpacked next to the running one. Switching moves the old files aside, starts
//! the new client, and waits until its window works. If it doesn't, the old files come back.

use std::collections::BTreeSet;
use std::path::{Path, PathBuf};
use std::process::Command;
use std::sync::OnceLock;
use std::time::{Duration, Instant};
use std::{env, fs, io, thread};

use serde::{Deserialize, Serialize};
use serde_json::Value;
use sha2::{Digest, Sha256};

use crate::account::{Connection, blocking};
use crate::games::{PLATFORM, Platform, download, fail, join, read_json, storage, unpack, verify_release, write_json};
use crate::hub::Failure;
use crate::keys::hex;
use crate::manifest::{Artifact, Manifest};

pub const GAME: &str = "@miese-client";
/// Holds the unpacked new version and the replaced old one, next to the program, because files
/// can only be renamed within one disk.
const WORK: &str = ".miesegg-update";
/// Tells a new client which file to create once its window works.
const CONFIRM: &str = "MIESE_UPDATE_CONFIRM";
/// Slow computers may need a while to open the first window.
const PATIENCE: Duration = Duration::from_secs(60);

const NOT_WRITABLE: &str = "update_not_writable";
const RENAMED: &str = "update_renamed";
const FAILED: &str = "update_failed";
const WRONG_KEY: &str = "update_wrong_key";

type Result<T> = std::result::Result<T, Failure>;

/// What is remembered in client.json.
#[derive(Debug, Default, PartialEq, Serialize, Deserialize)]
struct Known {
    /// Hash of the program that `version_seq` belongs to. Someone may replace it by hand.
    sha256: String,
    version_seq: u64,
    /// A release that did not start here is not tried again.
    #[serde(default)]
    broken: Option<String>,
}

/// A new version that only waits for a restart.
#[derive(Debug, Clone)]
pub struct Ready {
    pub version: String,
    version_seq: u64,
    release_id: String,
    sha256: String,
    /// The folder with the program, or on macOS the one with the app.
    root: PathBuf,
    /// The files and folders directly in it that belong to the client.
    entries: BTreeSet<String>,
    archive: PathBuf,
}

/// The running client.
#[derive(Clone)]
pub struct Client {
    program: PathBuf,
    state: PathBuf,
}

/// Where the program was when it started. Linux would later report where it was moved to.
pub fn program() -> Option<&'static Path> {
    static PROGRAM: OnceLock<Option<PathBuf>> = OnceLock::new();
    PROGRAM.get_or_init(|| env::current_exe().ok()).as_deref()
}

/// Versions for development must not replace themselves with published ones.
pub fn enabled() -> bool {
    !cfg!(debug_assertions) || env::var_os("MIESE_SELF_UPDATE").is_some()
}

impl Client {
    pub fn new(program: &Path, state: PathBuf) -> Self {
        Self { program: program.to_owned(), state }
    }

    /// Looks for a newer version and unpacks it. `hub_pubkey` is the remembered key of the hub, and
    /// `ready` is what an earlier call has found.
    pub async fn prepare(&self, hub: &Connection, hub_pubkey: &str, ready: Option<Ready>) -> Result<Option<Ready>> {
        let game = match hub.get(&format!("/api/v1/games/{GAME}")).await {
            Err(failure) if failure.code == "game_not_found" => return Ok(None),
            game => game?,
        };
        let Some((release_id, version_seq)) = offered(&game) else { return Ok(None) };
        if ready.as_ref().is_some_and(|ready| ready.release_id == release_id) {
            return Ok(ready);
        }
        let client = self.clone();
        let (known, current) = blocking(move || client.known()).await?;
        if version_seq <= known.version_seq || known.broken.as_deref() == Some(release_id) {
            return Ok(None);
        }

        let release = hub.get(&format!("/api/v1/releases/{release_id}")).await?;
        let Some((manifest, artifact)) = accept(&game, &release, hub_pubkey, &PLATFORM)? else { return Ok(None) };
        let artifact = &artifact;
        let program = artifact.files.iter().find(|file| file.path == artifact.launch.path).expect("the manifest is valid");
        if program.sha256 == current {
            self.remember(&Known { sha256: current, version_seq, broken: known.broken })?;
            return Ok(None);
        }

        let root = self.root(&artifact.launch.path)?;
        let staging = root.join(WORK).join("new");
        let _ = fs::remove_dir_all(root.join(WORK));
        // Found out before downloading anything.
        fs::create_dir_all(root.join(WORK)).map_err(not_writable)?;
        let downloads = self.state.join("downloads");
        fs::create_dir_all(&downloads).map_err(storage)?;
        let archive = downloads.join(&artifact.sha256);
        download(hub, artifact, &archive, |_| {}).await?;
        let work = (archive.clone(), artifact.clone(), staging);
        blocking(move || unpack(&work.0, &work.1, &work.2)).await?;
        if let Some(old) = ready.filter(|old| old.archive != archive) {
            let _ = fs::remove_file(old.archive);
        }
        Ok(Some(Ready {
            version: manifest.version.clone(),
            version_seq,
            release_id: release_id.to_owned(),
            sha256: program.sha256.clone(),
            entries: artifact.files.iter().map(|file| file.path.split('/').next().unwrap_or_default().to_owned()).collect(),
            root,
            archive,
        }))
    }

    /// Switches to the new version and returns once its window works. The caller then quits.
    pub fn restart(&self, ready: &Ready) -> Result<()> {
        let confirm = ready.root.join(WORK).join("started");
        let _ = fs::remove_file(&confirm);
        swap(&ready.root, &ready.entries).map_err(not_writable)?;
        if starts(&self.program, &confirm) {
            let _ = fs::remove_file(&ready.archive);
            // Without this, the next start only compares the files again.
            let _ = self.remember(&Known { sha256: ready.sha256.clone(), version_seq: ready.version_seq, broken: None });
            return Ok(());
        }
        restore(&ready.root, &ready.entries).map_err(storage)?;
        let (known, _) = self.known()?;
        self.remember(&Known { broken: Some(ready.release_id.clone()), ..known })?;
        fail(FAILED)
    }

    /// The folder in which the path from the manifest leads to the running program.
    fn root(&self, launch: &str) -> Result<PathBuf> {
        let root = self.program.ancestors().nth(launch.split('/').count());
        let same = |root: &&Path| {
            let expected = join(root, launch);
            let mut parts = expected.components().zip(self.program.components());
            parts.all(|(a, b)| a.as_os_str().eq_ignore_ascii_case(b.as_os_str()))
        };
        root.filter(same).map(Path::to_owned).ok_or_else(|| Failure::new(RENAMED))
    }

    /// Returns what is known about the running program, and its hash.
    fn known(&self) -> Result<(Known, String)> {
        let mut hash = Sha256::new();
        io::copy(&mut fs::File::open(&self.program).map_err(storage)?, &mut hash).map_err(storage)?;
        let current = hex(&hash.finalize());
        let known: Known = read_json(&self.state.join("client.json"))?;
        let version_seq = if known.sha256 == current { known.version_seq } else { 0 };
        Ok((Known { sha256: current.clone(), version_seq, broken: known.broken }, current))
    }

    fn remember(&self, known: &Known) -> Result<()> {
        write_json(&self.state.join("client.json"), known)
    }
}

/// Returns the ID and number of the release that the hub offers.
pub fn offered(game: &Value) -> Option<(&str, u64)> {
    let release = if game["selected_release"].is_null() { &game["latest_release"] } else { &game["selected_release"] };
    Some((release["release_id"].as_str()?, release["version_seq"].as_u64()?))
}

/// Accepts only a release that the remembered hub has signed. Returns nothing if it doesn't contain
/// the client for this system.
fn accept(game: &Value, release: &Value, hub_pubkey: &str, platform: &Platform) -> Result<Option<(Manifest, Artifact)>> {
    let manifest = verify_release(GAME, game, release)?;
    if manifest.signer_pubkey != hub_pubkey {
        return fail(WRONG_KEY);
    }
    let artifact = manifest.artifacts.iter().find(|artifact| artifact.os == platform.os && artifact.arch == platform.arch).cloned();
    Ok(artifact.map(|artifact| (manifest, artifact)))
}

/// Called when the window works. Lets the old client quit, and later removes what is left of it.
pub fn confirm() {
    let Some(confirm) = env::var_os(CONFIRM).map(PathBuf::from) else { return };
    let Some(work) = confirm.parent().filter(|work| work.ends_with(WORK)).map(Path::to_owned) else { return };
    if fs::write(&confirm, "").is_err() {
        return;
    }
    thread::spawn(move || {
        // Windows can't delete the old program before it has ended.
        for _ in 0..10 {
            thread::sleep(Duration::from_secs(3));
            if fs::remove_dir_all(&work).is_ok() || !work.exists() {
                return;
            }
        }
    });
}

/// Starts the new client and tells whether its window works.
fn starts(program: &Path, confirm: &Path) -> bool {
    let started = Instant::now();
    let mut child = loop {
        match Command::new(program).env(CONFIRM, confirm).spawn() {
            Ok(child) => break child,
            // Virus scanners and other programs may briefly hold a new file.
            Err(_) if started.elapsed() < Duration::from_secs(3) => thread::sleep(Duration::from_millis(100)),
            Err(_) => return false,
        }
    };
    while started.elapsed() < PATIENCE {
        if confirm.exists() {
            return true;
        }
        if !matches!(child.try_wait(), Ok(None)) {
            return false;
        }
        thread::sleep(Duration::from_millis(50));
    }
    let _ = child.kill();
    let _ = child.wait();
    false
}

/// Moves the old files aside and the new ones into their place, or changes nothing.
fn swap(root: &Path, entries: &BTreeSet<String>) -> io::Result<()> {
    let (new, old) = (root.join(WORK).join("new"), root.join(WORK).join("old"));
    fs::create_dir_all(&old)?;
    for entry in entries {
        let place = root.join(entry);
        let result = if fs::symlink_metadata(&place).is_ok() { fs::rename(&place, old.join(entry)) } else { Ok(()) };
        if let Err(error) = result.and_then(|()| fs::rename(new.join(entry), &place)) {
            restore(root, entries)?;
            return Err(error);
        }
    }
    Ok(())
}

/// Undoes a swap, also a half-finished one.
fn restore(root: &Path, entries: &BTreeSet<String>) -> io::Result<()> {
    let (new, old) = (root.join(WORK).join("new"), root.join(WORK).join("old"));
    for entry in entries {
        let place = root.join(entry);
        // A file that is missing from the new version's folder has already been put in place.
        if fs::symlink_metadata(new.join(entry)).is_err() {
            fs::rename(&place, new.join(entry))?;
        }
        if fs::symlink_metadata(old.join(entry)).is_ok() {
            fs::rename(old.join(entry), &place)?;
        }
    }
    Ok(())
}

fn not_writable(error: io::Error) -> Failure {
    let refused = matches!(error.kind(), io::ErrorKind::PermissionDenied | io::ErrorKind::ReadOnlyFilesystem);
    if refused { Failure::new(NOT_WRITABLE) } else { storage(error) }
}

#[cfg(test)]
mod tests;
