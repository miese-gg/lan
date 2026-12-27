//! The user's key: creating it, signing with it, and its password-protected backup (NIP-49).

use bech32::primitives::decode::CheckedHrpstring;
use bech32::{Bech32, Hrp};
use chacha20poly1305::XChaCha20Poly1305;
use chacha20poly1305::aead::{Aead, KeyInit, Payload};
use k256::schnorr::SigningKey;
use unicode_normalization::UnicodeNormalization;
use zeroize::Zeroizing;

const PREFIX: &str = "ncryptsec";
const VERSION: u8 = 2;
/// 256 MB of memory for about a second: slow for someone who guesses, fine for one unlock.
const COST: u8 = 18;
/// Limits from auth/registration.md in the spec.
const ACCEPTED_COSTS: std::ops::RangeInclusive<u8> = 16..=22;
/// The key never left this app unprotected.
const HANDLED_SECURELY: u8 = 1;
const PAYLOAD_LENGTH: usize = 1 + 1 + 16 + 24 + 1 + 48;

pub struct Key(SigningKey);

#[derive(Debug, PartialEq)]
pub enum BackupError {
    /// Not a complete backup with supported settings.
    Invalid,
    WrongPassword,
}

/// Random bytes from the operating system. Without them no key would be safe.
pub fn random<const N: usize>() -> [u8; N] {
    let mut bytes = [0; N];
    getrandom::fill(&mut bytes).expect("the system has no secure random numbers");
    bytes
}

pub fn hex(bytes: &[u8]) -> String {
    bytes.iter().map(|byte| format!("{byte:02x}")).collect()
}

pub fn from_hex(text: &str) -> Option<Zeroizing<Vec<u8>>> {
    if !text.is_ascii() || text.len() % 2 != 0 {
        return None;
    }
    let bytes = (0..text.len()).step_by(2).map(|at| u8::from_str_radix(&text[at..at + 2], 16).ok());
    bytes.collect::<Option<Vec<u8>>>().map(Zeroizing::new)
}

impl Key {
    pub fn generate() -> Self {
        loop {
            // Practically every number is a valid key; the loop covers the rest.
            let secret = Zeroizing::new(random::<32>());
            if let Some(key) = Self::from_bytes(&*secret) {
                return key;
            }
        }
    }

    fn from_bytes(secret: &[u8]) -> Option<Self> {
        SigningKey::from_bytes(secret).ok().map(Self)
    }

    /// Reads the form that is kept in the system's password store.
    pub fn from_secret_hex(text: &str) -> Option<Self> {
        Self::from_bytes(&from_hex(text)?)
    }

    pub fn secret_hex(&self) -> Zeroizing<String> {
        let secret = Zeroizing::new(self.0.to_bytes());
        Zeroizing::new(hex(&secret))
    }

    pub fn public_hex(&self) -> String {
        hex(&self.0.verifying_key().to_bytes())
    }

    /// Signs a 32-byte digest with BIP-340.
    pub fn sign(&self, digest: &[u8; 32]) -> String {
        let signature = self.0.sign_raw(digest, &random()).expect("signing a digest cannot fail");
        hex(&signature.to_bytes())
    }

    /// Protects the key with a password. Takes about a second.
    pub fn to_backup(&self, password: &str) -> String {
        self.to_backup_with(password, COST)
    }

    fn to_backup_with(&self, password: &str, cost: u8) -> String {
        let salt = random::<16>();
        let nonce = random::<24>();
        let secret = Zeroizing::new(self.0.to_bytes());
        let encrypted = cipher(password, &salt, cost)
            .encrypt(&nonce.into(), Payload { msg: &secret, aad: &[HANDLED_SECURELY] })
            .expect("encrypting 32 bytes cannot fail");
        let mut payload = vec![VERSION, cost];
        payload.extend(salt);
        payload.extend(nonce);
        payload.push(HANDLED_SECURELY);
        payload.extend(encrypted);
        bech32::encode::<Bech32>(Hrp::parse_unchecked(PREFIX), &payload).expect("the length is fixed")
    }

