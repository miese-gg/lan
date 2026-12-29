# Audit Log v1

The audit log shows admins who did what and when. This document defines its entries and supplements
`GET /api/v1/admin/audit` in [`openapi/hub-v1.yaml`](../openapi/hub-v1.yaml). The other contracts say when an entry is written.

The log is a plain, append-only record. It cannot be changed through the API or the panel. Someone who
controls the hub computer could still edit the database; that person is trusted. Releases are protected
separately by their authors' signatures.

## Entries

| Field | Meaning |
|---|---|
| `seq` | Number that increases with every entry; gaps have no meaning |
| `at` | Hub time of the change |
| `action` | One of the actions below |
| `actor_type` | `user`, `code` (someone redeemed a one-time code), or `host` (the hub itself or its command line) |
| `actor_user_id` | The acting user for `user`, otherwise `null` |
| `via` | `desktop` or `panel` for `user`, otherwise `null` |
| `details` | Exactly the fields listed for the action |

| Action | Actor | Details | Meaning |
|---|---|---|---|
| `invite_create` | `user`, `host` | `invite_id`, `role` | Invite created |
| `invite_revoke` | `user` | `invite_id` | Invite revoked |
| `invite_redeem` | `code` | `invite_id`, `user_id`, `role` | New account registered |
| `recovery_create` | `user`, `host` | `recovery_id`, `user_id`, `kind` | Recovery code created |
| `recovery_revoke` | `user`, `host` | `recovery_id`, `user_id` | Recovery code revoked, also by a newer one |
| `recovery_redeem` | `code` | `recovery_id`, `user_id`, `kind` | Backup fetched or lost key replaced |
| `key_rotate` | `user` | `user_id` | User replaced their own key |
| `browser_code_create` | `user`, `host` | `user_id`, `purpose` | Browser login code created |
| `browser_login` | `code` | `user_id`, `purpose` | Browser session started |
| `artifact_create` | `user` | `sha256` | Upload completed |
| `game_create` | `user` | `game_id` | Game created |
| `game_edit` | `user` | `game_id` | Title, description, or tags changed |
| `picture_set` | `user` | `game_id`, `sha256` | Picture set or replaced |
| `picture_remove` | `user` | `game_id` | Picture removed |
| `release_publish` | `user`, `host` | `game_id`, `release_id`, `version` | Release published; `host` only for [the client itself](../distribution/client.md) |
| `release_yank` | `user` | `game_id`, `release_id`, `reason` | Release withdrawn |
| `release_unyank` | `user` | `game_id`, `release_id` | Withdrawal of a release undone |
| `game_yank` | `user` | `game_id`, `reason` | Game withdrawn |
| `game_unyank` | `user` | `game_id` | Withdrawal of a game undone |
| `version_choose` | `user` | `game_id`, `version_rule`, `release_id` | Version rule changed; `release_id` is `null` for `newest` |

Later contracts may add actions. Clients show an unknown action by its name instead of hiding it.

## Rules

- An entry commits in the same transaction as its change. If either fails, neither is saved.
- Rejected requests, repeated requests that change nothing, reads, downloads, and
  [LAN sharing](../distribution/lan-sharing.md) write no entry.
- Entries never contain codes, passwords, key backups, session or CSRF tokens, Mumble secrets,
  Authorization headers, or IP addresses.
- Entries are never edited or deleted. There is no API for it.

## Reading

Only current admins can read the log, by desktop NIP-98 or an admin browser session.

- Entries are returned newest first. `limit` defaults to 50 and is at most 100.
- `before` returns only entries with a lower `seq`. `next_before` is the last returned `seq` if more matches
  exist, otherwise `null`.
- `action` matches one action. `user_id` matches the acting user or the user in `details`. Filters combine
  with AND.

`reason` and `version` are untrusted text and must be shown without executing HTML. The panel may be visible
to everyone in the room, so it shows the log only after an admin opens it. Clients should highlight
`recovery_create` and `recovery_redeem` with the kind `replace-key`, because they give control of an account.

## Errors

| Status | Error | Meaning |
|---|---|---|
| `400` | `invalid_request` | Invalid query |
| `401` | `authentication_required` | Missing or invalid NIP-98 key or browser session |
| `403` | `admin_required` | Not currently an admin |
| `429` | `rate_limited` | Request rate limit |
| `503` | `admin_unavailable` | Log cannot be read |

## Validation

```bash
uv sync --frozen
uv run python tools/generate_audit_log_vectors.py
uv run python tools/validate_audit_log.py
```
