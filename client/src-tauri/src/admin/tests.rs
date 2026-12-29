use std::fs;
use std::sync::Arc;

use super::*;
use crate::account::Account;
use crate::account::tests::{Folder, Memory, password, run};
use crate::publish::{Build, NewRelease, System, publish};

/// Like joins_a_real_hub, but with an admin invite.
#[test]
#[ignore = "needs a running hub"]
fn manages_a_real_hub() {
    let address = std::env::var("MIESE_TEST_HUB").unwrap();
    let folder = Folder::new();
    let join = |name: &str, code: &str| {
        let mut account = Account::open(&folder.0.join(name), Arc::new(Memory::default())).unwrap();
        run(account.join(&address, code, name, password("correct horse"))).unwrap();
        account.connection().unwrap()
    };
    let admin = join("Boss", &std::env::var("MIESE_TEST_ADMIN").unwrap());

    let used = run(create_invite(&admin, "member", 3600)).unwrap();
    let member = join("Guest", used["code"].as_str().unwrap());
    let secret = run(create_invite(&admin, "admin", 3600)).unwrap();
    assert!(secret["code"].is_string());
    let id = |invite: &Value| invite["invite_id"].as_str().unwrap().to_owned();
    assert_eq!(run(revoke_invite(&admin, &id(&secret))).unwrap()["status"], "revoked");
    assert_eq!(run(revoke_invite(&admin, &id(&used))).err(), Some(Failure::new("code_already_used")));
    let newest = &run(invites(&admin, None)).unwrap()["invites"][0];
    assert_eq!((id(newest), &newest["code"]), (id(&secret), &Value::Null));
    assert_eq!(run(invites(&admin, Some(&id(&secret)))).unwrap()["invites"][0]["status"], "used");
    let refused = Some(Failure::new("admin_required"));
    assert_eq!(run(invites(&member, None)).err(), refused);
    assert_eq!(run(users(&member, None)).err(), refused);
    let people = run(users(&admin, None)).unwrap();
    let guest = people["users"].as_array().unwrap().iter().find(|user| user["nickname"] == "Guest").unwrap();
    assert_eq!((&guest["role"], &guest["active_pubkey"]), (&json!("member"), &json!(member.key().public_hex())));

    let game = json!({"game_id": "managed-game", "title": "My Game", "description_md": "", "tags": []});
    run(member.change(Method::POST, "/api/v1/games", Body::Json(&game))).unwrap();
    let source = folder.0.join("build");
    fs::create_dir_all(&source).unwrap();
    fs::write(source.join("start.sh"), "#!/bin/sh\n").unwrap();
    #[cfg(unix)]
    fs::set_permissions(source.join("start.sh"), std::os::unix::fs::PermissionsExt::from_mode(0o755)).unwrap();
    let build = Build::read(source, System::Linux).unwrap();
    let release = |version: &str| {
        let new = NewRelease { game_id: "managed-game", version, notes: "", builds: vec![(build.clone(), "start.sh".to_owned())] };
        run(publish(&member, &folder.0.join("work"), new, |_| {})).unwrap()["release_id"].as_str().unwrap().to_owned()
    };
    let (first, second) = (release("1"), release("2"));

    let chosen = run(choose_version(&admin, "managed-game", Some(&first), true)).unwrap();
    assert_eq!((&chosen["version_rule"], &chosen["selected_release"]["version"]), (&json!("required"), &json!("1")));
    assert_eq!(run(choose_version(&admin, "managed-game", None, false)).unwrap()["version_rule"], "newest");
    assert_eq!(run(choose_version(&member, "managed-game", None, false)).err(), refused);

    let target = format!("/api/v1/releases/{second}");
    let without = run(withdraw(&admin, &target, Some("Crashes. ü"))).unwrap();
    assert_eq!((&without["latest_release"]["version"], &without["yanked_releases"][0]["yank_reason"]), (&json!("1"), &json!("Crashes. ü")));
    assert_eq!(run(withdraw(&admin, &target, None)).unwrap()["latest_release"]["version"], "2");

    let target = "/api/v1/games/managed-game";
    assert_eq!(run(withdraw(&member, target, Some("no"))).err(), refused);
    assert!(run(withdraw(&admin, target, Some("Broken"))).unwrap()["yanked_at"].is_string());
    let listed = run(member.get("/api/v1/games")).unwrap();
    assert!(listed["games"].as_array().unwrap().iter().all(|game| game["game_id"] != "managed-game"));
    assert!(run(withdraw(&admin, target, None)).unwrap()["yanked_at"].is_null());
}