    /// Opens a backup. Takes about a second.
    pub fn from_backup(backup: &str, password: &str) -> Result<Self, BackupError> {
        let parsed = CheckedHrpstring::new::<Bech32>(backup).map_err(|_| BackupError::Invalid)?;
        let payload: Vec<u8> = parsed.byte_iter().collect();
        if parsed.hrp() != Hrp::parse_unchecked(PREFIX) || payload.len() != PAYLOAD_LENGTH {
            return Err(BackupError::Invalid);
        }
        let (cost, salt, nonce) = (payload[1], &payload[2..18], &payload[18..42]);
        if payload[0] != VERSION || !ACCEPTED_COSTS.contains(&cost) || payload[42] > 2 {
            return Err(BackupError::Invalid);
        }
        let secret = cipher(password, salt, cost)
            .decrypt(nonce.into(), Payload { msg: &payload[43..], aad: &payload[42..43] })
            .map(Zeroizing::new)
            .map_err(|_| BackupError::WrongPassword)?;
        Self::from_bytes(&secret).ok_or(BackupError::Invalid)
    }
}

fn cipher(password: &str, salt: &[u8], cost: u8) -> XChaCha20Poly1305 {
    // The same password typed on another system must give the same bytes.
    let password = Zeroizing::new(password.nfkc().collect::<String>());
    let settings = scrypt::Params::new(cost, 8, 1, 32).expect("the cost is checked");
    let mut key = Zeroizing::new([0; 32]);
    scrypt::scrypt(password.as_bytes(), salt, &settings, &mut *key).expect("the length is valid");
    XChaCha20Poly1305::new((&*key).into())
}

#[cfg(test)]
mod tests {
    use super::*;

    // From NIP-49. The spec uses the same key in its registration example.
    const OFFICIAL: &str = "ncryptsec1qgg9947rlpvqu76pj5ecreduf9jxhselq2nae2kghhvd5g7dgjtcxfqtd67p9m0w57lspw8gsq6yphnm8623nsl8xn9j4jdzz84zm3frztj3z7s35vpzmqf6ksu8r89qk5z2zxfmu5gv8th8wclt0h4p";
    const OFFICIAL_SECRET: &str = "3501454135014541350145413501453fefb02227e449e57cf4d3a3ce05378683";
    const OFFICIAL_PUBLIC: &str = "672a31bfc59d3f04548ec9b7daeeba2f61814e8ccc40448045007f5479f693a3";

    #[test]
    fn opens_the_official_backup() {
        let key = Key::from_backup(OFFICIAL, "nostr").unwrap();
        assert_eq!(*key.secret_hex(), OFFICIAL_SECRET);
        assert_eq!(key.public_hex(), OFFICIAL_PUBLIC);
        assert_eq!(Key::from_backup(OFFICIAL, "Nostr").err(), Some(BackupError::WrongPassword));
    }

    #[test]
    fn opens_its_own_backup_however_the_password_was_composed() {
        let key = Key::generate();
        let backup = key.to_backup_with("Hütte ÅΩ", 16);
        assert_ne!(backup, key.to_backup_with("Hütte ÅΩ", 16), "salt and nonce must differ");
        let opened = Key::from_backup(&backup, "Hu\u{308}tte \u{212b}\u{2126}").unwrap();
        assert_eq!(opened.public_hex(), key.public_hex());
    }

    #[test]
    fn rejects_damaged_backups() {
        let damaged = OFFICIAL.replace("h4p", "h4q");
        for text in ["", "ncryptsec1", "nsec1vl029mgpspedva04g90vltkh6fvh240zqtv9k0t9af8935ke9laqsnlfe5", damaged.as_str()] {
            assert_eq!(Key::from_backup(text, "nostr").err(), Some(BackupError::Invalid), "{text}");
        }
    }

    #[test]
    fn signatures_are_valid() {
        let key = Key::generate();
        let signature = from_hex(&key.sign(&[7; 32])).unwrap();
        let signature = k256::schnorr::Signature::try_from(signature.as_slice()).unwrap();
        key.0.verifying_key().verify_raw(&[7; 32], &signature).unwrap();
        assert!(key.0.verifying_key().verify_raw(&[8; 32], &signature).is_err());
    }

    #[test]
    fn stored_form_round_trips() {
        let key = Key::generate();
        assert_eq!(Key::from_secret_hex(&key.secret_hex()).unwrap().public_hex(), key.public_hex());
        for text in ["", "00", "zz", "é", &"0".repeat(64), &"f".repeat(64)] {
            assert!(Key::from_secret_hex(text).is_none(), "{text}");
        }
    }
}
