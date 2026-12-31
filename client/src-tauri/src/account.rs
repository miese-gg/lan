//! The account on this computer: where it is kept, and joining, unlocking, and using it.

use std::fs;
use std::io::{self, Write};
use std::path::{Path, PathBuf};
use std::sync::Arc;

use serde::{Deserialize, Serialize};
use serde_json::Value;
use zeroize::Zeroizing;

use crate::hub::{Address, Body, Client, Failure, Identity, NewAccount};
use crate::keys::{BackupError, Key};

const STORAGE_FAILED: &str = "storage_failed";
const WRONG_PASSWORD: &str = "wrong_password";
const LOCKED: &str = "locked";
const NOT_JOINED: &str = "not_joined";

/// Keeps secrets for the user. The real one is the system's password store.
pub trait SecretStore: Send + Sync {
    fn save(&self, name: &str, secret: &str) -> bool;
    fn load(&self, name: &str) -> Option<Zeroizing<String>>;
}

pub struct SystemStore;

impl SystemStore {
    fn entry(name: &str) -> Option<keyring::Entry> {
        keyring::Entry::new("gg.miese.client", name).ok()
    }
}

impl SecretStore for SystemStore {
    fn save(&self, name: &str, secret: &str) -> bool {
        Self::entry(name).is_some_and(|entry| entry.set_password(secret).is_ok())
    }

    fn load(&self, name: &str) -> Option<Zeroizing<String>> {
        Self::entry(name)?.get_password().ok().map(Zeroizing::new)
    }
}

/// What is saved in account.json. It holds no unprotected secret.
#[derive(Clone, Serialize, Deserialize)]
struct Saved {
    version: u32,
    hub: Address,
    pubkey: String,
    ncryptsec: String,
    /// Missing until the hub has confirmed the registration.
    identity: Option<Identity>,
}

/// What the interface needs to know.
#[derive(Debug, PartialEq, Serialize)]
#[serde(tag = "status", rename_all = "lowercase")]
pub enum Session {
    /// This computer has no account yet.
    None,
    /// The password is needed, because the system's password store has no key.
    Locked {
        hub: String,
        user: Identity,
    },
    Ready {
        hub: String,
        user: Identity,
    },
}

pub struct Account {
    file: PathBuf,
    secrets: Arc<dyn SecretStore>,
    client: Client,
    saved: Option<Saved>,
    key: Option<Key>,
}

impl Account {
    /// Reads the saved account. A file that cannot be read is an error and is never overwritten,
    /// because it may hold the only copy of the key on this computer.
    pub fn open(folder: &Path, secrets: Arc<dyn SecretStore>) -> Result<Self, Failure> {
        let file = folder.join("account.json");
        let saved = match fs::read(&file) {
            Ok(content) => Some(serde_json::from_slice::<Saved>(&content).map_err(|_| Failure::new(STORAGE_FAILED))?),
            Err(error) if error.kind() == io::ErrorKind::NotFound => None,
            Err(_) => return Err(Failure::new(STORAGE_FAILED)),
        };
        let key = saved.as_ref().and_then(|saved| {
            let key = Key::from_secret_hex(&secrets.load(&saved.pubkey)?)?;
            (key.public_hex() == saved.pubkey).then_some(key)
        });
        Ok(Self { file, secrets, client: Client::new(), saved, key })
    }

    /// Tells the state. If the answer to a registration got lost, this asks the hub again.
    pub async fn session(&mut self) -> Session {
        self.finish_registration().await;
        let Some(saved) = &self.saved else { return Session::None };
        let Some(user) = saved.identity.clone() else { return Session::None };
        let hub = saved.hub.public_url.clone();
        if self.key.is_some() { Session::Ready { hub, user } } else { Session::Locked { hub, user } }
    }

