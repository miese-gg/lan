//! Publishing: packing the author's builds, uploading them, and signing the release.

use std::collections::HashSet;
use std::fs;
use std::io::{self, BufWriter, Read, Seek, SeekFrom};
use std::path::{Path, PathBuf};
use std::pin::pin;
use std::sync::Arc;
use std::sync::atomic::{AtomicU64, Ordering};
use std::time::Duration;

use flate2::Compression;
use flate2::write::GzEncoder;
use reqwest::Method;
use serde::{Deserialize, Serialize};
use serde_json::{Value, json};
use sha2::{Digest, Sha256};
use zip::write::SimpleFileOptions;

use crate::account::{Connection, blocking};
use crate::games::storage;
use crate::hub::{Body, Failure};
use crate::keys::hex;
use crate::manifest::{Manifest, PIECE_SIZE, is_portable, is_relative, portable_key};

/// Every hub accepts chunks of this size.
const CHUNK: u64 = 16 << 20;
const ATTEMPTS: u32 = 4;

const NO_FILES: &str = "build_empty";
const LINKS: &str = "build_links";
const NAMES: &str = "build_names";
const NO_PROGRAM: &str = "build_no_program";
const CHANGED: &str = "build_changed";

/// Files that systems create on their own and nobody wants to publish. macOS also adds files that
/// start with "._", which would break the signature of an app.
const JUNK: [&str; 3] = [".DS_Store", "Thumbs.db", "desktop.ini"];

type Result<T> = std::result::Result<T, Failure>;

fn fail<T>(code: &str) -> Result<T> {
    Err(Failure::new(code))
}

/// A folder with a finished game for one system.
#[derive(Debug, Clone)]
pub struct Build {
    pub folder: PathBuf,
    os: System,
    files: Vec<BuildFile>,
}

#[derive(Debug, Clone)]
struct BuildFile {
    /// Relative, with forward slashes.
    path: String,
    size: u64,
    executable: bool,
}

#[derive(Debug, Clone, Copy, PartialEq, Deserialize)]
#[serde(rename_all = "lowercase")]
pub enum System {
    Windows,
    Linux,
    MacOs,
}

impl System {
    /// The systems a build is offered for. Programs for macOS usually contain both kinds.
    fn targets(self) -> &'static [(&'static str, &'static str)] {
        match self {
            System::Windows => &[("windows", "x86_64")],
            System::Linux => &[("linux", "x86_64")],
            System::MacOs => &[("macos", "aarch64"), ("macos", "x86_64")],
        }
    }
}

/// The usual kind of archive for each system. A tar.gz keeps programs executable.
#[derive(Debug, Clone, Copy, PartialEq)]
pub enum Format {
    Zip,
    TarGz,
}

impl Format {
    fn of(os: System) -> Self {
        if os == System::Windows { Self::Zip } else { Self::TarGz }
    }

    fn name(self) -> &'static str {
        match self {
            Self::Zip => "zip",
            Self::TarGz => "tar.gz",
        }
    }

    fn mime(self) -> &'static str {
        match self {
            Self::Zip => "application/zip",
            Self::TarGz => "application/gzip",
        }
    }
}

/// What the interface shows about a chosen folder.
#[derive(Debug, PartialEq, Serialize)]
pub struct BuildSummary {
    pub folder: String,
    pub files: usize,
    pub size: u64,
    /// Files that can start the game, the most likely one first.
    pub programs: Vec<String>,
}

impl Build {
    pub fn read(folder: PathBuf, os: System) -> Result<Self> {
        let mut files = Vec::new();
        collect(&folder, "", &mut files)?;
        if files.is_empty() {
            return fail(NO_FILES);
        }
        // Always the same order, so that the same build always gives the same archive.
        files.sort_by(|a, b| a.path.cmp(&b.path));
        let mut keys = HashSet::new();
        let usable = |file: &BuildFile| is_relative(&file.path) && is_portable(&file.path);
        if !files.iter().all(|file| usable(file) && keys.insert(portable_key(&file.path))) {
            return fail(NAMES);
        }
        let build = Self { folder, os, files };
        if build.programs().is_empty() { fail(NO_PROGRAM) } else { Ok(build) }
    }

