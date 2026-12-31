import { fireEvent, render, screen, within } from "@testing-library/svelte";
import { describe, expect, test, vi } from "vitest";
import App from "./App.svelte";
import { inviteLink, type Admin, type Invite, type User } from "./admin.svelte";
import { HubError, type Game } from "./api/hub";
import { parseInvite, type Desktop, type SessionState } from "./desktop";
import { parseTags, suggestId, type Publisher, type PublishStep } from "./publisher";
import { crop, preparePicture } from "./picture";
import { sampleHub } from "./sample";
import { sampleGames, samplePicture, sampleReleases } from "./sample/games";

// jsdom can't draw. How pictures are converted is tested in a real browser engine.
vi.mock("./picture", async (original) => ({ ...(await original<typeof import("./picture")>()), preparePicture: vi.fn() }));

const user = { user_id: "user_flo_1234", active_pubkey: "ab".repeat(32), nickname: "Flo", role: "member" as const };
const ready: SessionState = { status: "ready", hub: "http://lanbox.local:8080", user };

const publisherWith = (changes: Partial<Publisher>): Publisher => ({
  createGame: vi.fn(),
  editGame: vi.fn(),
  setPicture: vi.fn(),
  addScreenshot: vi.fn(),
  removeScreenshot: vi.fn(),
  chooseBuild: vi.fn(),
  publish: vi.fn(),
  ...changes,
});

const adminWith = (changes: Partial<Admin>): Admin => ({
  listUsers: async () => ({ users: [], next_after: null }),
  listInvites: async () => ({ invites: [], next_after: null }),
  createInvite: vi.fn(),
  revokeInvite: vi.fn(),
  withdrawGame: vi.fn(),
  withdrawRelease: vi.fn(),
  chooseVersion: vi.fn(),
  chooseClient: vi.fn(),
  publishClient: vi.fn(),
  ...changes,
});

function start(session: SessionState, changes: Partial<Desktop> = {}) {
  const backend: Desktop = {
    session: async () => session,
    join: vi.fn(async () => ready),
    unlock: vi.fn(async () => ready),
    games: async () => ({ platform: { os: "linux", arch: "x86_64" }, installed: [] }),
    installer: { install: async (_game, size, onprogress) => onprogress(size), play: async () => {}, browse: vi.fn(async () => {}), uninstall: async () => true },
    publisher: publisherWith({}),
    updater: { check: async () => null, restart: async () => {} },
    admin: adminWith({}),
    about: { version: async () => "1.2.3", openSource: vi.fn(async () => {}) },
    hub: () => sampleHub(sampleGames, sampleReleases),
    ...changes,
  };
  render(App, { backend });
  return backend;
}
const fill = async (label: string, value: string) => fireEvent.input(await screen.findByLabelText(label), { target: { value } });
const press = async (name: string) => fireEvent.click(await screen.findByRole("button", { name }));

async function fillJoinForm() {
  await fill("Invite code or link", "7K2Q-9FXM-3BCD");
  await fill("Nickname", "Flo");
  await fill("Password", "correct horse");
  await fill("Repeat password", "correct horse");
}

test("joins a hub and shows its games without sample data", async () => {
  const backend = start({ status: "none" });
  expect(await screen.findByText("Version 1.2.3")).toBeTruthy();
  await fillJoinForm();
  await press("Join");
  expect(await screen.findByRole("heading", { level: 3, name: "OpenArena" })).toBeTruthy();
  expect(backend.join).toHaveBeenCalledWith({ hub: "lanbox.local", inviteCode: "7K2Q-9FXM-3BCD", nickname: "Flo", password: "correct horse" });
  expect(screen.queryByLabelText("Sample data")).toBeNull();
  expect(await screen.findByText("Version 1.2.3")).toBeTruthy();
  await press("GitHub");
  expect(backend.about.openSource).toHaveBeenCalledOnce();
});

test("checks the password before sending anything", async () => {
  const backend = start({ status: "none" });
  await fillJoinForm();
  await fill("Repeat password", "correct house");
  await press("Join");
  expect(await screen.findByText("The two passwords are different.")).toBeTruthy();
  await fill("Password", "short");
  await press("Join");
  expect(await screen.findByText(/at least 8 characters/)).toBeTruthy();
  expect(backend.join).not.toHaveBeenCalled();
});

test("explains a taken nickname and keeps what was typed", async () => {
  start({ status: "none" }, { join: () => Promise.reject(new HubError("nickname_taken")) });
  await fillJoinForm();
  await press("Join");
  expect(await screen.findByText(/nickname is already taken/)).toBeTruthy();
  expect((screen.getByLabelText("Invite code or link") as HTMLInputElement).value).toBe("7K2Q-9FXM-3BCD");
});

