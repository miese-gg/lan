# Content-Addressed Artifact Downloads v1

This document supplements `GET /api/v1/artifacts/{sha256}` in [`openapi/hub-v1.yaml`](../openapi/hub-v1.yaml). Downloads
are read-only and require an active member key through strict NIP-98. The public
download of the client is defined in [game-catalogue.md](./game-catalogue.md#the-client-itself), downloads
from other players in [lan-sharing.md](./lan-sharing.md).

## Immutable representation

Artifacts are immutable bytes at `artifacts/<sha256>`. Responses include a strong ETag containing
the quoted lowercase hash and `Accept-Ranges: bytes`. Stored MIME metadata determines the success
`Content-Type`. The server streams bytes rather than loading a multi-GB artifact into memory.

A request without `Range` returns `200` with the complete representation and `Content-Length`.
A valid single range returns `206`, the selected bytes, and `Content-Range: bytes start-end/size`.

The Range header is not part of a NIP-98 event's URL/method/payload binding. Clients therefore
verify the complete artifact's SHA-256 after assembling all parts; a single partial response is
not independently trusted.

## Supported single ranges

- `bytes=0-0`: first byte.
- `bytes=3-5`: inclusive positions three through five.
- `bytes=3-`: from position three through the end.
- `bytes=-3`: final three bytes.
- `bytes=0-7`: exact full range, returned as `206` rather than `200`.
- `bytes=1-999`: end clamped to `size - 1`.
- `bytes=-20`: suffix larger than the artifact, returning the entire representation with `206`.

Leading/trailing header whitespace is ignored. Internal malformed syntax, negative positions,
non-decimal values, empty ranges, unsupported units, and multiple ranges return
`400 invalid_request`. v1 has no multipart/byteranges response and no If-Range behavior.

A syntactically valid but unsatisfiable range—including a start at or beyond size, reversed
positions, or zero suffix length—returns `416 range_not_satisfiable` with:

```text
Content-Range: bytes */<size>
```

Unknown hashes return `404 artifact_not_found`; lookup occurs before range evaluation.

## Resume and verification

1. Request the range matching the durable local offset, not an overlapping prefix.
2. Require `206` and validate that `Content-Range` matches the requested bytes.
3. Append only after validating the returned length and positions.
4. Re-read the remote state or restart the range after a transport failure; do not assume bytes
   arrived after a lost response.
5. Once the expected size is assembled, compute SHA-256 over the complete file and compare it to
   the content address before making it visible to installation.
6. Never treat a temporary partial file as a completed artifact.

Artifacts are immutable, so verified ranges can be cached by hash without an expiration-based
validation flow. Access control and local cache privacy are separate concerns.

## Validation

```bash
uv sync --frozen
uv run python tools/generate_artifact_download_state_vectors.py
uv run python tools/validate_artifact_download_state.py
```

The vectors use real `abcdefgh` bytes and cover full responses, first/middle/last ranges, open
and suffix ranges, clamping, oversized suffixes, malformed/multiple ranges, unsatisfiable
ranges, and missing artifacts.
