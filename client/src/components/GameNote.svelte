<script lang="ts">
  import type { Game } from "../api/hub";
  import { formatSize } from "../format";
  import { targetFor, type Library } from "../library.svelte";

  interface Props {
    library: Library;
    gameId: string;
    /** Missing while the hub can't be reached. */
    game?: Game;
  }
  let { library, gameId, game }: Props = $props();

  const installed = $derived(library.installed[gameId]);

  /** The one thing worth knowing about a game besides its button. */
  const note = $derived.by((): { tone: "quiet" | "info" | "wrong"; text: string } => {
    const transfer = library.transferFor(gameId);
    if (transfer?.state === "failed") {
      return { tone: "wrong", text: `${transfer.problem}${installed ? ` Version ${installed.version} still works.` : ""}` };
    }
    if (!game) return { tone: "quiet", text: installed?.version ?? "" };
    const target = targetFor(game, library.platform);
    const size = target ? `, ${formatSize(target.size)}` : "";
    const { offered, state, withdrawn } = library.decide(game);
    if (state === "switch") return { tone: "info", text: `Everyone plays ${offered?.version}${size}` };
    if (withdrawn) return { tone: "wrong", text: `Withdrawn: ${withdrawn}` };
    if (state === "update") return { tone: "info", text: `${offered?.version} is ready${size}` };
    if (state === "no-release") return { tone: "quiet", text: "No release yet" };
    if (state === "unsupported") return { tone: "quiet", text: "Not for your system" };
    if (installed) {
      if (game.version_rule === "required" && !target) {
        return { tone: "info", text: `Everyone plays ${offered?.version}, which is not available for your system` };
      }
      return { tone: "quiet", text: game.owner ? `${installed.version} by ${game.owner.nickname}` : installed.version };
    }
    return { tone: "quiet", text: target ? formatSize(target.size) : "" };
  });
</script>

<p class={note.tone} role={note.tone === "wrong" ? "alert" : undefined}>{note.text}</p>
