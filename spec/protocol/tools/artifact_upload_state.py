"""Deterministic test model for resumable artifact-upload sessions."""

from __future__ import annotations

import hashlib
from typing import Any

EXPIRY_SECONDS = 86400
UNUSED_SECONDS = 7 * 86400


def rejection(status: int, error: str, reason: str, **values: Any) -> dict[str, Any]:
    result = {
        "status": status,
        "error": error,
        "reason": reason,
        "upload_id": None,
        "offset": None,
        "session_status": None,
        "artifact_sha256": None,
        "expires_at": None,
        "cleanup_count": 0,
    }
    result.update(values)
    return result


def success(status: int, **values: Any) -> dict[str, Any]:
    return rejection(status, None, "ok", **values)


def owned_session(state: dict[str, Any], operation: dict[str, Any]) -> dict[str, Any] | dict[str, Any] | None:
    session = state["sessions"].get(operation["upload_id"])
    if session is None or session["owner"] != operation["owner"]:
        return None
    return session


def expire_if_needed(session: dict[str, Any], now: int) -> bool:
    if session["status"] in {"complete", "failed", "expired"}:
        return session["status"] == "expired"
    if now >= session["expires_at"]:
        session["status"] = "expired"
        session["temp_bytes"] = None
        return True
    return False


def status_result(session: dict[str, Any], status: int = 200) -> dict[str, Any]:
    return success(
        status,
        upload_id=session["id"],
        offset=session["offset"],
        session_status=session["status"],
        expires_at=session["expires_at"],
        artifact_sha256=session["expected_sha256"] if session["status"] == "complete" else None,
    )


def create(state: dict[str, Any], operation: dict[str, Any]) -> dict[str, Any]:
    request = operation["request"]
    expected_hash = request["expected_sha256"]
    if expected_hash in state["artifacts"]:
        state["artifacts"][expected_hash]["unused_since"] = operation["now"]
        candidates = [
            item for item in state["sessions"].values()
            if item["expected_sha256"] == expected_hash and item["owner"] == operation["owner"]
        ]
        session = next((item for item in candidates if item["status"] == "complete"), candidates[0] if candidates else None)
        upload_id = session["id"] if session else operation["upload_id"]
        return success(200, upload_id=upload_id, offset=request["expected_size"], session_status="complete", artifact_sha256=expected_hash, expires_at=session["expires_at"] if session else operation["now"] + EXPIRY_SECONDS)

    existing = next(
        (
            item for item in state["sessions"].values()
            if item["owner"] == operation["owner"]
            and item["expected_sha256"] == expected_hash
            and item["status"] in {"receiving", "awaiting_completion"}
        ),
        None,
    )
    if existing:
        for field in ("expected_size", "filename", "mime"):
            if existing[field] != request[field]:
                return rejection(409, "upload_declaration_conflict", "declaration_conflict", upload_id=existing["id"], offset=existing["offset"], session_status=existing["status"], expires_at=existing["expires_at"])
        return status_result(existing)

    if not operation["commit_ok"]:
        return rejection(503, "upload_unavailable", "commit_failed", upload_id=operation["upload_id"])
    session = {
        "id": operation["upload_id"],
        "owner": operation["owner"],
        "expected_sha256": expected_hash,
        "expected_size": request["expected_size"],
        "filename": request["filename"],
        "mime": request["mime"],
        "offset": 0,
        "temp_bytes": b"",
        "status": "receiving",
        "expires_at": operation["now"] + EXPIRY_SECONDS,
    }
    state["sessions"][session["id"]] = session
    return status_result(session, 201)


def get_status(state: dict[str, Any], operation: dict[str, Any]) -> dict[str, Any]:
    session = owned_session(state, operation)
    if session is None:
        return rejection(404, "upload_not_found", "not_owner", upload_id=operation["upload_id"])
    if expire_if_needed(session, operation["now"]):
        return rejection(410, "upload_expired", "expired", upload_id=session["id"], session_status="expired")
    return status_result(session)


def prevalidate_patch(state: dict[str, Any], operation: dict[str, Any]) -> dict[str, Any]:
    session = owned_session(state, operation)
    if session is None:
        return rejection(404, "upload_not_found", "not_owner", upload_id=operation["upload_id"])
    if expire_if_needed(session, operation["now"]):
        return rejection(410, "upload_expired", "expired", upload_id=session["id"], session_status="expired")
    if session["status"] == "complete":
        return rejection(409, "upload_rejected", "already_complete", upload_id=session["id"], offset=session["offset"], session_status="complete")
    if session["status"] == "failed":
        return rejection(409, "upload_rejected", "failed", upload_id=session["id"], session_status="failed")
    chunk = bytes.fromhex(operation["chunk_hex"])
    if not chunk:
        return rejection(400, "invalid_request", "empty_chunk", upload_id=session["id"], offset=session["offset"])
    if len(chunk) > state["max_chunk_size"]:
        return rejection(413, "upload_chunk_too_large", "chunk_too_large", upload_id=session["id"], offset=session["offset"])
    if operation["offset"] != session["offset"]:
        return rejection(409, "upload_offset_mismatch", "offset_mismatch", upload_id=session["id"], offset=session["offset"], session_status=session["status"])
    if operation["offset"] + len(chunk) > session["expected_size"]:
        return rejection(400, "invalid_request", "declaration_overflow", upload_id=session["id"], offset=session["offset"])
    return {"session": session, "chunk": chunk}


