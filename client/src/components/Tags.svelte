<script lang="ts">
  let { tags, ontag }: { tags: string[]; ontag: (tag: string) => void } = $props();
</script>

<div>
  {#each tags as tag (tag)}<button class="open" onclick={() => ontag(tag)}><span class="visually-hidden">Show games tagged</span> #{tag}</button>{/each}
</div>

<style>
  div {
    display: flex;
    flex-wrap: wrap;
    gap: 2px 14px;
  }
  button {
    color: var(--amber-soft);
  }
</style>
