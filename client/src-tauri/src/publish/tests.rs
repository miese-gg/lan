use std::sync::Mutex;

use base64::prelude::{BASE64_STANDARD, Engine};

use super::*;
use crate::account::Account;
use crate::account::tests::{Folder, Memory, password, run};
use crate::games::{Games, PLATFORM};

fn write(folder: &Path, files: &[(&str, &[u8])]) {
    for (path, data) in files {
        let path = folder.join(path);
        fs::create_dir_all(path.parent().unwrap()).unwrap();
        fs::write(path, data).unwrap();
    }
}

fn read(files: &[(&str, &[u8])], os: System) -> Result<Build> {
    let folder = Folder::new();
    fs::create_dir_all(&folder.0).unwrap();
    write(&folder.0, files);
    Build::read(folder.0.clone(), os)
}

#[test]
fn finds_the_programs_of_each_system() {
    let files: &[(&str, &[u8])] = &[
        ("tools/editor.sh", b"#!/bin/sh"),
        ("game.x86_64", b"\x7fELF a large program"),
        ("crash.x86_64", b"\x7fELF"),
        ("libsteam.so.1", b"\x7fELF"),
        ("Game.EXE", b"MZ"),
        ("Game.app/Contents/MacOS/Game", b"\xcf\xfa\xed\xfe"),
        ("data.pck", b"data"),
        ("empty", b""),
        (".DS_Store", b"junk"),
        ("data/Thumbs.db", b"junk"),
        ("Game.app/Contents/._Info.plist", b"junk"),
    ];
    let linux = read(files, System::Linux).unwrap().summary();
    assert_eq!(linux.programs[..2], ["game.x86_64", "crash.x86_64"]);
    assert_eq!((linux.files, linux.size), (8, 9 + 20 + 4 + 4 + 2 + 4 + 4));
    assert_eq!(read(files, System::Windows).unwrap().summary().programs, ["Game.EXE"]);
    assert_eq!(read(files, System::MacOs).unwrap().summary().programs, ["Game.app/Contents/MacOS/Game"]);
}

#[test]
fn explains_what_is_wrong_with_a_folder() {
    assert_eq!(read(&[], System::Linux).err(), Some(Failure::new(NO_FILES)));
    assert_eq!(read(&[(".DS_Store", b"")], System::Linux).err(), Some(Failure::new(NO_FILES)));
    assert_eq!(read(&[("readme.txt", b"hello")], System::Linux).err(), Some(Failure::new(NO_PROGRAM)));
    // These names can only exist on some systems.
    #[cfg(target_os = "linux")]
    {
        let program: (&str, &[u8]) = ("game.sh", b"#!");
        for name in ["what?.txt", "data/aux.txt", "trailing ", "Game.sh", "back\\slash"] {
            assert_eq!(read(&[program, (name, b"x")], System::Linux).err(), Some(Failure::new(NAMES)), "{name}");
        }
        let folder = Folder::new();
        write(&folder.0, &[program]);
        std::os::unix::fs::symlink("/etc/passwd", folder.0.join("link")).unwrap();
        assert_eq!(Build::read(folder.0.clone(), System::Linux).err(), Some(Failure::new(LINKS)));
    }
}

