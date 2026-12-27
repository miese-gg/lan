#!/usr/bin/env python3
"""Validate LAN-sharing vectors and OpenAPI examples."""

from __future__ import annotations

import copy
import json
from pathlib import Path
from typing import Any

import yaml
from jsonschema import Draft202012Validator, FormatChecker
from lan_sharing_state import evaluate

ROOT = Path(__file__).resolve().parents[1]


def main() -> None:
    document = yaml.safe_load((ROOT / "openapi" / "hub-v1.yaml").read_text(encoding="utf-8"))
    components = document["components"]

    def errors_for(schema_name: str, value: Any) -> list[Any]:
        schema = {"$ref": f"#/components/schemas/{schema_name}", "components": components}
        Draft202012Validator.check_schema(schema)
        return list(Draft202012Validator(schema, format_checker=FormatChecker()).iter_errors(value))

    register = document["paths"]["/api/v1/peers/{device_id}"]["put"]
    listing = document["paths"]["/api/v1/artifacts/{sha256}/peers"]["get"]
    for operation, schema_name in ((register, "PeerRegistration"), (listing, "PeerList")):
        assert operation["security"] == [{"NIP98": []}]
        example = operation["responses"]["200"]["content"]["application/json"]["example"]
        assert not errors_for(schema_name, example), schema_name
    assert not errors_for("PeerRequest", register["requestBody"]["content"]["application/json"]["example"])

    vectors = json.loads((ROOT / "test-vectors" / "lan-sharing-v1.json").read_text(encoding="utf-8"))
    for case in vectors["requests"]:
        errors = errors_for("PeerRequest", case["request"])
        assert (not errors) == case["valid"], (case["name"], errors)
        print(f"PASS {case['name']}: {'accepted' if case['valid'] else 'rejected as required'}")

    for case in vectors["cases"]:
        state = copy.deepcopy(vectors["fixtures"])
        results = [evaluate(state, operation) for operation in case["operations"]]
        assert results == case["expected"], f"{case['name']}:\nexpected={case['expected']}\nactual={results}"
        for result in results:
            if "peers" in result:
                assert not errors_for("PeerList", result), case["name"]
        print(f"PASS {case['name']}: outcomes {', '.join(str(result['status']) for result in results)}")
    print(f"PASS {len(vectors['requests'])} LAN-sharing requests and {len(vectors['cases'])} stateful cases")


if __name__ == "__main__":
    main()
