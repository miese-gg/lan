# Signed Release Publication v1

This document supplements `POST /api/v1/games/{game_id}/releases` and
`GET /api/v1/releases/{release_id}` in [`openapi/hub-v1.yaml`](../openapi/hub-v1.yaml). The game must already exist; see
[game-catalogue.md](./game-catalogue.md).

## Publication input

A publication request contains:

- `manifest_json`: the exact RFC 8785 canonical manifest as a JSON **string**.
- `manifest_sig`: the detached 64-byte BIP-340 signature as lowercase hex.

A nested manifest object is not accepted. The wrapper carries JSON text so the hub can require
exact canonical bytes instead of guessing how a client originally serialized an object.

The request also requires strict NIP-98 with an active key. The NIP-98 pubkey and the manifest
`signer_pubkey` must match, and that key must belong to the game's current owner. Admins may not publish
for other owners. Nobody may publish to `@miese-client` this way; the hub signs its releases
itself, see [client.md](./client.md).

## Validation order

1. Validate the wrapper and active-key authentication.
2. Parse manifest JSON with duplicate-key rejection.
3. Validate `release-manifest-v1.schema.json` and all cross-field semantic rules.
4. Require exact canonical bytes and verify the domain-separated BIP-340 signature.
5. Require NIP-98/manifest signer equality and the right to publish to this game.
6. Require the path game ID to equal `manifest.game_id`, the game to exist, and the game not to
   be yanked.
7. Require `version_seq` to be exactly the game's next sequence and `version` to be unique.
8. Require every referenced artifact to be complete and to match the declared hash, size, and
   [piece hashes](../validation/release-manifest.md#piece-hashes). The hub calculates piece hashes
   from the stored bytes.
9. Commit release, artifact links, latest-sequence update, and audit event in one transaction. Then send
   the [live message](../live/live-messages.md).

Failures before the transaction create no release or notification and do not change the game's
sequence. A failed commit has the same atomicity guarantee.

## Idempotency and races

An exact retry of the same canonical manifest for the same game and sequence returns the existing
release with `200` instead of creating a duplicate. The original release and signature are
returned even if a new valid detached signature was generated over the same manifest.

A retry with the same sequence but different manifest bytes receives `release_sequence_conflict`.
A different manifest with the same version string receives `release_version_conflict`.

Concurrent publications are serialized by database uniqueness and game-sequence checks:

- Different manifests competing for the next sequence: one wins; the other receives a sequence
  conflict with the new expected sequence.
- Identical manifest retries racing together: one creates the release; other requests return the
  same existing release without duplication.

A transient `503 release_unavailable` leaves no partial release, artifact links, sequence update,
or notification. The client may retry the exact publication after checking current state.

## Errors

| Status | Examples | Meaning |
|---|---|---|
| `400` | `invalid_request` | Invalid wrapper or request JSON |
| `401` | `authentication_required` | Missing/revoked/invalid NIP-98 key |
| `403` | `release_ownership_rejected` | Signer mismatch or non-owner publication |
| `404` | `game_not_found`, `release_not_found` | Requested game/release does not exist |
| `409` | `release_sequence_conflict`, `release_version_conflict`, `release_game_mismatch`, `release_state_rejected` | Sequence, version, game, or race conflict |
| `422` | `release_noncanonical_manifest`, `release_manifest_invalid`, `release_signature_invalid`, `release_artifacts_missing`, `release_artifacts_mismatch` | Canonical/schema/semantic/signature/artifact validation failure |
| `429` | `rate_limited` | Publication rate limit |
| `503` | `release_unavailable` | Atomic commit unavailable; no partial state |

## Immutable reads

`GET /api/v1/releases/{release_id}` returns the original canonical manifest, detached signature,
signer, sequence, publication time, and optional yank time and reason, as defined in
[release-control.md](./release-control.md). Yanking never rewrites or deletes
the manifest/signature. Key rotation and recovery also leave historical releases unchanged.

## Validation

Structural and stateful publication vectors are checked with:

```bash
uv sync --frozen
uv run python tools/generate_release_publication_vectors.py
uv run python tools/generate_release_publication_state_vectors.py
uv run python tools/validate_release_publication_vectors.py
uv run python tools/validate_release_publication_state.py
```

The stateful suite covers real signatures, non-owner/revoked/mismatched keys, canonicalization,
schema/semantic failures, artifact existence/size/piece hashes, sequence/version conflicts, idempotent and
concurrent publication, commit retry, and immutable lookup.
