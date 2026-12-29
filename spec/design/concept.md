# miese.gg LAN Client & Hub — Concept v2

A LAN-only distribution platform for the miese.gg gaming clan: a desktop client plus a
self-hosted hub that hands out self-made games, hosts voice and text chat, and keeps a
shared knowledge base.

Status: **v1 scope frozen; technical contracts open to targeted correction in [`spec/protocol`](../protocol/README.md)**.
Online play / hosted VPS deployment is explicitly out of scope for v1, but the design keeps
deployment-specific URLs and secrets in configuration so a later VPS move does not require
redesigning the client or hub.

Concept v2 keeps the original architecture and feature scope. It clarifies repository and
protocol ownership, key rotation, recovery, browser authentication, release signing,
resumable uploads, installation safety, Mumble credentials, client updates, deployment, and
backup behaviour.

---

## 1. Goals

| Goal | How |
|---|---|
| Distribute clan-made games across Windows / Linux / macOS | Client downloads, verifies, installs, launches per-OS |
| Only authorized author keys can publish or update a game | Stable user identity, rotatable secp256k1 keys, BIP-340 signed release manifests |
| Clients update themselves | The client is a game on the hub (`@miese-client`) and installs its own releases |
| Voice chat at the LAN party | Mumble server managed by the hub, channels auto-created per room |
| Text chat | Hub WebSocket + SQLite (no Nostr relay) |
| Shared notes for *all* games, not just miese games | Knowledge base with collections, structured fields, full-text search |
| Zero-config on the LAN | `lanbox.local`, invite links and codes |
| Hub and client that always fit together | One repository and one version for both, versioned contracts, and shared golden test vectors |
| Survive the move to a VPS | Canonical public URL from env, HTTPS in front, nothing machine-specific |

## 2. Scope decisions

| Decision | Choice | Rationale |
|---|---|---|
| Platform of hub | Linux laptop, **Docker Compose** | Reproducible; the same deployment model runs on a VPS later |
| Hub language | **Go**, single static hub binary, one hub container | One build, no cgo, fits the Tauri/Rust-adjacent skillset |
| Client framework | **Tauri 2 + Svelte + TypeScript** | Small shell, straightforward UI |
| Client targets | Windows (zip), Linux (tar.gz), macOS (install script) | Unpack once; after that the client updates itself |
| Hub address on LAN | `lanbox.local` (`<hostname>.local` via Avahi on the host) | No mDNS code needed inside a container; Windows 10+ resolves `.local` |
| Identity | Stable user ID plus **Nostr-compatible secp256k1 keys** | Keys are credentials and can rotate without rewriting account/game history |
| Nostr relay | **None** | Authentication and signatures need no relay |
| Auth transport | **NIP-98 HTTP auth** for desktop API calls | Stateless, per-request proof of key possession |
| Browser auth | One-time login code exchanged for a short-lived session cookie | No private key enters the browser; phones and kiosk can use the web UI |
| Key backup | **NIP-49 `ncryptsec`**, hub stores the ciphertext | Password-protected at rest; hub never sees the private key |
| New-device recovery | Exported `ncryptsec` or a one-time recovery code | Prevents unrestricted anonymous download of every encrypted private key |
| Publishing rights | Authorized-key-only, server-enforced + client-verified | Game owner check, active-key check, and valid manifest signature |
| Game updates | **Offered**, not forced by default | Users choose updates; admins can pin or explicitly force a version |
| Install location | Visible per-OS paths | Users can find saves and screenshots where the game permits |
| Voice | **Mumble** (`mumble-server`), hub-managed | Do not build voice |
| Chat | Hub WebSocket + SQLite + FTS5 | Simple CRUD; moderation is a column update |
| Knowledge base | Wiki-write, login-only | Revisions make vandalism reversible |
| Secrets in KB | **Hash only** (argon2id) | Plaintext secret-field values are never stored, indexed, exported, or logged |
| Registration | Invite codes only; registration can also be disabled | Works on LAN and VPS |
| Admin surface | Admin page in the desktop client, separate kiosk screen for the laptop; a web panel may follow | The client already proves who the admin is, so no second login is needed |
| Specification source of truth | [`spec/`](../README.md) in the same repository | Go and Rust implementations verify identical contracts and test vectors |

### Repository

