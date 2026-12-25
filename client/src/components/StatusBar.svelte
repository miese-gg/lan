<script lang="ts">
  import { shortKey } from "../format";
  import type { Session } from "../frame";
  import { scenarios, type Scenario } from "../sample";

  interface Props {
    session: Session;
    activeDownloads: number;
    scenario: Scenario;
    onscenario: (scenario: Scenario) => void;
  }
  let { session, activeDownloads, scenario, onscenario }: Props = $props();
</script>

<footer>
  <span>protocol <b>{session.meta.protocol_versions.join(", ")}</b></span>
  <span>identity <b>{session.user.nickname} / <span title={session.user.active_pubkey}>{shortKey(session.user.active_pubkey)}</span></b></span>
  <span>downloads <b>{activeDownloads} active</b></span>
  <label>
    sample scenario
    <select value={scenario} onchange={(event) => onscenario(event.currentTarget.value as Scenario)}>
      {#each Object.entries(scenarios) as [value, label] (value)}<option {value}>{label}</option>{/each}
    </select>
  </label>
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
  label {
    margin-left: auto;
  }
  select {
    border: 1px solid var(--amber-dim);
    background: var(--field);
    color: var(--amber-soft);
    font: inherit;
  }
  b {
    color: var(--amber-soft);
    font-weight: 400;
  }
</style>
