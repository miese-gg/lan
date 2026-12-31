#!/usr/bin/env python3
"""Validate game-creation vectors and catalogue OpenAPI examples."""

from __future__ import annotations

import json
from pathlib import Path
from typing import Any

import yaml
from jsonschema import Draft202012Validator, FormatChecker

ROOT = Path(__file__).resolve().parents[1]


def main() -> None:
    document = yaml.safe_load((ROOT / "openapi" / "hub-v1.yaml").read_text(encoding="utf-8"))
    components = document["components"]

    def validator_for(schema_name: str) -> Draft202012Validator:
        schema = {"$ref": f"#/components/schemas/{schema_name}", "components": components}
        Draft202012Validator.check_schema(schema)
        return Draft202012Validator(schema, format_checker=FormatChecker())

    def assert_valid(schema_name: str, example: Any, label: str) -> None:
        errors = list(validator_for(schema_name).iter_errors(example))
        assert not errors, f"{label}: {errors}"

    def example(content: dict[str, Any]) -> Any:
        return content["content"]["application/json"]["example"]

    collection = document["paths"]["/api/v1/games"]
    create, listing = collection["post"], collection["get"]
    lookup = document["paths"]["/api/v1/games/{game_id}"]["get"]
    history = document["paths"]["/api/v1/games/{game_id}/releases"]["get"]
    for operation in (create, listing, lookup, history):
        assert operation["security"] == [{"NIP98": []}]
        for response in operation["responses"].values():
            if "$ref" in response:
                assert response["$ref"].rsplit("/", 1)[1] in components["responses"], response
    for parameter in listing["parameters"] + lookup["parameters"] + history["parameters"]:
        assert parameter["$ref"].rsplit("/", 1)[1] in components["parameters"], parameter

    request, created = example(create["requestBody"]), example(create["responses"]["201"])
    assert_valid("CreateGameRequest", request, "OpenAPI create request")
    assert_valid("Game", created, "OpenAPI create response")
    assert_valid("ReleaseHistory", example(history["responses"]["200"]), "OpenAPI version history")
    assert_valid("GameList", example(listing["responses"]["200"]), "OpenAPI list response")
    assert_valid("Game", example(lookup["responses"]["200"]), "OpenAPI lookup response")
    assert {key: created[key] for key in request} == request
    assert created["next_version_seq"] == 1 and created["latest_release"] is None
    for name in ("GameIdConflict", "GameUnavailable"):
        assert_valid("ApiError", example(components["responses"][name]), name)

    # YAML and JSON escape backslashes differently, so the shared pattern can silently diverge.
    manifest_schema = json.loads((ROOT / "schemas" / "release-manifest-v1.schema.json").read_text(encoding="utf-8"))
    timestamp_pattern = components["schemas"]["UtcTimestamp"]["pattern"]
    assert timestamp_pattern == manifest_schema["properties"]["created_at"]["pattern"], "UtcTimestamp pattern diverged"
    for timestamp in ("2026-12-22T18:00:00Z", "2026-12-22T18:00:00.123Z"):
        assert_valid("UtcTimestamp", timestamp, "UTC timestamp")
    for timestamp in ("2026-12-22T18:00:00.Z", "2026-12-22T18:00:00\\x1Z", "2026-12-22T18:00:00+01:00"):
        assert not validator_for("UtcTimestamp").is_valid(timestamp), timestamp

    vectors = json.loads((ROOT / "test-vectors" / "game-v1.json").read_text(encoding="utf-8"))
    validator = validator_for("CreateGameRequest")
    for case in vectors["cases"]:
        errors: list[Any] = list(validator.iter_errors(case["request"]))
        players = case["request"].get("players", {"min": 1, "max": 1})
        if not errors and players["min"] > players["max"]:
            errors.append("a JSON schema cannot compare min and max")
        assert (not errors) == case["valid"], f"{case['name']}: expected valid={case['valid']}"
        print(f"PASS {case['name']}: {'rejected as required' if errors else 'accepted'}")

    print(f"PASS {len(vectors['cases'])}/{len(vectors['cases'])} game-creation structural cases")
    print("PASS game OpenAPI operations, references, and examples")


if __name__ == "__main__":
    main()
