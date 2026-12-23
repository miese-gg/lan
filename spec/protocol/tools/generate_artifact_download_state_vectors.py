#!/usr/bin/env python3
"""Generate full and single-range artifact-download vectors."""

from __future__ import annotations

import hashlib
import json
from pathlib import Path
from typing import Any

ROOT = Path(__file__).resolve().parents[1]
OUTPUT = ROOT / "test-vectors" / "artifact-download-state-v1.json"
CONTENT = b"abcdefgh"
HASH = hashlib.sha256(CONTENT).hexdigest()


def expected(status: int, reason: str, **values: Any) -> dict[str, Any]:
    result = {
        "status": status,
        "reason": reason,
        "body_hex": None,
        "content_length": None,
        "content_range": None,
        "content_type": "application/json",
        "etag": None,
        "accept_ranges": "bytes",
    }
    result.update(values)
    return result


def success(status: int, body: bytes, **overrides: Any) -> dict[str, Any]:
    values = {
        "body_hex": body.hex(),
        "content_length": len(body),
        "content_type": "application/octet-stream",
        "etag": f'"{HASH}"',
    }
    values.update(overrides)
    return expected(status, "ok", **values)


def case(name: str, range_header: str | None, outcome: dict[str, Any], sha256: str = HASH) -> dict[str, Any]:
    return {
        "name": name,
        "request": {"sha256": sha256, "range": range_header},
        "expected": outcome,
    }


def main() -> None:
    fixtures = {
        "artifacts": {
            HASH: {"bytes": CONTENT, "mime": "application/octet-stream"},
        }
    }
    cases = [
        case("valid-full-download", None, success(200, CONTENT)),
        case("valid-first-byte", "bytes=0-0", success(206, b"a", content_range="bytes 0-0/8")),
        case("valid-middle-range", "bytes=3-5", success(206, b"def", content_range="bytes 3-5/8")),
        case("valid-open-ended-range", "bytes=3-", success(206, b"defgh", content_range="bytes 3-7/8")),
        case("valid-open-start-full-body", "bytes=0-", success(206, CONTENT, content_range="bytes 0-7/8")),
        case("valid-exact-full-range", "bytes=0-7", success(206, CONTENT, content_range="bytes 0-7/8")),
        case("valid-suffix-range", "bytes=-3", success(206, b"fgh", content_range="bytes 5-7/8")),
        case("valid-suffix-equal-to-size", "bytes=-8", success(206, CONTENT, content_range="bytes 0-7/8")),
        case("valid-suffix-larger-than-size", "bytes=-20", success(206, CONTENT, content_range="bytes 0-7/8")),
        case("valid-end-clamped-to-size", "bytes=1-999", success(206, b"bcdefgh", content_range="bytes 1-7/8")),
        case("valid-last-two-bytes", "bytes=6-7", success(206, b"gh", content_range="bytes 6-7/8")),
        case("valid-outer-header-whitespace", "  bytes=3-5  ", success(206, b"def", content_range="bytes 3-5/8")),
        case("invalid-start-at-size", "bytes=8-", expected(416, "unsatisfiable", content_range="bytes */8")),
        case("invalid-start-beyond-size", "bytes=20-30", expected(416, "unsatisfiable", content_range="bytes */8")),
        case("invalid-reversed-range", "bytes=5-2", expected(416, "unsatisfiable", content_range="bytes */8")),
        case("invalid-zero-suffix", "bytes=-0", expected(416, "unsatisfiable", content_range="bytes */8")),
        case("invalid-empty-range", "bytes=", expected(400, "invalid_range")),
        case("invalid-non-numeric-range", "bytes=a-b", expected(400, "invalid_range")),
        case("invalid-multiple-ranges", "bytes=0-1,3-4", expected(400, "multiple_ranges")),
        case("invalid-range-unit", "items=0-1", expected(400, "invalid_unit")),
        case("invalid-double-hyphen", "bytes=3--5", expected(400, "invalid_range")),
        case("invalid-double-equals", "bytes==3-5", expected(400, "invalid_range")),
        case("invalid-missing-artifact", None, expected(404, "artifact_missing"), sha256="11" * 32),
    ]
    output = {
        "vector_version": 1,
        "description": "Full and single-range downloads with exact bodies, lengths, ETags, and Content-Range behavior.",
        "fixtures": fixtures,
        "cases": cases,
    }

    def jsonable(value: Any) -> Any:
        if isinstance(value, bytes):
            return {"$bytes_hex": value.hex()}
        if isinstance(value, dict):
            return {key: jsonable(item) for key, item in value.items()}
        if isinstance(value, list):
            return [jsonable(item) for item in value]
        return value

    OUTPUT.write_text(json.dumps(jsonable(output), indent=2) + "\n", encoding="utf-8")
    print(f"wrote {OUTPUT.relative_to(ROOT)} with {len(cases)} cases")


if __name__ == "__main__":
    main()
