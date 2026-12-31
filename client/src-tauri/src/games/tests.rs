use std::io::Cursor;
use std::sync::Arc;

use reqwest::Method;
use serde_json::json;
use zip::write::SimpleFileOptions;

use super::*;
use crate::account::Account;
use crate::account::tests::{Folder, Memory, password, run};

type Files<'a> = Vec<(&'a str, &'a [u8])>;

fn sha(data: &[u8]) -> String {
    hex(&Sha256::digest(data))
}

/// Describes files the way a manifest does. Names ending in ".sh" are programs.
fn artifact(format: &str, archive: &[u8], files: &[(&str, &[u8])]) -> Artifact {
    let files: Vec<Value> = files
        .iter()
        .map(|(path, data)| json!({"path": path, "size": data.len(), "sha256": sha(data), "executable": path.ends_with(".sh")}))
        .collect();
    let pieces: Vec<String> = archive.chunks(PIECE_SIZE as usize).map(sha).collect();
    serde_json::from_value(json!({
        "os": PLATFORM.os, "arch": PLATFORM.arch, "filename": "game", "format": format, "size": archive.len(), "sha256": sha(archive),
        "piece_sha256": pieces, "launch": {"path": files[0]["path"], "args": ["a b", "$HOME"], "working_dir": "."}, "files": files,
    }))
    .unwrap()
}

fn zipped(files: &[(&str, &[u8])]) -> Vec<u8> {
    let mut zip = zip::ZipWriter::new(Cursor::new(Vec::new()));
    zip.add_directory("empty/", SimpleFileOptions::default()).unwrap();
    for (name, data) in files {
        zip.start_file(*name, SimpleFileOptions::default()).unwrap();
        zip.write_all(data).unwrap();
    }
    zip.finish().unwrap().into_inner()
}

fn tarred(files: &[(&str, &[u8])], change: impl Fn(&mut tar::Header)) -> Vec<u8> {
    let mut tar = tar::Builder::new(flate2::write::GzEncoder::new(Vec::new(), flate2::Compression::fast()));
    for (name, data) in files {
        let mut header = tar::Header::new_gnu();
        // Written directly, because the library refuses to create dangerous names.
        header.as_gnu_mut().unwrap().name[..name.len()].copy_from_slice(name.as_bytes());
        header.set_size(data.len() as u64);
        change(&mut header);
        header.set_cksum();
        tar.append(&header, *data).unwrap();
    }
    tar.into_inner().unwrap().finish().unwrap()
}

/// Unpacks an archive that claims to contain `listed`.
fn try_unpack(format: &str, archive: &[u8], listed: &[(&str, &[u8])]) -> (Folder, Result<()>) {
    let folder = Folder::new();
    fs::create_dir_all(&folder.0).unwrap();
    let path = folder.0.join("archive");
    fs::write(&path, archive).unwrap();
    let result = unpack(&path, &artifact(format, archive, listed), &folder.0.join("game"));
    (folder, result)
}

const GAME: &[(&str, &[u8])] = &[("bin/start.sh", b"#!/bin/sh\n"), ("data/Karte ä.map", b"map")];

#[test]
fn unpacks_every_format() {
    for (format, archive) in [("zip", zipped(GAME)), ("tar.gz", tarred(GAME, |_| {}))] {
        let (folder, result) = try_unpack(format, &archive, GAME);
        assert_eq!(result, Ok(()), "{format}");
        assert_eq!(fs::read(folder.0.join("game/data/Karte ä.map")).unwrap(), b"map");
        assert!(!folder.0.join("game/empty").exists());
        #[cfg(unix)]
        for (path, mode) in [("bin/start.sh", 0o755), ("data/Karte ä.map", 0o644)] {
            let permissions = fs::metadata(folder.0.join("game").join(path)).unwrap().permissions();
            assert_eq!(std::os::unix::fs::PermissionsExt::mode(&permissions) & 0o755, mode & 0o755, "{path}");
        }
    }
    let raw = [("game.sh", b"#!/bin/sh\n" as &[u8])];
    let (folder, result) = try_unpack("raw", raw[0].1, &raw);
    assert_eq!(result, Ok(()));
    assert!(folder.0.join("game/game.sh").exists());
}