def commit_patch(state: dict[str, Any], operation: dict[str, Any], context: dict[str, Any]) -> dict[str, Any]:
    if not operation["commit_ok"]:
        return rejection(503, "upload_unavailable", "commit_failed", upload_id=operation["upload_id"], offset=context["session"]["offset"])
    session = context["session"]
    session["temp_bytes"] += context["chunk"]
    session["offset"] += len(context["chunk"])
    session["status"] = "awaiting_completion" if session["offset"] == session["expected_size"] else "receiving"
    session["expires_at"] = operation["now"] + EXPIRY_SECONDS
    return status_result(session)


def patch(state: dict[str, Any], operation: dict[str, Any]) -> dict[str, Any]:
    context = prevalidate_patch(state, operation)
    if "session" not in context:
        return context
    return commit_patch(state, operation, context)


def prevalidate_complete(state: dict[str, Any], operation: dict[str, Any]) -> dict[str, Any]:
    session = owned_session(state, operation)
    if session is None:
        return rejection(404, "upload_not_found", "not_owner", upload_id=operation["upload_id"])
    if expire_if_needed(session, operation["now"]):
        return rejection(410, "upload_expired", "expired", upload_id=session["id"], session_status="expired")
    if session["status"] == "complete":
        return {"session": session, "already_complete": True}
    if session["status"] == "failed":
        return rejection(409, "upload_rejected", "failed", upload_id=session["id"], session_status="failed")
    if session["offset"] != session["expected_size"]:
        return rejection(409, "upload_incomplete", "incomplete", upload_id=session["id"], offset=session["offset"], session_status=session["status"])
    return {"session": session, "already_complete": False}


def commit_complete(state: dict[str, Any], operation: dict[str, Any], context: dict[str, Any]) -> dict[str, Any]:
    session = context["session"]
    if context["already_complete"]:
        state["artifacts"][session["expected_sha256"]]["unused_since"] = operation["now"]
        return status_result(session)
    actual_hash = hashlib.sha256(session["temp_bytes"]).hexdigest()
    if actual_hash != session["expected_sha256"]:
        session["status"] = "failed"
        session["temp_bytes"] = None
        return rejection(422, "upload_hash_mismatch", "hash_mismatch", upload_id=session["id"], session_status="failed")
    if not operation["commit_ok"]:
        return rejection(503, "upload_unavailable", "commit_failed", upload_id=session["id"], offset=session["offset"], session_status=session["status"])
    artifact = state["artifacts"].setdefault(
        session["expected_sha256"],
        {
            "bytes": session["temp_bytes"],
            "filename": session["filename"],
            "mime": session["mime"],
            "referenced": False,
        },
    )
    artifact["unused_since"] = operation["now"]
    session["status"] = "complete"
    session["temp_bytes"] = None
    return status_result(session)


def complete(state: dict[str, Any], operation: dict[str, Any]) -> dict[str, Any]:
    context = prevalidate_complete(state, operation)
    if "session" not in context:
        return context
    return commit_complete(state, operation, context)


def cleanup(state: dict[str, Any], operation: dict[str, Any]) -> dict[str, Any]:
    count = 0
    for session in state["sessions"].values():
        if expire_if_needed(session, operation["now"]):
            count += 1
    return success(200, cleanup_count=count)


def reference(state: dict[str, Any], operation: dict[str, Any]) -> dict[str, Any]:
    """Model the artifact check and link inside a release-publication transaction."""
    artifact = state["artifacts"].get(operation["sha256"])
    if artifact is None:
        return rejection(422, "release_artifacts_missing", "artifacts_missing")
    artifact["referenced"] = True
    return success(201, artifact_sha256=operation["sha256"])


def delete_unused(state: dict[str, Any], operation: dict[str, Any]) -> dict[str, Any]:
    unused = [
        key for key, artifact in state["artifacts"].items()
        if not artifact["referenced"] and operation["now"] >= artifact["unused_since"] + UNUSED_SECONDS
    ]
    for key in unused:
        del state["artifacts"][key]
    state["sessions"] = {
        key: session for key, session in state["sessions"].items()
        if session["status"] != "complete" or session["expected_sha256"] not in unused
    }
    return success(200, cleanup_count=len(unused))


def evaluate(state: dict[str, Any], operation: dict[str, Any]) -> dict[str, Any]:
    action = operation["action"]
    if action == "create":
        return create(state, operation)
    if action == "status":
        return get_status(state, operation)
    if action == "patch":
        return patch(state, operation)
    if action == "complete":
        return complete(state, operation)
    if action == "cleanup":
        return cleanup(state, operation)
    if action == "reference":
        return reference(state, operation)
    if action == "delete_unused":
        return delete_unused(state, operation)
    raise AssertionError(f"unknown action {action}")
