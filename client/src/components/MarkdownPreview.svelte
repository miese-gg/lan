<script lang="ts">
  import Markdown from "./Markdown.svelte";

  let { text }: { text: string } = $props();
</script>

{#if text.trim()}
  <div><span class="label">Preview</span><Markdown {text} /></div>
{/if}

<style>
  div {
    width: 100%;
    padding: 12px 14px;
    border: 1px dashed var(--edge);
  }
</style>
