#!/usr/bin/env python3
"""Validate admin rights, code state, audit events, and stored-secret rules."""

from __future__ import annotations

import copy
import json
from pathlib import Path
from typing import Any

from admin_codes_state import evaluate, status_of

ROOT = Path(__file__).resolve().parents[1]
ERROR_BY_REASON = {
    "ok": None,
    "host_refused": None,
    "auth_rejected": "authentication_required",
    "csrf_origin_rejected": "browser_request_rejected",
    "not_admin": "admin_required",
    "panel_forbidden": "admin_desktop_required",
    "user_not_found": "user_not_found",
    "invite_not_found": "invite_not_found",
    "recovery_code_not_found": "recovery_code_not_found",
    "code_already_used": "code_already_used",
    "commit_failed": "admin_unavailable",
}


def run_case(case: dict[str, Any], fixtures: dict[str, Any]) -> None:
    state = copy.deepcopy(fixtures)
    results = [evaluate(state, operation) for operation in case["operations"]]
    assert len(results) == len(case["expected"]), case["name"]
    for index, (operation, actual, expected) in enumerate(zip(case["operations"], results, case["expected"]), 1):
        if expected["reason"] == "code_rejected":
            error = "registration_rejected" if operation["action"] == "redeem_invite" else "recovery_rejected"
        else:
            error = ERROR_BY_REASON[expected["reason"]]
        wanted = {**expected, "error": error}
        assert actual == wanted, f"{case['name']} operation {index}\nexpected={wanted}\nactual={actual}"

    now = case["operations"][-1]["now"]
    final = {
        "open_invites": sorted(key for key, code in state["invites"].items() if status_of(code, now) == "open"),
        "open_recovery_codes": sorted(key for key, code in state["recovery_codes"].items() if status_of(code, now) == "open"),
        "audit": state["audit"],
    }
    assert final == case["final"], f"{case['name']}: final mismatch\nexpected={case['final']}\nactual={final}"

    recovery_owners = [state["recovery_codes"][key]["user_id"] for key in final["open_recovery_codes"]]
    assert len(recovery_owners) == len(set(recovery_owners)), f"{case['name']}: more than one open recovery code per user"
    persisted, audit = json.dumps(state), json.dumps(state["audit"])
    for operation in case["operations"]:
        if "code" in operation:
            assert operation["code"] not in audit, f"{case['name']}: code in audit data"
            if operation["action"] == "create_recovery" or operation.get("role") == "admin" or operation["action"].startswith("host_"):
                assert operation["code"] not in persisted, f"{case['name']}: plaintext secret stored"
    print(f"PASS {case['name']}: outcomes {', '.join(str(result['status']) for result in results)}; codes and audit verified")


def main() -> None:
    vectors = json.loads((ROOT / "test-vectors" / "admin-codes-state-v1.json").read_text(encoding="utf-8"))
    for case in vectors["cases"]:
        run_case(case, vectors["fixtures"])
    print(f"PASS {len(vectors['cases'])}/{len(vectors['cases'])} stateful admin-code cases")


if __name__ == "__main__":
    main()
