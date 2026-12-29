# Admin Users, Invites, and Recovery Codes v1

This document covers how admins find users and how they create, list, and revoke invite and
recovery codes. It supplements these operations in [`openapi/hub-v1.yaml`](../openapi/hub-v1.yaml):

- `GET /api/v1/admin/users`
- `POST /api/v1/admin/invites`
- `GET /api/v1/admin/invites`
- `POST /api/v1/admin/invites/{invite_id}/revoke`
- `POST /api/v1/admin/recovery-codes`
- `POST /api/v1/admin/recovery-codes/{recovery_id}/revoke`

Redeeming codes is defined in [registration.md](./registration.md) and
[recovery.md](./recovery.md). Changing a user's role is a separate contract.

## Who may do what

Every request requires a user whose **current** role is `admin`, checked on each request. There
are two ways to authenticate:

- **Desktop:** strict NIP-98 with the admin's active key.
- **Panel:** an admin browser session, as defined in [browser-sessions.md](./browser-sessions.md).
  Mutations also require CSRF and Origin checks.

The admin panel can run on an unattended kiosk screen. A person who walks up to it must not be able
to take over an account or become an admin. The panel therefore has fewer rights:

| Operation | Desktop | Panel |
|---|---|---|
| List users | Yes | Yes |
| Create, list, and revoke member invites | Yes | Yes |
| List and revoke admin invites | Yes, without the code | Yes, without the code |
| Create an admin invite | Yes | No |
| Create a recovery code of either kind | Yes | No |
| Revoke a recovery code | Yes | Yes |

The hub enforces this table. Hiding a button in the panel is not sufficient. A forbidden panel
request receives `403 admin_desktop_required` and changes nothing.

Loopback or kiosk origin never grants any rights. The kiosk must not offer a way to a terminal.

## Host commands

Someone with command-line access to the hub host controls the hub and its database and is trusted.
These commands are not available through the API.

- `hub create-admin <nickname>` prints a single-use admin invite. It creates the first admin and
  can be run again later to add another. The nickname is a label for the invite; the user still
  registers normally and creates their own key. No default account or password exists.
- `hub recover-admin <nickname>` prints a `replace-key` recovery code for an **existing** account
  whose role is `admin`. Redeeming it keeps the user ID, role, and game ownership. The command
  refuses unknown nicknames and non-admin accounts.
- `hub kiosk` prints the link to the [kiosk screen](#invites-on-the-kiosk-screen).

Codes from host commands follow the lifetime, storage, and audit rules below. The audit event
records the host as the actor instead of a user.

## Common code rules

- Codes come from a cryptographically secure random generator.
- Codes are single-use. Expiry is an exclusive upper bound: `now < expires_at`.
- Codes never appear in logs, audit data, URLs of API calls, or error responses.
- Each code has a separate opaque ID for listing, revocation, and audit. The ID grants nothing.
- Creation, revocation, and redemption each commit with their audit event in one transaction. A
  failed commit leaves no usable code and no state change.

## Invites

A create request contains the `role` (`member` or `admin`) and optionally `expires_in_seconds`.
The lifetime defaults to 24 hours, with a minimum of 5 minutes and a maximum of 7 days. The role
is fixed in the invite and given to the account at registration. The code needs at least 50 bits
of randomness.

| | Member invite | Admin invite |
|---|---|---|
| Stored by the hub | Retrievable, for the kiosk display | Hash only |
| Returned at creation | Yes | Yes |
| Returned when listed | Only while open | Never |

Creation is not idempotent: a repeated request creates another invite. After an unclear failure,
an admin can find and revoke the extra invite in the list.

### Invites on the kiosk screen

The hub may show one open member invite on a screen at the party, so that people can join without
an admin.

- The screen opens only with a secret link from the host command `hub kiosk`. A new link replaces
  the previous one. The link shows the screen and grants nothing else.
- The hub creates the invite itself, with the host as the actor. It shows another one as soon as the
  invite is used, revoked, or valid for less than an hour.
- Invites created by admins never appear there.

### Listing invites

Invites are listed newest first. Each entry has its ID, role, creator, timestamps, the account that
used it, and one status:

- `used` if it was redeemed;
- otherwise `revoked` if it was revoked;
- otherwise `expired` once `now >= expires_at`;
- otherwise `open`.

A `status` filter is optional.

## Recovery codes

A create request contains the stable `user_id` and the `kind`, `fetch-backup` or `replace-key`.
A nickname is not accepted. The client shows the nickname and asks the admin to confirm the user
first, because a `replace-key` code gives control of that account to whoever redeems it.

- The lifetime is always 15 minutes.
- The code needs at least 80 bits of randomness.
- The code is returned once at creation. The hub stores only its hash, and it cannot be shown
  again.
- Creating a code revokes every earlier unused code of **either kind** for the same user, in the
  same transaction. Each user therefore has at most one open recovery code, even when admins
  create codes concurrently.
- An admin may create a code for any user, including another admin.

An admin should pass the code on only after confirming the person's identity outside the hub.
Clients highlight the creation of a `replace-key` code in the [audit log](./audit-log.md).

## Revocation

Revoking an open or expired code marks it revoked. Repeating the revocation returns the same
result with `200` and writes no second audit event. A redeemed code cannot be revoked and receives
`409 code_already_used`; revocation never undoes an account or a recovery.

Revocation and redemption of the same code are linearized, so exactly one of them wins.

## Listing users

Users are listed in ascending `user_id` order. Each entry has the user ID, nickname, role, active
public key, creation time, and last-seen time. An optional `q` matches a nickname substring with
the same comparison as nickname uniqueness: NFC plus case folding.

The response never contains `ncryptsec` backups, session data, or Mumble credentials.

## Paging

Both lists accept `limit`, which defaults to 50 and is at most 100, and `after`, the ID of the last
entry on the previous page. `next_after` is `null` on the last page.

## Errors

| Status | Error | Meaning |
|---|---|---|
| `400` | `invalid_request` | Invalid body, path, or query |
| `401` | `authentication_required` | Missing or invalid NIP-98 key or browser session |
| `403` | `browser_request_rejected` | Panel request failed the CSRF or Origin check |
| `403` | `admin_required` | Authenticated user is not currently an admin |
| `403` | `admin_desktop_required` | Operation is not allowed from the panel |
| `404` | `user_not_found`, `invite_not_found`, `recovery_code_not_found` | Unknown ID |
| `409` | `code_already_used` | Code was redeemed and cannot be revoked |
| `429` | `rate_limited` | Request rate limit |
| `503` | `admin_unavailable` | State cannot be read or committed; nothing partial is visible |

The role check comes before any lookup, so only admins can learn whether an ID exists.

## Validation

```bash
uv sync --frozen
uv run python tools/generate_admin_codes_vectors.py
uv run python tools/generate_admin_codes_state_vectors.py
uv run python tools/validate_admin_codes_vectors.py
uv run python tools/validate_admin_codes_state.py
```
