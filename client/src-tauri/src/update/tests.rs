#[cfg(target_os = "linux")]
use std::sync::Arc;

use serde_json::json;

use super::*;
use crate::account::tests::Folder;
#[cfg(target_os = "linux")]
use crate::account::{
    Account,
    tests::{Memory, password, run},
};
use crate::keys::Key;

fn entries(names: &[&str]) -> BTreeSet<String> {
    names.iter().map(|name| (*name).to_owned()).collect()
}

fn put(path: &Path, content: &str) {
    fs::create_dir_all(path.parent().unwrap()).unwrap();
    fs::write(path, content).unwrap();
    #[cfg(unix)]
    fs::set_permissions(path, std::os::unix::fs::PermissionsExt::from_mode(0o755)).unwrap();
}

fn read(path: &Path) -> String {
    fs::read_to_string(path).unwrap()
}

#[test]
fn finds_its_folder() {
    let root = |program: &str, launch: &str| Client::new(Path::new(program), PathBuf::new()).root(launch).ok();
    assert_eq!(root("/games/miesegg", "miesegg"), Some("/games".into()));
    let app = "miese.gg LAN client.app/Contents/MacOS/miesegg";
    assert_eq!(root(&format!("/Users/flo/Applications/{app}"), app), Some("/Users/flo/Applications".into()));
    // Someone renamed the program.
    assert_eq!(root("/games/miesegg (1)", "miesegg"), None);
    assert_eq!(root("/miesegg", "a/b/miesegg"), None);
}

#[test]
fn a_failed_swap_changes_nothing() {
    let folder = Folder::new();
    let root = &folder.0;
    put(&root.join("miesegg"), "old");
    put(&root.join("own file"), "mine");
    put(&root.join(WORK).join("new/miesegg"), "new");
    // The second file is missing, so the first must come back.
    assert!(swap(root, &entries(&["miesegg", "other"])).is_err());
    assert_eq!((read(&root.join("miesegg")), read(&root.join("own file"))), ("old".into(), "mine".into()));

    put(&root.join(WORK).join("new/other"), "new");
    swap(root, &entries(&["miesegg", "other"])).unwrap();
    assert_eq!((read(&root.join("miesegg")), read(&root.join("other"))), ("new".into(), "new".into()));
    restore(root, &entries(&["miesegg", "other"])).unwrap();
    assert_eq!((read(&root.join("miesegg")), root.join("other").exists()), ("old".into(), false));
}

#[cfg(unix)]
const WORKS: &str = "#!/bin/sh\ntouch \"$MIESE_UPDATE_CONFIRM\"\n";

#[test]
#[cfg(unix)]
fn only_a_version_that_starts_replaces_the_old_one() {
    let folder = Folder::new();
    let (root, state) = (folder.0.join("client"), folder.0.join("state"));
    let client = Client::new(&root.join("miesegg"), state.clone());
    let ready = |content: &str, version_seq: u64| {
        put(&root.join(WORK).join("new/miesegg"), content);
        put(&state.join("archive"), "");
        let (version, release_id) = (version_seq.to_string(), format!("release_{version_seq}"));
        let (sha256, entries) = (hex(&Sha256::digest(content)), entries(&["miesegg"]));
        Ready { version, version_seq, release_id, sha256, root: root.clone(), entries, archive: state.join("archive") }
    };
    put(&root.join("miesegg"), "#!/bin/sh\necho old\n");

    for broken in ["#!/bin/sh\nexit 1\n", "#!/missing/program\n"] {
        assert_eq!(client.restart(&ready(broken, 2)).err(), Some(Failure::new(FAILED)));
        assert!(read(&root.join("miesegg")).contains("old"));
        assert_eq!(client.known().unwrap().0.broken.as_deref(), Some("release_2"));
        fs::remove_dir_all(root.join(WORK)).unwrap();
    }

    client.restart(&ready(WORKS, 3)).unwrap();
    assert_eq!(read(&root.join("miesegg")), WORKS);
    let (known, current) = client.known().unwrap();
    assert_eq!(known, Known { sha256: current, version_seq: 3, broken: None });
    assert!(!state.join("archive").exists());

    // Someone put another version there by hand, so the remembered number no longer counts.
    put(&root.join("miesegg"), "other");
    assert_eq!(client.known().unwrap().0.version_seq, 0);
}

