//! Reading and verifying signed release manifests. The app checks everything itself, so that a
//! wrong or manipulated hub cannot make it install something else than the author signed.
//!
//! Follows schemas/release-manifest-v1.schema.json, validation/release-manifest.md, and
//! signing/release-manifest.md in the spec.

use std::collections::{HashMap, HashSet};

use k256::schnorr::{Signature, VerifyingKey};
use serde::Deserialize;
use serde_json::Value;
use sha2::{Digest, Sha256};
use unicode_normalization::UnicodeNormalization;

use crate::keys::from_hex;

pub const PIECE_SIZE: u64 = 4 << 20;
const DOMAIN: &[u8] = b"miese.gg/release-manifest/v1\0";
const MAX_INTEGER: u64 = (1 << 53) - 1;

#[derive(Debug, Clone, Deserialize)]
#[serde(deny_unknown_fields)]
pub struct Manifest {
    manifest_version: u64,
    pub game_id: String,
    pub version: String,
    pub version_seq: u64,
    created_at: String,
    pub signer_pubkey: String,
    changelog_md: String,
    pub artifacts: Vec<Artifact>,
}

#[derive(Debug, Clone, Deserialize)]
#[serde(deny_unknown_fields)]
pub struct Artifact {
    pub os: String,
    pub arch: String,
    filename: String,
    pub format: Format,
    pub size: u64,
    pub sha256: String,
    pub piece_sha256: Vec<String>,
    pub launch: Launch,
    pub files: Vec<File>,
}

#[derive(Debug, Clone, Copy, PartialEq, Deserialize)]
pub enum Format {
    #[serde(rename = "zip")]
    Zip,
    #[serde(rename = "tar.gz")]
    TarGz,
    #[serde(rename = "raw")]
    Raw,
}

#[derive(Debug, Clone, PartialEq, Deserialize, serde::Serialize)]
#[serde(deny_unknown_fields)]
pub struct Launch {
    pub path: String,
    pub args: Vec<String>,
    pub working_dir: String,
}

#[derive(Debug, Clone, Deserialize)]
#[serde(deny_unknown_fields)]
pub struct File {
    pub path: String,
    pub size: u64,
    pub sha256: String,
    pub executable: bool,
}

#[derive(Debug, Clone, Copy, PartialEq)]
pub enum Problem {
    /// Not a manifest in the only accepted spelling.
    Invalid,
    WrongSignature,
}

impl Manifest {
    /// Accepts exactly the canonical text of a valid manifest with its author's signature.
    /// Whether that author is the right one is for the caller to decide.
    pub fn verify(text: &str, signature: &str) -> Result<Self, Problem> {
        let manifest = Self::parse(text).ok_or(Problem::Invalid)?;
        if !manifest.problems().is_empty() {
            return Err(Problem::Invalid);
        }
        manifest.signed_by_author(text, signature).then_some(manifest).ok_or(Problem::WrongSignature)
    }

    /// Signs a new manifest. Returns its canonical text and the signature, or nothing if the
    /// content breaks a rule.
    pub fn sign(content: &Value, key: &crate::keys::Key) -> Option<(String, String)> {
        let text = canonical(content);
        let digest = Sha256::new().chain_update(DOMAIN).chain_update(&text).finalize();
        let signature = key.sign(&digest.into());
        Self::verify(&text, &signature).is_ok().then_some((text, signature))
    }

    fn signed_by_author(&self, text: &str, signature: &str) -> bool {
        let digest = Sha256::new().chain_update(DOMAIN).chain_update(text).finalize();
        let check = || {
            let key = VerifyingKey::from_bytes(&from_hex(&self.signer_pubkey)?).ok()?;
            let signature = Signature::try_from(from_hex(signature).filter(|_| is_hex(signature, 128))?.as_slice()).ok()?;
            key.verify_raw(&digest, &signature).ok()
        };
        check().is_some()
    }

    /// Applies the schema. Comparing with the canonical form also rejects duplicate keys, which
    /// would otherwise be dropped silently.
    fn parse(text: &str) -> Option<Self> {
        let value: Value = serde_json::from_str(text).ok()?;
        (canonical(&value) == text).then(|| Self::from_value(value)).flatten()
    }

    fn from_value(value: Value) -> Option<Self> {
        let manifest: Self = serde_json::from_value(value).ok()?;
        manifest.fits_schema().then_some(manifest)
    }

    fn fits_schema(&self) -> bool {
        self.manifest_version == 1
            && (self.game_id == "@miese-client" || is_slug(&self.game_id))
            && is_version(&self.version)
            && (1..=MAX_INTEGER).contains(&self.version_seq)
            && is_time(&self.created_at)
            && is_hex(&self.signer_pubkey, 64)
            && self.changelog_md.chars().count() <= 100_000
            && !self.artifacts.is_empty()
            && self.artifacts.iter().all(Artifact::fits_schema)
    }

