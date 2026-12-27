<script lang="ts">
  import type { Game } from "../api/hub";
  import { initials } from "../format";
  import type { InstalledGame, Library } from "../library.svelte";
  import { plainText } from "../markdown";
  import GameActions from "./GameActions.svelte";
  import GameNote from "./GameNote.svelte";

  interface Props {
    game: Game;
    library: Library;
    onopen: (gameId: string) => void;
    onplay: (game: InstalledGame) => void;
  }
  let { game, library, onopen, onplay }: Props = $props();
</script>

<article>
  <button class="initials" tabindex="-1" aria-hidden="true" onclick={() => onopen(game.game_id)}>{initials(game.title)}</button>
  <div class="text">
    <h3><button class="open" onclick={() => onopen(game.game_id)}>{game.title}</button></h3>
    <p class="quiet">{plainText(game.description_md)}</p>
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
