// The rules and words of the Submit place apart from the screen, so the unit tests run them:
// PublishPanel.qml's size and budget lines (parity.md G16) and CardSubmissionPanel's gates.
import type { AccountStatus, CheckReport, Draft } from "../../shared/api/account.ts";
import { tr } from "../../shared/i18n.ts";

/** PlaneNames.label */
export function planeName(name: string): string {
  switch (name) {
    case "background": return tr("Background");
    case "art0": return tr("Art 1");
    case "art1": return tr("Art 2");
    case "art2": return tr("Art 3");
    case "art3": return tr("Art 4");
    case "frame": return tr("Frame");
    case "emblem": return tr("Emblem");
  }
  return name;
}

/** Under a megabyte reads in whole kilobytes, so a small plane never shows as 0.0 MB. */
export function sizeText(bytes: number): string {
  const n = Number(bytes || 0);
  if (n < 1048576) return tr("%1 KB", Math.max(n > 0 ? 1 : 0, Math.round(n / 1024)));
  return tr("%1 MB", (n / 1048576).toFixed(1));
}

export const planeLine = (name: string, frames: number) =>
  `${planeName(name)} · ${frames > 1 ? tr("%1 frames", frames) : tr("Still")}`;

/** How much of the decoded-pixel limit the check says a bake would hold. */
export function budget(report: Pick<CheckReport, "pixels" | "pixelLimit" | "heaviest" | "frames">) {
  const fraction = report.pixelLimit > 0 ? report.pixels / report.pixelLimit : 0;
  const moves = !!report.heaviest && (report.frames[report.heaviest] ?? 1) > 1;
  const over = fraction > 1, near = !over && fraction >= 0.85;
  const hint = !report.heaviest ? "" : moves ? tr("%1 uses the most while it moves", planeName(report.heaviest)) : tr("%1 uses the most", planeName(report.heaviest));
  return { fraction, over, near, hint: moves || over || near ? hint : "" };
}

/** CardSubmitTab.cardConsentReady */
export function cardConsentReady(status: AccountStatus): boolean {
  if (status.cardConsentReady !== undefined) return status.cardConsentReady === true;
  return status.consent?.account?.accepted === true && status.consent?.cards?.accepted === true;
}

/** The draft counts only for the account and card it was prepared for. */
export const draftFits = (draft: Draft | null, status: AccountStatus): draft is Draft =>
  !!draft && draft.accountID === status.accountID && draft.cardID === status.cardID;

/** CardSubmissionPanel's draft text, whole: nothing is hidden from the person who signs it. */
export const draftText = (draft: Draft) => tr(
  "Prepared %1 · %2 files\nAccount %3 · card %4\nGate %5\nOriginal ZIP SHA-256 %6\nAccount terms version %7\nCard consent version %8\nExpires ten minutes after preparation.",
  draft.kind, draft.files.length, draft.accountID, draft.cardID, draft.gate, draft.originalSha, draft.termsVersion, draft.attestationVersion);
