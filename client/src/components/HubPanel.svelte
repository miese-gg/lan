<script lang="ts">
  import type { Session } from "../frame";

  let { hub }: { hub: Pick<Session, "online" | "meta"> } = $props();
</script>

<aside aria-labelledby="hub-heading">
  <section>
    <h2 id="hub-heading">Hub status</h2>
    <p class={["state", { offline: !hub.online }]}>{hub.online ? "● online" : "○ offline"}</p>
    <dl>
      <dt>Address</dt>
      <dd>{hub.meta.canonical_public_url}</dd>
      <dt>Hub version</dt>
      <dd>{hub.meta.hub_version}</dd>
    </dl>
    {#if !hub.online}
      <p class="hint">You can still play installed games. New games and updates need the hub.</p>
    {/if}
  </section>
</aside>

<style>
  aside {
    min-height: 0;
    padding: 18px 14px;
    overflow: auto;
    border-left: 1px solid var(--line);
    background: var(--side);
  }
  section {
    padding: 12px;
    border: 1px solid var(--hair);
  }
  h2 {
    margin: 0 0 9px;
    color: var(--amber);
    font-size: var(--small);
    font-weight: 400;
    letter-spacing: 0.14em;
    text-transform: uppercase;
  }
  p {
    margin: 0;
  }
  .state {
    color: var(--green);
  }
  .offline {
    color: var(--red);
  }
  dl {
    margin: 10px 0 0;
    font-size: var(--small);
  }
  dt {
    color: var(--muted);
  }
  dd {
    margin: 0 0 7px;
    color: var(--cyan);
    overflow-wrap: anywhere;
  }
  .hint {
    color: var(--ink);
    font-size: var(--small);
  }
  @media (max-width: 1150px) {
    aside {
      display: none;
    }
  }
</style>