    /// Returns the labels of all broken rules between values, each once.
    fn problems(&self) -> Vec<&'static str> {
        let mut problems = Vec::new();
        let mut reject = |found: bool, label| {
            if found && !problems.contains(&label) {
                problems.push(label);
            }
        };
        let mut targets = HashSet::new();
        for artifact in &self.artifacts {
            reject(!targets.insert((&artifact.os, &artifact.arch)), "duplicate_artifact_target");
            let mut files = HashMap::new();
            let mut keys = HashSet::new();
            for file in &artifact.files {
                if files.contains_key(file.path.as_str()) {
                    reject(true, "duplicate_file_path");
                    continue;
                }
                files.insert(file.path.as_str(), file);
                reject(!is_portable(&file.path), "nonportable_file_path");
                reject(!keys.insert(portable_key(&file.path)), "case_insensitive_file_collision");
            }
            let inside_a_file = |key: &String| key.match_indices('/').any(|(at, _)| keys.contains(&key[..at]));
            reject(keys.iter().any(inside_a_file), "file_directory_conflict");

            let launch = files.get(artifact.launch.path.as_str());
            reject(launch.is_none(), "launch_file_missing");
            reject(launch.is_some_and(|file| !file.executable), "launch_not_executable");
            let folder = format!("{}/", artifact.launch.working_dir);
            let exists = artifact.launch.working_dir == "." || files.keys().any(|path| path.starts_with(&folder));
            reject(!exists, "working_directory_missing");

            if artifact.format == Format::Raw {
                if let [only] = &artifact.files[..] {
                    reject(artifact.launch.path != only.path, "raw_launch_mismatch");
                    reject(artifact.size != only.size, "raw_size_mismatch");
                    reject(artifact.sha256 != only.sha256, "raw_hash_mismatch");
                } else {
                    reject(true, "raw_file_count");
                }
            }
            if artifact.piece_sha256.len() as u64 != artifact.size.div_ceil(PIECE_SIZE) {
                reject(true, "piece_count_mismatch");
            } else if let [only] = &artifact.piece_sha256[..] {
                reject(*only != artifact.sha256, "piece_hash_mismatch");
            }
        }
        problems
    }
}

impl Artifact {
    fn fits_schema(&self) -> bool {
        ["windows", "linux", "macos"].contains(&self.os.as_str())
            && ["x86_64", "aarch64"].contains(&self.arch.as_str())
            && (1..=255).contains(&self.filename.chars().count())
            && !self.filename.contains(|c: char| c < ' ' || c == '/' || c == '\\')
            && (1..=MAX_INTEGER).contains(&self.size)
            && is_hex(&self.sha256, 64)
            && !self.piece_sha256.is_empty()
            && self.piece_sha256.iter().all(|hash| is_hex(hash, 64))
            && is_relative(&self.launch.path)
            && (self.launch.working_dir == "." || is_relative(&self.launch.working_dir))
            && self.launch.args.len() <= 64
            && self.launch.args.iter().all(|argument| argument.chars().count() <= 1024)
            && !self.files.is_empty()
            && self.files.iter().all(|file| is_relative(&file.path) && file.size <= MAX_INTEGER && is_hex(&file.sha256, 64))
    }
}

pub fn is_hex(text: &str, length: usize) -> bool {
    text.len() == length && text.bytes().all(|byte| matches!(byte, b'0'..=b'9' | b'a'..=b'f'))
}

fn is_slug(text: &str) -> bool {
    text.len() <= 64
        && text.split('-').all(|part| !part.is_empty() && part.bytes().all(|byte| byte.is_ascii_lowercase() || byte.is_ascii_digit()))
}

fn is_version(text: &str) -> bool {
    text.len() <= 64
        && text.starts_with(|c: char| c.is_ascii_alphanumeric())
        && text.bytes().all(|byte| byte.is_ascii_alphanumeric() || b"._+-".contains(&byte))
}

/// Accepts UTC times such as 2026-12-22T18:00:00.123Z.
fn is_time(text: &str) -> bool {
    let Some((date, fraction)) = text.strip_suffix('Z').and_then(|rest| rest.split_at_checked(19)) else { return false };
    let shape_fits =
        date.bytes().zip(b"0000-00-00T00:00:00").all(|(byte, shape)| if *shape == b'0' { byte.is_ascii_digit() } else { byte == *shape });
    let digits = fraction.strip_prefix('.').is_some_and(|digits| !digits.is_empty() && digits.bytes().all(|byte| byte.is_ascii_digit()));
    if !shape_fits || !(fraction.is_empty() || digits) {
        return false;
    }
    let number = |at: usize| date[at..at + 2].parse::<u32>().unwrap_or(99);
    let year = date[..4].parse::<u32>().unwrap_or(0);
    let leap = year % 4 == 0 && (year % 100 != 0 || year % 400 == 0);
    let days = match number(5) {
        2 => 28 + u32::from(leap),
        4 | 6 | 9 | 11 => 30,
        1..=12 => 31,
        _ => 0,
    };
    (1..=days).contains(&number(8)) && number(11) < 24 && number(14) < 60 && number(17) < 60
}

