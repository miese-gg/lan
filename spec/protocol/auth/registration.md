# Invite Registration and Current Identity v1

This document supplements the normative operations and schemas in [`openapi/hub-v1.yaml`](../openapi/hub-v1.yaml) for:

- `POST /api/v1/auth/register`
- `GET /api/v1/auth/me`

Recovery and browser sessions are separate contracts. Creating and revoking invites is defined in
[admin-codes.md](./admin-codes.md).

## Registration request

The request body contains exactly:

| Field | Purpose | Handling |
|---|---|---|
| `invite_code` | Single-use, unexpired invite capability | Write-only; never logged |
| `pubkey` | New x-only secp256k1 key, lowercase hex | Must sign the registration NIP-98 event |
| `nickname` | Human display name | NFC + case-fold uniqueness; original display form retained |
| `ncryptsec` | NIP-49 encrypted private-key backup | Write-only; never logged or returned by `/auth/me` |
| `mumble_secret` | Independent 32-byte base64url secret | Write-only; used in memory for voice registration/rotation |

The Mumble secret is 32 bytes encoded as 43 unpadded base64url characters. It must be generated
with a cryptographically secure random generator and must not equal the NIP-49 password.

The OpenAPI request uses the official NIP-49 decryption test vector and its matching x-only
pubkey. That keypair and all invite/Mumble examples are synthetic test material and must never
be used for real accounts.

## Nicknames

A nickname has 1 to 32 Unicode code points. It must not contain `@`, `/`, `\`, whitespace, or characters that
nobody can see, because two different names could otherwise look identical. Forbidden are:

- the categories Cc, Cf, Cs, Co, Zs, Zl, and Zp; and
- the blank characters U+034F, U+115F, U+1160, U+17B4, U+17B5, U+180B to U+180D, U+180F, U+2065, U+2800, U+3164,
  U+FE00 to U+FE0F, U+FFA0, U+FFF0 to U+FFF8, and U+E0000 to U+E0FFF.

This also excludes emoji that are combined from several characters. Simple emoji are allowed. The OpenAPI pattern
covers only a part of these rules. A violation is an `invalid_request`.

## Key backups

An `ncryptsec` is lowercase bech32 (not bech32m) with the prefix `ncryptsec` and exactly 91 bytes:

- version byte `0x02`;
- `LOG_N` from 16 to 22, because lower values make passwords easy to guess and higher ones need more than 4 GiB of
  memory;
- 16 bytes salt, 24 bytes nonce, one key-security byte from 0 to 2, and 48 bytes ciphertext.

Anything else is an `invalid_request`. The same rules apply to lost-key replacement and key rotation.

## Registration flow

1. **Public request validation:** reject malformed JSON, unexpected fields, invalid encodings,
   and schema violations as `invalid_request`. Do not echo secret values or detailed validation
   errors.
2. **New-key NIP-98 verification:** apply the strict NIP-98 profile with endpoint policy
   `registration` and key state `new_key`. This includes NIP-01 event/signature verification,
   timestamp, canonical URL/method, exact raw-body SHA-256, and replay storage.
3. **Invite verification:** require a single-use, unexpired, unredeemed invite. A valid new key
   does not bypass the invite.
4. **Backup structure:** validate the [structure and parameters](#key-backups) before
   storing `ncryptsec`. The hub cannot decrypt the backup or prove from it that the encrypted
   private key corresponds to `pubkey`; the client must verify that correspondence locally
   before registration. NIP-98 proves possession of `pubkey`'s private key.
5. **Atomic account commit:** in one database transaction, redeem the invite and create the
   stable user, active `user_keys` row, `ncryptsec` backup, and audit row. Nickname uniqueness
   uses NFC plus case-fold comparison; public-key uniqueness is exact. Database uniqueness
   violations are conflicts, not partially created accounts.
6. **Best-effort voice registration:** pass the Mumble secret to voicebridge in memory. Do not
   persist its plaintext in `hub.db` or logs. If voice is unavailable, commit/return the account
   with `voice_status=pending`; voice failure is not a reason to roll back a committed user.
7. **Client keychain:** the client stores private-key and Mumble credentials locally and retries
   Mumble rotation if voice registration was pending.

Registration and NIP-98 replay/audit transactions must avoid recording invite codes, Mumble
secrets, passwords, or credential-bearing deep links in logs.

## Responses and non-enumerating errors

A successful `201` returns the stable identity and `voice_status` of `registered` or `pending`.
It never returns `ncryptsec`, `mumble_secret`, invite codes, or private-key material.

| Status | Error | Meaning |
|---|---|---|
| `400` | `invalid_request` | Public JSON/schema validation failed |
| `401` | `registration_rejected` | NIP-98 or invite authentication/rejection |
| `409` | `registration_rejected` | Nickname, pubkey, invite-race, or other state conflict |
| `429` | `rate_limited` | Authentication/registration rate limit; use `Retry-After` |
| `503` | `registration_unavailable` | Hub cannot commit registration |

The `401` and `409` bodies intentionally have the same generic error. They do not identify the
invite state, rejected field, existing nickname, existing pubkey, or which uniqueness check
failed. Status codes distinguish only broad rejection classes; they must not be augmented with
per-field details that enable account or invite enumeration.

Voice unavailability after a successful account commit returns `201` with `voice_status=pending`,
not `503`.

## Current identity

`GET /api/v1/auth/me` requires strict NIP-98 with an ordinary `active` member key. It returns:

- Stable opaque `user_id`
- Currently active `active_pubkey`
- Display `nickname`
- Current `role` (`member` or `admin`)

Revoked, historical, unknown, or otherwise inactive keys receive generic
`authentication_required`. The response contains no backup, invite, recovery, browser-session,
or Mumble secret material.

## Validation

Structural request vectors and all OpenAPI examples are checked with:

```bash
uv sync --frozen
uv run python tools/generate_registration_vectors.py
uv run python tools/validate_registration_vectors.py
```

The vectors cover valid official NIP-49/Unicode examples and rejection of missing invites,
uppercase keys, invalid `ncryptsec`, wrong Mumble-secret lengths, invalid nicknames, invisible characters,
unsupported backup parameters, unexpected
plaintext-password fields, and short invites. Full invite, NIP-98, NIP-49 decryption, account
uniqueness, and voice behavior require their own integration tests.
