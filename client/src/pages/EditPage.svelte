<script lang="ts">
  import { describeError, type Game, type Hub, type Players } from "../api/hub";
  import MarkdownField from "../components/MarkdownField.svelte";
  import PictureField from "../components/PictureField.svelte";
  import PlayersField from "../components/PlayersField.svelte";
  import ScreenshotsField, { type Shot } from "../components/ScreenshotsField.svelte";
  import { parseTags, type Publisher } from "../publisher";
  import { whenHubIsBack } from "../reconnect.svelte";

  interface Props {
    hub: Hub;
    publisher: Publisher;
    gameId: string;
    /** Called with the saved game, or without one if nothing should change. */
    onclose: (saved?: Game) => void;
  }
  let { hub, publisher, gameId, onclose }: Props = $props();

  let loaded = $state(false);
  let saving = $state(false);
  let problem = $state("");
  let title = $state("");
  let description = $state("");
  let tags = $state("");
  let players = $state.raw<Partial<Players>>({});
  let picture = $state("");
  /** The picture on the hub, to tell whether it was changed. */
  let before = "";
  let shots = $state.raw<Shot[]>([]);
  /** The hashes of the screenshots on the hub. */
  let shotsBefore: string[] = [];

  async function load() {
    problem = "";
    try {
      const game = await hub.getGame(gameId);
      // A picture that can't be loaded looks like none here. It stays unless another one is chosen.
      before = game.picture ? await hub.getPicture(game.picture.sha256).catch(() => "") : "";
      [title, description, tags, picture] = [game.title, game.description_md, game.tags.join(", "), before];
      players = game.players ?? {};
      shotsBefore = (game.screenshots ?? []).map(({ sha256 }) => sha256);
      shots = await Promise.all(shotsBefore.map(async (sha256) => ({ sha256, url: await hub.getPicture(sha256).catch(() => "") })));
      loaded = true;
    } catch (error) {
      problem = describeError(error);
    }
  }
  void load();
  whenHubIsBack(() => {
    if (!loaded && problem) void load();
  });

  async function save() {
    problem = "";
    saving = true;
    try {
      let game = await publisher.editGame({ gameId, title: title.trim(), description: description.trim(), tags: parseTags(tags), players: players as Players });
      if (picture !== before) game = await publisher.setPicture(gameId, picture || null);
      // Trying again after a problem is harmless: the hub ignores what is already done.
      for (const sha256 of shotsBefore) {
        if (!shots.some((shot) => shot.sha256 === sha256)) game = await publisher.removeScreenshot(gameId, sha256);
      }
      for (const { sha256, url } of shots) if (!sha256) game = await publisher.addScreenshot(gameId, url);
      onclose(game);
    } catch (error) {
      problem = describeError(error);
    } finally {
      saving = false;
    }
  }
</script>

<h1 tabindex="-1" {@attach (heading: HTMLElement) => heading.focus()}>Edit game</h1>

{#if problem}
  <div class="notice error" role="alert">
    <p>{problem}</p>
    {#if !loaded}
      <button class="btn" onclick={load}>Try again</button>
      <button class="btn" onclick={() => onclose()}>Back</button>
    {/if}
  </div>
{/if}

{#if loaded}
  <form class="form" onsubmit={(event) => { event.preventDefault(); void save(); }}>
    <label>Title <input bind:value={title} required maxlength="80" /></label>
    <PlayersField bind:players />
    <PictureField bind:picture />
    <ScreenshotsField bind:shots />
    <MarkdownField label="Description" help="What the game is and how to play it. Changes in a version belong in What's new." bind:value={description} maxlength={65536} />
    <label>Tags <span class="quiet">separated by commas</span> <input bind:value={tags} placeholder="party, racing" /></label>
    <div class="buttons">
      <button class="btn main" disabled={saving}>{saving ? "Saving…" : "Save"}</button>
      <button type="button" class="btn" disabled={saving} onclick={() => onclose()}>Cancel</button>
    </div>
  </form>
{:else if !problem}
  <p class="notice" role="status">Loading game…</p>
{/if}

<style>
  h1 {
    margin-bottom: 24px;
  }
  .notice {
    max-width: 640px;
    margin-bottom: 20px;
  }
  .buttons {
    display: flex;
    gap: 8px;
  }
</style>
