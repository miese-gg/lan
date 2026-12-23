#!/usr/bin/env python3
"""Validate OpenAPI consistency and all release-manifest vector outcomes."""

from __future__ import annotations

import hashlib
import json
import re
from pathlib import Path
from typing import Any

import rfc8785
import yaml
from embit import ec
from jsonschema import Draft202012Validator, FormatChecker
from release_manifest_semantics import validate_manifest as semantic_errors

ROOT = Path(__file__).resolve().parents[1]
DOMAIN = b"miese.gg/release-manifest/v1"


class DuplicateKeyError(ValueError):
    pass


def load_json(path: Path) -> Any:
    return json.loads(path.read_text(encoding="utf-8"))


def reject_duplicate_keys(pairs: list[tuple[str, Any]]) -> dict[str, Any]:
    result: dict[str, Any] = {}
    for key, value in pairs:
        if key in result:
            raise DuplicateKeyError(key)
        result[key] = value
    return result


def canonical(manifest: dict[str, Any]) -> bytes:
    return rfc8785.dumps(manifest)


def digest(canonical_bytes: bytes) -> bytes:
    return hashlib.sha256(DOMAIN + b"\x00" + canonical_bytes).digest()


def schema_validator() -> Draft202012Validator:
    schema = load_json(ROOT / "schemas" / "release-manifest-v1.schema.json")
    Draft202012Validator.check_schema(schema)
    return Draft202012Validator(schema, format_checker=FormatChecker())


def validate_openapi() -> None:
    version = (ROOT / "VERSION").read_text(encoding="utf-8").strip()
    document = yaml.safe_load((ROOT / "openapi" / "hub-v1.yaml").read_text(encoding="utf-8"))
    assert document["openapi"] == "3.1.0"
    assert document["info"]["version"] == version
    assert "/api/meta" in document["paths"]
    assert document["paths"]["/api/meta"]["get"]["security"] == []
    assert document["components"]["securitySchemes"]["NIP98"]["name"] == "Authorization"
    print(f"PASS OpenAPI discovery contract and VERSION={version}")


def validate_structural(validator: Draft202012Validator) -> None:
    vectors = load_json(ROOT / "test-vectors" / "release-manifest-v1.json")
    for case in vectors["cases"]:
        errors = list(validator.iter_errors(case["manifest"]))
        actual = not errors
        assert actual == case["valid"], f"{case['name']}: expected {case['valid']}, got {actual}: {errors}"
        if case["valid"]:
            assert not semantic_errors(case["manifest"]), f"{case['name']}: valid fixture has semantic errors"
    print(f"PASS {len(vectors['cases'])}/{len(vectors['cases'])} structural vector outcomes")


def validate_semantics(validator: Draft202012Validator) -> None:
    vectors = load_json(ROOT / "test-vectors" / "release-manifest-semantics-v1.json")
    for case in vectors["cases"]:
        schema_errors = list(validator.iter_errors(case["manifest"]))
        assert not schema_errors, f"{case['name']}: fixture is not schema-valid: {schema_errors}"
        actual_errors = semantic_errors(case["manifest"])
        assert actual_errors == case["expected_errors"], (
            f"{case['name']}: expected {case['expected_errors']}, got {actual_errors}"
        )
        assert (not actual_errors) == case["valid"], case["name"]
        print(f"PASS {case['name']}: {', '.join(actual_errors) or 'semantics accepted'}")
    print(f"PASS {len(vectors['cases'])}/{len(vectors['cases'])} semantic vector outcomes")


def rejection_reason(case: dict[str, Any], validator: Draft202012Validator) -> str | None:
    try:
        parsed = json.loads(case["submitted_json"], object_pairs_hook=reject_duplicate_keys)
    except DuplicateKeyError:
        return "duplicate_key"
    except json.JSONDecodeError:
        return "invalid_json"

    if parsed != case["manifest"]:
        return "submitted_manifest_mismatch"
    if list(validator.iter_errors(parsed)):
        return "schema_invalid"
    if semantic_errors(parsed):
        return "semantic_invalid"
    if case["submitted_json"].encode("utf-8") != canonical(case["manifest"]):
        return "noncanonical_json"

    pubkey_hex = case["public_key_hex"]
    if not re.fullmatch(r"[0-9a-f]{64}", pubkey_hex):
        return "invalid_public_key_encoding"
    if case["manifest"]["signer_pubkey"] != pubkey_hex:
        return "signer_mismatch"

    signature_hex = case["signature_hex"]
    if not re.fullmatch(r"[0-9a-f]{128}", signature_hex):
        return "invalid_signature_encoding"

    public_key = ec.PublicKey.from_xonly(bytes.fromhex(pubkey_hex))
    signature = ec.SchnorrSig(bytes.fromhex(signature_hex))
    if not public_key.schnorr_verify(signature, digest(canonical(case["manifest"]))):
        return "signature_mismatch"
    return None


def validate_signing(validator: Draft202012Validator) -> None:
    vectors = load_json(ROOT / "test-vectors" / "release-manifest-signing-v1.json")
    assert vectors["domain_separator_hex"] == DOMAIN.hex()
    for case in vectors["cases"]:
        # Metadata must describe the included manifest correctly, independently of the
        # expected accept/reject outcome of the submitted JSON and signature.
        expected_canonical = canonical(case["manifest"])
        assert case["canonical_json"].encode("utf-8") == expected_canonical, case["name"]
        assert case["digest_hex"] == digest(expected_canonical).hex(), case["name"]

        reason = rejection_reason(case, validator)
        actual = reason is None
        assert actual == case["valid"], (
            f"{case['name']}: expected valid={case['valid']}, got {actual}, reason={reason}"
        )
        assert reason == case["expected_error"], (
            f"{case['name']}: expected error={case['expected_error']}, got {reason}"
        )
        print(f"PASS {case['name']}: {reason or 'signature accepted'}")
    print(f"PASS {len(vectors['cases'])}/{len(vectors['cases'])} signing vector outcomes")


def main() -> None:
    validate_openapi()
    validator = schema_validator()
    validate_structural(validator)
    validate_semantics(validator)
    validate_signing(validator)
    print("PASS all protocol validation checks")


if __name__ == "__main__":
    main()
