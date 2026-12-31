# miese.gg Hub

The server of the miese.gg LAN platform, written in Go. It is one program with a SQLite database.

**Status:** early development. Accounts and games work, from uploading and publishing to editing and withdrawing.
Admins manage invites and games, and see all users, in the [client](../client/README.md). Recovery, live messages, LAN
sharing, reading the audit log, and voice will follow.

**Setting up a LAN party?** Follow [deploy/README.md](deploy/README.md), which uses Docker.

## Getting started

You need [Go](https://go.dev/dl/) 1.27 or newer.

```bash
make run
```

Then open <http://localhost:8080>. Stop the hub with Ctrl+C. If you have
[built the client](../client/README.md#building-a-version-for-everyone), the hub offers it there.

While the hub is running, these commands in a second terminal print an invite for the first admin, and the secret link
for the screen that shows everyone the address and an invite code:

```bash
make admin NAME=<nickname>
make kiosk
```

Both must use the same data folder as the running hub. If you start it with `MIESE_DATA_DIR=/tmp/hub make run`, also
use `MIESE_DATA_DIR=/tmp/hub make kiosk`. The commands print the folder they used.

| Command | Purpose |
|---|---|
| `make test` | Check the code and licenses, and run the tests |
| `make build` | Build the single `hub` file |

`make` lists all commands.

## Settings

| Variable | Default | Meaning |
|---|---|---|
| `MIESE_PUBLIC_URL` | required | Exact address that clients use, such as `http://lanbox.local`. The default port 80 is left out |
| `MIESE_MUMBLE_URL` | public host, port 64738 | Host and port of the voice server, which clients don't use yet |
| `MIESE_LISTEN` | `:8080` | Local address and port |
| `MIESE_DATA_DIR` | `data/hub` | Folder for the database and game files |
| `MIESE_CLIENT_DIR` | none; `/client` in the Docker image | Folder with the client that the hub signs and offers: a file `VERSION`, and `windows.zip`, `linux.tar.gz`, `macos.tar.gz`, or some of them |

Signed requests contain the public address. If it differs from what clients use, they cannot sign in.

## Structure

| Path | Content |
|---|---|
| `main.go` | Commands, start, and stop |
| `internal/config/` | Settings |
| `internal/store/` | Database with its numbered migrations, and stored files |
| `internal/nip98/`, `internal/nip49/` | Checks of signed requests and of key backups |
| `internal/manifest/` | Checks of signed release manifests, and signing the client |
| `internal/builtin/`, `internal/semver/` | Reading the client that a hub contains, and comparing its version |
| `internal/nickname/`, `internal/strictjson/` | Nickname rules and strict JSON reading |
| `internal/api/` | HTTP API, and the start page and kiosk screen in `pages/` |
| `Dockerfile`, `compose.yaml`, [`deploy/`](deploy/README.md) | Running the hub with Docker as the LAN hub |
| `licenses/` | Tool that collects the licenses of all included software |

In the data folder, `hub.db` is the database, `artifacts/` holds complete files named by their SHA-256, and
`uploads/` holds unfinished ones. Only one running hub may use a data folder.

Never change a migration that has been released; add a new one instead.

## Font

The pages include [JetBrains Mono](https://github.com/JetBrains/JetBrainsMono) under the
[SIL Open Font License](internal/api/pages/assets/JetBrainsMono-OFL.txt).

## Protocol

The API is defined in [`spec/protocol`](../spec/protocol/README.md), and the hub must follow it exactly. The tests read
the shared [test vectors](../spec/protocol/test-vectors/README.md) from there.

## License

[AGPL-3.0 or later](../LICENSE), like the whole project. The start page links to the source code. If you let others use a
changed hub, change that link in [`start.html`](internal/api/pages/start.html) to your own source code.

Everything included in the hub is listed in [licenses.txt](internal/api/pages/assets/licenses.txt). After changing a
package, run `make licenses`; `make test` fails if the file is out of date.
