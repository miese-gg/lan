<script lang="ts">
  import AccountForm from "../components/AccountForm.svelte";

  let { nickname, onunlock }: { nickname: string; onunlock: (password: string) => Promise<void> } = $props();
  let password = $state("");
</script>

<AccountForm button="Unlock" working="Unlocking…" onsubmit={() => onunlock(password)}>
  <h1>Hello {nickname}</h1>
  <label>Password <input type="password" bind:value={password} required autocomplete="current-password" /></label>
</AccountForm>
