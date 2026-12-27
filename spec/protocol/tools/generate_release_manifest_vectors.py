#!/usr/bin/env python3
"""Generate deterministic release-manifest signing vectors.

The secret keys are synthetic vector material, never production keys. Consumers verify the
published signatures; they do not need to reproduce signatures with the same library.
"""

from __future__ import annotations

import copy
import hashlib
import json
from pathlib import Path
from typing import Any

import rfc8785
from embit import ec

ROOT = Path(__file__).resolve().parents[1]
OUTPUT = ROOT / "test-vectors" / "release-manifest-signing-v1.json"
DOMAIN = b"miese.gg/release-manifest/v1"
SECRET = bytes.fromhex("11" * 32)
OTHER_SECRET = bytes.fromhex("22" * 32)


def canonical(manifest: dict[str, Any]) -> bytes:
    return rfc8785.dumps(manifest)


def digest(canonical_bytes: bytes, domain: bytes = DOMAIN) -> bytes:
    return hashlib.sha256(domain + b"\x00" + canonical_bytes).digest()


def public_key(secret: bytes) -> str:
    return ec.PrivateKey(secret).get_public_key().xonly().hex()


def sign(secret: bytes, message: bytes) -> str:
    return ec.PrivateKey(secret).schnorr_sign(message).serialize().hex()


def make_case(
    name: str,
    manifest: dict[str, Any],
    *,
    signature_hex: str,
    valid: bool,
    expected_error: str | None,
    submitted_json: str | None = None,
    verification_pubkey_hex: str | None = None,
    signing_secret: bytes = SECRET,
) -> dict[str, Any]:
    canonical_bytes = canonical(manifest)
    return {
        "name": name,
        "valid": valid,
        "expected_error": expected_error,
        "secret_key_hex": signing_secret.hex(),
        "public_key_hex": verification_pubkey_hex or public_key(SECRET),
        "manifest": manifest,
        "submitted_json": submitted_json
        if submitted_json is not None
        else canonical_bytes.decode("utf-8"),
        "canonical_json": canonical_bytes.decode("utf-8"),
        "digest_hex": digest(canonical_bytes).hex(),
        "signature_hex": signature_hex,
    }


def flip_last_nibble(signature_hex: str) -> str:
    return signature_hex[:-1] + ("0" if signature_hex[-1] != "0" else "1")


