import { CLIENT_ID, describeError } from "./api/hub";
import { formatSize, percent } from "./format";
import type { NewRelease, Publisher, PublishStep } from "./publisher";

/** The release that is being published. It goes on while the author looks at other pages. */
export class Publishing {
  title = $state("");
  /** Whether it is this client itself, which has its own place on the admin page. */
  forClient = $state(false);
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

  /** Publishes a game and tells whether it worked. */
  start(title: string, release: NewRelease): Promise<boolean> {
    return this.run(false, release.gameId, `${title} ${release.version}`, (onstep) => this.publisher.publish(release, onstep));
  }

  /** Publishes a new version of this client itself and tells whether it worked. */
  runForClient(version: string, work: (onstep: (step: PublishStep) => void) => Promise<void>): Promise<boolean> {
    return this.run(true, CLIENT_ID, `miese.gg LAN client ${version}`, work);
  }

  private async run(forClient: boolean, gameId: string, title: string, work: (onstep: (step: PublishStep) => void) => Promise<void>): Promise<boolean> {
    if (this.step) return false;
    this.forClient = forClient;
    this.title = title;
    this.problem = "";
    this.published = undefined;
    this.step = { step: "packing", done: 0, size: 0 };
    try {
      await work((step) => (this.step = step));
      this.published = { gameId, title };
      return true;
    } catch (error) {
      this.problem = describeError(error);
      return false;
    } finally {
      this.step = undefined;
    }
  }
}
