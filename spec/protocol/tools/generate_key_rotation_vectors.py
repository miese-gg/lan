#!/usr/bin/env python3
"""Generate key-rotation, key-history, and author-key vectors with real signatures."""

from __future__ import annotations

import copy
import json
from pathlib import Path
from typing import Any

import yaml
from embit import ec
from key_rotation_state import rotation_digest

ROOT = Path(__file__).resolve().parents[1]
OUTPUT = ROOT / "test-vectors" / "key-rotation-v1.json"
FLO, ANNI = "user_flo_1234", "user_anni_1234"
SECRETS = {name: bytes([value]) * 32 for name, value in (("flo1", 0x11), ("anni1", 0x22), ("flo2", 0x33), ("flo3", 0x44))}
PUB = {name: ec.PrivateKey(secret).get_public_key().xonly().hex() for name, secret in SECRETS.items()}


def proof(old: str, new: str, user_id: str = FLO, old_signer: str | None = None, new_signer: str | None = None) -> dict[str, str]:
    digest = rotation_digest(user_id, PUB[old], PUB[new])
    return {
        "old_key_sig": ec.PrivateKey(SECRETS[old_signer or old]).schnorr_sign(digest).serialize().hex(),
        "new_key_sig": ec.PrivateKey(SECRETS[new_signer or new]).schnorr_sign(digest).serialize().hex(),
    }


def rotate(old: str, new: str, now: int = 2000, commit_ok: bool = True, signatures: dict[str, str] | None = None) -> dict[str, Any]:
    request = {"new_pubkey": PUB[new], "ncryptsec": f"backup-{new}", **(signatures or proof(old, new))}
    return {"action": "rotate", "auth_pubkey": PUB[old], "now": now, "commit_ok": commit_ok, "request": request}


def recover(new: str, now: int = 3000) -> dict[str, Any]:
    return {"action": "recover", "user_id": FLO, "pubkey": PUB[new], "ncryptsec": f"backup-{new}", "now": now}


def history(user_id: str = FLO, reader: str = "anni1") -> dict[str, Any]:
    return {"action": "history", "user_id": user_id, "auth_pubkey": PUB[reader]}


def key(name: str, activated: int, revoked: int | None = None, origin: str = "registration", rotation: dict[str, str] | None = None) -> dict[str, Any]:
    return {"pubkey": PUB[name], "activated_at": activated, "revoked_at": revoked, "origin": origin, "rotation": rotation}


def rotated(new: str) -> dict[str, Any]:
    return {"status": 200, "user_id": FLO, "active_pubkey": PUB[new]}


def listed(*keys: dict[str, Any], user_id: str = FLO) -> dict[str, Any]:
    return {"status": 200, "user_id": user_id, "keys": list(keys)}


def rejected(status: int, error: str) -> dict[str, Any]:
    return {"status": status, "error": error}


def final(active: str = "flo1", rotations: int = 0) -> dict[str, Any]:
    changed = active != "flo1"
    return {
        "active_pubkey": PUB[active],
        "backup": f"backup-{active}",
        "open_browser_access": [] if changed else ["login-code-admin", "login-code-member", "session-admin", "session-member"],
        "audit": [{"action": "key_rotate", "user_id": FLO}] * rotations,
    }


def case(name: str, operations: list[dict[str, Any]], outcomes: list[dict[str, Any]], final_state: dict[str, Any], mode: str = "sequence") -> dict[str, Any]:
    return {"name": name, "mode": mode, "operations": operations, "expected": outcomes, "final": final_state}


