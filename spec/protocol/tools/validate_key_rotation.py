#!/usr/bin/env python3
"""Validate key-rotation vectors, author-key decisions, and signed OpenAPI examples."""

from __future__ import annotations

import copy
import json
from pathlib import Path
from typing import Any

import yaml
from jsonschema import Draft202012Validator, FormatChecker
from key_rotation_state import author_key_decision, commit, evaluate, prevalidate, proof_valid, rotation_digest

ROOT = Path(__file__).resolve().parents[1]


def main() -> None:
    document = yaml.safe_load((ROOT / "openapi" / "hub-v1.yaml").read_text(encoding="utf-8"))
    components = document["components"]

    def errors_for(schema_name: str, value: Any) -> list[Any]:
        schema = {"$ref": f"#/components/schemas/{schema_name}", "components": components}
        Draft202012Validator.check_schema(schema)
        return list(Draft202012Validator(schema, format_checker=FormatChecker()).iter_errors(value))

    rotate = document["paths"]["/api/v1/auth/keys/rotate"]["post"]
    history = document["paths"]["/api/v1/users/{user_id}/keys"]["get"]
    assert rotate["security"] == history["security"] == [{"NIP98": []}]
    request = rotate["requestBody"]["content"]["application/json"]["example"]
    identity = rotate["responses"]["200"]["content"]["application/json"]["example"]
    listed = history["responses"]["200"]["content"]["application/json"]["example"]
    assert not errors_for("RotateKeyRequest", request)
    assert not errors_for("AuthIdentity", identity)
    assert not errors_for("KeyHistory", listed)
    old, new = listed["keys"]
    assert new["pubkey"] == request["new_pubkey"] == identity["active_pubkey"]
    assert proof_valid(listed["user_id"], old["pubkey"], new["pubkey"], request), "OpenAPI request proof"
    assert proof_valid(listed["user_id"], old["pubkey"], new["pubkey"], new["rotation"]), "OpenAPI history proof"
    for broken in ({**new, "rotation": None}, {**new, "origin": "recovery"}):
        assert errors_for("KeyHistoryEntry", broken), "proof must be present exactly for rotations"

    vectors = json.loads((ROOT / "test-vectors" / "key-rotation-v1.json").read_text(encoding="utf-8"))
    digest = vectors["digest"]
    assert rotation_digest(digest["user_id"], digest["old_pubkey"], digest["new_pubkey"]).hex() == digest["digest_hex"]

    for case in vectors["requests"]:
        errors = errors_for("RotateKeyRequest", case["request"])
        assert (not errors) == case["valid"], (case["name"], errors)
        print(f"PASS {case['name']}: {'accepted' if case['valid'] else 'rejected as required'}")

    for case in vectors["cases"]:
        state = copy.deepcopy(vectors["fixtures"])
        if case["mode"] == "race":
            contexts = [prevalidate(state, operation) for operation in case["operations"]]
            assert all("user_id" in context for context in contexts), case["name"]
            results = [commit(state, operation, context) for operation, context in zip(case["operations"], contexts)]
        else:
            results = [copy.deepcopy(evaluate(state, operation)) for operation in case["operations"]]
        assert results == case["expected"], f"{case['name']}:\nexpected={case['expected']}\nactual={results}"
        flo = state["accounts"]["user_flo_1234"]
        final = {"active_pubkey": flo["keys"][-1]["pubkey"], "backup": flo["backup"], "open_browser_access": flo["open_browser_access"], "audit": state["audit"]}
        assert final == case["final"], f"{case['name']}: final state\nexpected={case['final']}\nactual={final}"
        assert sum(key["revoked_at"] is None for key in flo["keys"]) == 1, case["name"]
        assert state["accounts"]["user_anni_1234"] == vectors["fixtures"]["accounts"]["user_anni_1234"], case["name"]
        print(f"PASS {case['name']}: outcomes {', '.join(str(result['status']) for result in results)}; final state verified")

    for case in vectors["author_key_decisions"]:
        actual = author_key_decision(case["user_id"], case["remembered"], case["keys"], case["signer"])
        assert actual == case["expected"], (case["name"], actual)
        print(f"PASS {case['name']}: {actual}")
    print(f"PASS {len(vectors['requests'])} requests, {len(vectors['cases'])} rotation cases, and {len(vectors['author_key_decisions'])} author-key decisions")


if __name__ == "__main__":
    main()