    pub fn summary(&self) -> BuildSummary {
        BuildSummary {
            folder: self.folder.display().to_string(),
            files: self.files.len(),
            size: self.files.iter().map(|file| file.size).sum(),
            programs: self.programs(),
        }
    }

    fn programs(&self) -> Vec<String> {
        let mut found: Vec<&BuildFile> = self
            .files
            .iter()
            .filter(|file| match self.os {
                System::Windows => file.path.to_lowercase().ends_with(".exe"),
                System::Linux => file.executable && !file.path.contains(".so"),
                System::MacOs => file.executable && file.path.contains(".app/Contents/MacOS/"),
            })
            .collect();
        // Programs near the top and large ones are more likely the game than a helper.
        found.sort_by_key(|file| (file.path.matches('/').count(), std::cmp::Reverse(file.size)));
        found.iter().map(|file| file.path.clone()).collect()
    }
}

fn collect(folder: &Path, prefix: &str, files: &mut Vec<BuildFile>) -> Result<()> {
    for entry in fs::read_dir(folder).map_err(storage)? {
        let entry = entry.map_err(storage)?;
        let Ok(name) = entry.file_name().into_string() else { return fail(NAMES) };
        let path = format!("{prefix}{name}");
        // Does not follow links.
        let details = entry.metadata().map_err(storage)?;
        if details.is_dir() {
            collect(&entry.path(), &format!("{path}/"), files)?;
        } else if !details.is_file() {
            return fail(LINKS);
        } else if !JUNK.contains(&name.as_str()) && !name.starts_with("._") {
            files.push(BuildFile { path, size: details.len(), executable: is_program(&entry.path())? });
        }
    }
    Ok(())
}

/// Looks at the content, because Windows does not mark programs for other systems.
fn is_program(path: &Path) -> Result<bool> {
    let mut start = [0; 4];
    let mut file = fs::File::open(path).map_err(storage)?;
    let length = file.read(&mut start).map_err(storage)?;
    let start = &start[..length];
    let mac = [[0xcf, 0xfa, 0xed, 0xfe], [0xca, 0xfe, 0xba, 0xbe], [0xce, 0xfa, 0xed, 0xfe]];
    Ok(start.starts_with(b"\x7fELF") || start.starts_with(b"#!") || start.starts_with(b"MZ") || mac.iter().any(|magic| start == magic))
}

#[derive(Debug, Clone, PartialEq, Serialize)]
#[serde(tag = "step", rename_all = "lowercase")]
pub enum Progress {
    Packing {
        done: u64,
        size: u64,
    },
    Uploading {
        sent: u64,
        size: u64,
    },
    /// The hub checks the files and the release appears.
    Finishing,
}

pub struct NewRelease<'a> {
    pub game_id: &'a str,
    pub version: &'a str,
    pub notes: &'a str,
    /// Builds with the program that starts each.
    pub builds: Vec<(Build, String)>,
}

