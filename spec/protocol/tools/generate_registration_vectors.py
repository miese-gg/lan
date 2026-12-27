#!/usr/bin/env python3
"""Generate structural registration-request vectors from the OpenAPI example."""

from __future__ import annotations

import copy
import json
from pathlib import Path
from typing import Any

import yaml
from registration_rules import decode_backup, encode_backup

ROOT = Path(__file__).resolve().parents[1]
OPENAPI = ROOT / "openapi" / "hub-v1.yaml"
OUTPUT = ROOT / "test-vectors" / "registration-v1.json"


def main() -> None:
    document = yaml.safe_load(OPENAPI.read_text(encoding="utf-8"))
    example = document["paths"]["/api/v1/auth/register"]["post"]["requestBody"][
        "content"
    ]["application/json"]["example"]

    def case(name: str, valid: bool, request: dict[str, Any]) -> dict[str, Any]:
        return {"name": name, "valid": valid, "request": request}

    unicode_request = copy.deepcopy(example)
    unicode_request["nickname"] = "flo-ä"
    missing_invite = copy.deepcopy(example)
    del missing_invite["invite_code"]
    uppercase_pubkey = copy.deepcopy(example)
    uppercase_pubkey["pubkey"] = uppercase_pubkey["pubkey"].upper()
    bad_ncryptsec = copy.deepcopy(example)
    bad_ncryptsec["ncryptsec"] = "ncryptsec1invalid!"
    short_mumble_secret = copy.deepcopy(example)
    short_mumble_secret["mumble_secret"] = "short"
    mention_nickname = copy.deepcopy(example)
    mention_nickname["nickname"] = "@flo"
    unexpected_field = copy.deepcopy(example)
    unexpected_field["password"] = "plaintext-passwords-are-forbidden"
    short_invite = copy.deepcopy(example)
    short_invite["invite_code"] = "SHORT"

    cases = [
        case("valid-official-nip49-test-key", True, example),
        case("valid-unicode-nickname", True, unicode_request),
        case("invalid-missing-invite", False, missing_invite),
        case("invalid-uppercase-pubkey", False, uppercase_pubkey),
        case("invalid-ncryptsec-character", False, bad_ncryptsec),
        case("invalid-mumble-secret-length", False, short_mumble_secret),
        case("invalid-nickname-mention-prefix", False, mention_nickname),
        case("invalid-unexpected-password-field", False, unexpected_field),
        case("invalid-short-invite", False, short_invite),
    ]
    nicknames = [
        ("one-character", True, "f"),
        ("longest", True, "ä" * 32),
        ("other-scripts", True, "ミエ-Жук"),
        ("simple-emoji", True, "flo😀"),
        ("combining-accent", True, "flo\u0308"),
        ("empty", False, ""),
        ("too-long", False, "a" * 33),
        ("space", False, "a b"),
        ("no-break-space", False, "a\u00a0b"),
        ("line-separator", False, "a\u2028b"),
        ("control-character", False, "a\u0000b"),
        ("zero-width-space", False, "flo\u200b"),
        ("byte-order-mark", False, "\ufeffflo"),
        ("right-to-left-override", False, "\u202eolf"),
        ("soft-hyphen", False, "f\u00adlo"),
        ("hangul-filler", False, "\u3164"),
        ("braille-blank", False, "flo\u2800"),
        ("variation-selector", False, "flo\ufe0f"),
        ("tag-character", False, "flo\U000e0061"),
        ("private-use", False, "flo\ue000"),
        ("at-sign", False, "fl@"),
        ("slash", False, "f/o"),
        ("backslash", False, "f\\o"),
    ]
    payload = decode_backup(example["ncryptsec"])
    assert payload is not None

    def changed(index: int, value: int) -> str:
        return encode_backup(payload[:index] + bytes([value]) + payload[index + 1 :])

    last = example["ncryptsec"][-1]
    backups = [
        ("official", True, example["ncryptsec"]),
        ("highest-cost", True, changed(1, 22)),
        ("excessive-cost", False, changed(1, 23)),
        ("weak-cost", False, changed(1, 15)),
        ("other-version", False, changed(0, 1)),
        ("highest-security-flag", True, changed(42, 2)),
        ("unknown-security-flag", False, changed(42, 3)),
        ("too-short", False, encode_backup(payload[:-1])),
        ("too-long", False, encode_backup(payload + b"\x00")),
        ("wrong-checksum", False, example["ncryptsec"][:-1] + ("q" if last != "q" else "p")),
        ("uppercase", False, example["ncryptsec"].upper()),
    ]
    output = {
        "vector_version": 1,
        "schema": "../openapi/hub-v1.yaml#/components/schemas/RegisterRequest",
        "description": (
            "Structural registration-request vectors only. They do not validate invites, "
            "NIP-98, NIP-49 cryptographic decryption, account uniqueness, or voice registration."
        ),
        "cases": cases,
        "nicknames": [{"name": name, "valid": valid, "nickname": value} for name, valid, value in nicknames],
        "backups": [{"name": name, "valid": valid, "ncryptsec": value} for name, valid, value in backups],
    }
    OUTPUT.write_text(json.dumps(output, ensure_ascii=False, indent=2) + "\n", encoding="utf-8")
    print(f"wrote {OUTPUT.relative_to(ROOT)} with {len(cases)} cases")


if __name__ == "__main__":
    main()