    pub async fn join(&mut self, hub: &str, invite_code: &str, nickname: &str, password: Zeroizing<String>) -> Result<Session, Failure> {
        if let session @ (Session::Ready { .. } | Session::Locked { .. }) = self.session().await {
            return Ok(session);
        }
        let address = self.client.discover(hub).await?;
        let (key, ncryptsec) = blocking(move || {
            let key = Key::generate();
            let backup = key.to_backup(&password);
            // The hub cannot check this, and a backup that does not open would be worthless.
            let opens = Key::from_backup(&backup, &password).is_ok_and(|opened| opened.public_hex() == key.public_hex());
            assert!(opens, "the new backup cannot be opened");
            (key, backup)
        })
        .await;
        let pubkey = key.public_hex();

        // Everything is saved before the hub hears about the key. If the answer gets lost, the
        // account can still be used.
        self.write(Saved { version: 1, hub: address.clone(), pubkey: pubkey.clone(), ncryptsec: ncryptsec.clone(), identity: None })?;
        self.remember(&key).await;
        let account = NewAccount { invite_code: invite_code.trim(), nickname: nickname.trim(), ncryptsec: &ncryptsec };
        let result = self.client.register(&address, &key, account).await;
        self.key = Some(key);
        match result {
            Ok(identity) => self.confirm(identity)?,
            // Perhaps only the answer got lost.
            Err(failure) => {
                self.finish_registration().await;
                if self.saved.as_ref().is_none_or(|saved| saved.identity.is_none()) {
                    return Err(failure);
                }
            }
        }
        Ok(self.session().await)
    }

    /// Asks the hub whether an unconfirmed registration succeeded.
    async fn finish_registration(&mut self) {
        let Some(saved) = self.saved.as_ref().filter(|saved| saved.identity.is_none()) else { return };
        let Some(key) = &self.key else { return };
        if let Ok(identity) = self.client.me(&saved.hub, key).await {
            // If saving fails, the next start asks again.
            let _ = self.confirm(identity);
        }
    }

    fn confirm(&mut self, identity: Identity) -> Result<(), Failure> {
        let Some(saved) = self.saved.clone() else { return Err(Failure::new(NOT_JOINED)) };
        self.write(Saved { identity: Some(identity), ..saved })
    }

    pub async fn unlock(&mut self, password: Zeroizing<String>) -> Result<Session, Failure> {
        let saved = self.saved.clone().ok_or_else(|| Failure::new(NOT_JOINED))?;
        let opened = blocking(move || Key::from_backup(&saved.ncryptsec, &password)).await;
        let key = opened.map_err(|error| match error {
            BackupError::WrongPassword => Failure::new(WRONG_PASSWORD),
            BackupError::Invalid => Failure::new(STORAGE_FAILED),
        })?;
        if key.public_hex() != saved.pubkey {
            return Err(Failure::new(STORAGE_FAILED));
        }
        self.remember(&key).await;
        self.key = Some(key);
        Ok(self.session().await)
    }

    /// Returns the hub's key for checking updates. Accounts from before hubs had a key remember it
    /// now; afterwards, nothing the hub says changes it.
    pub async fn hub_pubkey(&mut self) -> Result<String, Failure> {
        let mut saved = self.saved.clone().ok_or_else(|| Failure::new(NOT_JOINED))?;
        if saved.hub.hub_pubkey.is_none() {
            saved.hub.hub_pubkey = self.client.discover(&saved.hub.entered).await?.hub_pubkey;
            self.write(saved.clone())?;
        }
        saved.hub.hub_pubkey.ok_or_else(|| Failure::new(Failure::NOT_A_HUB))
    }

    /// Returns what a request to the hub needs, so that several can run at the same time.
    pub fn connection(&self) -> Result<Connection, Failure> {
        let saved = self.saved.as_ref().ok_or_else(|| Failure::new(NOT_JOINED))?;
        let key = self.key.as_ref().ok_or_else(|| Failure::new(LOCKED))?;
        let key = Key::from_secret_hex(&key.secret_hex()).expect("the key is valid");
        Ok(Connection { client: self.client.clone(), address: saved.hub.clone(), key })
    }

    /// Puts the key into the system's password store. Without one, the app asks for the password
    /// at every start instead.
    async fn remember(&self, key: &Key) {
        let (secrets, name, secret) = (self.secrets.clone(), key.public_hex(), key.secret_hex());
        blocking(move || secrets.save(&name, &secret)).await;
    }

    fn write(&mut self, saved: Saved) -> Result<(), Failure> {
        write_private(&self.file, &serde_json::to_vec_pretty(&saved).expect("the account is plain data"))
            .map_err(|_| Failure::new(STORAGE_FAILED))?;
        self.saved = Some(saved);
        Ok(())
    }
}

pub struct Connection {
    client: Client,
    address: Address,
    key: Key,
}

impl Connection {
    /// Tells whether the hub answers at all.
    pub async fn check(&self) -> Result<(), Failure> {
        self.client.check(&self.address).await
    }

    pub async fn get(&self, target: &str) -> Result<Value, Failure> {
        self.client.get(&self.address, &self.key, target).await
    }