def main() -> None:
    document = yaml.safe_load((ROOT / "openapi" / "hub-v1.yaml").read_text(encoding="utf-8"))
    example = document["paths"]["/api/v1/auth/keys/rotate"]["post"]["requestBody"]["content"]["application/json"]["example"]

    def without(field: str) -> dict[str, Any]:
        return {name: value for name, value in example.items() if name != field}

    requests = [
        ("valid-rotation", True, example),
        ("invalid-missing-old-signature", False, without("old_key_sig")),
        ("invalid-missing-new-signature", False, without("new_key_sig")),
        ("invalid-missing-backup", False, without("ncryptsec")),
        ("invalid-uppercase-pubkey", False, {**example, "new_pubkey": example["new_pubkey"].upper()}),
        ("invalid-short-signature", False, {**example, "new_key_sig": "abcd"}),
        ("invalid-plaintext-password", False, {**example, "password": "secret"}),
        ("invalid-user-id-in-body", False, {**example, "user_id": FLO}),
    ]
    unchanged, conflict = final(), rejected(409, "key_rotation_conflict")
    invalid_proof = rejected(422, "key_rotation_proof_invalid")
    first = proof("flo1", "flo2")
    cases = [
        case("valid-rotation-with-history", [rotate("flo1", "flo2"), history()], [rotated("flo2"), listed(key("flo1", 1000, 2000), key("flo2", 2000, None, "rotation", first))], final("flo2", 1)),
        case("valid-second-rotation", [rotate("flo1", "flo2"), rotate("flo2", "flo3", 2500)], [rotated("flo2"), rotated("flo3")], final("flo3", 2)),
        case("old-key-stops-working", [rotate("flo1", "flo2"), rotate("flo1", "flo3", 2001), history(reader="flo1")], [rotated("flo2"), rejected(401, "authentication_required"), rejected(401, "authentication_required")], final("flo2", 1)),
        case("invalid-old-key-signature", [rotate("flo1", "flo2", signatures=proof("flo1", "flo2", old_signer="anni1"))], [invalid_proof], unchanged),
        case("invalid-new-key-signature", [rotate("flo1", "flo2", signatures=proof("flo1", "flo2", new_signer="flo1"))], [invalid_proof], unchanged),
        case("invalid-proof-for-other-user", [rotate("flo1", "flo2", signatures=proof("flo1", "flo2", user_id=ANNI))], [invalid_proof], unchanged),
        case("invalid-proof-for-other-new-key", [rotate("flo1", "flo2", signatures=proof("flo1", "flo3"))], [invalid_proof], unchanged),
        case("invalid-key-of-other-user", [rotate("flo1", "anni1")], [conflict], unchanged),
        case("invalid-same-key", [rotate("flo1", "flo1")], [conflict], unchanged),
        case("invalid-return-to-earlier-key", [rotate("flo1", "flo2"), rotate("flo2", "flo1", 2500)], [rotated("flo2"), conflict], final("flo2", 1)),
        case("commit-failure-then-retry", [rotate("flo1", "flo2", commit_ok=False), rotate("flo1", "flo2")], [rejected(503, "key_rotation_unavailable"), rotated("flo2")], final("flo2", 1)),
        case("commit-failure-changes-nothing", [rotate("flo1", "flo2", commit_ok=False)], [rejected(503, "key_rotation_unavailable")], unchanged),
        case("concurrent-rotations", [rotate("flo1", "flo2"), rotate("flo1", "flo3")], [rotated("flo2"), conflict], final("flo2", 1), mode="race"),
        case("recovery-in-history", [recover("flo2"), history()], [{"status": 200}, listed(key("flo1", 1000, 3000), key("flo2", 3000, None, "recovery"))], final("flo2")),
        case("own-history", [history(reader="flo1")], [listed(key("flo1", 1000))], unchanged),
        case("unknown-user", [history("user_unknown_1")], [rejected(404, "user_not_found")], unchanged),
    ]

    flo1, flo2 = key("flo1", 1000, 2000), key("flo2", 2000, None, "rotation", first)
    flo2_old = {**flo2, "revoked_at": 2500}
    flo3 = key("flo3", 2500, None, "rotation", proof("flo2", "flo3"))
    recovered = key("flo2", 2000, None, "recovery")
    forged = {**flo2, "rotation": proof("flo1", "flo2", old_signer="flo2")}

    def decision(name: str, expected: str, remembered: str | None, signer: str, *keys: dict[str, Any]) -> dict[str, Any]:
        return {"name": name, "expected": expected, "user_id": FLO, "remembered": PUB[remembered] if remembered else None, "signer": PUB[signer], "keys": copy.deepcopy(list(keys))}

    decisions = [
        decision("first-contact", "accept", None, "flo1", key("flo1", 1000)),
        decision("unchanged-key", "accept", "flo1", "flo1", key("flo1", 1000)),
        decision("one-rotation", "accept", "flo1", "flo2", flo1, flo2),
        decision("two-rotations-while-offline", "accept", "flo1", "flo3", flo1, flo2_old, flo3),
        decision("old-release-after-rotation", "accept", "flo2", "flo1", flo1, flo2),
        decision("already-confirmed-recovery", "accept", "flo2", "flo2", flo1, recovered),
        decision("admin-recovery", "confirm", "flo1", "flo2", flo1, recovered),
        decision("recovery-then-rotation", "confirm", "flo1", "flo3", flo1, {**recovered, "revoked_at": 2500}, flo3),
        decision("forged-old-key-signature", "confirm", "flo1", "flo2", flo1, forged),
        decision("missing-step", "confirm", "flo1", "flo3", flo1, flo3),
        decision("remembered-key-missing", "confirm", "flo1", "flo2", key("flo2", 1000)),
        decision("signer-not-in-history", "confirm", "flo1", "anni1", key("flo1", 1000)),
    ]
    output = {
        "vector_version": 1,
        "description": "Key rotation with real BIP-340 proofs, key history, and the client's author-key decision. All keys are synthetic; backups and times in cases are symbolic.",
        "requests": [{"name": name, "valid": valid, "request": value} for name, valid, value in requests],
        "digest": {"user_id": FLO, "old_pubkey": PUB["flo1"], "new_pubkey": PUB["flo2"], "digest_hex": rotation_digest(FLO, PUB["flo1"], PUB["flo2"]).hex()},
        "fixtures": {
            "accounts": {
                FLO: {"backup": "backup-flo1", "keys": [key("flo1", 1000)], "open_browser_access": final()["open_browser_access"]},
                ANNI: {"backup": "backup-anni1", "keys": [key("anni1", 1000)], "open_browser_access": ["session-admin"]},
            },
            "audit": [],
        },
        "cases": cases,
        "author_key_decisions": decisions,
    }
    OUTPUT.write_text(json.dumps(output, indent=2) + "\n", encoding="utf-8")
    print(f"wrote {OUTPUT.relative_to(ROOT)} with {len(requests)} requests, {len(cases)} cases, and {len(decisions)} decisions")


if __name__ == "__main__":
    main()
