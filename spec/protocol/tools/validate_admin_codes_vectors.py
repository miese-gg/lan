#!/usr/bin/env python3
"""Validate admin-code request vectors and admin OpenAPI operations."""

from __future__ import annotations

import copy
import json
from pathlib import Path
from typing import Any

import yaml
from jsonschema import Draft202012Validator, FormatChecker

ROOT = Path(__file__).resolve().parents[1]
DESKTOP = {"NIP98": []}
PANEL_READ = {"AdminSessionCookie": []}
PANEL_WRITE = {"AdminSessionCookie": [], "CsrfToken": []}
SECURITY = {
    ("/api/v1/admin/users", "get"): [DESKTOP, PANEL_READ],
    ("/api/v1/admin/invites", "get"): [DESKTOP, PANEL_READ],
    ("/api/v1/admin/invites", "post"): [DESKTOP, PANEL_WRITE],
    ("/api/v1/admin/invites/{invite_id}/revoke", "post"): [DESKTOP, PANEL_WRITE],
    ("/api/v1/admin/recovery-codes", "post"): [DESKTOP],
    ("/api/v1/admin/recovery-codes/{recovery_id}/revoke", "post"): [DESKTOP, PANEL_WRITE],
}


def main() -> None:
    document = yaml.safe_load((ROOT / "openapi" / "hub-v1.yaml").read_text(encoding="utf-8"))
    components = document["components"]

    def is_valid(schema_name: str, value: Any) -> bool:
        schema = {"$ref": f"#/components/schemas/{schema_name}", "components": components}
        Draft202012Validator.check_schema(schema)
        return Draft202012Validator(schema, format_checker=FormatChecker()).is_valid(value)

    for (path, method), security in SECURITY.items():
        operation = document["paths"][path][method]
        assert operation["security"] == security, (path, method)
        bodies = [operation["requestBody"]] if "requestBody" in operation else []
        for response in operation["responses"].values():
            if "$ref" in response:
                response = components["responses"][response["$ref"].rsplit("/", 1)[1]]
            bodies.append(response)
        for body in bodies:
            content = body["content"]["application/json"]
            schema_name = content["schema"]["$ref"].rsplit("/", 1)[1]
            examples = [item["value"] for item in content["examples"].values()] if "examples" in content else [content["example"]]
            for example in examples:
                assert is_valid(schema_name, example), (path, method, schema_name, example)

    listing = document["paths"]["/api/v1/admin/invites"]["get"]["responses"]["200"]["content"]["application/json"]["example"]
    leaked = copy.deepcopy(listing)
    admin_invite = next(invite for invite in leaked["invites"] if invite["role"] == "admin" and invite["status"] == "open")
    admin_invite["code"] = "ADMIN-CODE-LEAK"
    assert not is_valid("InviteList", leaked), "listed admin invite codes must be rejected"
    used = copy.deepcopy(listing)
    next(invite for invite in used["invites"] if invite["role"] == "member")["status"] = "used"
    assert not is_valid("InviteList", used), "codes of closed invites must be rejected"

    vectors = json.loads((ROOT / "test-vectors" / "admin-codes-v1.json").read_text(encoding="utf-8"))
    for case in vectors["cases"]:
        actual = is_valid(vectors["schemas"][case["request_type"]].rsplit("/", 1)[1], case["request"])
        assert actual == case["valid"], f"{case['name']}: expected valid={case['valid']}"
        print(f"PASS {case['name']}: {'accepted' if actual else 'rejected as required'}")
    print(f"PASS {len(vectors['cases'])}/{len(vectors['cases'])} admin-code structural cases")
    print("PASS admin OpenAPI security modes, examples, and invite-code secrecy")


if __name__ == "__main__":
    main()