    #[cfg(test)]
    pub async fn send_raw(&self, method: reqwest::Method, target: &str, body: Vec<u8>, offset: Option<u64>) -> (u16, Value) {
        self.client.send_raw(&self.address, &self.key, method, target, body, offset).await
    }

    pub fn key(&self) -> &Key {
        &self.key
    }

    pub async fn change(&self, method: reqwest::Method, target: &str, body: Body<'_>) -> Result<Value, Failure> {
        self.client.change(&self.address, &self.key, method, target, body).await
    }

    /// Loads a picture as a data URL.
    pub async fn get_picture(&self, hash: &str) -> Result<String, Failure> {
        self.client.get_picture(&self.address, &self.key, hash).await
    }

    /// Reads a part of a file.
    pub async fn get_range(&self, target: &str, start: u64, length: u64) -> Result<Vec<u8>, Failure> {
        self.client.get_range(&self.address, &self.key, target, start, length).await
    }
}

/// Runs slow calculations without stopping the rest of the app.
pub async fn blocking<T: Send + 'static>(work: impl FnOnce() -> T + Send + 'static) -> T {
    tauri::async_runtime::spawn_blocking(work).await.expect("the calculation does not panic")
}

/// Replaces a file completely or not at all. Only the user may read it.
pub fn write_private(path: &Path, content: &[u8]) -> io::Result<()> {
    let folder = path.parent().expect("the path has a folder");
    fs::create_dir_all(folder)?;
    let temporary = path.with_extension("tmp");
    let mut options = fs::OpenOptions::new();
    options.write(true).create(true).truncate(true);
    #[cfg(unix)]
    std::os::unix::fs::OpenOptionsExt::mode(&mut options, 0o600);
    let mut file = options.open(&temporary)?;
    file.write_all(content)?;
    file.sync_all()?;
    drop(file);
    fs::rename(&temporary, path)
}

#[cfg(test)]
pub mod tests {
    use std::collections::HashMap;
    use std::sync::Mutex;

    use super::*;

    /// A password store in memory. A clone shares the content, like a restarted app does.
    #[derive(Clone, Default)]
    pub struct Memory(Arc<Mutex<HashMap<String, String>>>);

    impl SecretStore for Memory {
        fn save(&self, name: &str, secret: &str) -> bool {
            self.0.lock().unwrap().insert(name.into(), secret.into());
            true
        }
        fn load(&self, name: &str) -> Option<Zeroizing<String>> {
            self.0.lock().unwrap().get(name).cloned().map(Zeroizing::new)
        }
    }

    /// A system without a password store.
    struct Nothing;

    impl SecretStore for Nothing {
        fn save(&self, _: &str, _: &str) -> bool {
            false
        }
        fn load(&self, _: &str) -> Option<Zeroizing<String>> {
            None
        }
    }

    pub struct Folder(pub PathBuf);

    impl Folder {
        pub fn new() -> Self {
            Self(std::env::temp_dir().join(format!("miese-test-{}", crate::keys::hex(&crate::keys::random::<8>()))))
        }
    }

    impl Drop for Folder {
        fn drop(&mut self) {
            let _ = fs::remove_dir_all(&self.0);
        }
    }

    pub fn password(text: &str) -> Zeroizing<String> {
        Zeroizing::new(text.to_owned())
    }

    pub fn run<T>(work: impl Future<Output = T>) -> T {
        tauri::async_runtime::block_on(work)
    }

    #[test]
    fn a_failed_first_contact_leaves_nothing_behind() {
        let folder = Folder::new();
        let mut account = Account::open(&folder.0, Arc::new(Memory::default())).unwrap();
        // Nothing listens on port 1.
        let result = run(account.join("127.0.0.1:1", "CODE-0001", "flo", password("secret password")));
        assert_eq!(result, Err(Failure::new(Failure::OFFLINE)));
        assert_eq!(run(account.session()), Session::None);
        assert!(!folder.0.exists());
        assert!(account.connection().is_err());
    }

    /// Also run by hand where no password store exists: dbus-run-session -- cargo test -- --ignored system
    #[test]
    #[ignore = "writes to the password store of this computer"]
    fn the_system_store_never_crashes_the_app() {
        run(async {
            blocking(|| {
                let name = "test-entry-of-the-miese-client";
                let saved = SystemStore.save(name, "secret");
                let loaded = SystemStore.load(name);
                assert_eq!(saved.then_some("secret"), loaded.as_ref().map(|text| text.as_str()));
                if let Some(entry) = SystemStore::entry(name) {
                    let _ = entry.delete_credential();
                }
                println!("password store available: {saved}");
            })
            .await;
        });
    }

