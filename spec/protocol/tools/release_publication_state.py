"""Deterministic signed-release publication and immutable-read model."""

from __future__ import annotations

import copy
import hashlib
import json
import re
from pathlib import Path
from typing import Any

import rfc8785
from embit import ec
from jsonschema import Draft202012Validator, FormatChecker
from release_manifest_semantics import validate_manifest as semantic_errors

ROOT = Path(__file__).resolve().parents[1]
DOMAIN = b"miese.gg/release-manifest/v1"
CLIENT_GAME_ID = "@miese-client"
SCHEMA = json.loads((ROOT / "schemas" / "release-manifest-v1.schema.json").read_text())
VALIDATOR = Draft202012Validator(SCHEMA, format_checker=FormatChecker())


def canonical(manifest: dict[str, Any]) -> bytes:
    return rfc8785.dumps(manifest)


def digest(canonical_bytes: bytes) -> bytes:
    return hashlib.sha256(DOMAIN + b"\x00" + canonical_bytes).digest()


def sign_manifest(manifest: dict[str, Any], secret: bytes) -> tuple[str, str]:
    canonical_bytes = canonical(manifest)
    signature = ec.PrivateKey(secret).schnorr_sign(digest(canonical_bytes)).serialize().hex()
    return canonical_bytes.decode("utf-8"), signature


def rejection(status: int, error: str, reason: str, **values: Any) -> dict[str, Any]:
    result = {
        "status": status,
        "error": error,
        "reason": reason,
        "release_id": None,
        "version_seq": None,
        "expected_version_seq": None,
        "release_count": None,
    }
    result.update(values)
    return result


def success(status: int, **values: Any) -> dict[str, Any]:
    return rejection(status, None, "ok", **values)


def reject_duplicate_keys(pairs: list[tuple[str, Any]]) -> dict[str, Any]:
    result: dict[str, Any] = {}
    for key, value in pairs:
        if key in result:
            raise ValueError(f"duplicate key: {key}")
        result[key] = value
    return result


def parse_and_verify(request: dict[str, Any]) -> tuple[dict[str, Any] | None, dict[str, Any] | None]:
    try:
        manifest = json.loads(request["manifest_json"], object_pairs_hook=reject_duplicate_keys)
    except (json.JSONDecodeError, UnicodeDecodeError, ValueError):
        return None, rejection(422, "release_manifest_invalid", "invalid_manifest")
    if not isinstance(manifest, dict) or list(VALIDATOR.iter_errors(manifest)) or semantic_errors(manifest):
        return None, rejection(422, "release_manifest_invalid", "invalid_manifest")
    canonical_bytes = canonical(manifest)
    if canonical_bytes.decode("utf-8") != request["manifest_json"]:
        return None, rejection(422, "release_noncanonical_manifest", "noncanonical_manifest")
    if not re.fullmatch(r"[0-9a-f]{128}", request["manifest_sig"]):
        return None, rejection(422, "release_signature_invalid", "invalid_signature")
    try:
        public_key = ec.PublicKey.from_xonly(bytes.fromhex(manifest["signer_pubkey"]))
        signature = ec.SchnorrSig(bytes.fromhex(request["manifest_sig"]))
        valid = public_key.schnorr_verify(signature, digest(canonical_bytes))
    except (ValueError, TypeError):
        valid = False
    if not valid:
        return None, rejection(422, "release_signature_invalid", "invalid_signature")
    return manifest, None


