# Backup Fetch and Lost-Key Recovery v1

This document supplements [`openapi/hub-v1.yaml`](../openapi/hub-v1.yaml) for:

- `POST /api/v1/auth/recovery/fetch`
- `POST /api/v1/auth/recovery/replace-key`

Rotation by a user who still has their key is defined in [key-rotation.md](./key-rotation.md), together
with the key history that shows recoveries to other members. Browser sessions are a separate contract.

## Recovery codes

Admins issue two different kinds of short-lived, single-use recovery code, as defined in
[admin-codes.md](./admin-codes.md):

- `fetch-backup`: permits retrieval of the current encrypted backup when the user still knows
  its password.
- `replace-key`: permits activation of a new key and replacement of the backup when the old
  password/key cannot be used.

Every code is bound to a stable user ID and kind. The hub stores only a hash, plus creation,
expiry, revocation, and redemption state. Codes are never logged. A code issued for one kind,
user, or endpoint is invalid for every other use.

Recovery attempts are rate-limited per IP and per claimed nickname/user from v1. Responses and
timing should avoid revealing whether a nickname or recovery code exists.

Expiration uses an exclusive upper bound: `now < expires_at`. A code is valid at
`expires_at - 1` and expired at `expires_at`. Well-formed unknown codes, unknown nicknames,
expired/used/revoked codes, wrong kinds, and wrong-user bindings all map to generic
`recovery_rejected`; no code is redeemed on those failures.

Concurrent redemption is linearized so exactly one contender wins. A fetch race loser receives
`401 recovery_rejected`; a replace-key race loser receives `409 recovery_rejected`. Reusing an
already redeemed code in a later request receives `401 recovery_rejected`. Duplicate
replacement pubkeys receive `409` without redeeming the code, and NIP-98 failure never redeems
it. Internal test reasons distinguish these cases; public error bodies remain identical.

## Fetching an encrypted backup

`fetch` is a public endpoint with `security: []` because the client cannot create NIP-98 before
recovering its key. The request contains only `nickname` and `recovery_code`; no pubkey or new
secret material is accepted.

Flow:

1. Validate the public request schema without echoing values.
2. Resolve the code by hash and atomically verify its `fetch-backup` kind, user binding,
   expiration, revocation, and unused state against the claimed nickname.
3. Atomically redeem the code and write the audit record before returning the stored
   `ncryptsec` backup.
4. Return only `{ncryptsec}`. No account metadata, Mumble secret, session, or active-key change
   is included.
5. The client decrypts locally with the existing password, then uses normal NIP-98 and rotates
   its Mumble credential if required.

A transport failure after redemption can require a newly issued code; the hub must not reuse or
"unredeem" a code to simplify retries. Plain HTTP is acceptable only under the documented
trusted-LAN threat model. TLS is mandatory off-LAN.

## Replacing a lost key

`replace-key` requires both a `replace-key` recovery code and NIP-98 from the **new** key using
endpoint policy `key_replacement`. The request contains `recovery_code`, `pubkey`, `ncryptsec`,
and a newly generated `mumble_secret`. The stable user is resolved from the code, so no
nickname is accepted.

Flow:

1. Validate the public request schema and NIP-49 structure.
2. Verify strict NIP-98: new-key NIP-01 signature, timestamp, canonical URL/method, raw-body
   SHA-256, and replay storage.
3. Atomically verify/redeem the code and enforce new-pubkey uniqueness.
4. In the same account transaction:
   - Revoke the previous active key with reason `recovery`.
   - Activate the new key as the user's single active v1 publishing key, with origin `recovery` in the
     key history.
   - Replace the stored `ncryptsec` backup.
   - Revoke all of the user's browser sessions and unused browser login codes, for both purposes.
   - Preserve the stable `user_id`, nickname, role, and game ownership.
   - Write the `recovery_redeem` [audit entry](./audit-log.md).
5. Attempt Mumble credential rotation with the new independent secret. Return the current
   identity and `voice_status` of `registered` or `pending`.
6. Clients show an admin-recovered-key warning and require confirmation before treating the new
   key as the expected author key, as defined in
   [key-rotation.md](./key-rotation.md#trusting-an-authors-key).

Historical releases keep their original signer and signatures. They are never re-signed or
rewritten during recovery. Compromised historical releases are handled through yanks.

A committed replacement returns `200` even if Mumble is unavailable. `voice_status=pending`
means voice rotation remains pending and an old Mumble credential may remain usable until that
rotation succeeds; the UI must not claim it was already invalidated.

## Generic non-enumerating errors

| Status | Error | Meaning |
|---|---|---|
| `400` | `invalid_request` | Public JSON/schema validation failed |
| `401` | `recovery_rejected` | Invalid nickname/code combination, code state, or NIP-98 rejection |
| `409` | `recovery_rejected` | New-key uniqueness, code race, or other account-state conflict |
| `429` | `rate_limited` | Recovery rate limit; use `Retry-After` |
| `503` | `recovery_unavailable` | Hub cannot complete the recovery operation |

The `401` and `409` bodies are identical. They never identify whether a nickname exists, which
code failed, whether a code was expired/used/revoked/wrong-kind, whether a pubkey exists, or
which account-state rule failed. No `404` nickname lookup is exposed.

The backup response contains `ncryptsec`; the replacement response never does. Neither response
returns recovery codes or Mumble plaintext secrets.

## Validation

Generate and validate structural request vectors and OpenAPI examples with:

```bash
uv sync --frozen
uv run python tools/generate_recovery_vectors.py
uv run python tools/generate_recovery_state_vectors.py
uv run python tools/validate_recovery_vectors.py
uv run python tools/validate_recovery_state.py
```

`recovery-v1.json` covers structural rejection. `recovery-state-v1.json` additionally covers
well-formed wrong codes, unknown nicknames, wrong user/kind, expiry boundaries, used/revoked
codes, sequential replay, concurrent redemption, NIP-98 failure, duplicate keys, voice-pending
success, browser session and login-code revocation, and final account/code mutations. Hub
integration tests must later prove the same state transitions against a real database and audit log.
