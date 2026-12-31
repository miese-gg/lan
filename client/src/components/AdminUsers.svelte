<script lang="ts">
  import { allUsers, type Admin, type User } from "../admin.svelte";
  import { describeError } from "../api/hub";
  import { formatDate, formatTime, shortKey } from "../format";
  import { whenHubIsBack } from "../reconnect.svelte";

  let { admin }: { admin: Admin } = $props();

  let users = $state.raw<User[] | undefined>();
  let problem = $state("");

  async function load() {
    problem = "";
    try {
      users = await allUsers(admin);
    } catch (error) {
      problem = describeError(error);
    }
  }
  void load();
  whenHubIsBack(() => {
    if (!users && problem) void load();
  });
</script>

{#if problem}
  <div class="notice error" role="alert">
    <p>{problem}</p>
    <button class="btn" onclick={load}>Try again</button>
  </div>
{:else if users}
  <table>
    <thead>
      <tr class="label"><th scope="col">Name</th><th scope="col">Role</th><th scope="col">Joined</th><th scope="col">Key</th><th scope="col">Last seen</th></tr>
    </thead>
    <tbody>
      {#each users as user (user.user_id)}
        <tr>
          <th scope="row">{user.nickname}</th>
          <td class={[user.role === "admin" && "info"]}>{user.role === "admin" ? "Admin" : "Member"}</td>
          <td>{formatDate(user.created_at)}</td>
          <td class="quiet">{user.active_pubkey ? shortKey(user.active_pubkey) : "no key"}</td>
          <td>{user.last_seen_at ? formatTime(user.last_seen_at) : "never"}</td>
        </tr>
      {/each}
    </tbody>
  </table>
{:else}
  <p role="status">Loading users…</p>
{/if}

<style>
  table {
    width: 100%;
    border-collapse: collapse;
  }
  th,
  td {
    padding: 10px 14px 10px 0;
    border-bottom: 1px solid var(--edge);
    text-align: left;
    overflow-wrap: anywhere;
  }
  thead th {
    font-weight: 400;
  }
  @media (max-width: 720px) {
    /* Joined and key are the least important. */
    :is(th, td):is(:nth-child(3), :nth-child(4)) {
      display: none;
    }
  }
</style>
