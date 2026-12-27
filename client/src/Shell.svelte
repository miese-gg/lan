<script lang="ts">
  import { onMount } from "svelte";
  import type { Hub } from "./api/hub";
  import DownloadStrip from "./components/DownloadStrip.svelte";
  import Sidebar from "./components/Sidebar.svelte";
  import TitleBar from "./components/TitleBar.svelte";
  import type { Session, View } from "./frame";
  import type { InstalledGame, Library } from "./library.svelte";
  import DownloadsPage from "./pages/DownloadsPage.svelte";
  import GamePage from "./pages/GamePage.svelte";
  import LibraryPage from "./pages/LibraryPage.svelte";
  import type { Scenario } from "./sample";

  interface Props {
    session: Session;
    hub: Hub;
    library: Library;
    scenario: Scenario;
    onscenario: (scenario: Scenario) => void;
  }
  let { session, hub, library, scenario, onscenario }: Props = $props();

  let view = $state.raw<View>({ page: "library" });
  let filter = $state({ q: "", tag: "" });
  let message = $state("");
  let messageTimer: ReturnType<typeof setTimeout> | undefined;

  onMount(() => {
    void library.checkForUpdates(hub);
    return () => clearTimeout(messageTimer);
  });

  const open = (gameId: string) => (view = { page: "game", gameId });

  function showTag(tag: string) {
    filter = { q: "", tag };
    view = { page: "library" };
  }

  async function play(game: InstalledGame) {
    await library.play(game);
    message = `Simulated: ${game.title} would start now.`;
    clearTimeout(messageTimer);
    messageTimer = setTimeout(() => (message = ""), 4000);
  }
</script>

<div class="app">
  <TitleBar online={session.online} address={session.meta.canonical_public_url} />
  <div class="workspace">
    <Sidebar user={session.user} {library} {view} {scenario} {onscenario} onnavigate={(next) => (view = next)} />
    <main>
      {#if view.page === "library"}
        <LibraryPage {hub} {library} bind:filter onopen={open} onplay={play} />
      {:else if view.page === "downloads"}
        <DownloadsPage {library} onopen={open} />
      {:else}
        {#key view.gameId}
          <GamePage {hub} {library} gameId={view.gameId} onback={() => (view = { page: "library" })} ontag={showTag} onplay={play} />
        {/key}
      {/if}
    </main>
  </div>
  <DownloadStrip {library} onopen={() => (view = { page: "downloads" })} />
</div>
<div class="message" role="status">{message}</div>

<style>
  .app {
    display: flex;
    flex-direction: column;
    height: 100vh;
  }
  .workspace {
    display: grid;
    flex: 1;
    grid-template-columns: 200px minmax(0, 1fr);
    min-height: 0;
  }
  main {
    min-width: 0;
    min-height: 0;
    padding: 26px 30px 34px;
    overflow: auto;
  }
  .message {
    position: fixed;
    right: 24px;
    bottom: 64px;
    max-width: min(380px, 100% - 48px);
    padding: 12px 14px;
    border-left: 4px solid var(--cyan);
    background: var(--raised);
    box-shadow: 0 4px 20px rgb(0 0 0 / 60%);
  }
  .message:empty {
    display: none;
  }
  @media (max-width: 720px) {
    .workspace {
      grid-template-rows: auto minmax(0, 1fr);
      grid-template-columns: minmax(0, 1fr);
    }
    main {
      padding: 18px 14px;
    }
  }
</style>
