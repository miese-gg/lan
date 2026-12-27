"""Test model for key rotation, key history, and the client's author-key decision."""

from __future__ import annotations

import hashlib
from typing import Any

from embit import ec

DOMAIN = b"miese.gg/key-rotation/v1"


def rotation_digest(user_id: str, old_pubkey: str, new_pubkey: str) -> bytes:
    return hashlib.sha256(
        DOMAIN + b"\x00" + bytes.fromhex(old_pubkey) + bytes.fromhex(new_pubkey) + user_id.encode("ascii")
    ).digest()


def signature_valid(pubkey: str, signature: str, digest: bytes) -> bool:
    try:
        return ec.PublicKey.from_xonly(bytes.fromhex(pubkey)).schnorr_verify(ec.SchnorrSig(bytes.fromhex(signature)), digest)
    except (ValueError, TypeError, ec.ECError):
        return False


def proof_valid(user_id: str, old_pubkey: str, new_pubkey: str, proof: dict[str, str]) -> bool:
    digest = rotation_digest(user_id, old_pubkey, new_pubkey)
    return signature_valid(old_pubkey, proof["old_key_sig"], digest) and signature_valid(new_pubkey, proof["new_key_sig"], digest)


def active_user(state: dict[str, Any], pubkey: str) -> str | None:
    for user_id, account in state["accounts"].items():
        if account["keys"][-1]["pubkey"] == pubkey and account["keys"][-1]["revoked_at"] is None:
            return user_id
    return None


def rejection(status: int, error: str) -> dict[str, Any]:
    return {"status": status, "error": error}


def replace_key(account: dict[str, Any], pubkey: str, backup: str, origin: str, proof: dict[str, str] | None, now: int) -> None:
    account["keys"][-1]["revoked_at"] = now
    account["keys"].append({"pubkey": pubkey, "activated_at": now, "revoked_at": None, "origin": origin, "rotation": proof})
    account["backup"] = backup
    account["open_browser_access"] = []


def prevalidate(state: dict[str, Any], operation: dict[str, Any]) -> dict[str, Any]:
    """Everything before the transaction. Returns a context or a rejection."""
    user_id = active_user(state, operation["auth_pubkey"])
    if user_id is None:
        return rejection(401, "authentication_required")
    request = operation["request"]
    if not proof_valid(user_id, operation["auth_pubkey"], request["new_pubkey"], request):
        return rejection(422, "key_rotation_proof_invalid")
    return {"user_id": user_id}


def commit(state: dict[str, Any], operation: dict[str, Any], context: dict[str, Any]) -> dict[str, Any]:
    request = operation["request"]
    account = state["accounts"][context["user_id"]]
    used = {key["pubkey"] for item in state["accounts"].values() for key in item["keys"]}
    if account["keys"][-1]["pubkey"] != operation["auth_pubkey"] or request["new_pubkey"] in used:
        return rejection(409, "key_rotation_conflict")
    if not operation["commit_ok"]:
        return rejection(503, "key_rotation_unavailable")
    proof = {"old_key_sig": request["old_key_sig"], "new_key_sig": request["new_key_sig"]}
    replace_key(account, request["new_pubkey"], request["ncryptsec"], "rotation", proof, operation["now"])
    state["audit"].append({"action": "key_rotate", "user_id": context["user_id"]})
    return {"status": 200, "user_id": context["user_id"], "active_pubkey": request["new_pubkey"]}


def recover(state: dict[str, Any], operation: dict[str, Any]) -> dict[str, Any]:
    """Only the history effect of lost-key replacement; its own rules are in recovery_state.py."""
    replace_key(state["accounts"][operation["user_id"]], operation["pubkey"], operation["ncryptsec"], "recovery", None, operation["now"])
    return {"status": 200}


def history(state: dict[str, Any], operation: dict[str, Any]) -> dict[str, Any]:
    if active_user(state, operation["auth_pubkey"]) is None:
        return rejection(401, "authentication_required")
    account = state["accounts"].get(operation["user_id"])
    if account is None:
        return rejection(404, "user_not_found")
    return {"status": 200, "user_id": operation["user_id"], "keys": account["keys"]}


def evaluate(state: dict[str, Any], operation: dict[str, Any]) -> dict[str, Any]:
    if operation["action"] == "rotate":
        context = prevalidate(state, operation)
        return commit(state, operation, context) if "user_id" in context else context
    return {"recover": recover, "history": history}[operation["action"]](state, operation)


def author_key_decision(user_id: str, remembered: str | None, keys: list[dict[str, Any]], signer: str) -> str:
    """Return accept or confirm, as a client must decide before installing a release."""
    pubkeys = [key["pubkey"] for key in keys]
    if signer not in pubkeys:
        return "confirm"
    if remembered is None:
        return "accept"
    if remembered not in pubkeys:
        return "confirm"
    for index in range(pubkeys.index(remembered) + 1, len(keys)):
        entry = keys[index]
        if entry["origin"] != "rotation" or not proof_valid(user_id, pubkeys[index - 1], entry["pubkey"], entry["rotation"]):
            return "confirm"
    return "accept"
