#!/usr/bin/env python3
"""Generate structural browser-code issuance and exchange vectors."""

from __future__ import annotations

import copy
import json
from pathlib import Path
from typing import Any

import yaml

ROOT = Path(__file__).resolve().parents[1]
OPENAPI = ROOT / "openapi" / "hub-v1.yaml"
OUTPUT = ROOT / "test-vectors" / "browser-auth-v1.json"


def main() -> None:
    document = yaml.safe_load(OPENAPI.read_text(encoding="utf-8"))
    paths = document["paths"]
    issue = paths["/api/v1/auth/browser-codes"]["post"]["requestBody"]["content"]["application/json"]["example"]
    exchange = paths["/api/v1/auth/browser/exchange"]["post"]["requestBody"]["content"]["application/json"]["example"]

    def case(name: str, schema: str, valid: bool, request: Any) -> dict[str, Any]:
        return {"name": name, "schema": schema, "valid": valid, "request": request}

    admin_issue = copy.deepcopy(issue)
    admin_issue["purpose"] = "admin"
    bad_purpose = copy.deepcopy(issue)
    bad_purpose["purpose"] = "owner"
    issue_extra = copy.deepcopy(issue)
    issue_extra["code"] = exchange["code"]
    exchange_missing = copy.deepcopy(exchange)
    del exchange_missing["code"]
    exchange_short = copy.deepcopy(exchange)
    exchange_short["code"] = "SHORT"
    exchange_purpose = copy.deepcopy(exchange)
    exchange_purpose["purpose"] = "admin"

    cases = [
        case("valid-member-code-issue", "BrowserCodeRequest", True, issue),
        case("valid-admin-code-issue", "BrowserCodeRequest", True, admin_issue),
        case("valid-browser-exchange", "BrowserExchangeRequest", True, exchange),
        case("valid-empty-code-issue-defaults-member", "BrowserCodeRequest", True, {}),
        case("invalid-code-issue-purpose", "BrowserCodeRequest", False, bad_purpose),
        case("invalid-code-issue-unexpected-code", "BrowserCodeRequest", False, issue_extra),
        case("invalid-exchange-missing-code", "BrowserExchangeRequest", False, exchange_missing),
        case("invalid-exchange-short-code", "BrowserExchangeRequest", False, exchange_short),
        case("invalid-exchange-unexpected-purpose", "BrowserExchangeRequest", False, exchange_purpose),
    ]
    output = {
        "vector_version": 1,
        "schema": "../openapi/hub-v1.yaml#/components/schemas",
        "description": "Structural browser-auth vectors only; code/session state is tested separately.",
        "cases": cases,
    }
    OUTPUT.write_text(json.dumps(output, indent=2) + "\n", encoding="utf-8")
    print(f"wrote {OUTPUT.relative_to(ROOT)} with {len(cases)} cases")


if __name__ == "__main__":
    main()
