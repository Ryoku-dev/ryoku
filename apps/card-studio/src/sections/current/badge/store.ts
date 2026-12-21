// The one badge state the Share place and the Badge tab both show, as Badge.qml's singleton is:
// what `badge status` last said, the job running, and the message or error of the last one.
import { StudioError } from "../../../shared/bridge.ts";
import * as api from "../../../shared/api/badge.ts";
import type { BadgeStatus, DesignSpec } from "../../../shared/api/card.ts";
import type { Face } from "../card.ts";
import { tr } from "../../../shared/i18n.ts";

export interface BadgeState {
  status: BadgeStatus | null;
  loaded: boolean;
  /** the badge job in flight: an action name, or "" */
  job: string;
  error: string;
  /** where the error came from, so only its own success clears it */
  errorFrom: string;
  message: string;
  issuedCode: string;
  checked: api.DesignCheck | null;
  /** what the person asked for while an online switch is applied */
  wanted: boolean | null;
  /** Badge.candidate: the last checked or fetched design, which Your card can show; and Badge.previewing */
  candidate: Candidate | null;
  previewing: boolean;
}

export interface Candidate { name: string; spec: DesignSpec; revision: string }

const empty = (): BadgeState => ({
  status: null, loaded: false, job: "", error: "", errorFrom: "", message: "", issuedCode: "", checked: null, wanted: null, candidate: null, previewing: false,
});
let state = empty();
const listeners = new Set<() => void>();
const set = (patch: Partial<BadgeState>) => { state = { ...state, ...patch }; for (const listener of listeners) listener(); };

export const subscribe = (listener: () => void) => (listeners.add(listener), () => { listeners.delete(listener); });
export const snapshot = () => state;
export const reset = () => { state = empty(); reading = false; again = null; };

/** Badge.words: the badge tool's errors as sentences. */
export function words(error: unknown): string {
  const text = (error instanceof Error ? error.message : String(error ?? "")).trim().replace(/^ryoku-hub:\s*/, "");
  if (/timeout|deadline|timed out/i.test(text)) return tr("Ryoku's servers took too long. Try again when you are online.");
  if (/network|connection|no such host|dial tcp|TLS/i.test(text)) return tr("Ryoku's servers could not be reached. Check your connection and try again.");
  if (/keyring|secret-tool|owner key/i.test(text)) return tr("The owner's signing key is not available in the keyring.");
  const refused = /refused the card: (.*)$/i.exec(text);
  if (refused) return tr("Ryoku's card service refused your card: %1", refused[1]);
  return text || tr("The badge tool could not finish. Update Ryoku and try again.");
}

let reading = false;
let again: boolean | null = null;
let revision = 0;

/** Read `badge status`; a plain read answers from what this machine verified, fresh asks the servers. */
export async function refresh(fresh = false): Promise<void> {
  if (reading) {
    again = again === true || fresh;
    return;
  }
  reading = true;
  const mine = revision;
  try {
    const status = await api.status(fresh);
    if (mine === revision) {
      set({ status, ...state.errorFrom === "status" && { error: "", errorFrom: "" } });
    }
  } catch (error) {
    if (mine === revision) set({ error: words(error), errorFrom: "status" });
  } finally {
    reading = false;
    set({ loaded: true });
    if (again !== null) {
      const next = again;
      again = null;
      void refresh(next);
    }
  }
}

/** One job at a time, as Badge.run: its answer carries the status that follows it. */
export async function run<T = unknown>(job: api.BadgeAction, done?: (result: T) => Partial<BadgeState>): Promise<boolean> {
  if (state.job) return false;
  set({ job: job.action, error: "", errorFrom: "", message: "" });
  let ok = true;
  try {
    const answer = await api.run<T>(job);
    revision++;
    set({ status: answer.status, ...done?.(answer.result) });
  } catch (error) {
    ok = false;
    // a failed check still says why: its answer is the report
    const data = error instanceof StudioError ? error.data as { status?: BadgeStatus; ok?: boolean } | undefined : undefined;
    set({
      error: words(error), errorFrom: job.action,
      ...data?.status && { status: data.status },
      ...job.action === "check" && data && "ok" in data && { checked: data as unknown as api.DesignCheck },
    });
  }
  set({ job: "", ...ok && { wanted: null } });
  return ok;
}

export const activate = (code: string) => run({ action: "activate", code: code.trim() }, () => ({ message: tr("Badge activated") }))
  .then(ok => { if (ok) void api.publish(); return ok; });

export function setOnline(on: boolean) {
  set({ wanted: on });
  return run({ action: "online", on }).then(ok => { if (ok && on) void api.publish(); return ok; });
}

export const erase = () => run({ action: "erase" }, () => ({
  message: tr("Your card was deleted. It disappears from your friends' binders the next time their Ryoku checks for updates."),
}));
export const sync = () => run({ action: "sync" });

// each design Go accepts gets its own revision, so a picture of an earlier one is never reused
let loads = 0;
const candidateOf = (spec: DesignSpec): Candidate => ({ name: spec.name, spec, revision: (++loads).toString(16).padStart(12, "0") });

export const check = (folder: string) => {
  set({ checked: null, candidate: null, previewing: false });
  return run<api.DesignCheck>({ action: "check", folder }, result => ({
    checked: result,
    ...result.ok && result.design && { candidate: candidateOf(result.design), previewing: true },
  }));
};
export const setPreview = (on: boolean) => set({ previewing: on && state.candidate !== null });

/** The face Your card draws while the Badge tab previews a design, or null. */
export const previewFace = (shown: Pick<BadgeState, "previewing" | "candidate">): Face | null => shown.previewing && shown.candidate
  ? { source: { kind: "pack", spec: shown.candidate.spec, base: "preview", revision: shown.candidate.revision }, name: shown.candidate.name, worn: "" }
  : null;
export const wear = (folder: string) => run({ action: "wear", folder }, () => ({
  previewing: false,
  message: tr("Applied to your card on this machine. Online sharing is unchanged."),
}));
export const unwear = () => run({ action: "unwear" }, () => ({ message: tr("Your card is back to its classic look.") }));
export const retire = () => run({ action: "retire" }, () => ({
  message: tr("Your approved design is off your card, here and in your friends' binders. Put it back with ryoku-hub design restore."),
}));
export const pack = (folder: string, out: string) => run({ action: "pack", folder, out }, () => ({
  message: tr("Saved to %1. To have friends see it, submit it from Card Studio.", out),
}));
export const issue = (fields: { request: string; login: string; role: string; program?: string }) => {
  set({ issuedCode: "" });
  return run<{ code?: string; published?: boolean }>({ action: "issue", ...fields }, result => ({
    issuedCode: result.code ?? "",
    message: result.published ? tr("Code made and published. Send it to the member.")
      : tr("Code made. Send it to the member; activation will try publishing it again."),
  }));
};
export const revoke = (code: string) => run<{ published?: boolean }>({ action: "revoke", code }, result => ({
  message: result.published ? tr("Badge revoked") : tr("The revocation was not published. Try again when you are online."),
}));
export const fetchPending = (sha: string) => run<api.FetchedDesign>({ action: "fetch", sha }, result => ({
  candidate: candidateOf(result.design), previewing: true,
  message: tr("Preview only. This design has not been approved."),
}));
