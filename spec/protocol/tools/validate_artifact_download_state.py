#!/usr/bin/env python3
"""Validate artifact download vectors and OpenAPI range responses."""

from __future__ import annotations

import hashlib
import json
from pathlib import Path
from typing import Any

import yaml

from artifact_download_state import download

ROOT = Path(__file__).resolve().parents[1]
ERROR_BY_REASON = {
    "artifact_missing": "artifact_not_found",
    "unsatisfiable": "range_not_satisfiable",
    "invalid_range": "invalid_request",
    "multiple_ranges": "invalid_request",
    "invalid_unit": "invalid_request",
}


def materialize(value: Any) -> Any:
    if isinstance(value, dict):
        if set(value) == {"$bytes_hex"}:
            return bytes.fromhex(value["$bytes_hex"])
        return {key: materialize(item) for key, item in value.items()}
    if isinstance(value, list):
        return [materialize(item) for item in value]
    return value


def main() -> None:
    document = yaml.safe_load((ROOT / "openapi" / "hub-v1.yaml").read_text(encoding="utf-8"))
    operation = document["paths"]["/api/v1/artifacts/{sha256}"]["get"]
    components = document["components"]
    assert operation["security"] == [{"NIP98": []}]
    assert components["parameters"]["Range"]["required"] is False
    assert components["parameters"]["ArtifactSha256"]["required"] is True
    assert operation["responses"]["200"]["headers"]["Content-Length"]["example"] == 1000
    assert operation["responses"]["206"]["headers"]["Content-Range"]["example"] == "bytes 3-5/1000"
    assert operation["responses"]["206"]["headers"]["Accept-Ranges"]["example"] == "bytes"
    assert components["responses"]["RangeNotSatisfiable"]["headers"]["Content-Range"]["example"] == "bytes */1000"
    assert components["responses"]["RangeNotSatisfiable"]["content"]["application/json"]["example"] == {"error": "range_not_satisfiable"}
    assert components["responses"]["ArtifactNotFound"]["content"]["application/json"]["example"] == {"error": "artifact_not_found"}
    print("PASS download OpenAPI security, range parameters, and response headers")

    vectors = materialize(json.loads((ROOT / "test-vectors" / "artifact-download-state-v1.json").read_text(encoding="utf-8")))
    for case in vectors["cases"]:
        actual = download(vectors["fixtures"], case["request"])
        expected = case["expected"]
        for key, value in expected.items():
            assert actual[key] == value, f"{case['name']}: {key}: expected {value!r}, got {actual[key]!r}"
        if actual["status"] in {200, 206}:
            assert actual["error"] is None, case["name"]
        else:
            assert actual["error"] == ERROR_BY_REASON[actual["reason"]], case["name"]
        print(f"PASS {case['name']}: status {actual['status']}, {actual['content_length'] or 0} body bytes")

    for sha256, artifact in vectors["fixtures"]["artifacts"].items():
        assert hashlib.sha256(artifact["bytes"]).hexdigest() == sha256
    print(f"PASS {len(vectors['cases'])}/{len(vectors['cases'])} artifact-download cases")


if __name__ == "__main__":
    main()
