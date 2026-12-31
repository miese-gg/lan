//! Games on this computer: downloading, unpacking, switching versions, playing, and removing.
//!
//! Every version gets its own folder, `games/<game>/v<number>/`. A new version is unpacked and
//! checked completely before it takes the place of the old one.

use std::collections::{BTreeMap, HashMap, HashSet};
use std::fs;
use std::io::{self, Read, Seek, SeekFrom, Write};
use std::path::{Path, PathBuf};
use std::process::Command;
use std::sync::{Arc, Mutex, MutexGuard};

use futures_util::{StreamExt, TryStreamExt, stream};
use serde::{Deserialize, Serialize};
use serde_json::Value;
use sha2::{Digest, Sha256};

use crate::account::{Connection, blocking, write_private};
use crate::hub::Failure;
use crate::keys::{hex, random};
use crate::manifest::{Artifact, File, Format, Launch, Manifest, PIECE_SIZE, Problem, is_reserved};

/// Pieces that are downloaded at the same time.
const PARALLEL: usize = 4;
const ATTEMPTS: u32 = 4;

const STORAGE_FAILED: &str = "storage_failed";
const DISK_FULL: &str = "disk_full";
const DAMAGED: &str = "damaged_download";
const INVALID_RELEASE: &str = "invalid_release";
const AUTHOR_CHANGED: &str = "author_key_changed";
const WITHDRAWN: &str = "release_withdrawn";
const UNSUPPORTED: &str = "unsupported_system";
const BUSY: &str = "game_busy";
const NOT_INSTALLED: &str = "not_installed";
const NOT_STARTED: &str = "game_not_started";

type Result<T> = std::result::Result<T, Failure>;

pub fn fail<T>(code: &str) -> Result<T> {
    Err(Failure::new(code))
}

pub fn storage(error: io::Error) -> Failure {
    let full = matches!(error.kind(), io::ErrorKind::StorageFull | io::ErrorKind::QuotaExceeded);
    Failure::new(if full { DISK_FULL } else { STORAGE_FAILED })
}

#[derive(Debug, Clone, PartialEq, Serialize)]
pub struct Platform {
    pub os: &'static str,
    pub arch: &'static str,
}

/// Uses the same names as release manifests.
pub const PLATFORM: Platform = Platform { os: std::env::consts::OS, arch: std::env::consts::ARCH };

/// What is remembered about an installed game, in installed.json.
#[derive(Debug, Clone, Serialize, Deserialize)]
struct Installed {
    title: String,
    version: String,
    version_seq: u64,
    release_id: String,
    folder: String,
    launch: Launch,
    /// The files of the release. Everything else in the folder belongs to the player.
    files: Vec<String>,
    /// The version before, until the player's own files have been taken over from it.
    #[serde(default, skip_serializing_if = "Option::is_none")]
    previous: Option<Previous>,
}

#[derive(Debug, Clone, Serialize, Deserialize)]
struct Previous {
    folder: String,
    files: Vec<String>,
}

/// An installed game as the interface sees it.
#[derive(Debug, Clone, PartialEq, Serialize)]
#[serde(rename_all = "camelCase")]
pub struct InstalledGame {
    pub game_id: String,
    pub title: String,
    pub version: String,
    pub version_seq: u64,
}

#[derive(Clone)]
pub struct Games(Arc<Inner>);

struct Inner {
    /// Holds one folder per game.
    folder: PathBuf,
    /// Holds the app's own files.
    state: PathBuf,
    installed: Mutex<BTreeMap<String, Installed>>,
    /// The key accepted for each author, by user ID.
    authors: Mutex<BTreeMap<String, String>>,
    /// Games that are being changed or played right now.
    busy: Mutex<HashSet<String>>,
}

pub fn lock<T>(mutex: &Mutex<T>) -> MutexGuard<'_, T> {
    mutex.lock().expect("no thread stops while holding it")
}

