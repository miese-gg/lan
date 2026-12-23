#!/usr/bin/env python3
"""Validate recovery vectors and OpenAPI backup/replacement examples."""

from __future__ import annotations

import json
from pathlib import Path
from typing import Any

import yaml
from jsonschema import Draft202012Validator, FormatChecker

ROOT = Path(__file__).resolve().parents[1]


def main() -> None:
    document = yaml.safe_load((ROOT / "openapi" / "hub-v1.yaml").read_text(encoding="utf-8"))
    components = document["components"]

    def validator_for(schema_name: str) -> Draft202012Validator:
        schema = {"$ref": f"#/components/schemas/{schema_name}", "components": components}
        Draft202012Validator.check_schema(schema)
        return Draft202012Validator(schema, format_checker=FormatChecker())

    def assert_valid(schema_name: str, example: Any, label: str) -> None:
        errors = list(validator_for(schema_name).iter_errors(example))
        assert not errors, f"{label}: {errors}"

    fetch = document["paths"]["/api/v1/auth/recovery/fetch"]["post"]
    replace = document["paths"]["/api/v1/auth/recovery/replace-key"]["post"]
    assert fetch["security"] == []
    assert replace["security"] == [{"NIP98": []}]
    assert fetch["requestBody"]["required"] is True
    assert replace["requestBody"]["required"] is True
    assert "404" not in fetch["responses"] and "404" not in replace["responses"]
    assert replace["responses"]["401"]["$ref"] == replace["responses"]["409"]["$ref"]
    assert components["schemas"]["RecoveryCode"]["writeOnly"] is True
    assert components["schemas"]["RecoveryBackup"]["properties"]["ncryptsec"]["readOnly"] is True
    assert components["schemas"]["RegisterResponse"]["$ref"] == "#/components/schemas/AccountWithVoice"
    assert components["schemas"]["RecoveryResponse"]["$ref"] == "#/components/schemas/AccountWithVoice"

    fetch_request = fetch["requestBody"]["content"]["application/json"]["example"]
    replace_request = replace["requestBody"]["content"]["application/json"]["example"]
    fetch_response = fetch["responses"]["200"]["content"]["application/json"]["example"]
    replace_response = replace["responses"]["200"]["content"]["application/json"]["example"]
    assert_valid("FetchRecoveryRequest", fetch_request, "OpenAPI fetch request")
    assert_valid("ReplaceKeyRequest", replace_request, "OpenAPI replace-key request")
    assert_valid("RecoveryBackup", fetch_response, "OpenAPI backup response")
    assert_valid("RecoveryResponse", replace_response, "OpenAPI replacement response")
    assert set(fetch_response) == {"ncryptsec"}
    assert "ncryptsec" not in replace_response and "mumble_secret" not in replace_response
    assert replace_response["voice_status"] == "pending"

    vectors = json.loads((ROOT / "test-vectors" / "recovery-v1.json").read_text(encoding="utf-8"))
    for case in vectors["cases"]:
        errors = list(validator_for(case["schema"]).iter_errors(case["request"]))
        actual = not errors
        assert actual == case["valid"], (
            f"{case['name']}: expected valid={case['valid']}, got {actual}: {errors}"
        )
        print(f"PASS {case['name']}: {'accepted' if actual else 'rejected as required'}")

    print(f"PASS {len(vectors['cases'])}/{len(vectors['cases'])} recovery vector outcomes")
    print("PASS recovery OpenAPI security modes, responses, sensitive fields, and generic errors")


if __name__ == "__main__":
    main()
