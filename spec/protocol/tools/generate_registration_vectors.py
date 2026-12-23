#!/usr/bin/env python3
"""Generate structural registration-request vectors from the OpenAPI example."""

from __future__ import annotations

import copy
import json
from pathlib import Path
from typing import Any

import yaml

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
    output = {
        "vector_version": 1,
        "schema": "../openapi/hub-v1.yaml#/components/schemas/RegisterRequest",
        "description": (
            "Structural registration-request vectors only. They do not validate invites, "
            "NIP-98, NIP-49 cryptographic decryption, account uniqueness, or voice registration."
        ),
        "cases": cases,
    }
    OUTPUT.write_text(json.dumps(output, ensure_ascii=False, indent=2) + "\n", encoding="utf-8")
    print(f"wrote {OUTPUT.relative_to(ROOT)} with {len(cases)} cases")


if __name__ == "__main__":
    main()
