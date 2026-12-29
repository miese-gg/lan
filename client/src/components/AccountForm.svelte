<script lang="ts">
  import type { Snippet } from "svelte";
  import { describeError } from "../api/hub";
  import Logo from "./Logo.svelte";

  interface Props {
    button: string;
    /** Shown on the button while the app is working. */
    working: string;
    /** Returns a sentence if something is wrong before anything is sent. */
    check?: () => string;
    onsubmit: () => Promise<void>;
    children: Snippet;
  }
  let { button, working, check, onsubmit, children }: Props = $props();

  let busy = $state(false);
  let problem = $state("");

  async function submit(event: SubmitEvent) {
    event.preventDefault();
    if (busy) return;
    problem = check?.() ?? "";
    if (problem) return;
    busy = true;
    try {
      await onsubmit();
    } catch (error) {
      problem = describeError(error);
    } finally {
      busy = false;
    }
  }
</script>

<div class="page">
  <Logo />
  <form onsubmit={submit}>
    {@render children()}
    {#if problem}<p class="notice error" role="alert">{problem}</p>{/if}
    <button class="btn main" disabled={busy}>{busy ? working : button}</button>
  </form>
</div>

<style>
  .page {
    width: min(540px, 100%);
  }
  form {
    display: grid;
    gap: 14px;
    width: min(380px, 100%);
    margin: 34px auto 0;
  }
  form :global(label) {
    display: block;
  }
  form :global(input) {
    display: block;
    width: 100%;
    margin-top: 5px;
    padding: 8px 12px;
    border: 1px solid var(--edge);
    background: var(--night);
  }
  .btn {
    margin-top: 8px;
    padding: 11px;
  }
</style>
