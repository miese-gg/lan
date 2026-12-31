<script lang="ts" module>
  import type { Build, System } from "../publisher";

  /** What an author enters for one version. */
  export interface NewVersion {
    version: string;
    notes: string;
    builds: Partial<Record<System, { build: Build; program: string }>>;
  }

  export const emptyVersion = (): NewVersion => ({ version: "", notes: "", builds: {} });

  /** Whether there is something to publish, and it is known how to start it. */
  export function isComplete({ builds }: NewVersion): boolean {
    const chosen = Object.values(builds);
    return chosen.length > 0 && chosen.every(({ program }) => program !== "");
  }
</script>

<script lang="ts">
  import { describeError } from "../api/hub";
  import { formatSize } from "../format";
  import type { Publisher } from "../publisher";
  import MarkdownField from "./MarkdownField.svelte";

  interface Props {
    publisher: Publisher;
    /** Changed in place. */
    entered: NewVersion;
    /** The name of the newest version, if there is one. */
    newest?: string;
  }
  let { publisher, entered = $bindable(), newest }: Props = $props();

  const SYSTEMS: { system: System; name: string }[] = [
    { system: "linux", name: "Linux" },
    { system: "windows", name: "Windows" },
    { system: "macos", name: "macOS" },
  ];

  let problem = $state("");

  async function choose(system: System) {
    problem = "";
    try {
      const build = await publisher.chooseBuild(system);
      if (build) entered.builds[system] = { build, program: build.programs.length === 1 ? build.programs[0]! : "" };
    } catch (error) {
      problem = describeError(error);
    }
  }
</script>

<label>
  Version {#if newest}<span class="quiet">the newest is {newest}</span>{/if}
  <input bind:value={entered.version} required maxlength="64" pattern="[A-Za-z0-9][A-Za-z0-9._+\-]*" title="Letters, digits, and . _ + -" placeholder="1.0" spellcheck="false" />
</label>
<MarkdownField label="What's new" help="Only what changed in this version. For the first one, say that it is the first." bind:value={entered.notes} maxlength={100000} placeholder={"- **New:** a track through the laundry room\n- Fixed: karts no longer fall through the stairs"} />

<div class="files" role="group" aria-label="Files">
  <span>Files <span class="quiet">a folder with the finished game for each system, at least one</span></span>
  <ul>
    {#each SYSTEMS as { system, name } (system)}
      {const entry = $derived(entered.builds[system])}
      <li>
        <b>{name}</b>
        {#if entry}
          <div class="chosen">
            <span>{entry.build.folder}</span>
            <span class="quiet">{entry.build.files} files, {formatSize(entry.build.size)}</span>
            <label>
              Starts with
              <select bind:value={entry.program} required><option value="" disabled>Choose the program</option>{#each entry.build.programs as program (program)}<option>{program}</option>{/each}</select>
            </label>
          </div>
          <button type="button" class="btn" onclick={() => delete entered.builds[system]}>Leave out</button>
        {:else}
          <span class="quiet">not included</span>
          <button type="button" class="btn" onclick={() => choose(system)}>Choose folder <span class="visually-hidden">for {name}</span></button>
        {/if}
      </li>
    {/each}
  </ul>
  {#if problem}<p class="wrong" role="alert">{problem}</p>{/if}
</div>

<style>
  .files {
    width: 100%;
  }
  ul {
    margin-top: 8px;
    padding: 0;
    list-style: none;
  }
  li {
    display: grid;
    grid-template-columns: 80px minmax(0, 1fr) auto;
    align-items: center;
    gap: 16px;
    padding: 12px 0;
    border-top: 1px solid var(--edge);
  }
  .chosen {
    display: grid;
    gap: 6px;
    overflow-wrap: anywhere;
  }
</style>
