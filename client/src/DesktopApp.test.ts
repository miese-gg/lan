import { fireEvent, render, screen } from "@testing-library/svelte";
import { expect, test, vi } from "vitest";
import App from "./App.svelte";
import { HubError } from "./api/hub";
import { parseInvite, type Desktop, type SessionState } from "./desktop";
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