/// Keeps a game from being changed and played at the same time.
struct Busy(Games, String);

impl Drop for Busy {
    fn drop(&mut self) {
        lock(&self.0.0.busy).remove(&self.1);
    }
}

impl Games {
    pub fn open(folder: PathBuf, state: PathBuf) -> Result<Self> {
        let games = Self(Arc::new(Inner {
            installed: Mutex::new(read_json(&state.join("installed.json"))?),
            authors: Mutex::new(read_json(&state.join("authors.json"))?),
            busy: Mutex::default(),
            folder,
            state,
        }));
        // Finish what the last run may not have finished.
        // The list is copied first, because the lock must be free again inside the loop.
        let ids: Vec<String> = lock(&games.0.installed).keys().cloned().collect();
        for id in ids {
            let _ = games.take_over_player_files(&id);
        }
        Ok(games)
    }

    pub fn installed(&self) -> Vec<InstalledGame> {
        lock(&self.0.installed).iter().map(|(id, game)| view(id, game)).collect()
    }

    /// Tells whether any game is running or being changed.
    pub fn is_busy(&self) -> bool {
        !lock(&self.0.busy).is_empty()
    }

    fn occupy(&self, id: &str) -> Result<Busy> {
        if lock(&self.0.busy).insert(id.to_owned()) { Ok(Busy(self.clone(), id.to_owned())) } else { fail(BUSY) }
    }

    /// Downloads and installs a release. `progress` hears how many bytes have arrived.
    pub async fn install(
        &self,
        hub: &Connection,
        id: &str,
        release_id: &str,
        progress: impl Fn(u64) + Send + Sync,
    ) -> Result<InstalledGame> {
        let _busy = self.occupy(id)?;
        let game = hub.get(&format!("/api/v1/games/{id}")).await?;
        let release = hub.get(&format!("/api/v1/releases/{release_id}")).await?;
        let manifest = self.check_release(id, &game, &release)?;
        let Some(artifact) = manifest.artifacts.iter().find(|artifact| artifact.os == PLATFORM.os && artifact.arch == PLATFORM.arch) else {
            return fail(UNSUPPORTED);
        };

        let downloads = self.0.state.join("downloads");
        fs::create_dir_all(&downloads).map_err(storage)?;
        let archive = downloads.join(&artifact.sha256);
        download(hub, artifact, &archive, progress).await?;

        let home = self.0.folder.join(folder_name(id));
        let staging = home.join(format!(".new-{}", hex(&random::<8>())));
        let unpacked = {
            let (archive, artifact, staging) = (archive.clone(), artifact.clone(), staging.clone());
            blocking(move || unpack(&archive, &artifact, &staging)).await
        };
        if let Err(failure) = unpacked {
            let _ = fs::remove_dir_all(&staging);
            // An archive that doesn't match its own list will not get better by trying again.
            if failure.code == INVALID_RELEASE {
                let _ = fs::remove_file(&archive);
            }
            return Err(failure);
        }
        let new = Installed {
            title: game["title"].as_str().unwrap_or(id).to_owned(),
            version: manifest.version.clone(),
            version_seq: manifest.version_seq,
            release_id: release_id.to_owned(),
            folder: format!("v{}", manifest.version_seq),
            launch: artifact.launch.clone(),
            files: artifact.files.iter().map(|file| file.path.clone()).collect(),
            previous: None,
        };
        let games = self.clone();
        let (id, home) = (id.to_owned(), home.clone());
        blocking(move || {
            let installed = games.activate(&id, &home, &staging, new);
            if installed.is_err() {
                let _ = fs::remove_dir_all(&staging);
            }
            let _ = fs::remove_file(&archive);
            installed
        })
        .await
    }

