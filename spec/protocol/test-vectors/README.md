# Golden Test Vectors

Vectors are JSON files consumed by independent hub and client test suites. They contain only
synthetic identities, hashes, artifacts, and credentials.

## File format

Each vector file has this envelope:

```json
{
  "vector_version": 1,
  "schema": "../schemas/example-v1.schema.json",
  "description": "What this file does and does not test",
  "cases": [
    {
      "name": "valid-example",
      "valid": true,
      "manifest": {}
    }
  ]
}
```

The payload property name (for example `manifest`, `event`, or `checkpoint`) is specific to
the vector family. `valid` is the required outcome for the whole test described by the file.
Consumers must not skip invalid cases: an invalid case passes the test only when the consumer
rejects it.

## Current families

| File | Coverage |
|---|---|
| `release-manifest-v1.json` | JSON Schema structure, required fields, encodings, path constraints, reserved client ID, and detached-signature exclusion |
| `release-manifest-semantics-v1.json` | Unique targets/paths, portable path collisions, launch and working-directory consistency, and raw-artifact invariants |
| `release-manifest-signing-v1.json` | RFC 8785 canonical bytes, domain-separated digests, BIP-340 verification, tampering, and encoding failures |
| `nip98-v1.json` | Full authorization headers, NIP-01 IDs/signatures, request binding, time windows, endpoint key policy, and replay |
| `registration-v1.json` | Invite-registration request structure, NIP-49/Unicode examples, sensitive encodings, and invalid fields |

Structural schema vectors do not prove cryptographic correctness, cross-field semantic
validation, archive safety, or release sequencing. Those receive separate vector families and
consumer tests.

Consumers may use their own JSON Schema validator. When checking the timestamp `format` as
well as the explicit UTC pattern, enable the validator's format checker.

Generated vector files are deterministic. Regenerate them and run every outcome with:

```bash
uv sync --frozen
uv run python tools/generate_release_manifest_vectors.py
uv run python tools/generate_nip98_vectors.py
uv run python tools/generate_registration_vectors.py
uv run python tools/validate_release_manifest_vectors.py
uv run python tools/validate_nip98_vectors.py
uv run python tools/validate_registration_vectors.py
```
