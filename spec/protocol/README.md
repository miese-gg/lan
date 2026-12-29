# miese.gg Protocol

Canonical, language-neutral contracts for the miese.gg hub and client.

This directory contains specifications, golden test vectors, and reproducible validation
tooling. It does not contain Go or Rust implementation libraries. The [hub](../../hub/README.md) and
[client](../../client/README.md) implement these contracts independently and prove compatible behaviour
with the same vectors.

The product concept is in [`design/concept.md`](../design/concept.md). This directory is normative for wire
formats and signature behaviour; where a summary in the concept differs from a versioned
contract here, the contract must make the change explicit rather than silently diverging.

## Status

Current development version: see [`VERSION`](./VERSION). The protocol is under initial
development and is not yet stable.

## Layout

```text
protocol/
├── VERSION
├── README.md
├── COMPATIBILITY.md
├── pyproject.toml           # uv-managed validation tools
├── uv.lock                  # Reproducible dependency lock
├── .python-version          # Python 3.12
├── openapi/
│   └── hub-v1.yaml          # REST API contract
├── auth/                    # HTTP authentication profiles
├── distribution/            # Artifact transfer and distribution contracts
├── live/                    # WebSocket messages
├── schemas/                 # JSON Schema 2020-12 documents
├── signing/                 # Canonical bytes and signature profiles
├── validation/              # Cross-field semantic rules
├── test-vectors/            # Language-neutral valid and invalid examples
└── tools/                   # Vector generation and validation
```

Current contracts cover public hub discovery, invite registration and current identity, backup
recovery and lost-key replacement, key rotation and key history, browser login codes and
sessions, admin users and codes, the audit log, resumable artifact uploads and ranged
downloads, LAN sharing between clients, game creation, editing, and catalogue reads, signed release
publication, withdrawal and version rules, distribution of the client, live messages, strict NIP-98 authentication,
release-manifest structure, cross-field release semantics, and release-manifest signing. Other
directories are introduced with their corresponding contracts and tests rather than as empty
placeholders.

## Contract rules

- JSON Schemas use JSON Schema 2020-12.
- Schema filenames end in `-v<major>.schema.json`.
- REST routes are rooted at `/api/v1`; the WebSocket endpoint is `/ws/v1`.
- All timestamps on the wire are RFC 3339 UTC strings.
- Cryptographic public keys, hashes, and signatures specify their byte encoding explicitly.
- Examples contain synthetic keys, passwords, invites, and artifacts only.
- Every contract change includes consumer-facing documentation and appropriate valid and
  invalid vectors.

## Tooling

The Python environment is managed entirely by [uv](https://docs.astral.sh/uv/). `.venv/` and local uv caches are untracked;
`.python-version`, `pyproject.toml`, and `uv.lock` are tracked so another host can recreate the
same environment:

```bash
uv sync --frozen
uv run python tools/validate_release_manifest_vectors.py
uv run python tools/validate_nip98_vectors.py
uv run python tools/validate_registration_vectors.py
uv run python tools/validate_recovery_vectors.py
uv run python tools/validate_recovery_state.py
uv run python tools/validate_key_rotation.py
uv run python tools/validate_browser_auth_vectors.py
uv run python tools/validate_browser_auth_state.py
uv run python tools/validate_admin_codes_vectors.py
uv run python tools/validate_admin_codes_state.py
uv run python tools/validate_audit_log.py
uv run python tools/validate_upload_vectors.py
uv run python tools/validate_artifact_upload_state.py
uv run python tools/validate_artifact_download_state.py
uv run python tools/validate_game_vectors.py
uv run python tools/validate_game_state.py
uv run python tools/validate_game_editing.py
uv run python tools/validate_client.py
uv run python tools/validate_release_publication_vectors.py
uv run python tools/validate_release_publication_state.py
uv run python tools/validate_release_control.py
uv run python tools/validate_live_messages.py
uv run python tools/validate_lan_sharing.py
```

To regenerate deterministic vectors after an intentional contract change:

```bash
uv run python tools/generate_release_manifest_vectors.py
uv run python tools/generate_nip98_vectors.py
uv run python tools/generate_registration_vectors.py
uv run python tools/generate_recovery_vectors.py
uv run python tools/generate_recovery_state_vectors.py
uv run python tools/generate_key_rotation_vectors.py
uv run python tools/generate_browser_auth_vectors.py
uv run python tools/generate_browser_auth_state_vectors.py
uv run python tools/generate_admin_codes_vectors.py
uv run python tools/generate_admin_codes_state_vectors.py
uv run python tools/generate_audit_log_vectors.py
uv run python tools/generate_upload_vectors.py
uv run python tools/generate_artifact_upload_state_vectors.py
uv run python tools/generate_artifact_download_state_vectors.py
uv run python tools/generate_game_vectors.py
uv run python tools/generate_game_state_vectors.py
uv run python tools/generate_game_editing_vectors.py
uv run python tools/generate_release_publication_vectors.py
uv run python tools/generate_release_publication_state_vectors.py
uv run python tools/generate_release_control_vectors.py
uv run python tools/generate_live_messages_vectors.py
uv run python tools/generate_lan_sharing_vectors.py
uv run python tools/validate_release_manifest_vectors.py
uv run python tools/validate_nip98_vectors.py
uv run python tools/validate_registration_vectors.py
uv run python tools/validate_recovery_vectors.py
uv run python tools/validate_recovery_state.py
uv run python tools/validate_key_rotation.py
uv run python tools/validate_browser_auth_vectors.py
uv run python tools/validate_browser_auth_state.py
uv run python tools/validate_admin_codes_vectors.py
uv run python tools/validate_admin_codes_state.py
uv run python tools/validate_audit_log.py
uv run python tools/validate_upload_vectors.py
uv run python tools/validate_artifact_upload_state.py
uv run python tools/validate_artifact_download_state.py
uv run python tools/validate_game_vectors.py
uv run python tools/validate_game_state.py
uv run python tools/validate_game_editing.py
uv run python tools/validate_client.py
uv run python tools/validate_release_publication_vectors.py
uv run python tools/validate_release_publication_state.py
uv run python tools/validate_release_control.py
uv run python tools/validate_live_messages.py
uv run python tools/validate_lan_sharing.py
```

## Consumer workflow

1. Hub and client are in the same repository, and their tests read the vectors directly from
   [`test-vectors/`](./test-vectors/README.md). A contract and its implementations change together.
2. Each consumer generates or implements its own types and validation.
3. Each consumer runs the shared vectors for everything it implements, plus its own tests.

See [`COMPATIBILITY.md`](./COMPATIBILITY.md) for versioning and change rules.
