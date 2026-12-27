"""Test tooling for release-manifest v1 cross-field semantic rules.

Callers must run JSON Schema validation first. The function returns distinct failure labels in
rule-discovery order; it does not raise for ordinary invalid manifests.
"""

from __future__ import annotations

import unicodedata
from typing import Any

PIECE_SIZE = 4194304
FORBIDDEN_CHARACTERS = '<>:"|?*'
RESERVED_NAMES = {"CON", "PRN", "AUX", "NUL", "CONIN$", "CONOUT$"} | {
    device + digit for device in ("COM", "LPT") for digit in "123456789¹²³"
}


def portable_path_key(path: str) -> str:
    """Return the collision-detection key without changing the install path."""
    return "/".join(
        unicodedata.normalize("NFC", segment).casefold()
        for segment in path.split("/")
    )


def is_portable_path(path: str) -> bool:
    """Return whether every segment is a usable file name on all supported systems."""
    for segment in path.split("/"):
        if any(character in FORBIDDEN_CHARACTERS for character in segment):
            return False
        if segment.endswith((".", " ")):
            return False
        if segment.split(".")[0].rstrip(" ").upper() in RESERVED_NAMES:
            return False
    return True


def validate_manifest(manifest: dict[str, Any]) -> list[str]:
    errors: list[str] = []

    def reject(code: str) -> None:
        if code not in errors:
            errors.append(code)

    seen_targets: set[tuple[str, str]] = set()
    for artifact in manifest["artifacts"]:
        target = (artifact["os"], artifact["arch"])
        if target in seen_targets:
            reject("duplicate_artifact_target")
        seen_targets.add(target)

        files = artifact["files"]
        files_by_path: dict[str, dict[str, Any]] = {}
        portable_paths: dict[str, str] = {}
        for file_entry in files:
            path = file_entry["path"]
            if path in files_by_path:
                reject("duplicate_file_path")
                continue
            files_by_path[path] = file_entry

            if not is_portable_path(path):
                reject("nonportable_file_path")

            key = portable_path_key(path)
            if key in portable_paths:
                reject("case_insensitive_file_collision")
            else:
                portable_paths[key] = path

        for key in portable_paths:
            segments = key.split("/")
            if any("/".join(segments[:end]) in portable_paths for end in range(1, len(segments))):
                reject("file_directory_conflict")

        launch_path = artifact["launch"]["path"]
        launch_file = files_by_path.get(launch_path)
        if launch_file is None:
            reject("launch_file_missing")
        elif not launch_file["executable"]:
            reject("launch_not_executable")

        working_dir = artifact["launch"]["working_dir"]
        if working_dir != ".":
            prefix = working_dir + "/"
            if not any(path.startswith(prefix) for path in files_by_path):
                reject("working_directory_missing")

        if artifact["format"] == "raw":
            if len(files) != 1:
                reject("raw_file_count")
            else:
                raw_file = files[0]
                if launch_path != raw_file["path"]:
                    reject("raw_launch_mismatch")
                if artifact["size"] != raw_file["size"]:
                    reject("raw_size_mismatch")
                if artifact["sha256"] != raw_file["sha256"]:
                    reject("raw_hash_mismatch")

        pieces = artifact["piece_sha256"]
        if len(pieces) != (artifact["size"] + PIECE_SIZE - 1) // PIECE_SIZE:
            reject("piece_count_mismatch")
        elif len(pieces) == 1 and pieces[0] != artifact["sha256"]:
            reject("piece_hash_mismatch")

    return errors
