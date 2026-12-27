"""Registration rules that JSON Schema patterns cannot express portably."""

from __future__ import annotations

import unicodedata

from embit import bech32

# Characters of other categories that are drawn as nothing or as a blank.
BLANK = (
    {0x034F, 0x115F, 0x1160, 0x17B4, 0x17B5, 0x180B, 0x180C, 0x180D, 0x180F, 0x2065, 0x2800, 0x3164, 0xFFA0}
    | set(range(0xFE00, 0xFE10))
    | set(range(0xFFF0, 0xFFF9))
    | set(range(0xE0000, 0xE1000))
)
FORBIDDEN_CATEGORIES = {"Cc", "Cf", "Cs", "Co", "Zs", "Zl", "Zp"}


def nickname_valid(name: str) -> bool:
    return 1 <= len(name) <= 32 and not any(
        character in "@/\\" or ord(character) in BLANK or unicodedata.category(character) in FORBIDDEN_CATEGORIES
        for character in name
    )


def encode_backup(payload: bytes, prefix: str = "ncryptsec") -> str:
    return bech32.bech32_encode(bech32.Encoding.BECH32, prefix, bech32.convertbits(payload, 8, 5))


def decode_backup(text: str) -> bytes | None:
    """Decode without the 90-character limit, which NIP-49 does not apply."""
    prefix, _, encoded = text.rpartition("1")
    if text != text.lower() or prefix != "ncryptsec" or len(encoded) < 6 or any(c not in bech32.CHARSET for c in encoded):
        return None
    words = [bech32.CHARSET.find(character) for character in encoded]
    if bech32.bech32_verify_checksum(prefix, words) != bech32.Encoding.BECH32:
        return None
    payload = bech32.convertbits(words[:-6], 5, 8, False)
    return None if payload is None else bytes(payload)


def backup_valid(text: str) -> bool:
    payload = decode_backup(text)
    return payload is not None and len(payload) == 91 and payload[0] == 2 and 16 <= payload[1] <= 22 and payload[42] <= 2
