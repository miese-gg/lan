import type { Game, Hub } from "./api/hub";

export interface Platform {
  os: string;
  arch: string;
}

export interface InstalledGame {
  gameId: string;
  title: string;
  version: string;
  versionSeq: number;
}

export interface Transfer {
  gameId: string;
  title: string;
  version: string;
  size: number;
  received: number;
  state: "running" | "done" | "failed";
}

/** Work done on this computer. The desktop shell will provide the real one. */
export interface Installer {
  /** Resolves only after the game is completely installed. */
  install(game: Game, size: number, onprogress: (received: number) => void): Promise<void>;
  play(game: InstalledGame): Promise<void>;
}

export type GameState = "no-release" | "withdrawn" | "unsupported" | "available" | "downloading" | "update" | "installed";

export function targetFor(game: Game, platform: Platform) {
  return game.latest_release?.targets.find((target) => target.os === platform.os && target.arch === platform.arch);
}

/** Only `version_seq` decides what is newer. Version names are free text. */
export function gameState(game: Game, platform: Platform, installed?: InstalledGame, transfer?: Transfer): GameState {
  if (transfer?.state === "running") return "downloading";
  const target = targetFor(game, platform);
  if (installed) {
    const newer = (game.latest_release?.version_seq ?? 0) > installed.versionSeq;
    return newer && target && !game.yanked_at ? "update" : "installed";
  }
  if (game.yanked_at) return "withdrawn";
  if (!game.latest_release) return "no-release";
  return target ? "available" : "unsupported";
}

/** Installed games, transfers, and the latest hub information about games seen so far. */
export class Library {
  installed = $state<Record<string, InstalledGame>>({});
  transfers = $state<Transfer[]>([]);
  known = $state.raw<Record<string, Game>>({});

  constructor(
    readonly platform: Platform,
    private readonly installer: Installer,
    installed: InstalledGame[] = [],
  ) {
    this.installed = Object.fromEntries(installed.map((game) => [game.gameId, game]));
  }

  get installedGames(): InstalledGame[] {
    return Object.values(this.installed).sort((a, b) => a.title.localeCompare(b.title));
  }

  get activeDownloads(): number {
    return this.transfers.filter((transfer) => transfer.state === "running").length;
  }

  transferFor(gameId: string): Transfer | undefined {
    return this.transfers.find((transfer) => transfer.gameId === gameId);
  }

  stateOf(game: Game): GameState {
    return gameState(game, this.platform, this.installed[game.game_id], this.transferFor(game.game_id));
  }

  hasUpdate(gameId: string): boolean {
    const game = this.known[gameId];
    return game !== undefined && this.stateOf(game) === "update";
  }

  remember(games: Game[]): void {
    this.known = { ...this.known, ...Object.fromEntries(games.map((game) => [game.game_id, game])) };
  }

  /** Asks the hub about installed games. Games it can't answer for keep their last known state. */
  async checkForUpdates(hub: Hub): Promise<void> {
    const results = await Promise.allSettled(Object.keys(this.installed).map((gameId) => hub.getGame(gameId)));
    this.remember(results.flatMap((result) => (result.status === "fulfilled" ? [result.value] : [])));
  }

  async install(game: Game): Promise<void> {
    const release = game.latest_release;
    const target = targetFor(game, this.platform);
    const state = this.stateOf(game);
    if (!release || !target || (state !== "available" && state !== "update")) return;

    const started: Transfer = {
      gameId: game.game_id,
      title: game.title,
      version: release.version,
      size: target.size,
      received: 0,
      state: "running",
    };
    this.transfers = [started, ...this.transfers.filter((other) => other.gameId !== game.game_id)];
    const transfer = this.transferFor(game.game_id)!;
    try {
      await this.installer.install(game, target.size, (received) => (transfer.received = received));
      transfer.received = transfer.size;
      transfer.state = "done";
      this.installed[game.game_id] = {
        gameId: game.game_id,
        title: game.title,
        version: release.version,
        versionSeq: release.version_seq,
      };
    } catch {
      // An older installed version stays usable.
      transfer.state = "failed";
    }
  }

  play(game: InstalledGame): Promise<void> {
    return this.installer.play(game);
  }
}
