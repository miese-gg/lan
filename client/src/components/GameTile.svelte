<script lang="ts">
  import type { Game, Hub } from "../api/hub";
  import type { InstalledGame, Library } from "../library.svelte";
  import GameActions from "./GameActions.svelte";
  import GameIcon from "./GameIcon.svelte";
  import GameNote from "./GameNote.svelte";

  interface Props {
    hub: Hub;
    installed: InstalledGame;
    /** Missing while the hub can't be reached. */
    game?: Game;
    library: Library;
    onopen: (gameId: string) => void;
    onplay: (game: InstalledGame) => void;
  }
  let { hub, installed, game, library, onopen, onplay }: Props = $props();

  const title = $derived(game?.title ?? installed.title);
</script>

<article>
  <div class="top">
    <GameIcon {hub} {game} {title} onclick={() => onopen(installed.gameId)} />
    <div>
      <h3><button class="open" onclick={() => onopen(installed.gameId)}>{title}</button></h3>
      <GameNote {library} gameId={installed.gameId} {game} />
    </div>
  </div>
  <div class="bottom"><GameActions {library} gameId={installed.gameId} {game} {onplay} /></div>
</article>

<style>
  article {
    display: flex;
    flex-direction: column;
    gap: 14px;
    min-width: 0;
    padding: 14px;
    border: 1px solid var(--edge);
    background: var(--raised);
  }
  .top {
    display: grid;
    flex: 1;
    grid-template-columns: 46px minmax(0, 1fr);
    align-items: start;
    gap: 13px;
    overflow-wrap: anywhere;
  }
  h3 {
    font-size: var(--text);
    font-weight: 700;
  }
  .bottom :global(.actions) {
    justify-content: end;
  }
</style>
