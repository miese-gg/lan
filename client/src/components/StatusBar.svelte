<script lang="ts">
  import { shortKey, type FrameData } from "../frame";

  let { data }: { data: FrameData } = $props();
</script>

<footer>
  <span>protocol <b>{data.hub.meta.protocol_versions.join(", ")}</b></span>
  <span>identity <b>{data.user.nickname} / <span title={data.user.active_pubkey}>{shortKey(data.user.active_pubkey)}</span></b></span>
  <span>downloads <b>{data.activeDownloads} active</b></span>
</footer>

<style>
  footer {
    display: flex;
    flex-wrap: wrap;
    gap: 2px 20px;
    padding: 6px 12px;
    border-top: 1px solid var(--line);
    background: var(--bar);
    color: var(--amber-dim);
    font-size: var(--small);
  }
  b {
    color: var(--amber-soft);
    font-weight: 400;
  }
</style>
