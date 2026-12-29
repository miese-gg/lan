# Resumable Artifact Uploads v1

This document supplements [`openapi/hub-v1.yaml`](../openapi/hub-v1.yaml) for resumable artifact upload sessions. It does
not cover release finalization or artifact downloads.

## Content declaration

`POST /api/v1/artifact-uploads` declares `expected_sha256`, `expected_size`, `filename`, and
`mime`. The hash is lowercase SHA-256 hex, size is at least one byte, filename is a base filename
rather than a path, and MIME uses a simple `type/subtype` form without parameters.

The hub also enforces configured size, free-space, and per-user concurrency limits. Those limits
are deployment policy, not universal schema constants.

If `artifacts/<expected_sha256>` already exists with matching metadata, return `200 complete`
without creating a session. A new session returns `201`. Repeating a declaration for the caller's active
session returns its current durable state with `200`. Changing size/hash-associated filename or MIME for that session returns
`upload_declaration_conflict` and never replaces existing progress. Expired/failed sessions do
not block a fresh session after cleanup.

## Durable offsets and chunks

`GET /api/v1/artifact-uploads/{upload_id}` returns the last **committed** offset. Upload IDs are
opaque and owner-bound; unknown IDs and other users' IDs receive the same `upload_not_found`.

`PATCH` requires `Upload-Offset` equal to the durable offset and a raw non-empty body. Strict
NIP-98 covers the exact chunk bytes. Every hub accepts chunks of up to 16 MiB (16777216 bytes), so clients
MUST NOT send larger ones. `Content-Length` is required. The hub streams bytes to a temporary file; it does not load
the whole artifact into memory.

The hub rejects without changing durable bytes:

- Empty chunks.
- Gaps, overlaps, or replayed offsets.
- `offset + chunk_size > expected_size`.
- Chunks above 16 MiB, or above a higher limit set by the hub.
- Expired, failed, or complete sessions.
- Writes by anyone except the session owner.

After a successful append, `offset` advances and status becomes `awaiting_completion` at the
expected size or `receiving` otherwise. Activity extends `expires_at` to 24 hours after that
chunk. A lost response is recovered by reading the offset; clients must not blindly resend at
an old offset.

Concurrent chunks for one session are serialized. A race loser receives
`upload_offset_mismatch` and the authoritative offset; bytes are never appended twice.

## Completion

`POST /api/v1/artifact-uploads/{upload_id}/complete` requires `offset == expected_size`; otherwise
it returns `upload_incomplete` with the durable offset.

The hub then:

1. Computes SHA-256 over the complete temporary bytes.
2. On mismatch, returns `422 upload_hash_mismatch`, marks the session `failed`, discards
   temporary bytes, and creates no artifact.
3. On transient commit failure, returns `503 upload_unavailable` while preserving bytes and the
   session for retry.
4. On success, atomically moves bytes to `artifacts/<sha256>`, deduplicates artifact metadata,
   marks the session `complete`, and writes the audit event.

Completion is idempotent: retries and concurrent completion requests return the same artifact
and never create duplicate objects. Chunks are not accepted after completion.

## Expiry and cleanup

An upload expires when `now >= expires_at`. Expiration creates no artifact and allows temporary
bytes to be reclaimed. Accessing an expired session returns `upload_expired`; after cleanup it
may return `upload_not_found`. Upload expiry never deletes a finalized artifact.

## Deleting unused artifacts

The hub may delete a finalized artifact once it has been unreferenced for at least 7 days. The
period starts at completion, or when the last reference is removed. It restarts whenever an upload
declaration or completion returns `complete` for the same content.

Artifacts referenced by a release, including a yanked one, a chat message, or a knowledge-base
note are never deleted. Deletion and the creation of a reference are serialized, so a committed
release never points to a deleted artifact.

Deleting an artifact also removes its completed upload sessions, which then return
`upload_not_found`. The content can be declared and uploaded again.

Temporary upload state and artifact metadata are transactional with respect to completion. A
crash may leave an incomplete temporary file for later resume/cleanup, but never a visible
partial artifact.

## Security and logging

All operations require an active member key through strict NIP-98. Every raw chunk includes its
payload hash in the event. Do not log Authorization headers, chunk contents, credentials, or
full user-controlled headers. Hash/size/progress telemetry is informational and must not be
trusted for authorization.

The upload declaration does not make the eventual artifact safe to extract or execute. Release
manifest validation, archive safety, and client-side extracted-file verification remain separate
steps.

## Validation

Structural and stateful upload vectors are checked with:

```bash
uv sync --frozen
uv run python tools/generate_upload_vectors.py
uv run python tools/generate_artifact_upload_state_vectors.py
uv run python tools/validate_upload_vectors.py
uv run python tools/validate_artifact_upload_state.py
```

The stateful suite covers create/resume conflicts, chunk offsets, wrong owners, expiry,
incomplete/hash-mismatch completion, deduplication, retry, concurrent append/completion, and
deletion of unused artifacts, including races with publication.
