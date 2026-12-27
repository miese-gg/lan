#!/usr/bin/env python3
"""Generate vectors for editing games and for pictures."""

from __future__ import annotations

import base64
import hashlib
import json
import struct
import zlib
from pathlib import Path
from typing import Any

ROOT = Path(__file__).resolve().parents[1]
OUTPUT = ROOT / "test-vectors" / "game-editing-v1.json"
OWNER, MEMBER, ADMIN = "user_flo_1234", "user_ben_1234", "user_anni_1234"
# A 16 by 9 gradient.
JPEG = base64.b64decode(
    "/9j/4AAQSkZJRgABAQAAAQABAAD/2wBDAA0JCgsKCA0LCgsODg0PEyAVExISEyccHhcgLikxMC4pLSwzOko+MzZGNywtQFdBRkxOUlNSMj5aYVpQYEpRUk//2wBDAQ4ODhMREyYVFSZPNS01T09PT09PT09PT09PT09PT09PT09PT09PT09PT09PT09PT09PT09PT09PT09PT09PT0//wAARCAAJABADASIAAhEBAxEB/8QAFgABAQEAAAAAAAAAAAAAAAAAAAQG/8QAFxABAAMAAAAAAAAAAAAAAAAAABZiof/EABUBAQEAAAAAAAAAAAAAAAAAAAME/8QAGREAAQUAAAAAAAAAAAAAAAAAAAMEFBVR/9oADAMBAAIRAxEAPwCCSX0kl9YgV0TbBZih/9k="
)


