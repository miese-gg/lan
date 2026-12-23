# miese.gg Specification

This repository is the umbrella for the project's normative protocol contracts, accepted
subsystem designs, improvement proposals, and architecture decision records.

It does not contain hub or client implementation libraries. Implementations consume the
versioned contracts and prove compatibility with the shared test vectors.

## Current layout

```text
spec/
├── README.md
├── design/               # Accepted human-readable designs
├── proposals/            # Miese Improvement Proposals
├── decisions/            # Architecture Decision Records
└── protocol/             # Versioned wire contracts and executable test tooling
    ├── VERSION
    ├── COMPATIBILITY.md
    ├── openapi/
    ├── schemas/
    ├── auth/
    ├── distribution/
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
- [`proposals/`](./proposals/README.md) — numbered Miese Improvement Proposals (MIPs), from
  draft through implementation or rejection.
- [`decisions/`](./decisions/README.md) — Architecture Decision Records (ADRs) explaining
  significant choices and their consequences.

Draft proposals are not normative. An accepted MIP still requires the relevant design and
protocol updates before it changes current system behavior. These boundaries prevent draft
ideas, accepted designs, and normative wire contracts from silently diverging.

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
uv run python tools/validate_browser_auth_vectors.py
uv run python tools/validate_browser_auth_state.py
uv run python tools/validate_upload_vectors.py
uv run python tools/validate_artifact_upload_state.py
uv run python tools/validate_artifact_download_state.py
uv run python tools/validate_release_publication_vectors.py
uv run python tools/validate_release_publication_state.py
```

See [`protocol/README.md`](./protocol/README.md) and
[`protocol/COMPATIBILITY.md`](./protocol/COMPATIBILITY.md) for contract and versioning rules.

## Related documents

- [`../concept.md`](../concept.md) — current product concept and v1 scope
- [`../vision.md`](../vision.md) — exploratory long-term vision
- [`../manifesto.html`](../manifesto.html) — public-facing values and call to action

This repository was previously rooted at `protocol/`. Existing contracts, vectors, tooling,
and Git history were preserved during the move into this umbrella.
