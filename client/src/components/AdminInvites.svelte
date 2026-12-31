<script lang="ts">
  import { allInvites, allUsers, inviteLink, type Admin, type Invite, type Role } from "../admin.svelte";
  import { describeError } from "../api/hub";
  import { formatTime } from "../format";
  import { whenHubIsBack } from "../reconnect.svelte";

  let { admin, address }: { admin: Admin; address: string } = $props();

  const LIFETIMES = [
    [3600, "1 hour"],
    [86400, "1 day"],
    [604800, "7 days"],
  ] as const;

  let invites = $state.raw<Invite[] | undefined>();
  /** Nicknames by user ID. Without them, the list only says less. */
  let names = $state.raw(new Map<string, string>());
  let problem = $state("");
  let busy = $state(false);
  let role = $state<Role>("member");
  let seconds = $state<number>(86400);
  let created = $state.raw<Invite | undefined>();
  let copied = $state("");

  const open = $derived(invites?.filter((invite) => invite.status === "open") ?? []);
  const earlier = $derived(invites?.filter((invite) => invite.status !== "open") ?? []);

  async function attempt(work: () => Promise<void>) {
    problem = "";
    busy = true;
    try {
      await work();
    } catch (error) {
      problem = describeError(error);
    } finally {
      busy = false;
    }
  }

  async function refresh() {
    const users = allUsers(admin).catch(() => []);
    invites = await allInvites(admin);
    names = new Map((await users).map((user) => [user.user_id, user.nickname]));
  }

  const load = () => attempt(refresh);
  void load();
  whenHubIsBack(() => {
    if (!invites && problem) void load();
  });

  const create = () =>
    attempt(async () => {
      created = undefined;
      created = await admin.createInvite(role, seconds);
      role = "member"; // Nobody should create a second admin invite by accident.
      await refresh();
    });

  const revoke = (invite: Invite) =>
    attempt(async () => {
      await admin.revokeInvite(invite.invite_id);
      if (created?.invite_id === invite.invite_id) created = undefined;
      await refresh();
    });

  async function copy(text: string, name: string) {
    try {
      await navigator.clipboard.writeText(text);
      copied = `${name} copied.`;
    } catch {
      copied = "Copying didn't work. Select the text and copy it yourself.";
    }
  }

  function origin(invite: Invite): string {
    const name = invite.created_by ? names.get(invite.created_by) : "the hub";
    return name ? `, created by ${name}` : "";
  }

  function ended(invite: Invite): string {
    const user = invite.used_by && names.get(invite.used_by);
    if (invite.used_at) return `Used ${user ? `by ${user}, ` : ""}${formatTime(invite.used_at)}`;
    if (invite.revoked_at) return `Revoked ${formatTime(invite.revoked_at)}`;
    return `Expired ${formatTime(invite.expires_at)}`;
  }
</script>

{#if problem}
  <div class="notice error" role="alert">
    <p>{problem}</p>
    {#if !invites}<button class="btn" onclick={load}>Try again</button>{/if}
  </div>
{/if}

<form onsubmit={(event) => { event.preventDefault(); void create(); }}>
  <label>Invite for <select bind:value={role}><option value="member">a member</option><option value="admin">an admin</option></select></label>
  <label>Valid for <select bind:value={seconds}>{#each LIFETIMES as [value, name] (value)}<option {value}>{name}</option>{/each}</select></label>
  <button class="btn main" disabled={busy}>Create invite</button>
</form>
{#if role === "admin"}<p class="quiet">Admins can do everything on this hub, also remove your games.</p>{/if}

{#if created?.code}
  {const code = $derived(created.code)}
  <div class="notice created" role="status">
    <p>New invite for {created.role === "admin" ? "an admin" : "a member"}: <b class="code">{code}</b></p>
    {#if created.role === "admin"}<p>This code is shown only now. Give it only to the person who should become an admin.</p>{/if}
    <div class="buttons">
      <button class="btn" onclick={() => copy(code, "Code")}>Copy code</button>
      <button class="btn" onclick={() => copy(inviteLink(address, code), "Link")}>Copy link</button>
    </div>
  </div>
{/if}
<p class="quiet" role="status">{copied}</p>

{#if invites}
  <h2 class="label">Open</h2>
  <ul>
    {#each open as invite (invite.invite_id)}
      <li>
        <span class="code">{invite.code ?? "code hidden"}</span>
        <span>{invite.role === "admin" ? "Admin" : "Member"} <span class="quiet">until {formatTime(invite.expires_at)}{origin(invite)}</span></span>
        <span class="buttons">
          {#if invite.code}<button class="btn" onclick={() => copy(invite.code!, "Code")}>Copy <span class="visually-hidden">{invite.code}</span></button>{/if}
          <button class="btn" disabled={busy} onclick={() => revoke(invite)}>Revoke <span class="visually-hidden">{invite.code ?? "admin invite"}</span></button>
        </span>
      </li>
    {:else}
      <li class="quiet">No open invites.</li>
    {/each}
  </ul>
  {#if earlier.length > 0}
    <details>
      <summary class="label">Earlier ({earlier.length})</summary>
      <ul>
        {#each earlier as invite (invite.invite_id)}
          <li><span>{invite.role === "admin" ? "Admin" : "Member"}</span><span class="quiet">{ended(invite)}</span></li>
        {/each}
      </ul>
    </details>
  {/if}
{:else if !problem}
  <p role="status">Loading invites…</p>
{/if}

<style>
  form {
    display: flex;
    flex-wrap: wrap;
    align-items: end;
    gap: 12px;
    margin-bottom: 12px;
  }
  select {
    display: block;
    margin-top: 5px;
    padding: 7px 28px 7px 12px;
  }
  .notice {
    margin-bottom: 16px;
  }
  .created {
    border-color: var(--green);
  }
  .code {
    color: var(--amber);
    user-select: all;
  }
  .label {
    margin: 24px 0 8px;
  }
  summary {
    cursor: pointer;
  }
  li {
    display: grid;
    grid-template-columns: 170px minmax(0, 1fr) auto;
    align-items: center;
    gap: 12px;
    padding: 10px 0;
    border-top: 1px solid var(--edge);
  }
  li.quiet {
    display: block;
  }
  .buttons {
    display: flex;
    flex-wrap: wrap;
    gap: 8px;
  }
  @media (max-width: 720px) {
    li {
      grid-template-columns: minmax(0, 1fr);
    }
  }
</style>