def png(width: int, height: int, pixels: bytes | None = None) -> bytes:
    def chunk(kind: bytes, body: bytes) -> bytes:
        return struct.pack(">I", len(body)) + kind + body + struct.pack(">I", zlib.crc32(kind + body))

    # One bit per pixel keeps even large images tiny.
    rows = (b"\x00" + b"\xaa" * ((width + 7) // 8)) * height if pixels is None else pixels
    header = struct.pack(">IIBBBBB", width, height, 1, 0, 0, 0, 0)
    return b"\x89PNG\r\n\x1a\n" + chunk(b"IHDR", header) + chunk(b"IDAT", zlib.compress(rows, 9)) + chunk(b"IEND", b"")


def sha(data: bytes) -> str:
    return hashlib.sha256(data).hexdigest()


def main() -> None:
    small = png(16, 9)
    damaged = bytearray(small)
    damaged[-20] ^= 1
    pictures = {
        "png": ("image/png", small, True),
        "jpeg": ("image/jpeg", JPEG, True),
        "largest": ("image/png", png(1920, 1080), True),
        "too-wide": ("image/png", png(1921, 9), False),
        "too-high": ("image/png", png(16, 1081), False),
        "png-called-jpeg": ("image/jpeg", small, False),
        "jpeg-called-png": ("image/png", JPEG, False),
        "cut-off-png": ("image/png", small[:-12], False),
        "cut-off-jpeg": ("image/jpeg", JPEG[:200], False),
        "damaged-png": ("image/png", bytes(damaged), False),
        "svg": ("image/svg+xml", b'<svg xmlns="http://www.w3.org/2000/svg"/>', False),
        "svg-called-png": ("image/png", b'<svg xmlns="http://www.w3.org/2000/svg"/>', False),
        "empty": ("image/png", b"", False),
    }

    def op(action: str, user: str = OWNER, game_id: str = "quake-iii", commit_ok: bool = True, **values: Any) -> dict[str, Any]:
        return {"action": action, "user_id": user, "game_id": game_id, "commit_ok": commit_ok, **values}

    def edit(user: str = OWNER, title: str = "Quake", **options: Any) -> dict[str, Any]:
        return op("edit", user, request={"title": title, "description_md": "**New**", "tags": ["shooter", "arena"]}, **options)

    def picture(name: str, user: str = OWNER, **options: Any) -> dict[str, Any]:
        return op("set_picture", user, picture=name, **options)

    def load(data: bytes) -> dict[str, Any]:
        return {"action": "get_picture", "sha256": sha(data)}

    def shown(edited: str | None = None, image: bytes | None = None) -> dict[str, Any]:
        text = ("Quake III", "Clan maps.", ["arena"]) if edited is None else (edited, "**New**", ["arena", "shooter"])
        return {"status": 200, "game": {"title": text[0], "description_md": text[1], "tags": text[2], "picture": image and sha(image)}}

    def no(status: int, error: str) -> dict[str, Any]:
        return {"status": status, "error": error}

    def event(action: str, actor: str = OWNER, game_id: str = "quake-iii", **details: Any) -> dict[str, Any]:
        return {"action": action, **details, "actor": actor, "game_id": game_id}

    def case(name: str, operations: list[Any], expected: list[Any], audit: list[Any] | None = None) -> dict[str, Any]:
        return {"name": name, "operations": operations, "expected": expected, "audit": audit or []}

    denied, missing = no(403, "game_ownership_rejected"), no(404, "picture_not_found")
    set_png, set_jpeg = event("picture_set", sha256=sha(small)), event("picture_set", sha256=sha(JPEG))
    other = {"game_id": "other-game", "user": MEMBER}
    other_set = event("picture_set", MEMBER, "other-game", sha256=sha(small))
    other_shown = {"status": 200, "game": {"title": "Other", "description_md": "", "tags": [], "picture": sha(small)}}
    cases = [
        case("owner-edits", [edit()], [shown("Quake")], [event("game_edit")]),
        case("admin-edits", [edit(ADMIN)], [shown("Quake")], [event("game_edit", ADMIN)]),
        case("other-member-cannot-edit", [edit(MEMBER), picture("png", MEMBER), op("remove_picture", MEMBER)], [denied] * 3),
        case("same-values-are-no-change", [edit(), edit()], [shown("Quake")] * 2, [event("game_edit")]),
        case("last-edit-wins", [edit(title="One"), edit(ADMIN, "Two")], [shown("One"), shown("Two")], [event("game_edit"), event("game_edit", ADMIN)]),
        case("withdrawn-game-can-be-edited", [edit(game_id="withdrawn-game")], [shown("Quake")], [event("game_edit", game_id="withdrawn-game")]),
        case("unknown-game", [edit(game_id="missing"), picture("png", game_id="missing")], [no(404, "game_not_found")] * 2),
        case("failed-edit-changes-nothing", [edit(commit_ok=False), edit()], [no(503, "game_unavailable"), shown("Quake")], [event("game_edit")]),
        case("picture-is-set-and-loaded", [load(small), picture("png"), load(small)], [missing, shown(image=small), {"status": 200}], [set_png]),
        case("same-picture-is-no-change", [picture("png"), picture("png")], [shown(image=small)] * 2, [set_png]),
        case(
            "replaced-picture-is-deleted",
            [picture("png"), picture("jpeg"), load(small), load(JPEG)],
            [shown(image=small), shown(image=JPEG), missing, {"status": 200}],
            [set_png, set_jpeg],
        ),
        case(
            "picture-is-removed-once",
            [picture("png"), op("remove_picture", ADMIN), op("remove_picture"), load(small)],
            [shown(image=small), shown(), shown(), missing],
            [set_png, event("picture_remove", ADMIN)],
        ),
        case(
            "shared-picture-stays-for-the-other-game",
            [picture("png"), picture("png", **other), op("remove_picture"), load(small)],
            [shown(image=small), other_shown, shown(), {"status": 200}],
            [set_png, other_set, event("picture_remove")],
        ),
        case("bad-picture-keeps-the-old-one", [picture("png"), picture("svg"), load(small)], [shown(image=small), no(422, "picture_invalid"), {"status": 200}], [set_png]),
        case("editing-keeps-the-picture", [picture("png"), edit()], [shown(image=small), shown("Quake", small)], [set_png, event("game_edit")]),
    ]

    valid = {"title": "Quake III", "description_md": "", "tags": ["arena"]}
    requests = [
        ("valid-edit", True, valid),
        ("valid-without-tags", True, {**valid, "tags": []}),
        ("invalid-missing-tags", False, {"title": "Quake III", "description_md": ""}),
        ("invalid-game-id", False, {**valid, "game_id": "other"}),
        ("invalid-owner", False, {**valid, "owner": MEMBER}),
        ("invalid-empty-title", False, {**valid, "title": ""}),
        ("invalid-tag", False, {**valid, "tags": ["Not Valid"]}),
        ("invalid-duplicate-tag", False, {**valid, "tags": ["a", "a"]}),
    ]

    def game(owner: str, title: str = "Quake III", description: str = "Clan maps.", tags: tuple[str, ...] = ("arena",)) -> dict[str, Any]:
        return {"owner": owner, "title": title, "description_md": description, "tags": list(tags), "picture": None}

    output = {
        "vector_version": 1,
        "description": "Editing games, pictures with real image files, rights, and exact audit events.",
        "requests": [{"name": name, "valid": ok, "request": value} for name, ok, value in requests],
        "pictures": {name: {"mime": mime, "valid": ok, "hex": data.hex()} for name, (mime, data, ok) in pictures.items()},
        "fixtures": {
            "roles": {OWNER: "member", MEMBER: "member", ADMIN: "admin"},
            "games": {"quake-iii": game(OWNER), "withdrawn-game": game(OWNER), "other-game": game(MEMBER, "Other", "", ())},
            "audit": [],
        },
        "cases": cases,
    }
    OUTPUT.write_text(json.dumps(output, indent=2) + "\n", encoding="utf-8")
    print(f"wrote {OUTPUT.relative_to(ROOT)} with {len(requests)} requests, {len(pictures)} pictures, and {len(cases)} cases")


if __name__ == "__main__":
    main()
