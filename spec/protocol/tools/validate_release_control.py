#!/usr/bin/env python3
"""Validate withdrawal and version-rule vectors, play decisions, and OpenAPI examples."""

from __future__ import annotations

import copy
import json
from pathlib import Path
from typing import Any

import yaml
from jsonschema import Draft202012Validator, FormatChecker
from release_control_state import evaluate, play_decision

ROOT = Path(__file__).resolve().parents[1]
DESKTOP = [{"NIP98": []}]
PANEL = [{"NIP98": []}, {"AdminSessionCookie": [], "CsrfToken": []}]


def main() -> None:
    document = yaml.safe_load((ROOT / "openapi" / "hub-v1.yaml").read_text(encoding="utf-8"))
    components, paths = document["components"], document["paths"]

    def errors_for(schema_name: str, value: Any) -> list[Any]:
        schema = {"$ref": f"#/components/schemas/{schema_name}", "components": components}
        Draft202012Validator.check_schema(schema)
        return list(Draft202012Validator(schema, format_checker=FormatChecker()).iter_errors(value))

    release_yank = paths["/api/v1/releases/{release_id}/yank"]
    game_yank = paths["/api/v1/games/{game_id}/yank"]
    choose = paths["/api/v1/admin/games/{game_id}/version"]["put"]
    for operation, security in (
        (release_yank["post"], PANEL), (release_yank["delete"], DESKTOP),
        (game_yank["post"], PANEL), (game_yank["delete"], DESKTOP), (choose, PANEL),
    ):
        name = operation["operationId"]
        assert operation["security"] == security, name
        for reference in operation["parameters"] + [item for item in operation["responses"].values() if "$ref" in item]:
            _, _, kind, target = reference["$ref"].split("/")
            assert target in components[kind], (name, target)
        game = operation["responses"]["200"]["content"]["application/json"]["example"]
        assert not errors_for("Game", game), (name, errors_for("Game", game))
        assert (game["version_rule"] == "newest") == (game["selected_release"] is None), name
        assert (game["yanked_at"] is None) == (game["yank_reason"] is None), name
        if "requestBody" in operation:
            body = operation["requestBody"]["content"]["application/json"]
            assert not errors_for(body["schema"]["$ref"].rsplit("/", 1)[1], body["example"]), name

    vectors = json.loads((ROOT / "test-vectors" / "release-control-v1.json").read_text(encoding="utf-8"))
    for case in vectors["requests"]:
        errors = errors_for(case["schema"], case["request"])
        assert (not errors) == case["valid"], (case["name"], errors)
        print(f"PASS {case['name']}: {'accepted' if case['valid'] else 'rejected as required'}")

    for case in vectors["cases"]:
        state = copy.deepcopy(vectors["fixtures"])
        results = [evaluate(state, operation) for operation in case["operations"]]
        assert results == case["expected"], f"{case['name']}:\nexpected={case['expected']}\nactual={results}"
        assert state["audit"] == case["audit"], f"{case['name']}: audit\nexpected={case['audit']}\nactual={state['audit']}"
        assert state["games"]["other-game"] == vectors["fixtures"]["games"]["other-game"], case["name"]
        for game in state["games"].values():
            assert (game["rule"] == "newest") == (game["selected"] is None), case["name"]
            assert game["selected"] is None or game["releases"][game["selected"]]["yank_reason"] is None, case["name"]
        print(f"PASS {case['name']}: outcomes {', '.join(str(result['status']) for result in results)}; audit verified")

    for case in vectors["play_decisions"]:
        actual = play_decision(case["game"], case["installed_seq"], case["has_build"])
        assert actual == case["expected"], (case["name"], actual)
        print(f"PASS {case['name']}: {'play' if actual['can_play'] else 'switch first'}, offer {actual['offer_seq']}")
    print(f"PASS {len(vectors['requests'])} requests, {len(vectors['cases'])} control cases, and {len(vectors['play_decisions'])} play decisions")


if __name__ == "__main__":
    main()
