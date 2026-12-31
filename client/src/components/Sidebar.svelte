<script lang="ts">
  import type { About as AboutClient } from "../desktop";
  import { initials } from "../format";
  import type { AuthIdentity, View } from "../frame";
  import type { Library } from "../library.svelte";
  import { scenarios, type Scenario } from "../sample";
  import About from "./About.svelte";

  interface Props {
    user: AuthIdentity;
    library: Library;
    view: View;
    canPublish: boolean;
    canManage: boolean;
    /** Only in the desktop app. */
    about?: AboutClient;
    /** Only with sample data. */
    scenario?: Scenario;
    onnavigate: (view: View) => void;
    onscenario?: (scenario: Scenario) => void;
  }
  let { user, library, view, canPublish, canManage, about, scenario, onnavigate, onscenario }: Props = $props();

  // The pages of a game belong to the library.
  const current = $derived(view.page === "game" || view.page === "edit" ? "library" : view.page);
</script>

<aside>
  <nav aria-label="Main">
    <button aria-current={current === "library" ? "page" : undefined} onclick={() => onnavigate({ page: "library" })}>Library</button>
    <button aria-current={current === "downloads" ? "page" : undefined} onclick={() => onnavigate({ page: "downloads" })}>
      Downloads
      {#if library.activeDownloads > 0}<span class="info">{library.activeDownloads}<span class="visually-hidden"> running</span></span>{/if}
    </button>
    {#if canPublish}
      <button aria-current={current === "publish" ? "page" : undefined} onclick={() => onnavigate({ page: "publish" })}>Publish</button>
    {/if}
    {#if canManage}
      <button aria-current={current === "admin" ? "page" : undefined} onclick={() => onnavigate({ page: "admin" })}>Admin</button>
    {/if}
  </nav>
  <div class="bottom">
    {#if scenario}
      <label class="quiet">
      Sample data
      <select value={scenario} onchange={(event) => onscenario?.(event.currentTarget.value as Scenario)}>
        {#each Object.entries(scenarios) as [value, label] (value)}<option {value}>{label}</option>{/each}
      </select>
    </label>
    {/if}
    <div class="me"><span class="initials" aria-hidden="true">{initials(user.nickname)}</span><span>{user.nickname}</span></div>
    {#if about}<div class="about"><About {about} /></div>{/if}
  </div>
</aside>

<style>
  aside {
    display: flex;
    flex-direction: column;
    min-height: 0;
    padding: 20px 0 14px;
    overflow: auto;
    border-right: 1px solid var(--edge);
  }
  nav {
    display: grid;
    gap: 2px;
  }
  nav button {
    display: flex;
    justify-content: space-between;
    padding: 9px 20px;
    border: 0;
    border-left: 4px solid transparent;
    background: none;
    color: var(--muted);
    text-align: left;
  }
  nav button:hover {
    color: var(--amber-soft);
  }
  nav button[aria-current="page"] {
    border-color: var(--amber);
    background: var(--raised);
    color: var(--amber);
  }
  nav button:focus-visible {
    outline-offset: -2px;
  }
  .bottom {
    display: grid;
    gap: 16px;
    margin-top: auto;
    padding: 20px 20px 0;
  }
  select {
    width: 100%;
    margin-top: 4px;
    padding: 5px 24px 5px 8px;
  }
  .me {
    display: flex;
    align-items: center;
    gap: 10px;
    overflow-wrap: anywhere;
  }
  .initials {
    flex: none;
    width: 34px;
    height: 34px;
    color: var(--ink);
    font-size: var(--small);
    text-shadow: none;
  }
  @media (max-width: 720px) {
    aside {
      flex-direction: row;
      padding: 0;
      border: 0;
      border-bottom: 1px solid var(--edge);
    }
    nav {
      display: flex;
    }
    nav button {
      align-items: center;
      gap: 8px;
    }
    .bottom {
      margin: 0 0 0 auto;
      padding: 4px 12px;
    }
    label {
      display: flex;
      align-items: center;
      gap: 10px;
      white-space: nowrap;
    }
    select {
      margin: 0;
    }
    .me,
    .about {
      display: none;
    }
  }
</style>
