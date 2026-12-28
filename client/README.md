# miese.gg Client

Desktop client for the miese.gg LAN hub, built with Tauri (Rust), Svelte, and TypeScript.

**Status:** early development. The desktop app can join a hub, and install, play, remove, publish,
and edit games. In a browser, the interface only shows sample data; the "Sample data" menu at the bottom left switches
to special cases such as an offline hub or a failed download.

## Getting started

You need Node.js 24.15 or newer. For the desktop app you also need Rust and the
[system packages for Tauri](https://tauri.app/start/prerequisites/).

```bash
npm ci
npm run dev
```

Then open <http://127.0.0.1:5173>.

| Command | Purpose |
|---|---|
| `npm run app` | Start the desktop app; it follows changes to the interface |
| `scripts/release.sh` | Build the app for everyone, see below |
| `npm run dev` | Start only the interface, for a browser |
| `npm run check` | Check the protocol copy, generated types, and code |
| `npm test` | Run the tests |
| `npm run build` | Build into `dist/` |

## Structure

| Path | Content |
|---|---|
| `src/api/` | The hub interface that all screens use, and the generated types |
| `src/library.svelte.ts` | Installed games, downloads, and game states |
| `src/theme.css` | Colours, text sizes, and shared styles |
| `src/pages/`, `src/components/` | Screens and their parts |
| `src/sample/` | Pretend hub, installer, and games |
| `src-tauri/` | The desktop app around the interface |

## Your account

The app creates your key on this computer. The key is kept in the system's password store. Without one, the app
asks for your password at every start. `account.json` holds the rest, including the password-protected backup:

| System | Folder |
|---|---|
| Linux | `~/.local/share/miese/state/` |
| Windows | `%LOCALAPPDATA%\miese\state\` |
| macOS | `~/Library/Application Support/miese/state/` |

Games are in the folder `games/` next to `state/`. Set `MIESE_DIR` to another folder to try things out with a
second account and separate games.

`cargo test` in `src-tauri/` runs the tests of this part. `src/account.rs` describes how to also run the one that
joins a real hub.

## Building a version for everyone

```bash
scripts/release.sh windows
scripts/release.sh linux
```

- The first command needs the MinGW compiler (`mingw-w64-gcc` on Arch) and `rustup target add x86_64-pc-windows-gnu`.
- The second one needs Docker. It builds on Ubuntu 22.04, because an app built on a newer system doesn't start on
  older ones.

Then open **Publish** in the app as an admin, choose "miese.gg app", and choose the folders `release/windows` and
`release/linux`. The hub offers them on its start page as zip and tar.gz.

## Help with starting

The hub's start page shows the same help.

**Windows**

- Unpack the whole zip first. `WebView2Loader.dll` must stay next to `miesegg.exe`.
- Windows may warn about an unknown publisher: "More info", then "Run anyway".
- If the window doesn't open, install the "WebView2 Runtime" from Microsoft. Windows 11 already has it.

**Linux**

```bash
tar xf miesegg-*-linux.tar.gz
./miesegg
```

If the window doesn't open, install WebKitGTK 4.1:

| System | Command |
|---|---|
| Ubuntu, Debian, Mint | `sudo apt install libwebkit2gtk-4.1-0` |
| Arch, CachyOS, Manjaro | `sudo pacman -S webkit2gtk-4.1` |
| Fedora | `sudo dnf install webkit2gtk4.1` |

## Protocol

The hub API is defined in the separate `spec` repository. `protocol/` holds pinned copies of the API
and of shared test cases, and `protocol/source.json` records the commit they came from. The client
therefore builds without that repository. Do not edit the copies or `src/api/schema.d.ts` by hand.

To move to a newer committed version:

```bash
npm run protocol:update -- <path to the spec repository>
npm run protocol:types
```

## Font

The app includes [JetBrains Mono](https://github.com/JetBrains/JetBrainsMono) under the SIL Open Font
License. The license text is in `public/licenses/`.
