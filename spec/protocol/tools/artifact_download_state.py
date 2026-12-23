"""Deterministic content-addressed artifact download and single-range model."""

from __future__ import annotations

import re
from typing import Any


def result(
    status: int,
    reason: str,
    *,
    error: str | None = None,
    body: bytes | None = None,
    content_range: str | None = None,
    etag: str | None = None,
    content_type: str = "application/json",
) -> dict[str, Any]:
    return {
        "status": status,
        "error": error,
        "reason": reason,
        "body_hex": body.hex() if body is not None else None,
        "content_length": len(body) if body is not None else None,
        "content_range": content_range,
        "etag": etag,
        "accept_ranges": "bytes",
        "content_type": content_type,
    }


def parse_range(header: str, size: int) -> tuple[int, int] | dict[str, Any]:
    value = header.strip()
    if not value.startswith("bytes="):
        return result(400, "invalid_unit", error="invalid_request")
    spec = value[len("bytes=") :]
    if "," in spec:
        return result(400, "multiple_ranges", error="invalid_request")
    if spec.count("-") != 1:
        return result(400, "invalid_range", error="invalid_request")
    start_text, end_text = spec.split("-", 1)
    if not start_text and not end_text:
        return result(400, "invalid_range", error="invalid_request")
    if start_text and not re.fullmatch(r"[0-9]+", start_text):
        return result(400, "invalid_range", error="invalid_request")
    if end_text and not re.fullmatch(r"[0-9]+", end_text):
        return result(400, "invalid_range", error="invalid_request")

    if not start_text:
        suffix_length = int(end_text)
        if suffix_length == 0:
            return result(416, "unsatisfiable", error="range_not_satisfiable", content_range=f"bytes */{size}")
        start = max(0, size - suffix_length)
        end = size - 1
    else:
        start = int(start_text)
        end = size - 1 if not end_text else min(int(end_text), size - 1)
        if start >= size or end < start:
            return result(416, "unsatisfiable", error="range_not_satisfiable", content_range=f"bytes */{size}")
    return start, end


def download(state: dict[str, Any], request: dict[str, Any]) -> dict[str, Any]:
    sha256 = request["sha256"]
    artifact = state["artifacts"].get(sha256)
    if artifact is None:
        return result(404, "artifact_missing", error="artifact_not_found")
    content = artifact["bytes"]
    size = len(content)
    header = request.get("range")
    etag = f'"{sha256}"'
    if header is None:
        return result(200, "ok", body=content, etag=etag, content_type=artifact["mime"])

    selected = parse_range(header, size)
    if isinstance(selected, dict):
        return selected
    start, end = selected
    body = content[start : end + 1]
    return result(
        206,
        "ok",
        body=body,
        content_range=f"bytes {start}-{end}/{size}",
        etag=etag,
        content_type=artifact["mime"],
    )
