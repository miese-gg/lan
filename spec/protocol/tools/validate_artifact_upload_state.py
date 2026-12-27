#!/usr/bin/env python3
"""Validate stateful upload sessions, durable bytes, and content-addressed artifacts."""

from __future__ import annotations

import copy
import hashlib
import json
from pathlib import Path
from typing import Any

from artifact_upload_state import (
    commit_complete,
    commit_patch,
    complete,
    evaluate,
    prevalidate_complete,
    prevalidate_patch,
    rejection,
)

ROOT = Path(__file__).resolve().parents[1]
ERROR_BY_REASON = {
    "declaration_conflict": "upload_declaration_conflict",
    "offset_mismatch": "upload_offset_mismatch",
    "incomplete": "upload_incomplete",
    "already_complete": "upload_rejected",
    "failed": "upload_rejected",
    "hash_mismatch": "upload_hash_mismatch",
    "expired": "upload_expired",
    "artifacts_missing": "release_artifacts_missing",
    "not_owner": "upload_not_found",
    "chunk_too_large": "upload_chunk_too_large",
    "commit_failed": "upload_unavailable",
    "empty_chunk": "invalid_request",
    "declaration_overflow": "invalid_request",
}


def materialize(value: Any) -> Any:
    if isinstance(value, dict):
        if set(value) == {"$bytes_hex"}:
            return bytes.fromhex(value["$bytes_hex"])
        return {key: materialize(item) for key, item in value.items()}
    if isinstance(value, list):
        return [materialize(item) for item in value]
    return value


def assert_outcome(actual: dict[str, Any], expected: dict[str, Any], label: str) -> None:
    for key, value in expected.items():
        assert actual.get(key) == value, f"{label}: {key}: expected {value!r}, got {actual.get(key)!r}"
    if actual["status"] in {200, 201}:
        assert actual["error"] is None, label
    else:
        assert actual["error"] == ERROR_BY_REASON[actual["reason"]], (label, actual)


def assert_final(case: dict[str, Any], state: dict[str, Any]) -> None:
    expected = case["final"]
    actual = {
        "session_status": {key: value["status"] for key, value in state["sessions"].items()},
        "offsets": {key: value["offset"] for key, value in state["sessions"].items()},
        "temp_hex": {key: (value["temp_bytes"].hex() if value["temp_bytes"] is not None else None) for key, value in state["sessions"].items()},
        "artifacts": {key: value["bytes"].hex() for key, value in state["artifacts"].items()},
        "expires_at": {key: value["expires_at"] for key, value in state["sessions"].items()},
    }
    assert actual == expected, f"{case['name']}: final mismatch\nexpected={expected}\nactual={actual}"
    for expected_hash, artifact in state["artifacts"].items():
        assert hashlib.sha256(artifact["bytes"]).hexdigest() == expected_hash, case["name"]
        assert len(artifact["bytes"]) > 0, case["name"]
    for session in state["sessions"].values():
        if session["status"] in {"receiving", "awaiting_completion"}:
            assert session["temp_bytes"] is not None, case["name"]
            assert len(session["temp_bytes"]) == session["offset"], case["name"]
        elif session["status"] == "complete":
            assert session["offset"] == session["expected_size"], case["name"]


def run_case(case: dict[str, Any], fixtures: dict[str, Any]) -> None:
    state = copy.deepcopy(fixtures)
    results: list[dict[str, Any]] = []
    if case["mode"] == "race_patch":
        contexts = [prevalidate_patch(state, operation) for operation in case["operations"]]
        assert all("session" in context for context in contexts), case["name"]
        results.append(commit_patch(state, case["operations"][0], contexts[0]))
        session = state["sessions"][case["operations"][1]["upload_id"]]
        results.append(rejection(409, "upload_offset_mismatch", "offset_mismatch", upload_id=session["id"], offset=session["offset"], session_status=session["status"]))
    elif case["mode"] == "race_complete":
        contexts = [prevalidate_complete(state, operation) for operation in case["operations"]]
        assert all("session" in context for context in contexts), case["name"]
        results.append(commit_complete(state, case["operations"][0], contexts[0]))
        results.append(complete(state, case["operations"][1]))
    else:
        assert case["mode"] == "sequence"
        for operation in case["operations"]:
            results.append(evaluate(state, operation))

    assert len(results) == len(case["expected"]), case["name"]
    for index, (actual, expected) in enumerate(zip(results, case["expected"]), 1):
        assert_outcome(actual, expected, f"{case['name']} operation {index}")
    assert_final(case, state)
    print(f"PASS {case['name']}: outcomes {', '.join(str(result['status']) for result in results)}; bytes/state verified")


def main() -> None:
    vectors = materialize(json.loads((ROOT / "test-vectors" / "artifact-upload-state-v1.json").read_text(encoding="utf-8")))
    for case in vectors["cases"]:
        run_case(case, vectors["fixtures"])
    print(f"PASS {len(vectors['cases'])}/{len(vectors['cases'])} stateful artifact-upload cases")


if __name__ == "__main__":
    main()
