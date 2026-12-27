#!/usr/bin/env python3
"""Validate artifact-upload declarations and OpenAPI lifecycle examples."""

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
    create = paths["/api/v1/artifact-uploads"]["post"]
    status = paths["/api/v1/artifact-uploads/{upload_id}"]["get"]
    patch = paths["/api/v1/artifact-uploads/{upload_id}"]["patch"]
    complete = paths["/api/v1/artifact-uploads/{upload_id}/complete"]["post"]
    # NIP-98 signs the exact URL, so completion must exist at one path only.
    assert "post" not in paths["/api/v1/artifact-uploads/{upload_id}"]
    for operation in (create, status, patch, complete):
        assert operation["security"] == [{"NIP98": []}]
    assert create["requestBody"]["required"] is True
    assert "requestBody" not in complete
    assert "application/octet-stream" in patch["requestBody"]["content"]
    assert components["parameters"]["UploadOffset"]["required"] is True
    assert components["parameters"]["UploadId"]["required"] is True
    assert components["schemas"]["CreateUploadRequest"]["additionalProperties"] is False

    request_example = create["requestBody"]["content"]["application/json"]["example"]
    assert_valid("CreateUploadRequest", request_example, "OpenAPI create-upload request")
    for code in ("201", "200"):
        example = create["responses"][code]["content"]["application/json"]["example"]
        assert_valid("UploadStatus", example, f"OpenAPI create response {code}")
        assert example["offset"] <= example["expected_size"]
    for operation, code in ((status, "200"), (patch, "200")):
        example = operation["responses"][code]["content"]["application/json"]["example"]
        assert_valid("UploadStatus", example, f"OpenAPI upload status {code}")
        assert example["offset"] <= example["expected_size"]
    artifact = complete["responses"]["200"]["content"]["application/json"]["example"]
    assert_valid("Artifact", artifact, "OpenAPI completed artifact")
    assert artifact["status"] == "complete"
    for response_name in ("UploadOffsetConflict", "UploadIncomplete"):
        example = components["responses"][response_name]["content"]["application/json"]["example"]
        assert_valid("UploadStatusError", example, f"{response_name} example")

    vectors = json.loads((ROOT / "test-vectors" / "artifact-uploads-v1.json").read_text(encoding="utf-8"))
    request_validator = validator_for("CreateUploadRequest")
    for case in vectors["cases"]:
        errors = list(request_validator.iter_errors(case["request"]))
        actual = not errors
        assert actual == case["valid"], f"{case['name']}: expected {case['valid']}, got {actual}: {errors}"
        print(f"PASS {case['name']}: {'accepted' if actual else 'rejected as required'}")

    print(f"PASS {len(vectors['cases'])}/{len(vectors['cases'])} upload declaration cases")
    print("PASS upload OpenAPI security, offsets, status, artifact, and error examples")


if __name__ == "__main__":
    main()