    /// Trusts nothing the hub says about a release unless the right author signed it.
    fn check_release(&self, id: &str, game: &Value, release: &Value) -> Result<Manifest> {
        let manifest = verify_release(id, game, release)?;
        let Some(author) = game["owner"]["user_id"].as_str() else { return fail(INVALID_RELEASE) };
        let mut authors = lock(&self.0.authors);
        match authors.get(author) {
            Some(known) if *known == manifest.signer_pubkey => {}
            // The hub cannot replace keys yet, so another key is never normal.
            Some(_) => return fail(AUTHOR_CHANGED),
            None => {
                if game["owner"]["active_pubkey"] != manifest.signer_pubkey.as_str() {
                    return fail(AUTHOR_CHANGED);
                }
                authors.insert(author.to_owned(), manifest.signer_pubkey.clone());
                write_json(&self.0.state.join("authors.json"), &*authors)?;
            }
        }
        Ok(manifest)
    }

    /// Puts an unpacked version in place. The old one stays complete until the new one is saved.
    fn activate(&self, id: &str, home: &Path, staging: &Path, mut new: Installed) -> Result<InstalledGame> {
        let target = home.join(&new.folder);
        let old = lock(&self.0.installed).get(id).cloned();
        new.previous = old.map(|old| Previous { folder: old.folder, files: old.files });
        let mut replaced = None;
        if target.exists() {
            // The same version again, or the rest of an interrupted attempt.
            let aside = format!(".old-{}", hex(&random::<8>()));
            fs::rename(&target, home.join(&aside)).map_err(storage)?;
            replaced = Some(home.join(&aside));
            match &mut new.previous {
                Some(previous) if previous.folder == new.folder => previous.folder = aside,
                Some(_) => {}
                None => new.previous = Some(Previous { folder: aside, files: new.files.clone() }),
            }
        }
        if let Err(error) = fs::rename(staging, &target) {
            if let Some(replaced) = replaced {
                let _ = fs::rename(replaced, &target);
            }
            return Err(storage(error));
        }
        let shown = view(id, &new);
        self.change_installed(|installed| {
            installed.insert(id.to_owned(), new);
        })?;
        let _ = self.take_over_player_files(id);
        Ok(shown)
    }

    fn change_installed(&self, change: impl FnOnce(&mut BTreeMap<String, Installed>)) -> Result<()> {
        let mut installed = lock(&self.0.installed);
        let mut changed = installed.clone();
        change(&mut changed);
        write_json(&self.0.state.join("installed.json"), &changed)?;
        *installed = changed;
        Ok(())
    }

    /// Moves everything that did not come with the old version, such as saved games, into the
    /// new one, and removes the rest of the old version.
    fn take_over_player_files(&self, id: &str) -> Result<()> {
        let Some(game) = lock(&self.0.installed).get(id).cloned() else { return Ok(()) };
        let Some(previous) = game.previous else { return Ok(()) };
        let home = self.0.folder.join(folder_name(id));
        let (old, new) = (home.join(&previous.folder), home.join(&game.folder));
        remove_files(&old, &previous.files);
        move_rest(&old, &new).map_err(storage)?;
        self.change_installed(|installed| {
            if let Some(game) = installed.get_mut(id) {
                game.previous = None;
            }
        })
    }

    /// Where the files of an installed game are.
    pub fn folder(&self, id: &str) -> Result<PathBuf> {
        let Some(game) = lock(&self.0.installed).get(id).cloned() else { return fail(NOT_INSTALLED) };
        Ok(self.0.folder.join(folder_name(id)).join(&game.folder))
    }

    /// Starts a game and returns at once.
    pub fn play(&self, id: &str) -> Result<()> {
        let busy = self.occupy(id)?;
        let folder = self.folder(id)?;
        let Some(game) = lock(&self.0.installed).get(id).cloned() else { return fail(NOT_INSTALLED) };
        let working_dir = if game.launch.working_dir == "." { folder.clone() } else { join(&folder, &game.launch.working_dir) };
        let mut child = Command::new(join(&folder, &game.launch.path))
            .args(&game.launch.args)
            .current_dir(working_dir)
            // This is only meant for the app's own window.
            .env_remove(crate::WEBKIT_SETTING)
            .spawn()
            .map_err(|_| Failure::new(NOT_STARTED))?;
        std::thread::spawn(move || {
            let _ = child.wait();
            drop(busy);
        });
        Ok(())
    }

