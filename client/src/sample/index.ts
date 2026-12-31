// A pretend hub and installer. They contact nothing, download nothing, and start nothing.
import { HubError, releaseNotes, type Game, type Hub, type Release } from "../api/hub";
import type { Session } from "../frame";
import { Library, type Installer } from "../library.svelte";
import { sampleGames, samplePicture, sampleReleases } from "./games";

export const scenarios = {
  normal: "Normal",
  empty: "Empty library",
  offline: "Hub offline",
  "download-fails": "Download fails",
} as const;
export type Scenario = keyof typeof scenarios;

export interface Sample {
  session: Session;
  hub: Hub;
  library: Library;
}

/** Approximates the comparison in the spec; JavaScript has no full Unicode case folding. */
function fold(text: string): string {
  return text.normalize("NFC").toUpperCase().toLowerCase().normalize("NFC");
}

const wait = (ms: number) => new Promise<void>((resolve) => setTimeout(resolve, ms));

export function sampleHub(games: Game[], releases: Release[], delay = 0): Hub {
  const find = async <T>(item: T | undefined, code: string): Promise<T> => {
    await wait(delay);
    if (item === undefined) throw new HubError(code);
    return item;
  };
  return {
    check: async () => {},
    async listGames({ q, tag, after, limit = 50 }) {
      await wait(delay);
      const matches = games
        .filter((game) => !game.yanked_at && game.game_id !== "@miese-client")
        .filter((game) => after === undefined || game.game_id > after)
        .filter((game) => tag === undefined || game.tags.includes(tag))
        .filter((game) => q === undefined || [game.title, game.game_id].some((text) => fold(text).includes(fold(q))))
        .sort((a, b) => (a.game_id < b.game_id ? -1 : 1));
      const page = matches.slice(0, limit);
      return { games: page, next_after: matches.length > page.length ? page.at(-1)!.game_id : null };
    },
    getGame: (gameId) => find(games.find((game) => game.game_id === gameId), "game_not_found"),
    getRelease: (releaseId) => find(releases.find((release) => release.release_id === releaseId), "release_not_found"),
    async listReleases(gameId, before = Infinity) {
      await wait(delay);
      const older = releases
        .filter((release) => release.game_id === gameId && !release.yanked_at && release.version_seq < before)
        .sort((a, b) => b.version_seq - a.version_seq);
      const page = older.slice(0, 5).map((release) => ({ ...release, changelog_md: releaseNotes(release) ?? "" }));
      return { releases: page, next_before: older.length > page.length ? page.at(-1)!.version_seq : null };
    },
    getPicture: () => find(samplePicture, "picture_not_found"),
  };
}

const offline = async (): Promise<never> => {
  throw new HubError("offline");
};
const offlineHub: Hub = { check: offline, listGames: offline, getGame: offline, getRelease: offline, listReleases: offline, getPicture: offline };

export function sampleInstaller(fails: boolean, tick = 120): Installer {
  return {
    async install(_game, size, onprogress) {
      for (let step = 1; step <= 25; step++) {
        await wait(tick);
        if (fails && step === 15) throw new Error("Simulated failure");
        onprogress((size * step) / 25);
      }
    },
    play: async () => {},
    browse: async () => {},
    uninstall: async () => false,
  };
}

export function createSample(scenario: Scenario, speed: { delay?: number; tick?: number } = {}): Sample {
  const empty = scenario === "empty";
  const installed = [
    { gameId: "miese-pack", title: "Miese Pack", version: "1.4.1", versionSeq: 16 },
    { gameId: "hedgewars", title: "Hedgewars", version: "1.1.0-beta", versionSeq: 5 },
    { gameId: "sauerbraten", title: "Sauerbraten", version: "2026-12", versionSeq: 3 },
    { gameId: "openarena", title: "OpenArena", version: "0.8.8-miese", versionSeq: 2 },
  ];
  return {
    session: {
      online: scenario !== "offline",
      address: "http://lanbox.local",
      user: {
        user_id: "user_01J3MIESE7K2Q9F4",
        active_pubkey: "4f355bdcb7cc0af728ef3cceb9615d90684bb5b2ca5f859ab0f0b704075871aa",
        nickname: "flo",
        role: "member",
      },
    },
    hub: scenario === "offline" ? offlineHub : sampleHub(empty ? [] : sampleGames, sampleReleases, speed.delay ?? 150),
    library: new Library({ os: "linux", arch: "x86_64" }, sampleInstaller(scenario === "download-fails", speed.tick), empty ? [] : installed),
  };
}
