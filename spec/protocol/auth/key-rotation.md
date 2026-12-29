# Key Rotation and Key History v1

This document supplements these operations in [`openapi/hub-v1.yaml`](../openapi/hub-v1.yaml):

- `POST /api/v1/auth/keys/rotate`: a user who still has their key replaces it with a new one.
- `GET /api/v1/users/{user_id}/keys`: members read a user's current and earlier keys.

A user who has lost their key, or believes it was stolen, needs
[lost-key replacement](./recovery.md#replacing-a-lost-key) by an admin instead. Whoever holds a stolen key
can also rotate it.

## Rotation proof

The old and the new key both sign the same digest with BIP-340:

```text
digest = SHA256(
  ASCII("miese.gg/key-rotation/v1") || 0x00 || old_pubkey || new_pubkey || ASCII(user_id)
)
```

Public keys are their 32 raw bytes. The old key's signature authorizes the change, and the new key's
signature proves possession. Both signatures become part of the public key history, so clients can check a
rotation without trusting the hub or an admin.

## Rotating

The request uses strict NIP-98 with the **old**, active key. It contains `new_pubkey`, `ncryptsec` (the
new key's NIP-49 backup), `old_key_sig`, and `new_key_sig`.

1. Validate active-key authentication, the request schema, and the NIP-49 structure.
2. Verify both signatures, using the NIP-98 key as the old key and its user as `user_id`.
3. Require that the new key has never belonged to any user, including as an earlier key.
4. In one transaction:
   - Revoke the old key with reason `rotation` and activate the new key.
   - Store the rotation proof and replace the `ncryptsec` backup.
   - Revoke all of the user's browser sessions and unused browser login codes, for both purposes.
   - Write the audit event, without the backup.

The user ID, nickname, role, games, uploads, and Mumble credential do not change. Published releases keep
their original signer. The old key stops working as soon as the transaction commits.

Changes to one account are serialized. If the old key was replaced while a request was in progress, that
request receives `409` and changes nothing.

### Client requirements

- Store the new key safely on the device **before** sending the request, and keep the old key until the
  result is known.
- If the response is lost, call `GET /api/v1/auth/me` with the new key. `200` means the rotation
  succeeded. After `401`, check the old key in the same way before trying again.
- Tell the user that earlier `ncryptsec` exports contain the old key and should be exported again.

## Key history

The history lists all keys of a user, oldest first. The last entry is the newest key.

| Field | Meaning |
|---|---|
| `pubkey` | The key |
| `activated_at` | When it became active |
| `revoked_at` | When it was replaced, or `null` while it is active |
| `origin` | How it was added: `registration`, `rotation`, or `recovery` |
| `rotation` | Both proof signatures if `origin` is `rotation`, otherwise `null` |

The old key of a rotation is the entry directly before it. Any active member may read the history. It
contains no backups, codes, or admin details.

## Trusting an author's key

Clients remember the newest key they have accepted for each author. The first key seen is accepted, as
described in the trusted-LAN model. When the catalogue shows a different key, or a release has an unfamiliar
signer, the client reads the key history:

1. Find the remembered key in the history.
2. For every later entry, require `origin` to be `rotation` and verify both signatures.
3. If all are valid, accept the newest key without asking and remember it.
4. Otherwise, warn the user and ask for confirmation before accepting the key. This covers an admin
   recovery, an invalid proof, and a history that no longer contains the remembered key.

A release signer must appear in its author's accepted history. If it does not, the client warns before
installation. Until the user confirms, the client keeps the remembered key and does not install new
releases from that author.

The warning for a recovery says that an admin replaced the key. It must not claim that something is wrong,
because this is also the normal result of a forgotten password.

## Errors

| Status | Error | Meaning |
|---|---|---|
| `400` | `invalid_request` | Invalid body or path |
| `401` | `authentication_required` | Missing, invalid, or revoked NIP-98 key |
| `404` | `user_not_found` | No user has this ID (history only) |
| `409` | `key_rotation_conflict` | New key was already used, or the account's key changed meanwhile |
| `422` | `key_rotation_proof_invalid` | One of the two signatures is invalid |
| `429` | `rate_limited` | Request rate limit |
| `503` | `key_rotation_unavailable` | Key state cannot be read or committed; nothing partial is visible |

## Validation

```bash
uv sync --frozen
uv run python tools/generate_key_rotation_vectors.py
uv run python tools/validate_key_rotation.py
```
