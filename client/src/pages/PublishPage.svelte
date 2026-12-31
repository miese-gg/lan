<script lang="ts">
  import { onMount } from "svelte";
  import { describeError, type Game, type Hub, type Players } from "../api/hub";
  import MarkdownField from "../components/MarkdownField.svelte";
  import PictureField from "../components/PictureField.svelte";
  import PlayersField from "../components/PlayersField.svelte";
  import ProgressBar from "../components/ProgressBar.svelte";
  import ReleaseFields, { emptyVersion, isComplete } from "../components/ReleaseFields.svelte";
  import { formatDate, initials } from "../format";
  import type { AuthIdentity } from "../frame";
  import { parseTags, suggestId, type Publisher } from "../publisher";
  import type { Publishing } from "../publishing.svelte";
  import { whenHubIsBack } from "../reconnect.svelte";

  interface Props {
    hub: Hub;
    publisher: Publisher;
    publishing: Publishing;
    user: AuthIdentity;
    onopen: (gameId: string) => void;
    onedit: (gameId: string) => void;
  }
  let { hub, publisher, publishing, user, onopen, onedit }: Props = $props();

  let games = $state.raw<Game[] | undefined>();
  /** What the page shows: the list, the form for a new game, or the one for a new version of `selected`. */
  let mode = $state<"list" | "game" | "version">("list");
  let selected = $state("");
  let problem = $state("");
  let busy = $state(false);

  let title = $state("");
  let gameId = $state("");
  let ownId = $state(false);
  let players = $state.raw<Partial<Players>>({});
  let description = $state("");
  let tags = $state("");
  let picture = $state("");
  /** The new game already exists on the hub, but its first version could not be published yet. */
  let created = $state(false);

  let entered = $state(emptyVersion());

  const game = $derived(games?.find((candidate) => candidate.game_id === selected));

  onMount(load);
  whenHubIsBack(() => {
    if (!games && problem) void load();
  });

  /** Finds the user's own games in the whole catalogue, which is small on a LAN. */
  async function load() {
    problem = "";
    try {
      const own: Game[] = [];
      let after: string | null = null;
      do {
        const page = await hub.listGames({ limit: 100, ...(after && { after }) });
        own.push(...page.games.filter((candidate) => candidate.owner?.user_id === user.user_id));
        after = page.next_after;
      } while (after);
      games = own.sort((a, b) => a.title.localeCompare(b.title));
    } catch (error) {
      problem = describeError(error);
    }
  }

  /** An old problem says nothing about the next attempt. */
  function forget() {
    problem = "";
    if (!publishing.forClient) publishing.problem = "";
  }

  function open(next: "game" | "version", id = "") {
    forget();
    [mode, selected, entered] = [next, id, emptyVersion()];
    [title, gameId, ownId, players, description, tags, picture, created] = ["", "", false, {}, "", "", "", false];
  }

  async function showList() {
    forget();
    mode = "list";
    await load();
  }

  async function release(id: string, name: string) {
    const builds = Object.values(entered.builds).map(({ build, program }) => ({ id: build.id, program }));
    if (await publishing.start(name, { gameId: id, version: entered.version.trim(), notes: entered.notes.trim(), builds })) await showList();
  }

  async function publishGame() {
    if (busy) return;
    [busy, problem] = [true, ""];
    try {
      const details = { gameId, title: title.trim(), description: description.trim(), tags: parseTags(tags), players: players as Players };
      // After a failed upload, the game exists already, but its details may have been changed since.
      await (created ? publisher.editGame(details) : publisher.createGame(details));
      created = true;
      if (picture) await publisher.setPicture(gameId, picture);
      await release(gameId, details.title);
    } catch (error) {
      problem = describeError(error);
    } finally {
      busy = false;
    }
  }
</script>

<h1>Publish</h1>

