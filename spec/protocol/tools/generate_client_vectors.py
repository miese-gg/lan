#!/usr/bin/env python3
"""Generate vectors for distributing the client. Expected results are written by hand, not taken from the model."""

from __future__ import annotations

import json
from pathlib import Path
from typing import Any

from embit import ec
from release_publication_state import sign_manifest

ROOT = Path(__file__).resolve().parents[1]
OUTPUT = ROOT / "test-vectors" / "client-v1.json"
HUB_SECRET, FALSE_SECRET = bytes.fromhex("44" * 32), bytes.fromhex("55" * 32)
MACOS = "miese.gg LAN client.app/Contents/MacOS/miesegg"


def pubkey(secret: bytes) -> str:
    return ec.PrivateKey(secret).get_public_key().xonly().hex()


HUB, FALSE_HUB = pubkey(HUB_SECRET), pubkey(FALSE_SECRET)


def artifact(os: str, arch: str, archive: str, digit: str, program: str) -> dict[str, Any]:
    return {
        "os": os,
        "arch": arch,
        "filename": f"miesegg-0.1.0-{os}.{archive}",
        "format": archive,
        "size": 1000,
        "sha256": digit * 64,
        "piece_sha256": [digit * 64],
        "launch": {"path": program, "args": [], "working_dir": "."},
        "files": [{"path": program, "size": 2000, "sha256": "e" * 64, "executable": True}],
    }


