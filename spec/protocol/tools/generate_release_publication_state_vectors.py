#!/usr/bin/env python3
"""Generate stateful signed-release publication vectors."""

from __future__ import annotations

import copy
import json
from pathlib import Path
from typing import Any

from embit import ec
from release_publication_state import sign_manifest

ROOT = Path(__file__).resolve().parents[1]
OUTPUT = ROOT / "test-vectors" / "release-publication-state-v1.json"
SECRET = bytes.fromhex("11" * 32)
OTHER_SECRET = bytes.fromhex("22" * 32)


def pubkey(secret: bytes) -> str:
    return ec.PrivateKey(secret).get_public_key().xonly().hex()


def publish(request: dict[str, Any], release_id: str = "release-1", **overrides: Any) -> dict[str, Any]:
    operation = {
        "action": "publish",
        "path_game_id": "quake-iii",
        "release_id": release_id,
        "auth_pubkey": PUBKEY,
        "auth_key_status": "active",
        "commit_ok": True,
        "now": 1800000000,
        "request": request,
    }
    operation.update(overrides)
    return operation


def get(release_id: str) -> dict[str, Any]:
    return {"action": "get", "release_id": release_id}


def expected(status: int, reason: str, **values: Any) -> dict[str, Any]:
    result = {"status": status, "reason": reason}
    result.update({key: value for key, value in values.items() if value is not None})
    return result


def final(
    *,
    count: int = 0,
    seq: int = 0,
    client_seq: int = 0,
    ids: list[str] | None = None,
    versions: list[str] | None = None,
    links: int = 0,
    notifications: int = 0,
) -> dict[str, Any]:
    return {
        "release_count": count,
        "game_sequences": {"quake-iii": seq, "other-game": 0, "yanked-game": 4, "@miese-client": client_seq},
        "release_ids": sorted(ids or []),
        "versions": versions or [],
        "artifact_links": links,
        "notifications": notifications,
        "artifact_count": 2,
    }


def case(name: str, operations: list[dict[str, Any]], outcomes: list[dict[str, Any]], final_state: dict[str, Any], mode: str = "sequence") -> dict[str, Any]:
    return {"name": name, "mode": mode, "operations": operations, "expected": outcomes, "final": final_state}


def signed_manifest(base: dict[str, Any], changes: dict[str, Any], secret: bytes = SECRET) -> dict[str, Any]:
    manifest = copy.deepcopy(base)
    manifest.update(changes)
    if secret != SECRET:
        manifest["signer_pubkey"] = pubkey(secret)
    canonical, signature = sign_manifest(manifest, secret)
    return {"manifest_json": canonical, "manifest_sig": signature}


