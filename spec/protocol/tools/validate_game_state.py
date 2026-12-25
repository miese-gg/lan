#!/usr/bin/env python3
"""Validate game-creation and catalogue outcomes and final state."""

from __future__ import annotations

import copy
import json
from pathlib import Path
from typing import Any

from game_state import evaluate

ROOT = Path(__file__).resolve().parents[1]
ERROR_BY_REASON = {
    "ok": None,
    "auth_rejected": "authentication_required",
    "game_not_found": "game_not_found",
    "game_id_conflict": "game_id_conflict",
    "commit_failed": "game_unavailable",
}


def run_case(case: dict[str, Any], fixtures: dict[str, Any]) -> None:
    state = copy.deepcopy(fixtures)
    if case["mode"] == "race":
        # Each request must be able to win alone; the model then serializes the commits.
        for operation in case["operations"]:
            assert evaluate(copy.deepcopy(fixtures), operation)["status"] == 201, case["name"]
    else:
        assert case["mode"] == "sequence", case["name"]
    results = [evaluate(state, operation) for operation in case["operations"]]

    assert len(results) == len(case["expected"]), case["name"]
    for index, (actual, expected) in enumerate(zip(results, case["expected"]), 1):
        wanted = {**expected, "error": ERROR_BY_REASON[expected["reason"]]}
        assert actual == wanted, f"{case['name']} operation {index}\nexpected={wanted}\nactual={actual}"
    final = {
        "game_owners": {game_id: game["owner_user_id"] for game_id, game in state["games"].items()},
        "audit_events": state["audit_events"],
    }
    assert final == case["final"], f"{case['name']}: final mismatch\nexpected={case['final']}\nactual={final}"
    print(f"PASS {case['name']}: outcomes {', '.join(str(result['status']) for result in results)}; catalogue state verified")


def main() -> None:
    vectors = json.loads((ROOT / "test-vectors" / "game-state-v1.json").read_text(encoding="utf-8"))
    for case in vectors["cases"]:
        run_case(case, vectors["fixtures"])
    print(f"PASS {len(vectors['cases'])}/{len(vectors['cases'])} stateful game cases")


if __name__ == "__main__":
    main()
