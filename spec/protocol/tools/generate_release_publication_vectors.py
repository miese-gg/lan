#!/usr/bin/env python3
"""Generate structural release-publication request vectors."""

from __future__ import annotations

import copy
import json
from pathlib import Path
from typing import Any

import yaml

ROOT = Path(__file__).resolve().parents[1]
OPENAPI = ROOT / "openapi" / "hub-v1.yaml"
OUTPUT = ROOT / "test-vectors" / "release-publication-v1.json"


def main() -> None:
    document = yaml.safe_load(OPENAPI.read_text(encoding="utf-8"))
    example = document["paths"]["/api/v1/games/{game_id}/releases"]["post"]["requestBody"]["content"]["application/json"]["example"]

    def case(name: str, valid: bool, request: dict[str, Any]) -> dict[str, Any]:
        return {"name": name, "valid": valid, "request": request}

    missing_sig = copy.deepcopy(example)
    del missing_sig["manifest_sig"]
    uppercase_sig = copy.deepcopy(example)
    uppercase_sig["manifest_sig"] = uppercase_sig["manifest_sig"].upper()
    object_manifest = copy.deepcopy(example)
    object_manifest["manifest_json"] = {"manifest_version": 1}
    empty_manifest = copy.deepcopy(example)
    empty_manifest["manifest_json"] = ""
    extra_field = copy.deepcopy(example)
    extra_field["manifest"] = {"nested": "not-accepted"}
    short_sig = copy.deepcopy(example)
    short_sig["manifest_sig"] = "abcd"

    cases = [
        case("valid-canonical-publication", True, example),
        case("invalid-missing-signature", False, missing_sig),
        case("invalid-uppercase-signature", False, uppercase_sig),
        case("invalid-manifest-nested-object", False, object_manifest),
        case("invalid-empty-manifest-json", False, empty_manifest),
        case("invalid-unexpected-nested-manifest", False, extra_field),
        case("invalid-short-signature", False, short_sig),
    ]
    output = {
        "vector_version": 1,
        "schema": "../openapi/hub-v1.yaml#/components/schemas/PublishReleaseRequest",
        "description": "Structural publication wrapper vectors only; publication state is tested separately.",
        "cases": cases,
    }
    OUTPUT.write_text(json.dumps(output, indent=2) + "\n", encoding="utf-8")
    print(f"wrote {OUTPUT.relative_to(ROOT)} with {len(cases)} cases")


if __name__ == "__main__":
    main()