Everything is in one public repository, [`miese-gg/lan`](https://github.com/miese-gg/lan), under the
[AGPL-3.0](../../LICENSE) or a later version.

| Folder | Contents |
|---|---|
| [`spec/`](../README.md) | Versioned protocol contracts under [`protocol/`](../protocol/README.md), this concept, and golden test vectors; no implementation libraries |
| [`hub/`](../../hub/README.md) | Go backend, migrations, web pages, Docker files, the [setup guide](../../hub/deploy/README.md), and hub-side protocol tests; later also the voicebridge |
| [`client/`](../../client/README.md) | Tauri/Rust shell, Svelte/TypeScript UI, OS keychain integration, self-update, and client-side protocol tests |

The guides are Markdown files next to the code. The runtime knowledge base is hub application data and not part
of the repository.

### Releases (planned)

Hub and client are released together. A tag such as `v0.1.0` stands for one hub with exactly its client:

1. GitHub runs all tests.
2. It builds the client for Windows, Linux, and macOS.
3. Only when all three are finished, it builds the hub image with these clients inside.
4. It publishes the image and a GitHub release with the same client files. If any step fails, nothing is published.

When a hub starts with a new client inside, it signs it with [its own key](#the-hubs-key-planned) and offers it on
the [start page](#11-landing-page--administration). Installed clients then [update themselves](#7-client-self-update).
Admins no longer publish the client by hand. Updating the hub also updates everyone's client, without internet at
the party.

## 3. Architecture

```
┌─────────────────────── lanbox (Linux laptop, docker compose) ───────────────────────┐
│                                                                                     │
│  hub  (Go, one container, published :8080)                                          │
│    /api/v1/*   NIP-98 or browser-session authenticated JSON API                     │
│                  identity · catalogue · uploads · releases · rooms · KB · admin      │
│    /ws/v1      WebSocket: notifications · presence · chat push · KB edit pings       │
│    /*          HTML (htmx, embedded): landing · browser login · KB · chat · admin    │
│    ./data/hub : hub.db (SQLite + FTS5) · artifacts/<sha256> · upload temp files      │
│                                                                                     │
│  murmur  (pinned mumble-server image)  published 64738/tcp + 64738/udp              │
│    Ice on 0.0.0.0:6502 — container network only, never published                     │
│    ./data/mumble : mumble.sqlite · certs · logs                                      │
│                                                                                     │
│  voicebridge  (Python 3.12 + zeroc-ice, internal :8081)                             │
│    Ice client · create/rename/delete channel · register user · read presence         │
│                                                                                     │
└─────────────────────────────────────────────────────────────────────────────────────┘
                     │ wired LAN (no Wi-Fi with client isolation)
       ┌─────────────┼─────────────┐
       ▼             ▼             ▼
   Tauri client  Tauri client  Tauri client      every client also spawns the Mumble client
   (Windows / Linux / macOS)                      joined via mumble:// deep link
```

Three containers, two published ports (`8080/tcp`, `64738/tcp+udp`), one application
database, plus Mumble's own state database. Voice is optional: hub startup and all
non-voice features continue when murmur or voicebridge is unavailable.

### Discovery

| Path | Mechanism |
|---|---|
| Already installed | Client remembers last canonical hub URL and reconnects |
| Fresh Windows machine | Type `lanbox.local:8080` |
| Invite | `miesegg://join?hub=http://lanbox.local:8080&code=XXXX` handled by the client's custom URL scheme |
| Landing page | `http://lanbox.local:8080/` — plain browser, downloads the client |

The hub's canonical address comes from `MIESE_PUBLIC_URL`, never a hardcoded client URL.
The client uses this exact origin in NIP-98 URL tags. The hub redirects or rejects requests
using an unexpected public origin; reverse-proxy deployments preserve the externally
visible scheme, host, port, path, and query.

### Protocol compatibility

- Canonical contracts live in [`spec/protocol`](../protocol/README.md); hub and client are tested against them
  in the same repository.
- REST routes are under `/api/v1`; WebSocket uses `/ws/v1`; manifests carry their own integer
  schema version.
- `GET /api/meta` is public and returns hub version, supported protocol versions, canonical
  public URL, server time, and Mumble address.
- A protocol major version is breaking. Minor versions may add optional fields/endpoints
  but cannot change existing validation or signature semantics.
- Both implementations run the same NIP-49, NIP-98, manifest-signature, and
  canonical-JSON golden vectors.
- WebSocket is an optimization, not the source of truth. Clients refetch current state and
  recent history after reconnecting; missed pushes never become the only copy of data.

### LAN trust model

- v1 assumes a trusted, wired LAN and trusted hub host administrator.
- Plain HTTP provides **no confidentiality**. NIP-98 authenticates requests; it does not
  encrypt requests, responses, chat, KB content, recovery ciphertext, or Mumble credentials.
- Artifact signatures protect against byte substitution **when the client already trusts
  the advertised author key**. First-use author-key discovery is trust-on-first-use over
  the trusted LAN; clients persist key history and warn on unexpected changes.
- A malicious hub can deny service and alter unsigned chat/KB/catalogue responses. It cannot
  forge a new release signature without an authorized private key, but it can withhold or
  reorder unsigned metadata. Clients retain monotonic release state and key history.
- HTTPS is mandatory before exposing the hub on an untrusted network or VPS.

## 4. Identity, authentication & recovery

### Users and keys

- A stable internal `users.id` identifies the account. A public key is a credential, not the
  permanent database identity.
- `user_keys` stores current and historical secp256k1 keys, activation/revocation time, and
  revocation reason. v1 allows one active publishing key per user.
- Every user owns their private key. It is generated **on the client** and never transmitted
  in plaintext.
- A human-readable password encrypts the private key into a **NIP-49 `ncryptsec`**
  (scrypt + XChaCha20-Poly1305). Password normalization and encryption use reviewed NIP-49
  implementations and official test vectors.
- The hub stores the current `ncryptsec` ciphertext. It is a backup custodian, not a key
  holder: without the password the ciphertext is useless except as password-guessing input.
- The client keeps its local private-key material in the OS keychain (Windows Credential
  Manager, Secret Service / libsecret, macOS Keychain) and keeps plaintext key material in
  memory only while needed.
- Private keys, passwords, NIP-49 plaintext inputs, Mumble secrets, session tokens, invite
  codes, and credential-bearing deep links are never written to application logs.

### Registration (invite only)

1. Admin generates a single-use, expiring invite code →
   `miesegg://join?hub=…&code=…`.
2. Client generates a keypair, asks for nickname + password, produces `ncryptsec`, and
   generates an independent cryptographically random Mumble secret.
3. Client calls `POST /api/v1/auth/register` with
   `{invite_code, pubkey, nickname, ncryptsec, mumble_secret}`.
4. The registration request carries a NIP-98 authorization event signed by the **new** key.
   The hub makes a registration-specific exception to the active-user lookup and verifies
   the event, invite, payload hash, and replay protection.
5. In one hub transaction, the hub redeems the invite, creates the stable user row, activates
   the key, and stores the `ncryptsec` backup.
6. The hub attempts Mumble registration through voicebridge. If voice is unavailable,
   registration still succeeds with `voice_pending`; no Mumble plaintext secret is stored in
   `hub.db`. The client retries with a newly generated secret through the authenticated
   Mumble-rotation endpoint when voice returns.
7. All active clan-wide chat rooms become visible to the new user.

Registration is a public route protected by the invite capability and rate limiting, not an
ordinary authenticated member route.

### Local unlock on an existing device

1. Client asks for nickname + password.
2. Client decrypts its local `ncryptsec` copy or unlocks the keychain item, as configured.
3. Every subsequent desktop API request is signed with NIP-98.
4. The client does not need to download its `ncryptsec` backup on every login.

### New device, password still known

Either path works:

- **Exported backup:** import the previously exported `ncryptsec` string and decrypt locally.
- **Recovery code:** admin issues a short-lived, single-use `fetch-backup` recovery code.
  Client submits `{nickname, recovery_code}` to
  `POST /api/v1/auth/recovery/fetch`. On success it receives the stored `ncryptsec` and
  decrypts it locally with the existing password.

Invalid nickname/code combinations receive the same generic error. Recovery attempts are
rate-limited per IP and per nickname from v1. A recovery code authorizes backup retrieval;
it does not reveal whether a supplied password is correct.

### Lost password / key replacement

1. Admin selects the existing stable user and issues a single-use `replace-key` recovery code.
2. Client generates a new keypair, new password/`ncryptsec`, and new Mumble secret.
3. `POST /api/v1/auth/recovery/replace-key` redeems the code and includes a NIP-98 proof from
   the new key.
4. The hub activates the new key, revokes the old key with reason `recovery`, replaces the
   backup, and records an audit event that clients highlight.
5. Game ownership remains attached to the same `users.id`; no releases are rewritten or
   re-signed. Mumble credentials are rotated through voicebridge.
6. Clients show an explicit admin-recovered-key warning and require confirmation before
   treating the replacement key as the expected author key.

Normal, non-emergency rotation instead requires authorization from the old key and proof of
possession from the new key. Clients can verify that rotation without an admin-trust prompt.

### NIP-98 request authentication (miese strict profile)

```
Authorization: Nostr <base64(JSON of kind 27235 event)>
```

Required tags include `u`, `method`, and, for every request body, `payload` containing the
lowercase hex SHA-256 of the exact raw body bytes. NIP-98 makes payload verification
optional generally; the miese protocol profile makes it mandatory.

Hub verification steps:

1. Parse the event and require `kind == 27235` and empty content.
2. Verify the BIP-340 signature against `event.pubkey`.
3. Require `|server_now - created_at| <= 60 s`; `/api/meta` exposes server time for diagnostics.
4. Require `u` to equal the canonical absolute request URL, including query parameters.
5. Require `method` to equal the HTTP verb.
6. Stream the body through SHA-256 and require the payload hash to match when a body exists.
7. Reject an already-seen event ID. `auth_events` has a unique event ID and is pruned after
   the replay window; the in-memory LRU is only an optimization.
8. Resolve the pubkey to an active `user_keys` row and current user. Revoked keys fail.

No bearer tokens or cookies are used for desktop `/api/v1/*` calls. Registration and key
replacement use their documented new-key exceptions; backup recovery uses its one-time code.

### Browser login and sessions

Private keys and `ncryptsec` decryption never enter the browser.

1. An authenticated desktop client calls `POST /api/v1/auth/browser-codes` to create a
   short-lived, single-use code for the same user. The UI can display it as text or a QR code.
2. The browser submits the code to `/login` (or `/admin/login` for an admin session).
3. The hub redeems the code and creates an opaque session token; only its hash is stored.
4. For bootstrap/recovery, the host CLI `hub browser-login <nickname>` can issue the same
   kind of code for an existing user. Admin users still require the admin role.

Browser API calls use the session cookie instead of NIP-98:

- Member and admin sessions use separate cookie names and session tables/purposes.
- Cookies are `HttpOnly`, `SameSite=Strict`, host-only, `Path=/`, short-lived, revocable, and
  rotated after login.
- Under plain LAN HTTP, the cookie has no `Secure` attribute and no `__Host-` prefix.
- Under HTTPS, the admin/member cookie names use `__Host-` and set `Secure`; `__Host-` is not
  valid on the plain HTTP LAN endpoint.
- Every cookie-authenticated mutation requires a CSRF token. Browser WebSockets use the
  same-origin session cookie and strict `Origin` validation.
- Desktop WebSockets authenticate the HTTP upgrade with NIP-98.

### Recovery summary

| Case | Path |
|---|---|
| Existing device | Local nickname + password unlock; no recovery network call |
| New device, password known, exported backup | Import `ncryptsec`, decrypt locally |
| New device, password known, no export | Admin `fetch-backup` code → fetch ciphertext → decrypt locally |
| Lost password | Admin `replace-key` code → new key and backup; ownership stays on stable user ID |
| Only admin lost their key | Host command `hub recover-admin <nickname>` prints a `replace-key` code; account, role, and games are kept |
| New Mumble credential | Authenticated client generates a new independent secret and rotates it |
| Export | Client exports `ncryptsec` as one string for a password manager |

## 5. Ownership, release integrity & audit

### Canonical manifest signing

Manifests use **exact RFC 8785 JSON Canonicalization Scheme**, not an implementation-defined
"sorted JSON" approximation. Duplicate object keys and invalid UTF-8 are rejected.

For a manifest without a detached signature:

```
canonical = RFC8785(manifest)
digest    = SHA256(ASCII("miese.gg/release-manifest/v1") || 0x00 || canonical)
sig       = BIP340_sign(author_secret_key, digest)
```

`signer_pubkey` is the 32-byte x-only public key as lowercase hex. `manifest.sig` is the
64-byte detached signature as lowercase hex. The specification repository owns normative
test vectors, including escaping, numbers, Unicode, invalid signatures, and wrong-domain cases.

### Release manifest

```json
{
  "manifest_version": 1,
  "game_id": "minecraft-modpack",
  "version": "1.4.2",
  "version_seq": 17,
  "created_at": "2026-12-22T18:00:00Z",
  "signer_pubkey": "<x-only-hex>",
  "changelog_md": "- fix world spawn\n- update Fabric to 0.16",
  "artifacts": [
    {
      "os": "windows",
      "arch": "x86_64",
      "filename": "modpack-1.4.2.zip",
      "format": "zip",
      "size": 182938471,
      "sha256": "…",
      "piece_sha256": ["…"],
      "launch": {
        "path": "bin/game.exe",
        "args": [],
        "working_dir": "."
      },
      "files": [
        {
          "path": "bin/game.exe",
          "size": 73400320,
          "sha256": "…",
          "executable": true
        }
      ]
    }
  ]
}
```

Every file path is relative, normalized, and confined to the install root. `working_dir` is
also relative; `.` means the install root. The signed `files` index describes the expected
extracted installation and supports independent library verification and targeted repair.

### Resumable artifact upload and publishing

Multipart upload is not treated as resumable by itself. The protocol uses explicit upload
sessions and raw byte chunks:

1. `POST /api/v1/artifact-uploads` declares expected SHA-256, size, filename, and MIME.
   If the content-addressed object already exists, the response says `complete`.
2. `PATCH /api/v1/artifact-uploads/{id}` sends one raw chunk with `Upload-Offset`.
   NIP-98 payload authentication covers the exact chunk bytes. The hub streams to a
   temporary file; chunks are never loaded wholesale into memory.
3. `GET /api/v1/artifact-uploads/{id}` returns the durable offset after interruption.
   The client resumes from that offset. Upload sessions expire and temporary files are
   cleaned up.
4. `POST /api/v1/artifact-uploads/{id}/complete` verifies total size and SHA-256, then moves
   the object atomically to `artifacts/<sha256>`. Existing identical objects are deduplicated.
5. Client publishes the canonical manifest and detached signature to
   `POST /api/v1/games/{slug}/releases`.
6. In one transaction, the hub verifies:
   - signer key is active and belongs to the game's current owner;
   - `signer_pubkey` and signature are valid;
   - `version` is valid and unique for the game;
   - `version_seq` is exactly the next sequence for that game;
   - every artifact exists with the declared hash and size;
   - target/architecture entries and signed file indexes are structurally valid.
7. The immutable release becomes visible and `/ws/v1` announces the new version.

Downloads use HTTP Range requests and content-addressed immutable objects. Unreferenced
completed objects and expired upload state can be garbage-collected; objects referenced by a
release, chat message, or KB attachment are retained.

### Integrity rules

| Threat | Mitigation |
|---|---|
| Another user publishes to a game | Server-side owner/active-key check + manifest signature |
| Hub or network swaps a binary | Client verifies archive SHA-256, extracted-file hashes, and manifest signature |
| Stolen session/token but no private key | Desktop NIP-98 signatures cannot be forged; browser sessions are short-lived and revocable |
| Author account/machine compromised | Revoke key, admin **yank** (tombstone), audit log, visible changelog |
| Silent replacement of a release | Releases and artifacts are immutable; changed bytes require a new `version_seq` |
| Downgrade / replay | Monotonic `version_seq`; no automatic downgrade, only explicit old-version install |
| Normal key rotation | Old-key authorization + new-key proof + persistent client key history |
| Lost-key recovery | Admin-gated replacement, old-key revocation, prominent client confirmation |
| First-use catalogue manipulation | Trusted-LAN assumption and trust-on-first-use key storage; HTTPS required off-LAN |
| Tampered client update | Signed release by an admin, checked like a game. Whoever controls an admin account or the hub can update every client; accepted for a LAN |

### Key history and old releases

- Games reference `owner_user_id`; releases permanently record `signer_pubkey`.
- Ownership transfer changes who may publish **future** releases only.
- Historical manifests and signatures are never edited or re-signed during rotation/recovery.
- Clients retain known author-key history. Old releases remain historically verifiable, but
  releases associated with a compromised key can be yanked and hidden from new installs.
- A revoked key cannot make new API calls or publish new releases.

### Audit log

The `audit_log` table is a simple append-only record of who did what and when. Registrations, invites,
recoveries, key changes, browser logins, uploads, new games, releases, yanks, and version choices each
write one entry in the same transaction as the change. Entries never contain codes, key backups, passwords,
or IP addresses.

Admins read the log in the desktop client or the panel; nobody can edit it there. It does not protect against
someone who controls the hub computer, who is trusted. Releases are protected by their authors' signatures.

### Explicit non-goal

A malicious author shipping a malicious *game* is a policy problem, not a technical one.
Mitigations: identified authors with signatures, admin yank, visible changelogs, offered
(not forced) updates, and per-game install directories.

## 6. Game distribution & client behaviour

### Install paths (visible)

| OS | Path |
|---|---|
| Windows | `%LOCALAPPDATA%\miese\games\<slug>\` |
| Linux | `~/.local/share/miese/games/<slug>/` |
| macOS | `~/Library/Application Support/miese/games/<slug>/` |

Client state, device ID, key history, local database, and download cache live in the adjacent
`<base>/miese/state/` directory. Installs use per-game staging/version directories.

### Client flow

1. **Unlock** — nickname + password → local key unlock → NIP-98.
2. **Browse** — catalogue from hub: title, tags, author, signer/key status, current version,
   platform, size, last updated, installed version.
3. **Download** — resumable, parallel, bandwidth-capped, from the hub and from other players on
   the LAN who share the game (on by default, can be switched off); progress shown in the client only.
4. **Verify archive** — SHA-256 and manifest signature before installation.
5. **Stage install** — extract/copy into a temporary staging directory, never directly over
   a working installation.
6. **Verify files** — check the signed file index, including launch target and executable bit.
7. **Activate** — atomically move the verified staging installation into place and record
   release, signer, and verified file hashes locally.
8. **Launch** — spawn the signed manifest's relative launch path as a child process with the
   declared working directory; track playtime and exit code.
9. **Verify library** — re-hash installed files on demand and re-download the artifact or
   damaged content as supported by the installer.
10. **Uninstall** — remove selected installed versions after confirmation.

### Safe archive handling

- Reject absolute paths, drive/UNC prefixes, `..` traversal, duplicate normalized paths,
  NULs, and links whose targets could escape the staging root.
- v1 rejects archive symlinks/hardlinks unless a later protocol version defines strict safe
  semantics for every supported OS.
- Never follow links or write outside the staging directory during extraction.
- Enforce compressed/uncompressed size and file-count limits before and during extraction.
- The launch target must be a regular file in the signed file index.

### Updates, saves, and uninstall

- New release → toast + badge; the user clicks **Update**.
- Admin can pin a version and can explicitly force a particular release before next launch.
- A yanked release is hidden from new installs and shown as a warning where already installed;
  yanking alone never silently deletes or downgrades an installation.
- Only the client shell itself updates automatically.
- Save preservation is best-effort, not universal. Known miese games should place writable
  data in a separate per-game data/saves directory. Third-party games may save in their own
  OS-specific locations. Uninstall clearly states what will be removed and never claims to
  find every save automatically.

## 7. Client self-update

The client is a reserved game (`@miese-client`) that the hub creates itself. Only admins publish
to it. It uses the same uploads, signed manifests, and checks as every other game; there is no
separate updater or update feed. With the [planned releases](#releases-planned), the hub publishes it instead of an admin.

- **First install:** download a zip (Windows) or tar.gz (Linux) from the landing page, unpack it
  into a folder the user can write to, and start the client. There is no installer. On macOS, one line in the
  Terminal loads and starts the client: `curl -fsSL http://lanbox.local:8080/install.sh | sh`.
- **Update:** the client downloads the offered release in the background, verifies the manifest
  signature and every file, and then shows "Update ready, restart".
- **Swap:** Windows does not let a running program overwrite its own file, but lets it rename the
  file. The client therefore renames its files, moves the new ones into place, and restarts.
- The previous version stays on disk until the new one has started successfully, so that a broken
  update can be undone.
- Newer means a higher `version_seq`. The client never goes back on its own; a bad release is
  withdrawn, or replaced by a new one with a higher number.
- Windows needs WebView2. Windows 11 includes it, and most Windows 10 computers have it. If it is
  missing, it must be installed once.

### The hub's key (planned)

- The hub creates its own key at its first start and keeps it in its data folder. It signs only the client with it.
- A client remembers the hub's public key when it joins, and from then on accepts client updates only with that key.
  Clients that joined earlier remember it at their next connection.
- A false hub on the network therefore can't send updates to anyone who has already joined the real one.
- It does not protect against someone who controls the real hub, which this concept
  [trusts](#lan-trust-model). It also does not protect the first download or the first connection.
- The key is part of the hub's [backup](#backup). If it is lost together with the hub's data, everyone has to
  join again anyway.

## 8. Voice (Mumble)

### Topology

- `murmur` runs a pinned Mumble server image.
- State is on a volume; non-secret config comes from `MUMBLE_CONFIG_*` env vars.
- **Ice listens on `0.0.0.0:6502` inside the container network and is never published.** Ice
  is full administrative access.
- Clients receive the Mumble address from hub metadata, never a hardcoded hostname.
- v1 uses per-user Mumble credentials and Mumble ACLs to restrict unregistered users. It
  does not combine a second global join password with the single password field in the
  client deep link. The exact ACL/profile is validated in the voice milestone.

### Mumble credentials

- The Mumble secret is independent random material, never the NIP-49 password.
- It is stored in the client OS keychain, not in `hub.db`.
- Hub and voicebridge use it in memory during registration/rotation and must not log it.
  Mumble keeps its own authentication state in `mumble.sqlite`.
- A signed `POST /api/v1/auth/mumble/rotate` accepts a newly generated secret, updates the
  registered Mumble user, and invalidates the old credential.
- New-device setup rotates the Mumble secret after recovering the Nostr-compatible key;
  there is no plaintext Mumble backup on the hub.

### voicebridge (Python sidecar)

Small internal service using `zeroc-ice` and Mumble's Slice definitions.

| Endpoint | Purpose |
|---|---|
| `POST /channels {name, parent}` → `{channel_id}` | Create voice channel matching a chat room |
| `PATCH /channels/{id} {name}` | Rename |
| `DELETE /channels/{id}` | Remove |
| `POST /users/register {name, password}` → `{user_id}` | Register user or set rotated credential |
| `GET /presence` → `[{user, channel_id}]` | Presence for UI/admin |
| `GET /health` | Bridge and Ice availability |

The hub treats the bridge as optional. It has no hard Compose startup dependency on voice.
If the bridge is down, chat and catalogue continue; Join Voice reports unavailable and the
hub retries channel/user operations without persisting plaintext Mumble secrets.

### Joining

`mumble://<nick>:<generated-secret>@lanbox.local:64738/<Channel>` opens the installed Mumble
client. The URL is passed directly to the OS handler and is never logged. Nicknames and
channel paths are URL-encoded.

### Room ⇄ channel sync

| Hub action | Voice side |
|---|---|
| Create room | `POST /channels` → store `chat_rooms.mumble_channel_id` |
| Rename room | `PATCH /channels/{id}` |
| Archive room | `DELETE /channels/{id}`, room row kept with `archived_at` |
| Register/rotate user | `POST /users/register` when bridge is available |

Pending channel syncs record `next_attempt_at` and the last non-secret error. A chat room is
never rolled back because voice is unavailable.

## 9. Chat rooms

v1 rooms are clan-wide: every registered user can read and write every active room. Private
rooms and DMs are out of scope. Archived rooms remain readable according to admin policy but
do not accept new messages.

```
chat_rooms(id, slug, name, topic, created_by, created_at, archived_at,
           mumble_channel_id, voice_sync_error, next_attempt_at)
chat_messages(id, room_id, author_id, body_md, reply_to, attachment_sha256,
              created_at, edited_at, deleted_at)
chat_reactions(message_id, user_id, emoji, created_at)
chat_messages_fts  -- FTS5 over body_md
```

- **Send**: `POST /api/v1/rooms/{id}/messages`.
- **History**: `GET /api/v1/rooms/{id}/messages?before=<id>&limit=50`.
- **Push**: `/ws/v1` subscription per room with events
  `message | edit | delete | reaction | presence | typing` and hub-issued event IDs for
  deduplication during a connection.
- **Reconnect**: fetch current room state and REST history; do not assume every push was seen.
- **Mentions**: `@nick` → notification for that user.
- **Attachments**: upload through the resumable artifact protocol; message stores the hash.
  Non-game attachment limits and allowed MIME types are enforced by the hub.
- **Moderation**: soft delete by author or admin; nothing is hard-deleted through normal UI.
- **Search**: FTS5 over message bodies.
- **Phone access**: browser chat after one-time browser-code login; no private key enters the
  browser and no third-party Nostr client is required.

The KB UI directs users to an existing chat room or an external channel for communicating a
password; it does not refer to an unimplemented DM feature.

## 10. Knowledge base

Covers everything: `Minecraft`, `Factorio`, `Satisfactory`, `Network & LAN`, plus one
auto-created collection per published game. One KB, two entry points (global KB + the notes
tab on a game page).

```
kb_collections(id, slug, title, icon, description, default_template,
               write_role, public_read, review_after_days)
kb_notes(id, collection_id, slug, title, body_md, author_id, created_at,
         updated_at, current_rev, pinned, verified_by, verified_at, deleted_at)
kb_revisions(note_id, rev, title, body_md, editor_id, created_at, sha256)
kb_fields(note_id, position, label, value, kind, secret_hash)
kb_tags(note_id, tag)
kb_attachments(note_id, artifact_sha256, filename, mime, size)
kb_notes_fts -- FTS5 over title + body + non-secret field values
```

### Structured fields first, prose second

A note renders fields as a copyable table above the markdown body:

| Field | Value | |
|---|---|---|
| Address | `192.168.1.42:25565` | copy |
| Version | `1.21.1` | copy |
| Loader | `Fabric 0.16` | copy |
| Whitelist | on — ask an admin | copy |
| Server password | •••••• | check |

`kind` ∈ `text | url | address | secret`. Pasting an IP:port into the title/body offers
"add as a field"; pasting a URL offers the same.

### Templates

Each collection carries `default_template` (ordered field list + skeleton body). Creating
the `Minecraft` collection once means adding a note becomes: press `n`, fill six prefilled
inputs, save.

### Secret fields — hash only

- For secret fields, `value` is empty. `secret_hash` contains a versioned Argon2id PHC string
  including algorithm version, 16-byte random salt, `m=64 MiB`, `t=2`, `p=1`, and output
  length/parameters rather than relying on undocumented defaults.
- `POST /api/v1/kb/notes/{id}/fields/{pos}/verify {value}` → `{match: true|false}`,
  rate-limited per user and IP (5/min).
- Secret values are excluded from FTS5, revisions, exports, audit data, API responses, and
  logs. The UI warns users not to repeat secrets in prose or attachments.
- Hash-only storage does not prevent offline guessing if an attacker steals the database and
  the secret is weak. Use high-entropy generated server passwords where possible.
- **Consequence stated in UI:** the KB can confirm a password, never reveal one. A newcomer
  gets it in a chat room or external channel and confirms it with the check button.

### Editing

| Concern | Behaviour |
|---|---|
| Concurrency | Client sends `base_rev`; hub returns `409` with current revision/body so the client can show a diff |
| Who can write | Any member by default, overridable per collection |
| Delete | Author or admin; revisions make revert one click |
| Pin / verified | Admin only; database enforces at most one pinned non-deleted note per collection |
| Staleness | Last editor/time plus "may be stale" after `review_after_days` |
| Attachments | Same artifact store; 50 MB cap for non-game files by default |
| Search | Global prefix-matched FTS5, 150 ms debounce |
| Offline | Client caches non-secret KB data read-only in local SQLite and labels it potentially stale |
| Export | Zip of `collection/note.md` with YAML frontmatter; secret values/hashes omitted |
| Visibility | Login only; no anonymous KB route or landing-page content |

## 11. Landing page & administration

The web pages are served by the hub as server-rendered HTML + htmx; no Node toolchain in the hub image.

| Route | Purpose |
|---|---|
| `/` | Landing page: what this is, hub address, client downloads, three-step join, help with starting |
| `/download/windows`, `/download/linux`, `/download/macos` | Newest client as zip or tar.gz, for the first install |
| `/install.sh` | Script that installs the macOS client |
| `/login` | Exchange a one-time browser code for a member session |
| `/kb`, `/kb/<collection>` | Login-only knowledge base |
| `/chat` | Login-only browser chat |
| `/admin/login` | Later: exchange an admin browser code for an admin session |
| `/admin` | Later: web panel, admin role only |
| `/kiosk` | Screen for everyone in the room, opened with a secret link |

### Kiosk screen

`/kiosk` with a secret link from `hub kiosk`, shown in full screen on the laptop. It has no login, so it
runs all weekend, and nothing can be changed there.

- Hub address and three steps to join
- The current member invite code; the next one appears when it is used
- Newest games, numbers of members and games, free disk space, and whether the hub is running

### Admin page in the client

Admins manage the hub on a page of their desktop client, which members do not see. Every request is
signed with the admin's key, and the hub checks the role each time.

- Overview: members, games, free disk space, and the version of the hub
- Invites: create, copy, and revoke them, also for new admins
- Games: withdraw a game or a single version with a reason, undo that, and choose the version for
  everyone. Single versions of the client itself can be withdrawn too.
- Users: nickname, role, and when they joined and were last seen; later also recovery codes
- Audit log

### Web panel (later)

At `/admin`, with a login that ends after eight hours. It uses the same hub functions and is only
needed to manage the hub without the desktop client, for example from a phone.

- Online users, presence, voice-channel membership
- Downloads currently served by the hub (not transfers between players)
- Disk usage and Mumble/bridge status
- Restart Hub button, implemented by supervised hub process exit/restart; no Docker socket is
  mounted. Host operators restart other services with Compose.
- Event countdown and announcements
- Release list with **Yank**, version pinning, and explicit force-update
- Member invite issue/revoke, user list, and revocation of admin invites and recovery codes.
  Creating admin invites or recovery codes and changing roles is **not** possible in the panel;
  these require the admin's desktop client (see Admin security)
- Client update channel/pin controls
- Audit log, shown only after an admin opens it

### Admin security

- Same browser-session rules as §4, with a distinct admin cookie and role check on every request.
- Never loopback-trusted.
- Someone may leave the panel open on the laptop, so it cannot create admin invites, create
  recovery codes, or change roles. Otherwise anyone at the laptop could take over an account or
  become an admin. The hub enforces this; these actions need NIP-98 from the desktop client.
- Admin invite codes are shown once at creation and never listed. The kiosk must not offer a way
  to a terminal.
- `hub create-admin <nickname>` prints a one-time admin invite, so no seeded passwords exist. It
  creates the first admin and can be run again later to add another.
- `hub recover-admin <nickname>` prints a `replace-key` code for an existing admin account. It
  refuses unknown nicknames and non-admin accounts.
- `hub browser-login <admin-nickname>` can bootstrap an admin browser session after that
  account exists; subsequent codes can be issued from the authenticated desktop client.

## 12. Data model (hub.db)

Names below are logical; migrations define exact types, foreign keys, indexes, and constraints.

```sql
users(id, nickname TEXT UNIQUE, role, ncryptsec_backup TEXT,
      created_at, last_seen_at)
user_keys(pubkey TEXT UNIQUE, user_id, created_at, activated_at,
          revoked_at, revocation_reason)
  -- application + partial unique index: at most one active key per user in v1

auth_events(event_id TEXT UNIQUE, pubkey, created_at, seen_at)

invites(id, code_hash TEXT UNIQUE, code, role, created_by, created_at,
        used_by, used_at, expires_at, revoked_at)
  -- code: plaintext for member invites only, NULL for admin invites
recovery_codes(id, code_hash TEXT UNIQUE, user_id, kind, created_by,
               created_at, used_at, expires_at, revoked_at)
  -- kind: fetch-backup | replace-key
browser_login_codes(code_hash TEXT UNIQUE, user_id, purpose,
                    created_at, used_at, expires_at)
browser_sessions(token_hash TEXT UNIQUE, user_id, purpose, csrf_token_hash,
                 created_at, expires_at, last_seen_at, revoked_at)

games(id, slug TEXT UNIQUE, title, description_md, owner_user_id, tags,
      created_at, yanked_at, pinned_release_id, forced_release_id)
releases(id, game_id, version, version_seq, signer_pubkey,
         manifest_json, manifest_sig, changelog_md, created_at, created_by,
         yanked_at, yank_reason, yanked_by)
  -- unique(game_id, version), unique(game_id, version_seq)
artifacts(sha256 TEXT UNIQUE, size, mime, filename, created_at)
artifact_uploads(id, uploader_user_id, expected_sha256, expected_size,
                 filename, mime, bytes_done, temp_path,
                 created_at, expires_at, completed_at)
release_artifacts(release_id, os, arch, sha256, filename, format, size)

client_channels(channel, target, arch, current_release_id,
                previous_release_id, pinned_release_id)

audit_log(seq INTEGER PRIMARY KEY, at, action, actor_type, actor_user_id, via, details_json)
```

Plus the `chat_*` and `kb_*` tables from §9 and §10. Mumble plaintext credentials are not
stored in hub.db. Member invite codes remain retrievable for the kiosk's current-code display;
admin invite, recovery, browser-login, session, and CSRF tokens are stored only as hashes.

## 13. API surface

Except for the explicitly public/auth routes and browser-session mode, desktop member calls
use NIP-98. Browser calls use the appropriate session plus CSRF for mutations. Admin role is
checked independently of transport.

```
# public metadata & auth
GET    /api/meta                         → versions, canonical URL, server time, Mumble URL
POST   /api/v1/auth/register             {invite_code, pubkey, nickname, ncryptsec, mumble_secret}
POST   /api/v1/auth/recovery/fetch       {nickname, recovery_code} → {ncryptsec}
POST   /api/v1/auth/recovery/replace-key {recovery_code, pubkey, ncryptsec, mumble_secret}
POST   /api/v1/auth/browser-codes        → one-time code for current user
POST   /api/v1/auth/keys/rotate          {new_pubkey, ncryptsec, old_key_sig, new_key_sig}
GET    /api/v1/users/{user_id}/keys      → key history with rotation proofs
POST   /api/v1/auth/mumble/rotate        {mumble_secret}
GET    /api/v1/auth/me                   → {user_id, active_pubkey, nickname, role}

# artifacts, catalogue & releases
POST   /api/v1/artifact-uploads
GET    /api/v1/artifact-uploads/{id}     → durable offset/status
PATCH  /api/v1/artifact-uploads/{id}     raw chunk + Upload-Offset
POST   /api/v1/artifact-uploads/{id}/complete
GET    /api/v1/artifacts/{sha256}        Range supported
GET    /api/v1/games                     ?tag=&q=
POST   /api/v1/games                     {slug, title, description_md}
GET    /api/v1/games/{slug}
POST   /api/v1/games/{slug}/releases     canonical manifest + detached sig
GET    /api/v1/releases/{id}
POST   /api/v1/releases/{id}/yank        {reason}; owner or admin
DELETE /api/v1/releases/{id}/yank        undo; admin desktop only
POST   /api/v1/games/{game_id}/yank      {reason}; admin
DELETE /api/v1/games/{game_id}/yank      undo; admin desktop only
GET    /api/v1/artifacts/{sha256}/peers  → LAN clients offering it, with grants
PUT    /api/v1/peers/{device_id}         {address, port, artifacts[]}

# chat
GET    /api/v1/rooms
POST   /api/v1/rooms                     {name, topic}
PATCH  /api/v1/rooms/{id}
GET    /api/v1/rooms/{id}/messages       ?before=&limit=
POST   /api/v1/rooms/{id}/messages
PATCH  /api/v1/messages/{id}             edit, author only
DELETE /api/v1/messages/{id}             tombstone, author or admin
PUT    /api/v1/messages/{id}/reactions/{emoji}
DELETE /api/v1/messages/{id}/reactions/{emoji}

# knowledge base
GET    /api/v1/kb
GET    /api/v1/kb/{collection}
POST   /api/v1/kb/{collection}/notes
GET    /api/v1/kb/notes/{id}
PUT    /api/v1/kb/notes/{id}             {base_rev, title, body_md, fields[]}
POST   /api/v1/kb/notes/{id}/fields/{pos}/verify {value}
DELETE /api/v1/kb/notes/{id}
POST   /api/v1/kb/notes/{id}/revert      {revision}
GET    /api/v1/kb/search                 ?q=
GET    /api/v1/kb/export

# admin
GET    /api/v1/admin/users               ?q=
GET    /api/v1/admin/invites             ?status=
POST   /api/v1/admin/invites             {role, expires_in_seconds}; role=admin desktop only
POST   /api/v1/admin/invites/{id}/revoke
POST   /api/v1/admin/recovery-codes      {user_id, kind}; desktop only
POST   /api/v1/admin/recovery-codes/{id}/revoke
PUT    /api/v1/admin/games/{game_id}/version {release_id|null, required}
POST   /api/v1/admin/client-channels/{channel}/pin {target, arch, release_id|null}
POST   /api/v1/admin/announcements       {text}
GET    /api/v1/admin/audit               ?before=&action=&user_id=&limit=
GET    /api/v1/admin/status              disk, Mumble, bridge, downloads

# websocket
WS     /ws/v1                            NIP-98 upgrade or same-origin browser session
```

Request/response bodies, errors, rate limits, and WebSocket events are defined normatively
in [`spec/protocol`](../protocol/README.md), not by this summary alone.

## 14. Deployment, backup & restore

The [`hub/`](../../hub/README.md) folder contains the [`Dockerfile`](../../hub/Dockerfile),
[`compose.yaml`](../../hub/compose.yaml), and the [setup guide](../../hub/deploy/README.md). For now, the laptop builds the
image itself; the [planned releases](#releases-planned) will contain it ready to run. Voice adds two optional services later:

- `murmur`, a pinned Mumble server with `64738/tcp` and `64738/udp`, its data in `data/mumble`, and Ice on port
  6502 that is **not** published.
- `voicebridge`, which only the hub can reach.

The hub never depends on them.

- Host firewall: open `8080/tcp`, `64738/tcp`, `64738/udp`.
- Configure the host's Avahi hostname explicitly as `lanbox`; do not assume it accidentally
  matches. RFC 6762/mDNS must work on the wired network.
- Containers start again on boot by themselves (`restart: unless-stopped`).
- Hub reconnects to voicebridge in the background. Voice health does not gate hub startup.
- Release automation pins versions/digests and records them in the release notes; `latest` is
  not used for reproducible deployments.
- The hub container never receives `/var/run/docker.sock`.

### Backup

A normal `tar` of live SQLite database/WAL files is not a valid backup strategy.

v1 uses a short maintenance window:

1. Announce the maintenance window and stop writes.
2. `docker compose stop hub voicebridge murmur`.
3. Back up `data/hub`, `data/mumble`, Compose configuration, pinned versions, and required
   environment secrets. Encrypt the backup because it contains sensitive account metadata,
   `ncryptsec` ciphertext, invite capabilities, and Mumble state.
4. Verify the archive and store at least one copy off the hub.
5. Start services and run hub integrity checks plus Mumble connectivity checks.

A restore drill onto a clean host is required
before relying on the backup. Online SQLite backup/snapshot automation can be added later
without changing the artifact format.

## 15. Platform targets & signing

The release pipeline maintains an actual OS/version test matrix. Statements below are support
expectations, not guarantees that unsigned/ad-hoc binaries bypass every OS security feature.

### Windows — zip, unsigned initially

- SmartScreen can warn based on publisher and file reputation; mark-of-the-web is not the only
  relevant signal. Unsigned releases start without publisher reputation, and enterprise/Smart
  App Control policy may prevent bypassing warnings.
- When a warning is shown and local policy allows it, "More info → Run anyway" is the
  documented path. Users verify that the file came from the clan hub.
- Client updates are verified like games, separately from Windows publisher signing.
- Windows Firewall may prompt for Mumble/network access.

### Linux — tar.gz

- Build in a pinned Ubuntu 22.04-compatible environment so glibc remains old enough for the
  supported distro matrix.
- WebKitGTK 4.1 comes from the distribution; the landing page names the package to install.

### macOS — ad-hoc initially, optional Developer ID after that

- Ad-hoc sign the app bundle for local/LAN distribution. Gatekeeper behaviour depends on the
  macOS version, quarantine state, signature, and local policy; "no quarantine attribute" is
  not treated as a universal clean-launch guarantee.
- Delivery is the hub's `install.sh`. Files loaded with `curl` carry no quarantine mark, so Gatekeeper normally does
  not block the client. The script checks the archive against the hash in the release.
- The build runs on a member's Mac, later on GitHub, and makes one client for Apple and Intel processors.
- Self-update must keep the app bundle's signature valid; this is tested before macOS is offered.
- Notarization requires a proper **Developer ID** signing/notarization pipeline, not ad-hoc
  signing. If a clan member provides that identity, the project must define a controlled build,
  hardened-runtime, signing, and notarization process rather than treating notarization as an
  arbitrary post-processing step.
- Mumble client installation is documented separately for supported macOS releases.

## 16. Moving to a VPS later

| Concern | Change |
|---|---|
| Public URL | Set canonical `MIESE_PUBLIC_URL`; clients are re-invited/repointed if the origin changes |
| TLS | HTTPS reverse proxy in front is mandatory; enable `Secure` + `__Host-` cookie mode |
| NIP-98 URLs | Proxy preserves the canonical external origin used in signed URL tags |
| Discovery | DNS + invite links replace `.local` + QR-only discovery |
| Registration | `MIESE_ALLOW_REGISTRATION=disabled` by default; enable invite-only only as needed |
| Recovery | Keep one-time recovery codes, generic responses, and strict per-IP/user rate limits |
| Rate limiting | Apply to register, all recovery routes, browser-code exchange, and KB verify |
| Firewall | Reachable HTTPS and UDP 64738 for Mumble |
| Admin panel | Same session rules; never loopback-trust; consider restricting by network policy |
| Data | Restore the verified backup procedure, including required secrets and Mumble state |
| Trust | HTTPS protects transport; signed releases remain necessary |

A VPS move is configuration plus a tested migration/restore, not a claim that an unsafe public
HTTP deployment becomes safe merely by changing one environment variable.

## 17. Build order

0. **Protocol skeleton** — repository boundaries, stable users/keys, `/api/v1`,
   canonical signing bytes, recovery/browser-auth decisions, schemas, and golden vectors.
1. **Compose + Go hub skeleton** — SQLite, migrations, invites, stable users/keys, NIP-49
   custody, NIP-98 + replay store, recovery codes, browser sessions, and the audit log.
2. **Catalogue + artifact plumbing** — content-addressed objects, explicit resumable upload
   sessions, Range downloads, quotas/cleanup, and transactional release finalization.
3. **Tauri client vertical slice** — Svelte shell, keygen/backup/local unlock, registration,
   browse, safe download/extract/verify/install, signed launch target, and uninstall.
4. **Ownership & integrity** — manifest vectors, immutable releases, monotonic versions,
   key history/rotation, yanks/pins/force policy, and `/ws/v1` notifications.
5. **Murmur + voicebridge** — independent Mumble credential rotation, registered-user ACL
   profile, room/channel sync, and optional-service recovery.
6. **Chat rooms** — schema, REST history, WebSocket push/reconnect, mentions, attachments,
   reactions, moderation, FTS5, and browser-code phone login.
7. **Knowledge base** — collections, fields, templates, revisions, PHC secret hashes, FTS5,
   offline read-only cache, and export.
8. **Landing + administration** — kiosk view, admin page in the client, announcements, invites/recovery, release/yank,
   client releases, status, and the audit log.
9. **Client self-update** — `@miese-client` on the hub, swap and restart, going back after a broken
   update, and zip/tar.gz for the first install.
10. **Release hardening** — compatibility tests, malicious-archive tests,
    interrupted upload/update tests, voice-outage tests, platform test matrix, and backup
    restore drill.

Steps 0–4 are load-bearing; everything after leans on them. Security and compatibility tests
start with the first vertical slice rather than being deferred to step 10.

## 18. Risks & non-goals

| Item | Note |
|---|---|
| Plain HTTP LAN | Trusted wired LAN only; no confidentiality, HTTPS mandatory off-LAN |
| Anonymous/offline password attacks | Backup fetch requires a one-time code; weak passwords remain a risk after ciphertext theft |
| Malicious author | Policy plus signatures, yank, visible changelogs, offered updates |
| Malicious hub/host admin | Can alter unsigned state/availability; signed artifacts limit silent changes |
| Venue Wi-Fi with AP isolation | Mandate wired; hub must be wired |
| Bandwidth | 15 clients × several GB saturates 1 GbE; clients share complete downloads on the LAN |
| Hub custody of `ncryptsec` | Backup custodian only; ciphertext is still sensitive password-guessing material |
| Mumble credential recovery | Rotate after key recovery; no plaintext Mumble backup in hub.db |
| Hash-only KB secrets | Weak secrets can be guessed offline after DB theft; plaintext cannot be displayed |
| Save preservation | Best-effort for arbitrary games; no universal guarantee |
| No sandbox for games | Accepted clan trust model; safe extraction and verified hashes are not sandboxing |
| Private rooms / DMs | Out of scope for v1 |
| Online play | Out of scope for v1 |

## 19. Open items for later

- Sharing pieces while still downloading
- Delta patches
- More granular multi-device key management and hardware-backed keys
- Automated online SQLite/Mumble snapshots
- Private rooms and direct messages
- Lobby & join codes ("hosting X, 3/4, click to join")
- Presence ("looking for players"), clip & screenshot wall
- Tournament bracket, schedule, results, scoreboard
- Spectate / LAN stream
- Achievements, ratings, "most played this LAN"
- File drop between users (same artifact pipeline)
- Mobile-friendly PWA variant of chat + KB
- Public hosted MkDocs site when the clan chooses to publish documentation

## 20. Normative references

[`spec/protocol`](../protocol/README.md) defines exact profiles and test vectors for these external contracts:

- [NIP-49 — Private Key Encryption (`ncryptsec`)](https://github.com/nostr-protocol/nips/blob/master/49.md)
- [NIP-98 — HTTP Auth](https://github.com/nostr-protocol/nips/blob/master/98.md)
- [RFC 8785 — JSON Canonicalization Scheme](https://www.rfc-editor.org/rfc/rfc8785)
- [BIP-340 — Schnorr Signatures for secp256k1](https://github.com/bitcoin/bips/blob/master/bip-0340.mediawiki)
- [HTTP cookie prefix requirements](https://developer.mozilla.org/en-US/docs/Web/HTTP/Guides/Cookies#cookie_prefixes)
- [Apple notarization requirements](https://developer.apple.com/documentation/security/notarizing-macos-software-before-distribution)
- [Microsoft SmartScreen reputation guidance](https://learn.microsoft.com/en-us/windows/apps/package-and-deploy/smartscreen-reputation)