    /// Removes a game but keeps files that did not come with it. Tells whether there were any.
    pub fn uninstall(&self, id: &str) -> Result<bool> {
        let _busy = self.occupy(id)?;
        let Some(game) = lock(&self.0.installed).get(id).cloned() else { return fail(NOT_INSTALLED) };
        let home = self.0.folder.join(folder_name(id));
        self.change_installed(|installed| {
            installed.remove(id);
        })?;
        remove_files(&home.join(&game.folder), &game.files);
        // Succeeds only if nothing is left in it.
        let _ = fs::remove_dir(&home);
        Ok(home.exists())
    }
}

fn view(id: &str, game: &Installed) -> InstalledGame {
    InstalledGame { game_id: id.to_owned(), title: game.title.clone(), version: game.version.clone(), version_seq: game.version_seq }
}

/// Game IDs are safe folder names except for a few that Windows reserves.
fn folder_name(id: &str) -> String {
    if is_reserved(id) { format!("{id}_") } else { id.to_owned() }
}

/// Appends a path from a verified manifest, which always uses forward slashes.
pub fn join(folder: &Path, path: &str) -> PathBuf {
    path.split('/').fold(folder.to_owned(), |folder, part| folder.join(part))
}

pub fn read_json<T: Default + serde::de::DeserializeOwned>(path: &Path) -> Result<T> {
    match fs::read(path) {
        Ok(content) => serde_json::from_slice(&content).map_err(|_| Failure::new(STORAGE_FAILED)),
        Err(error) if error.kind() == io::ErrorKind::NotFound => Ok(T::default()),
        Err(error) => Err(storage(error)),
    }
}

pub fn write_json(path: &Path, value: &impl Serialize) -> Result<()> {
    write_private(path, &serde_json::to_vec_pretty(value).expect("the value is plain data")).map_err(storage)
}

/// Checks a release's signature and that it is the one the hub claims. Whether the signer may
/// publish this game is for the caller to decide.
pub fn verify_release(id: &str, game: &Value, release: &Value) -> Result<Manifest> {
    if !game["yanked_at"].is_null() || !release["yanked_at"].is_null() {
        return fail(WITHDRAWN);
    }
    let (Some(text), Some(signature)) = (release["manifest_json"].as_str(), release["manifest_sig"].as_str()) else {
        return fail(INVALID_RELEASE);
    };
    let manifest = Manifest::verify(text, signature).map_err(|problem| {
        eprintln!("release of {id} rejected: {problem:?}");
        let (Problem::Invalid | Problem::WrongSignature) = problem;
        Failure::new(INVALID_RELEASE)
    })?;
    if manifest.game_id != id || release["version_seq"] != manifest.version_seq || release["version"] != manifest.version.as_str() {
        return fail(INVALID_RELEASE);
    }
    Ok(manifest)
}

