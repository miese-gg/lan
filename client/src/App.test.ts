import { fireEvent, render, screen, within } from "@testing-library/svelte";
import { expect, test, vi } from "vitest";
import App from "./App.svelte";
import { HubError, type Hub } from "./api/hub";
import VersionHistory from "./components/VersionHistory.svelte";
import { sampleHub, type Scenario } from "./sample";
import { sampleReleases } from "./sample/games";

const start = (initialScenario: Scenario = "normal") => render(App, { initialScenario, speed: { delay: 0, tick: 0 } });
const click = async (role: "button", name: string | RegExp) => fireEvent.click(await screen.findByRole(role, { name }));
const entry = async (title: string) => within((await screen.findByRole("heading", { level: 3, name: title })).closest("article")!);

test("always labels sample data and offers no areas that don't work yet", () => {
  start();
  expect(screen.getByLabelText("Sample data")).toBeTruthy();
  expect(screen.queryByText(/chat|knowledge|voice|settings/i)).toBeNull();
});

test("shows one clear action per game", async () => {
  start();
  const pack = await entry("Miese Pack");
  expect(await pack.findByText("1.4.2 is ready, 1.0 GB")).toBeTruthy();
  expect(pack.getByRole("button", { name: /^Update/ })).toBeTruthy();
  expect((await entry("OpenArena")).getByRole("button", { name: /^Play OpenArena/ })).toBeTruthy();
  expect((await entry("SuperTuxKart")).getByRole("button", { name: /^Install/ })).toBeTruthy();
  const windowsOnly = await entry("Kellerkart");
  expect(windowsOnly.getByText("Not for your system")).toBeTruthy();
  expect(windowsOnly.queryByRole("button", { name: /Install/ })).toBeNull();
  expect((await entry("LAN Bingo")).getByText("No release yet")).toBeTruthy();
});

test("a withdrawn version shows the reason and stays playable", async () => {
  start();
  const game = await entry("Sauerbraten");
  expect(await game.findByText("Withdrawn: Crashes when joining a server.")).toBeTruthy();
  expect(game.getByRole("button", { name: /^Play anyway/ })).toBeTruthy();
});

test("a required version must be installed first, with a warning if it is older", async () => {
  start();
  const game = await entry("Hedgewars");
  expect(await game.findByText(/Everyone plays 1\.0\.3-lan/)).toBeTruthy();
  expect(game.queryByRole("button", { name: /^Play/ })).toBeNull();
  await fireEvent.click(game.getByRole("button", { name: /^Switch version/ }));
  expect(game.getByText(/Saved games may not work/)).toBeTruthy();
  await fireEvent.click(game.getByRole("button", { name: "Cancel" }));
  await fireEvent.click(game.getByRole("button", { name: /^Switch version/ }));
  await fireEvent.click(game.getByRole("button", { name: "Continue" }));
  expect(await game.findByRole("button", { name: /^Play Hedgewars/ })).toBeTruthy();
  expect(game.getByText("1.0.3-lan by jan")).toBeTruthy();
});

test("searches, and recovers from an empty result", async () => {
  start();
  await entry("SuperTuxKart");
  await fireEvent.input(screen.getByRole("searchbox"), { target: { value: "nothing like this" } });
  expect(await screen.findByText("No games match your search.")).toBeTruthy();
  expect(screen.queryByRole("heading", { name: "OpenArena" })).toBeNull();
  await click("button", "Show all games");
  await entry("SuperTuxKart");
  await entry("OpenArena");
});

