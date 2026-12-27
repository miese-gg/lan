#!/usr/bin/env python3
"""Validate live-message vectors and the OpenAPI upgrade operation."""

from __future__ import annotations

import copy
import json
from pathlib import Path
from typing import Any

import yaml
from audit_log_state import ACTIONS
from jsonschema import Draft202012Validator, FormatChecker
from live_messages_state import CHANGES, evaluate, reconnect_wait, should_fetch

ROOT = Path(__file__).resolve().parents[1]


def main() -> None:
    document = yaml.safe_load((ROOT / "openapi" / "hub-v1.yaml").read_text(encoding="utf-8"))
    components = document["components"]
    schema = {"$ref": "#/components/schemas/LiveMessage", "components": components}
    Draft202012Validator.check_schema(schema)
    validator = Draft202012Validator(schema, format_checker=FormatChecker())

    operation = document["paths"]["/ws/v1"]["get"]
    assert operation["security"] == [{"NIP98": []}, {"MemberSessionCookie": []}, {"AdminSessionCookie": []}]
    assert set(operation["responses"]) == {"101", "400", "401", "403", "429", "503"}
    assert validator.is_valid(components["schemas"]["LiveMessage"]["example"])
    # Every audited change to a game must also be announced.
    assert CHANGES == {action for action, (_, fields) in ACTIONS.items() if "game_id" in fields}

    vectors = json.loads((ROOT / "test-vectors" / "live-messages-v1.json").read_text(encoding="utf-8"))
    for case in vectors["messages"]:
        assert validator.is_valid(case["message"]) == case["valid"], case["name"]
        print(f"PASS {case['name']}: {'accepted' if case['valid'] else 'rejected as required'}")
    for case in vectors["cases"]:
        state: dict[str, Any] = copy.deepcopy(vectors["fixtures"])
        results = [result for operation in case["operations"] if (result := evaluate(state, operation)) is not None]
        assert results == case["expected"], f"{case['name']}:\nexpected={case['expected']}\nactual={results}"
        final = {name: {"messages": item["messages"], "closed": item["closed"]} for name, item in state["connections"].items()}
        assert final == case["final"], f"{case['name']}:\nexpected={case['final']}\nactual={final}"
        assert all(validator.is_valid(item) for connection in final.values() for item in connection["messages"]), case["name"]
        print(f"PASS {case['name']}: outcomes {', '.join(str(result['status']) for result in results)}; messages verified")
    for case in vectors["client_reactions"]:
        assert should_fetch(case["message"], case["installed"], case["visible"]) == case["fetch"], case["name"]
        print(f"PASS {case['name']}: {case['fetch'] or 'nothing to read'}")
    for case in vectors["reconnect_waits"]:
        assert reconnect_wait(case["failures"]) == case["seconds"], case
    print(f"PASS {len(vectors['messages'])} messages, {len(vectors['cases'])} connection cases, and {len(vectors['client_reactions'])} client reactions")


if __name__ == "__main__":
    main()
