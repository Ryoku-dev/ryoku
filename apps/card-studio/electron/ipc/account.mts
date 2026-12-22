// The Ryoku Account state the Ember assistant needs (CardAccount.qml's status): `ryoku-hub
// account status`. Signing in lives on the Ryoku Account page, which this only opens.
import { execFile } from "node:child_process";
import { HubError, run } from "../hub.mts";
import type { Context } from "./context.mts";

export function register(ctx: Context): void {
  ctx.handle("studio:account:status", () => run(["account", "status"], { timeout: 60_000 }));

  ctx.handle("studio:account:open", () => new Promise<void>((resolve, reject) => {
    execFile("ryoku-shell", ["hub", "open", "ryoku-account"], { timeout: 15_000 }, error =>
      error ? reject(new HubError("Ryoku Account could not be opened.", "error")) : resolve());
  }));
}