#[test]
fn rejects_archives_that_differ_from_the_signed_list() {
    let start: (&str, &[u8]) = GAME[0];
    let cases: &[(&str, Files)] = &[
        ("missing file", vec![start]),
        ("other content", vec![start, ("data/Karte ä.map", b"MAP")]),
        ("shorter file", vec![start, ("data/Karte ä.map", b"ma")]),
        ("longer file", vec![start, ("data/Karte ä.map", b"mapmapmap")]),
        ("additional file", vec![start, GAME[1], ("extra", b"")]),
        ("outside the folder", vec![start, GAME[1], ("../outside", b"evil")]),
        ("absolute path", vec![start, GAME[1], ("/tmp/miese-evil", b"evil")]),
        ("hidden detour", vec![start, ("data/../data/Karte ä.map", b"map")]),
        ("other case", vec![start, ("data/karte ä.map", b"map")]),
    ];
    for (name, files) in cases {
        for (format, archive) in [("zip", zipped(files)), ("tar.gz", tarred(files, |_| {}))] {
            let (folder, result) = try_unpack(format, &archive, GAME);
            assert_eq!(result, fail(INVALID_RELEASE), "{name} in {format}");
            assert!(!folder.0.join("outside").exists() && !Path::new("/tmp/miese-evil").exists(), "{name} in {format}");
        }
    }
    let twice = tarred(&[start, GAME[1], GAME[1]], |_| {});
    assert_eq!(try_unpack("tar.gz", &twice, GAME).1, fail(INVALID_RELEASE));
    for kind in [tar::EntryType::Symlink, tar::EntryType::Link, tar::EntryType::Fifo] {
        let archive = tarred(GAME, |header| header.set_entry_type(kind));
        assert_eq!(try_unpack("tar.gz", &archive, GAME).1, fail(INVALID_RELEASE), "{kind:?}");
    }
    let mut link = zip::ZipWriter::new(Cursor::new(Vec::new()));
    link.add_symlink("bin/start.sh", "/etc/passwd", SimpleFileOptions::default()).unwrap();
    assert_eq!(try_unpack("zip", &link.finish().unwrap().into_inner(), GAME).1, fail(INVALID_RELEASE));
    assert_eq!(try_unpack("zip", b"not an archive", GAME).1, fail(INVALID_RELEASE));
    let whole = tarred(GAME, |_| {});
    assert_eq!(try_unpack("tar.gz", &whole[..whole.len() / 2], GAME).1, fail(INVALID_RELEASE));
}

/// Installs files without a hub.
fn put(games: &Games, version_seq: u64, files: &[(&str, &[u8])]) -> Result<InstalledGame> {
    let home = games.0.folder.join("quake");
    let staging = home.join(".new-test");
    for (path, data) in files {
        fs::create_dir_all(join(&staging, path).parent().unwrap()).unwrap();
        fs::write(join(&staging, path), data).unwrap();
    }
    let new = Installed {
        title: "Quake".into(),
        version: format!("1.{version_seq}"),
        version_seq,
        release_id: "release_1".into(),
        folder: format!("v{version_seq}"),
        launch: Launch { path: files[0].0.into(), args: vec![], working_dir: ".".into() },
        files: files.iter().map(|(path, _)| path.to_string()).collect(),
        previous: None,
    };
    games.activate("quake", &home, &staging, new)
}

pub fn listing(folder: &Path) -> Vec<String> {
    let mut found = Vec::new();
    let mut open = vec![folder.to_owned()];
    while let Some(next) = open.pop() {
        for entry in fs::read_dir(next).unwrap().map(|entry| entry.unwrap().path()) {
            if entry.is_dir() {
                open.push(entry);
            } else {
                found.push(entry.strip_prefix(folder).unwrap().to_str().unwrap().replace('\\', "/"));
            }
        }
    }
    found.sort();
    found
}

#[test]
fn saved_games_move_to_the_new_version() {
    let folder = Folder::new();
    let open = || Games::open(folder.0.join("games"), folder.0.join("state")).unwrap();
    let games = open();
    let home = folder.0.join("games/quake");
    put(&games, 1, &[("start.sh", b"1"), ("base/maps/old.map", b"old"), ("base/config", b"default")]).unwrap();
    fs::create_dir_all(home.join("v1/saves")).unwrap();
    fs::write(home.join("v1/saves/slot1"), "progress").unwrap();
    fs::write(home.join("v1/base/maps/my.map"), "mine").unwrap();
    fs::write(home.join("v1/new-file"), "from the player").unwrap();

    // The new version brings a file that the player also has; both are kept.
    put(&games, 2, &[("start.sh", b"2"), ("base/config", b"new"), ("new-file", b"from the author")]).unwrap();
    assert_eq!(listing(&home), ["v1/new-file", "v2/base/config", "v2/base/maps/my.map", "v2/new-file", "v2/saves/slot1", "v2/start.sh"]);
    assert_eq!(fs::read_to_string(home.join("v2/new-file")).unwrap(), "from the author");

    // Installing the same version again repairs it.
    fs::write(home.join("v2/start.sh"), "damaged").unwrap();
    put(&games, 2, &[("start.sh", b"2"), ("base/config", b"new"), ("new-file", b"from the author")]).unwrap();
    assert_eq!(fs::read_to_string(home.join("v2/start.sh")).unwrap(), "2");
    assert_eq!(fs::read_to_string(home.join("v2/saves/slot1")).unwrap(), "progress");
    assert_eq!(open().installed(), games.installed());
    assert_eq!(games.installed()[0].version_seq, 2);

    assert_eq!(games.uninstall("quake"), Ok(true));
    assert_eq!(listing(&home), ["v1/new-file", "v2/base/maps/my.map", "v2/saves/slot1"]);
    assert!(open().installed().is_empty());
    assert_eq!(games.uninstall("quake"), fail(NOT_INSTALLED));
}

