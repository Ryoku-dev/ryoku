// Typed calls for the Submit place (electron/ipc/account.mts). Everything here is `ryoku-hub
// account ...`; the app signs nothing and uploads nothing itself, and the three consents are the
// person's, pressed on the exact draft Go prepared.
import { call } from "../bridge.ts";

/** `account status`: the state of this machine's Ryoku Account, as Go answers it. */
export interface AccountStatus {
  state: "unread" | "signed_in" | "signed_out" | "pending" | "unconfigured" | "unavailable" | string;
  server?: string;
  accountID?: string;
  cardID?: string;
  username?: string;
  /** the accepted terms and online-card policy, and whether both are ready for a submission */
  consent?: { account?: { accepted?: boolean }, cards?: { accepted?: boolean } };
  cardConsentReady?: boolean;
  creator?: { active?: boolean };
  /** the approved publication this machine selected, if any */
  selection?: string;
  job?: Submission;
}

/** One file of `account submission prepare`'s draft, shown whole before anything is signed. */
export interface DraftFile { name: string, bytes: number, sha: string }

/** What Go prepared from the exact bytes: what it would send, and the nonce that sends it. */
export interface Draft {
  kind: "design" | "hero";
  files: DraftFile[];
  accountID: string;
  cardID: string;
  gate: string;
  originalSha: string;
  termsVersion: string;
  attestationVersion: string;
  nonce: string;
  preview?: string;
  frames?: number;
}

/** A submission the card service knows about. Queued is not approved. */
export interface Submission {
  id: string;
  state: string;
  accountID?: string;
  cardID?: string;
  originalSha?: string;
  expiresAt?: number;
}

/** `studio check`: what the card service would refuse, before anything is drawn. */
export interface CheckReport {
  canSubmit: boolean;
  problems: { problem: string; fix: string }[];
  notes: string[];
  pixels: number;
  pixelLimit: number;
  frames: Record<string, number>;
  heaviest?: string;
}

/** `studio pack`: the baked pack, its stored size against the limit and each plane's share. */
export interface PackOutcome {
  ok: boolean;
  pack?: string;
  stored?: number;
  limit?: number;
  planes?: Record<string, { bytes: number; frames: number }>;
  heaviest?: string;
  error?: string;
}

export type JobAction = "status" | "upload" | "cancel" | "select" | "clear" | "local";

export const status = () => call<AccountStatus>("studio:account:status");
export const check = (id: string) => call<CheckReport>("studio:account:check", { id });
export const pack = (id: string) => call<PackOutcome>("studio:account:pack", { id });
export const open = () => call<void>("studio:account:open");
export const prepare = (kind: Draft["kind"], path: string) => call<Draft>("studio:account:prepare", { kind, path });
export const submit = (draft: Draft) =>
  call<Submission>("studio:account:submit", { nonce: draft.nonce, sha: draft.originalSha });
export const job = (action: JobAction, id?: string) => call<Submission | null>("studio:account:job", { action, id });