def prevalidate_publish(state: dict[str, Any], operation: dict[str, Any]) -> dict[str, Any]:
    if operation["auth_key_status"] != "active":
        return rejection(401, "authentication_required", "auth_revoked")
    manifest, error = parse_and_verify(operation["request"])
    if error:
        return error
    if operation["auth_pubkey"] != manifest["signer_pubkey"]:
        return rejection(403, "release_ownership_rejected", "signer_mismatch")
    key = state["keys"].get(operation["auth_pubkey"])
    if key is None or key["status"] != "active":
        return rejection(401, "authentication_required", "auth_revoked")

    path_game_id = operation["path_game_id"]
    game = state["games"].get(path_game_id)
    if game is None:
        return rejection(404, "game_not_found", "game_not_found")
    if manifest["game_id"] != path_game_id:
        return rejection(409, "release_game_mismatch", "game_mismatch")
    # Only the hub itself publishes the client, and never through this request.
    if path_game_id == CLIENT_GAME_ID or key["user_id"] != game["owner_user_id"]:
        return rejection(403, "release_ownership_rejected", "ownership_rejected")
    if game["yanked"]:
        return rejection(409, "release_state_rejected", "game_yanked")

    for release in state["releases"].values():
        if (
            release["game_id"] == path_game_id
            and release["version_seq"] == manifest["version_seq"]
            and release["manifest_json"] == operation["request"]["manifest_json"]
        ):
            return {"existing": release, "game": game, "manifest": manifest}

    expected_seq = game["current_seq"] + 1
    if manifest["version_seq"] != expected_seq:
        return rejection(409, "release_sequence_conflict", "sequence_conflict", expected_version_seq=expected_seq)
    if any(release["game_id"] == path_game_id and release["version"] == manifest["version"] for release in state["releases"].values()):
        return rejection(409, "release_version_conflict", "version_conflict", expected_version_seq=expected_seq)

    for artifact in manifest["artifacts"]:
        stored = state["artifacts"].get(artifact["sha256"])
        if stored is None:
            return rejection(422, "release_artifacts_missing", "artifacts_missing")
        if stored["size"] != artifact["size"] or stored["piece_sha256"] != artifact["piece_sha256"]:
            return rejection(422, "release_artifacts_mismatch", "artifacts_mismatch")
    return {"game": game, "manifest": manifest, "request": operation["request"]}


def commit_publish(state: dict[str, Any], operation: dict[str, Any], context: dict[str, Any]) -> dict[str, Any]:
    if "existing" in context:
        existing = context["existing"]
        return success(200, release_id=existing["id"], version_seq=existing["version_seq"], release_count=len(state["releases"]))
    if not operation["commit_ok"]:
        return rejection(503, "release_unavailable", "commit_failed")
    manifest = context["manifest"]
    request = context["request"]
    release = {
        "id": operation["release_id"],
        "game_id": manifest["game_id"],
        "version": manifest["version"],
        "version_seq": manifest["version_seq"],
        "signer_pubkey": manifest["signer_pubkey"],
        "published_at": operation["now"],
        "manifest_json": request["manifest_json"],
        "manifest_sig": request["manifest_sig"],
        "yanked_at": None,
        "artifact_count": len(manifest["artifacts"]),
        "artifact_hashes": [artifact["sha256"] for artifact in manifest["artifacts"]],
    }
    state["releases"][release["id"]] = release
    game = context["game"]
    game["current_seq"] = manifest["version_seq"]
    state["notifications"] += 1
    return success(201, release_id=release["id"], version_seq=release["version_seq"], release_count=len(state["releases"]))


def publish(state: dict[str, Any], operation: dict[str, Any]) -> dict[str, Any]:
    context = prevalidate_publish(state, operation)
    if "game" not in context and "existing" not in context:
        return context
    return commit_publish(state, operation, context)


def get_release(state: dict[str, Any], operation: dict[str, Any]) -> dict[str, Any]:
    release = state["releases"].get(operation["release_id"])
    if release is None:
        return rejection(404, "release_not_found", "release_not_found")
    return success(200, release_id=release["id"], version_seq=release["version_seq"], release_count=len(state["releases"]))


def evaluate(state: dict[str, Any], operation: dict[str, Any]) -> dict[str, Any]:
    if operation["action"] == "publish":
        return publish(state, operation)
    if operation["action"] == "get":
        return get_release(state, operation)
    raise AssertionError(f"unknown action {operation['action']}")
