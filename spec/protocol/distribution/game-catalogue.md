# Game Creation and Catalogue v1

This document supplements `POST /api/v1/games`, `GET /api/v1/games`, and
`GET /api/v1/games/{game_id}` in [`openapi/hub-v1.yaml`](../openapi/hub-v1.yaml). A game must exist before
[its first release](./release-publication.md) can be published.

All three endpoints require strict NIP-98 with an active key. Withdrawing (yanking) and choosing versions
are defined in [release-control.md](./release-control.md), editing and pictures in
[game-editing.md](./game-editing.md). Transferring ownership and browser-session access are separate contracts.

## Creation

Any registered user, member or admin, may create a game by sending `game_id`, `title`,
`description_md`, and `tags`.

- `game_id` is the public slug used in URLs and signed manifests.
- The owner is the stable user behind the NIP-98 key. A body naming an owner is invalid.
- Ownership belongs to the user, not the key, so it survives key rotation and recovery.
- A `game_id` is claimed permanently. Yanking a game does not release it, because old signed
  manifests still name it.
- `@miese-client` is reserved and cannot be created here. See [The client itself](#the-client-itself).
- Titles are not unique. Clients show the owner and `game_id` so that similar titles can be told
  apart.
- `tags` is a set. The hub stores and returns it sorted ascending by ASCII bytes.
- `title` and `description_md` are untrusted. Clients must render them without executing embedded
  HTML or scripts.

### Processing order

1. Validate active-key authentication and the request schema.
2. If `game_id` is unclaimed, commit the game and its audit event in one transaction.
3. If it is claimed, apply the retry rule below.

A new game has `next_version_seq: 1` and `latest_release: null`. It appears in the catalogue
immediately. A failed commit leaves no game, claim, or audit event.

### Retries and races

A request for a claimed ID returns the existing game with `200` when all of these hold:

- The authenticated user is the current owner.
- The game is not yanked.
- `title`, `description_md`, and the `tags` set equal the stored values exactly.

The response shows current state, which may already include releases. A retry writes no second
audit event. Every other request for a claimed ID receives `409 game_id_conflict` and leaves the
existing game unchanged.

Concurrent creations are decided by database uniqueness on `game_id`, not by check-then-insert.
One request creates the game; the others are evaluated by the retry rule.

## Reading one game

`GET /api/v1/games/{game_id}` also returns yanked games, with `yanked_at` set, so clients can warn
about existing installs. It also serves `@miese-client`.

- `next_version_seq` is one more than the highest sequence ever published, including yanked
  releases. It is a hint: publication still checks the sequence. See
  [Version names and sequence](#version-names-and-sequence).
- `latest_release` is the highest-sequence release that is not yanked, or `null`.
- `version_rule` and `selected_release` say which release clients offer. A new game starts with `newest`.
- `picture` describes the game's picture, or is `null`.
- `yanked_releases` lists withdrawn releases with their reasons.
- `owner.active_pubkey` is the owner's current key. Older releases may have another signer.

This response is **unsigned**, and `latest_release` is for display only. Before installing,
clients fetch the release and verify its manifest, signature, and signer against the author's
[key history](../auth/key-rotation.md#trusting-an-authors-key).

### Version names and sequence

`version` and `version_seq` in a release manifest have different owners:

- `version` is always the publisher's choice, such as `1.4.2` or `lan-2026.3`. The hub and client
  MUST NOT assign, suggest, or rewrite it. It only has to match the manifest schema and be unique
  within the game.
- `version_seq` is an internal counter that orders releases and prevents downgrades. The
  publishing client fills it in automatically from `next_version_seq` and signs it. Clients MUST
  NOT present it as the game's version or ask the publisher to choose it.

Release order comes only from `version_seq`, never from comparing `version` strings.

## The client itself

The client is distributed as the game `@miese-client`. The hub creates this entry together with the first
admin account, without an audit entry, and names that admin as its owner.

- Only current admins may [publish](./release-publication.md) to it, whoever the owner is.
- It cannot be edited or withdrawn as a whole, and it is never listed. Single releases can be withdrawn.
- A release contains the client for one or more of Windows, Linux, and macOS. Windows and Linux use `x86_64`.
  The macOS archive contains one client for both kinds of processors.

People without an account need the client first. The hub therefore also offers the current release, chosen as
described in [release-control.md](./release-control.md), without sign-in:

- `GET /download/windows`, `/download/linux`, and `/download/macos` return the archive of the release with its original bytes and
  a readable file name. They support `HEAD` and single ranges.
- `GET /install.sh` returns a script that installs the macOS client: it downloads the archive, compares its hash, and
  unpacks it. macOS blocks unsigned apps that a browser downloaded, but not those loaded this way.
- If there is none for that system, the hub answers `404`.

This is the only game file that can be loaded without an account.

## Listing

The catalogue contains every non-yanked game except `@miese-client`, in ascending ASCII order of
`game_id`. Filters combine with AND:

- `q` matches a substring of `title` or `game_id`. Both sides are compared after Unicode NFC, case
  folding, and NFC again. `q` is literal text with no wildcard syntax.
- `tag` matches one complete tag.

`after` returns only IDs strictly greater than its value; that ID need not exist. `limit` defaults
to 50 and is at most 100. `next_after` is the last returned ID if more matches exist, otherwise
`null`. Pages are not a snapshot: a game created during paging may be missed until the next
refresh.

Empty, repeated, or out-of-range parameters receive `400 invalid_request`. The NIP-98 `u` tag
covers the exact raw query string.

## Errors

| Status | Error | Meaning |
|---|---|---|
| `400` | `invalid_request` | Invalid body, path, or query |
| `401` | `authentication_required` | Missing, invalid, or revoked NIP-98 key |
| `404` | `game_not_found` | No game has this ID |
| `409` | `game_id_conflict` | ID is claimed and the retry rule does not apply |
| `429` | `rate_limited` | Request rate limit |
| `503` | `game_unavailable` | State cannot be read or committed; nothing partial is visible |

## Validation

```bash
uv sync --frozen
uv run python tools/generate_game_vectors.py
uv run python tools/generate_game_state_vectors.py
uv run python tools/validate_game_vectors.py
uv run python tools/validate_game_state.py
```
