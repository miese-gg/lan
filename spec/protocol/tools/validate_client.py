#!/usr/bin/env python3
"""Validate the vectors for distributing the client, and the API parts that belong to it."""

from __future__ import annotations

import copy
import json
from itertools import pairwise
from pathlib import Path
from typing import Any

import yaml
from client_state import CLIENT_GAME_ID, check_update, offered, precedence, publish_upload, start_hub
from embit import ec
from jsonschema import Draft202012Validator, FormatChecker
from release_publication_state import parse_and_verify

ROOT = Path(__file__).resolve().parents[1]


def main() -> None:
    document = yaml.safe_load((ROOT / "openapi" / "hub-v1.yaml").read_text(encoding="utf-8"))
    components = document["components"]

    def errors_for(schema_name: str, value: Any) -> list[Any]:
        schema = {"$ref": f"#/components/schemas/{schema_name}", "components": components}
        return list(Draft202012Validator(schema, format_checker=FormatChecker()).iter_errors(value))

    meta = document["paths"]["/api/meta"]["get"]["responses"]["200"]["content"]["application/json"]["example"]
    assert not errors_for("HubMeta", meta)
    assert errors_for("HubMeta", {key: value for key, value in meta.items() if key != "hub_pubkey"}), "hub_pubkey is required"

    game = document["paths"]["/api/v1/games/{game_id}"]["get"]["responses"]["200"]["content"]["application/json"]["example"]
    client = {**game, "game_id": CLIENT_GAME_ID, "owner": None}
    assert not errors_for("Game", game) and not errors_for("Game", client)
    assert errors_for("Game", {**game, "owner": None}), "every other game has an owner"
    assert errors_for("Game", {**client, "owner": game["owner"]}), "the client has no owner"
    print("PASS hub key and client owner in the API")

    vectors = json.loads((ROOT / "test-vectors" / "client-v1.json").read_text(encoding="utf-8"))
    assert ec.PrivateKey(bytes.fromhex(vectors["hub_secret_key_hex"])).get_public_key().xonly().hex() == vectors["hub_pubkey"]
    manifest, error = parse_and_verify(vectors["release"])
    assert error is None and manifest is not None, error
    assert manifest["game_id"] == CLIENT_GAME_ID and manifest["signer_pubkey"] == vectors["hub_pubkey"]
    print("PASS release signed by the hub")

    versions = [precedence(version) for version in vectors["ascending_versions"]]
    assert None not in versions and all(low < high for low, high in pairwise(versions))
    assert all(precedence(version) is None for version in vectors["invalid_versions"])
    print(f"PASS {len(versions)} ordered and {len(vectors['invalid_versions'])} invalid versions")

    for case in vectors["publishing"]:
        state = {"releases": copy.deepcopy(case["releases"]), "audit": []}
        actual = [start_hub(state, operation) for operation in case["starts"]]
        assert actual == case["expected"], (case["name"], actual)
        final = {"offered_version": offered(state), "audit_events": len(state["audit"])}
        assert final == case["final"], (case["name"], final)
        assert all(entry["actor_type"] == "host" for entry in state["audit"]), case["name"]
        print(f"PASS {case['name']}")

    operation = document["paths"]["/api/v1/admin/client"]["post"]
    assert operation["security"] == [{"NIP98": []}]
    assert not errors_for("PublishClientRequest", operation["requestBody"]["content"]["application/json"]["example"])
    assert not errors_for("Game", operation["responses"]["200"]["content"]["application/json"]["example"])
    for case in vectors["upload_requests"]:
        assert (not errors_for("PublishClientRequest", case["request"])) == case["valid"], case["name"]
        print(f"PASS {case['name']}")
    for case in vectors["uploads"]:
        state = {"releases": copy.deepcopy(case["releases"]), "audit": []}
        actual = [publish_upload(state, operation) for operation in case["requests"]]
        assert actual == case["expected"], (case["name"], actual)
        final = {"offered_version": offered(state), "audit_events": len(state["audit"])}
        assert final == case["final"], (case["name"], final)
        print(f"PASS {case['name']}: {', '.join(str(item['status']) for item in actual)}")

    for case in vectors["updates"]:
        actual = check_update(case["client"], case["release"])
        assert actual == case["expected"], (case["name"], actual)
        print(f"PASS {case['name']}: {actual['result']}")


if __name__ == "__main__":
    main()
