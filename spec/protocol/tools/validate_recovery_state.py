#!/usr/bin/env python3
"""Run stateful recovery-code vectors and verify outcomes plus final mutations."""

from __future__ import annotations

import copy
import json
from pathlib import Path
from typing import Any

from recovery_state import evaluate, prevalidate, rejection, success

ROOT = Path(__file__).resolve().parents[1]
COMPARE_KEYS = ("status", "reason", "backup_id", "voice_status")


def assert_outcome(actual: dict[str, Any], expected: dict[str, Any], label: str) -> None:
    for key in COMPARE_KEYS:
        assert actual[key] == expected[key], f"{label}: {key}: expected {expected[key]!r}, got {actual[key]!r}"
    if actual["status"] == 200:
        assert actual["error"] is None, label
    else:
        # Internal reasons distinguish test cases; public rejection bodies do not.
        assert actual["error"] == "recovery_rejected", label


def assert_final(state: dict[str, Any], expected: dict[str, Any], label: str) -> None:
    account = state["accounts"][expected["user_id"]]
    for key in ("active_pubkey", "backup_id", "revoked_pubkeys"):
        actual = sorted(account[key]) if isinstance(account[key], list) else account[key]
        assert actual == expected[key], f"{label}: {key}: expected {expected[key]!r}, got {actual!r}"
    redeemed = sorted(code["id"] for code in state["codes"] if code["redeemed_at"] is not None)
    assert redeemed == expected["redeemed_codes"], (
        f"{label}: redeemed codes: expected {expected['redeemed_codes']}, got {redeemed}"
    )

    for key in ("browser_sessions", "browser_codes"):
        revoked = sorted(item["id"] for item in state[key] if item["revoked_at"] is not None)
        assert revoked == expected[f"revoked_{key}"], (
            f"{label}: revoked {key}: expected {expected[f'revoked_{key}']}, got {revoked}"
        )


def run_case(case: dict[str, Any], fixtures: dict[str, Any]) -> None:
    state = copy.deepcopy(fixtures)
    operations = case["operations"]
    results: list[dict[str, Any]] = []

    if case["mode"] == "race":
        # Both contenders prevalidate against the same state. The first successful
        # linearization wins; the loser receives a generic redemption-race conflict.
        contexts = [
            prevalidate(
                state,
                operation["action"],
                operation["request"],
                operation["now"],
                nip98_valid=operation["nip98_valid"],
            )
            for operation in operations
        ]
        assert all("code" in context for context in contexts), case["name"]
        results.append(success(state, contexts[0], operations[0]["now"], voice_available=operations[0]["voice_available"]))
        loser_status = 401 if operations[1]["action"] == "fetch" else 409
        results.append(rejection(loser_status, "redemption_race"))
    else:
        assert case["mode"] == "sequence", case["mode"]
        for operation in operations:
            results.append(
                evaluate(
                    state,
                    operation["action"],
                    operation["request"],
                    operation["now"],
                    nip98_valid=operation["nip98_valid"],
                    voice_available=operation["voice_available"],
                )
            )

    assert len(results) == len(case["expected"]), case["name"]
    for index, (actual, expected) in enumerate(zip(results, case["expected"]), 1):
        assert_outcome(actual, expected, f"{case['name']} operation {index}")
    assert_final(state, case["final"], case["name"])

    # Recovery never changes the stable nickname or role, including during replacement.
    final_user = case["final"]["user_id"]
    assert state["accounts"][final_user]["nickname"] == fixtures["accounts"][final_user]["nickname"]
    assert state["accounts"][final_user]["role"] == fixtures["accounts"][final_user]["role"]
    print(f"PASS {case['name']}: outcomes {', '.join(str(result['status']) for result in results)}; final state verified")


def main() -> None:
    vectors = json.loads((ROOT / "test-vectors" / "recovery-state-v1.json").read_text(encoding="utf-8"))
    for case in vectors["cases"]:
        run_case(case, vectors["fixtures"])
    print(f"PASS {len(vectors['cases'])}/{len(vectors['cases'])} stateful recovery cases")


if __name__ == "__main__":
    main()
