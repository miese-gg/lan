use std::sync::Arc;

use super::*;
use crate::account::Account;
use crate::account::tests::{Folder, Memory, password, run};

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

/// Like joins_a_real_hub, but needs an admin invite: MIESE_TEST_ADMIN=code
#[test]
#[ignore = "needs a running hub"]
#[cfg(target_os = "linux")]
fn updates_itself_from_a_real_hub() {
    use crate::publish::{Build, NewRelease, System, publish};

    let address = std::env::var("MIESE_TEST_HUB").unwrap();
    let folder = Folder::new();
    let mut account = Account::open(&folder.0.join("admin"), Arc::new(Memory::default())).unwrap();
    run(account.join(&address, &std::env::var("MIESE_TEST_ADMIN").unwrap(), "Updater", password("correct horse"))).unwrap();
    let hub = account.connection().unwrap();
    let release = |version: &str, program: &str| {
        let source = folder.0.join(format!("build {version}"));
        put(&source.join("miesegg"), program);
        put(&source.join("LICENSES.txt"), version);
        let builds = vec![(Build::read(source, System::Linux).unwrap(), "miesegg".to_owned())];
        let new = NewRelease { game_id: GAME, version, notes: "", builds };
        run(publish(&hub, &folder.0.join("uploads"), new, |_| {})).unwrap()["release_id"].as_str().unwrap().to_owned()
    };
    let root = folder.0.join("client");
    let client = Client::new(&root.join("miesegg"), folder.0.join("state"));
    let first = format!("{WORKS}# 1\n");
    put(&root.join("miesegg"), &first);
    put(&root.join("saved by the user.txt"), "mine");
    assert!(run(client.prepare(&hub, None)).unwrap().is_none(), "nothing is published yet");

    release("1", &first);
    assert!(run(client.prepare(&hub, None)).unwrap().is_none(), "this is the current version");
    assert_eq!(client.known().unwrap().0.version_seq, 1);

    let id = release("2", &format!("{WORKS}# 2\n"));
    let ready = run(client.prepare(&hub, None)).unwrap().unwrap();
    assert_eq!((ready.version.as_str(), read(&root.join("miesegg"))), ("2", first));
    // Asking again keeps what is ready.
    let again = run(client.prepare(&hub, Some(ready.clone()))).unwrap().unwrap();
    assert_eq!(again.release_id, id);
    client.restart(&again).unwrap();
    assert!(read(&root.join("miesegg")).ends_with("# 2\n"));
    assert_eq!((read(&root.join("LICENSES.txt")), read(&root.join("saved by the user.txt"))), ("2".into(), "mine".into()));
    assert!(run(client.prepare(&hub, None)).unwrap().is_none(), "it is up to date");

    // A broken one is tried only once, and an older one never.
    release("3", "#!/bin/sh\nexit 1\n");
    let broken = run(client.prepare(&hub, None)).unwrap().unwrap();
    assert_eq!(client.restart(&broken).err(), Some(Failure::new(FAILED)));
    assert!(read(&root.join("miesegg")).ends_with("# 2\n"));
    assert!(run(client.prepare(&hub, None)).unwrap().is_none());
}
