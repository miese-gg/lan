#!/usr/bin/env python3
"""Generate deterministic strict NIP-98 authentication vectors with synthetic keys."""

from __future__ import annotations

import base64
import hashlib
import json
from pathlib import Path
from typing import Any

from embit import ec

ROOT = Path(__file__).resolve().parents[1]
OUTPUT = ROOT / "test-vectors" / "nip98-v1.json"
SECRET = bytes.fromhex("33" * 32)
NOW = 1_800_000_000
URL = "http://lanbox.local:8080/api/v1/games?tag=modpack&q=foo%20bar"
BODY = b'{"slug":"quake-iii","title":"Quake III"}'
EMPTY_SHA256 = hashlib.sha256(b"").hexdigest()


def public_key(secret: bytes = SECRET) -> str:
    return ec.PrivateKey(secret).get_public_key().xonly().hex()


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


def finalize(event: dict[str, Any], secret: bytes = SECRET) -> dict[str, Any]:
    event["pubkey"] = public_key(secret)
    event["id"] = nostr_event_id(event)
    event["sig"] = ec.PrivateKey(secret).schnorr_sign(bytes.fromhex(event["id"])).serialize().hex()
    return {
        "id": event["id"],
        "pubkey": event["pubkey"],
        "created_at": event["created_at"],
        "kind": event["kind"],
        "tags": event["tags"],
        "content": event["content"],
        "sig": event["sig"],
    }


def make_event(
    url: str = URL,
    method: str = "GET",
    created_at: int = NOW,
    payload_hash: str | None = None,
    extra_tags: list[list[str]] | None = None,
    kind: int = 27235,
) -> dict[str, Any]:
    tags = [["u", url], ["method", method]]
    if payload_hash is not None:
        tags.append(["payload", payload_hash])
    if extra_tags:
        tags.extend(extra_tags)
    return finalize(
        {
            "id": "",
            "pubkey": "",
            "created_at": created_at,
            "kind": kind,
            "tags": tags,
            "content": "",
            "sig": "",
        }
    )


def authorization(event: dict[str, Any]) -> str:
    raw = json.dumps(event, ensure_ascii=False, separators=(",", ":")).encode("utf-8")
    return "Nostr " + base64.b64encode(raw).decode("ascii")


def make_case(
    name: str,
    event: dict[str, Any] | None,
    *,
    valid: bool,
    expected_error: str | None,
    method: str = "GET",
    url: str = URL,
    body: bytes | None = None,
    server_time: int = NOW,
    endpoint_policy: str = "member",
    key_status: str = "active",
    seen_event_ids: list[str] | None = None,
    authorization_override: str | None = None,
) -> dict[str, Any]:
    return {
        "name": name,
        "valid": valid,
        "expected_error": expected_error,
        "authorization": authorization_override or (authorization(event) if event else "Nostr !!!"),
        "server_time": server_time,
        "request": {
            "method": method,
            "url": url,
            "body_hex": body.hex() if body is not None else None,
        },
        "endpoint_policy": endpoint_policy,
        "key_status": key_status,
        "seen_event_ids": seen_event_ids or [],
        "expected_event_id": nostr_event_id(event) if event else None,
        "event": event,
    }


def flip_last_nibble(value: str) -> str:
    return value[:-1] + ("0" if value[-1] != "0" else "1")


