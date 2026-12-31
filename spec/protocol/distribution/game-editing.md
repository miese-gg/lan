# Editing Games and Pictures v1

This document supplements these operations in [`openapi/hub-v1.yaml`](../openapi/hub-v1.yaml):

- `PUT /api/v1/games/{game_id}`: change title, description, tags, and players.
- `PUT` and `DELETE /api/v1/games/{game_id}/picture`: set or remove the picture.
- `POST /api/v1/games/{game_id}/screenshots` and `DELETE /api/v1/games/{game_id}/screenshots/{sha256}`: add or remove
  a screenshot.
- `GET /api/v1/pictures/{sha256}`: load a picture or screenshot.

None of this is part of a signed release. A hub could therefore show another title or picture, but never
another game. The `game_id`, the owner, and published releases cannot be edited.

## Who may do what

The game's current owner may edit it, and admins may edit every game. Requests use strict NIP-98. Every active
member may load pictures. `@miese-client` cannot be edited. Withdrawn games can be edited, for example to explain what happened.

## Title, description, tags, and players

The request always contains the first three fields and replaces the old values. `players` keeps its value if it is
missing. The rules for each field are the same
as for [creation](./game-catalogue.md#creation), and `tags` is sorted in the same way. If nothing changes, the
hub returns `200` without an audit event.

## Pictures

A game has one picture or none. `picture` in the game response is `null` or contains `sha256`, `mime`, and
`size`.

The request body is the image itself:

- `Content-Type` is `image/jpeg` or `image/png`, and the content must be a complete image of that type.
- It has at most 2 MiB (2097152 bytes) and at most 1920 by 1080 pixels, and at least 1 by 1.
- Clients should send 16:9 images and MUST remove metadata such as the place where a photo was taken.
- Animated PNG is treated as its first image. Other types, such as SVG, are rejected because they can contain
  programs.

The hub decodes the image completely before it stores it. Setting the same picture again returns `200` without an
audit event. A picture that no game uses any longer, also not as a screenshot, is deleted.

`GET /api/v1/pictures/{sha256}` returns the exact bytes with their type, `Cache-Control: private, immutable`, and
`X-Content-Type-Options: nosniff`. Clients compare the hash before they show a picture, and may keep it. If a
picture cannot be loaded, they show the game's initials instead.

## Screenshots

A game also has up to 6 screenshots. `screenshots` in the game response lists them like `picture`, in the order in
which they were added. Hubs from before this rule leave the field out, which means none.

The same rules apply as for the picture. One request adds one screenshot at the end; adding one that the game
already has changes nothing. A seventh receives `409 screenshots_full`. Removing one that the game doesn't have returns
`200` without an audit event.

## Transactions

Every change commits with its [audit entry](../auth/audit-log.md) in one transaction and is then announced as
`game_changed`. The last of two simultaneous changes wins; both appear in the audit log.

## Errors

| Status | Error | Meaning |
|---|---|---|
| `400` | `invalid_request` | Invalid fields or path |
| `401` | `authentication_required` | Missing or invalid NIP-98 key |
| `403` | `game_ownership_rejected` | Neither the owner nor an admin |
| `404` | `game_not_found`, `picture_not_found` | Unknown ID or hash |
| `409` | `screenshots_full` | The game already has 6 screenshots |
| `413` | `picture_too_large` | More than 2 MiB |
| `422` | `picture_invalid` | Not a complete JPEG or PNG image, wrong type, or too many pixels |
| `429` | `rate_limited` | Request rate limit |
| `503` | `game_unavailable` | State cannot be read or committed; nothing partial is visible |

## Validation

```bash
uv sync --frozen
uv run python tools/generate_game_editing_vectors.py
uv run python tools/validate_game_editing.py
```