#[test]
fn packs_the_same_build_always_the_same_way() {
    let folder = Folder::new();
    write(&folder.0.join("build"), &[("game.sh", b"#!/bin/sh\n"), ("data/b", b"b"), ("data/a", b"a")]);
    let build = Build::read(folder.0.join("build"), System::Linux).unwrap();
    let first = Packed::create(build.clone(), "game.sh", folder.0.join("1.zip"), &AtomicU64::new(0)).unwrap();
    let second = Packed::create(build.clone(), "game.sh", folder.0.join("2.zip"), &AtomicU64::new(0)).unwrap();
    assert_eq!(first.sha256, second.sha256);
    assert_eq!(first.sha256, hex(&Sha256::digest(fs::read(&first.archive).unwrap())));
    // Programs stay executable for people who unpack the archive themselves.
    let entries: Vec<_> = {
        // Closed again right away, because Windows can't delete open files.
        let mut tar = tar::Archive::new(flate2::read::GzDecoder::new(fs::File::open(&first.archive).unwrap()));
        let entries = tar.entries().unwrap().map(|entry| entry.unwrap());
        entries.map(|entry| (entry.path().unwrap().display().to_string(), entry.header().mode().unwrap())).collect()
    };
    assert_eq!(entries, [("data/a".into(), 0o644), ("data/b".into(), 0o644), ("game.sh".into(), 0o755)]);
    write(&folder.0.join("windows"), &[("game.exe", b"MZ")]);
    let windows = Build::read(folder.0.join("windows"), System::Windows).unwrap();
    let windows = Packed::create(windows, "game.exe", folder.0.join("5.zip"), &AtomicU64::new(0)).unwrap();
    assert_eq!(zip::ZipArchive::new(fs::File::open(&windows.archive).unwrap()).unwrap().len(), 1);
    assert_eq!(windows.describe("game", "1.0")[0]["filename"], "game-1.0-windows.zip");
    assert_eq!(first.describe("game", "1.0")[0]["filename"], "game-1.0-linux.tar.gz");
    let archive = first.archive.clone();
    drop(first);
    assert!(!archive.exists());

    assert_eq!(Packed::create(build.clone(), "data/a", folder.0.join("3.zip"), &AtomicU64::new(0)).err(), Some(Failure::new(NO_PROGRAM)));
    fs::write(folder.0.join("build/data/a"), "still being exported").unwrap();
    assert_eq!(Packed::create(build, "game.sh", folder.0.join("4.zip"), &AtomicU64::new(0)).err(), Some(Failure::new(CHANGED)));
    assert!(!folder.0.join("4.zip").exists());
}

#[test]
fn spells_times_like_the_spec() {
    for (seconds, text) in [
        (0, "1970-01-01T00:00:00Z"),
        (951_782_400, "2000-02-29T00:00:00Z"),
        (1_709_251_199, "2024-02-29T23:59:59Z"),
        (1_772_323_200, "2026-03-01T00:00:00Z"),
        (1_800_000_000, "2027-01-15T08:00:00Z"),
        (4_107_542_400, "2100-03-01T00:00:00Z"),
    ] {
        assert_eq!(format_utc(seconds), text);
    }
}