#[test]
fn an_interrupted_switch_is_finished_at_the_next_start() {
    let folder = Folder::new();
    let open = || Games::open(folder.0.join("games"), folder.0.join("state")).unwrap();
    let games = open();
    put(&games, 1, &[("start.sh", b"1")]).unwrap();
    let home = folder.0.join("games/quake");
    fs::write(home.join("v1/save"), "progress").unwrap();
    // The app stops right after the new version was saved.
    fs::create_dir_all(home.join("v2")).unwrap();
    fs::write(home.join("v2/start.sh"), "2").unwrap();
    games
        .change_installed(|installed| {
            let game = installed.get_mut("quake").unwrap();
            game.previous = Some(Previous { folder: "v1".into(), files: game.files.clone() });
            game.folder = "v2".into();
        })
        .unwrap();
    let games = open();
    assert_eq!(listing(&home), ["v2/save", "v2/start.sh"]);
    assert!(lock(&games.0.installed)["quake"].previous.is_none());
}

#[test]
fn removing_leaves_nothing_without_player_files() {
    let folder = Folder::new();
    let games = Games::open(folder.0.join("games"), folder.0.join("state")).unwrap();
    put(&games, 1, &[("start.sh", b"1"), ("a/b/c", b"c")]).unwrap();
    assert_eq!(games.uninstall("quake"), Ok(false));
    assert!(listing(&folder.0.join("games")).is_empty() && !folder.0.join("games/quake").exists());
    assert_eq!([folder_name("quake"), folder_name("con"), folder_name("com1")], ["quake", "con_", "com1_"]);
}

/// Publishes a release like an author's app will do it.
fn publish(hub: &Connection, id: &str, version_seq: u64, archive: &[u8], artifact: Value) -> String {
    let post = |target: &str, body: Value| run(hub.send_raw(Method::POST, target, body.to_string().into_bytes(), None));
    let (status, upload) = post(
        "/api/v1/artifact-uploads",
        json!({"expected_sha256": sha(archive), "expected_size": archive.len(), "filename": "game", "mime": "application/zip"}),
    );
    assert!(status < 300, "{upload}");
    let upload = format!("/api/v1/artifact-uploads/{}", upload["upload_id"].as_str().unwrap());
    let (status, answer) = run(hub.send_raw(Method::PATCH, &upload, archive.to_vec(), Some(0)));
    assert_eq!(status, 200, "{answer}");
    let (status, answer) = run(hub.send_raw(Method::POST, &format!("{upload}/complete"), vec![], None));
    assert_eq!(status, 200, "{answer}");
    // Fields in alphabetical order are the canonical form.
    fn sorted(value: Value) -> Value {
        match value {
            Value::Object(fields) => {
                fields.into_iter().map(|(name, value)| (name, sorted(value))).collect::<BTreeMap<_, _>>().into_iter().collect()
            }
            Value::Array(items) => items.into_iter().map(sorted).collect(),
            other => other,
        }
    }
    let manifest = sorted(json!({
        "manifest_version": 1, "game_id": id, "version": format!("1.{version_seq}"), "version_seq": version_seq,
        "created_at": "2026-12-27T18:00:00Z", "signer_pubkey": hub.key().public_hex(), "changelog_md": "", "artifacts": [artifact],
    }))
    .to_string();
    let digest: [u8; 32] = Sha256::new().chain_update(b"miese.gg/release-manifest/v1\0").chain_update(&manifest).finalize().into();
    let (status, release) =
        post(&format!("/api/v1/games/{id}/releases"), json!({"manifest_json": manifest, "manifest_sig": hub.key().sign(&digest)}));
    assert_eq!(status, 201, "{release}");
    release["release_id"].as_str().unwrap().to_owned()
}

