import type { components, operations } from "./schema";

export type Game = components["schemas"]["Game"];
export type GameList = components["schemas"]["GameList"];
export type Release = components["schemas"]["Release"];
export type GameQuery = NonNullable<operations["listGames"]["parameters"]["query"]>;

/** Every call the interface makes to a hub. Screens must not reach a hub in any other way. */
export interface Hub {
  listGames(query: GameQuery): Promise<GameList>;
  getGame(gameId: string): Promise<Game>;
  getRelease(releaseId: string): Promise<Release>;
}

/** `code` is the hub's machine-readable error, or "offline" if no hub answered. */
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
    case "game_not_found":
      return "This game doesn't exist on the hub.";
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
