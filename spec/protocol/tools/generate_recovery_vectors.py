#!/usr/bin/env python3
"""Generate structural backup-fetch and lost-key recovery vectors."""

from __future__ import annotations

import copy
import json
from pathlib import Path
from typing import Any

import yaml

ROOT = Path(__file__).resolve().parents[1]
OPENAPI = ROOT / "openapi" / "hub-v1.yaml"
OUTPUT = ROOT / "test-vectors" / "recovery-v1.json"


def main() -> None:
    document = yaml.safe_load(OPENAPI.read_text(encoding="utf-8"))
    paths = document["paths"]
    fetch = paths["/api/v1/auth/recovery/fetch"]["post"]["requestBody"]["content"]["application/json"]["example"]
    replace = paths["/api/v1/auth/recovery/replace-key"]["post"]["requestBody"]["content"]["application/json"]["example"]

    def case(name: str, schema: str, valid: bool, request: dict[str, Any]) -> dict[str, Any]:
        return {"name": name, "schema": schema, "valid": valid, "request": request}

    fetch_missing = copy.deepcopy(fetch)
    del fetch_missing["recovery_code"]
    fetch_short = copy.deepcopy(fetch)
    fetch_short["recovery_code"] = "SHORT"
    fetch_extra = copy.deepcopy(fetch)
    fetch_extra["pubkey"] = replace["pubkey"]
    replace_missing = copy.deepcopy(replace)
    del replace_missing["pubkey"]
    replace_upper = copy.deepcopy(replace)
    replace_upper["pubkey"] = replace_upper["pubkey"].upper()
    replace_bad_backup = copy.deepcopy(replace)
    replace_bad_backup["ncryptsec"] = "ncryptsec1invalid!"
    replace_short_mumble = copy.deepcopy(replace)
    replace_short_mumble["mumble_secret"] = "short"
    replace_nickname = copy.deepcopy(replace)
    replace_nickname["nickname"] = "flo"
    replace_short_code = copy.deepcopy(replace)
    replace_short_code["recovery_code"] = "SHORT"

    cases = [
        case("valid-fetch-backup", "FetchRecoveryRequest", True, fetch),
        case("valid-replace-key", "ReplaceKeyRequest", True, replace),
        case("invalid-fetch-missing-code", "FetchRecoveryRequest", False, fetch_missing),
        case("invalid-fetch-short-code", "FetchRecoveryRequest", False, fetch_short),
        case("invalid-fetch-unexpected-pubkey", "FetchRecoveryRequest", False, fetch_extra),
        case("invalid-replace-missing-pubkey", "ReplaceKeyRequest", False, replace_missing),
        case("invalid-replace-uppercase-pubkey", "ReplaceKeyRequest", False, replace_upper),
        case("invalid-replace-ncryptsec-character", "ReplaceKeyRequest", False, replace_bad_backup),
        case("invalid-replace-short-mumble-secret", "ReplaceKeyRequest", False, replace_short_mumble),
        case("invalid-replace-unexpected-nickname", "ReplaceKeyRequest", False, replace_nickname),
        case("invalid-replace-short-code", "ReplaceKeyRequest", False, replace_short_code),
    ]
    output = {
        "vector_version": 1,
        "schema": "../openapi/hub-v1.yaml#/components/schemas",
        "description": (
            "Structural recovery-request vectors only. They do not validate code state, "
            "NIP-98, NIP-49 decryption, key activation, ownership, or Mumble rotation."
        ),
        "cases": cases,
    }
    OUTPUT.write_text(json.dumps(output, ensure_ascii=False, indent=2) + "\n", encoding="utf-8")
    print(f"wrote {OUTPUT.relative_to(ROOT)} with {len(cases)} cases")


if __name__ == "__main__":
    main()
