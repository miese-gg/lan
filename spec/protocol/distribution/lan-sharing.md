# LAN Sharing v1

Clients can download a game from other clients on the LAN as well as from the hub. This document
supplements these operations in [`openapi/hub-v1.yaml`](../openapi/hub-v1.yaml):

- `PUT /api/v1/peers/{device_id}`
- `GET /api/v1/artifacts/{sha256}/peers`

Publishing is unchanged: the publisher uploads each artifact to the hub once. The hub therefore always
has a complete copy, and a download never depends on another player's computer.

## Offering artifacts

A sharing client runs a small HTTP server and registers it with `PUT /api/v1/peers/{device_id}`. The
request contains its private IPv4 `address`, its `port`, and the hashes of the **complete** `artifacts`
it offers. The client sends its own address because the hub runs in a container and may not see it.

- The response contains a `peer_secret` and `expires_at`. The registration lasts 5 minutes.
- Clients repeat the request about every 2 minutes. Each request replaces the previous address, port,
  and list. The secret stays the same until the registration expires.
- An empty list stops sharing. Clients send it when the player turns sharing off or quits.
- A client with nothing to share does not register and does not run the server.
- Device IDs are random, chosen by the client, and separate for each user. Two users with the same
  device ID do not affect each other.

Registrations are temporary. The hub may keep them only in memory and does not audit them.

## Finding peers

`GET /api/v1/artifacts/{sha256}/peers` returns up to 10 randomly chosen peers that currently offer the
artifact. The list is empty if nobody offers it, or if no available release uses it:
neither the release nor its game may be yanked. The client ignores its own entry.

Both operations require strict NIP-98 with an active key.

## Grants

A peer cannot know who is a member. The hub therefore adds a `grant` to each entry, which the peer can
check without asking the hub:

```text
mac   = HMAC-SHA256(peer_secret, ASCII("miese.gg/peer-grant/v1") || 0x00 || sha256 || expires_at)
grant = <expires_at in decimal> "." <mac in lowercase hex>
```

`peer_secret` is the decoded 32 bytes, `sha256` is the artifact's 32 raw bytes, and `expires_at` is Unix
time in seconds as an unsigned 64-bit big-endian integer.

A grant is valid for one artifact on one peer. It expires 10 minutes after it was issued. Peers accept it
while `now < expires_at + 60`, which allows for clock differences, and compare the MAC in constant time.

## Downloading from a peer

```text
GET http://<address>:<port>/peer/v1/artifacts/{sha256}
Authorization: Miese-Peer <grant>
```

The peer follows the range rules in [artifact-downloads.md](./artifact-downloads.md). It answers `401`
for an invalid grant and `404` for an artifact it does not offer. It serves nothing else, has no
listing, and never turns a request into a file path.

The downloading client:

1. Verifies the release manifest and signature from the hub.
2. Requests different pieces from the hub and from peers.
3. Checks every piece against the signed `piece_sha256` before keeping it.
4. Requests a missing, slow, or wrong piece from another source. After one wrong piece it stops using
   that peer for this download.
5. Always keeps the hub as a source.
6. Checks the SHA-256 of the complete artifact before installation, as for any download.

Clients MUST NOT follow redirects from a peer or connect to an address that is not private.

## Player control

- Sharing is on by default. The client MUST show when it is sharing and offer a switch to turn it off.
- The upload speed MUST be limited.
- Sharing MUST pause while a game started from the client is running.
- Sharing must stay light on the computer. Clients use the signed piece hashes and do not hash shared
  files again in the background.

## Security

Peers are untrusted: every piece is checked against the author's signature. Plain HTTP on the trusted LAN
means that someone who can read the traffic can copy a grant or a peer secret. That exposes only the games
this peer offers, never keys or accounts. Grants and peer secrets are never logged. Members can see the
LAN address of computers that share.

## Errors

| Status | Error | Meaning |
|---|---|---|
| `400` | `invalid_request` | Invalid body or path, including an address that is not private |
| `401` | `authentication_required` | Missing, invalid, or revoked NIP-98 key |
| `404` | `artifact_not_found` | The hub has no such artifact |
| `429` | `rate_limited` | Request rate limit |
| `503` | `sharing_unavailable` | Registration state is unavailable; download from the hub instead |

## Validation

```bash
uv sync --frozen
uv run python tools/generate_lan_sharing_vectors.py
uv run python tools/validate_lan_sharing.py
```
