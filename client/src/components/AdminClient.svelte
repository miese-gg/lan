<script lang="ts">
  import type { Admin, ClientBundle } from "../admin.svelte";
  import { CLIENT_ID, describeError, type Game, type Hub } from "../api/hub";
  import type { Publishing } from "../publishing.svelte";
  import ProgressBar from "./ProgressBar.svelte";

  interface Props {
    hub: Hub;
    admin: Admin;
    publishing: Publishing;
  }
  let { hub, admin, publishing }: Props = $props();

  const NAMES: Record<string, string> = { windows: "Windows", linux: "Linux", macos: "macOS" };
  const list = (systems: string[]) => systems.map((system) => NAMES[system] ?? system).join(", ");

  let client = $state.raw<Game | undefined>();
  let bundle = $state.raw<ClientBundle | null>(null);
  let problem = $state("");

  const offered = $derived([...new Set(client?.latest_release?.targets.map((target) => target.os))]);
  const lost = $derived(bundle ? Object.keys(NAMES).filter((system) => !bundle!.systems.includes(system)) : []);

  async function attempt(work: () => Promise<void>) {
    problem = "";
    try {
      await work();
    } catch (error) {
      problem = describeError(error);
    }
  }

  const load = () => attempt(async () => void (client = await hub.getGame(CLIENT_ID)));
  void load();

  const choose = () => attempt(async () => void (bundle = (await admin.chooseClient()) ?? bundle));

  async function publish() {
    if (!bundle) return;
    problem = "";
    if (await publishing.runForClient(bundle.version, (onstep) => admin.publishClient(onstep))) bundle = null;
    await load();
  }
</script>

{#if problem}<p class="notice error" role="alert">{problem}</p>{/if}

{#if client}
  <p>
    {#if client.latest_release}
      Everyone is offered version <b>{client.latest_release.version}</b> <span class="quiet">for {list(offered)}</span>
    {:else}
      This hub doesn't offer the client yet.
    {/if}
  </p>
{/if}

{#if publishing.forClient && publishing.published}
  <p class="notice done" role="status">{publishing.published.title} is published. The hub's start page offers it, and installed clients will show the update.</p>
{/if}
{#if publishing.forClient && publishing.problem}<p class="notice error" role="alert">{publishing.problem}</p>{/if}

{#if publishing.step}
  <div class="notice" role="status">
    <b>{publishing.title}</b>
    <ProgressBar label={`Publishing ${publishing.title}`} value={publishing.value} busy={publishing.step.step === "finishing"} />
    <p>{publishing.text}</p>
  </div>
{:else}
  <h2 class="label">New version</h2>
  {#if bundle}
    <p>Version <b>{bundle.version}</b> for {list(bundle.systems)}</p>
    {#if lost.length > 0}
      <p class="notice error">There is no {list(lost)} in this folder. People get only what the newest version contains, so {list(lost)} will not be offered.</p>
    {/if}
    <p class="quiet">Everyone on this hub will be asked to update. The new version replaces the client on their computers, so publish only what you have built or checked yourself.</p>
    <div class="buttons">
      <button class="btn main" onclick={publish}>Publish for everyone</button>
      <button class="btn" onclick={choose}>Choose another folder</button>
    </div>
  {:else}
    <p class="quiet">Choose the folder <code>client/release/hub</code>, which <code>make release-linux</code> and the other builds fill.</p>
    <div class="buttons"><button class="btn" onclick={choose}>Choose folder</button></div>
  {/if}
{/if}

<style>
  p,
  .buttons {
    max-width: 640px;
    margin-bottom: 12px;
  }
  .label {
    margin: 24px 0 8px;
  }
  .done {
    border-color: var(--green);
  }
  .buttons {
    display: flex;
    flex-wrap: wrap;
    gap: 8px;
  }
  code {
    font: inherit;
    color: var(--amber-soft);
  }
</style>