/// Builds a signed release for each case and lets the real checks decide.
#[test]
fn shared_update_cases() {
    let vectors: Value = serde_json::from_str(include_str!("../../../../spec/protocol/test-vectors/client-v1.json")).unwrap();
    let hub_pubkey = vectors["hub_pubkey"].as_str().unwrap();
    let hub = Key::from_secret_hex(vectors["hub_secret_key_hex"].as_str().unwrap()).unwrap();
    let example: Value = serde_json::from_str(vectors["release"]["manifest_json"].as_str().unwrap()).unwrap();
    let example_signature = vectors["release"]["manifest_sig"].as_str().unwrap();
    assert!(Manifest::verify(vectors["release"]["manifest_json"].as_str().unwrap(), example_signature).is_ok());

    let cases = vectors["updates"].as_array().unwrap();
    assert!(!cases.is_empty());
    for case in cases {
        let (name, client, offer) = (&case["name"], &case["client"], &case["release"]);
        let remembered = client["remembered_pubkey"].as_str().unwrap_or(client["meta_pubkey"].as_str().unwrap());
        assert_eq!(case["expected"]["remembered_pubkey"], remembered, "{name}");

        let decide = || {
            let mut game = json!({"yanked_at": null, "selected_release": null, "latest_release": null});
            if !offer.is_null() {
                game["latest_release"] = json!({"release_id": "release_1234", "version_seq": offer["version_seq"]});
            }
            let Some((_, version_seq)) = offered(&game) else { return Ok(false) };
            if version_seq <= client["installed_seq"].as_u64().unwrap() {
                return Ok(false);
            }
            // The key of the false hub is not in the file, so another one stands for it.
            let signer = if offer["signer_pubkey"] == hub_pubkey { &hub } else { &Key::generate() };
            let mut manifest = example.clone();
            manifest["game_id"] = offer["game_id"].clone();
            manifest["version_seq"] = offer["version_seq"].clone();
            manifest["signer_pubkey"] = signer.public_hex().into();
            let systems = offer["systems"].as_array().unwrap();
            manifest["artifacts"].as_array_mut().unwrap().retain(|artifact| systems.contains(&artifact["os"]));
            let (text, signature) = Manifest::sign(&manifest, signer).unwrap();
            let signature = if offer["signature_valid"] == true { signature.as_str() } else { example_signature };
            let release = json!({"yanked_at": null, "manifest_json": text, "manifest_sig": signature,
                "version_seq": manifest["version_seq"], "version": manifest["version"]});
            let os = ["windows", "linux", "macos"].into_iter().find(|os| client["system"] == *os).unwrap();
            accept(&game, &release, remembered, &Platform { os, arch: "x86_64" }).map(|found| found.is_some())
        };
        let result = match decide() {
            Ok(true) => "update".to_owned(),
            Ok(false) => "none".to_owned(),
            Err(failure) if failure.code == WRONG_KEY => "hub_key_changed".to_owned(),
            Err(failure) => failure.code,
        };
        assert_eq!(case["expected"]["result"], result, "{name}");
    }
}

/// Runs the hub program with a folder that contains the client.
#[cfg(target_os = "linux")]
struct Hub {
    folder: PathBuf,
    process: Option<std::process::Child>,
}

#[cfg(target_os = "linux")]
impl Hub {
    const ADDRESS: &str = "127.0.0.1:18096";