/// Downloads all missing pieces. Pieces from an earlier attempt are kept if they are right.
pub async fn download(hub: &Connection, artifact: &Artifact, path: &Path, progress: impl Fn(u64) + Send + Sync) -> Result<()> {
    let (file, missing) = {
        let (path, artifact) = (path.to_owned(), artifact.clone());
        blocking(move || prepare(&path, &artifact)).await?
    };
    let file = Arc::new(Mutex::new(file));
    let length = |index: usize| PIECE_SIZE.min(artifact.size - index as u64 * PIECE_SIZE);
    let received = Mutex::new(artifact.size - missing.iter().map(|index| length(*index)).sum::<u64>());
    progress(*lock(&received));

    let target = format!("/api/v1/artifacts/{}", artifact.sha256);
    let pieces = stream::iter(missing).map(|index| {
        let (file, target) = (file.clone(), &target);
        async move {
            let start = index as u64 * PIECE_SIZE;
            let piece = fetch(hub, target, start, length(index), &artifact.piece_sha256[index]).await?;
            blocking(move || {
                let mut file = lock(&file);
                file.seek(SeekFrom::Start(start)).and_then(|_| file.write_all(&piece)).map_err(storage)
            })
            .await?;
            Ok(length(index))
        }
    });
    pieces
        .buffer_unordered(PARALLEL)
        .try_for_each(|length| {
            let mut received = lock(&received);
            *received += length;
            progress(*received);
            std::future::ready(Ok(()))
        })
        .await?;

    let (path, expected) = (path.to_owned(), artifact.sha256.clone());
    blocking(move || {
        lock(&file).sync_all().map_err(storage)?;
        let mut hash = Sha256::new();
        io::copy(&mut fs::File::open(&path).map_err(storage)?, &mut hash).map_err(storage)?;
        if hex(&hash.finalize()) == expected {
            return Ok(());
        }
        let _ = fs::remove_file(&path);
        fail(DAMAGED)
    })
    .await
}

/// Opens the file for a download and finds out which pieces it still needs.
fn prepare(path: &Path, artifact: &Artifact) -> Result<(fs::File, Vec<usize>)> {
    let existed = path.exists();
    let mut file = fs::OpenOptions::new().read(true).write(true).create(true).truncate(false).open(path).map_err(storage)?;
    file.set_len(artifact.size).map_err(storage)?;
    let mut missing = Vec::new();
    let mut buffer = vec![0; PIECE_SIZE as usize];
    for (index, expected) in artifact.piece_sha256.iter().enumerate() {
        let piece = &mut buffer[..PIECE_SIZE.min(artifact.size - index as u64 * PIECE_SIZE) as usize];
        if existed {
            file.read_exact(piece).map_err(storage)?;
        }
        if !existed || hex(&Sha256::digest(&*piece)) != *expected {
            missing.push(index);
        }
    }
    Ok((file, missing))
}

async fn fetch(hub: &Connection, target: &str, start: u64, length: u64, expected: &str) -> Result<Vec<u8>> {
    let mut attempt = 1;
    loop {
        let failure = match hub.get_range(target, start, length).await {
            Ok(piece) if hex(&Sha256::digest(&piece)) == expected => return Ok(piece),
            Ok(_) => Failure::new(DAMAGED),
            Err(failure) => failure,
        };
        let temporary = [DAMAGED, Failure::OFFLINE, "artifact_unavailable", "rate_limited"].contains(&failure.code.as_str());
        if !temporary || attempt == ATTEMPTS {
            return Err(failure);
        }
        tokio::time::sleep(std::time::Duration::from_secs(1 << (attempt - 1))).await;
        attempt += 1;
    }
}

