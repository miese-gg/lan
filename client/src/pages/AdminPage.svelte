<script lang="ts">
  import { untrack } from "svelte";
  import type { Admin, ManagedGames } from "../admin.svelte";
  import type { Game, Hub } from "../api/hub";
  import AdminClient from "../components/AdminClient.svelte";
  import AdminGames from "../components/AdminGames.svelte";
  import AdminInvites from "../components/AdminInvites.svelte";
  import AdminUsers from "../components/AdminUsers.svelte";
  import type { Publishing } from "../publishing.svelte";

  interface Props {
    hub: Hub;
    admin: Admin;
    managed: ManagedGames;
    publishing: Publishing;
    /** The hub's address, for invite links. */
    address: string;
    onchange: (game: Game) => void;
  }
  let { hub, admin, managed, publishing, address, onchange }: Props = $props();

  const AREAS = { invites: "Invites", games: "Games", users: "Users", client: "Client" } as const;
  // Somebody who comes back while the client is being published wants to see that.
  let area = $state<keyof typeof AREAS>(untrack(() => (publishing.step && publishing.forClient ? "client" : "invites")));
</script>

<h1>Admin</h1>

<div class="areas" role="group" aria-label="Admin areas">
  {#each Object.entries(AREAS) as [id, name] (id)}
    <button class="btn" aria-pressed={area === id} onclick={() => (area = id as keyof typeof AREAS)}>{name}</button>
  {/each}
</div>

{#if area === "invites"}
  <AdminInvites {admin} {address} />
{:else if area === "games"}
  <AdminGames {hub} {admin} {managed} {onchange} />
{:else if area === "client"}
  <AdminClient {hub} {admin} {publishing} />
{:else}
  <AdminUsers {admin} />
{/if}

<style>
  .areas {
    display: flex;
    flex-wrap: wrap;
    gap: 8px;
    margin: 18px 0 24px;
  }
  [aria-pressed="true"] {
    border-color: var(--amber);
    background: var(--raised);
    color: var(--amber);
  }
</style>