/// Like joins_a_real_hub, but uses the third invite.
#[test]
#[ignore = "needs a running hub"]
fn installs_and_plays_from_a_real_hub() {
    let hub = std::env::var("MIESE_TEST_HUB").unwrap();
    let invites = std::env::var("MIESE_TEST_INVITES").unwrap();
    let folder = Folder::new();
    let mut account = Account::open(&folder.0.join("state"), Arc::new(Memory::default())).unwrap();
    run(account.join(&hub, invites.split(',').nth(2).unwrap(), "Author", password("correct horse"))).unwrap();
    let hub = account.connection().unwrap();
    let game = json!({"game_id": "test-game", "title": "Test Game", "description_md": "", "tags": []});
    assert_eq!(run(hub.send_raw(Method::POST, "/api/v1/games", game.to_string().into_bytes(), None)).0, 201);

    // Random data does not get smaller, so the archive has three pieces.
    let big: Vec<u8> = (0..(2 * PIECE_SIZE / 32 + 1000)).flat_map(|_| random::<32>()).collect();
    let script = b"#!/bin/sh\nprintf '%s|' \"$@\" > output.txt\nsleep 0.5\n";
    let files: &[(&str, &[u8])] = &[("start.sh", script), ("data/big", &big)];
    let archive = zipped(files);
    let listed = |archive: &[u8]| {
        let a = artifact("zip", archive, files);
        let files: Vec<Value> =
            a.files.iter().map(|f| json!({"path": f.path, "size": f.size, "sha256": f.sha256, "executable": f.executable})).collect();
        json!({"os": a.os, "arch": a.arch, "filename": "game", "format": "zip", "size": a.size, "sha256": a.sha256,
            "piece_sha256": a.piece_sha256, "launch": a.launch, "files": files})
    };
    let release = publish(&hub, "test-game", 1, &archive, listed(&archive));

    let games = Games::open(folder.0.join("games"), folder.0.join("state")).unwrap();
    // An earlier attempt left the first piece intact and the second one damaged.
    fs::create_dir_all(folder.0.join("state/downloads")).unwrap();
    let mut partial = archive[..2 * PIECE_SIZE as usize].to_vec();
    partial[PIECE_SIZE as usize + 5] ^= 1;
    fs::write(folder.0.join("state/downloads").join(sha(&archive)), partial).unwrap();
    let progress = Mutex::new(Vec::new());
    let installed = run(games.install(&hub, "test-game", &release, |received| lock(&progress).push(received))).unwrap();
    assert_eq!((installed.title.as_str(), installed.version.as_str(), installed.version_seq), ("Test Game", "1.1", 1));
    let progress = progress.into_inner().unwrap();
    assert_eq!((progress[0], progress.len(), *progress.last().unwrap()), (PIECE_SIZE, 3, archive.len() as u64));
    let home = folder.0.join("games/test-game/v1");
    assert_eq!(fs::read(home.join("data/big")).unwrap(), big);
    assert!(listing(&folder.0.join("state/downloads")).is_empty());

    #[cfg(unix)]
    {
        assert!(games.folder("test-game").unwrap().is_dir());
        assert_eq!(games.folder("other"), fail(NOT_INSTALLED));
        games.play("test-game").unwrap();
        assert_eq!(games.play("test-game"), fail(BUSY));
        assert_eq!(games.uninstall("test-game"), fail(BUSY));
        std::thread::sleep(std::time::Duration::from_millis(1200));
        assert_eq!(fs::read_to_string(home.join("output.txt")).unwrap(), "a b|$HOME|");
    }

    // An archive with something else than its author listed is refused, and the old one stays.
    let wrong = zipped(&[("start.sh", script), ("data/big", b"small")]);
    let release = publish(&hub, "test-game", 2, &wrong, listed(&wrong));
    assert_eq!(run(games.install(&hub, "test-game", &release, |_| {})), fail(INVALID_RELEASE));
    assert_eq!(games.installed(), [installed]);
    assert_eq!(listing(&folder.0.join("games")).len(), if cfg!(unix) { 3 } else { 2 });

    // A key other than the remembered one is not accepted silently.
    lock(&games.0.authors).values_mut().for_each(|key| *key = "00".repeat(32));
    assert_eq!(run(games.install(&hub, "test-game", &release, |_| {})), fail(AUTHOR_CHANGED));
    assert_eq!(run(games.install(&hub, "test-game", "release_missing", |_| {})), fail("release_not_found"));
}