test("filters by a tag from a game page", async () => {
  start();
  await click("button", "SuperTuxKart");
  await click("button", /#racing/);
  await screen.findByRole("button", { name: /remove filter/ });
  await entry("Kellerkart");
  await expect.poll(() => screen.queryByRole("heading", { name: "OpenArena" })).toBeNull();
});

test("opens a game, shows its notes, and installs it", async () => {
  start();
  await click("button", "SuperTuxKart");
  const heading = await screen.findByRole("heading", { level: 1, name: "SuperTuxKart" });
  expect(document.activeElement).toBe(heading);
  expect(await screen.findByText(/all extra tracks included/)).toBeTruthy();
  expect(screen.getByText("Published by").nextElementSibling?.textContent).toBe("flo (key 4f35…71aa)");
  await click("button", /^Install/);
  await click("button", /^Play SuperTuxKart/);
  expect(await screen.findByText("Simulated: SuperTuxKart would start now.")).toBeTruthy();
  await click("button", /Downloads/);
  expect(await screen.findByRole("button", { name: "SuperTuxKart lan-2026.3" })).toBeTruthy();
});

test("shows screenshots large and the notes of all versions", async () => {
  // jsdom has no layout, so it doesn't open dialogs.
  HTMLDialogElement.prototype.showModal ??= function (this: HTMLDialogElement) { this.open = true; };
  start();
  await click("button", "Kellerkart");
  await click("button", "Screenshot 4, show large");
  const dialog = screen.getByRole("dialog", { name: "Screenshot" });
  expect(await screen.findByAltText("Screenshot 4 of 4")).toBeTruthy();
  await fireEvent.keyDown(dialog, { key: "ArrowRight" });
  expect(await screen.findByAltText("Screenshot 1 of 4")).toBeTruthy();
  await click("button", "← Previous");
  expect(await screen.findByAltText("Screenshot 4 of 4")).toBeTruthy();
  await fireEvent(dialog, new Event("close"));
  expect(screen.queryByRole("dialog")).toBeNull();
  expect((await screen.findAllByRole("heading", { level: 3 })).map((heading) => heading.textContent?.split(" ")[0])).toEqual(["0.4", "0.3", "0.2", "0.1"]);
});

test("loads older versions on request, and works with an older hub", async () => {
  const release = (seq: number) => ({ release_id: `release_${seq}`, version: `1.${seq}`, version_seq: seq, published_at: "2026-12-20T12:00:00Z", changelog_md: `- change ${seq}` });
  const hub = sampleHub([], sampleReleases);
  const listReleases = vi.fn<Hub["listReleases"]>().mockResolvedValueOnce({ releases: [release(3), release(2)], next_before: 2 }).mockResolvedValueOnce({ releases: [release(1)], next_before: null });
  const { unmount } = render(VersionHistory, { hub: { ...hub, listReleases }, gameId: "x", offered: "release_3" });
  await click("button", "Show older versions");
  expect(await screen.findByText("change 1")).toBeTruthy();
  expect(listReleases.mock.calls).toEqual([["x", undefined], ["x", 2]]);
  expect(screen.queryByRole("button", { name: "Show older versions" })).toBeNull();
  unmount();
  const old = { ...hub, listReleases: () => Promise.reject(new HubError("not_found")) };
  render(VersionHistory, { hub: old, gameId: "supertuxkart", offered: "release_supertuxkart_3" });
  expect(await screen.findByText(/all extra tracks included/)).toBeTruthy();
});

test("explains a failed update and keeps the old version playable", async () => {
  start("download-fails");
  const pack = await entry("Miese Pack");
  await fireEvent.click(await pack.findByRole("button", { name: /^Update/ }));
  expect(await pack.findByText(/Version 1\.4\.1 still works/)).toBeTruthy();
  expect(pack.getByRole("button", { name: /^Try again/ })).toBeTruthy();
  expect(pack.getByRole("button", { name: /^Play/ })).toBeTruthy();
});

test("keeps every installed game playable while the hub is offline", async () => {
  start("offline");
  expect(screen.getByText("hub offline")).toBeTruthy();
  expect(await screen.findByText(/hub can't be reached/)).toBeTruthy();
  expect((await entry("Hedgewars")).getByRole("button", { name: /^Play/ })).toBeTruthy();
  await click("button", /^Play OpenArena/);
  expect(await screen.findByText("Simulated: OpenArena would start now.")).toBeTruthy();
});

test("switches to the empty library", async () => {
  start();
  await entry("OpenArena");
  await fireEvent.change(screen.getByRole("combobox"), { target: { value: "empty" } });
  expect(await screen.findByText("Nobody has published a game on this hub yet.")).toBeTruthy();
});

test("filters by a tag from the library, and folds the description away", async () => {
  start();
  await fireEvent.click((await entry("Kellerkart")).getByRole("button", { name: "Show games tagged #racing" }));
  await expect.poll(() => screen.queryByRole("heading", { name: "OpenArena" })).toBeNull();
  expect(screen.getByRole("button", { name: /#racing.*remove filter/ })).toBeTruthy();
  await click("button", "Kellerkart");
  const description = (await screen.findByRole("heading", { level: 2, name: "Description" })).closest("details")!;
  expect(description.open).toBe(true);
  await fireEvent.click(description.querySelector("summary")!);
  expect(description.open).toBe(false);
});
