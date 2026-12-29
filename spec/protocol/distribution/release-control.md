# Withdrawing Releases and Choosing Versions v1

This document covers withdrawing ("yanking") releases and games, and choosing the version of a game that
players should use. It supplements these operations in [`openapi/hub-v1.yaml`](../openapi/hub-v1.yaml):

- `POST` and `DELETE /api/v1/releases/{release_id}/yank`
- `POST` and `DELETE /api/v1/games/{game_id}/yank`
- `PUT /api/v1/admin/games/{game_id}/version`

All of them return the resulting game. Releases of the client itself (`@miese-client`)
can be withdrawn by admins; its game cannot be withdrawn or given a version rule. See [client.md](./client.md).

## Who may do what

| Operation | Game owner, desktop | Admin, desktop | Admin, panel |
|---|---|---|---|
| Withdraw a release | Own games | Yes | Yes |
| Withdraw a game | No | Yes | Yes |
| Undo a withdrawal | No | Yes | No |
| Choose a version | No | Yes | Yes |

Desktop requests use strict NIP-98 with an active key. Panel requests use an admin browser session with
CSRF and Origin checks, as defined in [browser-sessions.md](../auth/browser-sessions.md). Roles and
ownership are checked on every request. The panel can run on an unattended kiosk, so it cannot bring back
something that was withdrawn; it receives `403 admin_desktop_required`.

## Withdrawing

A withdrawal needs a `reason` of 1 to 500 characters, which members can read. It is untrusted plain text.

A withdrawn release, and every release of a withdrawn game:

- MUST NOT be installed anew by clients.
- Is no longer listed for [LAN sharing](./lan-sharing.md), unless another available release uses the same
  artifact.
- Stays installed and playable where it already is, with a warning that shows the reason. Withdrawing never
  deletes or downgrades an installation.
- Stays downloadable from the hub, so that an existing installation can be repaired.

The manifest, signature, sequence, and version name of a release never change. A withdrawn game leaves the
catalogue list, and nothing can be published to it. Its `game_id` stays claimed.

Withdrawing something again returns the current state with `200` and keeps the first reason. Undoing
something that is not withdrawn also returns `200`. Neither writes an audit event.

## Choosing a version

Each game has one `version_rule`:

| Rule | Offered release | Players with another version |
|---|---|---|
| `newest` | `latest_release` | Are offered newer releases |
| `recommended` | `selected_release` | May keep playing |
| `required` | `selected_release` | Must switch before playing |

An admin sends `release_id` and `required`. A `release_id` of `null` returns to `newest`; `required` must
then be `false`. The release must belong to the game, and neither may be withdrawn. Publishing a new release
does not change the choice. Repeating the current choice returns `200` without an audit event.

Withdrawing the selected release returns the game to `newest` in the same transaction. Undoing that
withdrawal does not restore the choice. Withdrawing the whole game keeps the choice.

Choosing a version never changes signatures or trust. Clients verify the offered release and its
[author key](../auth/key-rotation.md#trusting-an-authors-key) as usual.

## Client behaviour

For an installed game, the client decides as follows:

1. If the hub cannot be reached, the installed version can be played. Earlier hub information never blocks it.
2. If the game is withdrawn, the installed version can be played, with a warning. Nothing is offered, and the
   version rule does not apply.
3. If the rule is `required` and another version is installed, the client offers the selected release and does
   not start the game until the player has switched.
4. Otherwise the game can be played. The offered release is shown as an update if it is newer than the
   installed one, or if the installed one is withdrawn.

If the offered release has no build for the player's system, nothing is offered and rule 3 does not apply. The
client shows that the required version is not available for this system.

The client never switches versions without the player's action. If the offered release is older than the
installed one, it first warns that saved games may not be compatible.

`yanked_releases` in the game response lists all withdrawn releases, so one request per installed game is
enough to find warnings, updates, and required versions.

## Transactions and audit

Every change commits with its [audit entry](../auth/audit-log.md) in one transaction. The event records the actor, the game, the
release if there is one, and the reason or chosen rule. Changes to one game, including publication, are
serialized. A release that is withdrawn while an admin selects it is therefore either rejected or removed from
the choice.

## Errors

| Status | Error | Meaning |
|---|---|---|
| `400` | `invalid_request` | Invalid body or path |
| `401` | `authentication_required` | Missing or invalid NIP-98 key or browser session |
| `403` | `release_ownership_rejected` | Neither the game's owner nor an admin |
| `403` | `admin_required` | Not currently an admin |
| `403` | `admin_desktop_required` | Not allowed from the panel |
| `403` | `browser_request_rejected` | Panel request failed the CSRF or Origin check |
| `404` | `game_not_found`, `release_not_found` | Unknown ID |
| `409` | `release_game_mismatch` | Selected release belongs to another game |
| `409` | `release_state_rejected` | Selected release or its game is withdrawn |
| `429` | `rate_limited` | Request rate limit |
| `503` | `game_unavailable` | State cannot be read or committed; nothing partial is visible |

## Validation

```bash
uv sync --frozen
uv run python tools/generate_release_control_vectors.py
uv run python tools/validate_release_control.py
```
