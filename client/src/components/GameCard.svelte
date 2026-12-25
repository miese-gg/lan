<script lang="ts">
  import type { Game } from "../api/hub";
  import { formatSize } from "../format";
  import { targetFor, type InstalledGame, type Library } from "../library.svelte";
  import GameActions from "./GameActions.svelte";
  import StateBadge from "./StateBadge.svelte";

  interface Props {
    game: Game;
    library: Library;
    onopen: (gameId: string) => void;
    ontag: (tag: string) => void;
    onplay: (game: InstalledGame) => void;
  }
  let { game, library, onopen, ontag, onplay }: Props = $props();

  const target = $derived(targetFor(game, library.platform));
  const facts = $derived(
    [`by ${game.owner.nickname}`, game.latest_release?.version, target && formatSize(target.size)].filter(Boolean).join(" · "),
  );
</script>

<article>
  <div class="top">
    <h2><button onclick={() => onopen(game.game_id)}>{game.title}</button></h2>
    <StateBadge state={library.stateOf(game)} />
  </div>
  <p class="facts">{facts}</p>
  <p class="description">{game.description_md}</p>
  {#if game.tags.length > 0}
    <ul>
      {#each game.tags as tag (tag)}
        <li><button onclick={() => ontag(tag)}><span class="visually-hidden">Show games tagged </span>#{tag}</button></li>
      {/each}
    </ul>
  {/if}
  <div class="bottom"><GameActions {library} gameId={game.game_id} {game} {onplay} /></div>
</article>

<style>
  article {
    display: flex;
    flex-direction: column;
    min-width: 0;
    padding: 14px;
    border: 1px solid var(--hair);
    background: var(--panel);
  }
  .top {
    display: flex;
    flex-wrap: wrap;
    gap: 6px 12px;
    align-items: baseline;
    justify-content: space-between;
  }
  h2 {
    min-width: 0;
    margin: 0;
    font-size: 16px;
    font-weight: 400;
    overflow-wrap: anywhere;
  }
  h2 button,
  li button {
    padding: 0;
    border: 0;
    background: transparent;
    text-align: left;
  }
  h2 button {
    color: var(--amber-soft);
  }
  h2 button:hover,
  li button:hover {
    text-decoration: underline;
  }
  .facts {
    margin: 3px 0 0;
    color: var(--muted);
    font-size: 13px;
  }
  .description {
    display: -webkit-box;
    margin: 10px 0;
    overflow: hidden;
    font-size: 13px;
    -webkit-box-orient: vertical;
    -webkit-line-clamp: 2;
    line-clamp: 2;
  }
  ul {
    display: flex;
    flex-wrap: wrap;
    gap: 4px 12px;
    margin: 0 0 12px;
    padding: 0;
    color: var(--cyan-dim);
    font-size: 13px;
    list-style: none;
  }
  .bottom {
    margin-top: auto;
  }
</style>
