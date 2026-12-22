# miese.gg Protocol

Canonical, language-neutral contracts for the miese.gg hub and client.

This directory contains specifications and golden test vectors only. It does not contain Go
or Rust implementation libraries. The hub and client implement these contracts independently
and prove compatible behaviour with the same vectors.

The product design and rationale live in [`../conceptv2.md`](../conceptv2.md). This directory
is normative for wire formats and signature behaviour; where a summary in the concept differs
from a versioned contract here, the contract and its ADR/changelog must make the change
explicit rather than silently diverging.

## Status

Current development version: see [`VERSION`](./VERSION). The protocol is under initial
development and is not yet stable.

## Layout

```text
protocol/
├── VERSION
├── README.md
├── COMPATIBILITY.md
├── openapi/
│   └── hub-v1.yaml          # REST API contract
├── schemas/                 # JSON Schema 2020-12 documents
├── signing/                 # Canonical bytes and signature profiles (next step)
└── test-vectors/            # Language-neutral valid and invalid examples
```

Current contracts cover public hub discovery and the release-manifest structure. Other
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

## Consumer workflow

1. Hub and client pin an exact protocol release during development.
2. Each consumer generates or implements its own types and validation.
3. Each consumer runs all shared vectors plus its own implementation-specific tests.
4. Compatibility CI checks supported hub/client combinations before release.

See [`COMPATIBILITY.md`](./COMPATIBILITY.md) for versioning and change rules.
