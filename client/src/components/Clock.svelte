<script lang="ts">
  let now = $state(new Date());

  $effect(() => {
    const timer = setInterval(() => (now = new Date()), 1000);
    return () => clearInterval(timer);
  });

  const text = $derived(now.toLocaleTimeString("de-CH", { hour12: false }));
</script>

<time>{text}</time>
