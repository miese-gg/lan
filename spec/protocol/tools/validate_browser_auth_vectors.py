#!/usr/bin/env python3
"""Validate browser-auth structural vectors and OpenAPI session examples."""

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

    paths = document["paths"]
    issue = paths["/api/v1/auth/browser-codes"]["post"]
    exchange = paths["/api/v1/auth/browser/exchange"]["post"]
    logout = paths["/api/v1/auth/browser/logout"]["post"]
    assert issue["security"] == [{"NIP98": []}]
    assert exchange["security"] == []
    assert issue["requestBody"]["required"] is False
    assert exchange["parameters"][0]["$ref"] == "#/components/parameters/Origin"
    assert logout["parameters"][0]["$ref"] == "#/components/parameters/Origin"
    assert components["parameters"]["Origin"]["required"] is True
    assert len(logout["security"]) == 2
    assert logout["security"][0] == {"MemberSessionCookie": [], "CsrfToken": []}
    assert logout["security"][1] == {"AdminSessionCookie": [], "CsrfToken": []}
    assert components["securitySchemes"]["MemberSessionCookie"]["name"] == "miese_member_session"
    assert components["securitySchemes"]["AdminSessionCookie"]["name"] == "miese_admin_session"
    assert components["securitySchemes"]["CsrfToken"]["name"] == "X-Miese-CSRF"

    issue_request = issue["requestBody"]["content"]["application/json"]["example"]
    exchange_request = exchange["requestBody"]["content"]["application/json"]["example"]
    issue_response = issue["responses"]["201"]["content"]["application/json"]["example"]
    exchange_response = exchange["responses"]["200"]["content"]["application/json"]["example"]
    assert_valid("BrowserCodeRequest", issue_request, "OpenAPI code issue request")
    assert_valid("BrowserExchangeRequest", exchange_request, "OpenAPI exchange request")
    assert_valid("BrowserCodeIssue", issue_response, "OpenAPI code issue response")
    assert_valid("BrowserSession", exchange_response, "OpenAPI browser session response")
    assert len(issue_response["code"]) == 43
    assert len(exchange_response["csrf_token"]) == 43
    assert "session_token" not in exchange_response and "code" not in exchange_response
    assert components["schemas"]["BrowserCode"]["writeOnly"] is True

    vectors = json.loads((ROOT / "test-vectors" / "browser-auth-v1.json").read_text(encoding="utf-8"))
    for case in vectors["cases"]:
        errors = list(validator_for(case["schema"]).iter_errors(case["request"]))
        actual = not errors
        assert actual == case["valid"], f"{case['name']}: expected {case['valid']}, got {actual}: {errors}"
        print(f"PASS {case['name']}: {'accepted' if actual else 'rejected as required'}")

    print(f"PASS {len(vectors['cases'])}/{len(vectors['cases'])} browser-auth structural cases")
    print("PASS browser-auth security schemes, Origin, cookie examples, and secret handling")


if __name__ == "__main__":
    main()
