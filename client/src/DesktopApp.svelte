<script lang="ts">
  import { untrack } from "svelte";
  import { describeError } from "./api/hub";
  import TitleBar from "./components/TitleBar.svelte";
  import type { Desktop, SessionState } from "./desktop";
  import type { Session } from "./frame";
  import { Library } from "./library.svelte";
  import JoinPage from "./pages/JoinPage.svelte";
  import UnlockPage from "./pages/UnlockPage.svelte";
  import Shell from "./Shell.svelte";

  let { desktop }: { desktop: Desktop } = $props();

  let current = $state.raw<SessionState | undefined>();
  let problem = $state("");
  let online = $state(true);

  let library = $state.raw<Library | undefined>();
  const hub = untrack(() => desktop).hub((next) => (online = next));

  async function load() {
    problem = "";
    try {
      const games = await desktop.games();
      library = new Library(games.platform, desktop.installer, games.installed);
      current = await desktop.session();
    } catch (error) {
      problem = describeError(error);
    }
  }
  void untrack(load);

  const session = $derived<Session | undefined>(current?.status === "ready" ? { online, address: current.hub, user: current.user } : undefined);
</script>

{#if session && library}
  <Shell {session} {hub} {library} publisher={desktop.publisher} updater={desktop.updater} admin={desktop.admin} />
{:else}
  <div class="frame">
    <TitleBar />
    <main>
      {#if problem}
        <div class="notice error" role="alert">
          <p>{problem}</p>
          <button class="btn" onclick={load}>Try again</button>
        </div>
      {:else if current?.status === "none"}
        <JoinPage onjoin={async (request) => void (current = await desktop.join(request))} />
      {:else if current?.status === "locked"}
        <UnlockPage nickname={current.user.nickname} onunlock={async (password) => void (current = await desktop.unlock(password))} />
      {/if}
    </main>
  </div>
{/if}

<style>
  .frame {
    display: flex;
    flex-direction: column;
    height: 100vh;
  }
  main {
    display: grid;
    flex: 1;
    align-items: center;
    justify-items: center;
    min-height: 0;
    padding: 30px 20px;
    overflow: auto;
  }
</style>
