<script lang="ts">
  import AccountForm from "../components/AccountForm.svelte";
  import { formatCode, parseInvite, type JoinRequest } from "../desktop";

  let { onjoin }: { onjoin: (request: JoinRequest) => Promise<void> } = $props();

  let hub = $state("lanbox.local");
  let inviteCode = $state("");
  let nickname = $state("");
  let password = $state("");
  let repeated = $state("");

  /** Someone may paste the whole invite link into either field. */
  function readLink(text: string) {
    const invite = parseInvite(text);
    if (invite) ({ hub, code: inviteCode } = invite);
  }

  /** People type codes in small letters and without dashes. */
  function readCode(event: Event & { currentTarget: HTMLInputElement }) {
    const field = event.currentTarget;
    readLink(field.value);
    if (field.value.includes(":")) return;
    const cursor = field.selectionStart ?? field.value.length;
    const atEnd = cursor === field.value.length;
    const deleting = event instanceof InputEvent && event.inputType.startsWith("delete");
    const before = formatCode(field.value.slice(0, cursor), !deleting);
    inviteCode = formatCode(field.value, atEnd && !deleting);
    // Writing into the field moves the cursor to the end, which would disturb corrections.
    field.value = inviteCode;
    field.setSelectionRange(before.length, before.length);
  }

  function check(): string {
    if (Array.from(password).length < 8) return "The password needs at least 8 characters.";
    if (password !== repeated) return "The two passwords are different.";
    return "";
  }
</script>

<AccountForm button="Join" working="Joining…" {check} onsubmit={() => onjoin({ hub, inviteCode, nickname, password })}>
  <h1 class="visually-hidden">Join a hub</h1>
  <label>Hub <input bind:value={hub} oninput={() => readLink(hub)} required spellcheck="false" autocomplete="off" /></label>
  <label>
    Invite code or link
    <input bind:value={inviteCode} oninput={readCode} required spellcheck="false" autocomplete="off" />
  </label>
  <label>Nickname <input bind:value={nickname} required maxlength="32" spellcheck="false" autocomplete="off" /></label>
  <label>Password <input type="password" bind:value={password} required autocomplete="new-password" /></label>
  <label>Repeat password <input type="password" bind:value={repeated} required autocomplete="new-password" /></label>
  <p class="quiet">The password protects your key. If you forget it, an admin has to help you.</p>
</AccountForm>
