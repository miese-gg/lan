#!/usr/bin/env python3
"""Validate signed-release publication outcomes and final immutable state."""

from __future__ import annotations

import copy
import json
from pathlib import Path
from typing import Any

from release_publication_state import commit_publish, evaluate, prevalidate_publish

ROOT = Path(__file__).resolve().parents[1]
ERROR_BY_REASON = {
    "auth_revoked": "authentication_required",
    "signer_mismatch": "release_ownership_rejected",
    "ownership_rejected": "release_ownership_rejected",
    "game_not_found": "game_not_found",
    "release_not_found": "release_not_found",
    "sequence_conflict": "release_sequence_conflict",
    "version_conflict": "release_version_conflict",
    "game_mismatch": "release_game_mismatch",
    "game_yanked": "release_state_rejected",
    "noncanonical_manifest": "release_noncanonical_manifest",
    "invalid_manifest": "release_manifest_invalid",
    "invalid_signature": "release_signature_invalid",
    "artifacts_missing": "release_artifacts_missing",
    "artifacts_mismatch": "release_artifacts_mismatch",
    "commit_failed": "release_unavailable",
}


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
        "release_count": len(state["releases"]),
        "game_sequences": {game_id: game["current_seq"] for game_id, game in state["games"].items()},
        "release_ids": sorted(state["releases"]),
        "versions": [release["version"] for release in state["releases"].values()],
        "artifact_links": sum(release["artifact_count"] for release in state["releases"].values()),
        "notifications": state["notifications"],
        "artifact_count": len(state["artifacts"]),
    }
    assert actual == expected, f"{case['name']}: final mismatch\nexpected={expected}\nactual={actual}"

    seen_sequences = set()
    seen_versions = set()
    for release in state["releases"].values():
        sequence_key = (release["game_id"], release["version_seq"])
        version_key = (release["game_id"], release["version"])
        assert sequence_key not in seen_sequences, case["name"]
        assert version_key not in seen_versions, case["name"]
        seen_sequences.add(sequence_key)
        seen_versions.add(version_key)

        manifest = json.loads(release["manifest_json"])
        assert release["artifact_hashes"] == [artifact["sha256"] for artifact in manifest["artifacts"]], case["name"]
        assert release["artifact_count"] == len(release["artifact_hashes"]), case["name"]
        for artifact in manifest["artifacts"]:
            stored = state["artifacts"].get(artifact["sha256"])
            assert stored is not None and stored["size"] == artifact["size"], case["name"]
            assert stored["piece_sha256"] == artifact["piece_sha256"], case["name"]
        game = state["games"][release["game_id"]]
        releases_for_game = [item for item in state["releases"].values() if item["game_id"] == release["game_id"]]
        assert game["current_seq"] == max(item["version_seq"] for item in releases_for_game), case["name"]


def run_case(case: dict[str, Any], fixtures: dict[str, Any]) -> None:
    state = copy.deepcopy(fixtures)
    results: list[dict[str, Any]] = []
    if case["mode"] == "race":
        contexts = [prevalidate_publish(state, operation) for operation in case["operations"]]
        assert all("game" in context or "existing" in context for context in contexts), case["name"]
        results.append(commit_publish(state, case["operations"][0], contexts[0]))
        results.append(evaluate(state, case["operations"][1]))
    else:
        assert case["mode"] == "sequence"
        for operation in case["operations"]:
            results.append(evaluate(state, operation))

    assert len(results) == len(case["expected"]), case["name"]
    for index, (actual, expected) in enumerate(zip(results, case["expected"]), 1):
        assert_outcome(actual, expected, f"{case['name']} operation {index}")
    assert_final(case, state)
    print(f"PASS {case['name']}: outcomes {', '.join(str(result['status']) for result in results)}; release state verified")


def main() -> None:
    vectors = json.loads((ROOT / "test-vectors" / "release-publication-state-v1.json").read_text(encoding="utf-8"))
    for case in vectors["cases"]:
        run_case(case, vectors["fixtures"])
    print(f"PASS {len(vectors['cases'])}/{len(vectors['cases'])} stateful release-publication cases")


if __name__ == "__main__":
    main()
