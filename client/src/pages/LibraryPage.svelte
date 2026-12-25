<script lang="ts">
  import { describeError, type Game, type Hub } from "../api/hub";
  import GameActions from "../components/GameActions.svelte";
  import GameCard from "../components/GameCard.svelte";
  import type { InstalledGame, Library } from "../library.svelte";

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
</script>

<h1 class="page-title">Game library</h1>

<div class="filters">
  <input type="search" placeholder="Search games" aria-label="Search games" maxlength="64" bind:value={filter.q} />
  {#if filter.tag}
    <button class="btn" onclick={() => (filter.tag = "")}>#{filter.tag} <span aria-hidden="true">✕</span><span class="visually-hidden">remove filter</span></button>
  {/if}
</div>

{#if status === "failed"}
  <div class="notice error" role="alert">
    <p>{problem}</p>
    {#if library.installedGames.length > 0}<p>You can still play the games installed on this computer.</p>{/if}
    <button class="btn" onclick={() => load(filter.q.trim(), filter.tag)}>Try again</button>
  </div>
  {#if library.installedGames.length > 0}
    <h2 class="section-title">Installed on this computer</h2>
    <ul class="installed">
      {#each library.installedGames as game (game.gameId)}
        <li>
          <span>{game.title} <small>{game.version}</small></span>
          <GameActions {library} gameId={game.gameId} {onplay} />
        </li>
      {/each}
    </ul>
  {/if}
{:else if games.length > 0}
  <div class="games" aria-busy={status === "loading"}>
    {#each games as game (game.game_id)}
      <GameCard {game} {library} {onopen} {onplay} ontag={(tag) => (filter.tag = tag)} />
    {/each}
  </div>
  {#if nextAfter}
    <button class="btn more" disabled={status === "loading"} onclick={() => load(filter.q.trim(), filter.tag, nextAfter ?? undefined)}>
      Show more games
    </button>
  {/if}
{:else if status === "loading"}
  <p class="notice" role="status">Loading games…</p>
{:else if filtered}
  <div class="notice" role="status">
    <p>No games match your search.</p>
    <button class="btn" onclick={() => (filter = { q: "", tag: "" })}>Show all games</button>
  </div>
{:else}
  <p class="notice" role="status">Nobody has published a game on this hub yet.</p>
{/if}

<style>
  .filters {
    display: flex;
    flex-wrap: wrap;
    gap: 10px;
    margin-bottom: 16px;
  }
  input {
    width: min(340px, 100%);
    padding: 8px 10px;
    border: 1px solid var(--amber-dim);
    background: var(--field);
  }
  input::placeholder {
    color: var(--muted);
    opacity: 1;
  }
  .games {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(min(330px, 100%), 1fr));
    gap: 12px;
  }
  .more {
    display: block;
    margin: 18px auto 0;
  }
  .installed {
    margin: 0;
    padding: 0;
    list-style: none;
  }
  li {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 12px;
    padding: 10px 0;
    border-bottom: 1px solid var(--hair);
  }
  small {
    color: var(--muted);
    font-size: 13px;
  }
</style>
