# miese.gg LAN

A platform for the games at a LAN party: one computer runs the **hub**, and everyone else uses the **client** to
install, play, and publish games. It needs no internet during the party.

**Status:** early development. Accounts, games, publishing, client updates, and managing the hub work. Recovering a
lost password, voice, chat, and a knowledge base will follow; see the [concept](spec/design/concept.md).

## Where to start

| You want to | Read |
|---|---|
| Set up the hub for a party | [Setting up the LAN laptop](hub/deploy/README.md) |
| Get help with starting the client | [Help with starting](client/README.md#help-with-starting) |
| Work on the hub | [hub/README.md](hub/README.md) |
| Work on the client, or build it for everyone | [client/README.md](client/README.md) |
| Know how hub and client talk to each other | [spec/protocol/README.md](spec/protocol/README.md) |
| Know what is planned and why | [Concept](spec/design/concept.md) |

## Structure

| Folder | Content |
|---|---|
| [`hub/`](hub/README.md) | The server, written in Go, with its start page and kiosk screen |
| [`client/`](client/README.md) | The desktop client for Windows, Linux, and macOS, built with Tauri, Rust, and Svelte |
| [`spec/`](spec/README.md) | The concept, and the binding rules and shared test cases for hub and client |

Hub and client share one version number, so a hub and a client with the same version always fit together.

## Development

You need [Go](https://go.dev/dl/) 1.27, [Node.js](https://nodejs.org) 24.15, [Rust](https://rustup.rs),
[uv](https://docs.astral.sh/uv/), or newer versions of them, and the
[system packages for Tauri](https://tauri.app/start/prerequisites/).

```bash
git clone https://github.com/miese-gg/lan.git
cd lan
make setup      # install the packages for tests and interface
make test       # run all tests
make run-hub    # start a hub on this computer
make run-client # start the client, in a second terminal
```

`make` lists all targets. Each folder has its own `Makefile` with more.

## License

Copyright © 2026 the miese.gg contributors. Free software under the
[GNU Affero General Public License, version 3 or later](LICENSE). If you let others use a changed hub over the network,
you must offer them its source code too.

The licenses of included software are in [licenses.txt](hub/internal/api/pages/assets/licenses.txt) for the hub, and in
`THIRD-PARTY-LICENSES.txt` next to every built client.
