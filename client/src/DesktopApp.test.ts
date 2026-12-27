import { fireEvent, render, screen } from "@testing-library/svelte";
import { describe, expect, test, vi } from "vitest";
import App from "./App.svelte";
import { HubError } from "./api/hub";
import { parseInvite, type Desktop, type SessionState } from "./desktop";
import { parseTags, suggestId, type Publisher, type PublishStep } from "./publisher";
import { sampleHub } from "./sample";
import { sampleGames, sampleReleases } from "./sample/games";

const user = { user_id: "user_flo_1234", active_pubkey: "ab".repeat(32), nickname: "Flo", role: "member" as const };
const ready: SessionState = { status: "ready", hub: "http://lanbox.local:8080", user };

function start(session: SessionState, changes: Partial<Desktop> = {}) {
  const backend: Desktop = {
    session: async () => session,
    join: vi.fn(async () => ready),
    unlock: vi.fn(async () => ready),
    games: async () => ({ platform: { os: "linux", arch: "x86_64" }, installed: [] }),
    installer: { install: async (_game, size, onprogress) => onprogress(size), play: async () => {}, uninstall: async () => true },
    publisher: { createGame: vi.fn(), chooseBuild: vi.fn(), publish: vi.fn() },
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
  await fillJoinForm();
  await press("Join");
  expect(await screen.findByRole("heading", { level: 3, name: "OpenArena" })).toBeTruthy();
  expect(backend.join).toHaveBeenCalledWith({ hub: "lanbox.local:8080", inviteCode: "7K2Q-9FXM-3BCD", nickname: "Flo", password: "correct horse" });
  expect(screen.queryByLabelText("Sample data")).toBeNull();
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

test("accepts a pasted invite link", async () => {
  start({ status: "none" });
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
    uninstall: async () => false,
  };
  const installed = [{ gameId: "openarena", title: "OpenArena", version: "0.8.8-miese", versionSeq: 2 }];
  start(ready, { installer, games: async () => ({ platform: { os: "linux", arch: "x86_64" }, installed }) });
  await fireEvent.click(await screen.findByRole("button", { name: /^Install SuperTuxKart/ }));
  expect(await screen.findByText(/doesn't match its author's signature/)).toBeTruthy();
  await fireEvent.click(screen.getByRole("button", { name: /^Play OpenArena/ }));
  expect(await screen.findByText(/couldn't be started/)).toBeTruthy();
});

describe("publishing", () => {
  const author = sampleGames.find((game) => game.owner.nickname === "flo")!.owner;
  const own: SessionState = { status: "ready", hub: "http://lanbox.local:8080", user: { ...user, user_id: author.user_id } };
  const build = { id: 7, folder: "/home/flo/export", files: 3, size: 12e6, programs: ["game.x86_64", "tools/editor.sh"] };

  test("publishes a new version of an own game", async () => {
    const publisher: Publisher = { createGame: vi.fn(), chooseBuild: vi.fn(async () => build), publish: vi.fn(async () => {}) };
    start(own, { publisher });
    await press("Publish");
    const select = (await screen.findByLabelText("Game")) as HTMLSelectElement;
    expect([...select.options].map((option) => option.text)).toEqual(["LAN Bingo", "OpenArena", "SuperTuxKart"]);
    await fireEvent.change(select, { target: { value: "openarena" } });
    await fill("Version the newest is 0.8.8-miese", "0.9");
    await fill("What's new Markdown", "- faster");
    const buttons = () => screen.getAllByRole("button", { name: "Publish" }) as HTMLButtonElement[];
    expect(buttons().at(-1)!.disabled).toBe(true);
    await press("Choose folder for Linux");
    expect(await screen.findByText("3 files, 12 MB")).toBeTruthy();
    await fireEvent.change(screen.getByLabelText("Starts with"), { target: { value: "tools/editor.sh" } });
    await fireEvent.click(buttons().at(-1)!);
    expect(await screen.findByText(/OpenArena 0\.9 is published/)).toBeTruthy();
    expect(vi.mocked(publisher.publish).mock.calls[0]![0]).toEqual({
      gameId: "openarena", version: "0.9", notes: "- faster", builds: [{ id: 7, program: "tools/editor.sh" }],
    });
  });

  test("starts with a new game if there is none, and explains problems", async () => {
    const createGame = vi.fn<Publisher["createGame"]>().mockRejectedValue(new HubError("game_id_conflict"));
    start(ready, { publisher: { createGame, chooseBuild: vi.fn(), publish: vi.fn() } });
    await press("Publish");
    await fill("Title", "Kellerkart: Größer!");
    await fill("Tags separated by commas", "Co-op, party");
    await press("Create game");
    expect(await screen.findByText(/ID is already used/)).toBeTruthy();
    expect(createGame).toHaveBeenCalledWith({ gameId: "kellerkart-groesser", title: "Kellerkart: Größer!", description: "", tags: ["co-op", "party"] });
  });

  test("shows progress on every page until it is done", async () => {
    let report: (step: PublishStep) => void = () => {};
    let finish: () => void = () => {};
    const publish: Publisher["publish"] = (_release, onstep) => new Promise((resolve) => ([report, finish] = [onstep, resolve]));
    start(own, { publisher: { createGame: vi.fn(), chooseBuild: async () => build, publish } });
    await press("Publish");
    await fill("Version", "0.9");
    await press("Choose folder for Linux");
    await fireEvent.click((await screen.findAllByRole("button", { name: "Publish" })).at(-1)!);
    const bars = () => screen.findAllByRole("progressbar", { name: "Publishing LAN Bingo 0.9" });
    report({ step: "packing", done: 6e6, size: 12e6 });
    await screen.findAllByText("Packing 12 MB, 50%");
    expect((await bars()).map((bar) => bar.getAttribute("aria-valuenow"))).toEqual(["50", "50"]);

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
    start(own, { publisher: { createGame: vi.fn(), chooseBuild: async () => build, publish } });
    await press("Publish");
    await fill("Version", "0.9");
    await fill("What's new Markdown", "- faster");
    await press("Choose folder for Windows");
    await fireEvent.click((await screen.findAllByRole("button", { name: "Publish" })).at(-1)!);
    expect(await screen.findByText(/version already exists/)).toBeTruthy();
    expect((screen.getByLabelText("What's new Markdown") as HTMLTextAreaElement).value).toBe("- faster");
    expect(screen.getByText("/home/flo/export")).toBeTruthy();
  });

  test("suggests valid IDs and tags", () => {
    expect(["  Über Racer 100%  ", "Café--Rätsel", "ミエ", "a".repeat(70)].map(suggestId)).toEqual(["ueber-racer-100", "cafe-raetsel", "", "a".repeat(64)]);
    expect(parseTags(" Party,party,, Co-op  ")).toEqual(["party", "co-op"]);
  });
});
