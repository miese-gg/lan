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

Structural schema vectors do not prove cryptographic correctness, cross-field semantic
validation, archive safety, or release sequencing. Those receive separate vector families and
consumer tests.

Consumers may use their own JSON Schema validator. When checking the timestamp `format` as
well as the explicit UTC pattern, enable the validator's format checker.