def main() -> None:
    valid_get = make_event()
    body_hash = hashlib.sha256(BODY).hexdigest()
    valid_post = make_event(method="POST", payload_hash=body_hash)
    register_url = "http://lanbox.local:8080/api/v1/auth/register"
    replace_url = "http://lanbox.local:8080/api/v1/auth/recovery/replace-key"

    bad_id = make_event()
    bad_id["id"] = "00" * 32
    bad_signature = make_event()
    bad_signature["sig"] = flip_last_nibble(bad_signature["sig"])
    replay = make_event()

    duplicate_json = json.dumps(valid_get, separators=(",", ":")).replace(
        '"content":""', '"content":"","content":""'
    )
    duplicate_authorization = "Nostr " + base64.b64encode(duplicate_json.encode("utf-8")).decode("ascii")

    cases = [
        make_case("valid-get", valid_get, valid=True, expected_error=None),
        make_case(
            "valid-post-body",
            valid_post,
            valid=True,
            expected_error=None,
            method="POST",
            body=BODY,
        ),
        make_case(
            "valid-registration-new-key",
            make_event(url=register_url, method="POST", payload_hash=body_hash),
            valid=True,
            expected_error=None,
            method="POST",
            url=register_url,
            body=BODY,
            endpoint_policy="registration",
            key_status="new_key",
        ),
        make_case(
            "valid-key-replacement-new-key",
            make_event(url=replace_url, method="POST", payload_hash=body_hash),
            valid=True,
            expected_error=None,
            method="POST",
            url=replace_url,
            body=BODY,
            endpoint_policy="key_replacement",
            key_status="new_key",
        ),
        make_case(
            "valid-past-window-boundary",
            make_event(created_at=NOW - 60),
            valid=True,
            expected_error=None,
        ),
        make_case(
            "valid-future-window-boundary",
            make_event(created_at=NOW + 60),
            valid=True,
            expected_error=None,
        ),
        make_case(
            "invalid-old-timestamp",
            make_event(created_at=NOW - 61),
            valid=False,
            expected_error="timestamp_out_of_window",
        ),
        make_case(
            "invalid-future-timestamp",
            make_event(created_at=NOW + 61),
            valid=False,
            expected_error="timestamp_out_of_window",
        ),
        make_case(
            "invalid-url-mismatch",
            make_event(url="http://lanbox.local:8080/api/v1/games?tag=other"),
            valid=False,
            expected_error="url_mismatch",
        ),
        make_case(
            "invalid-method-mismatch",
            make_event(method="POST", payload_hash=body_hash),
            valid=False,
            expected_error="method_mismatch",
            body=BODY,
        ),
        make_case(
            "invalid-payload-hash",
            make_event(method="POST", payload_hash=hashlib.sha256(b"other").hexdigest()),
            valid=False,
            expected_error="payload_mismatch",
            method="POST",
            body=BODY,
        ),
        make_case(
            "invalid-missing-payload",
            make_event(method="POST"),
            valid=False,
            expected_error="missing_payload",
            method="POST",
            body=BODY,
        ),
        make_case(
            "invalid-unexpected-payload",
            make_event(payload_hash=EMPTY_SHA256),
            valid=False,
            expected_error="unexpected_payload",
        ),
        make_case(
            "invalid-unexpected-tag",
            make_event(extra_tags=[["client", "vector-generator"]]),
            valid=False,
            expected_error="unexpected_tag",
        ),
        make_case("valid-nonce", make_event(extra_tags=[["nonce", "11" * 16]]), valid=True, expected_error=None),
        make_case("valid-other-nonce", make_event(extra_tags=[["nonce", "22" * 16]]), valid=True, expected_error=None),
        make_case(
            "invalid-duplicate-nonce-tag",
            make_event(extra_tags=[["nonce", "11" * 16], ["nonce", "22" * 16]]),
            valid=False,
            expected_error="tag_cardinality",
        ),
        make_case(
            "invalid-duplicate-url-tag",
            make_event(extra_tags=[["u", URL]]),
            valid=False,
            expected_error="tag_cardinality",
        ),
        make_case(
            "invalid-event-id",
            bad_id,
            valid=False,
            expected_error="event_id_mismatch",
        ),
        make_case(
            "invalid-signature",
            bad_signature,
            valid=False,
            expected_error="invalid_signature",
        ),
        make_case(
            "invalid-replay",
            replay,
            valid=False,
            expected_error="replay",
            seen_event_ids=[replay["id"]],
        ),
        make_case(
            "invalid-revoked-key",
            make_event(),
            valid=False,
            expected_error="key_not_active",
            key_status="revoked",
        ),
        make_case(
            "invalid-unknown-member-key",
            make_event(),
            valid=False,
            expected_error="key_not_active",
            key_status="unknown",
        ),
        make_case(
            "invalid-base64",
            None,
            valid=False,
            expected_error="invalid_base64",
            authorization_override="Nostr !!!not-base64!!!",
        ),
        make_case(
            "invalid-duplicate-json-key",
            valid_get,
            valid=False,
            expected_error="duplicate_key",
            authorization_override=duplicate_authorization,
        ),
        make_case(
            "invalid-event-kind",
            make_event(kind=27234),
            valid=False,
            expected_error="schema_invalid",
        ),
    ]

    document = {
        "vector_version": 1,
        "profile": "miese.gg/strict-nip98/v1",
        "secret_key_warning": "All secret keys are synthetic test material only.",
        "secret_key_hex": SECRET.hex(),
        "public_key_hex": public_key(),
        "cases": cases,
    }
    OUTPUT.parent.mkdir(parents=True, exist_ok=True)
    OUTPUT.write_text(json.dumps(document, ensure_ascii=False, indent=2) + "\n", encoding="utf-8")
    print(f"wrote {OUTPUT.relative_to(ROOT)} with {len(cases)} cases")


if __name__ == "__main__":
    main()
