#!/usr/bin/env python3
"""Validate release-publication vectors and signed OpenAPI examples."""

from __future__ import annotations

import hashlib
import json
from pathlib import Path
from typing import Any

import rfc8785
import yaml
from embit import ec
from jsonschema import Draft202012Validator, FormatChecker

ROOT = Path(__file__).resolve().parents[1]
DOMAIN = b"miese.gg/release-manifest/v1"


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

    paths = document["paths"]
    publish = paths["/api/v1/games/{game_id}/releases"]["post"]
    get_release = paths["/api/v1/releases/{release_id}"]["get"]
    assert publish["security"] == [{"NIP98": []}]
    assert get_release["security"] == [{"NIP98": []}]
    assert components["parameters"]["GameId"]["required"] is True
    assert components["parameters"]["ReleaseId"]["required"] is True
    assert components["schemas"]["PublishReleaseRequest"]["additionalProperties"] is False

    request = publish["requestBody"]["content"]["application/json"]["example"]
    response = publish["responses"]["201"]["content"]["application/json"]["example"]
    get_response = get_release["responses"]["200"]["content"]["application/json"]["example"]
    assert_valid("PublishReleaseRequest", request, "OpenAPI publish request")
    assert_valid("Release", response, "OpenAPI publish response")
    assert_valid("Release", get_response, "OpenAPI release lookup response")

    manifest = json.loads(request["manifest_json"])
    canonical = rfc8785.dumps(manifest)
    assert canonical.decode("utf-8") == request["manifest_json"]
    digest = hashlib.sha256(DOMAIN + b"\x00" + canonical).digest()
    public_key = ec.PublicKey.from_xonly(bytes.fromhex(manifest["signer_pubkey"]))
    signature = ec.SchnorrSig(bytes.fromhex(request["manifest_sig"]))
    assert public_key.schnorr_verify(signature, digest), "OpenAPI signature must be valid"
    assert response["manifest_json"] == request["manifest_json"]
    assert response["manifest_sig"] == request["manifest_sig"]

    for example in components["responses"]["ReleaseConflict"]["content"]["application/json"]["examples"].values():
        assert_valid("ReleaseConflictError", example["value"], "ReleaseConflict example")
    for example in components["responses"]["ReleaseInvalid"]["content"]["application/json"]["examples"].values():
        assert_valid("ApiError", example["value"], "ReleaseInvalid example")

    vectors = json.loads((ROOT / "test-vectors" / "release-publication-v1.json").read_text(encoding="utf-8"))
    request_validator = validator_for("PublishReleaseRequest")
    for case in vectors["cases"]:
        errors = list(request_validator.iter_errors(case["request"]))
        actual = not errors
        assert actual == case["valid"], f"{case['name']}: expected {case['valid']}, got {actual}: {errors}"
        print(f"PASS {case['name']}: {'accepted' if actual else 'rejected as required'}")

    print(f"PASS {len(vectors['cases'])}/{len(vectors['cases'])} publication wrapper cases")
    print("PASS release OpenAPI operations, examples, and cryptographic signature")


if __name__ == "__main__":
    main()