def main() -> None:
    global PUBKEY
    PUBKEY = pubkey(SECRET)
    OTHER_PUBKEY = pubkey(OTHER_SECRET)
    signing_vectors = json.loads((ROOT / "test-vectors" / "release-manifest-signing-v1.json").read_text())
    basic_case = next(case for case in signing_vectors["cases"] if case["name"] == "valid-basic")
    base = basic_case["manifest"]
    valid = {"manifest_json": basic_case["canonical_json"], "manifest_sig": basic_case["signature_hex"]}
    second = signed_manifest(base, {"version": "lan-2026.4", "version_seq": 2, "created_at": "2026-12-23T18:00:00Z"})
    racing = signed_manifest(base, {"version": "lan-2026.4", "version_seq": 1, "created_at": "2026-12-23T18:00:00Z"})
    duplicate_version = signed_manifest(base, {"version_seq": 2, "created_at": "2026-12-23T18:00:00Z"})
    wrong_sequence = signed_manifest(base, {"version_seq": 2})
    nonowner = signed_manifest(base, {}, OTHER_SECRET)
    noncanonical = dict(valid)
    noncanonical["manifest_json"] = json.dumps(base, ensure_ascii=False, indent=2)
    invalid_schema = signed_manifest(base, {"manifest_version": 2})
    semantic = copy.deepcopy(base)
    semantic["artifacts"][0]["format"] = "raw"
    semantic["artifacts"][0]["files"][0]["sha256"] = "bb" * 32
    semantic = signed_manifest(semantic, {})
    invalid_signature = dict(valid)
    invalid_signature["manifest_sig"] = valid["manifest_sig"][:-1] + ("0" if valid["manifest_sig"][-1] != "0" else "1")
    duplicate_json = dict(valid)
    duplicate_json["manifest_json"] = valid["manifest_json"].replace('"version_seq":1', '"version_seq":1,"version_seq":2')

    missing = copy.deepcopy(base)
    missing["artifacts"][0]["format"] = "zip"
    missing["artifacts"][0]["sha256"] = "cc" * 32
    missing["artifacts"][0]["piece_sha256"] = ["cc" * 32]
    missing["artifacts"][0]["files"][0]["sha256"] = "cc" * 32
    missing = signed_manifest(missing, {})
    size_mismatch = copy.deepcopy(base)
    size_mismatch["artifacts"][0]["format"] = "zip"
    size_mismatch["artifacts"][0]["size"] = 999
    size_mismatch = signed_manifest(size_mismatch, {})
    two_pieces = copy.deepcopy(base)
    two_pieces["artifacts"][0].update(format="zip", size=5000000, sha256="dd" * 32, piece_sha256=["ee" * 32, "ff" * 32])
    wrong_piece = copy.deepcopy(two_pieces)
    wrong_piece["artifacts"][0]["piece_sha256"][1] = "ab" * 32
    two_pieces, wrong_piece = signed_manifest(two_pieces, {}), signed_manifest(wrong_piece, {})
    yanked = signed_manifest(base, {"game_id": "yanked-game"})
    client_by_admin = signed_manifest(base, {"game_id": "@miese-client"}, OTHER_SECRET)
    client_by_member = signed_manifest(base, {"game_id": "@miese-client"})
    missing_game = signed_manifest(base, {"game_id": "missing-game"})

    fixtures = {
        "keys": {
            PUBKEY: {"user_id": "user_flo_1234", "role": "member", "status": "active"},
            OTHER_PUBKEY: {"user_id": "user_anni_1234", "role": "admin", "status": "active"},
        },
        "games": {
            "quake-iii": {"owner_user_id": "user_flo_1234", "current_seq": 0, "yanked": False},
            "other-game": {"owner_user_id": "user_flo_1234", "current_seq": 0, "yanked": False},
            "yanked-game": {"owner_user_id": "user_flo_1234", "current_seq": 4, "yanked": True},
            # The owner is no longer an admin, so only the role can decide.
            "@miese-client": {"owner_user_id": "user_flo_1234", "current_seq": 0, "yanked": False},
        },
        "artifacts": {
            "aa" * 32: {"size": 1000, "piece_sha256": ["aa" * 32]},
            "dd" * 32: {"size": 5000000, "piece_sha256": ["ee" * 32, "ff" * 32]},
        },
        "releases": {},
        "notifications": 0,
    }
    unchanged = final()
    valid_operation = publish(valid)
    second_operation = publish(second, "release-2")
    cases = [
        case("valid-first-publication", [valid_operation], [expected(201, "ok", release_id="release-1", version_seq=1, release_count=1)], final(count=1, seq=1, ids=["release-1"], versions=["lan-2026.3"], links=1, notifications=1)),
        case("valid-sequential-publication", [valid_operation, second_operation], [expected(201, "ok", release_id="release-1", version_seq=1, release_count=1), expected(201, "ok", release_id="release-2", version_seq=2, release_count=2)], final(count=2, seq=2, ids=["release-1", "release-2"], versions=["lan-2026.3", "lan-2026.4"], links=2, notifications=2)),
        case("valid-idempotent-retry", [valid_operation, publish(valid, "release-other")], [expected(201, "ok", release_id="release-1", version_seq=1, release_count=1), expected(200, "ok", release_id="release-1", version_seq=1, release_count=1)], final(count=1, seq=1, ids=["release-1"], versions=["lan-2026.3"], links=1, notifications=1)),
        case("invalid-same-sequence-different-manifest", [valid_operation, publish(racing, "release-2")], [expected(201, "ok", release_id="release-1", version_seq=1, release_count=1), expected(409, "sequence_conflict", expected_version_seq=2)], final(count=1, seq=1, ids=["release-1"], versions=["lan-2026.3"], links=1, notifications=1)),
        case("invalid-duplicate-version", [valid_operation, publish(duplicate_version, "release-2")], [expected(201, "ok", release_id="release-1", version_seq=1, release_count=1), expected(409, "version_conflict", expected_version_seq=2)], final(count=1, seq=1, ids=["release-1"], versions=["lan-2026.3"], links=1, notifications=1)),
        case("invalid-initial-sequence", [publish(wrong_sequence)], [expected(409, "sequence_conflict", expected_version_seq=1)], unchanged),
        case("invalid-path-game-mismatch", [publish(valid, path_game_id="other-game")], [expected(409, "game_mismatch")], unchanged),
        case("invalid-non-owner", [publish(nonowner, auth_pubkey=OTHER_PUBKEY)], [expected(403, "ownership_rejected")], unchanged),
        case("valid-client-by-admin", [publish(client_by_admin, auth_pubkey=OTHER_PUBKEY, path_game_id="@miese-client")], [expected(201, "ok", release_id="release-1", version_seq=1, release_count=1)], final(count=1, client_seq=1, ids=["release-1"], versions=["lan-2026.3"], links=1, notifications=1)),
        case("invalid-client-by-member", [publish(client_by_member, path_game_id="@miese-client")], [expected(403, "ownership_rejected")], unchanged),
        case("invalid-nip98-signer-mismatch", [publish(valid, auth_pubkey=OTHER_PUBKEY)], [expected(403, "signer_mismatch")], unchanged),
        case("invalid-revoked-key", [publish(valid, auth_key_status="revoked")], [expected(401, "auth_revoked")], unchanged),
        case("invalid-noncanonical-manifest", [publish(noncanonical)], [expected(422, "noncanonical_manifest")], unchanged),
        case("invalid-schema-manifest", [publish(invalid_schema)], [expected(422, "invalid_manifest")], unchanged),
        case("invalid-semantic-manifest", [publish(semantic)], [expected(422, "invalid_manifest")], unchanged),
        case("invalid-duplicate-manifest-key", [publish(duplicate_json)], [expected(422, "invalid_manifest")], unchanged),
        case("invalid-signature", [publish(invalid_signature)], [expected(422, "invalid_signature")], unchanged),
        case("invalid-missing-artifact", [publish(missing)], [expected(422, "artifacts_missing")], unchanged),
        case("invalid-artifact-size-mismatch", [publish(size_mismatch)], [expected(422, "artifacts_mismatch")], unchanged),
        case("valid-several-pieces", [publish(two_pieces)], [expected(201, "ok", release_id="release-1", version_seq=1, release_count=1)], final(count=1, seq=1, ids=["release-1"], versions=["lan-2026.3"], links=1, notifications=1)),
        case("invalid-artifact-piece-mismatch", [publish(wrong_piece)], [expected(422, "artifacts_mismatch")], unchanged),
        case("invalid-missing-game", [publish(missing_game, path_game_id="missing-game")], [expected(404, "game_not_found")], unchanged),
        case("invalid-yanked-game", [publish(yanked, path_game_id="yanked-game")], [expected(409, "game_yanked")], unchanged),
        case(
            "stateful-commit-failure-then-retry",
            [publish(valid, commit_ok=False), valid_operation],
            [expected(503, "commit_failed"), expected(201, "ok", release_id="release-1", version_seq=1, release_count=1)],
            final(count=1, seq=1, ids=["release-1"], versions=["lan-2026.3"], links=1, notifications=1),
        ),
        case(
            "concurrent-different-manifest-sequence-conflict",
            [valid_operation, publish(racing, "release-2")],
            [expected(201, "ok", release_id="release-1", version_seq=1, release_count=1), expected(409, "sequence_conflict", expected_version_seq=2)],
            final(count=1, seq=1, ids=["release-1"], versions=["lan-2026.3"], links=1, notifications=1),
            mode="race",
        ),
        case(
            "concurrent-identical-manifest-idempotent",
            [valid_operation, publish(valid, "release-other")],
            [expected(201, "ok", release_id="release-1", version_seq=1, release_count=1), expected(200, "ok", release_id="release-1", version_seq=1, release_count=1)],
            final(count=1, seq=1, ids=["release-1"], versions=["lan-2026.3"], links=1, notifications=1),
            mode="race",
        ),
        case("valid-immutable-release-lookup", [valid_operation, get("release-1")], [expected(201, "ok", release_id="release-1", version_seq=1, release_count=1), expected(200, "ok", release_id="release-1", version_seq=1, release_count=1)], final(count=1, seq=1, ids=["release-1"], versions=["lan-2026.3"], links=1, notifications=1)),
        case("invalid-missing-release-lookup", [get("release-missing")], [expected(404, "release_not_found")], unchanged),
    ]
    output = {
        "vector_version": 1,
        "description": "Signed release publication with exact final release/sequence/artifact/notification state.",
        "fixtures": fixtures,
        "cases": cases,
    }
    OUTPUT.write_text(json.dumps(output, indent=2) + "\n", encoding="utf-8")
    print(f"wrote {OUTPUT.relative_to(ROOT)} with {len(cases)} cases")


if __name__ == "__main__":
    main()
