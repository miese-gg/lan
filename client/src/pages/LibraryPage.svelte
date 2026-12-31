<script lang="ts">
  import { describeError, type Game, type Hub } from "../api/hub";
  import GameRow from "../components/GameRow.svelte";
  import GameTile from "../components/GameTile.svelte";
  import type { InstalledGame, Library } from "../library.svelte";

  import { whenHubIsBack } from "../reconnect.svelte";

  interface Props {
    hub: Hub;
    library: Library;
    filter: { q: string; tag: string };
    onopen: (gameId: string) => void;
    onplay: (game: InstalledGame) => void;
  }
  let { hub, library, filter = $bindable(), onopen, onplay }: Props = $props();

  let games = $state.raw<Game[]>([]);
  let nextAfter = $state<string | null>(null);
  let status = $state<"loading" | "ready" | "failed">("loading");
  let problem = $state("");
  let latestRequest = 0;

  const filtered = $derived(filter.q.trim() !== "" || filter.tag !== "");
  // A search shows only matches. Otherwise every installed game is shown, also withdrawn ones,
  // which the hub no longer lists.
  const tiles = $derived(
    filtered && status !== "failed"
      ? library.installedGames.filter((installed) => games.some((game) => game.game_id === installed.gameId))
      : library.installedGames,
  );
  const others = $derived(status === "failed" ? [] : games.filter((game) => !library.installed[game.game_id]));

  const ontag = (tag: string) => (filter = { q: "", tag });

  async function load(q: string, tag: string, after?: string) {
    const request = ++latestRequest;
    status = "loading";
    try {
      const page = await hub.listGames({ ...(q && { q }), ...(tag && { tag }), ...(after && { after }) });
      if (request !== latestRequest) return; // A newer search has started.
      games = after ? [...games, ...page.games] : page.games;
      nextAfter = page.next_after;
      library.remember(page.games);
      status = "ready";
    } catch (error) {
      if (request !== latestRequest) return;
      problem = describeError(error);
      status = "failed";
    }
  }

  $effect(() => {
    const q = filter.q.trim();
    const tag = filter.tag;
    // Wait for a pause in typing, but load the first page at once.
    const timer = setTimeout(() => load(q, tag), latestRequest === 0 ? 0 : 150);
    return () => clearTimeout(timer);
  });

  whenHubIsBack(() => {
    if (status === "failed") void load(filter.q.trim(), filter.tag);
  });
</script>

<header>
  <h1>Library</h1>
  {#if filter.tag}
    <button class="btn" onclick={() => (filter.tag = "")}>#{filter.tag} <span aria-hidden="true">✕</span><span class="visually-hidden">remove filter</span></button>
  {/if}
  <input type="search" placeholder="Search games" aria-label="Search games" maxlength="64" bind:value={filter.q} />
</header>

{#if status === "failed"}
  <div class="notice error" role="alert">
    <p>{problem}</p>
    {#if tiles.length > 0}<p>You can still play the games installed on this computer.</p>{/if}
    <button class="btn" onclick={() => load(filter.q.trim(), filter.tag)}>Try again</button>
  </div>
{/if}

{#if tiles.length > 0}
  <h2 class="visually-hidden">Installed on this computer</h2>
  <div class="tiles">
    {#each tiles as installed (installed.gameId)}
      <!-- Without the hub, older information must not keep anyone from playing. -->
      <GameTile {hub} {installed} game={status === "failed" ? undefined : library.known[installed.gameId]} {library} {onopen} {onplay} {ontag} />
    {/each}
  </div>
{/if}

{#if others.length > 0}
  <h2 class="label">{tiles.length > 0 ? "More on this hub" : "On this hub"}</h2>
  <div class="rows" aria-busy={status === "loading"}>
    {#each others as game (game.game_id)}<GameRow {hub} {game} {library} {onopen} {onplay} {ontag} />{/each}
  </div>
{/if}

{#if status === "ready" && nextAfter}
  <button class="btn more" onclick={() => load(filter.q.trim(), filter.tag, nextAfter ?? undefined)}>Show more games</button>
{:else if status === "loading" && games.length === 0}
  <p class="notice" role="status">Loading games…</p>
{:else if status === "ready" && games.length === 0}
  {#if filtered}
    <div class="notice" role="status">
      <p>No games match your search.</p>
      <button class="btn" onclick={() => (filter = { q: "", tag: "" })}>Show all games</button>
    </div>
  {:else}
    <p class="notice" role="status">Nobody has published a game on this hub yet.</p>
  {/if}
{/if}

<style>
  header {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 12px;
    margin-bottom: 24px;
  }
  h1 {
    margin-right: auto;
  }
  input {
    width: min(260px, 100%);
    padding: 8px 12px;
    border: 1px solid var(--edge);
    background: var(--night);
  }
  input::placeholder {
    color: var(--muted);
    opacity: 1;
  }
  .tiles {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(min(300px, 100%), 1fr));
    gap: 12px;
  }
  .notice {
    margin-bottom: 24px;
  }
  .label {
    margin: 28px 0 10px;
  }
  .tiles + .notice {
    margin-top: 28px;
  }
  .more {
    display: block;
    margin: 18px auto 0;
  }
</style>
