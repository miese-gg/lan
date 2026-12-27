<script lang="ts">
  import { onMount } from "svelte";
  import { describeError, type Game, type Hub } from "../api/hub";
  import { formatSize, percent } from "../format";
  import { parseTags, suggestId, type Build, type Publisher, type PublishStep, type System } from "../publisher";

  interface Props {
    hub: Hub;
    publisher: Publisher;
    userId: string;
    onopen: (gameId: string) => void;
  }
  let { hub, publisher, userId, onopen }: Props = $props();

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

  let version = $state("");
  let notes = $state("");
  let builds = $state<Partial<Record<System, { build: Build; program: string }>>>({});
  let step = $state.raw<PublishStep | undefined>();
  let published = $state("");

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
        own.push(...page.games.filter((candidate) => candidate.owner.user_id === userId));
        after = page.next_after;
      } while (after);
      games = own;
      creating = own.length === 0;
      if (!own.some((candidate) => candidate.game_id === selected)) selected = own[0]?.game_id ?? "";
    } catch (error) {
      problem = describeError(error);
    }
  }

  async function attempt(work: () => Promise<void>) {
    problem = "";
    published = "";
    try {
      await work();
    } catch (error) {
      problem = describeError(error);
    }
  }

  const createGame = () =>
    attempt(async () => {
      const created = await publisher.createGame({ gameId, title: title.trim(), description: description.trim(), tags: parseTags(tags) });
      [title, gameId, description, tags, ownId] = ["", "", "", "", false];
      selected = created.game_id;
      await load();
    });

  const choose = (system: System) =>
    attempt(async () => {
      const build = await publisher.chooseBuild(system);
      if (build) builds[system] = { build, program: build.programs[0] ?? "" };
    });

  const publish = () =>
    attempt(async () => {
      if (!game) return;
      step = { step: "packing" };
      try {
        await publisher.publish({ gameId: game.game_id, version: version.trim(), notes: notes.trim(), builds: chosen }, (next) => (step = next));
      } finally {
        step = undefined;
      }
      published = `${game.title} ${version.trim()}`;
      [version, notes, builds] = ["", "", {}];
      await load();
    });
</script>

<h1>Publish</h1>

{#if published && game}
  <div class="notice done" role="status">
    <p>{published} is published. Everyone on this hub can install it now.</p>
    <button class="btn" onclick={() => onopen(game.game_id)}>Show it</button>
  </div>
{/if}
{#if problem}
  <div class="notice error" role="alert">
    <p>{problem}</p>
    {#if !games}<button class="btn" onclick={load}>Try again</button>{/if}
  </div>
{/if}

{#if step}
  {const value = $derived(step.step === "uploading" ? percent(step.sent, step.size) : step.step === "finishing" ? 100 : 0)}
  <div class="notice" role="status">
    {#if step.step === "packing"}Packing the files…{:else if step.step === "uploading"}Uploading {formatSize(step.sent)} of {formatSize(step.size)}{:else}The hub is checking the files…{/if}
  </div>
  <div class="meter" role="progressbar" aria-label="Publishing" aria-valuemin="0" aria-valuemax="100" aria-valuenow={value}><i style:width={`${value}%`}></i></div>
{:else if creating && games}
  <form onsubmit={(event) => { event.preventDefault(); void createGame(); }}>
    <h2 class="label">New game</h2>
    <label>Title <input bind:value={title} oninput={() => { if (!ownId) gameId = suggestId(title); }} required maxlength="80" /></label>
    <label>
      ID <span class="quiet">can never be changed</span>
      <input bind:value={gameId} oninput={() => (ownId = true)} required maxlength="64" pattern="[a-z0-9]+(-[a-z0-9]+)*" title="Small letters, digits, and single hyphens" spellcheck="false" />
    </label>
    <label>Description <textarea bind:value={description} rows="4" maxlength="65536"></textarea></label>
    <label>Tags <span class="quiet">separated by commas</span> <input bind:value={tags} placeholder="party, racing" /></label>
    <div class="buttons">
      <button class="btn main">Create game</button>
      {#if games.length > 0}<button type="button" class="btn" onclick={() => (creating = false)}>Cancel</button>{/if}
    </div>
  </form>
{:else if games && game}
  <form onsubmit={(event) => { event.preventDefault(); void publish(); }}>
    <h2 class="label">New version</h2>
    <div class="game">
      <label>
        Game
        <select bind:value={selected}>
          {#each games as own (own.game_id)}<option value={own.game_id}>{own.title}</option>{/each}
        </select>
      </label>
      <button type="button" class="btn" onclick={() => (creating = true)}>New game</button>
    </div>
    <label>
      Version {#if game.latest_release}<span class="quiet">the newest is {game.latest_release.version}</span>{/if}
      <input bind:value={version} required maxlength="64" pattern="[A-Za-z0-9][A-Za-z0-9._+\-]*" title="Letters, digits, and . _ + -" placeholder="1.0" spellcheck="false" />
    </label>
    <label>What's new <textarea bind:value={notes} rows="4" maxlength="100000"></textarea></label>

    <h2 class="label">Finished game for each system</h2>
    <ul>
      {#each SYSTEMS as { system, name } (system)}
        {const entry = $derived(builds[system])}
        <li>
          <b>{name}</b>
          {#if entry}
            <div class="chosen">
              <span>{entry.build.folder}</span>
              <span class="quiet">{entry.build.files} files, {formatSize(entry.build.size)}</span>
              <label>
                Starts with
                <select bind:value={entry.program}>{#each entry.build.programs as program (program)}<option>{program}</option>{/each}</select>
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
    <button class="btn main" disabled={chosen.length === 0}>Publish</button>
  </form>
{:else if !problem}
  <p class="notice" role="status">Loading your games…</p>
{/if}

<style>
  h1 {
    margin-bottom: 24px;
  }
  form {
    display: grid;
    gap: 16px;
    justify-items: start;
    max-width: 640px;
  }
  form > label,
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
  input,
  textarea,
  select {
    display: block;
    width: 100%;
    margin-top: 5px;
    padding: 8px 28px 8px 12px;
    font: inherit;
  }
  input,
  textarea {
    border: 1px solid var(--edge);
    background: var(--night);
    color: var(--ink);
  }
  textarea {
    resize: vertical;
  }
  .game {
    display: grid;
    grid-template-columns: minmax(0, 1fr) auto;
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
  .meter {
    max-width: 640px;
    height: 8px;
    background: var(--edge);
  }
  .meter i {
    display: block;
    height: 100%;
    background: repeating-linear-gradient(90deg, var(--cyan) 0 8px, transparent 8px 10px);
  }
</style>
