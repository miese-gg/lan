<script lang="ts">
  import { formatSize, percent } from "../format";
  import type { Library } from "../library.svelte";
  import type { Publishing } from "../publishing.svelte";
  import ProgressBar from "./ProgressBar.svelte";

  interface Props {
    library: Library;
    publishing?: Publishing;
    ondownloads: () => void;
    onpublishing: () => void;
  }
  let { library, publishing, ondownloads, onpublishing }: Props = $props();

  const running = $derived(library.transfers.filter((transfer) => transfer.state === "running"));
  // The oldest one is the most interesting: it finishes first.
  const transfer = $derived(running.at(-1));
</script>

{#if publishing?.step}
  <footer>
    <button class="open" onclick={onpublishing}>{publishing.title}</button>
    <ProgressBar label={`Publishing ${publishing.title}`} value={publishing.value} busy={publishing.step.step === "finishing"} />
    <span class="quiet">{publishing.text}</span>
  </footer>
{/if}
{#if transfer}
  <footer>
    <button class="open" onclick={ondownloads}>{transfer.title}{running.length > 1 ? ` and ${running.length - 1} more` : ""}</button>
    <ProgressBar label={`Downloading ${transfer.title}`} value={percent(transfer.received, transfer.size)} />
    <span class="quiet">{formatSize(transfer.received)} of {formatSize(transfer.size)}</span>
  </footer>
{/if}

<style>
  footer {
    display: grid;
    grid-template-columns: auto minmax(60px, 1fr) auto;
    align-items: center;
    gap: 18px;
    padding: 10px 20px;
    border-top: 1px solid var(--edge);
    background: var(--raised);
  }
</style>
