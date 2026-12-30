#!/usr/bin/env python3
"""Validate editing vectors, pictures, and OpenAPI examples."""

from __future__ import annotations

import copy
import json
from pathlib import Path
from typing import Any

import yaml
from game_editing_state import MAX_SCREENSHOTS, evaluate, picture_problem
from jsonschema import Draft202012Validator, FormatChecker

ROOT = Path(__file__).resolve().parents[1]


def main() -> None:
    document = yaml.safe_load((ROOT / "openapi" / "hub-v1.yaml").read_text(encoding="utf-8"))
    components, paths = document["components"], document["paths"]

    def errors_for(schema_name: str, value: Any) -> list[Any]:
        schema = {"$ref": f"#/components/schemas/{schema_name}", "components": components}
        Draft202012Validator.check_schema(schema)
        return list(Draft202012Validator(schema, format_checker=FormatChecker()).iter_errors(value))

    edit, picture = paths["/api/v1/games/{game_id}"]["put"], paths["/api/v1/games/{game_id}/picture"]
    screenshots, screenshot = paths["/api/v1/games/{game_id}/screenshots"]["post"], paths["/api/v1/games/{game_id}/screenshots/{sha256}"]["delete"]
    for operation in (edit, picture["put"], picture["delete"], screenshots, screenshot):
        assert operation["security"] == [{"NIP98": []}], operation["operationId"]
        assert not errors_for("Game", operation["responses"]["200"]["content"]["application/json"]["example"])
    assert paths["/api/v1/pictures/{sha256}"]["get"]["security"] == [{"NIP98": []}]
    assert set(picture["put"]["requestBody"]["content"]) == set(components["schemas"]["GamePicture"]["properties"]["mime"]["enum"])
    assert screenshots["requestBody"] == picture["put"]["requestBody"]
    assert components["schemas"]["Game"]["properties"]["screenshots"]["maxItems"] == MAX_SCREENSHOTS
    assert not errors_for("EditGameRequest", edit["requestBody"]["content"]["application/json"]["example"])

    vectors = json.loads((ROOT / "test-vectors" / "game-editing-v1.json").read_text(encoding="utf-8"))
    for case in vectors["requests"]:
        assert (not errors_for("EditGameRequest", case["request"])) == case["valid"], case["name"]
    for name, case in vectors["pictures"].items():
        assert (picture_problem(bytes.fromhex(case["hex"]), case["mime"]) is None) == case["valid"], name
        print(f"PASS picture {name}: {'accepted' if case['valid'] else 'rejected as required'}")
    assert picture_problem(b"x" * 2097153, "image/png") == (413, "picture_too_large")
    for case in vectors["cases"]:
        state = copy.deepcopy(vectors["fixtures"])
        results = [copy.deepcopy(evaluate(state, operation, vectors["pictures"])) for operation in case["operations"]]
        assert results == case["expected"], f"{case['name']}:\nexpected={case['expected']}\nactual={results}"
        assert state["audit"] == case["audit"], f"{case['name']}: audit\nexpected={case['audit']}\nactual={state['audit']}"
        print(f"PASS {case['name']}: outcomes {', '.join(str(result['status']) for result in results)}")
    print(f"PASS {len(vectors['requests'])} requests, {len(vectors['pictures'])} pictures, and {len(vectors['cases'])} editing cases")


if __name__ == "__main__":
    main()
