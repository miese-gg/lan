# Changelog

All notable changes for people who play, publish, or run a hub. Hub and client share one version number.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and versions follow
[Semantic Versioning](https://semver.org/spec/v2.0.0.html). Before 1.0.0, every version may change how hub and
client work together, so update the hub first, then the client.

## [Unreleased]

### Added

- Every release has a finished hub for Docker, with the clients for all three systems inside. The LAN hub no longer
  has to be built, and updating it also updates everyone's client.

### Changed

- Updating the LAN hub is now `git pull`, `docker compose pull`, and `docker compose up -d`.

### Fixed

- The dashes of an invite code appear by themselves while you type it.
- On a game's page, screenshots no longer squeeze the details in a window of normal size.

## [0.1.3] - 2026-12-31

The hub changes its database at the first start. Make a [backup](hub/deploy/README.md#backup) before you update, and
update the hub before the client.

### Added

- Games tell how many people can play, such as 1–6. Games from before ask for it when you edit them.
- "Browse local files" on the page of an installed game opens its folder.
- The library shows the tags of each game. A click shows all games with that tag.
- The description on a game's page can be folded away.
- The client shows its version and a link to the source code, at the bottom left.
- `make install` installs the Linux client for your user.
- Every version has a [release page](https://github.com/miese-gg/lan/releases) with the clients for all three systems.

### Changed

- The Publish page lists your games, each with a button for a new version. A new game is created and published in one
  step.

### Fixed

- The client finds the hub again by itself after a lost connection, and loads the open page again. Before, it stayed
  offline until you clicked something.
- A single lost request or a connection that died during standby no longer shows the hub as offline.
- The client still reaches the hub if the network doesn't find the name `lanbox.local` for a moment.

## [0.1.2] - 2026-12-30

### Added

- `deploy/kiosk.sh stop` closes the kiosk screen, and `uninstall` no longer shows it after login.
- The kiosk screen and the start page show the version of the hub.
- `make backup` copies the hub's data.

### Removed

- `make up` and `make down`. Use `docker compose up -d --build` and `docker compose stop`.

### Fixed

- The hub shows its real version instead of `0.1.0-dev.0`.
- Built clients contain their real version, too. It comes from the newest Git tag.
- The Windows client built by GitHub no longer crashes at its start.

## [0.1.1] - 2026-12-30

The hub changes its database at the first start. Make a [backup](hub/deploy/README.md#backup) before you update.

### Added

- Games can have up to six screenshots, which open large with a click.
- The game page shows what is new in all versions, from the newest to the oldest.
- Admins can choose the client for Windows, Linux, and macOS one by one. Systems that they leave out keep their
  current file.
- The hub's start page also offers the macOS client as a download.

### Changed

- The game page shows the details next to the picture. Description and release notes use the full width below.
- Every new or edited game needs a description, and every new version needs release notes.

### Fixed

- Invite codes can be typed in small letters.

## [0.1.0] - 2026-12-30

First version.

### Added

- Hub: runs with Docker on a computer in the LAN, without internet. It has a start page with the client and a kiosk
  screen that shows an invite code and the newest games.
- Accounts: join with an invite code. Your key stays on your computer, protected by your password.
- Games: find, install, update, play, and remove them. Every download is checked against its author's signature.
- Publishing: offer your own games for Windows, Linux, and macOS, with a picture, a description, and release notes.
- Administration in the client: invites, users, withdrawing games and versions, and choosing the version for everyone.
- Client for Windows, Linux, and macOS that updates itself from the hub.

[Unreleased]: https://github.com/miese-gg/lan/compare/v0.1.3...HEAD
[0.1.3]: https://github.com/miese-gg/lan/compare/v0.1.2...v0.1.3
[0.1.2]: https://github.com/miese-gg/lan/compare/v0.1.1...v0.1.2
[0.1.1]: https://github.com/miese-gg/lan/compare/v0.1.0...v0.1.1
[0.1.0]: https://github.com/miese-gg/lan/releases/tag/v0.1.0
