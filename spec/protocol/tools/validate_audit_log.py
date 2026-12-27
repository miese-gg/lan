#!/usr/bin/env python3
"""Validate audit vectors and keep action names consistent across all contracts."""

from __future__ import annotations

import json
import re
from pathlib import Path
from typing import Any

import yaml
from audit_log_state import ACTIONS, entry_allowed, read
from jsonschema import Draft202012Validator, FormatChecker

ROOT = Path(__file__).resolve().parents[1]


def documented_actions() -> dict[str, tuple[set[str], set[str]]]:
    text = (ROOT / "auth" / "audit-log.md").read_text(encoding="utf-8")
    rows = re.findall(r"^\| `([a-z]+_[a-z_]+)` \| ([^|]+) \| ([^|]+) \| [^|]+ \|$", text, re.M)
    return {action: (set(re.findall(r"`(\w+)`", actors)), set(re.findall(r"`(\w+)`", fields))) for action, actors, fields in rows}


def main() -> None:
    document = yaml.safe_load((ROOT / "openapi" / "hub-v1.yaml").read_text(encoding="utf-8"))
    components = document["components"]

    def errors_for(schema_name: str, value: Any) -> list[Any]:
        schema = {"$ref": f"#/components/schemas/{schema_name}", "components": components}
        Draft202012Validator.check_schema(schema)
        return list(Draft202012Validator(schema, format_checker=FormatChecker()).iter_errors(value))

    operation = document["paths"]["/api/v1/admin/audit"]["get"]
    assert operation["security"] == [{"NIP98": []}, {"AdminSessionCookie": []}]
    assert set(document["paths"]["/api/v1/admin/audit"]) == {"get"}, "the log is read-only"
    example = operation["responses"]["200"]["content"]["application/json"]["example"]
    assert not errors_for("AuditPage", example)
    assert all(entry_allowed(entry) for entry in example["entries"])

    assert documented_actions() == ACTIONS, "auth/audit-log.md and the test model differ"
    used = set()
    for name in ("admin-codes-state-v1", "game-editing-v1", "key-rotation-v1", "release-control-v1"):
        for case in json.loads((ROOT / "test-vectors" / f"{name}.json").read_text(encoding="utf-8"))["cases"]:
            used |= {event["action"] for event in case.get("audit", []) + case.get("final", {}).get("audit", [])}
    assert used and used <= set(ACTIONS), f"undocumented audit actions: {used - set(ACTIONS)}"
    print(f"PASS {len(ACTIONS)} documented actions; {len(used)} used by other vector families")

    vectors = json.loads((ROOT / "test-vectors" / "audit-log-v1.json").read_text(encoding="utf-8"))
    assert {entry["action"] for entry in vectors["entries"]} == set(ACTIONS), "every action needs an example"
    for entry in vectors["entries"]:
        assert not errors_for("AuditEntry", entry) and entry_allowed(entry), entry
    for case in vectors["invalid_entries"]:
        assert errors_for("AuditEntry", case["entry"]) or not entry_allowed(case["entry"]), case["name"]
        print(f"PASS {case['name']}: rejected as required")
    for case in vectors["reads"]:
        actual = read(vectors["entries"], vectors["roles"], case["operation"])
        assert actual == case["expected"], (case["name"], actual)
        print(f"PASS {case['name']}: {actual['status']}")
    print(f"PASS {len(vectors['entries'])} entries, {len(vectors['invalid_entries'])} invalid entries, and {len(vectors['reads'])} reads")


if __name__ == "__main__":
    main()
