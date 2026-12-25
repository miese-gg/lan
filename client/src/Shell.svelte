<script lang="ts">
  import { onMount } from "svelte";
  import type { Hub } from "./api/hub";
  import HubPanel from "./components/HubPanel.svelte";
  import Sidebar from "./components/Sidebar.svelte";
  import StatusBar from "./components/StatusBar.svelte";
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

  async function play(game: InstalledGame) {
    await library.play(game);
    message = `Simulated: ${game.title} would start now.`;
    clearTimeout(messageTimer);
    messageTimer = setTimeout(() => (message = ""), 4000);
  }
</script>

<div class="scanlines" aria-hidden="true"></div>
<div class="app">
  <TitleBar hubOnline={session.online} />
  <div class="workspace">
    <Sidebar user={session.user} {library} {view} onnavigate={(next) => (view = next)} />
    <main>
      {#if view.page === "library"}
        <LibraryPage {hub} {library} bind:filter onopen={open} onplay={play} />
      {:else if view.page === "downloads"}
        <DownloadsPage {library} onopen={open} />
      {:else}
        {#key view.gameId}
          <GamePage {hub} {library} gameId={view.gameId} onback={() => (view = { page: "library" })} onplay={play} />
        {/key}
      {/if}
    </main>
    <HubPanel hub={session} />
  </div>
  <StatusBar {session} activeDownloads={library.activeDownloads} {scenario} {onscenario} />
</div>
<div class="message" role="status">{message}</div>

<style>
  .scanlines {
    position: fixed;
    inset: 0;
    z-index: 20;
    background: repeating-linear-gradient(to bottom, transparent 0 2px, rgb(0 0 0 / 19%) 2px 3px);
    opacity: 0.55;
    pointer-events: none;
  }
  .app {
    display: grid;
    grid-template-rows: auto minmax(0, 1fr) auto;
    width: min(1500px, 100% - 36px);
    height: calc(100vh - 36px);
    min-height: 480px;
    margin: 18px auto;
    overflow: hidden;
    border: 3px double var(--amber);
    background: var(--screen);
    box-shadow:
      0 0 70px rgb(255 176 0 / 10%),
      10px 10px 0 rgb(0 0 0 / 45%);
  }
  .workspace {
    display: grid;
    grid-template-columns: 215px minmax(0, 1fr) 255px;
    min-height: 0;
  }
  main {
    min-width: 0;
    min-height: 0;
    padding: 22px 24px 28px;
    overflow: auto;
  }
  .message {
    position: fixed;
    right: 30px;
    bottom: 60px;
    z-index: 30;
    max-width: min(380px, 100% - 60px);
    padding: 11px 15px;
    border: 1px solid var(--cyan);
    background: #07131d;
    color: var(--cyan);
  }
  .message:empty {
    display: none;
  }
  @media (max-width: 1150px) {
    .workspace {
      grid-template-columns: 200px minmax(0, 1fr);
    }
  }
  @media (max-width: 720px) {
    .app {
      width: calc(100% - 14px);
      height: calc(100vh - 14px);
      margin: 7px auto;
    }
    .workspace {
      grid-template-columns: 61px minmax(0, 1fr);
    }
    main {
      padding: 17px 13px;
    }
  }
  @media (prefers-reduced-motion: reduce) {
    .scanlines {
      display: none;
    }
  }
</style>