/// Unpacks an archive into a new folder. Only files from the signed list are ever written, each
/// exactly once and with exactly the signed content.
pub fn unpack(archive: &Path, artifact: &Artifact, folder: &Path) -> Result<()> {
    fs::create_dir_all(folder).map_err(storage)?;
    let mut unpacker = Unpacker { folder, missing: artifact.files.iter().map(|file| (file.path.as_str(), file)).collect() };
    let source = io::BufReader::new(fs::File::open(archive).map_err(storage)?);
    let invalid = |_| Failure::new(INVALID_RELEASE);
    match artifact.format {
        Format::Raw => {
            let mut source = source;
            unpacker.write(&artifact.files[0].path, &mut source)?;
        }
        Format::Zip => {
            let mut zip = zip::ZipArchive::new(source).map_err(|_| Failure::new(INVALID_RELEASE))?;
            for index in 0..zip.len() {
                let mut entry = zip.by_index(index).map_err(|_| Failure::new(INVALID_RELEASE))?;
                if entry.is_dir() {
                    continue;
                }
                if !entry.is_file() || entry.is_symlink() {
                    return fail(INVALID_RELEASE);
                }
                let name = entry.name().map_err(|_| Failure::new(INVALID_RELEASE))?.into_owned();
                unpacker.write(&name, &mut entry)?;
            }
        }
        Format::TarGz => {
            let mut tar = tar::Archive::new(flate2::read::GzDecoder::new(source));
            for entry in tar.entries().map_err(invalid)? {
                let mut entry = entry.map_err(invalid)?;
                match entry.header().entry_type() {
                    tar::EntryType::Directory | tar::EntryType::XGlobalHeader => continue,
                    tar::EntryType::Regular => {}
                    _ => return fail(INVALID_RELEASE),
                }
                let name = String::from_utf8(entry.path_bytes().into_owned()).map_err(|_| Failure::new(INVALID_RELEASE))?;
                unpacker.write(name.strip_prefix("./").unwrap_or(&name), &mut entry)?;
            }
        }
    }
    if unpacker.missing.is_empty() { Ok(()) } else { fail(INVALID_RELEASE) }
}

struct Unpacker<'a> {
    folder: &'a Path,
    missing: HashMap<&'a str, &'a File>,
}

impl Unpacker<'_> {
    fn write(&mut self, name: &str, source: &mut impl Read) -> Result<()> {
        let Some(expected) = self.missing.remove(name) else { return fail(INVALID_RELEASE) };
        let path = join(self.folder, &expected.path);
        if let Some(parent) = path.parent() {
            fs::create_dir_all(parent).map_err(storage)?;
        }
        let mut options = fs::OpenOptions::new();
        options.write(true).create_new(true);
        #[cfg(unix)]
        std::os::unix::fs::OpenOptionsExt::mode(&mut options, if expected.executable { 0o755 } else { 0o644 });
        let mut file = options.open(&path).map_err(storage)?;
        let mut hash = Sha256::new();
        let mut left = expected.size;
        let mut buffer = vec![0; 128 << 10];
        loop {
            let count = source.read(&mut buffer).map_err(|_| Failure::new(INVALID_RELEASE))?;
            if count == 0 {
                break;
            }
            // Stops archives that would grow without end.
            left = left.checked_sub(count as u64).ok_or_else(|| Failure::new(INVALID_RELEASE))?;
            hash.update(&buffer[..count]);
            file.write_all(&buffer[..count]).map_err(storage)?;
        }
        if left == 0 && hex(&hash.finalize()) == expected.sha256 { Ok(()) } else { fail(INVALID_RELEASE) }
    }
}

/// Deletes the given files and then every folder that became empty.
fn remove_files(folder: &Path, files: &[String]) {
    for file in files {
        let path = join(folder, file);
        let _ = fs::remove_file(&path);
        for parent in path.ancestors().skip(1).take_while(|parent| parent.starts_with(folder)) {
            if fs::remove_dir(parent).is_err() {
                break;
            }
        }
    }
}

/// Moves what is left of an old version. A file that also exists in the new one stays behind.
fn move_rest(old: &Path, new: &Path) -> io::Result<()> {
    let entries = match fs::read_dir(old) {
        Ok(entries) => entries,
        Err(error) if error.kind() == io::ErrorKind::NotFound => return Ok(()),
        Err(error) => return Err(error),
    };
    for entry in entries {
        let entry = entry?;
        let target = new.join(entry.file_name());
        if fs::symlink_metadata(&target).is_err() {
            fs::rename(entry.path(), &target)?;
        } else if entry.file_type()?.is_dir() && fs::symlink_metadata(&target)?.is_dir() {
            move_rest(&entry.path(), &target)?;
        }
    }
    let _ = fs::remove_dir(old);
    Ok(())
}

#[cfg(test)]
pub mod tests;