/// Like joins_a_real_hub, but uses the fourth and fifth invite.
#[test]
#[ignore = "needs a running hub"]
fn publishes_to_a_real_hub_and_installs_from_it() {
    let address = std::env::var("MIESE_TEST_HUB").unwrap();
    let invites = std::env::var("MIESE_TEST_INVITES").unwrap();
    let mut invites = invites.split(',').skip(3);
    let folder = Folder::new();
    let mut join = |name: &str| {
        let mut account = Account::open(&folder.0.join(name), Arc::new(Memory::default())).unwrap();
        run(account.join(&address, invites.next().unwrap(), name, password("correct horse"))).unwrap();
        account.connection().unwrap()
    };
    let (author, player) = (join("Publisher"), join("Player"));
    let game = json!({"game_id": "my-game", "title": "My Game", "description_md": "", "tags": ["party"]});
    run(author.change(Method::POST, "/api/v1/games", Body::Json(&game))).unwrap();

    // Editing and pictures
    let vectors: Value = serde_json::from_str(include_str!("../../../../spec/protocol/test-vectors/game-editing-v1.json")).unwrap();
    let picture = |name: &str| {
        let text = vectors["pictures"][name]["hex"].as_str().unwrap();
        (0..text.len()).step_by(2).map(|at| u8::from_str_radix(&text[at..at + 2], 16).unwrap()).collect::<Vec<u8>>()
    };
    let (page, place) = ("/api/v1/games/my-game", "/api/v1/games/my-game/picture");
    let edited = json!({"title": "My Better Game", "description_md": "**ü**", "tags": [], "players": {"min": 1, "max": 6}});
    let refused = Some(Failure::new("game_ownership_rejected"));
    assert_eq!(run(player.change(Method::PUT, page, Body::Json(&edited))).err(), refused);
    assert_eq!(run(player.change(Method::PUT, place, Body::Jpeg(picture("jpeg")))).err(), refused);
    assert_eq!(run(author.change(Method::PUT, page, Body::Json(&edited))).unwrap()["players"], json!({"min": 1, "max": 6}));
    let invalid = run(author.change(Method::PUT, place, Body::Jpeg(picture("cut-off-jpeg"))));
    assert_eq!(invalid.err(), Some(Failure::new("picture_invalid")));
    let shown = run(author.change(Method::PUT, place, Body::Jpeg(picture("jpeg")))).unwrap();
    let hash = shown["picture"]["sha256"].as_str().unwrap();
    let loaded = run(player.get_picture(hash)).unwrap();
    assert_eq!(loaded, format!("data:image/jpeg;base64,{}", BASE64_STANDARD.encode(picture("jpeg"))));
    assert_eq!(run(author.change(Method::DELETE, place, Body::Nothing)).unwrap()["picture"], Value::Null);
    assert_eq!(run(player.get_picture(hash)).err(), Some(Failure::new("picture_not_found")));

    let shots = "/api/v1/games/my-game/screenshots";
    let shown = run(author.change(Method::POST, shots, Body::Jpeg(picture("jpeg")))).unwrap();
    assert_eq!(shown["screenshots"][0]["sha256"], hash);
    assert_eq!(run(player.get_picture(hash)).unwrap(), loaded);
    let shown = run(author.change(Method::DELETE, &format!("{shots}/{hash}"), Body::Nothing)).unwrap();
    assert_eq!(shown["screenshots"], json!([]));

    // Random data keeps its size, so the upload needs several chunks.
    let big: Vec<u8> = (0..(CHUNK + 1000) / 32).flat_map(|_| crate::keys::random::<32>()).collect();
    let source = folder.0.join("build");
    write(&source, &[("start.sh", b"#!/bin/sh\necho played > result\n"), ("data/big", &big)]);
    let build = Build::read(source, System::Linux).unwrap();
    let work = folder.0.join("work");
    let release = |version: &'static str, program: &str| NewRelease {
        game_id: "my-game",
        version,
        notes: "- \"first\" release ü",
        builds: vec![(build.clone(), program.to_owned())],
    };

    // An earlier attempt stopped after the first chunk.
    fs::create_dir_all(&work).unwrap();
    let earlier = Packed::create(build.clone(), "start.sh", work.join("earlier.zip"), &AtomicU64::new(0)).unwrap();
    let declaration = json!({"expected_sha256": earlier.sha256, "expected_size": earlier.size,
        "filename": format!("{}.tar.gz", &earlier.sha256[..16]), "mime": "application/gzip"});
    let started = run(author.change(Method::POST, "/api/v1/artifact-uploads", Body::Json(&declaration))).unwrap();
    let target = format!("/api/v1/artifact-uploads/{}", started["upload_id"].as_str().unwrap());
    let content = earlier.chunk(0).unwrap();
    run(author.change(Method::PATCH, &target, Body::Chunk { offset: 0, content })).unwrap();

    let steps = Mutex::new(Vec::new());
    let published = run(publish(&author, &work, release("1.0", "start.sh"), |step| steps.lock().unwrap().push(step))).unwrap();
    assert_eq!((&published["version"], &published["version_seq"]), (&json!("1.0"), &json!(1)));
    let size = earlier.size;
    let mut steps = steps.into_inner().unwrap();
    assert!(matches!(steps[0], Progress::Packing { done: 0, .. }));
    steps.retain(|step| !matches!(step, Progress::Packing { .. }));
    let expected = [Progress::Uploading { sent: CHUNK, size }, Progress::Uploading { sent: size, size }, Progress::Finishing];
    assert_eq!(steps, expected);

    // The same files again need no upload, but a used version name is refused.
    let again = run(publish(&author, &work, release("1.0", "start.sh"), |_| {}));
    assert_eq!(again.err(), Some(Failure::new("release_version_conflict")));
    let stranger = run(publish(&player, &work, release("2.0", "start.sh"), |_| {}));
    assert_eq!(stranger.err(), Some(Failure::new("release_ownership_rejected")));
    drop(earlier);
    assert_eq!(fs::read_dir(&work).unwrap().count(), 0, "archives were left behind");

    if PLATFORM.os == "linux" {
        let games = Games::open(folder.0.join("games"), folder.0.join("state")).unwrap();
        let id = published["release_id"].as_str().unwrap();
        run(games.install(&player, "my-game", id, |_| {})).unwrap();
        games.play("my-game").unwrap();
        std::thread::sleep(std::time::Duration::from_millis(500));
        let home = folder.0.join("games/my-game/v1");
        assert_eq!(fs::read_to_string(home.join("result")).unwrap(), "played\n");
        assert_eq!(fs::read(home.join("data/big")).unwrap(), big);
    }
}