test("writes the dashes of an invite code, and lets people correct it", async () => {
  start({ status: "none" });
  const field = (await screen.findByLabelText("Invite code or link")) as HTMLInputElement;
  /** Does what a browser does: changes the text around the cursor, then tells about it. */
  const edit = async (from: number, to: number, text: string) => {
    field.setRangeText(text, from, to, "end");
    await fireEvent(field, new InputEvent("input", { bubbles: true, inputType: text ? "insertText" : "deleteContentBackward" }));
    return [field.value, field.selectionStart];
  };
  const steps: unknown[] = [];
  for (const letter of "7k2q9fxm3bcd") steps.push((await edit(field.value.length, field.value.length, letter))[0]);
  expect(steps).toEqual(["7", "7K", "7K2", "7K2Q-", "7K2Q-9", "7K2Q-9F", "7K2Q-9FX", "7K2Q-9FXM-", "7K2Q-9FXM-3", "7K2Q-9FXM-3B", "7K2Q-9FXM-3BC", "7K2Q-9FXM-3BCD"]);
  // Somebody who types the dashes too gets no second one.
  await edit(0, 14, "7k2q");
  expect(await edit(5, 5, "-")).toEqual(["7K2Q-", 5]);
  // Deleting goes through a dash, and it stays away until the next letter.
  expect(await edit(4, 5, "")).toEqual(["7K2Q", 4]);
  expect(await edit(3, 4, "")).toEqual(["7K2", 3]);
  // A correction in the middle keeps the cursor there.
  await edit(0, 3, "7k2q 9fxm 3bcd");
  expect(field.value).toBe("7K2Q-9FXM-3BCD");
  expect(await edit(1, 2, "")).toEqual(["72Q9-FXM3-BCD", 1]);
  expect(await edit(1, 1, "x")).toEqual(["7X2Q-9FXM-3BCD", 2]);
});

test("accepts a pasted invite link, and codes in small letters", async () => {
  start({ status: "none" });
  await fill("Invite code or link", "7k2q-9fxm-3bcd");
  expect((screen.getByLabelText("Invite code or link") as HTMLInputElement).value).toBe("7K2Q-9FXM-3BCD");
  await fill("Invite code or link", "miesegg://join?code=7K2Q-9FXM-3BCD&hub=http%3A%2F%2Fbox.local%3A8080");
  expect((screen.getByLabelText("Invite code or link") as HTMLInputElement).value).toBe("7K2Q-9FXM-3BCD");
  expect((screen.getByLabelText("Hub") as HTMLInputElement).value).toBe("box.local:8080");
  for (const text of ["7K2Q-9FXM-3BCD", "miesegg://join?code=x", "http://join?hub=a&code=b"]) expect(parseInvite(text)).toBeNull();
});

test("asks for the password if the key is locked", async () => {
  const unlock = vi.fn<Desktop["unlock"]>().mockRejectedValueOnce(new HubError("wrong_password")).mockResolvedValue(ready);
  start({ status: "locked", hub: "http://lanbox.local:8080", user }, { unlock });
  expect(await screen.findByRole("heading", { name: "Hello Flo" })).toBeTruthy();
  await fill("Password", "wrong horse");
  await press("Unlock");
  expect(await screen.findByText("The password is wrong.")).toBeTruthy();
  await press("Unlock");
  expect(await screen.findByRole("heading", { level: 1, name: "Library" })).toBeTruthy();
});

