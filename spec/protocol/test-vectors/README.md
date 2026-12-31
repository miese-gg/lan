# Golden Test Vectors

Vectors are JSON files consumed by independent hub and client test suites. They contain only
synthetic identities, hashes, artifacts, and credentials.

## File format

Structural vector files typically have this envelope:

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

Stateful families may instead provide `fixtures` plus `operations`, `expected`, and `final`.
These cases compare each operation's outcome and the final code/account mutations. Expected
final redemption lists include both codes redeemed by operations and codes already redeemed in
the initial fixtures. Internal reasons are test labels; public error bodies stay generic.

## Current families

| File | Coverage |
|---|---|
| `release-manifest-v1.json` | JSON Schema structure, required fields, encodings, path constraints, integer limits, reserved client ID, and detached-signature exclusion |
| `release-manifest-semantics-v1.json` | Unique targets/paths, portable path collisions, portable file names, file/directory conflicts, launch and working-directory consistency, piece hashes, and raw-artifact invariants |
| `release-manifest-signing-v1.json` | RFC 8785 canonical bytes, domain-separated digests, BIP-340 verification, tampering, and encoding failures |
| `nip98-v1.json` | Full authorization headers, NIP-01 IDs/signatures, request binding, time windows, endpoint key policy, and replay |
| `registration-v1.json` | Invite-registration request structure, NIP-49/Unicode examples, sensitive encodings, invisible nickname characters, backup parameters, and invalid fields |
| `recovery-v1.json` | Backup-fetch and lost-key replacement request structure, recovery codes, new-key material, and invalid fields |
| `recovery-state-v1.json` | Wrong codes, user/kind binding, expiry, replay, races, NIP-98 failure, duplicate keys, and final state mutations |
| `key-rotation-v1.json` | Rotation requests, two-key proofs, races, key history, and author-key decisions |
| `admin-codes-v1.json` | Invite and recovery-code creation request structure, lifetimes, and invalid fields |
| `admin-codes-state-v1.json` | Rights, role changes, code expiry, replacement, revocation, races, host commands, and audit events |
| `audit-log-v1.json` | Fields per audit action, entries that must never be written, filters, and paging |
| `artifact-uploads-v1.json` | Upload declaration structure, hashes, sizes, filenames, MIME types, and invalid fields |
| `artifact-upload-state-v1.json` | Durable offsets, real content hashes, retries, races, expiry, hash mismatch, deduplication, commit failures, and deletion of unused artifacts |
| `artifact-download-state-v1.json` | Full/ranged downloads, suffixes, clamping, malformed/multiple/unsatisfiable ranges, ETags, and Content-Range |
| `lan-sharing-v1.json` | Private addresses, registrations, expiry, peer lists, and grants with real HMACs |
| `game-v1.json` | Game-creation request structure, IDs, titles, tags, players, and invalid fields |
| `game-state-v1.json` | Ownership, permanent ID claims, retries, races, commit failure, lookup, filtering, and pagination |
| `client-v1.json` | A client release signed by a hub, version precedence, what a hub publishes at its start or for an admin, and which updates a client accepts |
| `game-editing-v1.json` | Editing rights, unchanged values, players, real and damaged image files, screenshots, picture deletion, and audit events |
| `release-publication-v1.json` | Canonical manifest/signature wrapper structure, encodings, and invalid fields |
| `release-publication-state-v1.json` | Signed publication, ownership, artifact links, sequencing, retries, races, and immutable lookup |
| `release-control-v1.json` | Withdrawal and undo rights, version rules, audit events, and decisions for installed games |
| `live-messages-v1.json` | WebSocket authentication, messages, closing, client reactions, and reconnect waits |

Structural schema vectors do not prove cryptographic correctness, cross-field semantic
validation, archive safety, or release sequencing. Those receive separate vector families and
consumer tests.

Consumers may use their own JSON Schema validator. When checking the timestamp `format` as
well as the explicit UTC pattern, enable the validator's format checker.

Generated vector files are deterministic. After changing a contract, run `make vectors` and `make test` in the folder
`spec/`.