    #[test]
    fn a_damaged_file_is_reported_and_kept() {
        let folder = Folder::new();
        fs::create_dir_all(&folder.0).unwrap();
        let file = folder.0.join("account.json");
        fs::write(&file, "{damaged").unwrap();
        assert_eq!(Account::open(&folder.0, Arc::new(Nothing)).err(), Some(Failure::new(STORAGE_FAILED)));
        assert_eq!(fs::read_to_string(&file).unwrap(), "{damaged");
    }

    /// Needs a new hub and invites; scripts/test-with-hub.sh provides them.
    #[test]
    #[ignore = "needs a running hub"]
    fn joins_a_real_hub() {
        let hub = std::env::var("MIESE_TEST_HUB").unwrap();
        let invites = std::env::var("MIESE_TEST_INVITES").unwrap();
        let invites: Vec<&str> = invites.split(',').collect();
        let (folder, secrets) = (Folder::new(), Memory::default());
        let open = |secrets: Arc<dyn SecretStore>| Account::open(&folder.0, secrets).unwrap();
        let mut flo = open(Arc::new(secrets.clone()));

        let wrong = run(flo.join(&hub, "WRONG-CODE-1", "Flo", password("correct horse")));
        assert_eq!(wrong, Err(Failure::new("registration_rejected")));
        assert_eq!(run(flo.session()), Session::None);

        let joined = run(flo.join(&hub, invites[0], "Flo", password("correct horse"))).unwrap();
        let Session::Ready { user, .. } = &joined else { panic!("{joined:?}") };
        assert_eq!((user.nickname.as_str(), user.role.as_str()), ("Flo", "member"));
        let games = run(flo.connection().unwrap().get("/api/v1/games?q=%C3%BC+x")).unwrap();
        assert!(games["games"].is_array(), "{games}");
        assert_eq!(run(flo.connection().unwrap().get("/api/v1/games/missing")), Err(Failure::new("game_not_found")));
        // Different parts of the interface may ask the same thing at the same moment.
        for _ in 0..5 {
            assert!(run(flo.connection().unwrap().get("/api/v1/games")).is_ok());
        }

        // The key is neither in the file nor readable by others.
        let file = folder.0.join("account.json");
        let text = fs::read_to_string(&file).unwrap();
        let secret = secrets.load(&user.active_pubkey).unwrap();
        assert!(!text.contains(secret.as_str()) && !text.contains("correct horse"));
        #[cfg(unix)]
        assert_eq!(std::os::unix::fs::PermissionsExt::mode(&fs::metadata(&file).unwrap().permissions()) & 0o777, 0o600);

        // Restarted: with the password store it is ready, without it the password is needed.
        assert_eq!(run(open(Arc::new(secrets.clone())).session()), joined);
        let mut locked = open(Arc::new(Nothing));
        assert!(matches!(run(locked.session()), Session::Locked { .. }));
        assert_eq!(locked.connection().err(), Some(Failure::new(LOCKED)));
        assert_eq!(run(locked.unlock(password("wrong horse"))), Err(Failure::new(WRONG_PASSWORD)));
        assert_eq!(run(locked.unlock(password("correct horse"))).unwrap(), joined);
        assert!(run(locked.connection().unwrap().get("/api/v1/games")).is_ok());

        // The app stopped before it saw the hub's answer.
        let mut saved: Value = serde_json::from_str(&text).unwrap();
        saved["identity"] = Value::Null;
        fs::write(&file, saved.to_string()).unwrap();
        assert_eq!(run(open(Arc::new(secrets.clone())).session()), joined);

        // Someone else wants the same nickname, then takes another one with the same invite.
        let other = Folder::new();
        let mut anni = Account::open(&other.0, Arc::new(Memory::default())).unwrap();
        let taken = run(anni.join(&hub, invites[1], "FLO", password("another password")));
        assert_eq!(taken, Err(Failure::new(Failure::NICKNAME_TAKEN)));
        let joined = run(anni.join(&hub, invites[1], "Anni-ü", password("another password"))).unwrap();
        assert!(matches!(joined, Session::Ready { user, .. } if user.nickname == "Anni-ü"));
    }
}
