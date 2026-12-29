# miese.gg Hub

The server of the miese.gg LAN platform, written in Go. It is one program with a SQLite database.

**Status:** early development. Accounts and games work, from uploading and publishing to editing and withdrawing.
Admins manage invites and games, and see all users, in the desktop client. Recovery, live messages, LAN sharing, and reading
the audit log will follow.

**Setting up a LAN party?** Follow [deploy/README.md](deploy/README.md), which uses Docker.

## Getting started

You need Go 1.27 or newer.

```bash
MIESE_PUBLIC_URL=http://localhost:8080 go run . serve
```

Then open <http://localhost:8080>. Stop the hub with Ctrl+C.

To create the first admin, use the same settings and print an invite:

```bash
MIESE_PUBLIC_URL=http://localhost:8080 go run . create-admin <nickname>
```

`go run . kiosk` prints the secret link for the screen that shows the address and an invite code to everyone.

| Command | Purpose |
|---|---|
| `go test ./...` | Run the tests |
| `go vet ./...` | Check the code |
| `CGO_ENABLED=0 go build -o hub .` | Build the single `hub` file |

`make` lists shorter names for these and more, such as `make run` and `make test`.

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
| `internal/store/` | Database with its numbered migrations, and stored files |
| `internal/nip98/`, `internal/nip49/` | Checks of signed requests and of key backups |
| `internal/manifest/` | Checks of signed release manifests |
| `internal/nickname/`, `internal/strictjson/` | Nickname rules and strict JSON reading |
| `internal/api/` | HTTP API, and the start page and kiosk screen in `pages/` |
| `Dockerfile`, `compose.yaml`, `deploy/` | Running the hub on the LAN laptop |
| `protocol/` | Pinned test vectors from the `spec` repository |

In the data folder, `hub.db` is the database, `artifacts/` holds complete files named by their SHA-256, and
`uploads/` holds unfinished ones. Only one running hub may use a data folder.

Never change a migration that has been released; add a new one instead.

## Font

The pages include [JetBrains Mono](https://github.com/JetBrains/JetBrainsMono) under the SIL Open Font License. The
license text is in `internal/api/pages/assets/`.

## Protocol

The API is defined in the separate `spec` repository, and the hub must follow it exactly. `protocol/` holds
pinned copies of the shared test vectors; `source.json` records the commit they came from. Do not edit them by
hand. To move to a newer committed version:

```bash
go run ./protocol/update <path to the spec repository>
```
