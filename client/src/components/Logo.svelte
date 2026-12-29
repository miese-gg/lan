<script module lang="ts">
  // Drawn as a graphic, so that no font can change it.
  const LETTERS = [
    "███╗   ███╗ ██╗ ███████╗ ███████╗ ███████╗    ██████╗   ██████╗ ",
    "████╗ ████║ ██║ ██╔════╝ ██╔════╝ ██╔════╝   ██╔════╝  ██╔════╝ ",
    "██╔████╔██║ ██║ █████╗   ███████╗ █████╗     ██║  ███╗ ██║  ███╗",
    "██║╚██╔╝██║ ██║ ██╔══╝   ╚════██║ ██╔══╝     ██║   ██║ ██║   ██║",
    "██║ ╚═╝ ██║ ██║ ███████╗ ███████║ ███████╗   ╚██████╔╝ ╚██████╔╝",
    "╚═╝     ╚═╝ ╚═╝ ╚══════╝ ╚══════╝ ╚══════╝ █  ╚═════╝   ╚═════╝ ",
  ];
  const WIDTH = 10;
  const HEIGHT = 18;
  /** Both strokes of each outline character within one cell. */
  const STROKES: Record<string, string> = {
    "║": "M3.6 0v18M6.4 0v18",
    "═": "M0 7.6h10M0 10.4h10",
    "╔": "M10 7.6H3.6V18M10 10.4H6.4V18",
    "╗": "M0 7.6H6.4V18M0 10.4H3.6V18",
    "╚": "M3.6 0V10.4H10M6.4 0V7.6H10",
    "╝": "M6.4 0V10.4H0M3.6 0V7.6H0",
  };

  function draw(rows: string[]) {
    let blocks = "";
    const outline: { x: number; y: number; d: string }[] = [];
    rows.forEach((row, y) =>
      [...row].forEach((character, x) => {
        const d = STROKES[character];
        if (character === "█") blocks += `M${x * WIDTH} ${y * HEIGHT}h${WIDTH}v${HEIGHT}h-${WIDTH}z`;
        else if (d) outline.push({ x: x * WIDTH, y: y * HEIGHT, d });
      }),
    );
    return { blocks, outline, width: rows[0]!.length * WIDTH, height: rows.length * HEIGHT };
  }

  const full = draw(LETTERS);
  const m = draw(LETTERS.slice(0, 5).map((row) => row.slice(0, 10)));
  const lines = Array.from({ length: Math.ceil((full.height - 4) / 4.5) }, (_, index) => `M0 ${4 + index * 4.5}h${full.width}v1h-${full.width}z`).join("");
</script>

<script lang="ts">
  /** The whole name with its outline, or only the M in the current text colour for small places. */
  let { small = false }: { small?: boolean } = $props();
  const id = $props.id();
</script>

{#if small}
  <svg viewBox="0 0 {m.width} {m.height}" aria-hidden="true"><path fill="currentColor" d={m.blocks} /></svg>
{:else}
  <svg class="full" viewBox="0 0 {full.width} {full.height}" role="img" aria-label="miese.gg">
    <clipPath {id}><path d={full.blocks} /></clipPath>
    <g fill="none" stroke="#ffb000" stroke-width="1.1">
      {#each full.outline as part, index (index)}<path transform="translate({part.x} {part.y})" d={part.d} />{/each}
    </g>
    <path fill="#ffb000" d={full.blocks} />
    <path fill="#8f6000" clip-path="url(#{id})" d={lines} />
  </svg>
{/if}

<style>
  svg {
    display: block;
    height: 100%;
  }
  .full {
    width: 100%;
    height: auto;
    overflow: visible;
    filter: drop-shadow(0 0 9px rgb(255 176 0 / 40%));
  }
</style>
