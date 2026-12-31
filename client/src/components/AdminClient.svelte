<script lang="ts">
  import type { Admin, ClientBundle, ClientSystem } from "../admin.svelte";
  import { CLIENT_ID, describeError, type Game, type Hub } from "../api/hub";
  import type { Publishing } from "../publishing.svelte";
  import ProgressBar from "./ProgressBar.svelte";
  import { whenHubIsBack } from "../reconnect.svelte";

  interface Props {
    hub: Hub;
    admin: Admin;
    publishing: Publishing;
  }
  let { hub, admin, publishing }: Props = $props();

  const SYSTEMS: { os: ClientSystem; name: string; format: string }[] = [
    { os: "windows", name: "Windows", format: "zip" },
    { os: "linux", name: "Linux", format: "tar.gz" },
    { os: "macos", name: "macOS", format: "tar.gz" },
  ];

  let client = $state.raw<Game | undefined>();
  let files = $state.raw<ClientBundle["files"]>({});
  let version = $state("");
  let problem = $state("");

  const offered = $derived(new Set<string>(client?.latest_release?.targets.map((target) => target.os)));
  const names = $derived(SYSTEMS.filter(({ os }) => offered.has(os)).map(({ name }) => name).join(", "));
  const chosen = $derived(SYSTEMS.map(({ os }) => os).filter((os) => files[os]));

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
  whenHubIsBack(() => {
    if (!client && problem) void load();
  });

  const choose = (system?: ClientSystem) =>
    attempt(async () => {
      const bundle = await admin.chooseClient(system);
      if (!bundle) return;
      // A folder is a complete choice; a single file only changes its own system.
      files = system ? { ...files, ...bundle.files } : bundle.files;
      version = bundle.version || version;
    });

  async function publish(event: SubmitEvent) {
    event.preventDefault();
    problem = "";
    if (await publishing.runForClient(version.trim(), (onstep) => admin.publishClient(version.trim(), chosen, onstep))) {
      files = {};
      version = "";
    }
    await load();
  }
</script>

{#if problem}<p class="notice error" role="alert">{problem}</p>{/if}

{#if client}
  <p>
    {#if client.latest_release}
      Everyone is offered version <b>{client.latest_release.version}</b> <span class="quiet">for {names}</span>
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
  <form onsubmit={publish}>
    <ul>
      {#each SYSTEMS as { os, name, format } (os)}
        <li>
          <b>{name}</b>
          {#if files[os]}
            <span class="good">{files[os]}</span>
          {:else}
            <span class="quiet">{offered.has(os) ? "Keeps its current file" : "Not offered"}</span>
          {/if}
          <span class="buttons">
            {#if files[os]}
              <button type="button" class="btn" aria-label={`Don't change ${name}`} onclick={() => (files = { ...files, [os]: undefined })}>Undo</button>
            {/if}
            <button type="button" class="btn" aria-label={`Choose the ${format} for ${name}`} onclick={() => choose(os)}>Choose {format}</button>
          </span>
        </li>
      {/each}
    </ul>
    <p class="quiet">Or take all of them from one folder, such as <code>client/release/hub</code>: <button type="button" class="btn" onclick={() => choose()}>Choose folder</button></p>
    {#if chosen.length > 0}
      <label>
        Version
        <input bind:value={version} required pattern="\d+\.\d+\.\d+(-[0-9A-Za-z.\-]+)?" title="Like 0.1.1 or 0.2.0-dev.1" placeholder="0.1.1" spellcheck="false" autocomplete="off" />
      </label>
      <p class="quiet">It must be higher than every version this hub has offered. Everyone will be asked to update, so publish only what you have built or checked yourself.</p>
      <button class="btn main">Publish for everyone</button>
    {/if}
  </form>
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
  ul {
    max-width: 640px;
    margin-bottom: 16px;
    padding: 0;
    list-style: none;
  }
  li {
    display: grid;
    grid-template-columns: 90px minmax(0, 1fr) auto;
    align-items: center;
    gap: 12px;
    padding: 10px 0;
    border-top: 1px solid var(--edge);
    overflow-wrap: anywhere;
  }
  li .buttons {
    margin: 0;
  }
  label {
    display: block;
    margin: 20px 0 12px;
  }
  input {
    display: block;
    width: min(220px, 100%);
    margin-top: 5px;
    padding: 8px 12px;
    border: 1px solid var(--edge);
    background: var(--night);
  }
  code {
    font: inherit;
    color: var(--amber-soft);
  }
</style>
