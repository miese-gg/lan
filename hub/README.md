# miese.gg Hub

The server of the miese.gg LAN platform, written in Go. It is one program with a SQLite database.

**Status:** early development. The hub starts, creates its database, and answers `GET /api/meta`. Accounts
and games will follow.

## Getting started

You need Go 1.27 or newer.

```bash
MIESE_PUBLIC_URL=http://localhost:8080 go run . serve
```

Then open <http://localhost:8080/api/meta>. Stop the hub with Ctrl+C.

| Command | Purpose |
|---|---|
| `go test ./...` | Run the tests |
| `go vet ./...` | Check the code |
| `CGO_ENABLED=0 go build -o hub .` | Build the single `hub` file |

## Settings

| Variable | Default | Meaning |
|---|---|---|
| `MIESE_PUBLIC_URL` | required | Exact address that clients use, such as `http://lanbox.local:8080` |
| `MIESE_MUMBLE_URL` | public host, port 64738 | Host and port of the voice server |
| `MIESE_LISTEN` | `:8080` | Local address and port |
| `MIESE_DATA_DIR` | `data/hub` | Folder for the database and game files |

Signed requests contain the public address. If it differs from what clients use, they cannot sign in.

## Structure

| Path | Content |
|---|---|
| `main.go` | Commands, start, and stop |
| `internal/config/` | Settings |
| `internal/store/` | Database and its numbered migrations |
| `internal/api/` | HTTP API |

Never change a migration that has been released; add a new one instead.

## Protocol

The API is defined in the separate `spec` repository. The hub must follow it exactly.
