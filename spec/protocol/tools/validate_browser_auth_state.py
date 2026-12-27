#!/usr/bin/env python3
"""Validate stateful browser-code/session vectors and their final mutations."""

from __future__ import annotations

import copy
import json
from pathlib import Path
from typing import Any

from browser_auth_state import evaluate, prevalidate_exchange, commit_exchange, rejection

ROOT = Path(__file__).resolve().parents[1]
COMPARE_KEYS = ("status", "reason", "purpose", "cookie", "code_id", "session_id")
ERROR_BY_STATUS = {
    401: "browser_auth_rejected",
    403: "browser_request_rejected",
    409: "browser_auth_rejected",
    503: "browser_auth_unavailable",
}


def assert_outcome(actual: dict[str, Any], expected: dict[str, Any], label: str) -> None:
    for key in COMPARE_KEYS:
        assert actual[key] == expected[key], f"{label}: {key}: expected {expected[key]!r}, got {actual[key]!r}"
    if actual["status"] == 200 or actual["status"] in {201, 204}:
        assert actual["error"] is None, label
    else:
        assert actual["error"] == ERROR_BY_STATUS[actual["status"]], label


def assert_final(
    case: dict[str, Any], state: dict[str, Any], fixtures: dict[str, Any]
) -> None:
    expected = case["final"]
    redeemed = sorted(code["id"] for code in state["codes"] if code["redeemed_at"] is not None)
    revoked = sorted(session["id"] for session in state["sessions"] if session["revoked_at"] is not None)
    initial_code_ids = {code["id"] for code in fixtures["codes"]}
    initial_session_ids = {session["id"] for session in fixtures["sessions"]}
    issued = sorted(code["id"] for code in state["codes"] if code["id"] not in initial_code_ids)
    created = sorted(session["id"] for session in state["sessions"] if session["id"] not in initial_session_ids)
    assert redeemed == expected["redeemed_codes"], (case["name"], redeemed, expected["redeemed_codes"])
    assert revoked == expected["revoked_sessions"], (case["name"], revoked, expected["revoked_sessions"])
    assert issued == expected["issued_codes"], (case["name"], issued, expected["issued_codes"])
    assert created == expected["created_sessions"], (case["name"], created, expected["created_sessions"])
    roles = {user_id: account["role"] for user_id, account in state["accounts"].items()}
    assert roles == expected["roles"], (case["name"], roles, expected["roles"])

    assert state["issue_audit"] == expected["issue_audit"], (case["name"], state["issue_audit"])

    for code in state["codes"]:
        if code["id"] in issued:
            operation = next(
                operation for operation in case["operations"]
                if operation["action"] == "issue" and operation["code"]["id"] == code["id"]
            )
            assert code["expires_at"] == operation["now"] + 300, case["name"]
    for session in state["sessions"]:
        if session["id"] in created:
            operation = next(
                operation for operation in case["operations"]
                if operation["action"] == "exchange" and operation["session"]["id"] == session["id"]
            )
            assert session["expires_at"] == operation["now"] + 28800, case["name"]
            assert session["token"] != session["csrf_token"], case["name"]


def run_case(case: dict[str, Any], fixtures: dict[str, Any]) -> None:
    state = copy.deepcopy(fixtures)
    results: list[dict[str, Any]] = []
    if case["mode"] == "race":
        contexts = [prevalidate_exchange(state, operation) for operation in case["operations"]]
        assert all("code" in context for context in contexts), case["name"]
        results.append(commit_exchange(state, case["operations"][0], contexts[0]))
        results.append(rejection(409, "redemption_race"))
    else:
        assert case["mode"] == "sequence"
        for operation in case["operations"]:
            results.append(evaluate(state, operation))

    assert len(results) == len(case["expected"]), case["name"]
    for index, (actual, expected) in enumerate(zip(results, case["expected"]), 1):
        assert_outcome(actual, expected, f"{case['name']} operation {index}")
    assert_final(case, state, fixtures)
    print(f"PASS {case['name']}: outcomes {', '.join(str(result['status']) for result in results)}; final state verified")


def main() -> None:
    vectors = json.loads((ROOT / "test-vectors" / "browser-auth-state-v1.json").read_text(encoding="utf-8"))
    for case in vectors["cases"]:
        run_case(case, vectors["fixtures"])
    print(f"PASS {len(vectors['cases'])}/{len(vectors['cases'])} stateful browser-auth cases")


if __name__ == "__main__":
    main()
