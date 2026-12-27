# miese.gg Specification

This repository is the umbrella for the project's normative protocol contracts and accepted
subsystem designs.

It does not contain hub or client implementation libraries. Implementations consume the
versioned contracts and prove compatibility with the shared test vectors.

## Current layout

```text
spec/
├── README.md
├── design/               # Accepted human-readable designs
└── protocol/             # Versioned wire contracts and executable test tooling
    ├── VERSION
    ├── COMPATIBILITY.md
    ├── openapi/
    ├── schemas/
    ├── auth/
    ├── distribution/
    ├── live/
    ├── signing/
    ├── validation/
    ├── test-vectors/
    ├── tools/
    ├── pyproject.toml
    └── uv.lock
```

## Specification areas

- [`protocol/`](./protocol/README.md) — normative wire contracts, schemas, signing rules,
  compatibility requirements, and executable test vectors.
- [`design/`](./design/README.md) — accepted subsystem designs and cross-component invariants.

## Protocol validation

The protocol retains its independent uv-managed tool environment:

```bash
cd protocol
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
uv run python tools/validate_release_publication_vectors.py
uv run python tools/validate_release_publication_state.py
uv run python tools/validate_release_control.py
uv run python tools/validate_live_messages.py
uv run python tools/validate_lan_sharing.py
```

See [`protocol/README.md`](./protocol/README.md) and
[`protocol/COMPATIBILITY.md`](./protocol/COMPATIBILITY.md) for contract and versioning rules.

This repository was previously rooted at `protocol/`. Existing contracts, vectors, tooling,
and Git history were preserved during the move into this umbrella.