    fn command(&self) -> Command {
        let mut command = Command::new(env::var_os("MIESE_TEST_HUB_PROGRAM").unwrap());
        command.env("MIESE_PUBLIC_URL", format!("http://{}", Self::ADDRESS)).env("MIESE_LISTEN", Self::ADDRESS);
        command.env("MIESE_DATA_DIR", self.folder.join("data")).env("MIESE_CLIENT_DIR", self.folder.join("client"));
        command
    }

    /// Starts the hub again with a client that contains `program`.
    fn contains(&mut self, version: &str, program: &str) {
        self.stop();
        let mut tar = tar::Builder::new(flate2::write::GzEncoder::new(Vec::new(), flate2::Compression::fast()));
        for (name, content) in [("miesegg", program), ("LICENSES.txt", version)] {
            let mut header = tar::Header::new_gnu();
            header.set_size(content.len() as u64);
            header.set_mode(0o755);
            tar.append_data(&mut header, name, content.as_bytes()).unwrap();
        }
        fs::create_dir_all(self.folder.join("client")).unwrap();
        fs::write(self.folder.join("client/linux.tar.gz"), tar.into_inner().unwrap().finish().unwrap()).unwrap();
        fs::write(self.folder.join("client/VERSION"), version).unwrap();
        self.process = Some(self.command().arg("serve").stderr(std::process::Stdio::null()).spawn().unwrap());
        for _ in 0..100 {
            if std::net::TcpStream::connect(Self::ADDRESS).is_ok() {
                return;
            }
            thread::sleep(Duration::from_millis(50));
        }
        panic!("the hub did not start");
    }

    fn stop(&mut self) {
        if let Some(mut process) = self.process.take() {
            process.kill().unwrap();
            process.wait().unwrap();
        }
    }
}

#[cfg(target_os = "linux")]
impl Drop for Hub {
    fn drop(&mut self) {
        self.stop();
    }
}

