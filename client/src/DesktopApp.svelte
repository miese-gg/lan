<script lang="ts">
  import { untrack } from "svelte";
  import { describeError } from "./api/hub";
  import About from "./components/About.svelte";
  import TitleBar from "./components/TitleBar.svelte";
  import type { Desktop, SessionState } from "./desktop";
  import type { Session } from "./frame";
  import { Library } from "./library.svelte";
  import JoinPage from "./pages/JoinPage.svelte";
  import UnlockPage from "./pages/UnlockPage.svelte";
  import { hubIsBack } from "./reconnect.svelte";
  import Shell from "./Shell.svelte";

  let { desktop }: { desktop: Desktop } = $props();

  let current = $state.raw<SessionState | undefined>();
  let problem = $state("");
  let online = $state(true);

  /** How often to ask whether the hub can be reached, in milliseconds. */
  const WHILE_ONLINE = 60_000;
  const WHILE_OFFLINE = 5_000;

  let library = $state.raw<Library | undefined>();
  const hub = untrack(() => desktop).hub((next) => {
    if (next && !online) hubIsBack();
    online = next;
  });

  let checking = false;
  async function check() {
    if (checking) return;
    checking = true;
    await hub.check().catch(() => {}); // The hub object reports what it found out.
    checking = false;
  }

  const joined = $derived(current?.status === "ready");
  $effect(() => {
    if (!joined) return;
    const timer = setInterval(() => void check(), online ? WHILE_ONLINE : WHILE_OFFLINE);
    return () => clearInterval(timer);
  });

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
  <Shell {session} {hub} {library} publisher={desktop.publisher} updater={desktop.updater} admin={desktop.admin} about={desktop.about} />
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
    <div class="about"><About about={desktop.about} /></div>
  </div>
{/if}

<style>
  .frame {
    display: flex;
    flex-direction: column;
    height: 100vh;
  }
  .about {
    padding: 0 20px 14px;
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
