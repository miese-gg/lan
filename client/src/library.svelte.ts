import { describeError, HubError, type Game, type Hub } from "./api/hub";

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
  /** Why it failed, as a sentence. */
  problem?: string;
}

/** Work done on this computer. The desktop shell will provide the real one. */
export interface Installer {
  /** Resolves only after the game is completely installed. */
  install(game: Game, size: number, onprogress: (received: number) => void): Promise<void>;
  play(game: InstalledGame): Promise<void>;
  /** Shows the game's folder in the file manager. */
  browse(game: InstalledGame): Promise<void>;
  /** Tells whether files that did not come with the game were kept. */
  uninstall(game: InstalledGame): Promise<boolean>;
}

/** "switch" means that another version is required before playing. */
export type GameState = "no-release" | "withdrawn" | "unsupported" | "available" | "downloading" | "update" | "switch" | "installed";

export interface Decision {
  state: GameState;
  /** The release that clients should offer, even if this computer can't use it. */
  offered: Game["latest_release"];
  /** Why the game or the installed version was withdrawn. */
  withdrawn?: string;
  /** Installing the offered release would go back to an older version. */
  older: boolean;
}

export function offeredRelease(game: Game) {
  return game.selected_release ?? game.latest_release;
}

export function targetFor(game: Game, platform: Platform) {
  return offeredRelease(game)?.targets.find((target) => target.os === platform.os && target.arch === platform.arch);
}

/**
 * Follows distribution/release-control.md in the spec. Only `version_seq` decides what is newer;
 * version names are free text.
 */
export function decide(game: Game, platform: Platform, installed?: InstalledGame, transfer?: Transfer): Decision {
  const offered = offeredRelease(game);
  const target = targetFor(game, platform);
  const result = (state: GameState, withdrawn?: string | null): Decision => ({
    state: transfer?.state === "running" ? "downloading" : state,
    offered,
    ...(withdrawn && { withdrawn }),
    older: offered !== null && installed !== undefined && offered.version_seq < installed.versionSeq,
  });
  if (game.yanked_at) return result(installed ? "installed" : "withdrawn", game.yank_reason);
  if (!installed) return result(!offered ? "no-release" : target ? "available" : "unsupported");
  const withdrawn = game.yanked_releases.find((release) => release.version_seq === installed.versionSeq)?.yank_reason;
  if (!offered || !target || offered.version_seq === installed.versionSeq) return result("installed", withdrawn);
  if (game.version_rule === "required") return result("switch", withdrawn);
  return result(offered.version_seq > installed.versionSeq || withdrawn ? "update" : "installed", withdrawn);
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

  decide(game: Game): Decision {
    return decide(game, this.platform, this.installed[game.game_id], this.transferFor(game.game_id));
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
    const release = offeredRelease(game);
    const target = targetFor(game, this.platform);
    if (!release || !target || !["available", "update", "switch"].includes(this.decide(game).state)) return;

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
    } catch (error) {
      // An older installed version stays usable.
      transfer.state = "failed";
      transfer.problem = error instanceof HubError ? describeError(error) : "The download failed.";
    }
  }

  /** Tells whether files that did not come with the game were kept. */
  async uninstall(game: InstalledGame): Promise<boolean> {
    const kept = await this.installer.uninstall(game);
    delete this.installed[game.gameId];
    this.transfers = this.transfers.filter((transfer) => transfer.gameId !== game.gameId);
    return kept;
  }

  play(game: InstalledGame): Promise<void> {
    return this.installer.play(game);
  }

  browse(game: InstalledGame): Promise<void> {
    return this.installer.browse(game);
  }
}
