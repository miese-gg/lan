# miese.gg Client

Desktop client for the miese.gg LAN hub, built with Svelte and TypeScript. The Tauri desktop shell
will be added later.

**Status:** early development. The interface runs in a browser with sample data. It does not create
real keys, contact a hub, or install games. The "Sample data" menu at the bottom left shows
special cases such as an offline hub or a failed download.

## Getting started

You need Node.js 24.15 or newer.

```bash
npm ci
npm run dev
```

Then open <http://127.0.0.1:5173>.

| Command | Purpose |
|---|---|
| `npm run dev` | Start the development server |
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
