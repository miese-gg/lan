<script lang="ts">
  import { onMount } from "svelte";
  import { CLIENT_ID, describeError, type Game, type Hub } from "../api/hub";
  import MarkdownPreview from "../components/MarkdownPreview.svelte";
  import PictureField from "../components/PictureField.svelte";
  import ProgressBar from "../components/ProgressBar.svelte";
  import { formatSize } from "../format";
  import type { AuthIdentity } from "../frame";
  import { parseTags, suggestId, type Build, type Publisher, type System } from "../publisher";
  import type { Publishing } from "../publishing.svelte";

  interface Props {
    hub: Hub;
    publisher: Publisher;
    publishing: Publishing;
    user: AuthIdentity;
    onopen: (gameId: string) => void;
    onedit: (gameId: string) => void;
  }
  let { hub, publisher, publishing, user, onopen, onedit }: Props = $props();

  const SYSTEMS: { system: System; name: string }[] = [
    { system: "linux", name: "Linux" },
    { system: "windows", name: "Windows" },
    { system: "macos", name: "macOS" },
  ];

  let games = $state.raw<Game[] | undefined>();
  let selected = $state<string>("");
  let creating = $state(false);
  let problem = $state("");

  let title = $state("");
  let gameId = $state("");
  let ownId = $state(false);
  let description = $state("");
  let tags = $state("");
  let picture = $state("");

  let version = $state("");
  let notes = $state("");
  let builds = $state<Partial<Record<System, { build: Build; program: string }>>>({});

  const game = $derived(games?.find((candidate) => candidate.game_id === selected));
  const chosen = $derived(Object.values(builds).map(({ build, program }) => ({ id: build.id, program })));

  onMount(load);

  /** Finds the user's own games in the whole catalogue, which is small on a LAN. */
  async function load() {
    problem = "";
    try {
      const own: Game[] = [];
      let after: string | null = null;
      do {
        const page = await hub.listGames({ limit: 100, ...(after && { after }) });
        own.push(...page.games.filter((candidate) => candidate.owner.user_id === user.user_id));
        after = page.next_after;
      } while (after);
      if (user.role === "admin") {
        const app = await hub.getGame(CLIENT_ID).catch(() => undefined); // Missing on an older hub.
        if (app) own.push({ ...app, title: "miese.gg app" });
      }
      games = own;
      creating = own.length === 0;
      if (!own.some((candidate) => candidate.game_id === selected)) selected = "";
    } catch (error) {
      problem = describeError(error);
    }
  }

  async function attempt(work: () => Promise<void>) {
    problem = "";
    try {
      await work();
    } catch (error) {
      problem = describeError(error);
    }
  }

  const createGame = () =>
    attempt(async () => {
      const created = await publisher.createGame({ gameId, title: title.trim(), description: description.trim(), tags: parseTags(tags) });
      // If this fails, creating the same game again continues here.
      if (picture) await publisher.setPicture(created.game_id, picture);
      [title, gameId, description, tags, picture, ownId] = ["", "", "", "", "", false];
      selected = created.game_id;
      await load();
    });

  const choose = (system: System) =>
    attempt(async () => {
      const build = await publisher.chooseBuild(system);
      if (build) builds[system] = { build, program: build.programs.length === 1 ? build.programs[0]! : "" };
    });

  async function publish() {
    if (!game) return;
    problem = "";
    if (await publishing.start(game.title, { gameId: game.game_id, version: version.trim(), notes: notes.trim(), builds: chosen })) {
      [version, notes, builds] = ["", "", {}];
    }
    await load();
  }
</script>

<h1>Publish</h1>

