// The Submit place's account side (CardAccount.qml). Everything is `ryoku-hub account ...`: the
// app signs nothing and uploads nothing, and Go signs the exact bytes it showed with the nonce
// of the draft the person saw. Signing in and linking live on the Ryoku Account page.
import { execFile } from "node:child_process";
import { HubError, run, studio } from "../hub.mts";
import type { Context } from "./context.mts";

const refuse = (message: string) => new HubError(message, "input");
const object = (value: unknown): Record<string, unknown> => {
  if (value && typeof value === "object" && !Array.isArray(value)) return value as Record<string, unknown>;
  throw refuse("Expected an object.");
};
const ACTIONS = ["status", "upload", "cancel", "select", "clear", "local"] as const;
const UUID = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/;
const id = (value: unknown): string => {
  if (typeof value === "string" && /^[0-9a-f]{12}$/.test(value)) return value;
  throw refuse("That is not a design id.");
};
// a check or a pack that finds fault is an answer to show, not a failure of the call
const report = (work: Promise<unknown>) => work.catch(error => {
  if (error instanceof HubError && error.kind === "refusal" && error.data) return error.data;
  throw error;
});
const account = (args: string[]) => run(["account", ...args], { timeout: 60_000 });

export function register(ctx: Context): void {
  ctx.handle("studio:account:status", () => account(["status"]));

  // Signing in is the Ryoku Account window's: this only opens it
  ctx.handle("studio:account:open", () => new Promise<void>((resolve, reject) => {
    execFile("ryoku-shell", ["hub", "open", "ryoku-account"], { timeout: 15_000 }, error =>
      error ? reject(new HubError("Ryoku Account could not be opened.", "error")) : resolve());
  }));

  // R35: Submit never calls `studio submit` (it opens a window): it checks, packs, then prepares
  ctx.handle("studio:account:check", payload => report(studio("check", [id(object(payload).id)])));
  ctx.handle("studio:account:pack", payload => report(studio("pack", [id(object(payload).id)])));

  ctx.handle("studio:account:prepare", payload => {
    const { kind, path } = object(payload);
    if (kind !== "design" && kind !== "hero") throw refuse("Expected design or hero.");
    if (typeof path !== "string" || !path.startsWith("/") || path.includes("\0")) throw refuse("Expected a full path.");
    return account(["submission", "prepare", kind, path]);
  });

  ctx.handle("studio:account:submit", payload => {
    const { nonce, sha } = object(payload);
    if (typeof nonce !== "string" || !/^[\w-]{8,200}$/.test(nonce) || typeof sha !== "string" || !/^[0-9a-f]{64}$/.test(sha)) {
      throw refuse("That draft is not one Go prepared.");
    }
    return account(["submission", "submit", nonce, sha, "rights", "policy", "review"]);
  });

  // after a failed call the local job is read, as CardAccount.run does, so the window shows what
  // is on disk; the failure itself still reaches the window
  ctx.handle("studio:account:job", async payload => {
    const { action, id } = object(payload);
    const name = ACTIONS.find(item => item === action);
    if (!name) throw refuse("That is not a submission action.");
    const args = name === "clear" || name === "local" ? [name] : [name, typeof id === "string" && UUID.test(id) ? id : (() => { throw refuse("That is not a job id."); })()];
    try {
      return await account(["submission", ...args]);
    } catch (error) {
      if (error instanceof HubError && name !== "local") {
        error.data = { ...(error.data && typeof error.data === "object" ? error.data : {}), local: await account(["submission", "local"]).catch(() => null) };
      }
      throw error;
    }
  });
}
