<script lang="ts">
  import type { Game, Hub } from "../api/hub";
  import { formatPlayers } from "../format";
  import type { InstalledGame, Library } from "../library.svelte";
  import { plainText } from "../markdown";
  import GameActions from "./GameActions.svelte";
  import GameIcon from "./GameIcon.svelte";
  import GameNote from "./GameNote.svelte";
  import Tags from "./Tags.svelte";

  interface Props {
    hub: Hub;
    game: Game;
    library: Library;
    onopen: (gameId: string) => void;
    onplay: (game: InstalledGame) => void;
    ontag: (tag: string) => void;
  }
  let { hub, game, library, onopen, onplay, ontag }: Props = $props();
</script>

<article>
  <GameIcon {hub} {game} title={game.title} onclick={() => onopen(game.game_id)} />
  <div class="text">
    <h3><button class="open" onclick={() => onopen(game.game_id)}>{game.title}</button></h3>
    <p class="quiet">{[formatPlayers(game.players), plainText(game.description_md)].filter(Boolean).join(" · ")}</p>
    {#if game.tags.length > 0}<div class="tags"><Tags tags={game.tags} {ontag} /></div>{/if}
  </div>
  <div class="note"><GameNote {library} gameId={game.game_id} {game} /></div>
  <div class="do"><GameActions {library} gameId={game.game_id} {game} {onplay} /></div>
</article>

<style>
  article {
    display: grid;
    grid-template-columns: 46px minmax(0, 1fr) auto minmax(90px, auto);
    align-items: center;
    gap: 16px;
    padding: 11px 15px;
    border-top: 1px solid var(--edge);
  }
  h3 {
    font-size: var(--text);
    font-weight: 700;
  }
  .text p {
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .tags {
    margin-top: 2px;
    font-size: var(--small);
  }
  .note {
    max-width: 220px;
    text-align: right;
  }
  .do :global(.actions) {
    justify-content: end;
  }
  @media (max-width: 720px) {
    article {
      grid-template-columns: 46px minmax(0, 1fr) auto;
    }
    .note {
      display: none;
    }
  }
</style>
