#!/usr/bin/env python3
"""Generate stateful resumable-upload vectors using real bytes and SHA-256."""

from __future__ import annotations

import copy
import hashlib
import json
from pathlib import Path
from typing import Any

ROOT = Path(__file__).resolve().parents[1]
OUTPUT = ROOT / "test-vectors" / "artifact-upload-state-v1.json"
CONTENT = b"abcdefgh"
FULL_CONTENT = b"fullgame"
NEW_CONTENT = b"newgame"
EXPIRED_CONTENT = b"expired"
HASH = hashlib.sha256(CONTENT).hexdigest()
FULL_HASH = hashlib.sha256(FULL_CONTENT).hexdigest()
NEW_HASH = hashlib.sha256(NEW_CONTENT).hexdigest()
EXPIRED_HASH = hashlib.sha256(EXPIRED_CONTENT).hexdigest()
UNUSED_SINCE = 1000
DELETABLE_AT = UNUSED_SINCE + 7 * 86400


def operation(action: str, **overrides: Any) -> dict[str, Any]:
    result = {"action": action, "owner": "user_flo_1234", "now": 1500, "commit_ok": True}
    result.update(overrides)
    return result


def declaration(content: bytes, **overrides: Any) -> dict[str, Any]:
    request = {
        "expected_sha256": hashlib.sha256(content).hexdigest(),
        "expected_size": len(content),
        "filename": "quake3.zip",
        "mime": "application/octet-stream",
    }
    request.update(overrides)
    return request


def create(content: bytes, upload_id: str = "upload-new", **overrides: Any) -> dict[str, Any]:
    request = overrides.pop("request", declaration(content))
    return operation("create", upload_id=upload_id, request=request, **overrides)


def patch(upload_id: str, offset: int, chunk: bytes, **overrides: Any) -> dict[str, Any]:
    return operation("patch", upload_id=upload_id, offset=offset, chunk_hex=chunk.hex(), **overrides)


def complete(upload_id: str, **overrides: Any) -> dict[str, Any]:
    return operation("complete", upload_id=upload_id, **overrides)


def status(upload_id: str, **overrides: Any) -> dict[str, Any]:
    return operation("status", upload_id=upload_id, **overrides)


def expected(status: int, reason: str, **values: Any) -> dict[str, Any]:
    result = {"status": status, "reason": reason}
    result.update({key: value for key, value in values.items() if value is not None})
    return result


def initial_final(fixtures: dict[str, Any]) -> dict[str, Any]:
    return {
        "session_status": {key: value["status"] for key, value in fixtures["sessions"].items()},
        "offsets": {key: value["offset"] for key, value in fixtures["sessions"].items()},
        "temp_hex": {key: (value["temp_bytes"].hex() if value["temp_bytes"] is not None else None) for key, value in fixtures["sessions"].items()},
        "artifacts": {key: value["bytes"].hex() for key, value in fixtures["artifacts"].items()},
        "expires_at": {key: value["expires_at"] for key, value in fixtures["sessions"].items()},
    }


def final(fixtures: dict[str, Any], **updates: Any) -> dict[str, Any]:
    result = initial_final(fixtures)
    for key in ("session_status", "offsets", "temp_hex", "artifacts", "expires_at"):
        if key in updates:
            result[key].update(updates[key])
    return result


def with_new_session(base: dict[str, Any], upload_id: str, expires_at: int) -> dict[str, Any]:
    base["session_status"][upload_id] = "receiving"
    base["offsets"][upload_id] = 0
    base["temp_hex"][upload_id] = ""
    base["expires_at"][upload_id] = expires_at
    return base


def case(name: str, operations: list[dict[str, Any]], outcomes: list[dict[str, Any]], final_state: dict[str, Any], mode: str = "sequence") -> dict[str, Any]:
    return {"name": name, "mode": mode, "operations": operations, "expected": outcomes, "final": final_state}


def jsonable(value: Any) -> Any:
    if isinstance(value, bytes):
        return {"$bytes_hex": value.hex()}
    if isinstance(value, dict):
        return {key: jsonable(item) for key, item in value.items()}
    if isinstance(value, list):
        return [jsonable(item) for item in value]
    return value


