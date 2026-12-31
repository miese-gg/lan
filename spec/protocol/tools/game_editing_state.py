"""Test model for editing games and checking pictures."""

from __future__ import annotations

import hashlib
import struct
import zlib
from typing import Any

MAX_SCREENSHOTS = 6
MAX_BYTES, MAX_WIDTH, MAX_HEIGHT = 2097152, 1920, 1080


def png_size(data: bytes) -> tuple[int, int] | None:
    """Return the size of a complete PNG with valid checksums."""
    if not data.startswith(b"\x89PNG\r\n\x1a\n"):
        return None
    at, size, pixels = 8, None, b""
    while at + 12 <= len(data):
        length, kind = struct.unpack(">I4s", data[at : at + 8])
        body, checksum = data[at + 8 : at + 8 + length], data[at + 8 + length : at + 12 + length]
        if len(checksum) != 4 or struct.unpack(">I", checksum)[0] != zlib.crc32(kind + body):
            return None
        if kind == b"IHDR":
            size = struct.unpack(">II", body[:8])
        elif kind == b"IDAT":
            pixels += body
        elif kind == b"IEND":
            try:
                return size if size and zlib.decompress(pixels) else None
            except zlib.error:
                return None
        at += 12 + length
    return None


def jpeg_size(data: bytes) -> tuple[int, int] | None:
    """Return the size of a JPEG that has a frame, a scan, and an end."""
    if not data.startswith(b"\xff\xd8\xff") or not data.endswith(b"\xff\xd9"):
        return None
    at, size = 2, None
    while at + 4 <= len(data) and data[at] == 0xFF:
        marker, length = data[at + 1], struct.unpack(">H", data[at + 2 : at + 4])[0]
        if marker in {0xC0, 0xC1, 0xC2}:
            height, width = struct.unpack(">HH", data[at + 5 : at + 9])
            size = (width, height)
        if marker == 0xDA:
            return size
        at += 2 + length
    return None


def picture_problem(data: bytes, mime: str) -> tuple[int, str] | None:
    if len(data) > MAX_BYTES:
        return 413, "picture_too_large"
    size = {"image/png": png_size, "image/jpeg": jpeg_size}.get(mime, lambda _: None)(data)
    if size is None or not (1 <= size[0] <= MAX_WIDTH and 1 <= size[1] <= MAX_HEIGHT):
        return 422, "picture_invalid"
    return None


def rejection(status: int, error: str) -> dict[str, Any]:
    return {"status": status, "error": error}


def evaluate(state: dict[str, Any], operation: dict[str, Any], pictures: dict[str, dict[str, str]]) -> dict[str, Any]:
    action = operation["action"]
    if action == "get_picture":
        used = {digest for game in state["games"].values() for digest in (game["picture"], *game["screenshots"])}
        return {"status": 200} if operation["sha256"] in used else rejection(404, "picture_not_found")
    game = state["games"].get(operation["game_id"])
    if game is None:
        return rejection(404, "game_not_found")
    if operation["user_id"] != game["owner"] and state["roles"][operation["user_id"]] != "admin":
        return rejection(403, "game_ownership_rejected")

    if action == "edit":
        request = operation["request"]
        changes = {"title": request["title"], "description_md": request["description_md"], "tags": sorted(request["tags"])}
        if "players" in request:
            changes["players"] = request["players"]
        event: dict[str, Any] = {"action": "game_edit"}
    elif action in {"set_picture", "add_screenshot"}:
        source = pictures[operation["picture"]]
        data = bytes.fromhex(source["hex"])
        problem = picture_problem(data, source["mime"])
        if problem:
            return rejection(*problem)
        digest = hashlib.sha256(data).hexdigest()
        if action == "set_picture":
            changes = {"picture": digest}
            event = {"action": "picture_set", "sha256": digest}
        else:
            known = game["screenshots"]
            if digest not in known and len(known) == MAX_SCREENSHOTS:
                return rejection(409, "screenshots_full")
            changes = {"screenshots": known if digest in known else [*known, digest]}
            event = {"action": "screenshot_add", "sha256": digest}
    elif action == "remove_screenshot":
        changes = {"screenshots": [digest for digest in game["screenshots"] if digest != operation["sha256"]]}
        event = {"action": "screenshot_remove", "sha256": operation["sha256"]}
    else:
        assert action == "remove_picture"
        changes = {"picture": None}
        event = {"action": "picture_remove"}
    if any(game[name] != value for name, value in changes.items()):
        if not operation["commit_ok"]:
            return rejection(503, "game_unavailable")
        game.update(changes)
        state["audit"].append({**event, "actor": operation["user_id"], "game_id": operation["game_id"]})
    return {"status": 200, "game": {name: game[name] for name in ("title", "description_md", "tags", "picture", "screenshots", "players")}}