/// Packs, uploads, signs, and publishes. `folder` is for temporary archives.
pub async fn publish(hub: &Connection, folder: &Path, new: NewRelease<'_>, progress: impl Fn(Progress)) -> Result<Value> {
    if new.builds.is_empty() {
        return fail(NO_FILES);
    }
    let game = hub.get(&format!("/api/v1/games/{}", new.game_id)).await?;
    fs::create_dir_all(folder).map_err(storage)?;
    let size = new.builds.iter().flat_map(|(build, _)| &build.files).map(|file| file.size).sum();
    let done = Arc::new(AtomicU64::new(0));
    let mut packed = Vec::new();
    for (build, program) in new.builds {
        let archive = folder.join(format!("{}.tmp", hex(&crate::keys::random::<8>())));
        let counter = done.clone();
        let mut work = pin!(blocking(move || Packed::create(build, &program, archive, &counter)));
        packed.push(loop {
            progress(Progress::Packing { done: done.load(Ordering::Relaxed), size });
            tokio::select! {
                result = &mut work => break result?,
                () = tokio::time::sleep(Duration::from_millis(100)) => {}
            }
        });
    }

    let size: u64 = packed.iter().map(|packed| packed.size).sum();
    let mut before = 0;
    for packed in &packed {
        upload(hub, &packed.archive, packed.format, packed.size, &packed.sha256, |sent| {
            progress(Progress::Uploading { sent: before + sent, size })
        })
        .await?;
        before += packed.size;
    }

    progress(Progress::Finishing);
    let content = json!({
        "manifest_version": 1,
        "game_id": new.game_id,
        "version": new.version,
        "version_seq": game["next_version_seq"],
        "created_at": utc_now(),
        "signer_pubkey": hub.key().public_hex(),
        "changelog_md": new.notes,
        "artifacts": packed.iter().flat_map(|packed| packed.describe(new.game_id, new.version)).collect::<Vec<_>>(),
    });
    let (manifest, signature) = Manifest::sign(&content, hub.key()).ok_or_else(|| Failure::new("invalid_request"))?;
    let request = json!({ "manifest_json": manifest, "manifest_sig": signature });
    // Repeating exactly the same release is safe: the hub returns the one it already has.
    let target = format!("/api/v1/games/{}/releases", new.game_id);
    retry(|| hub.change(Method::POST, &target, Body::Json(&request))).await
}

/// Repeats something that failed only because of the connection.
async fn retry<T, F: Future<Output = Result<T>>>(work: impl Fn() -> F) -> Result<T> {
    let mut attempt = 1;
    loop {
        match work().await {
            Err(failure) if failure.code == Failure::OFFLINE && attempt < ATTEMPTS => {
                tokio::time::sleep(std::time::Duration::from_secs(1 << (attempt - 1))).await;
                attempt += 1;
            }
            result => return result,
        }
    }
}

/// An archive that is ready for upload. It is deleted when it is no longer needed.
struct Packed {
    archive: PathBuf,
    format: Format,
    size: u64,
    sha256: String,
    pieces: Vec<String>,
    files: Vec<Value>,
    program: String,
    targets: &'static [(&'static str, &'static str)],
}

impl Drop for Packed {
    fn drop(&mut self) {
        let _ = fs::remove_file(&self.archive);
    }
}

impl Packed {
    fn create(build: Build, program: &str, archive: PathBuf, done: &AtomicU64) -> Result<Self> {
        if !build.programs().iter().any(|known| known == program) {
            return fail(NO_PROGRAM);
        }
        // From here on, the archive is deleted even if something fails.
        let mut packed = Self {
            archive,
            format: Format::of(build.os),
            size: 0,
            sha256: String::new(),
            pieces: Vec::new(),
            files: Vec::new(),
            program: program.to_owned(),
            targets: build.os.targets(),
        };
        let target = fs::File::create_new(&packed.archive).map_err(storage)?;
        let mut writer = Writer::new(packed.format, BufWriter::new(target));
        for file in &build.files {
            let executable = file.executable || file.path == program;
            let (size, sha256) = writer.add(&build.folder, file, executable, done)?;
            packed.files.push(json!({ "path": file.path, "size": size, "sha256": sha256, "executable": executable }));
        }
        let target = writer.finish()?.into_inner().map_err(|error| storage(error.into_error()))?;
        target.sync_all().map_err(storage)?;
        drop(target);
        (packed.size, packed.sha256, packed.pieces) = measure(&packed.archive).map_err(storage)?;
        Ok(packed)
    }

