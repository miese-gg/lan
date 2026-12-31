# miese.gg Client

The desktop client for the miese.gg LAN [hub](../hub/README.md): install, play, and publish the games of a LAN party.
It is built with Tauri (Rust), Svelte, and TypeScript.

**Status:** early development.

- Everyone can join a hub, and install, play, remove, publish, and edit games. The client updates itself.
- Admins also manage invites and games, see all users, and publish new versions of the client.
- It is used on Linux and Windows. The macOS version is built, too, but still has to be tried on a real Mac.

**For players:** [help with starting](#help-with-starting) and [your account](#your-account).
**For developers:** [getting started](#getting-started), [structure](#structure), and
[building a version for everyone](#building-a-version-for-everyone).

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

Or install it for your user with the source code of this repository, but without sudo, because the client updates itself:

```bash
make install ARCHIVE="$HOME/Downloads/miesegg-0.1.3-linux.tar.gz"
```

That puts it into `~/.local/opt/miesegg`, with a link in `~/.local/bin`. Without `ARCHIVE`, it takes the client from
`make release-linux`.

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
curl -fsSL http://lanbox.local/install.sh | sh
```

If macOS asks whether miese.gg may find devices on your local network, allow it.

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

## Getting started

You need [Rust](https://rustup.rs), [Node.js](https://nodejs.org) 24.15 or newer, and the
[system packages for Tauri](https://tauri.app/start/prerequisites/).

```bash
make setup
make run
```

| Command | Purpose |
|---|---|
| `make run` | Build and start the client |
| `make dev` | Start the client and follow changes to the interface |
| `make web` | Show only the interface at <http://127.0.0.1:5173>, with sample data. It needs only Node.js |
| `make test` | Run all tests that need no hub |
| `make test-with-hub` | Run also the tests that need a hub. It starts one in a temporary folder and needs Go and `sqlite3` |

`make` lists all commands. In the sample data, the menu at the bottom left switches to special cases, such as an
offline hub or a failed download.

## Structure

| Path | Content |
|---|---|
| `src/pages/`, `src/components/` | Screens and their parts |
| `src/library.svelte.ts` | Installed games, downloads, and game states |
| `src/desktop.ts` | The connection between the interface and the Rust part |
| `src/api/` | The hub interface that all screens use, and the generated types |
| `src/reconnect.svelte.ts` | Loads again what failed while the hub could not be reached |
| `src/sample/` | Pretend hub, installer, and games |
| `src/theme.css` | Colours, text sizes, and shared styles |
| `src-tauri/src/` | The Rust part: keys, requests to the hub, installing, publishing, and updating |
| `scripts/` | Building the client for everyone, collecting licenses, and testing with a hub |

## Building a version for everyone

| Command | Needs |
|---|---|
| `make release-windows` | The MinGW compiler (`mingw-w64-gcc` on Arch), Python, and `rustup target add x86_64-pc-windows-gnu` |
| `make release-linux` | Docker. With `sudo`: `make release-linux DOCKER="sudo docker"` |
| `make release-macos` | [A Mac](#on-the-mac) |

For a release, GitHub does all of this, and the [hub image](../hub/deploy/README.md) contains the result. Building by
hand is only for trying out changes.

The Linux version is built on Ubuntu 22.04, because a client built on a newer system doesn't start on older ones.

The MinGW in Ubuntu 24.04 makes Windows programs that crash at their start. The build notices that and stops. GitHub
therefore builds the Windows client in Arch Linux, and then starts it on Windows.

The archives land in `release/hub/`. `make run-hub` in the main folder starts a hub that signs them with its own key and
offers them on its start page. For any other hub, an admin opens **Admin → Client** in the client and chooses this
folder, or a single file for each system; the hub then signs and offers the new version for everyone.

The version comes from the newest Git tag: `0.1.2` for exactly that commit, and `0.1.3-dev.5` five commits later. **Every
further build needs a higher version**, because a hub ignores the ones it already knows. Commit first, or choose one
yourself: `VERSION=0.1.3-dev.6 make release-linux`. A folder contains only one version: a build with another one clears
it first. When an admin publishes only some systems, the others keep their current file.

### How clients update

- Installed clients look for a new version at the start and every five minutes, and download it in the background. Then
  they show "Update ready" with a button to restart.
- They accept only versions signed by the hub they have joined.
- If the new version doesn't open its window within a minute, the old one comes back.
- The client needs write access to its own folder, and its files must keep their names.
- Builds for development don't update themselves unless `MIESE_SELF_UPDATE` is set.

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
make setup
make release-macos
```

Copy `release/hub/macos.tar.gz` to the computer with the other archives, into its folder `client/release/hub/`.

The client is not signed by a registered developer, only "ad hoc" as Apple's processors require. macOS therefore
blocks it if a browser downloaded it. The start page shows a line for the Terminal that avoids this, and explains how to
open a downloaded client anyway.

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
