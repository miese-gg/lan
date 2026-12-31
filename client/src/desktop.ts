// The connection to the desktop app. It holds the key and talks to the hub; this side never sees either.
import { Channel, invoke } from "@tauri-apps/api/core";
import type { Admin } from "./admin.svelte";
import { HubError, type Hub } from "./api/hub";
import type { AuthIdentity } from "./frame";
import { offeredRelease, type InstalledGame, type Installer, type Platform } from "./library.svelte";
import type { Publisher, PublishStep } from "./publisher";
import type { Updater } from "./updating.svelte";

export type SessionState =
  | { status: "none" }
  | { status: "locked"; hub: string; user: AuthIdentity }
  | { status: "ready"; hub: string; user: AuthIdentity };

export interface JoinRequest {
  hub: string;
  inviteCode: string;
  nickname: string;
  password: string;
}

/** This program itself. */
export interface About {
  version(): Promise<string>;
  /** Opens the source code in the browser. */
  openSource(): Promise<void>;
}

export interface Desktop {
  session(): Promise<SessionState>;
  join(request: JoinRequest): Promise<SessionState>;
  unlock(password: string): Promise<SessionState>;
  games(): Promise<{ platform: Platform; installed: InstalledGame[] }>;
  installer: Installer;
  publisher: Publisher;
  updater: Updater;
  admin: Admin;
  about: About;
  /** `ononline` hears after every request whether the hub could be reached. */
  hub(ononline: (online: boolean) => void): Hub;
}

async function call<T>(command: string, args?: Record<string, unknown>): Promise<T> {
  try {
    return await invoke<T>(command, args);
  } catch (failure) {
    const code = typeof failure === "object" && failure !== null && "code" in failure ? String(failure.code) : "unexpected";
    throw new HubError(code);
  }
}

export const desktop: Desktop = {
  session: () => call("session"),
  join: (request) => call("join", { ...request }),
  unlock: (password) => call("unlock", { password }),
  games: () => call("games"),
  installer: {
    async install(game, _size, onprogress) {
      const onProgress = new Channel<number>();
      onProgress.onmessage = onprogress;
      await call("install", { gameId: game.game_id, releaseId: offeredRelease(game)?.release_id, onProgress });
    },
    play: (game) => call("play", { gameId: game.gameId }),
    browse: (game) => call("browse_game", { gameId: game.gameId }),
    uninstall: (game) => call("uninstall", { gameId: game.gameId }),
  },
  publisher: {
    createGame: (game) => call("create_game", { ...game }),
    editGame: (game) => call("edit_game", { ...game }),
    setPicture: (gameId, picture) => call("set_picture", { gameId, jpeg: picture && picture.slice(picture.indexOf(",") + 1) }),
    addScreenshot: (gameId, picture) => call("add_screenshot", { gameId, jpeg: picture.slice(picture.indexOf(",") + 1) }),
    removeScreenshot: (gameId, sha256) => call("remove_screenshot", { gameId, sha256 }),
    chooseBuild: (os) => call("choose_build", { os }),
    async publish(release, onstep) {
      const onProgress = new Channel<PublishStep>();
      onProgress.onmessage = onstep;
      await call("publish", { ...release, onProgress });
    },
  },
  about: {
    version: () => call("version"),
    openSource: () => call("open_source"),
  },
  updater: {
    check: () => call("check_update"),
    restart: () => call("restart_update"),
  },
  admin: {
    listUsers: (after) => call("list_users", { after }),
    listInvites: (after) => call("list_invites", { after }),
    createInvite: (role, seconds) => call("create_invite", { role, seconds }),
    revokeInvite: (inviteId) => call("revoke_invite", { inviteId }),
    withdrawGame: (gameId, reason) => call("withdraw_game", { gameId, reason }),
    withdrawRelease: (releaseId, reason) => call("withdraw_release", { releaseId, reason }),
    chooseVersion: (gameId, releaseId, required) => call("choose_version", { gameId, releaseId, required }),
    chooseClient: (system) => call("choose_client", { system }),
    async publishClient(version, systems, onstep) {
      const onProgress = new Channel<PublishStep>();
      onProgress.onmessage = onstep;
      await call("publish_client", { version, systems, onProgress });
    },
  },
  hub(ononline) {
    async function ask<T>(command: string, args: Record<string, unknown>): Promise<T> {
      try {
        const answer = await call<T>(command, args);
        ononline(true);
        return answer;
      } catch (error) {
        ononline(!(error instanceof HubError && error.code === "offline"));
        throw error;
      }
    }
    // A hash always stands for the same picture, so each one is loaded only once.
    const pictures = new Map<string, Promise<string>>();
    return {
      check: () => ask("check_hub", {}),
      getPicture(sha256) {
        const known = pictures.get(sha256);
        if (known) return known;
        const loading = ask<string>("get_picture", { sha256 });
        pictures.set(sha256, loading);
        loading.catch(() => pictures.delete(sha256));
        return loading;
      },
      listGames: (query) => ask("list_games", { query }),
      getGame: (gameId) => ask("get_game", { gameId }),
      getRelease: (releaseId) => ask("get_release", { releaseId }),
      listReleases: (gameId, before) => ask("list_releases", { gameId, before }),
    };
  },
};

/** Writes an invite code as the hub shows it: "7k2q9fxm" becomes "7K2Q-9FXM". While typing, a dash also follows a full group. */
export function formatCode(text: string, typing: boolean): string {
  const groups = text.toUpperCase().replace(/[^A-Z0-9]/g, "").match(/.{1,4}/g) ?? [];
  const more = typing && groups.length < 3 && groups.at(-1)?.length === 4;
  return groups.join("-") + (more ? "-" : "");
}

/** Reads an invite link such as miesegg://join?hub=...&code=..., which people may paste as a whole. */
export function parseInvite(text: string): { hub: string; code: string } | null {
  const match = /^\s*miesegg:\/\/join\/?\?(.*?)\s*$/i.exec(text);
  const values = new URLSearchParams(match?.[1]);
  const hub = values.get("hub");
  const code = values.get("code");
  return hub && code ? { hub: hub.replace(/^http:\/\//, ""), code } : null;
}