def session(upload_id: str, expected_hash: str, size: int, temp: bytes | None, status: str, expires_at: int = 2000) -> dict[str, Any]:
    return {
        "id": upload_id,
        "owner": "user_flo_1234",
        "expected_sha256": expected_hash,
        "expected_size": size,
        "filename": "quake3.zip",
        "mime": "application/octet-stream",
        "offset": 0 if temp is None else len(temp),
        "temp_bytes": temp,
        "status": status,
        "expires_at": expires_at,
    }


def main() -> None:
    fixtures = {
        "max_chunk_size": 4,
        "sessions": {
            "upload-1": session("upload-1", HASH, len(CONTENT), b"", "receiving"),
            "upload-partial": session("upload-partial", HASH, len(CONTENT), b"abc", "receiving"),
            "upload-full-new": session("upload-full-new", FULL_HASH, len(FULL_CONTENT), FULL_CONTENT, "awaiting_completion"),
            "upload-wrong-hash": session("upload-wrong-hash", "00" * 32, len(CONTENT), CONTENT, "awaiting_completion"),
            "upload-complete": session("upload-complete", HASH, len(CONTENT), None, "complete"),
            "upload-expired": session("upload-expired", EXPIRED_HASH, len(EXPIRED_CONTENT), b"exp", "receiving", 1400),
            "upload-retry": session("upload-retry", HASH, len(CONTENT), b"abc", "receiving"),
        },
        "artifacts": {
            HASH: {"bytes": CONTENT, "filename": "quake3.zip", "mime": "application/octet-stream", "referenced": False, "unused_since": UNUSED_SINCE},
        },
    }
    # A completed session has no temporary bytes, but its offset remains the artifact size.
    fixtures["sessions"]["upload-complete"]["offset"] = len(CONTENT)
    unchanged = final(fixtures)
    # Deleting the artifact also removes its completed upload session.
    deleted = copy.deepcopy(unchanged)
    del deleted["artifacts"][HASH]
    for key in ("session_status", "offsets", "temp_hex", "expires_at"):
        del deleted[key]["upload-complete"]
    delete_early = operation("delete_unused", now=DELETABLE_AT - 1)
    delete_due = operation("delete_unused", now=DELETABLE_AT)
    publish = operation("reference", sha256=HASH, now=DELETABLE_AT)
    none_deleted = expected(200, "ok", cleanup_count=0)
    one_deleted = expected(200, "ok", cleanup_count=1)
    cases = [
        case(
            "valid-create-new-upload",
            [create(NEW_CONTENT)],
            [expected(201, "ok", upload_id="upload-new", offset=0, session_status="receiving", expires_at=87900)],
            with_new_session(copy.deepcopy(unchanged), "upload-new", 87900),
        ),
        case("invalid-create-commit-failure", [create(NEW_CONTENT, commit_ok=False)], [expected(503, "commit_failed", upload_id="upload-new")], unchanged),
        case(
            "valid-create-resumes-existing",
            [create(NEW_CONTENT), create(NEW_CONTENT)],
            [expected(201, "ok", upload_id="upload-new", offset=0, session_status="receiving", expires_at=87900), expected(200, "ok", upload_id="upload-new", offset=0, session_status="receiving", expires_at=87900)],
            with_new_session(copy.deepcopy(unchanged), "upload-new", 87900),
        ),
        case(
            "invalid-create-declaration-conflict",
            [create(NEW_CONTENT), create(NEW_CONTENT, request=declaration(NEW_CONTENT, expected_size=8))],
            [expected(201, "ok", upload_id="upload-new", offset=0, session_status="receiving", expires_at=87900), expected(409, "declaration_conflict", upload_id="upload-new", offset=0)],
            with_new_session(copy.deepcopy(unchanged), "upload-new", 87900),
        ),
        case("valid-create-existing-artifact", [create(CONTENT, upload_id="upload-other")], [expected(200, "ok", upload_id="upload-complete", offset=8, session_status="complete", artifact_sha256=HASH)], unchanged),
        case(
            "valid-patch-first-chunk",
            [patch("upload-1", 0, b"abc")],
            [expected(200, "ok", upload_id="upload-1", offset=3, session_status="receiving", expires_at=87900)],
            final(fixtures, offsets={"upload-1": 3}, temp_hex={"upload-1": b"abc".hex()}, expires_at={"upload-1": 87900}),
        ),
        case(
            "valid-patch-resume-partial",
            [patch("upload-partial", 3, b"def")],
            [expected(200, "ok", upload_id="upload-partial", offset=6, session_status="receiving", expires_at=87900)],
            final(fixtures, offsets={"upload-partial": 6}, temp_hex={"upload-partial": b"abcdef".hex()}, expires_at={"upload-partial": 87900}),
        ),
        case("invalid-patch-wrong-offset", [patch("upload-partial", 0, b"zz")], [expected(409, "offset_mismatch", upload_id="upload-partial", offset=3)], unchanged),
        case("invalid-patch-empty-chunk", [patch("upload-partial", 3, b"")], [expected(400, "empty_chunk", upload_id="upload-partial", offset=3)], unchanged),
        case("invalid-patch-chunk-too-large", [patch("upload-partial", 3, b"abcde")], [expected(413, "chunk_too_large", upload_id="upload-partial", offset=3)], unchanged),
        case("invalid-patch-declaration-overflow", [patch("upload-full-new", 8, b"z")], [expected(400, "declaration_overflow", upload_id="upload-full-new", offset=8)], unchanged),
        case("invalid-patch-wrong-owner", [patch("upload-partial", 3, b"de", owner="user_anni_1234")], [expected(404, "not_owner", upload_id="upload-partial")], unchanged),
        case(
            "invalid-patch-expired-upload",
            [patch("upload-expired", 3, b"zz")],
            [expected(410, "expired", upload_id="upload-expired")],
            final(fixtures, session_status={"upload-expired": "expired"}, temp_hex={"upload-expired": None}),
        ),
        case("invalid-complete-incomplete", [complete("upload-partial")], [expected(409, "incomplete", upload_id="upload-partial", offset=3)], unchanged),
        case(
            "invalid-complete-hash-mismatch",
            [complete("upload-wrong-hash")],
            [expected(422, "hash_mismatch", upload_id="upload-wrong-hash", session_status="failed")],
            final(fixtures, session_status={"upload-wrong-hash": "failed"}, temp_hex={"upload-wrong-hash": None}),
        ),
        case(
            "valid-complete-creates-artifact",
            [complete("upload-full-new")],
            [expected(200, "ok", upload_id="upload-full-new", session_status="complete", artifact_sha256=FULL_HASH)],
            final(fixtures, session_status={"upload-full-new": "complete"}, temp_hex={"upload-full-new": None}, artifacts={FULL_HASH: FULL_CONTENT.hex()}),
        ),
        case("valid-complete-idempotent", [complete("upload-complete")], [expected(200, "ok", upload_id="upload-complete", session_status="complete", artifact_sha256=HASH)], unchanged),
        case(
            "concurrent-complete-idempotent",
            [complete("upload-full-new"), complete("upload-full-new")],
            [expected(200, "ok", upload_id="upload-full-new", session_status="complete", artifact_sha256=FULL_HASH), expected(200, "ok", upload_id="upload-full-new", session_status="complete", artifact_sha256=FULL_HASH)],
            final(fixtures, session_status={"upload-full-new": "complete"}, temp_hex={"upload-full-new": None}, artifacts={FULL_HASH: FULL_CONTENT.hex()}),
            mode="race_complete",
        ),
        case(
            "concurrent-patch-offset-conflict",
            [patch("upload-1", 0, b"abc"), patch("upload-1", 0, b"def")],
            [expected(200, "ok", upload_id="upload-1", offset=3, session_status="receiving", expires_at=87900), expected(409, "offset_mismatch", upload_id="upload-1", offset=3)],
            final(fixtures, offsets={"upload-1": 3}, temp_hex={"upload-1": b"abc".hex()}, expires_at={"upload-1": 87900}),
            mode="race_patch",
        ),
        case(
            "stateful-patch-commit-failure-then-retry",
            [patch("upload-retry", 3, b"def", commit_ok=False), patch("upload-retry", 3, b"def")],
            [expected(503, "commit_failed", upload_id="upload-retry", offset=3), expected(200, "ok", upload_id="upload-retry", offset=6, session_status="receiving", expires_at=87900)],
            final(fixtures, offsets={"upload-retry": 6}, temp_hex={"upload-retry": b"abcdef".hex()}, expires_at={"upload-retry": 87900}),
        ),
        case(
            "stateful-complete-commit-failure-then-retry",
            [complete("upload-full-new", commit_ok=False), complete("upload-full-new")],
            [expected(503, "commit_failed", upload_id="upload-full-new", session_status="awaiting_completion"), expected(200, "ok", upload_id="upload-full-new", session_status="complete", artifact_sha256=FULL_HASH)],
            final(fixtures, session_status={"upload-full-new": "complete"}, temp_hex={"upload-full-new": None}, artifacts={FULL_HASH: FULL_CONTENT.hex()}),
        ),
        case(
            "invalid-status-expired-upload",
            [status("upload-expired")],
            [expected(410, "expired", upload_id="upload-expired")],
            final(fixtures, session_status={"upload-expired": "expired"}, temp_hex={"upload-expired": None}),
        ),
        case(
            "valid-cleanup-expired-upload",
            [operation("cleanup", now=1600)],
            [expected(200, "ok", cleanup_count=1)],
            final(fixtures, session_status={"upload-expired": "expired"}, temp_hex={"upload-expired": None}),
        ),
        case(
            "stateful-cleanup-then-fresh-upload",
            [operation("cleanup", now=1600), create(EXPIRED_CONTENT, upload_id="upload-new-expired", now=1600)],
            [expected(200, "ok", cleanup_count=1), expected(201, "ok", upload_id="upload-new-expired", offset=0, session_status="receiving", expires_at=88000)],
            with_new_session(final(fixtures, session_status={"upload-expired": "expired"}, temp_hex={"upload-expired": None}), "upload-new-expired", 88000),
        ),
        case("invalid-patch-after-complete", [patch("upload-complete", 8, b"z")], [expected(409, "already_complete", upload_id="upload-complete", offset=8)], unchanged),
        case("valid-unused-artifact-kept-before-seven-days", [delete_early], [none_deleted], unchanged),
        case(
            "valid-unused-artifact-deleted-at-seven-days",
            [delete_due, status("upload-complete", now=DELETABLE_AT)],
            [one_deleted, expected(404, "not_owner", upload_id="upload-complete")],
            deleted,
        ),
        case(
            "stateful-declaration-restarts-unused-period",
            [create(CONTENT, upload_id="upload-other", now=DELETABLE_AT - 1), delete_due],
            [expected(200, "ok", session_status="complete", artifact_sha256=HASH), none_deleted],
            unchanged,
        ),
        case(
            "stateful-completion-retry-restarts-unused-period",
            [complete("upload-complete", now=DELETABLE_AT - 1), delete_due],
            [expected(200, "ok", session_status="complete", artifact_sha256=HASH), none_deleted],
            unchanged,
        ),
        case(
            "stateful-referenced-artifact-kept",
            [operation("reference", sha256=HASH), operation("delete_unused", now=DELETABLE_AT * 10)],
            [expected(201, "ok", artifact_sha256=HASH), none_deleted],
            unchanged,
        ),
        case("concurrent-publication-before-deletion", [publish, delete_due], [expected(201, "ok", artifact_sha256=HASH), none_deleted], unchanged),
        case("concurrent-deletion-before-publication", [delete_due, publish], [one_deleted, expected(422, "artifacts_missing")], deleted),
    ]

    output = {
        "vector_version": 1,
        "description": "Stateful upload sessions with real content hashes and exact durable-byte/artifact checks.",
        "fixtures": fixtures,
        "cases": cases,
    }
    OUTPUT.write_text(json.dumps(jsonable(output), indent=2) + "\n", encoding="utf-8")
    print(f"wrote {OUTPUT.relative_to(ROOT)} with {len(cases)} cases")


if __name__ == "__main__":
    main()