test("a damaged account is explained and never replaced by the join form", async () => {
  const session = vi.fn<Desktop["session"]>().mockRejectedValueOnce(new HubError("storage_failed")).mockResolvedValue(ready);
  start(ready, { session });
  expect(await screen.findByText(/couldn't read or save your account/)).toBeTruthy();
  expect(screen.queryByLabelText("Invite code or link")).toBeNull();
  await press("Try again");
  expect(await screen.findByRole("heading", { level: 1, name: "Library" })).toBeTruthy();
});

test("installs, plays, and removes a game", async () => {
  start(ready);
  await fireEvent.click(await screen.findByRole("button", { name: /^Install OpenArena/ }));
  await fireEvent.click(await screen.findByRole("button", { name: /^Play OpenArena/ }));
  expect(await screen.findByText("OpenArena is starting.")).toBeTruthy();
  await press("OpenArena");
  await press("Remove from this computer");
  await press("Remove");
  expect(await screen.findByText(/OpenArena was removed\. Your own files/)).toBeTruthy();
  expect(await screen.findByRole("button", { name: /^Install OpenArena/ })).toBeTruthy();
});

test("explains why a release was not installed or a game did not start", async () => {
  const installer: Desktop["installer"] = {
    install: () => Promise.reject(new HubError("invalid_release")),
    play: () => Promise.reject(new HubError("game_not_started")),
    browse: async () => {},
    uninstall: async () => false,
  };
  const installed = [{ gameId: "openarena", title: "OpenArena", version: "0.8.8-miese", versionSeq: 2 }];
  start(ready, { installer, games: async () => ({ platform: { os: "linux", arch: "x86_64" }, installed }) });
  await fireEvent.click(await screen.findByRole("button", { name: /^Install SuperTuxKart/ }));
  expect(await screen.findByText(/doesn't match its author's signature/)).toBeTruthy();
  await fireEvent.click(screen.getByRole("button", { name: /^Play OpenArena/ }));
  expect(await screen.findByText(/couldn't be started/)).toBeTruthy();
});

describe("updating the client", () => {
  const restartButton = async () => (await screen.findByRole("button", { name: "Restart" })) as HTMLButtonElement;

  test("offers a restart when a new version is ready", async () => {
    const restart = vi.fn(() => new Promise<void>(() => {}));
    start(ready, { updater: { check: async () => "0.0.3", restart } });
    expect(await screen.findByText(/Update ready: miese\.gg LAN client 0\.0\.3/)).toBeTruthy();
    await fireEvent.click(await restartButton());
    expect(await screen.findByText(/Starting version 0\.0\.3/)).toBeTruthy();
    expect((await restartButton()).disabled).toBe(true);
    expect(restart).toHaveBeenCalledOnce();
  });

  test("can be tried again after closing a game, but not if the new version is broken", async () => {
    const restart = vi.fn().mockRejectedValueOnce(new HubError("update_busy")).mockRejectedValueOnce(new HubError("update_failed"));
    start(ready, { updater: { check: async () => "0.0.3", restart } });
    await fireEvent.click(await restartButton());
    expect(await screen.findByText(/Close it first, then restart/)).toBeTruthy();
    await fireEvent.click(await restartButton());
    expect(await screen.findByText(/the previous one is back/)).toBeTruthy();
    expect(screen.queryByRole("button", { name: "Restart" })).toBeNull();
    await press("Close");
    expect(screen.queryByText(/the previous one is back/)).toBeNull();
  });

  test("looks again every five minutes and reports a problem only once", async () => {
    vi.useFakeTimers({ toFake: ["setInterval", "clearInterval"] });
    try {
      const check = vi.fn().mockRejectedValueOnce(new HubError("offline")).mockRejectedValue(new HubError("update_renamed"));
      start(ready, { updater: { check, restart: async () => {} } });
      await expect.poll(() => check.mock.calls.length).toBe(1);
      expect(screen.queryByRole("alert")).toBeNull();
      vi.advanceTimersByTime(5 * 60_000);
      expect(await screen.findByText(/file or folder was renamed/)).toBeTruthy();
      await press("Close");
      vi.advanceTimersByTime(5 * 60_000);
      await expect.poll(() => check.mock.calls.length).toBe(3);
      await new Promise((resolve) => setTimeout(resolve));
      expect(screen.queryByText(/file or folder was renamed/)).toBeNull();
    } finally {
      vi.useRealTimers();
    }
  });
});

describe("admin", () => {
  const boss = { status: "ready", hub: "http://lanbox.local:8080", user: { ...user, role: "admin" } } as SessionState;
  const invite = (id: number, changes: Partial<Invite>): Invite => ({
    invite_id: `invite_0000000${id}`, role: "member", status: "open", code: `CODE-000${id}`, created_by: user.user_id, created_at: "2026-12-29T10:00:00Z",
    expires_at: "2026-12-30T10:00:00Z", used_at: null, used_by: null, revoked_at: null, ...changes,
  });
  const game = async (title: string) => within(await screen.findByRole("listitem", { name: title }));

  const person = (nickname: string, changes: Partial<User>): User => ({
    user_id: `user_${nickname}_1234`, nickname, role: "member", active_pubkey: "cd".repeat(32), created_at: "2026-12-27T10:00:00Z", last_seen_at: null, ...changes,
  });

  test("lists all users by name", async () => {
    const listUsers = vi.fn<Admin["listUsers"]>(async (after) =>
      after
        ? { users: [person("anni", { role: "admin", last_seen_at: "2026-12-29T11:00:00Z" })], next_after: null }
        : { users: [person("mia", { active_pubkey: null }), person("Ben", {})], next_after: "user_ben_1234" });
    start(boss, { admin: adminWith({ listUsers }) });
    await press("Admin");
    await press("Users");
    const rows = await screen.findAllByRole("row");
    expect(rows.slice(1).map((row) => within(row).getByRole("rowheader").textContent)).toEqual(["anni", "Ben", "mia"]);
    expect(rows[1]!.textContent).toMatch(/Admin/);
    expect(rows[2]!.textContent).toMatch(/cdcd…cdcd/);
    expect(rows[3]!.textContent).toMatch(/no key.*never/);
  });

  test("explains that an older hub must be updated", async () => {
    start(boss, { admin: adminWith({ listUsers: () => Promise.reject(new HubError("not_found")) }) });
    await press("Admin");
    expect(await screen.findByText("No open invites.")).toBeTruthy();
    await press("Users");
    expect(await screen.findByText(/Update the hub/)).toBeTruthy();
  });

  test("members don't see the page", async () => {
    start(ready);
    await screen.findByRole("heading", { level: 1, name: "Library" });
    expect(screen.queryByRole("button", { name: "Admin" })).toBeNull();
  });

  test("creates, lists, and revokes invites", async () => {
    let invites = [invite(1, { created_by: null })];
    const old = invite(2, { status: "used", code: null, used_at: "2026-12-29T11:00:00Z", used_by: "user_mia_1234" });
    const admin = adminWith({
      listUsers: async () => ({ users: [person("mia", {})], next_after: null }),
      listInvites: async (after) => (after ? { invites: [old], next_after: null } : { invites, next_after: "invite_00000001" }),
      createInvite: vi.fn(async (role) => {
        invites = [invite(3, { role, code: null }), ...invites];
        return invite(3, { role, code: "BOSS-0003" });
      }),
      revokeInvite: vi.fn(async () => {
        invites = invites.slice(1);
        return old;
      }),
    });
    start(boss, { admin });
    await press("Admin");
    expect(await screen.findByRole("button", { name: "Copy CODE-0001" })).toBeTruthy();
    expect(screen.getByText(/created by the hub/)).toBeTruthy();
    expect(screen.getByText("Earlier (1)")).toBeTruthy();
    expect(await screen.findByText(/^Used by mia, /)).toBeTruthy();
    await fireEvent.change(screen.getByLabelText("Invite for"), { target: { value: "admin" } });
    await press("Create invite");
    expect(await screen.findByText("BOSS-0003")).toBeTruthy();
    expect(screen.getByText(/shown only now/)).toBeTruthy();
    expect(admin.createInvite).toHaveBeenCalledWith("admin", 86400);
    expect((screen.getByLabelText("Invite for") as HTMLSelectElement).value).toBe("member");
    await press("Revoke admin invite");
    await expect.poll(() => screen.queryByText("BOSS-0003")).toBeNull();
    expect(admin.revokeInvite).toHaveBeenCalledWith("invite_00000003");
  });

  test("an invite link can be pasted into the client", () => {
    expect(parseInvite(inviteLink("http://lanbox.local:8080", "7K2Q-9FXM-3BCD"))).toEqual({ hub: "lanbox.local:8080", code: "7K2Q-9FXM-3BCD" });
  });

  test("withdraws a version with a reason and brings it back", async () => {
    const before = sampleGames.find((candidate) => candidate.game_id === "openarena")!;
    const { release_id, version, version_seq } = before.latest_release!;
    const after: Game = { ...before, latest_release: null, yanked_releases: [{ release_id, version, version_seq, yanked_at: "2026-12-29T10:00:00Z", yank_reason: "Crashes" }] };
    const withdrawRelease = vi.fn(async (_id: string, reason: string | null) => (reason ? after : before));
    start(boss, { admin: adminWith({ withdrawRelease }) });
    await press("Admin");
    await press("Games");
    const row = await game("OpenArena");
    await fireEvent.click(row.getByRole("button", { name: "Withdraw…" }));
    await fireEvent.input(row.getByLabelText(/^Reason/), { target: { value: " Crashes " } });
    await fireEvent.click(row.getByRole("button", { name: "Withdraw" }));
    expect(await row.findByText(/0\.8\.8-miese withdrawn/)).toBeTruthy();
    expect(withdrawRelease).toHaveBeenLastCalledWith(release_id, "Crashes");
    await fireEvent.click(row.getByRole("button", { name: /^Bring back/ }));
    expect(await row.findByText(/Newest: 0\.8\.8-miese/)).toBeTruthy();
    expect(withdrawRelease).toHaveBeenLastCalledWith(release_id, null);
  });

  test("a withdrawn game can be brought back after leaving the page", async () => {
    const before = sampleGames.find((candidate) => candidate.game_id === "openarena")!;
    let games = sampleGames;
    const withdrawGame = vi.fn(async (_id: string, reason: string | null) => {
      const changed = { ...before, yanked_at: reason && "2026-12-29T10:00:00Z", yank_reason: reason };
      games = games.map((candidate) => (candidate.game_id === "openarena" ? changed : candidate));
      return changed;
    });
    const live = { ...sampleHub([], []), listGames: (query: object) => sampleHub(games, []).listGames(query), getGame: (id: string) => sampleHub(games, []).getGame(id) };
    start(boss, { admin: adminWith({ withdrawGame }), hub: () => live });
    await press("Admin");
    await press("Games");
    const row = await game("OpenArena");
    await fireEvent.click(row.getByRole("button", { name: "Withdraw…" }));
    await fireEvent.change(row.getByLabelText("Withdraw"), { target: { value: "game" } });
    await fireEvent.input(row.getByLabelText(/^Reason/), { target: { value: "Broken" } });
    await fireEvent.click(row.getByRole("button", { name: "Withdraw" }));
    expect(await row.findByText("Withdrawn: Broken")).toBeTruthy();
    await press("Library");
    await press("Admin");
    await press("Games");
    await fireEvent.click(await (await game("OpenArena")).findByRole("button", { name: "Bring back" }));
    await expect.poll(() => withdrawGame.mock.calls.at(-1)).toEqual(["openarena", null]);
  });

  test("chooses a version, and shows the real one after a problem", async () => {
    const before = sampleGames.find((candidate) => candidate.game_id === "openarena")!;
    const release = before.latest_release!;
    const chooseVersion = vi.fn<Admin["chooseVersion"]>().mockResolvedValueOnce({ ...before, version_rule: "required", selected_release: release }).mockRejectedValue(new HubError("admin_required"));
    start(boss, { admin: adminWith({ chooseVersion }) });
    await press("Admin");
    await press("Games");
    const menu = (await game("OpenArena")).getByLabelText("Version for everyone") as HTMLSelectElement;
    await fireEvent.change(menu, { target: { value: `required ${release.release_id}` } });
    await expect.poll(() => menu.disabled).toBe(false);
    expect(chooseVersion).toHaveBeenLastCalledWith("openarena", release.release_id, true);
    expect(menu.value).toBe(`required ${release.release_id}`);
    await fireEvent.change(menu, { target: { value: "newest" } });
    expect(await screen.findByText(/not an admin anymore/)).toBeTruthy();
    expect(chooseVersion).toHaveBeenLastCalledWith("openarena", null, false);
    await expect.poll(() => menu.value).toBe(`required ${release.release_id}`);
  });

  test("publishes a new client for everyone, and shows it on every page", async () => {
    const app = { ...sampleGames[0]!, game_id: "@miese-client", title: "miese.gg", owner: null, selected_release: null, latest_release: { ...sampleGames[0]!.latest_release!, version: "0.1.0" } };
    let report: (step: PublishStep) => void = () => {};
    let finish: () => void = () => {};
    const chooseClient = vi.fn<Admin["chooseClient"]>(async (system) => (system ? { version: "", files: { [system]: `${system}.new` } } : { version: "0.1.1-dev.1", files: { windows: "windows.zip", linux: "linux.tar.gz" } }));
    const publishClient = vi.fn<Admin["publishClient"]>((_version, _systems, onstep) => new Promise((resolve) => ([report, finish] = [onstep, resolve])));
    start(boss, { admin: adminWith({ chooseClient, publishClient }), hub: () => sampleHub([app, ...sampleGames], sampleReleases) });
    await press("Admin");
    await press("Client");
    expect(await screen.findByText("0.1.0")).toBeTruthy();
    await press("Choose folder");
    expect(await screen.findByText("windows.zip")).toBeTruthy();
    // Single systems can be changed or left as they are.
    await press("Choose the tar.gz for macOS");
    expect(await screen.findByText("macos.new")).toBeTruthy();
    await press("Don't change Linux");
    expect(screen.queryByText("linux.tar.gz")).toBeNull();
    expect((screen.getByLabelText("Version") as HTMLInputElement).value).toBe("0.1.1-dev.1");
    await press("Publish for everyone");
    expect(publishClient).toHaveBeenCalledWith("0.1.1-dev.1", ["windows", "macos"], expect.any(Function));
    report({ step: "uploading", sent: 3e6, size: 6e6 });
    await press("Library");
    expect((await screen.findByRole("progressbar")).getAttribute("aria-valuenow")).toBe("50");
    await press("miese.gg LAN client 0.1.1-dev.1");
    expect(screen.getByRole("heading", { level: 1, name: "Admin" })).toBeTruthy();
    finish();
    expect(await screen.findByText(/0\.1\.1-dev\.1 is published/)).toBeTruthy();
    await press("Publish");
    expect(await screen.findByRole("heading", { level: 1, name: "Publish" })).toBeTruthy();
    expect(screen.queryByText(/is published/)).toBeNull();
  });

  test("explains why a client can't be published and keeps the choice", async () => {
    const chooseClient = vi.fn<Admin["chooseClient"]>().mockRejectedValueOnce(new HubError("client_folder")).mockResolvedValue({ version: "0.1.0", files: { windows: "windows.zip", linux: "linux.tar.gz", macos: "macos.tar.gz" } });
    start(boss, { admin: adminWith({ chooseClient, publishClient: () => Promise.reject(new HubError("client_version_rejected")) }) });
    await press("Admin");
    await press("Client");
    await press("Choose folder");
    expect(await screen.findByText(/doesn't contain a finished client/)).toBeTruthy();
    await press("Choose folder");
    expect(await screen.findByText("macos.tar.gz")).toBeTruthy();
    await press("Publish for everyone");
    expect(await screen.findByText(/already had this version/)).toBeTruthy();
    expect(screen.getByRole("button", { name: "Publish for everyone" })).toBeTruthy();
  });

  test("single versions of the client can be withdrawn, but not all of it", async () => {
    const app = { ...sampleGames.find((candidate) => candidate.game_id === "openarena")!, game_id: "@miese-client", title: "miese.gg", owner: null };
    start(boss, { hub: () => sampleHub([app], []) });
    await press("Admin");
    await press("Games");
    const row = await game("miese.gg LAN client");
    expect(row.queryByLabelText("Version for everyone")).toBeNull();
    await fireEvent.click(row.getByRole("button", { name: "Withdraw…" }));
    expect([...(row.getByLabelText("Withdraw") as HTMLSelectElement).options].map((option) => option.text)).toEqual(["version 0.8.8-miese"]);
  });
});

describe("publishing", () => {
  const author = sampleGames.find((game) => game.owner?.nickname === "flo")!.owner!;
  const own: SessionState = { status: "ready", hub: "http://lanbox.local:8080", user: { ...user, user_id: author.user_id } };
  const build = { id: 7, folder: "/home/flo/export", files: 3, size: 12e6, programs: ["game.x86_64", "tools/editor.sh"] };
  const oneProgram = { ...build, programs: ["game.x86_64"] };
  const enterPlayers = async (from: string, to: string) => {
    await fill("from", from);
    await fill("to", to);
  };

  test("lists own games and publishes a new version of one", async () => {
    const publisher = publisherWith({ chooseBuild: vi.fn(async () => build), publish: vi.fn(async () => {}) });
    start(own, { publisher });
    await press("Publish");
    expect(await screen.findByRole("heading", { level: 2, name: "Your games" })).toBeTruthy();
    expect(screen.getAllByRole("heading", { level: 3 }).map((heading) => heading.textContent)).toEqual(["LAN Bingo", "OpenArena", "SuperTuxKart"]);
    expect(screen.getByRole("button", { name: "Publish first version of LAN Bingo" })).toBeTruthy();
    await press("Publish new version of OpenArena");
    await fill("Version the newest is 0.8.8-miese", "0.9");
    await fill("What's new Markdown", "- faster");
    const button = () => screen.getByRole("button", { name: "Publish version" }) as HTMLButtonElement;
    expect(button().disabled).toBe(true);
    await press("Choose folder for Linux");
    expect(await screen.findByText("3 files, 12 MB")).toBeTruthy();
    expect((screen.getByLabelText("Starts with") as HTMLSelectElement).value).toBe("");
    expect(button().disabled).toBe(true);
    await fireEvent.change(screen.getByLabelText("Starts with"), { target: { value: "tools/editor.sh" } });
    await fireEvent.click(button());
    expect(await screen.findByText(/OpenArena 0\.9 is published/)).toBeTruthy();
    expect(vi.mocked(publisher.publish).mock.calls[0]![0]).toEqual({
      gameId: "openarena", version: "0.9", notes: "- faster", builds: [{ id: 7, program: "tools/editor.sh" }],
    });
    expect(screen.getByRole("heading", { level: 2, name: "Your games" })).toBeTruthy();
  });

  test("not even an admin can publish the client", async () => {
    const client = { ...sampleGames[0]!, game_id: "@miese-client", title: "miese.gg LAN client", owner: null };
    start({ ...own, user: { ...user, user_id: author.user_id, role: "admin" } } as SessionState, { hub: () => sampleHub([client, ...sampleGames], sampleReleases) });
    await press("Publish");
    expect((await screen.findAllByRole("heading", { level: 3 })).map((heading) => heading.textContent)).toEqual(["LAN Bingo", "OpenArena", "SuperTuxKart"]);
  });

  test("creates and publishes a new game in one step", async () => {
    const createGame = vi.fn<Publisher["createGame"]>().mockResolvedValue(sampleGames[0]!);
    const publisher = publisherWith({ createGame, chooseBuild: async () => oneProgram, publish: vi.fn(async () => {}) });
    start(ready, { publisher });
    await press("Publish");
    expect(await screen.findByText(/haven't published a game/)).toBeTruthy();
    await press("Create and publish a new game");
    await fill("Title", "Kellerkart: Größer!");
    await enterPlayers("6", "1");
    await fill("Tags separated by commas", "Co-op, party");
    await fill("Version", "1.0");
    await fill("What's new Markdown", "The first version.");
    await press("Choose folder for Linux");
    await screen.findByText("Leave out");
    await fill("Description Markdown", "  ");
    await press("Create and publish");
    await fill("Description Markdown", "Karts in the cellar.");
    await press("Create and publish");
    expect(createGame, "needs a description, and players in the right order").not.toHaveBeenCalled();
    await enterPlayers("1", "6");
    await press("Create and publish");
    expect(await screen.findByText(/Kellerkart: Größer! 1\.0 is published/)).toBeTruthy();
    expect(createGame).toHaveBeenCalledWith({
      gameId: "kellerkart-groesser", title: "Kellerkart: Größer!", description: "Karts in the cellar.", tags: ["co-op", "party"], players: { min: 1, max: 6 },
    });
    expect(vi.mocked(publisher.publish).mock.calls[0]![0]).toEqual({
      gameId: "kellerkart-groesser", version: "1.0", notes: "The first version.", builds: [{ id: 7, program: "game.x86_64" }],
    });
  });

  test("continues with a new game after a problem, and never creates it twice", async () => {
    const createGame = vi.fn<Publisher["createGame"]>().mockRejectedValueOnce(new HubError("game_id_conflict")).mockResolvedValue(sampleGames[0]!);
    const editGame = vi.fn<Publisher["editGame"]>().mockResolvedValue(sampleGames[0]!);
    const publish = vi.fn<Publisher["publish"]>().mockRejectedValueOnce(new HubError("offline")).mockResolvedValue();
    start(ready, { publisher: publisherWith({ createGame, editGame, chooseBuild: async () => oneProgram, publish }) });
    await press("Publish");
    await press("Create and publish a new game");
    await fill("Title", "Kart");
    await enterPlayers("2", "2");
    await fill("Description Markdown", "Karts.");
    await fill("Version", "1.0");
    await fill("What's new Markdown", "The first version.");
    await press("Choose folder for Linux");
    await screen.findByText("Leave out");
    await press("Create and publish");
    expect(await screen.findByText(/ID is already used/)).toBeTruthy();
    expect(publish).not.toHaveBeenCalled();
    await fill("ID can never be changed", "kart-2");
    await press("Create and publish");
    expect(await screen.findByText(/The game exists now/)).toBeTruthy();
    expect((screen.getByLabelText("ID can never be changed") as HTMLInputElement).disabled).toBe(true);
    await fill("Title", "Kart!");
    await press("Create and publish");
    expect(await screen.findByText(/Kart! 1\.0 is published/)).toBeTruthy();
    expect(createGame).toHaveBeenCalledTimes(2);
    expect(editGame.mock.calls).toEqual([[expect.objectContaining({ gameId: "kart-2", title: "Kart!" })]]);
  });

  test("shows progress on every page until it is done", async () => {
    let report: (step: PublishStep) => void = () => {};
    let finish: () => void = () => {};
    const publish: Publisher["publish"] = (_release, onstep) => new Promise((resolve) => ([report, finish] = [onstep, resolve]));
    start(own, { publisher: publisherWith({ chooseBuild: async () => oneProgram, publish }), updater: { check: async () => "0.0.3", restart: async () => {} } });
    await press("Publish");
    await press("Publish first version of LAN Bingo");
    await fill("Version", "0.9");
    await press("Choose folder for Linux");
    const submit = async () => press("Publish version");
    await screen.findByText("Leave out");
    await submit();
    expect(screen.queryByRole("progressbar"), "every version needs notes").toBeNull();
    await fill("What's new Markdown", "- faster");
    await submit();
    const bars = () => screen.findAllByRole("progressbar", { name: "Publishing LAN Bingo 0.9" });
    report({ step: "packing", done: 6e6, size: 12e6 });
    await screen.findAllByText("Packing 12 MB, 50%");
    expect((await bars()).map((bar) => bar.getAttribute("aria-valuenow"))).toEqual(["50", "50"]);

    expect((await screen.findByRole("button", { name: "Restart" }) as HTMLButtonElement).disabled).toBe(true);
    await press("Library");
    report({ step: "uploading", sent: 3e6, size: 4e6 });
    expect(await screen.findByText("Uploading 3 MB of 4 MB")).toBeTruthy();
    expect((await bars())[0]!.getAttribute("aria-valuenow")).toBe("75");
    await press("LAN Bingo 0.9");
    report({ step: "finishing" });
    await screen.findAllByText("The hub is checking the files");
    finish();
    expect(await screen.findByText(/LAN Bingo 0\.9 is published/)).toBeTruthy();
    expect(screen.queryByRole("progressbar")).toBeNull();
  });

  test("keeps the form after a failure", async () => {
    const publish = vi.fn<Publisher["publish"]>().mockRejectedValue(new HubError("release_version_conflict"));
    start(own, { publisher: publisherWith({ chooseBuild: async () => oneProgram, publish }) });
    await press("Publish");
    await press("Publish first version of LAN Bingo");
    await fill("Version", "0.9");
    await fill("What's new Markdown", "- faster");
    await press("Choose folder for Windows");
    await press("Publish version");
    expect(await screen.findByText(/version already exists/)).toBeTruthy();
    expect((screen.getByLabelText("What's new Markdown") as HTMLTextAreaElement).value).toBe("- faster");
    expect(screen.getByText("/home/flo/export")).toBeTruthy();
  });

  test("suggests valid IDs and tags", () => {
    expect(["  Über Racer 100%  ", "Café--Rätsel", "ミエ", "a".repeat(70)].map(suggestId)).toEqual(["ueber-racer-100", "cafe-raetsel", "", "a".repeat(64)]);
    expect(parseTags(" Party,party,, Co-op  ")).toEqual(["party", "co-op"]);
  });
});

describe("editing", () => {
  const kart = sampleGames.find((game) => game.game_id === "kellerkart")!;
  const as = (role: "member" | "admin", id = kart.owner!.user_id): SessionState => ({ status: "ready", hub: "http://lanbox.local:8080", user: { ...user, role, user_id: id } });
  const NEW_PICTURE = "data:image/jpeg;base64,bmV3";
  const choosePicture = async () => fireEvent.change(await screen.findByLabelText("Picture file"), { target: { files: [new File(["x"], "photo.webp")] } });

  test("the owner changes texts and picture", async () => {
    const edited = { ...kart, title: "Kellerkart 2" };
    const publisher = publisherWith({ editGame: vi.fn(async () => edited), setPicture: vi.fn(async () => edited) });
    vi.mocked(preparePicture).mockResolvedValue(NEW_PICTURE);
    start(as("member"), { publisher });
    await press("Kellerkart");
    await press("Edit game");
    expect(((await screen.findByLabelText("Title")) as HTMLInputElement).value).toBe("Kellerkart");
    const shown = () => screen.getByAltText("How the game will look").getAttribute("src");
    expect(shown()).toBe(samplePicture);
    await fill("Title", " Kellerkart 2 ");
    await fill("Tags separated by commas", "racing, new");
    await choosePicture();
    await expect.poll(shown).toBe(NEW_PICTURE);
    await press("Save");
    expect(await screen.findByText("Kellerkart 2 was saved.")).toBeTruthy();
    expect(publisher.editGame).toHaveBeenCalledWith({ gameId: "kellerkart", title: "Kellerkart 2", description: kart.description_md, tags: ["racing", "new"], players: { min: 1, max: 8 } });
    expect(publisher.setPicture).toHaveBeenCalledWith("kellerkart", NEW_PICTURE);
  });

  test("the owner removes and adds screenshots, but not more than six", async () => {
    const calls: string[] = [];
    const publisher = publisherWith({
      editGame: vi.fn(async () => kart),
      addScreenshot: async (_id, url) => (calls.push(`add ${url}`), kart),
      removeScreenshot: async (_id, sha256) => (calls.push(`remove ${sha256[0]}`), kart),
    });
    vi.mocked(preparePicture).mockImplementation(async (file) => `data:${(file as File).name}`);
    start(as("member"), { publisher });
    await press("Kellerkart");
    await press("Edit game");
    await press("Remove screenshot 2");
    const files = ["a", "b", "c", "d"].map((name) => new File(["x"], name));
    await fireEvent.change(screen.getByLabelText("Screenshot files"), { target: { files } });
    expect(await screen.findByAltText("Screenshot 6")).toBeTruthy();
    expect(screen.getByText(/some were left out/)).toBeTruthy();
    expect(screen.queryByRole("button", { name: "Add screenshots" })).toBeNull();
    await press("Save");
    expect(await screen.findByText("Kellerkart was saved.")).toBeTruthy();
    expect(calls).toEqual(["remove 1", "add data:a", "add data:b", "add data:c"]);
  });

  test("an admin removes a picture, and an unchanged one is not sent again", async () => {
    const publisher = publisherWith({ editGame: vi.fn(async () => kart), setPicture: vi.fn(async () => kart) });
    start(as("admin", "user_admin_1"), { publisher });
    await press("Kellerkart");
    await press("Edit game");
    await press("Save");
    expect(await screen.findByText("Kellerkart was saved.")).toBeTruthy();
    expect(publisher.setPicture).not.toHaveBeenCalled();
    await press("Edit game");
    await press("Remove picture");
    await press("Save");
    await expect.poll(() => vi.mocked(publisher.setPicture).mock.calls).toEqual([["kellerkart", null]]);
  });

  test("other members can't edit", async () => {
    start(as("member", "user_other_1"));
    await press("Kellerkart");
    expect(await screen.findByText("Published by")).toBeTruthy();
    expect(screen.queryByRole("button", { name: "Edit game" })).toBeNull();
  });

  test("a picture that can't be loaded shows initials and survives editing", async () => {
    const hub = { ...sampleHub(sampleGames, sampleReleases), getPicture: () => Promise.reject(new HubError("picture_not_found")) };
    const publisher = publisherWith({ editGame: vi.fn(async () => kart) });
    start(as("member"), { hub: () => hub, publisher });
    await press("Kellerkart");
    expect(await screen.findByText("KE")).toBeTruthy();
    await press("Edit game");
    await press("Save");
    expect(await screen.findByText("Kellerkart was saved.")).toBeTruthy();
    expect(publisher.setPicture).not.toHaveBeenCalled();
  });

  test("explains problems and keeps the form", async () => {
    const publisher = publisherWith({ editGame: vi.fn<Publisher["editGame"]>().mockRejectedValue(new HubError("game_ownership_rejected")) });
    vi.mocked(preparePicture).mockRejectedValue(new HubError("picture_unreadable"));
    start(as("member"), { publisher });
    await press("Kellerkart");
    await press("Edit game");
    await choosePicture();
    expect(await screen.findByText(/can't be opened as a picture/)).toBeTruthy();
    await fill("Title", "Mine now");
    await press("Save");
    expect(await screen.findByText(/Only the owner and admins/)).toBeTruthy();
    expect((screen.getByLabelText("Title") as HTMLInputElement).value).toBe("Mine now");
  });

  test("a new game can start with a picture", async () => {
    const chooseBuild = async () => ({ id: 1, folder: "/x", files: 1, size: 1, programs: ["game"] });
    const publisher = publisherWith({ createGame: vi.fn(async () => kart), setPicture: vi.fn(async () => kart), chooseBuild });
    vi.mocked(preparePicture).mockResolvedValue(NEW_PICTURE);
    start(as("member", "user_new_1"), { publisher });
    await press("Publish");
    await press("Create and publish a new game");
    await fill("Title", "Kellerkart");
    await fill("from", "1");
    await fill("to", "8");
    await fill("Description Markdown", "Karts in the cellar.");
    await choosePicture();
    await screen.findByAltText("How the game will look");
    await fill("Version", "1.0");
    await fill("What's new Markdown", "The first version.");
    await press("Choose folder for Linux");
    await screen.findByText("Leave out");
    await press("Create and publish");
    await expect.poll(() => vi.mocked(publisher.setPicture).mock.calls).toEqual([["kellerkart", NEW_PICTURE]]);
  });

  test("a game from before asks for its players", async () => {
    const publisher = publisherWith({ editGame: vi.fn(async () => kart) });
    start(as("member"), { publisher, hub: () => sampleHub([{ ...kart, players: null }], sampleReleases) });
    await press("Kellerkart");
    expect(await screen.findByText("Published by")).toBeTruthy();
    expect(screen.queryByText("Players")).toBeNull();
    await press("Edit game");
    await press("Save");
    expect(publisher.editGame).not.toHaveBeenCalled();
    await fill("from", "2");
    await fill("to", "4");
    await press("Save");
    await expect.poll(() => vi.mocked(publisher.editGame).mock.calls.length).toBe(1);
    expect(vi.mocked(publisher.editGame).mock.calls[0]![0].players).toEqual({ min: 2, max: 4 });
  });

  test("cuts pictures to 16:9 without enlarging them", () => {
    expect(crop(1920, 1080)).toEqual({ left: 0, top: 0, cutWidth: 1920, cutHeight: 1080, width: 1280, height: 720 });
    expect(crop(3000, 900)).toEqual({ left: 700, top: 0, cutWidth: 1600, cutHeight: 900, width: 1280, height: 720 });
    expect(crop(160, 900)).toEqual({ left: 0, top: 405, cutWidth: 160, cutHeight: 90, width: 160, height: 90 });
    expect(crop(1, 1)).toMatchObject({ width: 1, height: 1 });
  });
});

test("shows the players, and opens the folder of an installed game", async () => {
  const installed = [{ gameId: "openarena", title: "OpenArena", version: "0.8.8-miese", versionSeq: 2 }];
  const browse = vi.fn().mockResolvedValueOnce(undefined).mockRejectedValue(new HubError("not_opened"));
  const installer = { install: async () => {}, play: async () => {}, uninstall: async () => true, browse };
  start(ready, { installer, games: async () => ({ platform: { os: "linux", arch: "x86_64" }, installed }) });
  expect(await screen.findByText("2–16 players")).toBeTruthy();
  await press("OpenArena");
  expect((await screen.findByText("Players")).nextElementSibling?.textContent).toBe("2–16");
  await press("Browse local files");
  expect(browse).toHaveBeenCalledWith(expect.objectContaining({ gameId: "openarena" }));
  await press("Browse local files");
  expect(await screen.findByText(/no program that can open it/)).toBeTruthy();
});