    fn describe(&self, game_id: &str, version: &str) -> Vec<Value> {
        let describe = |(os, arch): &(&str, &str)| {
            json!({
                "os": os,
                "arch": arch,
                "filename": format!("{game_id}-{version}-{os}.{}", self.format.name()),
                "format": self.format.name(),
                "size": self.size,
                "sha256": self.sha256,
                "piece_sha256": self.pieces,
                "launch": { "path": self.program, "args": [], "working_dir": "." },
                "files": self.files,
            })
        };
        self.targets.iter().map(describe).collect()
    }

    #[cfg(test)]
    fn chunk(&self, offset: u64) -> io::Result<Vec<u8>> {
        chunk(&self.archive, offset)
    }
}

/// Returns the size, the hash, and the hashes of all pieces of an archive.
pub fn measure(archive: &Path) -> io::Result<(u64, String, Vec<String>)> {
    let mut file = fs::File::open(archive)?;
    let (mut size, mut whole, mut pieces) = (0, Sha256::new(), Vec::new());
    loop {
        let mut piece = Vec::new();
        (&mut file).take(PIECE_SIZE).read_to_end(&mut piece)?;
        if piece.is_empty() {
            return Ok((size, hex(&whole.finalize()), pieces));
        }
        whole.update(&piece);
        size += piece.len() as u64;
        pieces.push(hex(&Sha256::digest(&piece)));
    }
}

fn chunk(archive: &Path, offset: u64) -> io::Result<Vec<u8>> {
    let mut file = fs::File::open(archive)?;
    file.seek(SeekFrom::Start(offset))?;
    let mut chunk = Vec::new();
    file.take(CHUNK).read_to_end(&mut chunk)?;
    Ok(chunk)
}

enum Writer {
    Zip(Box<zip::ZipWriter<BufWriter<fs::File>>>),
    TarGz(Box<tar::Builder<GzEncoder<BufWriter<fs::File>>>>),
}

impl Writer {
    fn new(format: Format, target: BufWriter<fs::File>) -> Self {
        match format {
            Format::Zip => Self::Zip(Box::new(zip::ZipWriter::new(target))),
            Format::TarGz => Self::TarGz(Box::new(tar::Builder::new(GzEncoder::new(target, Compression::default())))),
        }
    }

    /// Adds a file and returns its size and hash. Archives contain no times, so that the same build
    /// always gives the same archive and uploads can continue.
    fn add(&mut self, folder: &Path, file: &BuildFile, executable: bool, done: &AtomicU64) -> Result<(u64, String)> {
        let path = file.path.split('/').fold(folder.to_owned(), |path, part| path.join(part));
        let mut source = Measured { file: fs::File::open(path).map_err(storage)?, size: 0, hash: Sha256::new(), done };
        let mode = if executable { 0o755 } else { 0o644 };
        match self {
            Self::Zip(zip) => {
                let options = SimpleFileOptions::default()
                    .last_modified_time(zip::DateTime::default())
                    .unix_permissions(mode)
                    .large_file(file.size > u64::from(u32::MAX) / 2);
                zip.start_file(file.path.as_str(), options).map_err(zip_failed)?;
                io::copy(&mut source, zip).map_err(storage)?;
            }
            Self::TarGz(tar) => {
                let mut header = tar::Header::new_gnu();
                header.set_size(file.size);
                header.set_mode(mode);
                tar.append_data(&mut header, &file.path, &mut source).map_err(storage)?;
            }
        }
        // Someone may still be exporting the game into this folder.
        if source.size == file.size { Ok((source.size, hex(&source.hash.finalize()))) } else { fail(CHANGED) }
    }

    fn finish(self) -> Result<BufWriter<fs::File>> {
        match self {
            Self::Zip(zip) => zip.finish().map_err(zip_failed),
            Self::TarGz(tar) => tar.into_inner().and_then(GzEncoder::finish).map_err(storage),
        }
    }
}