{#if publishing.published}
  {const done = $derived(publishing.published)}
  <div class="notice done" role="status">
    {#if done.gameId === CLIENT_ID}
      <p>{done.title} is published. The hub's start page now offers it for download.</p>
    {:else}
      <p>{done.title} is published. Everyone on this hub can install it now.</p>
      <button class="btn" onclick={() => onopen(done.gameId)}>Show it</button>
    {/if}
  </div>
{/if}
{#if publishing.problem}<p class="notice error" role="alert">{publishing.problem}</p>{/if}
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
    <p class="quiet">You can use the rest of the app in the meantime.</p>
  </div>
{:else if creating && games}
  <form class="form" onsubmit={(event) => { event.preventDefault(); void createGame(); }}>
    <h2 class="label">New game</h2>
    <label>Title <input bind:value={title} oninput={() => { if (!ownId) gameId = suggestId(title); }} required maxlength="80" /></label>
    <label>
      ID <span class="quiet">can never be changed</span>
      <input bind:value={gameId} oninput={() => (ownId = true)} required maxlength="64" pattern="[a-z0-9]+(-[a-z0-9]+)*" title="Small letters, digits, and single hyphens" spellcheck="false" />
    </label>
    <PictureField bind:picture />
    <label>Description <span class="quiet">Markdown</span> <textarea bind:value={description} rows="4" maxlength="65536"></textarea></label>
    <MarkdownPreview text={description} />
    <label>Tags <span class="quiet">separated by commas</span> <input bind:value={tags} placeholder="party, racing" /></label>
    <div class="buttons">
      <button class="btn main">Create game</button>
      {#if games.length > 0}<button type="button" class="btn" onclick={() => (creating = false)}>Cancel</button>{/if}
    </div>
  </form>
{:else if games}
  <form class="form" onsubmit={(event) => { event.preventDefault(); void publish(); }}>
    <h2 class="label">New version</h2>
    <div class="game">
      <label>
        Game
        <select bind:value={selected} required>
          <option value="" disabled>Choose a game</option>
          {#each games as own (own.game_id)}<option value={own.game_id}>{own.title}</option>{/each}
        </select>
      </label>
      {#if game && game.game_id !== CLIENT_ID}<button type="button" class="btn" onclick={() => onedit(game.game_id)}>Edit game</button>{/if}
      <button type="button" class="btn" onclick={() => (creating = true)}>New game</button>
    </div>
    <label>
      Version {#if game?.latest_release}<span class="quiet">the newest is {game.latest_release.version}</span>{/if}
      <input bind:value={version} required maxlength="64" pattern="[A-Za-z0-9][A-Za-z0-9._+\-]*" title="Letters, digits, and . _ + -" placeholder="1.0" spellcheck="false" />
    </label>
    <label>What's new <span class="quiet">Markdown</span> <textarea bind:value={notes} rows="6" maxlength="100000" placeholder={"- **New:** a track through the laundry room\n- Fixed: karts no longer fall through the stairs"}></textarea></label>
    <MarkdownPreview text={notes} />

    <h2 class="label">Finished game for each system</h2>
    <ul>
      {#each SYSTEMS.filter(({ system }) => game?.game_id !== CLIENT_ID || system !== "macos") as { system, name } (system)}
        {const entry = $derived(builds[system])}
        <li>
          <b>{name}</b>
          {#if entry}
            <div class="chosen">
              <span>{entry.build.folder}</span>
              <span class="quiet">{entry.build.files} files, {formatSize(entry.build.size)}</span>
              <label>
                Starts with
                <select bind:value={entry.program} required><option value="" disabled>Choose the program</option>{#each entry.build.programs as program (program)}<option>{program}</option>{/each}</select>
              </label>
            </div>
            <button type="button" class="btn" onclick={() => delete builds[system]}>Leave out</button>
          {:else}
            <span class="quiet">not included</span>
            <button type="button" class="btn" onclick={() => choose(system)}>Choose folder <span class="visually-hidden">for {name}</span></button>
          {/if}
        </li>
      {/each}
    </ul>
    <button class="btn main" disabled={!game || chosen.length === 0 || chosen.some(({ program }) => !program)}>Publish</button>
  </form>
{:else if !problem}
  <p class="notice" role="status">Loading your games…</p>
{/if}

<style>
  h1 {
    margin-bottom: 24px;
  }
  form > ul,
  .game {
    width: 100%;
  }
  .label {
    margin-top: 6px;
  }
  .notice {
    margin-bottom: 20px;
  }
  .done {
    border-color: var(--green);
  }
  .game {
    display: grid;
    grid-auto-columns: auto;
    grid-auto-flow: column;
    grid-template-columns: minmax(0, 1fr);
    align-items: end;
    gap: 12px;
  }
  .buttons {
    display: flex;
    gap: 8px;
  }
  li {
    display: grid;
    grid-template-columns: 80px minmax(0, 1fr) auto;
    align-items: center;
    gap: 16px;
    padding: 12px 0;
    border-top: 1px solid var(--edge);
  }
  .chosen {
    display: grid;
    gap: 6px;
    overflow-wrap: anywhere;
  }
  .working {
    max-width: 640px;
  }
</style>