pub fn is_relative(path: &str) -> bool {
    let bytes = path.as_bytes();
    let drive = bytes.len() >= 2 && bytes[0].is_ascii_alphabetic() && bytes[1] == b':';
    path.chars().count() <= 512
        && !drive
        && !path.contains(|c: char| c < ' ' || c == '\\')
        && path.split('/').all(|part| !part.is_empty() && part != "." && part != "..")
}

/// Is equal for paths that some file systems treat as the same.
pub fn portable_key(path: &str) -> String {
    caseless::default_case_fold_str(&path.nfc().collect::<String>())
}

/// Tells whether every part of the path is a usable file name on all systems.
pub fn is_portable(path: &str) -> bool {
    path.split('/').all(|part| !part.contains(['<', '>', ':', '"', '|', '?', '*']) && !part.ends_with(['.', ' ']) && !is_reserved(part))
}

/// Tells whether Windows reserves this name for a device.
pub fn is_reserved(name: &str) -> bool {
    let stem = name.split('.').next().unwrap_or_default().trim_end_matches(' ').to_uppercase();
    let numbered = ["COM", "LPT"].iter().filter_map(|device| stem.strip_prefix(device)).any(|rest| {
        let mut characters = rest.chars();
        characters.next().is_some_and(|digit| "123456789¹²³".contains(digit)) && characters.next().is_none()
    });
    numbered || ["CON", "PRN", "AUX", "NUL", "CONIN$", "CONOUT$"].contains(&stem.as_str())
}

/// The RFC 8785 form. Manifests have only integers and ASCII field names, so the difficult parts
/// of that standard do not occur; any other number fails the schema.
fn canonical(value: &Value) -> String {
    match value {
        Value::Object(fields) => {
            let mut names: Vec<&String> = fields.keys().collect();
            names.sort();
            let fields: Vec<String> =
                names.iter().map(|name| format!("{}:{}", Value::from(name.as_str()), canonical(&fields[*name]))).collect();
            format!("{{{}}}", fields.join(","))
        }
        Value::Array(items) => format!("[{}]", items.iter().map(canonical).collect::<Vec<_>>().join(",")),
        // serde_json escapes text exactly as the standard requires.
        other => other.to_string(),
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    fn cases(text: &str) -> Vec<Value> {
        let file: Value = serde_json::from_str(text).unwrap();
        let cases = file["cases"].as_array().unwrap().clone();
        assert!(!cases.is_empty());
        cases
    }

    #[test]
    fn follows_the_shared_structure_cases() {
        for case in cases(include_str!("../../../spec/protocol/test-vectors/release-manifest-v1.json")) {
            let parsed = Manifest::from_value(case["manifest"].clone());
            assert_eq!(Value::from(parsed.is_some()), case["valid"], "{}", case["name"]);
        }
    }

    #[test]
    fn follows_the_shared_rules_between_values() {
        for case in cases(include_str!("../../../spec/protocol/test-vectors/release-manifest-semantics-v1.json")) {
            let manifest = Manifest::from_value(case["manifest"].clone()).unwrap_or_else(|| panic!("{}", case["name"]));
            assert_eq!(Value::from(manifest.problems()), case["expected_errors"], "{}", case["name"]);
        }
    }

    #[test]
    fn follows_the_shared_signature_cases() {
        for case in cases(include_str!("../../../spec/protocol/test-vectors/release-manifest-signing-v1.json")) {
            assert_eq!(canonical(&case["manifest"]), case["canonical_json"].as_str().unwrap(), "{}", case["name"]);
            let result = Manifest::verify(case["submitted_json"].as_str().unwrap(), case["signature_hex"].as_str().unwrap());
            // The expected key is an input of these cases; in the app the author check does this.
            let right_key = result.as_ref().is_ok_and(|manifest| case["public_key_hex"] == manifest.signer_pubkey.as_str());
            assert_eq!(Value::from(right_key), case["valid"], "{}: {:?}", case["name"], result.err());
        }
    }

    #[test]
    fn checks_times() {
        for text in ["2026-12-22T18:00:00Z", "2024-02-29T23:59:59.123456Z"] {
            assert!(is_time(text), "{text}");
        }
        for text in [
            "",
            "Z",
            "2026-02-29T00:00:00Z",
            "2026-13-01T00:00:00Z",
            "2026-12-22T24:00:00Z",
            "2026-12-22T18:00:00.Z",
            "2026-12-22T18:00:00+01:00",
            "2026-12-22 18:00:00Z",
            "２026-12-22T18:00Z",
        ] {
            assert!(!is_time(text), "{text}");
        }
    }
}
