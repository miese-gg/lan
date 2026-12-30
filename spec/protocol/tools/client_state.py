"""Test model for publishing the built-in client and for accepting its updates."""

from __future__ import annotations

import re
from typing import Any

CLIENT_GAME_ID = "@miese-client"
VERSION = re.compile(r"(0|[1-9]\d*)\.(0|[1-9]\d*)\.(0|[1-9]\d*)(?:-([0-9A-Za-z-]+(?:\.[0-9A-Za-z-]+)*))?")


def precedence(version: str) -> tuple[Any, ...] | None:
    """Return a key that sorts like Semantic Versioning 2.0.0, or None for an invalid version."""
    match = VERSION.fullmatch(version)
    if match is None or len(version) > 64:
        return None
    parts = match[4].split(".") if match[4] else []
    if any(part.isdigit() and part != "0" and part.startswith("0") for part in parts):
        return None
    # Numbers are lower than words, and a version with a suffix is lower than the one without.
    suffix = tuple((0, int(part), "") if part.isdigit() else (1, 0, part) for part in parts)
    return (int(match[1]), int(match[2]), int(match[3]), not parts, suffix)


def start_hub(state: dict[str, Any], operation: dict[str, Any]) -> dict[str, Any]:
    """Start a hub once. Returns the version_seq it publishes, or None."""
    built_in = operation["built_in"]
    nothing = {"published_seq": None}
    if built_in is None or not built_in["intact"]:
        return nothing
    version = precedence(built_in["version"])
    if version is None:
        return nothing
    own = [precedence(release["version"]) for release in state["releases"] if release["signer"] == "hub"]
    if any(known >= version for known in own) or not operation["commit_ok"]:
        return nothing
    seq = max((release["version_seq"] for release in state["releases"]), default=0) + 1
    state["releases"].append({"version": built_in["version"], "version_seq": seq, "signer": "hub", "yanked": False})
    state["audit"].append({"action": "release_publish", "actor_type": "host", "version": built_in["version"]})
    return {"published_seq": seq}


def publish_upload(state: dict[str, Any], operation: dict[str, Any]) -> dict[str, Any]:
    """An admin asks the hub to publish uploaded archives."""

    def refused(status: int, error: str) -> dict[str, Any]:
        return {"status": status, "error": error, "published_seq": None}

    if operation["role"] != "admin":
        return refused(403, "admin_required")
    version = precedence(operation["version"])
    if version is None:
        return refused(400, "invalid_request")
    if any(precedence(release["version"]) >= version for release in state["releases"] if release["signer"] == "hub"):
        return refused(409, "client_version_rejected")
    if "missing" in operation["archives"].values():
        return refused(422, "release_artifacts_missing")
    if "damaged" in operation["archives"].values():
        return refused(422, "client_invalid")
    if not operation["commit_ok"]:
        return refused(503, "game_unavailable")
    seq = max((release["version_seq"] for release in state["releases"]), default=0) + 1
    state["releases"].append({"version": operation["version"], "version_seq": seq, "signer": "hub", "yanked": False})
    state["audit"].append({"action": "release_publish", "actor_type": "user", "version": operation["version"]})
    return {"status": 200, "error": None, "published_seq": seq}


def offered(state: dict[str, Any]) -> str | None:
    """Return the version that new players download."""
    return next((release["version"] for release in reversed(state["releases"]) if not release["yanked"]), None)


def check_update(client: dict[str, Any], release: dict[str, Any] | None) -> dict[str, Any]:
    """Decide about an offered release. `remembered_pubkey` is None for accounts from before there was a hub key."""
    remembered = client["remembered_pubkey"] or client["meta_pubkey"]

    def answer(result: str) -> dict[str, Any]:
        return {"result": result, "remembered_pubkey": remembered}

    if release is None or release["version_seq"] <= client["installed_seq"]:
        return answer("none")
    if not release["signature_valid"] or release["game_id"] != CLIENT_GAME_ID:
        return answer("invalid_release")
    if release["signer_pubkey"] != remembered:
        return answer("hub_key_changed")
    return answer("update" if client["system"] in release["systems"] else "none")
