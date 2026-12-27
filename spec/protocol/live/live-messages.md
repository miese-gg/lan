# Live Messages v1

Clients open a WebSocket at `/ws/v1` to learn about changes immediately. The hub only says **what** changed.
Clients then read the current state through the normal API, so a missed message does no harm.

## Connecting

The connection starts with a normal `GET /ws/v1` WebSocket upgrade.

- **Desktop:** strict NIP-98 with an active key, method `GET`, and no `payload` tag. The `u` tag uses the
  `http` or `https` form of the address, for example `http://lanbox.local:8080/ws/v1`, never `ws` or `wss`.
- **Browser:** a member or admin session cookie and an exact canonical `Origin`, as defined in
  [browser-sessions.md](../auth/browser-sessions.md). No CSRF token is needed.

If an `Authorization` header is present, only NIP-98 is checked and cookies are ignored. Credentials never
appear in the URL. All connections receive the same messages. A user may have up to 5 connections; another
one is refused with `429`.

The hub starts collecting messages for a connection before it answers the upgrade. A client that connects
first and then reads the current state therefore misses nothing.

## Messages

Each message is one JSON object in a text frame:

```json
{"type": "game_changed", "game_id": "quake-iii"}
```

`game_changed` is sent after a game was created or edited, its picture changed, a release was published, a release or game was withdrawn or
restored, or the version rule changed. It includes `@miese-client`. The client reads
`GET /api/v1/games/{game_id}` if it currently shows the game or has it installed.

- Messages are sent only after the change has been committed. Requests that change nothing send nothing.
- Several changes to one game may be combined into one message. Order has no meaning.
- Messages contain no details, names, or secrets.
- Clients ignore unknown types and unknown fields. Later contracts, such as chat, add their own types.

Clients send no messages in v1. The hub closes a connection that does with code `1008`.

## Closing

| Code | Meaning | Client reaction |
|---|---|---|
| `1001` | Hub is stopping | Reconnect |
| `1008` | Client sent a message | Do not reconnect automatically |
| `1013` | Client reads too slowly; messages were dropped | Reconnect |
| `4401` | Key was replaced, or the browser session ended or expired | Sign in again, then connect |

The hub closes affected connections with `4401` as soon as a key is replaced or a session is revoked or
expires. The hub sends a WebSocket ping every 60 seconds and drops a connection that does not answer within
30 seconds.

## Staying connected

1. Connect, then read the state of installed games and of the visible page. Do the same after every reconnect.
2. After a lost connection, wait 1 second and double the wait after each failure, up to 60 seconds. Vary each
   wait randomly by up to 20 percent. Sign a new NIP-98 event for every attempt.
3. After `401`, do not retry automatically with the same key or session.
4. While no connection is possible but the API works, read installed games at most every 5 minutes instead.

An open connection is idle almost all the time and replaces regular checking. Clients keep one connection and
show no notification windows while a game started from the client is running.

## Errors before the connection opens

| Status | Error | Meaning |
|---|---|---|
| `400` | `invalid_request` | Not a valid WebSocket upgrade |
| `401` | `authentication_required` | Missing or invalid NIP-98 key or browser session |
| `403` | `browser_request_rejected` | Missing or wrong browser Origin |
| `429` | `rate_limited` | Too many connections or attempts |
| `503` | `live_unavailable` | Live messages are unavailable; the API may still work |

## Validation

```bash
uv sync --frozen
uv run python tools/generate_live_messages_vectors.py
uv run python tools/validate_live_messages.py
```
