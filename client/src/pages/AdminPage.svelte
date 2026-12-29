<script lang="ts">
  import type { Admin, ManagedGames } from "../admin.svelte";
  import type { Game, Hub } from "../api/hub";
  import AdminGames from "../components/AdminGames.svelte";
  import AdminInvites from "../components/AdminInvites.svelte";
  import AdminUsers from "../components/AdminUsers.svelte";

  interface Props {
    hub: Hub;
    admin: Admin;
    managed: ManagedGames;
    /** The hub's address, for invite links. */
    address: string;
    onchange: (game: Game) => void;
  }
  let { hub, admin, managed, address, onchange }: Props = $props();

  const AREAS = { invites: "Invites", games: "Games", users: "Users" } as const;
  let area = $state<keyof typeof AREAS>("invites");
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