def main() -> None:
    manifest = {
        "manifest_version": 1,
        "game_id": "@miese-client",
        "version": "0.1.0",
        "version_seq": 1,
        "created_at": "2026-12-29T12:00:00Z",
        "signer_pubkey": HUB,
        "changelog_md": "",
        "artifacts": [
            artifact("windows", "x86_64", "zip", "a", "miesegg.exe"),
            artifact("linux", "x86_64", "tar.gz", "b", "miesegg"),
            artifact("macos", "aarch64", "tar.gz", "c", MACOS),
            artifact("macos", "x86_64", "tar.gz", "c", MACOS),
        ],
    }
    manifest_json, manifest_sig = sign_manifest(manifest, HUB_SECRET)

    def release(version: str, seq: int, signer: str = "hub", yanked: bool = False) -> dict[str, Any]:
        return {"version": version, "version_seq": seq, "signer": signer, "yanked": yanked}

    def start(version: str | None, commit_ok: bool = True, intact: bool = True) -> dict[str, Any]:
        return {"built_in": version and {"version": version, "intact": intact}, "commit_ok": commit_ok}

    def hub(name: str, before: list[dict[str, Any]], starts: list[dict[str, Any]], published: list[int | None], offers: str | None) -> dict[str, Any]:
        return {
            "name": name,
            "releases": before,
            "starts": starts,
            "expected": [{"published_seq": seq} for seq in published],
            "final": {"offered_version": offers, "audit_events": sum(seq is not None for seq in published)},
        }

    first, second = release("0.1.0", 1), release("0.2.0", 2)
    publishing = [
        hub("hub-without-client", [], [start(None)], [None], None),
        hub("first-start-publishes", [], [start("0.1.0")], [1], "0.1.0"),
        hub("restart-changes-nothing", [], [start("0.1.0"), start("0.1.0")], [1, None], "0.1.0"),
        hub("new-hub-brings-new-client", [first], [start("0.2.0")], [2], "0.2.0"),
        hub("older-hub-changes-nothing", [first, second], [start("0.1.0")], [None], "0.2.0"),
        hub("skipped-older-version-is-not-published", [first, release("0.3.0", 2)], [start("0.2.0")], [None], "0.3.0"),
        hub("numbers-are-not-compared-as-text", [release("0.9.0", 1)], [start("0.10.0")], [2], "0.10.0"),
        hub("final-version-replaces-its-candidate", [release("0.2.0-rc.1", 1)], [start("0.2.0")], [2], "0.2.0"),
        hub("candidate-does-not-replace-final-version", [second], [start("0.2.0-rc.1")], [None], "0.2.0"),
        hub("withdrawn-version-stays-withdrawn", [first, release("0.2.0", 2, yanked=True)], [start("0.2.0")], [None], "0.1.0"),
        hub("only-version-withdrawn", [release("0.1.0", 1, yanked=True)], [start("0.1.0")], [None], None),
        hub("fix-after-withdrawal", [first, release("0.2.0", 2, yanked=True)], [start("0.2.1")], [3], "0.2.1"),
        hub("releases-by-others-do-not-count", [release("9.0", 1, "other")], [start("0.1.0")], [2], "0.1.0"),
        hub("failed-commit-is-repeated-at-next-start", [], [start("0.1.0", commit_ok=False), start("0.1.0")], [None, 1], "0.1.0"),
        hub("damaged-client-is-not-published", [first], [start("0.2.0", intact=False)], [None], "0.1.0"),
        hub("invalid-version-is-not-published", [first], [start("lan-2026.3"), start("0.2.0+build5")], [None, None], "0.1.0"),
    ]

    def upload(version: str = "0.1.0", role: str = "admin", commit_ok: bool = True, **archives: str) -> dict[str, Any]:
        return {"version": version, "role": role, "commit_ok": commit_ok, "archives": archives or {"linux": "good", "windows": "good"}}

    def ok(seq: int) -> dict[str, Any]:
        return {"status": 200, "error": None, "published_seq": seq}

    def no(status: int, error: str) -> dict[str, Any]:
        return {"status": status, "error": error, "published_seq": None}

    def uploaded(name: str, before: list[dict[str, Any]], requests: list[dict[str, Any]], expected: list[dict[str, Any]], offers: str | None) -> dict[str, Any]:
        final = {"offered_version": offers, "audit_events": sum(item["status"] == 200 for item in expected)}
        return {"name": name, "releases": before, "requests": requests, "expected": expected, "final": final}

    rejected = no(409, "client_version_rejected")
    uploads = [
        uploaded("admin-publishes-first-client", [], [upload()], [ok(1)], "0.1.0"),
        uploaded("admin-publishes-one-system", [], [upload(macos="good")], [ok(1)], "0.1.0"),
        uploaded("admin-replaces-built-in-client", [first], [upload("0.1.1-dev.1")], [ok(2)], "0.1.1-dev.1"),
        uploaded("member-is-refused", [], [upload(role="member")], [no(403, "admin_required")], None),
        uploaded("same-version-twice", [], [upload(), upload()], [ok(1), rejected], "0.1.0"),
        uploaded("lower-version", [second], [upload("0.2.0-dev.9")], [rejected], "0.2.0"),
        uploaded("withdrawn-version-cannot-return", [release("0.1.0", 1, yanked=True)], [upload(), upload("0.1.1")], [rejected, ok(2)], "0.1.1"),
        uploaded("not-a-semantic-version", [], [upload("lan-2026.3")], [no(400, "invalid_request")], None),
        uploaded("archive-was-not-uploaded", [], [upload(linux="good", windows="missing")], [no(422, "release_artifacts_missing")], None),
        uploaded("damaged-archive", [], [upload(linux="good", windows="damaged")], [no(422, "client_invalid")], None),
        uploaded("failed-commit-can-be-repeated", [], [upload(commit_ok=False), upload()], [no(503, "game_unavailable"), ok(1)], "0.1.0"),
    ]
    digest = "a" * 64
    upload_requests = [
        ("valid-all-systems", True, {"version": "0.1.0", "archives": {"windows": digest, "linux": digest, "macos": digest}}),
        ("valid-one-system", True, {"version": "0.1.0-dev.1", "archives": {"macos": digest}}),
        ("invalid-no-archive", False, {"version": "0.1.0", "archives": {}}),
        ("invalid-unknown-system", False, {"version": "0.1.0", "archives": {"android": digest}}),
        ("invalid-hash", False, {"version": "0.1.0", "archives": {"linux": "abc"}}),
        ("invalid-missing-version", False, {"archives": {"linux": digest}}),
        ("invalid-empty-version", False, {"version": "", "archives": {"linux": digest}}),
        ("invalid-extra-field", False, {"version": "0.1.0", "archives": {"linux": digest}, "signature": "00"}),
    ]

    def update(name: str, result: str, remembered: str | None = HUB, meta: str = HUB, installed: int = 1, system: str = "linux", keeps: str = HUB, **changes: Any) -> dict[str, Any]:
        offered = {"game_id": "@miese-client", "version_seq": 2, "signer_pubkey": HUB, "signature_valid": True, "systems": ["windows", "linux", "macos"]}
        return {
            "name": name,
            "client": {"remembered_pubkey": remembered, "meta_pubkey": meta, "installed_seq": installed, "system": system},
            "release": {**offered, **changes},
            "expected": {"result": result, "remembered_pubkey": keeps},
        }

    updates = [
        update("newer-version", "update"),
        update("same-version", "none", version_seq=1),
        update("older-version", "none", installed=3),
        update("signed-by-another-key", "hub_key_changed", signer_pubkey=FALSE_HUB),
        # A false hub shows its own key and signs with it. The remembered key must decide.
        update("false-hub-with-its-own-key", "hub_key_changed", meta=FALSE_HUB, signer_pubkey=FALSE_HUB),
        update("changed-meta-key-alone-changes-nothing", "update", meta=FALSE_HUB),
        update("older-version-with-another-key-is-ignored", "none", installed=3, signer_pubkey=FALSE_HUB),
        update("account-without-key-remembers-it", "update", remembered=None),
        update("account-without-key-still-checks-the-signer", "hub_key_changed", remembered=None, signer_pubkey=FALSE_HUB),
        update("key-is-remembered-without-an-update", "none", remembered=None, version_seq=1),
        update("broken-signature", "invalid_release", signature_valid=False),
        update("another-game", "invalid_release", game_id="quake-iii"),
        update("not-for-this-system", "none", systems=["windows"]),
    ]
    updates.append({**update("nothing-published", "none"), "release": None})

    vectors = {
        "vector_version": 1,
        "description": "A client release signed by a hub, version precedence, publishing at the hub's start or for an admin, and accepting updates.",
        "hub_secret_key_hex": HUB_SECRET.hex(),
        "hub_pubkey": HUB,
        "release": {"manifest_json": manifest_json, "manifest_sig": manifest_sig},
        "ascending_versions": [
            "0.0.1", "0.1.0-alpha", "0.1.0-alpha.1", "0.1.0-alpha.beta", "0.1.0-beta", "0.1.0-beta.2", "0.1.0-beta.11", "0.1.0-dev.0", "0.1.0-rc.1",
            "0.1.0", "0.1.1", "0.2.0", "0.10.0", "1.0.0",
        ],
        "invalid_versions": ["", "1", "1.0", "v1.0.0", "01.0.0", "1.0.0-", "1.0.0-01", "1.0.0-a..b", "1.0.0+build5", "1.0.0 ", "lan-2026.3"],
        "publishing": publishing,
        "upload_requests": [{"name": name, "valid": valid, "request": request} for name, valid, request in upload_requests],
        "uploads": uploads,
        "updates": updates,
    }
    OUTPUT.write_text(json.dumps(vectors, ensure_ascii=False, indent=2) + "\n", encoding="utf-8")
    print(f"wrote {OUTPUT.relative_to(ROOT)} with {len(publishing) + len(uploads)} hub and {len(updates)} client cases")


if __name__ == "__main__":
    main()
