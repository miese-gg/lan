#!/usr/bin/env python3
"""Generate live-message vectors."""

from __future__ import annotations

import json
from pathlib import Path
from typing import Any

ROOT = Path(__file__).resolve().parents[1]
OUTPUT = ROOT / "test-vectors" / "live-messages-v1.json"
ORIGIN, HTTP_URL = "http://lanbox.local:8080", "http://lanbox.local:8080/ws/v1"
FLO, ANNI = "user_flo_1234", "user_anni_1234"
DESKTOP, PHONE, ADMIN = "flo-desktop", "flo-phone", "anni-panel"


def desktop(name: str = DESKTOP, key: str = "key-flo-1", url: str = HTTP_URL, valid: bool = True, cookie: str | None = None, upgrade: bool = True) -> dict[str, Any]:
    return {"action": "connect", "id": name, "now": 1000, "is_upgrade": upgrade, "nip98": {"key": key, "url": url, "valid": valid}, "cookie": cookie, "origin": None}


def browser(name: str = PHONE, cookie: str | None = "session-flo", origin: str | None = ORIGIN, now: int = 1000) -> dict[str, Any]:
    return {"action": "connect", "id": name, "now": now, "is_upgrade": True, "nip98": None, "cookie": cookie, "origin": origin}


def change(kind: str = "release_publish", game_id: str = "quake-iii", committed: bool = True, changed: bool = True) -> dict[str, Any]:
    return {"action": "change", "change": kind, "game_id": game_id, "committed": committed, "changed": changed}


def message(game_id: str = "quake-iii") -> dict[str, Any]:
    return {"type": "game_changed", "game_id": game_id}


def end(messages: list[dict[str, Any]] | None = None, closed: int | None = None) -> dict[str, Any]:
    return {"messages": messages or [], "closed": closed}


def case(name: str, operations: list[Any], statuses: list[Any], **final: Any) -> dict[str, Any]:
    """`statuses` lists one result per connect operation."""
    return {"name": name, "operations": operations, "expected": statuses, "final": {key.replace("_", "-"): value for key, value in final.items()}}


