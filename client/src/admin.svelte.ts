import type { components } from "./api/schema";
import { CLIENT_ID, type Game, type Hub } from "./api/hub";
import type { PublishStep } from "./publisher";

export type Invite = components["schemas"]["Invite"];
export type InviteList = components["schemas"]["InviteList"];
export type User = components["schemas"]["AdminUser"];
export type UserList = components["schemas"]["AdminUserList"];
export type Role = Invite["role"];

export type ClientSystem = "windows" | "linux" | "macos";

/** Finished clients that an admin has just chosen. */
export interface ClientBundle {
  /** Empty if there is no file VERSION next to them. */
  version: string;
  /** Names of the files. */
  files: Partial<Record<ClientSystem, string>>;
}

/** What only admins can do. The hub checks that; hiding the page is not enough. */
export interface Admin {
  listUsers(after?: string): Promise<UserList>;
  listInvites(after?: string): Promise<InviteList>;
  /** Only this answer contains the code of an admin invite. */
  createInvite(role: Role, seconds: number): Promise<Invite>;
  revokeInvite(inviteId: string): Promise<Invite>;
  /** Without a reason, these make the game or release available again. */
  withdrawGame(gameId: string, reason: string | null): Promise<Game>;
  withdrawRelease(releaseId: string, reason: string | null): Promise<Game>;
  /** Without a release, everyone is offered the newest one. */
  chooseVersion(gameId: string, releaseId: string | null, required: boolean): Promise<Game>;
  /** Without a system, this chooses a folder with several. Returns null if the admin closed the window. */
  chooseClient(system?: ClientSystem): Promise<ClientBundle | null>;
  /** Publishes the files that were chosen last for these systems. The others keep their current file. */
  publishClient(version: string, systems: ClientSystem[], onstep: (step: PublishStep) => void): Promise<void>;
}

/** The games as admins see them. Stays while the admin looks at other pages. */
export class ManagedGames {
  games = $state.raw<Game[] | undefined>();

  async load(hub: Hub): Promise<void> {
    const games: Game[] = [];
    const client = await hub.getGame(CLIENT_ID).catch(() => undefined); // Missing on an older hub.
    if (client) games.push({ ...client, title: "miese.gg LAN client" });
    let after: string | null = null;
    do {
      const page = await hub.listGames({ limit: 100, ...(after && { after }) });
      games.push(...page.games);
      after = page.next_after;
    } while (after);
    // The hub no longer lists withdrawn games. The ones known here can still be brought back.
    const missing = (this.games ?? []).filter((game) => !games.some((other) => other.game_id === game.game_id));
    const answers = await Promise.allSettled(missing.map((game) => hub.getGame(game.game_id)));
    this.games = [...games, ...answers.flatMap((answer) => (answer.status === "fulfilled" ? [answer.value] : []))];
  }

  replace(changed: Game): void {
    this.games = this.games?.map((game) => (game.game_id === changed.game_id ? { ...changed, title: game.title } : game));
  }
}

/** Every invite, the newest first. */
export async function allInvites(admin: Admin): Promise<Invite[]> {
  const invites: Invite[] = [];
  let after: string | null = null;
  do {
    const page: InviteList = await admin.listInvites(after ?? undefined);
    invites.push(...page.invites);
    after = page.next_after;
  } while (after);
  return invites;
}

/** Every user, sorted by nickname. */
export async function allUsers(admin: Admin): Promise<User[]> {
  const users: User[] = [];
  let after: string | null = null;
  do {
    const page: UserList = await admin.listUsers(after ?? undefined);
    users.push(...page.users);
    after = page.next_after;
  } while (after);
  return users.sort((a, b) => a.nickname.localeCompare(b.nickname));
}

/** A link that fills in both fields when somebody pastes it into the client. */
export function inviteLink(hub: string, code: string): string {
  return `miesegg://join?${new URLSearchParams({ code, hub })}`;
}
