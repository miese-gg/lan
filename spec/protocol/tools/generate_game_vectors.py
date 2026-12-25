#!/usr/bin/env python3
"""Generate structural game-creation request vectors."""

from __future__ import annotations

import json
from pathlib import Path
from typing import Any

import yaml

ROOT = Path(__file__).resolve().parents[1]
OUTPUT = ROOT / "test-vectors" / "game-v1.json"


def main() -> None:
    document = yaml.safe_load((ROOT / "openapi" / "hub-v1.yaml").read_text(encoding="utf-8"))
    base = document["paths"]["/api/v1/games"]["post"]["requestBody"]["content"]["application/json"]["example"]

    def case(name: str, **changes: Any) -> dict[str, Any]:
        return {"name": name, "valid": name.startswith("valid-"), "request": {**base, **changes}}

    def missing(field: str) -> dict[str, Any]:
        request = {key: value for key, value in base.items() if key != field}
        return {"name": f"invalid-missing-{field.replace('_', '-')}", "valid": False, "request": request}

    cases = [
        case("valid-basic"),
        case("valid-empty-description-and-tags", description_md="", tags=[]),
        case("valid-unicode-title", title="Müll & Möwen 2"),
        case(
            "valid-maximum-lengths",
            game_id="a" * 64,
            title="t" * 80,
            description_md="d" * 65536,
            tags=[f"{index}".rjust(32, "a") for index in range(10)],
        ),
        *[missing(field) for field in base],
        case("invalid-reserved-client-id", game_id="@miese-client"),
        case("invalid-uppercase-id", game_id="Quake-III"),
        case("invalid-double-hyphen-id", game_id="quake--iii"),
        case("invalid-long-id", game_id="a" * 65),
        case("invalid-empty-title", title=""),
        case("invalid-title-leading-space", title=" Quake"),
        case("invalid-title-trailing-space", title="Quake "),
        case("invalid-title-control-character", title="Quake\u0007III"),
        case("invalid-long-title", title="t" * 81),
        case("invalid-long-description", description_md="d" * 65537),
        case("invalid-null-description", description_md=None),
        case("invalid-duplicate-tags", tags=["arena", "arena"]),
        case("invalid-tag-format", tags=["First Person"]),
        case("invalid-long-tag", tags=["a" * 33]),
        case("invalid-too-many-tags", tags=[f"tag-{index}" for index in range(11)]),
        case("invalid-owner-in-body", owner_user_id="user_anni_1234"),
    ]
    output = {
        "vector_version": 1,
        "schema": "../openapi/hub-v1.yaml#/components/schemas/CreateGameRequest",
        "description": "Structural game-creation vectors only; ownership and catalogue state are tested separately.",
        "cases": cases,
    }
    OUTPUT.write_text(json.dumps(output, indent=2) + "\n", encoding="utf-8")
    print(f"wrote {OUTPUT.relative_to(ROOT)} with {len(cases)} cases")


if __name__ == "__main__":
    main()
