# Distributing the Client v1

The hub distributes the client itself. A hub contains the client that belongs to it, signs it with its own key, and
offers it to new players and to installed clients. This document supplements `GET /api/meta` and
`POST /api/v1/admin/client` in [`openapi/hub-v1.yaml`](../openapi/hub-v1.yaml) and the rules for [games](./game-catalogue.md).

## The entry

The client is the game `@miese-client`. The hub creates it at its first start, before anyone has an account, and
without an audit entry.

- Its `owner` is `null`. It is the only game without an owner.
- It is never listed, and it cannot be edited, withdrawn as a whole, or given a version rule.
- Nobody can [publish](./release-publication.md) to it with a signature of their own, not even an admin. The hub signs
  every release of it: the client it contains, or one that [an admin uploaded](#publishing-an-uploaded-client).
- Admins can [withdraw a release](./release-control.md) of it. Then the release before it is offered.

## The hub's key

- The hub creates a secp256k1 key at its first start and keeps it with its database, so that a backup contains it.
- `hub_pubkey` in `GET /api/meta` is the public part. It never changes while the database exists.
- The hub signs only releases of `@miese-client` with it, using the same
  [signing profile](../signing/release-manifest.md) as authors. It never signs games or requests.
- The secret part never appears in logs, responses, or error messages.

## Publishing the built-in client

A hub may be shipped with one version of the client for one or more of Windows, Linux, and macOS. At every start, it
compares that version with the releases that it has signed with its key, including withdrawn ones:

- It publishes the built-in version if it has not signed any release yet, or if the version is higher than all of
  them. A withdrawn version is therefore not published again, and an older hub never replaces a newer client.
- Otherwise it changes nothing.

Versions are compared by the precedence of [Semantic Versioning 2.0.0](https://semver.org), so `0.2.0-rc.1` is lower
than `0.2.0`, and `0.10.0` is higher than `0.9.0`. Build metadata (`+…`) is not allowed. This comparison is only for
the hub's own releases; everyone else orders releases by `version_seq`.

The release follows all rules of the [manifest](../validation/release-manifest.md):

- `signer_pubkey` is the hub's key, and `version_seq` is the next number. `changelog_md` is empty.
- Windows and Linux use `x86_64`. The macOS archive contains one client for both kinds of processors, so the manifest
  lists it twice, for `aarch64` and `x86_64`.
- The files, the release, and a `release_publish` [audit entry](../auth/audit-log.md) with the actor `host` commit
  together. The files get no audit entry of their own.

If the built-in client is damaged or cannot be saved, the hub publishes nothing, logs the reason, and starts anyway.
It tries again at the next start.

## Publishing an uploaded client

A hub without a built-in client, or one that needs a fix during the party, can get a client from an admin:

1. The admin [uploads](./artifact-uploads.md) one archive for each system.
2. `POST /api/v1/admin/client` names the `version` and the SHA-256 of each archive under `archives`, with the keys
   `windows` (zip), `linux`, and `macos` (both tar.gz). At least one is required.
3. The hub checks that the user is currently an admin, that the version is valid and higher than all versions it has
   signed before, and that every archive can be read completely and contains the client.
4. It builds and signs the release like that of a built-in client, and commits it with a `release_publish` audit entry
   that names the admin. The answer is the resulting game.

People get only what the newest release contains. For systems that the admin doesn't want to change, clients therefore
name the archive of the current release again. The hub still has it, so nothing is uploaded.

A later hub replaces an uploaded client as soon as its built-in version is higher. Versions such as `0.2.0-dev.1` are
therefore better than `0.2.0` for builds of one's own.

| Status | Error | Meaning |
|---|---|---|
| `400` | `invalid_request` | Invalid fields, or not a semantic version |
| `403` | `admin_required` | Not currently an admin |
| `409` | `client_version_rejected` | The version is not higher than all earlier ones |
| `422` | `release_artifacts_missing` | An archive was not uploaded |
| `422` | `client_invalid` | An archive is damaged or doesn't contain the client |
| `503` | `game_unavailable` | Nothing was published |

## The first download

People without an account need the client first. The hub offers the current release without sign-in:

- `GET /download/windows`, `/download/linux`, and `/download/macos` return the archive with its original bytes and a
  readable file name. They support `HEAD` and single ranges.
- `GET /install.sh` returns a script that installs the macOS client: it downloads the archive, compares its hash, and
  unpacks it. macOS blocks unsigned apps that a browser downloaded, but not those loaded this way.
- If there is none for that system, the hub answers `404`.

This is the only game file that can be loaded without an account.

## Updating

A client remembers `hub_pubkey` when it joins a hub. A client that has an account but no remembered key remembers the
key at its next connection. After that, it MUST NOT replace the remembered key.

Before it installs an update, a client checks in this order:

1. The offered release has a higher `version_seq` than the installed one. Otherwise there is no update; a client
   never goes back on its own.
2. The manifest and its signature are valid, and its `game_id` is `@miese-client`.
3. Its `signer_pubkey` equals the remembered key. Otherwise the client refuses the update and says that the hub's key
   has changed.
4. It contains the client for this system. Otherwise there is no update.

What the hub says about itself, such as a new `hub_pubkey`, never decides about an update.

### What this protects against

- A false hub on the network cannot send updates to clients that have joined.
- Whoever has an admin's key can: the hub signs what an admin uploads. The audit log shows who it was.
- It does not protect the first download or the first connection, and not against someone who controls the real hub.
- If the hub's key is lost, its database is lost too, and everyone has to join again anyway.

## Validation

```bash
uv sync --frozen
uv run python tools/generate_client_vectors.py
uv run python tools/validate_client.py
```

[`client-v1.json`](../test-vectors/client-v1.json) covers a release signed by a hub, version precedence, what a hub
publishes at its start or for an admin, and which updates a client accepts.