def main() -> None:
    basic = {
        "manifest_version": 1,
        "game_id": "quake-iii",
        "version": "lan-2026.3",
        "version_seq": 1,
        "created_at": "2026-12-22T18:00:00Z",
        "signer_pubkey": public_key(SECRET),
        "changelog_md": "initial LAN release",
        "artifacts": [
            {
                "os": "linux",
                "arch": "x86_64",
                "filename": "quake3",
                "format": "raw",
                "size": 1000,
                "sha256": "aa" * 32,
                "piece_sha256": ["aa" * 32],
                "launch": {"path": "quake3", "args": [], "working_dir": "."},
                "files": [
                    {
                        "path": "quake3",
                        "size": 1000,
                        "sha256": "aa" * 32,
                        "executable": True,
                    }
                ],
            }
        ],
    }
    unicode_manifest = {
        "manifest_version": 1,
        "game_id": "miese-unicode",
        "version": "1.0.0-rc.1",
        "version_seq": 42,
        "created_at": "2026-12-22T19:30:00.123Z",
        "signer_pubkey": public_key(SECRET),
        "changelog_md": "Fix café 😀\nUse \"quotes\" and \\ correctly.",
        "artifacts": [
            {
                "os": "macos",
                "arch": "aarch64",
                "filename": "grüße.zip",
                "format": "zip",
                "size": 2048,
                "sha256": "cc" * 32,
                "piece_sha256": ["cc" * 32],
                "launch": {
                    "path": "Miese Pack.app/Contents/MacOS/miese-client",
                    "args": ["--name", "Grüße 😀"],
                    "working_dir": ".",
                },
                "files": [
                    {
                        "path": "Miese Pack.app/Contents/MacOS/miese-client",
                        "size": 1024,
                        "sha256": "dd" * 32,
                        "executable": True,
                    },
                    {
                        "path": "content/Grüße.txt",
                        "size": 1024,
                        "sha256": "ee" * 32,
                        "executable": False,
                    },
                ],
            }
        ],
    }

    basic_canonical = canonical(basic)
    basic_digest = digest(basic_canonical)
    basic_signature = sign(SECRET, basic_digest)
    unicode_canonical = canonical(unicode_manifest)
    unicode_signature = sign(SECRET, digest(unicode_canonical))

    tampered = copy.deepcopy(basic)
    tampered["changelog_md"] = "attacker-controlled changelog"

    duplicate_json = basic_canonical.decode("utf-8").replace(
        '"version_seq":1', '"version_seq":1,"version_seq":2'
    )
    assert duplicate_json != basic_canonical.decode("utf-8")

    cases = [
        make_case(
            "valid-basic",
            basic,
            signature_hex=basic_signature,
            valid=True,
            expected_error=None,
        ),
        make_case(
            "valid-unicode-and-fractional-time",
            unicode_manifest,
            signature_hex=unicode_signature,
            valid=True,
            expected_error=None,
        ),
        make_case(
            "invalid-noncanonical-whitespace",
            basic,
            signature_hex=basic_signature,
            valid=False,
            expected_error="noncanonical_json",
            submitted_json=json.dumps(basic, ensure_ascii=False, indent=2),
        ),
        make_case(
            "invalid-duplicate-object-key",
            basic,
            signature_hex=basic_signature,
            valid=False,
            expected_error="duplicate_key",
            submitted_json=duplicate_json,
        ),
        make_case(
            "invalid-tampered-manifest",
            tampered,
            signature_hex=basic_signature,
            valid=False,
            expected_error="signature_mismatch",
        ),
        make_case(
            "invalid-wrong-domain-signature",
            basic,
            signature_hex=sign(
                SECRET, digest(basic_canonical, b"miese.gg/release-manifest/v0")
            ),
            valid=False,
            expected_error="signature_mismatch",
        ),
        make_case(
            "invalid-wrong-signing-key",
            basic,
            signature_hex=sign(OTHER_SECRET, basic_digest),
            valid=False,
            expected_error="signature_mismatch",
            signing_secret=OTHER_SECRET,
        ),
        make_case(
            "invalid-tampered-signature",
            basic,
            signature_hex=flip_last_nibble(basic_signature),
            valid=False,
            expected_error="signature_mismatch",
        ),
        make_case(
            "invalid-uppercase-signature-encoding",
            basic,
            signature_hex=basic_signature.upper(),
            valid=False,
            expected_error="invalid_signature_encoding",
        ),
        make_case(
            "invalid-uppercase-public-key-encoding",
            basic,
            signature_hex=basic_signature,
            valid=False,
            expected_error="invalid_public_key_encoding",
            verification_pubkey_hex=public_key(SECRET).upper(),
        ),
    ]

    document = {
        "vector_version": 1,
        "profile": DOMAIN.decode("ascii"),
        "domain_separator_ascii": DOMAIN.decode("ascii"),
        "domain_separator_hex": DOMAIN.hex(),
        "canonicalization": "RFC 8785",
        "digest": "SHA-256(domain_separator || 0x00 || canonical_manifest_bytes)",
        "signature": "BIP-340 over the 32-byte digest; detached lowercase hex",
        "secret_key_warning": "All secret keys are synthetic test material only.",
        "cases": cases,
    }
    OUTPUT.parent.mkdir(parents=True, exist_ok=True)
    OUTPUT.write_text(
        json.dumps(document, ensure_ascii=False, indent=2) + "\n", encoding="utf-8"
    )
    print(f"wrote {OUTPUT.relative_to(ROOT)} with {len(cases)} cases")


if __name__ == "__main__":
    main()
