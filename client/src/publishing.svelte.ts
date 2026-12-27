import { describeError } from "./api/hub";
import { formatSize, percent } from "./format";
import type { NewRelease, Publisher, PublishStep } from "./publisher";

/** The release that is being published. It goes on while the author looks at other pages. */
export class Publishing {
  title = $state("");
  step = $state.raw<PublishStep | undefined>();
  /** The game that was published last, until the next attempt. */
  published = $state.raw<{ gameId: string; title: string } | undefined>();
  problem = $state("");

  constructor(private readonly publisher: Publisher) {}

  get value(): number {
    if (this.step?.step === "packing") return percent(this.step.done, this.step.size);
    if (this.step?.step === "uploading") return percent(this.step.sent, this.step.size);
    return this.step ? 100 : 0;
  }

  get text(): string {
    if (this.step?.step === "packing") return `Packing ${formatSize(this.step.size)}, ${this.value}%`;
    if (this.step?.step === "uploading") return `Uploading ${formatSize(this.step.sent)} of ${formatSize(this.step.size)}`;
    return this.step ? "The hub is checking the files" : "";
  }

  /** Tells whether it worked. */
  async start(title: string, release: NewRelease): Promise<boolean> {
    if (this.step) return false;
    this.title = `${title} ${release.version}`;
    this.problem = "";
    this.published = undefined;
    this.step = { step: "packing", done: 0, size: 0 };
    try {
      await this.publisher.publish(release, (step) => (this.step = step));
      this.published = { gameId: release.gameId, title: this.title };
      return true;
    } catch (error) {
      this.problem = describeError(error);
      return false;
    } finally {
      this.step = undefined;
    }
  }
}
