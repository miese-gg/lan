#!/usr/bin/env python3
"""Generate LAN-sharing request, registration, and grant vectors."""

from __future__ import annotations

import base64
import json
from pathlib import Path
from typing import Any

from lan_sharing_state import make_grant

ROOT = Path(__file__).resolve().parents[1]
OUTPUT = ROOT / "test-vectors" / "lan-sharing-v1.json"
NOW = 1800000000
GAME, OTHER_GAME, YANKED, UNKNOWN = "aa" * 32, "bb" * 32, "cc" * 32, "dd" * 32
FLO_SECRET, ANNI_SECRET, NEW_SECRET = (
    base64.urlsafe_b64encode(bytes([value]) * 32).decode().rstrip("=") for value in (1, 2, 3)
)


def request(**overrides: Any) -> dict[str, Any]:
    return {"address": "192.168.1.23", "port": 47800, "artifacts": [GAME], **overrides}


def register(user: str = "user_flo_1234", secret: str = FLO_SECRET, now: int = NOW, **overrides: Any) -> dict[str, Any]:
    return {"action": "register", "user_id": user, "device_id": "device_shared_id", "now": now, "new_secret": secret, "request": request(**overrides)}


def listing(now: int = NOW, sha256: str = GAME) -> dict[str, Any]:
    return {"action": "list", "sha256": sha256, "now": now}


def check(grant: str, now: int = NOW, sha256: str = GAME, secret: str = FLO_SECRET, offered: list[str] | None = None) -> dict[str, Any]:
    return {"action": "check_grant", "peer_secret": secret, "offered": offered or [GAME], "sha256": sha256, "grant": grant, "now": now}


def registered(secret: str = FLO_SECRET, now: int = NOW) -> dict[str, Any]:
    return {"status": 200, "peer_secret": secret, "expires_at": now + 300}


def entry(secret: str = FLO_SECRET, now: int = NOW, sha256: str = GAME, address: str = "192.168.1.23", port: int = 47800) -> dict[str, Any]:
    return {"address": address, "port": port, "grant": make_grant(secret, sha256, now + 600)}


def peers(*entries: dict[str, Any]) -> dict[str, Any]:
    return {"status": 200, "peers": list(entries)}


def case(name: str, operations: list[dict[str, Any]], outcomes: list[dict[str, Any]]) -> dict[str, Any]:
    return {"name": name, "operations": operations, "expected": outcomes}


def main() -> None:
    requests = [
        ("valid-class-c-address", True, request()),
        ("valid-class-a-address", True, request(address="10.0.0.5")),
        ("valid-class-b-address", True, request(address="172.31.255.1")),
        ("valid-stop-sharing", True, request(artifacts=[])),
        ("invalid-public-address", False, request(address="8.8.8.8")),
        ("invalid-loopback-address", False, request(address="127.0.0.1")),
        ("invalid-outside-class-b", False, request(address="172.32.0.1")),
        ("invalid-octet", False, request(address="192.168.1.256")),
        ("invalid-hostname", False, request(address="lanbox.local")),
        ("invalid-low-port", False, request(port=80)),
        ("invalid-high-port", False, request(port=65536)),
        ("invalid-artifact-hash", False, request(artifacts=["AA" * 32])),
        ("invalid-duplicate-artifact", False, request(artifacts=[GAME, GAME])),
        ("invalid-extra-field", False, {**request(), "path": "/home"}),
    ]
    anni = register("user_anni_1234", ANNI_SECRET, address="192.168.1.42")
    expires = NOW + 600
    grant = make_grant(FLO_SECRET, GAME, expires)
    cases = [
        case("register-and-list", [register(), listing()], [registered(), peers(entry())]),
        case("same-device-id-different-users", [register(), anni, listing()], [registered(), registered(ANNI_SECRET), peers(entry(), entry(ANNI_SECRET, address="192.168.1.42"))]),
        case("renewal-keeps-secret-and-replaces-details", [register(), register(secret=NEW_SECRET, now=NOW + 30, port=47801, artifacts=[OTHER_GAME]), listing(NOW + 30), listing(NOW + 30, OTHER_GAME)], [registered(), registered(now=NOW + 30), peers(), peers(entry(now=NOW + 30, sha256=OTHER_GAME, port=47801))]),
        case("registration-listed-just-before-expiry", [register(), listing(NOW + 299)], [registered(), peers(entry(now=NOW + 299))]),
        case("registration-hidden-at-expiry", [register(), listing(NOW + 300)], [registered(), peers()]),
        case("expired-registration-gets-new-secret", [register(), register(secret=NEW_SECRET, now=NOW + 300)], [registered(), registered(NEW_SECRET, NOW + 300)]),
        case("empty-list-stops-sharing", [register(), register(artifacts=[]), listing()], [registered(), registered(), peers()]),
        case("artifact-without-active-release-hidden", [register(artifacts=[YANKED]), listing(sha256=YANKED)], [registered(), peers()]),
        case("unknown-artifact", [register(artifacts=[UNKNOWN]), listing(sha256=UNKNOWN)], [registered(), {"status": 404, "error": "artifact_not_found"}]),
        case("grant-valid", [check(grant)], [{"status": 200}]),
        case("grant-valid-within-clock-tolerance", [check(grant, now=expires + 59)], [{"status": 200}]),
        case("grant-expired", [check(grant, now=expires + 60)], [{"status": 401}]),
        case("grant-for-other-artifact", [check(grant, sha256=OTHER_GAME, offered=[GAME, OTHER_GAME])], [{"status": 401}]),
        case("grant-for-other-peer", [check(grant, secret=ANNI_SECRET)], [{"status": 401}]),
        case("grant-with-extended-expiry", [check(f"{expires + 600}.{grant.partition('.')[2]}")], [{"status": 401}]),
        case("grant-with-wrong-mac", [check(f"{expires}.{'00' * 32}")], [{"status": 401}]),
        case("grant-for-artifact-no-longer-offered", [check(grant, offered=[OTHER_GAME])], [{"status": 404}]),
    ]
    output = {
        "vector_version": 1,
        "description": "LAN-sharing requests, registrations, peer lists, and grants with real HMACs. All secrets are synthetic.",
        "requests": [{"name": name, "valid": valid, "request": value} for name, valid, value in requests],
        "fixtures": {
            "artifacts": {GAME: {"released": True}, OTHER_GAME: {"released": True}, YANKED: {"released": False}},
            "peers": {},
        },
        "cases": cases,
    }
    OUTPUT.write_text(json.dumps(output, indent=2) + "\n", encoding="utf-8")
    print(f"wrote {OUTPUT.relative_to(ROOT)} with {len(requests)} requests and {len(cases)} cases")


if __name__ == "__main__":
    main()
