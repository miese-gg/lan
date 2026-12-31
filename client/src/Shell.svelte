<script lang="ts">
  import { onMount, untrack } from "svelte";
  import { ManagedGames, type Admin } from "./admin.svelte";
  import { describeError, type Game, type Hub } from "./api/hub";
  import ActivityStrip from "./components/ActivityStrip.svelte";
  import Sidebar from "./components/Sidebar.svelte";
  import TitleBar from "./components/TitleBar.svelte";
  import UpdateStrip from "./components/UpdateStrip.svelte";
  import type { About } from "./desktop";
  import type { Session, View } from "./frame";
  import type { InstalledGame, Library } from "./library.svelte";
  import AdminPage from "./pages/AdminPage.svelte";
  import DownloadsPage from "./pages/DownloadsPage.svelte";
  import EditPage from "./pages/EditPage.svelte";
  import GamePage from "./pages/GamePage.svelte";
  import LibraryPage from "./pages/LibraryPage.svelte";
  import PublishPage from "./pages/PublishPage.svelte";
  import type { Publisher } from "./publisher";
  import { Publishing } from "./publishing.svelte";
  import { whenHubIsBack } from "./reconnect.svelte";
  import type { Scenario } from "./sample";
  import { Updating, type Updater } from "./updating.svelte";

  /** The spec allows asking the hub this often. */
  const UPDATE_INTERVAL = 5 * 60_000;

  interface Props {
    session: Session;
    hub: Hub;
    library: Library;
    /** Only in the desktop app. */
    publisher?: Publisher;
    updater?: Updater;
    admin?: Admin;
    about?: About;
    scenario?: Scenario;
    onscenario?: (scenario: Scenario) => void;
  }
  let { session, hub, library, publisher, updater, admin, about, scenario, onscenario }: Props = $props();

  // A Shell belongs to one account, so its publisher and updater never change.
  const publishing = untrack(() => publisher && new Publishing(publisher));
  const updating = untrack(() => updater && new Updating(updater));

  const managed = new ManagedGames();

  let view = $state.raw<View>({ page: "library" });
  let filter = $state({ q: "", tag: "" });
  let message = $state("");
  let messageTimer: ReturnType<typeof setTimeout> | undefined;

  onMount(() => {
    void library.checkForUpdates(hub);
    void updating?.check();
    const updateTimer = setInterval(() => void updating?.check(), UPDATE_INTERVAL);
    return () => {
      clearTimeout(messageTimer);
      clearInterval(updateTimer);
    };
  });

  whenHubIsBack(() => {
    void library.checkForUpdates(hub);
    void updating?.check();
  });

  const open = (gameId: string) => (view = { page: "game", gameId });
  const edit = (gameId: string) => (view = { page: "edit", gameId });

  function finishEditing(gameId: string, saved?: Game) {
    open(gameId);
    if (!saved) return;
    library.remember([saved]);
    void tell(Promise.resolve(`${saved.title} was saved.`));
  }

  function showTag(tag: string) {
    filter = { q: "", tag };
    view = { page: "library" };
  }

  /** Does something with a game and says how it went. */
  async function tell(work: Promise<string>) {
    message = await work.catch(describeError);
    clearTimeout(messageTimer);
    messageTimer = setTimeout(() => (message = ""), 6000);
  }

  const play = (game: InstalledGame) =>
    tell(library.play(game).then(() => (scenario ? `Simulated: ${game.title} would start now.` : `${game.title} is starting.`)));

  async function browse(game: InstalledGame) {
    // The window of the file manager says enough if it worked.
    await library.browse(game).catch((error: unknown) => tell(Promise.reject(error)));
  }

  const uninstall = (game: InstalledGame) =>
    tell(library.uninstall(game).then((kept) => `${game.title} was removed.${kept ? " Your own files, such as saved games, are still in its folder." : ""}`));
</script>

<div class="app">
  <TitleBar online={session.online} address={session.address} />
  <div class="workspace">
    <Sidebar user={session.user} {library} {view} canPublish={publisher !== undefined} canManage={admin !== undefined && session.user.role === "admin"} {about} {scenario} {onscenario} onnavigate={(next) => (view = next)} />
    <main>
      {#if view.page === "library"}
        <LibraryPage {hub} {library} bind:filter onopen={open} onplay={play} />
      {:else if view.page === "downloads"}
        <DownloadsPage {library} onopen={open} />
      {:else if view.page === "publish" && publisher && publishing}
        <PublishPage {hub} {publisher} {publishing} user={session.user} onopen={open} onedit={edit} />
      {:else if view.page === "admin" && admin && publishing}
        <AdminPage {hub} {admin} {managed} {publishing} address={session.address} onchange={(game) => library.remember([game])} />
      {:else if view.page === "edit" && publisher}
        {const gameId = $derived(view.gameId)}
        <EditPage {hub} {publisher} {gameId} onclose={(saved) => finishEditing(gameId, saved)} />
      {:else if view.page === "game"}
        {#key view.gameId}
          {const gameId = $derived(view.gameId)}
          <GamePage {hub} {library} {gameId} user={session.user} onedit={publisher && (() => edit(gameId))} onback={() => (view = { page: "library" })} ontag={showTag} onplay={play} onuninstall={uninstall} onbrowse={browse} />
        {/key}
      {/if}
    </main>
  </div>
  {#if updating}<UpdateStrip {updating} publishing={publishing?.step !== undefined} />{/if}
  <ActivityStrip {library} {publishing} ondownloads={() => (view = { page: "downloads" })} onpublishing={() => (view = { page: publishing?.forClient ? "admin" : "publish" })} />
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
