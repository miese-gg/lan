#!/usr/bin/env python3
"""Generate structural artifact-upload declaration vectors."""

from __future__ import annotations

import copy
import json
from pathlib import Path
from typing import Any

import yaml

ROOT = Path(__file__).resolve().parents[1]
OPENAPI = ROOT / "openapi" / "hub-v1.yaml"
OUTPUT = ROOT / "test-vectors" / "artifact-uploads-v1.json"


def main() -> None:
    document = yaml.safe_load(OPENAPI.read_text(encoding="utf-8"))
    example = document["paths"]["/api/v1/artifact-uploads"]["post"]["requestBody"]["content"]["application/json"]["example"]

    def case(name: str, valid: bool, request: dict[str, Any]) -> dict[str, Any]:
        return {"name": name, "valid": valid, "request": request}

    raw = copy.deepcopy(example)
    raw["filename"] = "quake3"
    raw["mime"] = "application/octet-stream"
    missing_hash = copy.deepcopy(example)
    del missing_hash["expected_sha256"]
    uppercase_hash = copy.deepcopy(example)
    uppercase_hash["expected_sha256"] = uppercase_hash["expected_sha256"].upper()
    zero_size = copy.deepcopy(example)
    zero_size["expected_size"] = 0
    path_filename = copy.deepcopy(example)
    path_filename["filename"] = "../quake3.zip"
    bad_mime = copy.deepcopy(example)
    bad_mime["mime"] = "application zip"
    extra_field = copy.deepcopy(example)
    extra_field["chunks"] = []

    cases = [
        case("valid-zip-declaration", True, example),
        case("valid-raw-declaration", True, raw),
        case("invalid-missing-hash", False, missing_hash),
        case("invalid-uppercase-hash", False, uppercase_hash),
        case("invalid-zero-size", False, zero_size),
        case("invalid-filename-path", False, path_filename),
        case("invalid-mime-with-space", False, bad_mime),
        case("invalid-unexpected-chunks-field", False, extra_field),
    ]
    output = {
        "vector_version": 1,
        "schema": "../openapi/hub-v1.yaml#/components/schemas/CreateUploadRequest",
        "description": "Structural artifact-upload declarations only; upload state is tested separately.",
        "cases": cases,
    }
    OUTPUT.write_text(json.dumps(output, indent=2) + "\n", encoding="utf-8")
    print(f"wrote {OUTPUT.relative_to(ROOT)} with {len(cases)} cases")


if __name__ == "__main__":
    main()