{#if publishing.published && !publishing.forClient && mode === "list"}
  {const done = $derived(publishing.published)}
  <div class="notice done" role="status">
    <p>{done.title} is published. Everyone on this hub can install it now.</p>
    <button class="btn" onclick={() => onopen(done.gameId)}>Show it</button>
  </div>
{/if}
{#if publishing.problem && !publishing.forClient}<p class="notice error" role="alert">{publishing.problem}</p>{/if}
{#if problem}
  <div class="notice error" role="alert">
    <p>{problem}</p>
    {#if !games}<button class="btn" onclick={load}>Try again</button>{/if}
  </div>
{/if}

{#if publishing.step}
  <div class="notice working" role="status">
    <b>{publishing.title}</b>
    <ProgressBar label={`Publishing ${publishing.title}`} value={publishing.value} busy={publishing.step.step === "finishing"} />
    <p>{publishing.text}</p>
    <p class="quiet">You can use the rest of the client in the meantime.</p>
  </div>
{:else if mode === "game"}
  <form class="form" onsubmit={(event) => { event.preventDefault(); void publishGame(); }}>
    <h2>Create and publish a new game</h2>
    {#if created}<p class="notice">The game exists now, but it has no version yet. Try to publish again, or finish it later from the list.</p>{/if}
    <h3 class="label">The game</h3>
    <label>Title <input bind:value={title} oninput={() => { if (!ownId && !created) gameId = suggestId(title); }} required maxlength="80" /></label>
    <PlayersField bind:players />
    <MarkdownField label="Description" help="What the game is and how to play it. Changes in a version belong in What's new." bind:value={description} maxlength={65536} />
    <PictureField bind:picture />
    <label>Tags <span class="quiet">separated by commas</span> <input bind:value={tags} placeholder="party, racing" /></label>
    <label>
      ID <span class="quiet">can never be changed</span>
      <input bind:value={gameId} oninput={() => (ownId = true)} disabled={created} required maxlength="64" pattern="[a-z0-9]+(-[a-z0-9]+)*" title="Small letters, digits, and single hyphens" spellcheck="false" />
    </label>
    <h3 class="label">Its first version</h3>
    <ReleaseFields {publisher} bind:entered />
    <div class="buttons">
      <button class="btn main" disabled={busy || !isComplete(entered)}>Create and publish</button>
      <button type="button" class="btn" disabled={busy} onclick={showList}>Cancel</button>
    </div>
  </form>
{:else if mode === "version" && game}
  <form class="form" onsubmit={(event) => { event.preventDefault(); void release(game.game_id, game.title); }}>
    <h2>New version of {game.title}</h2>
    <ReleaseFields {publisher} bind:entered newest={game.latest_release?.version} />
    <div class="buttons">
      <button class="btn main" disabled={!isComplete(entered)}>Publish version</button>
      <button type="button" class="btn" onclick={showList}>Cancel</button>
    </div>
  </form>
{:else if games}
  <button class="btn main" onclick={() => open("game")}>Create and publish a new game</button>
  <h2 class="label">Your games</h2>
  {#if games.length > 0}
    <ul>
      {#each games as own (own.game_id)}
        <li>
          <span class="initials" aria-hidden="true">{initials(own.title)}</span>
          <div>
            <h3><button class="open" onclick={() => onopen(own.game_id)}>{own.title}</button></h3>
            <span class="quiet">{own.latest_release ? `${own.latest_release.version}, ${formatDate(own.latest_release.published_at)}` : "No version yet"}</span>
          </div>
          <div class="buttons">
            <button class="btn" onclick={() => open("version", own.game_id)}>{own.latest_release ? "Publish new version" : "Publish first version"} <span class="visually-hidden">of {own.title}</span></button>
            <button class="btn" onclick={() => onedit(own.game_id)}>Edit <span class="visually-hidden">{own.title}</span></button>
          </div>
        </li>
      {/each}
    </ul>
  {:else}
    <p class="notice">You haven't published a game on this hub yet.</p>
  {/if}
{:else if !problem}
  <p class="notice" role="status">Loading your games…</p>
{/if}

<style>
  h1 {
    margin-bottom: 24px;
  }
  .label {
    margin-top: 10px;
  }
  .btn.main + .label {
    margin: 32px 0 10px;
  }
  .notice {
    margin-bottom: 20px;
  }
  .done {
    border-color: var(--green);
  }
  .buttons {
    display: flex;
    flex-wrap: wrap;
    gap: 8px;
  }
  ul {
    max-width: 860px;
    padding: 0;
    list-style: none;
  }
  li {
    display: grid;
    grid-template-columns: 46px minmax(0, 1fr) auto;
    align-items: center;
    gap: 16px;
    padding: 12px 0;
    border-top: 1px solid var(--edge);
    overflow-wrap: anywhere;
  }
  li h3 {
    font-size: var(--text);
  }
  .working {
    max-width: 640px;
  }
  @media (max-width: 720px) {
    li {
      grid-template-columns: 46px minmax(0, 1fr);
    }
    li .buttons {
      grid-column: 1 / -1;
    }
  }
</style>
