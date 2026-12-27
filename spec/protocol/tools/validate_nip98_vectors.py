#!/usr/bin/env python3
"""Validate strict NIP-98 schema and signed authorization-header vectors."""

from __future__ import annotations

import base64
import binascii
import copy
import hashlib
import json
import re
from pathlib import Path
from typing import Any

from embit import ec
from jsonschema import Draft202012Validator

ROOT = Path(__file__).resolve().parents[1]


class DuplicateKeyError(ValueError):
    pass


def reject_duplicate_keys(pairs: list[tuple[str, Any]]) -> dict[str, Any]:
    result: dict[str, Any] = {}
    for key, value in pairs:
        if key in result:
            raise DuplicateKeyError(key)
        result[key] = value
    return result


def nostr_event_id(event: dict[str, Any]) -> str:
    serialized = json.dumps(
        [
            0,
            event["pubkey"],
            event["created_at"],
            event["kind"],
            event["tags"],
            event["content"],
        ],
        ensure_ascii=False,
        allow_nan=False,
        separators=(",", ":"),
    ).encode("utf-8")
    return hashlib.sha256(serialized).hexdigest()


def decode_authorization(header: str) -> dict[str, Any] | str:
    if not header.startswith("Nostr "):
        return "invalid_authorization"
    token = header[len("Nostr ") :]
    try:
        decoded = base64.b64decode(token.encode("ascii"), validate=True)
    except (UnicodeEncodeError, binascii.Error, ValueError):
        return "invalid_base64"
    if base64.b64encode(decoded).decode("ascii") != token:
        return "invalid_base64"
    if decoded.startswith(b"\xef\xbb\xbf"):
        return "invalid_json"
    try:
        return json.loads(decoded, object_pairs_hook=reject_duplicate_keys)
    except DuplicateKeyError:
        return "duplicate_key"
    except (UnicodeDecodeError, json.JSONDecodeError):
        return "invalid_json"


def tag_values(event: dict[str, Any], name: str) -> list[str]:
    return [tag[1] for tag in event["tags"] if tag[0] == name]


def rejection_reason(
    case: dict[str, Any], validator: Draft202012Validator
) -> str | None:
    event = decode_authorization(case["authorization"])
    if isinstance(event, str):
        return event
    if not isinstance(event, dict) or list(validator.iter_errors(event)):
        return "schema_invalid"

    expected_id = nostr_event_id(event)
    if event["id"] != expected_id:
        return "event_id_mismatch"
    try:
        public_key = ec.PublicKey.from_xonly(bytes.fromhex(event["pubkey"]))
        signature = ec.SchnorrSig(bytes.fromhex(event["sig"]))
        signature_valid = public_key.schnorr_verify(signature, bytes.fromhex(expected_id))
    except (ValueError, TypeError):
        signature_valid = False
    if not signature_valid:
        return "invalid_signature"

    if abs(case["server_time"] - event["created_at"]) > 60:
        return "timestamp_out_of_window"

    if any(tag[0] not in {"u", "method", "payload", "nonce"} for tag in event["tags"]):
        return "unexpected_tag"
    urls = tag_values(event, "u")
    methods = tag_values(event, "method")
    payloads = tag_values(event, "payload")
    if len(urls) != 1 or len(methods) != 1 or len(tag_values(event, "nonce")) > 1:
        return "tag_cardinality"

    request = case["request"]
    try:
        urls[0].encode("ascii")
    except UnicodeEncodeError:
        return "url_mismatch"
    if urls[0] != request["url"]:
        return "url_mismatch"
    if methods[0] not in {"GET", "POST", "PUT", "PATCH", "DELETE"}:
        return "method_mismatch"
    if methods[0] != request["method"]:
        return "method_mismatch"

    body = bytes.fromhex(request["body_hex"]) if request["body_hex"] is not None else None
    if body is None:
        if payloads:
            return "unexpected_payload"
    else:
        if not payloads:
            return "missing_payload"
        if len(payloads) != 1:
            return "tag_cardinality"
        if payloads[0] != hashlib.sha256(body).hexdigest():
            return "payload_mismatch"

    if event["id"] in case["seen_event_ids"]:
        return "replay"

    policy = case["endpoint_policy"]
    key_status = case["key_status"]
    if policy == "member" and key_status != "active":
        return "key_not_active"
    if policy in {"registration", "key_replacement"} and key_status != "new_key":
        return "key_not_active"
    if policy not in {"member", "registration", "key_replacement"}:
        raise AssertionError(f"unknown vector endpoint policy: {policy}")
    return None


def main() -> None:
    schema = json.loads((ROOT / "schemas" / "nip98-event-v1.schema.json").read_text())
    Draft202012Validator.check_schema(schema)
    validator = Draft202012Validator(schema)
    vectors = json.loads((ROOT / "test-vectors" / "nip98-v1.json").read_text())

    for case in vectors["cases"]:
        event = case["event"]
        if event is not None:
            assert case["expected_event_id"] == nostr_event_id(event), case["name"]
            schema_errors = list(validator.iter_errors(event))
            if case["expected_error"] != "schema_invalid":
                assert not schema_errors, f"{case['name']}: invalid fixture metadata: {schema_errors}"

        reason = rejection_reason(case, validator)
        actual = reason is None
        assert actual == case["valid"], (
            f"{case['name']}: expected valid={case['valid']}, got {actual}, reason={reason}"
        )
        assert reason == case["expected_error"], (
            f"{case['name']}: expected error={case['expected_error']}, got {reason}"
        )
        print(f"PASS {case['name']}: {reason or 'request accepted'}")

    # Explicit stateful sequence: first use reserves the ID, second use is a replay.
    first = copy.deepcopy(next(case for case in vectors["cases"] if case["name"] == "valid-get"))
    first["seen_event_ids"] = []
    assert rejection_reason(first, validator) is None
    replay = copy.deepcopy(first)
    replay["seen_event_ids"] = [first["event"]["id"]]
    assert rejection_reason(replay, validator) == "replay"
    print("PASS stateful first-use/replay sequence")

    # Equal requests in the same second are different events because of their nonces.
    first, second = (next(case for case in vectors["cases"] if case["name"] == name) for name in ("valid-nonce", "valid-other-nonce"))
    assert first["request"] == second["request"] and first["server_time"] == second["server_time"]
    assert rejection_reason({**second, "seen_event_ids": [first["event"]["id"]]}, validator) is None
    print("PASS equal requests with different nonces")

    print(f"PASS {len(vectors['cases'])}/{len(vectors['cases'])} NIP-98 vector outcomes")


if __name__ == "__main__":
    main()
