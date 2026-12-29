# Browser Login Codes and Sessions v1

This document supplements [`openapi/hub-v1.yaml`](../openapi/hub-v1.yaml) for browser login-code issuance, exchange,
and logout. Desktop API calls continue to use strict NIP-98. Private keys and `ncryptsec`
decryption never enter the browser.

## One-time browser codes

An authenticated desktop client calls `POST /api/v1/auth/browser-codes` with no body or
`{purpose: "member"}`. Admins may also request `{purpose: "admin"}` while their current role
is admin. A member cannot mint an admin code.

Codes:

- Are independent 32-byte secrets encoded as 43 unpadded base64url characters.
- Are bound to stable user ID and `member`/`admin` purpose.
- Expire after five minutes using `now < expires_at`; equality is expired.
- Are single-use and stored only as hashes with state/timestamps.
- Are returned once and never logged.

Issuing a code commits the code and its audit event in one transaction. The event records the user
and purpose, never the code.

Admin purpose is checked against the **current role at issuance and exchange**. A role downgrade
before exchange rejects the code without redeeming it. The host CLI `hub browser-login` can
bootstrap codes outside this API after host-admin authentication.

## Exchange

`POST /api/v1/auth/browser/exchange` is public (`security: []`) but requires an exact canonical
`Origin` header. The request contains only `code`; the code itself determines user and purpose.

The hub atomically:

1. Validates Origin, schema, rate limit, code kind/user/purpose, expiration, and unused state.
2. Redeems the code.
3. Generates independent session and CSRF secrets.
4. Stores only their hashes in `browser_sessions` and writes the audit event.
5. Returns the identity, session expiry, CSRF token, and a purpose-matched `Set-Cookie` header.

A commit/creation failure returns `browser_auth_unavailable` and redeems nothing. Sequential
reuse receives `401 browser_auth_rejected`; a concurrent exchange loser receives `409` with the
same generic body. Well-formed unknown codes, expired/used/revoked codes, and role-purpose
mismatches never reveal which rule failed.

The plaintext session token is returned only in `Set-Cookie`, never in JSON. The CSRF token is
separate and is returned to the browser for in-memory use; server-rendered pages may embed it
in a meta tag or hidden form field. Do not persist it in localStorage.

## Cookie profile

Session tokens are independent 32-byte base64url secrets. Only hashes are stored. Sessions have
an eight-hour absolute expiry with no sliding renewal.

| Deployment | Member cookie | Admin cookie |
|---|---|---|
| Plain trusted-LAN HTTP | `miese_member_session` | `miese_admin_session` |
| HTTPS | `__Host-miese_member_session` | `__Host-miese_admin_session` |

Every cookie has:

- `HttpOnly`
- `SameSite=Strict`
- No `Domain` attribute (host-only)
- `Path=/`
- `Max-Age=28800`

HTTPS cookies additionally have `Secure`. Plain HTTP cookies must not use `Secure` or the
`__Host-` prefix, because that prefix requires a secure origin. The kiosk must not rely on
localhost exceptions.

Member sessions can authenticate member browser surfaces. In the browser, admin APIs require an
admin session and a current admin role; a member session never substitutes for one. Desktop
clients call admin APIs with NIP-98 and a current admin role instead. Some admin operations are
desktop-only because the panel can run on an unattended kiosk; see
[admin-codes.md](./admin-codes.md). If both cookies exist, a
valid admin session takes precedence for admin-only operations and browser WebSocket selection.
Role/revocation state is checked on every request, not only at login.

## CSRF and Origin

Every cookie-authenticated mutation requires both:

- `X-Miese-CSRF` matching the session's independent CSRF secret, compared using its hash.
- `Origin` exactly equal to the canonical hub origin's scheme, host, and port.

Wrong, missing, or `null` Origin values are rejected. NIP-98 desktop requests do not use browser
CSRF tokens. Cookie-authenticated GETs rely on SameSite, SOP, and the absence of permissive CORS;
sensitive CSRF material is never exposed through a public GET.

Browser WebSockets use the same-origin session cookie and always require a valid canonical
Origin. Browser WebSocket clients do not attach NIP-98 headers; desktop WebSockets do. See
[live-messages.md](../live/live-messages.md).

## Logout

`POST /api/v1/auth/browser/logout` requires a valid session, CSRF token, and Origin. It atomically
revokes that session and expires the cookie matching its purpose with `Max-Age=0`. CSRF/Origin
failure leaves the session active. Logout does not revoke NIP-98 user keys or other sessions.

[Lost-key replacement](./recovery.md#replacing-a-lost-key) revokes all of the user's sessions and
unused login codes, for both purposes, in the same transaction that activates the new key.

## Errors

| Status | Error | Meaning |
|---|---|---|
| `400` | `invalid_request` | Public JSON/schema validation failed |
| `401` | `browser_auth_rejected` | Generic code or session rejection |
| `403` | `browser_request_rejected` | Generic Origin, CSRF, or purpose-role rejection |
| `409` | `browser_auth_rejected` | Concurrent code exchange conflict; same body as other auth failures |
| `429` | `rate_limited` | Browser auth rate limit |
| `503` | `browser_auth_unavailable` | Session/code state could not be committed; no redemption |

Responses never distinguish unknown codes, expiry, use, revocation, wrong purpose, role changes,
or which account owns a code.

## Validation

Structural and stateful browser-auth vectors are checked with:

```bash
uv sync --frozen
uv run python tools/generate_browser_auth_vectors.py
uv run python tools/generate_browser_auth_state_vectors.py
uv run python tools/validate_browser_auth_vectors.py
uv run python tools/validate_browser_auth_state.py
```

The stateful suite additionally covers wrong codes, expiry/replay/races, role changes, cookie
profiles, CSRF/Origin rejection, logout revocation, and code/session commit atomicity.
