"""Deterministic test model for LAN-sharing registrations, peer lists, and grants."""

from __future__ import annotations

import base64
import hashlib
import hmac
from typing import Any

DOMAIN = b"miese.gg/peer-grant/v1"
REGISTRATION_SECONDS = 300
GRANT_SECONDS = 600
CLOCK_TOLERANCE = 60


def make_grant(secret: str, sha256: str, expires_at: int) -> str:
    key = base64.urlsafe_b64decode(secret + "=")
    message = DOMAIN + b"\x00" + bytes.fromhex(sha256) + expires_at.to_bytes(8, "big")
    return f"{expires_at}.{hmac.new(key, message, hashlib.sha256).hexdigest()}"


def register(state: dict[str, Any], operation: dict[str, Any]) -> dict[str, Any]:
    key = f"{operation['user_id']}/{operation['device_id']}"
    current = state["peers"].get(key)
    active = current is not None and operation["now"] < current["expires_at"]
    peer = {
        **operation["request"],
        "peer_secret": current["peer_secret"] if active else operation["new_secret"],
        "expires_at": operation["now"] + REGISTRATION_SECONDS,
    }
    state["peers"][key] = peer
    return {"status": 200, "peer_secret": peer["peer_secret"], "expires_at": peer["expires_at"]}


def list_peers(state: dict[str, Any], operation: dict[str, Any]) -> dict[str, Any]:
    sha256, now = operation["sha256"], operation["now"]
    if sha256 not in state["artifacts"]:
        return {"status": 404, "error": "artifact_not_found"}
    # The hub picks up to 10 at random; the vectors stay below that and use registration order.
    peers = [
        {
            "address": peer["address"],
            "port": peer["port"],
            "grant": make_grant(peer["peer_secret"], sha256, now + GRANT_SECONDS),
        }
        for peer in state["peers"].values()
        if state["artifacts"][sha256]["released"] and now < peer["expires_at"] and sha256 in peer["artifacts"]
    ]
    return {"status": 200, "peers": peers}


def check_grant(state: dict[str, Any], operation: dict[str, Any]) -> dict[str, Any]:
    """Run on the peer, which knows only its own secret, its artifacts, and its clock."""
    expires_text, _, _ = operation["grant"].partition(".")
    expected = make_grant(operation["peer_secret"], operation["sha256"], int(expires_text))
    if not hmac.compare_digest(expected, operation["grant"]):
        return {"status": 401}
    if operation["now"] >= int(expires_text) + CLOCK_TOLERANCE:
        return {"status": 401}
    return {"status": 200 if operation["sha256"] in operation["offered"] else 404}


def evaluate(state: dict[str, Any], operation: dict[str, Any]) -> dict[str, Any]:
    return {"register": register, "list": list_peers, "check_grant": check_grant}[operation["action"]](state, operation)
