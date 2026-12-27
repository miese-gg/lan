#!/usr/bin/env python3
"""Validate registration vectors and the OpenAPI registration/identity examples."""

from __future__ import annotations

import json
from pathlib import Path
from typing import Any

import yaml
from jsonschema import Draft202012Validator, FormatChecker
from registration_rules import backup_valid, nickname_valid

ROOT = Path(__file__).resolve().parents[1]


def load_document() -> dict[str, Any]:
    return yaml.safe_load((ROOT / "openapi" / "hub-v1.yaml").read_text(encoding="utf-8"))


def validator_for(document: dict[str, Any], schema_name: str) -> Draft202012Validator:
    schema = {
        "$ref": f"#/components/schemas/{schema_name}",
        "components": document["components"],
    }
    Draft202012Validator.check_schema(schema)
    return Draft202012Validator(schema, format_checker=FormatChecker())


def assert_valid(document: dict[str, Any], schema_name: str, example: Any, label: str) -> None:
    validator = validator_for(document, schema_name)
    errors = list(validator.iter_errors(example))
    assert not errors, f"{label}: {errors}"


def main() -> None:
    document = load_document()
    register = document["paths"]["/api/v1/auth/register"]["post"]
    me = document["paths"]["/api/v1/auth/me"]["get"]
    request_example = register["requestBody"]["content"]["application/json"]["example"]

    assert register["security"] == [{"NIP98": []}]
    assert me["security"] == [{"NIP98": []}]
    assert register["requestBody"]["required"] is True
    assert document["components"]["schemas"]["RegisterRequest"]["additionalProperties"] is False
    assert document["components"]["schemas"]["Ncryptsec"]["writeOnly"] is True
    assert document["components"]["schemas"]["MumbleSecret"]["writeOnly"] is True
    assert document["components"]["schemas"]["RegisterRequest"]["properties"]["invite_code"]["writeOnly"] is True
    # This is the x-only key for the private key in NIP-49's official decryption vector.
    assert request_example["pubkey"] == "672a31bfc59d3f04548ec9b7daeeba2f61814e8ccc40448045007f5479f693a3"
    assert_valid(document, "RegisterRequest", request_example, "OpenAPI registration request")

    response_201 = register["responses"]["201"]["content"]["application/json"]["example"]
    response_me = me["responses"]["200"]["content"]["application/json"]["example"]
    assert_valid(document, "RegisterResponse", response_201, "OpenAPI registration response")
    assert_valid(document, "AuthIdentity", response_me, "OpenAPI auth/me response")
    for response in (response_201, response_me):
        assert "ncryptsec" not in response and "mumble_secret" not in response

    assert register["responses"]["401"]["$ref"] == register["responses"]["409"]["$ref"]
    for name, response in document["components"]["responses"].items():
        content = response["content"]["application/json"]
        examples = [content["example"]] if "example" in content else [item["value"] for item in content["examples"].values()]
        for example in examples:
            assert_valid(document, "ApiError", example, f"{name} error example")
    assert document["components"]["responses"]["RegistrationRejected"]["content"]["application/json"]["example"] == {
        "error": "registration_rejected"
    }

    vectors = json.loads((ROOT / "test-vectors" / "registration-v1.json").read_text(encoding="utf-8"))
    request_validator = validator_for(document, "RegisterRequest")
    for case in vectors["cases"]:
        errors = list(request_validator.iter_errors(case["request"]))
        actual = not errors
        assert actual == case["valid"], (
            f"{case['name']}: expected valid={case['valid']}, got {actual}: {errors}"
        )
        print(f"PASS {case['name']}: {'accepted' if actual else 'rejected as required'}")

    # Every valid request must also satisfy the rules beyond the schema.
    for case in vectors["cases"]:
        if case["valid"]:
            assert nickname_valid(case["request"]["nickname"]) and backup_valid(case["request"]["ncryptsec"]), case["name"]
    nickname_schema = validator_for(document, "Nickname")
    for case in vectors["nicknames"]:
        assert nickname_valid(case["nickname"]) == case["valid"], case["name"]
        assert not case["valid"] or nickname_schema.is_valid(case["nickname"]), f"{case['name']}: schema is stricter"
    for case in vectors["backups"]:
        assert backup_valid(case["ncryptsec"]) == case["valid"], case["name"]
    print(f"PASS {len(vectors['nicknames'])} nickname and {len(vectors['backups'])} backup rules")
    print(f"PASS {len(vectors['cases'])}/{len(vectors['cases'])} registration vector outcomes")
    print("PASS registration/auth-me OpenAPI operations, responses, sensitive fields, and generic errors")


if __name__ == "__main__":
    main()
