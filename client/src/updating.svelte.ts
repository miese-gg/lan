import { describeError, HubError } from "./api/hub";

/** Updates the client itself. Only the desktop app can do that. */
export interface Updater {
  /** Looks for a newer version, prepares it, and returns its name. */
  check(): Promise<string | null>;
  /** Switches to the prepared version. The client quits if that worked. */
  restart(): Promise<void>;
}

/** Tells the user when a new version of the client is ready. */
export class Updating {
  version = $state("");
  problem = $state("");
  restarting = $state(false);
  private checking = false;
  private reported = "";

  constructor(private readonly updater: Updater) {}

  async check(): Promise<void> {
    if (this.checking || this.restarting) return;
    this.checking = true;
    try {
      this.version = (await this.updater.check()) ?? "";
    } catch (error) {
      // Only what the user must solve is worth a message, and only once. The rest is tried again later.
      const code = error instanceof HubError ? error.code : "";
      if (code.startsWith("update_") && code !== this.reported) {
        this.reported = code;
        this.problem = describeError(error);
      }
    } finally {
      this.checking = false;
    }
  }

  async restart(): Promise<void> {
    if (this.restarting) return;
    this.restarting = true;
    this.problem = "";
    try {
      await this.updater.restart();
    } catch (error) {
      this.problem = describeError(error);
      // After any other problem, the version has to be prepared again.
      if (!(error instanceof HubError && error.code === "update_busy")) this.version = "";
      this.restarting = false;
    }
  }
}
