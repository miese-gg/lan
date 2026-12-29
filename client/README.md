# miese.gg Client

Desktop client for the miese.gg LAN [hub](../hub/README.md), built with Tauri (Rust), Svelte, and TypeScript.

**Status:** early development. The desktop client can join a hub, and install, play, remove, publish,
and edit games, and it updates itself. Admins also manage invites and games in it, and see all users. In a browser, the interface only shows sample data; the "Sample data" menu at the bottom left switches
to special cases such as an offline hub or a failed download.

## Getting started

You need [Node.js](https://nodejs.org) 24.15 or newer. For the desktop client you also need [Rust](https://rustup.rs) and the
[system packages for Tauri](https://tauri.app/start/prerequisites/).

```bash
npm ci
npm run dev
```

Then open <http://127.0.0.1:5173>.

| Command | Purpose |
|---|---|
| `npm run app` | Start the desktop client; it follows changes to the interface |
| [`scripts/release.sh`](scripts/release.sh) | [Build the client for everyone](#building-a-version-for-everyone) |
| `npm run dev` | Start only the interface, for a browser |
| `npm run check` | Check the generated types and the code |
| `npm test` | Run the tests |
| `npm run build` | Build into `dist/` |

`make` lists shorter names for these and more, such as `make run` and `make test`.

## Structure

| Path | Content |
|---|---|
| `src/api/` | The hub interface that all screens use, and the generated types |
| `src/library.svelte.ts` | Installed games, downloads, and game states |
| `src/theme.css` | Colours, text sizes, and shared styles |
| `src/pages/`, `src/components/` | Screens and their parts |
| `src/sample/` | Pretend hub, installer, and games |
| `src-tauri/` | The desktop client around the interface |

## Your account

The client creates your key on this computer. The key is kept in the system's password store. Without one, the client
asks for your password at every start. `account.json` holds the rest, including the password-protected backup:

| System | Folder |
|---|---|
| Linux | `~/.local/share/miese/state/` |
| Windows | `%LOCALAPPDATA%\miese\state\` |
| macOS | `~/Library/Application Support/miese/state/` |

Games are in the folder `games/` next to `state/`. Set `MIESE_DIR` to another folder to try things out with a
second account and separate games.

`make test-with-hub` also runs the tests that need a hub. It starts one in a temporary folder and needs Go and the
`sqlite3` command.

## Building a version for everyone

```bash
scripts/release.sh windows
scripts/release.sh linux
scripts/release.sh macos
```

- The first command needs the MinGW compiler (`mingw-w64-gcc` on Arch) and `rustup target add x86_64-pc-windows-gnu`.
- The second one needs Docker; with `sudo`, run `make release-linux DOCKER="sudo docker"`. It builds on Ubuntu 22.04, because a client built on a newer system doesn't start on
  older ones.
- The third one only works on a Mac. See below.

The archives land in `release/hub/`. `make run-hub` starts a hub that signs them with its own key and offers them on
its start page. It publishes a version only if it is higher than all before, so give every further build a new one:
`VERSION=0.1.0-dev.1 make release-linux`. Without `VERSION`, the one in `package.json` is used. Build all systems with
the same version: people get only what the newest version contains.

Clients that are already installed look for a new version at the start and every five minutes. They download it in the
background and then show "Update ready" with a button to restart. If the new version doesn't open its window within a
minute, the old one comes back. They accept only versions signed by the hub they have joined. The client needs write access to its own folder, and its files must keep their names.
Builds for development don't update themselves unless `MIESE_SELF_UPDATE` is set.

### On the Mac

This needs Node.js 24.15 or newer, [Rust](https://rustup.rs), and Apple's command line tools. Prepare the Mac once:

```bash
xcode-select --install
rustup target add aarch64-apple-darwin x86_64-apple-darwin
```

Then get the source and build:

```bash
git clone https://github.com/miese-gg/lan.git
cd lan/client
npm ci
scripts/release.sh macos
```

Copy `release/hub/macos.tar.gz` to the computer with the other archives, into its folder `client/release/hub/`.

The client is not signed by a registered developer, only "ad hoc" as Apple's processors require. It therefore must not
be downloaded with a browser; the start page shows a line for the Terminal instead.

## Help with starting

The hub's start page shows the same help. To set up a hub, see [its guide](../hub/deploy/README.md).

**Windows**

- Unpack the whole zip first. `WebView2Loader.dll` must stay next to `miesegg.exe`.
- Windows may warn about an unknown publisher: "More info", then "Run anyway".
- If the window doesn't open, install the "WebView2 Runtime" from Microsoft. Windows 11 already has it.

**Linux**

```bash
tar xf miesegg-*-linux.tar.gz
./miesegg
```

At every start, the client puts itself into the start menu, so that your desktop also shows the right icon. After
moving the file, start it once from its new place. To remove the entry, delete
`~/.local/share/applications/miesegg.desktop`.

If the window doesn't open, install WebKitGTK 4.1:

| System | Command |
|---|---|
| Ubuntu, Debian, Mint | `sudo apt install libwebkit2gtk-4.1-0` |
| Arch, CachyOS, Manjaro | `sudo pacman -S webkit2gtk-4.1` |
| Fedora | `sudo dnf install webkit2gtk4.1` |

**macOS**

```bash
curl -fsSL http://lanbox.local:8080/install.sh | sh
```

If macOS asks whether miese.gg may find devices on your local network, allow it.

## Protocol

The hub's API is defined in [`spec/protocol`](../spec/protocol/README.md). `src/api/schema.d.ts` is generated from it; do
not edit it by hand. After changing the API, run `make types`. The tests read the shared
[test vectors](../spec/protocol/test-vectors/README.md) directly.

## Font

The client includes [JetBrains Mono](https://github.com/JetBrains/JetBrainsMono) under the SIL Open Font
License; see [its text](public/licenses/JetBrainsMono-OFL.txt).

## License

[AGPL-3.0 or later](../LICENSE), like the whole project. Every build in `release/` contains this text and the licenses of
all included software.
