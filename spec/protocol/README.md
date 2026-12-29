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

## Contracts

A contract can exist before the hub and client follow it.

| Contract | Document | Hub and client |
|---|---|---|
| Signed requests (NIP-98) | [nip98.md](./auth/nip98.md) | Work |
| Registration with an invite | [registration.md](./auth/registration.md) | Work |
| Users and invites for admins | [admin-codes.md](./auth/admin-codes.md) | Work, except recovery codes |
| Recovering a lost password or key | [recovery.md](./auth/recovery.md) | Planned |
| Key rotation and history | [key-rotation.md](./auth/key-rotation.md) | Planned |
| Audit log | [audit-log.md](./auth/audit-log.md) | The hub writes it; reading it is planned |
| Uploads and downloads | [artifact-uploads.md](./distribution/artifact-uploads.md), [artifact-downloads.md](./distribution/artifact-downloads.md) | Work |
| Games: creating, listing, editing | [game-catalogue.md](./distribution/game-catalogue.md), [game-editing.md](./distribution/game-editing.md) | Work |
| Signed releases | [release-manifest.md](./signing/release-manifest.md), [its rules](./validation/release-manifest.md), [release-publication.md](./distribution/release-publication.md) | Work |
| Withdrawing and choosing versions | [release-control.md](./distribution/release-control.md) | Work |
| Distributing the client | [client.md](./distribution/client.md) | Work |
| Live messages | [live-messages.md](./live/live-messages.md) | Planned |
| Sharing downloads between clients | [lan-sharing.md](./distribution/lan-sharing.md) | Planned |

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

In the folder `spec/`:

| Command | Purpose |
|---|---|
| `make setup` | Create the Python environment with [uv](https://docs.astral.sh/uv/) |
| `make test` | Check all contracts and test vectors |
| `make vectors` | Write the test vectors again after an intentional change of a contract |

`tools/` contains one `generate_*.py` and one `validate_*.py` for each family of vectors. They can also be run alone, for
example with `uv run python tools/validate_client.py` in this folder.

## Consumer workflow

1. Hub and client are in the same repository, and their tests read the vectors directly from
   [`test-vectors/`](./test-vectors/README.md). A contract and its implementations change together.
2. Each consumer generates or implements its own types and validation.
3. Each consumer runs the shared vectors for everything it implements, plus its own tests.

See [`COMPATIBILITY.md`](./COMPATIBILITY.md) for versioning and change rules.