/// Starts and restarts a hub of its own; scripts/test-with-hub.sh provides the program.
#[test]
#[ignore = "needs the hub's program"]
#[cfg(target_os = "linux")]
fn updates_itself_from_a_real_hub() {
    let folder = Folder::new();
    let mut hub = Hub { folder: folder.0.join("hub"), process: None };
    let program = |number: u32| format!("{WORKS}# {number}\n");
    hub.contains("0.1.0", &program(1));
    let printed = String::from_utf8(hub.command().args(["create-admin", "Updater"]).output().unwrap().stdout).unwrap();
    let code = printed.split("Code: ").nth(1).unwrap().split_whitespace().next().unwrap();
    let secrets = Memory::default();
    let open = || Account::open(&folder.0.join("account"), Arc::new(secrets.clone())).unwrap();
    let mut account = open();
    run(account.join(Hub::ADDRESS, code, "Updater", password("correct horse"))).unwrap();
    let connection = account.connection().unwrap();
    let key = run(account.hub_pubkey()).unwrap();

    let root = folder.0.join("client");
    let client = Client::new(&root.join("miesegg"), folder.0.join("state"));
    let prepare = |key: &str, ready| run(client.prepare(&connection, key, ready));
    put(&root.join("miesegg"), &program(1));
    put(&root.join("saved by the user.txt"), "mine");
    assert!(prepare(&key, None).unwrap().is_none(), "this is the current version");
    assert_eq!(client.known().unwrap().0.version_seq, 1);

    // A new hub image brings a new client.
    hub.contains("0.2.0", &program(2));
    let stranger = Key::generate().public_hex();
    assert_eq!(prepare(&stranger, None).err(), Some(Failure::new(WRONG_KEY)));
    assert!(!root.join(WORK).exists(), "nothing may be downloaded for a wrong key");
    let ready = prepare(&key, None).unwrap().unwrap();
    assert_eq!((ready.version.as_str(), read(&root.join("miesegg"))), ("0.2.0", program(1)));
    // Asking again keeps what is ready.
    let again = prepare(&key, Some(ready.clone())).unwrap().unwrap();
    assert_eq!(again.release_id, ready.release_id);
    client.restart(&again).unwrap();
    assert_eq!(read(&root.join("miesegg")), program(2));
    assert_eq!((read(&root.join("LICENSES.txt")), read(&root.join("saved by the user.txt"))), ("0.2.0".into(), "mine".into()));
    assert!(prepare(&key, None).unwrap().is_none(), "it is up to date");

    // A broken one is tried only once, and an older hub changes nothing.
    hub.contains("0.3.0", "#!/bin/sh\nexit 1\n");
    let broken = prepare(&key, None).unwrap().unwrap();
    assert_eq!(client.restart(&broken).err(), Some(Failure::new(FAILED)));
    assert_eq!(read(&root.join("miesegg")), program(2));
    assert!(prepare(&key, None).unwrap().is_none());
    hub.contains("0.1.0", &program(1));
    assert!(prepare(&key, None).unwrap().is_none());

    // An admin uploads a version, and the hub signs it.
    let bundle = folder.0.join("bundle");
    fs::create_dir_all(&bundle).unwrap();
    hub.contains("0.4.0-dev.1", &program(4));
    fs::copy(hub.folder.join("client/linux.tar.gz"), bundle.join("linux.tar.gz")).unwrap();
    hub.contains("0.1.0", &program(1));
    let publish =
        |version: &str| run(crate::deploy::Bundle::read(&bundle).unwrap().publish(version, &["linux".into()], &connection, |_| {}));
    assert_eq!(publish("0.2.0").err(), Some(Failure::new("client_version_rejected")));
    let entry = publish("0.5.0-dev.1").unwrap();
    assert_eq!((&entry["latest_release"]["version"], &entry["owner"]), (&json!("0.5.0-dev.1"), &Value::Null));
    client.restart(&prepare(&key, None).unwrap().unwrap()).unwrap();
    assert_eq!(read(&root.join("miesegg")), program(4));

    // Systems that the admin leaves out keep their file, so their clients have nothing to update.
    fs::remove_file(bundle.join("linux.tar.gz")).unwrap();
    let zip = std::process::Command::new("python3")
        .args(["-c", "import sys, zipfile; zipfile.ZipFile(sys.argv[1], 'w').writestr('miesegg.exe', 'windows')"])
        .arg(bundle.join("mine.zip"))
        .status();
    assert!(zip.unwrap().success());
    let windows = crate::deploy::Bundle::single("windows", bundle.join("mine.zip")).unwrap();
    let entry = run(windows.publish("0.5.0-dev.2", &["windows".into()], &connection, |_| {})).unwrap();
    let release = &entry["latest_release"];
    let systems: Vec<_> = release["targets"].as_array().unwrap().iter().map(|target| target["os"].as_str().unwrap()).collect();
    assert_eq!((&release["version"], systems), (&json!("0.5.0-dev.2"), vec!["windows", "linux"]));
    assert!(prepare(&key, None).unwrap().is_none(), "the Linux client is still the same");
    assert_eq!(Some(client.known().unwrap().0.version_seq), release["version_seq"].as_u64());

    // An account from before hubs had a key remembers it at the next connection, once.
    let file = folder.0.join("account/account.json");
    let mut saved: Value = serde_json::from_str(&read(&file)).unwrap();
    assert_eq!(saved["hub"]["hub_pubkey"], key.as_str());
    saved["hub"].as_object_mut().unwrap().remove("hub_pubkey");
    fs::write(&file, saved.to_string()).unwrap();
    assert_eq!(run(open().hub_pubkey()).unwrap(), key);
    assert!(read(&file).contains(&key));
    saved["hub"]["hub_pubkey"] = stranger.as_str().into();
    fs::write(&file, saved.to_string()).unwrap();
    assert_eq!(run(open().hub_pubkey()).unwrap(), stranger, "the hub must not replace a remembered key");
}
