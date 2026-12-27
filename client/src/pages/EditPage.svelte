<script lang="ts">
  import { describeError, type Game, type Hub } from "../api/hub";
  import MarkdownPreview from "../components/MarkdownPreview.svelte";
  import PictureField from "../components/PictureField.svelte";
  import { parseTags, type Publisher } from "../publisher";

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
  let picture = $state("");
  /** The picture on the hub, to tell whether it was changed. */
  let before = "";

  async function load() {
    problem = "";
    try {
      const game = await hub.getGame(gameId);
      // A picture that can't be loaded looks like none here. It stays unless another one is chosen.
      before = game.picture ? await hub.getPicture(game.picture.sha256).catch(() => "") : "";
      [title, description, tags, picture] = [game.title, game.description_md, game.tags.join(", "), before];
      loaded = true;
    } catch (error) {
      problem = describeError(error);
    }
  }
  void load();

  async function save() {
    problem = "";
    saving = true;
    try {
      let game = await publisher.editGame({ gameId, title: title.trim(), description: description.trim(), tags: parseTags(tags) });
      if (picture !== before) game = await publisher.setPicture(gameId, picture || null);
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
    <PictureField bind:picture />
    <label>Description <span class="quiet">Markdown</span> <textarea bind:value={description} rows="6" maxlength="65536"></textarea></label>
    <MarkdownPreview text={description} />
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