/// Measures a file while it is read.
struct Measured<'a> {
    file: fs::File,
    size: u64,
    hash: Sha256,
    done: &'a AtomicU64,
}

impl Read for Measured<'_> {
    fn read(&mut self, buffer: &mut [u8]) -> io::Result<usize> {
        let count = self.file.read(buffer)?;
        self.size += count as u64;
        self.hash.update(&buffer[..count]);
        self.done.fetch_add(count as u64, Ordering::Relaxed);
        Ok(count)
    }
}

fn zip_failed(error: zip::result::ZipError) -> Failure {
    match error {
        zip::result::ZipError::Io(error) => storage(error),
        _ => Failure::new(NAMES),
    }
}

/// Uploads an archive, or the rest of it if an earlier attempt was interrupted.
pub async fn upload(hub: &Connection, archive: &Path, format: Format, size: u64, sha256: &str, progress: impl Fn(u64)) -> Result<()> {
    let declaration = json!({
        "expected_sha256": sha256,
        "expected_size": size,
        // The hub compares this when an upload continues, so it must not depend on the version.
        "filename": format!("{}.{}", &sha256[..16], format.name()),
        "mime": format.mime(),
    });
    let mut upload = retry(|| hub.change(Method::POST, "/api/v1/artifact-uploads", Body::Json(&declaration))).await?;
    if upload["status"] == "complete" {
        progress(size);
        return Ok(());
    }
    let id = upload["upload_id"].as_str().filter(|id| id.chars().all(|c| c.is_ascii_alphanumeric() || "-_".contains(c)));
    let target = format!("/api/v1/artifact-uploads/{}", id.ok_or_else(|| Failure::new(Failure::NOT_A_HUB))?);
    let mut failures = 0;
    loop {
        let offset = upload["offset"].as_u64().ok_or_else(|| Failure::new(Failure::NOT_A_HUB))?;
        progress(offset);
        if offset >= size {
            break;
        }
        let content = chunk(archive, offset).map_err(storage)?;
        upload = match hub.change(Method::PATCH, &target, Body::Chunk { offset, content }).await {
            Ok(status) => {
                failures = 0;
                status
            }
            // Perhaps only the answer got lost. The hub knows how much has arrived.
            Err(failure) if [Failure::OFFLINE, "upload_offset_mismatch"].contains(&failure.code.as_str()) && failures < ATTEMPTS => {
                failures += 1;
                retry(|| hub.get(&target)).await?
            }
            Err(failure) => return Err(failure),
        };
    }
    let complete = format!("{target}/complete");
    retry(|| hub.change(Method::POST, &complete, Body::Nothing)).await.map(drop)
}

/// The current time as manifests spell it, such as 2026-12-27T18:00:00Z.
fn utc_now() -> String {
    let seconds = std::time::SystemTime::now().duration_since(std::time::UNIX_EPOCH).map_or(0, |time| time.as_secs());
    format_utc(seconds)
}

fn format_utc(seconds: u64) -> String {
    // Counts days in 400-year cycles that start in March, so that leap days come last.
    let days = seconds / 86_400 + 719_468;
    let (cycle, day) = (days / 146_097, days % 146_097);
    let year = (day - day / 1_460 + day / 36_524 - day / 146_096) / 365;
    let day = day - (365 * year + year / 4 - year / 100);
    let month = (5 * day + 2) / 153;
    let day = day - (153 * month + 2) / 5 + 1;
    let (month, next_year) = if month < 10 { (month + 3, 0) } else { (month - 9, 1) };
    let (hour, minute, second) = (seconds / 3600 % 24, seconds / 60 % 60, seconds % 60);
    format!("{:04}-{month:02}-{day:02}T{hour:02}:{minute:02}:{second:02}Z", year + cycle * 400 + next_year)
}

#[cfg(test)]
mod tests;
