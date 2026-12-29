# Strict NIP-98 HTTP Authentication v1

Status: initial development (`0.1.0-dev.0`).

This profile extends NIP-98 for desktop hub API calls and WebSocket upgrades. Browser sessions
are a separate contract. NIP-49 key backup and release-manifest signing are also separate and
must not share serialization code accidentally.

Normative external references:

- [NIP-01](https://github.com/nostr-protocol/nips/blob/master/01.md): event IDs and signatures
- [NIP-98](https://github.com/nostr-protocol/nips/blob/master/98.md): HTTP authentication

The miese profile and its vectors define the exact local behaviour even if an upstream draft
adds optional behaviour later.

## Authorization header

The header is case-sensitive and contains exactly one ASCII space after the scheme:

```text
Authorization: Nostr <standard-base64-event-json>
```

The token is canonical RFC 4648 base64 with padding where required. Base64url, missing
padding, embedded whitespace, trailing data, and non-UTF-8 JSON are rejected. Decoding and
re-encoding must produce the identical token.

The decoded object must satisfy `schemas/nip98-event-v1.schema.json`, including:

- Exactly the fields `id`, `pubkey`, `created_at`, `kind`, `tags`, `content`, and `sig`.
- `kind == 27235` and empty `content`.
- Lowercase hexadecimal IDs, public keys, and signatures.
- Duplicate JSON object keys are forbidden at every depth.

## NIP-01 event ID and signature

The event ID is computed over this array, not over the outer event object:

```text
[0, pubkey, created_at, kind, tags, content]
```

Serialize the array using NIP-01 UTF-8 JSON rules with no unnecessary whitespace. Escape content
characters exactly as NIP-01 requires. This is **not RFC 8785** and MUST NOT use the release
manifest canonicalizer.

```text
event_id = SHA256(NIP01_serialize([0, pubkey, created_at, kind, tags, content]))
```

The outer `id` must equal that digest. Verify `sig` as a BIP-340 Schnorr signature over the
32-byte event ID using `pubkey`. The public key is x-only secp256k1; signatures are 64 bytes.

## Required request-binding tags

Tags may occur in any order, but only `u`, `method`, `nonce`, and, when applicable, `payload` are
recognized. Unknown tag names are rejected. There must be exactly one `u` and one `method` tag.

### URL

`u` is an ASCII absolute `http` or `https` URL without userinfo or a fragment. It must equal the
expected absolute request URL exactly, including path, query order, percent-encoding, and empty
query values. Do not decode, reorder, normalize, or reconstruct the signed URL beyond the
canonical hub construction below.

The hub constructs the expected URL from `MIESE_PUBLIC_URL` and the raw request path/query.
The client uses the same canonical public origin. Host aliases, changed schemes, and alternate
ports fail rather than silently producing different signed bytes.

Failure label: `url_mismatch`.

### Method

`method` must be one of `GET`, `POST`, `PUT`, `PATCH`, or `DELETE`, written in uppercase, and
must exactly equal the actual request method.

Failure label: `method_mismatch`.

### Payload hash

`payload` is the lowercase hexadecimal SHA-256 of the exact raw request body bytes:

```text
payload = SHA256(raw_body_bytes)
```

- A present body requires exactly one `payload` tag, including a present zero-length body.
- No body forbids a `payload` tag.
- HTTP libraries send `Content-Length: 0` both for no body and for a zero-length body. A request with that header
  is therefore accepted without a `payload` tag, or with one that is the hash of zero bytes. A request with
  neither a length nor a transfer encoding has no body.
- JSON is hashed as received, without parsing or canonicalizing it.
- Artifact-upload chunks are hashed as raw bytes and streamed through the digest implementation.

Failure labels: `missing_payload`, `unexpected_payload`, and `payload_mismatch`.

In vectors, `body_hex: null` means no body; `body_hex: ""` means a present zero-length body.

### Nonce

The event ID does not include the signature, and times are in seconds. Two equal requests in the same second
would therefore have the same event ID, and the second one would be rejected as a replay. Ranges of one download
are such equal requests, because the `Range` header is not signed.

Clients MUST add a `nonce` tag with at least 64 fresh random bits, for example 32 lowercase hexadecimal
characters, to every event. The hub accepts at most one `nonce` tag, does not interpret its value, and also
accepts events without one. The nonce does not replace replay protection.

Failure label for more than one: `tag_cardinality`.

## Timestamp window

At integer hub time `server_time`, require:

```text
abs(server_time - created_at) <= 60
```

The bounds are inclusive. `/api/meta` exposes hub time for clock diagnostics; clients should
correct their clocks rather than expanding the window.

Failure label: `timestamp_out_of_window`.

## Replay protection

After request binding succeeds, the hub atomically checks and inserts `event.id` into
`auth_events` with a unique constraint. A duplicate is rejected as `replay` before endpoint
processing. The in-memory LRU is only an optimization and is not authoritative after restart.

An ID is retained until it can no longer pass the timestamp check. Cleanup at hub time `now`
may remove IDs only when `now > created_at + 60`; this is safe even for events first seen in the
future part of the allowed window. Concurrent requests must rely on the database uniqueness
check, not a check-then-insert race.

## Key and endpoint policy

Cryptographic validity is checked before account authorization:

| Endpoint policy | Accepted key state |
|---|---|
| Ordinary member/API/WebSocket | `active` only |
| Invite registration | `new_key`, with a separate valid invite and new-key registration checks |
| Lost-key replacement | `new_key`, with a separate valid `replace-key` recovery code |

Revoked, unknown, retired, or otherwise inactive keys fail ordinary requests as `key_not_active`.
The new-key exceptions do not bypass invite/recovery validation or replay storage.

## Verification order

1. Authorization scheme, canonical base64, UTF-8, JSON, and duplicate-key checks.
2. Event JSON Schema validation.
3. NIP-01 event-ID recomputation and BIP-340 verification.
4. Timestamp window.
5. Tag names/cardinality, URL, method, and payload binding.
6. Atomic replay check/insert.
7. Endpoint-specific key and invite/recovery authorization.

The test validator returns labels for diagnostics. Public HTTP responses should generally use
`401` without revealing which secret material failed, except where the protocol explicitly
defines a non-sensitive compatibility/clock error.

## Vectors

Generate and validate with:

```bash
uv sync --frozen
uv run python tools/generate_nip98_vectors.py
uv run python tools/validate_nip98_vectors.py
```

The vectors use synthetic keys and cover valid GET/POST requests, timestamp boundaries,
registration/replacement exceptions, URL/method/payload failures, bad event IDs/signatures,
unknown tags, replay, revoked/unknown keys, malformed base64, duplicate JSON keys, and wrong
event kinds.