def main() -> None:
    opened = {"status": 101}
    unauthenticated = {"status": 401, "error": "authentication_required"}
    wrong_origin = {"status": 403, "error": "browser_request_rejected"}
    kinds = ["game_create", "game_edit", "picture_set", "picture_remove", "release_publish", "release_yank", "release_unyank", "game_yank", "game_unyank", "version_choose"]
    new_key = {"action": "replace_key", "user_id": FLO, "new_key": "key-flo-2"}
    cases = [
        case("everyone-gets-game-changes", [desktop(), browser(), browser(ADMIN, "session-anni"), change()], [opened] * 3, flo_desktop=end([message()]), flo_phone=end([message()]), anni_panel=end([message()])),
        case("every-kind-of-change", [desktop(), *(change(kind) for kind in kinds)], [opened], flo_desktop=end([message()] * len(kinds))),
        case("client-updates-are-announced", [desktop(), change(game_id="@miese-client")], [opened], flo_desktop=end([message("@miese-client")])),
        case("only-changes-after-connecting", [change(), desktop(), change(game_id="uber-racer")], [opened], flo_desktop=end([message("uber-racer")])),
        case("failed-commit-sends-nothing", [desktop(), change(committed=False)], [opened], flo_desktop=end()),
        case("unchanged-state-sends-nothing", [desktop(), change("release_yank", changed=False)], [opened], flo_desktop=end()),
        case("nip98-with-websocket-url", [desktop(url="ws://lanbox.local:8080/ws/v1")], [unauthenticated]),
        case("nip98-invalid", [desktop(valid=False)], [unauthenticated]),
        case("nip98-unknown-key", [desktop(key="key-unknown")], [unauthenticated]),
        case("invalid-nip98-does-not-fall-back-to-cookie", [desktop(valid=False, cookie="session-flo")], [unauthenticated]),
        case("browser-without-session", [browser(cookie=None)], [unauthenticated]),
        case("browser-with-expired-session", [browser(now=2000)], [unauthenticated]),
        case("browser-with-wrong-origin", [browser(origin="http://evil.example")], [wrong_origin]),
        case("browser-without-origin", [browser(origin=None)], [wrong_origin]),
        case("not-an-upgrade", [desktop(upgrade=False)], [{"status": 400, "error": "invalid_request"}]),
        case("sixth-connection-refused", [desktop(f"flo-{number}") for number in range(1, 7)], [opened] * 5 + [{"status": 429, "error": "rate_limited"}], **{f"flo_{number}": end() for number in range(1, 6)}),
        case("key-replacement-closes-all-of-that-user", [desktop(), browser(), browser(ADMIN, "session-anni"), new_key, change()], [opened] * 3, flo_desktop=end(closed=4401), flo_phone=end(closed=4401), anni_panel=end([message()])),
        case("reconnect-needs-new-key", [desktop(), new_key, desktop("flo-old"), desktop("flo-new", key="key-flo-2")], [opened, unauthenticated, opened], flo_desktop=end(closed=4401), flo_new=end()),
        case("logout-closes-only-that-session", [desktop(), browser(), {"action": "logout", "cookie": "session-flo"}], [opened] * 2, flo_desktop=end(), flo_phone=end(closed=4401)),
        case("session-open-just-before-expiry", [browser(), {"action": "time", "now": 1999}], [opened], flo_phone=end()),
        case("session-expiry-closes-connection", [desktop(), browser(), {"action": "time", "now": 2000}], [opened] * 2, flo_desktop=end(), flo_phone=end(closed=4401)),
        case("client-message-closes-connection", [desktop(), browser(), {"action": "client_message", "id": DESKTOP}, change()], [opened] * 2, flo_desktop=end(closed=1008), flo_phone=end([message()])),
        case("hub-stop-closes-everything", [desktop(), browser(), {"action": "stop_hub"}], [opened] * 2, flo_desktop=end(closed=1001), flo_phone=end(closed=1001)),
    ]
    messages = [
        ("valid-game", True, message()),
        ("valid-client-game", True, message("@miese-client")),
        ("valid-unknown-type", True, {"type": "chat_message", "room": "general"}),
        ("valid-unknown-field", True, {**message(), "extra": 1}),
        ("invalid-missing-type", False, {"game_id": "quake-iii"}),
        ("invalid-missing-game", False, {"type": "game_changed"}),
        ("invalid-game-id", False, message("Quake III")),
    ]

    def reaction(name: str, value: dict[str, Any], fetch: str | None) -> dict[str, Any]:
        return {"name": name, "message": value, "installed": ["quake-iii"], "visible": ["uber-racer"], "fetch": fetch}

    output = {
        "vector_version": 1,
        "description": "Live connections, messages, closing, and client reactions. Keys and sessions are symbolic; NIP-98 itself is tested separately.",
        "messages": [{"name": name, "valid": valid, "message": value} for name, valid, value in messages],
        "fixtures": {
            "origin": ORIGIN,
            "http_url": HTTP_URL,
            "keys": {"key-flo-1": FLO, "key-anni-1": ANNI},
            "sessions": {"session-flo": {"user_id": FLO, "expires_at": 2000}, "session-anni": {"user_id": ANNI, "expires_at": 3000}},
            "connections": {},
        },
        "cases": cases,
        "client_reactions": [
            reaction("installed-game", message(), "quake-iii"),
            reaction("visible-game", message("uber-racer"), "uber-racer"),
            reaction("other-game", message("other-game"), None),
            reaction("unknown-type", {"type": "chat_message", "game_id": "quake-iii"}, None),
        ],
        "reconnect_waits": [{"failures": failures, "seconds": seconds} for failures, seconds in enumerate([1, 2, 4, 8, 16, 32, 60, 60])],
    }
    OUTPUT.write_text(json.dumps(output, indent=2) + "\n", encoding="utf-8")
    print(f"wrote {OUTPUT.relative_to(ROOT)} with {len(messages)} messages and {len(cases)} cases")


if __name__ == "__main__":
    main()
