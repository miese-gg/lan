import type { components, operations } from "./schema";

export type Game = components["schemas"]["Game"];
export type GameList = components["schemas"]["GameList"];
export type Players = components["schemas"]["GamePlayers"];
export type Release = components["schemas"]["Release"];
export type ReleaseHistory = components["schemas"]["ReleaseHistory"];
export type GameQuery = NonNullable<operations["listGames"]["parameters"]["query"]>;

/** The entry for this client itself. The hub publishes it; it is the only game without an owner. */
export const CLIENT_ID = "@miese-client";

/** Every call the interface makes to a hub. Screens must not reach a hub in any other way. */
export interface Hub {
  /** Fails if the hub can't be reached. */
  check(): Promise<void>;
  listGames(query: GameQuery): Promise<GameList>;
  getGame(gameId: string): Promise<Game>;
  getRelease(releaseId: string): Promise<Release>;
  /** What is new in each version, a few at a time from the newest to the oldest. */
  listReleases(gameId: string, before?: number): Promise<ReleaseHistory>;
  /** Returns a picture as an address that an image can show. */
  getPicture(sha256: string): Promise<string>;
}

/** `code` is the hub's machine-readable error, or one of the client's own, such as "offline". */
export class HubError extends Error {
  constructor(readonly code: string) {
    super(`Hub error: ${code}`);
    this.name = "HubError";
  }
}

export function describeError(error: unknown): string {
  const code = error instanceof HubError ? error.code : "";
  switch (code) {
    case "offline":
      return "The hub can't be reached. Check that you are connected to the LAN by cable.";
    case "invalid_address":
      return "This is not a valid hub address. It looks like lanbox.local or lanbox.local:8080.";
    case "not_a_hub":
      return "There is no miese.gg hub at this address, or it is too old or too new for this client.";
    case "wrong_clock":
      return "This computer's clock differs from the hub's by more than a minute. Set the time, then try again.";
    case "registration_rejected":
      return "The invite code is wrong, already used, or expired. Ask an admin for a new one.";
    case "nickname_taken":
      return "This nickname is already taken. Choose another one; your invite code still works.";
    case "wrong_password":
      return "The password is wrong.";
    case "storage_failed":
      return "The client couldn't read or save your account on this computer. Check the free disk space and folder permissions.";
    case "authentication_required":
      return "The hub doesn't accept your account. Perhaps your key was replaced, or the hub was set up again.";
    case "disk_full":
      return "There is not enough free disk space.";
    case "damaged_download":
      return "The download arrived damaged several times. Try again.";
    case "invalid_release":
      return "This release doesn't match its author's signature or file list, so it was not installed. Tell the author.";
    case "author_key_changed":
      return "The author's key is different from before, so this release was not installed. Ask the author or an admin.";
    case "release_withdrawn":
      return "This version has just been withdrawn.";
    case "unsupported_system":
      return "This version is not available for your system.";
    case "not_opened":
      return "This computer has no program that can open it.";
    case "game_busy":
      return "The game is running or being changed. Close it first, then try again.";
    case "update_busy":
      return "A game is running or being changed. Close it first, then restart.";
    case "update_failed":
      return "The new version of the client didn't start, so the previous one is back. Tell an admin.";
    case "update_not_writable":
      return "There is a new version of the client, but it can't change its own folder. Move the client to a folder of your own, then start it again.";
    case "client_folder":
      return "This folder doesn't contain a finished client. It needs windows.zip, linux.tar.gz, or macos.tar.gz.";
    case "client_version_rejected":
      return "This hub already had this version or a higher one. Build the client again with a higher version.";
    case "client_invalid":
      return "The hub couldn't use one of these files. Files from GitHub must be unpacked once first: the client is the windows.zip or tar.gz inside.";
    case "update_wrong_key":
      return "The hub offers a new version of the client that isn't signed with its known key, so it was not installed. Tell an admin: this may be a false hub.";
    case "update_renamed":
      return "There is a new version of the client, but this one can't update itself because its file or folder was renamed. Download the new version from the hub's start page.";
    case "not_installed":
      return "The game is not installed.";
    case "game_not_started":
      return "The game couldn't be started. Its program is missing or doesn't run on this system.";
    case "build_empty":
      return "This folder has no files.";
    case "build_links":
      return "This folder contains links, which can't be published. Replace them with the real files.";
    case "build_names":
      return "Some file names don't work on every system. Avoid ? * : < > | \" and names that differ only in capitals.";
    case "build_no_program":
      return "There is no program for this system in the folder. Choose the folder with the finished, exported game.";
    case "build_changed":
      return "The files changed since you chose the folder. Choose it again.";
    case "game_id_conflict":
      return "This ID is already used by another game. Choose a different one.";
    case "release_version_conflict":
      return "This version already exists. Choose a new version name.";
    case "release_sequence_conflict":
      return "Another release was published at the same moment. Try again.";
    case "release_state_rejected":
      return "This game or version was withdrawn.";
    case "release_ownership_rejected":
      return "Only the owner can publish to this game.";
    case "game_ownership_rejected":
      return "Only the owner and admins can change this game.";
    case "picture_unreadable":
      return "This file can't be opened as a picture. Choose a PNG, JPEG, or WebP file.";
    case "picture_too_large":
    case "picture_invalid":
      return "The hub didn't accept this picture. Choose another one.";
    case "screenshots_full":
      return "The game already has 6 screenshots. Remove one first.";
    case "admin_required":
      return "Only admins can do this, and you are not an admin anymore.";
    case "code_already_used":
      return "Somebody has just used this invite, so it can't be revoked.";
    case "invalid_request":
      return "Something in the form isn't allowed. Check what you entered.";
    case "game_not_found":
      return "This game doesn't exist on the hub.";
    case "not_found":
      return "The hub is older than this client and can't do this yet. Update the hub.";
    case "rate_limited":
      return "Too many requests. Wait a moment and try again.";
    default:
      return "The hub couldn't answer. Try again.";
  }
}

/** Reads the release notes from the manifest text. Returns null if they can't be read. */
export function releaseNotes(release: Release): string | null {
  try {
    const manifest: unknown = JSON.parse(release.manifest_json);
    if (typeof manifest === "object" && manifest !== null && "changelog_md" in manifest) {
      return typeof manifest.changelog_md === "string" ? manifest.changelog_md : null;
    }
  } catch {
    // Unreadable manifests are reported like missing notes.
  }
  return null;
}
