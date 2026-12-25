#!/usr/bin/env python3
"""Generate structural invite and recovery-code creation vectors."""

from __future__ import annotations

import json
from pathlib import Path
from typing import Any

import yaml

ROOT = Path(__file__).resolve().parents[1]
OUTPUT = ROOT / "test-vectors" / "admin-codes-v1.json"


def main() -> None:
    paths = yaml.safe_load((ROOT / "openapi" / "hub-v1.yaml").read_text(encoding="utf-8"))["paths"]

    def example(path: str) -> dict[str, Any]:
        return paths[path]["post"]["requestBody"]["content"]["application/json"]["example"]

    recovery = example("/api/v1/admin/recovery-codes")

    def case(name: str, kind: str, request: dict[str, Any]) -> dict[str, Any]:
        return {"name": name, "request_type": kind, "valid": name.startswith("valid-"), "request": request}

    cases = [
        case("valid-invite-example", "invite", example("/api/v1/admin/invites")),
        case("valid-invite-default-lifetime", "invite", {"role": "member"}),
        case("valid-invite-admin", "invite", {"role": "admin"}),
        case("valid-invite-minimum-lifetime", "invite", {"role": "member", "expires_in_seconds": 300}),
        case("valid-invite-maximum-lifetime", "invite", {"role": "member", "expires_in_seconds": 604800}),
        case("invalid-invite-missing-role", "invite", {"expires_in_seconds": 300}),
        case("invalid-invite-unknown-role", "invite", {"role": "owner"}),
        case("invalid-invite-short-lifetime", "invite", {"role": "member", "expires_in_seconds": 299}),
        case("invalid-invite-long-lifetime", "invite", {"role": "member", "expires_in_seconds": 604801}),
        case("invalid-invite-string-lifetime", "invite", {"role": "member", "expires_in_seconds": "300"}),
        case("invalid-invite-chosen-code", "invite", {"role": "member", "code": "CHOSEN-BY-CLIENT"}),
        case("valid-recovery-replace-key", "recovery", recovery),
        case("valid-recovery-fetch-backup", "recovery", {**recovery, "kind": "fetch-backup"}),
        case("invalid-recovery-missing-user", "recovery", {"kind": "replace-key"}),
        case("invalid-recovery-missing-kind", "recovery", {"user_id": recovery["user_id"]}),
        case("invalid-recovery-unknown-kind", "recovery", {**recovery, "kind": "reset-password"}),
        case("invalid-recovery-nickname", "recovery", {"nickname": "flo", "kind": "replace-key"}),
        case("invalid-recovery-chosen-lifetime", "recovery", {**recovery, "expires_in_seconds": 86400}),
    ]
    output = {
        "vector_version": 1,
        "schemas": {
            "invite": "../openapi/hub-v1.yaml#/components/schemas/CreateInviteRequest",
            "recovery": "../openapi/hub-v1.yaml#/components/schemas/CreateRecoveryCodeRequest",
        },
        "description": "Structural creation requests only; rights and code state are tested separately.",
        "cases": cases,
    }
    OUTPUT.write_text(json.dumps(output, indent=2) + "\n", encoding="utf-8")
    print(f"wrote {OUTPUT.relative_to(ROOT)} with {len(cases)} cases")


if __name__ == "__main__":
    main()
