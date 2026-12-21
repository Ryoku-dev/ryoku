// The words and rules of the system card's Share place, apart from the screen so the unit
// tests run them: CardShare.qml's refusals and results (parity.md G13, G29) and the rarity view.
import { StudioError } from "../../shared/bridge.ts";
import { tr } from "../../shared/i18n.ts";
import { Rarity } from "../../shared/studio/index.ts";
import type { CardFacts } from "../../shared/api/card.ts";

export type ShareKind = "png" | "gif" | "sticker" | "card";
export type ShareJob = "copy" | "save";

/** CardShare.refusal: what Go said, as a sentence a person can act on. */
export function refusal(job: ShareJob, error: unknown, pictures: string): string {
  if (error instanceof StudioError) {
    if (error.kind === "timeout") return tr("That took too long, so Card Studio stopped waiting. Try again.");
    if (error.kind === "missing") return tr("The card tool is missing from this Ryoku install. Update Ryoku, then try again.");
    if (error.kind === "input") return error.message;
  }
  const text = (error instanceof Error ? error.message : String(error ?? "")).trim();
  if (/scene upload requires/i.test(text)) return tr("An active team badge or Ember subscription is required to host a playable card.");
  if (/scene limit/i.test(text)) return tr("You have reached the limit of 12 hosted scenes. You can still share a PNG or GIF.");
  if (/scene upload/i.test(text)) return tr("The scene could not be uploaded. Check your connection and try again.");
  if (/no space left/i.test(text)) return tr("The disk is full, so the card could not be saved. Free some space, then press Retry.");
  if (job === "copy" && /wl-copy/i.test(text)) return tr("The card could not be put on the clipboard. Save it instead, or press Retry.");
  if (/too large to send in a chat/i.test(text)) return tr("The GIF is too large to send. Try Share PNG or shorten your music clip.");
  if (/picture exceeds the size limit/i.test(text)) return tr("The card is too large. Shorten the music clip or reduce the artwork size.");
  if (/music|audio/i.test(text)) return tr("The music could not be included. Choose the clip again or remove it in Card Studio.");
  if (/could not be read back|read back as another card/i.test(text)) return tr("The moving card's code did not come out readable, so it was not shared. Press Retry.");
  if (/needs ffmpeg/i.test(text)) return tr("Sharing a moving card needs ffmpeg, which this Ryoku install is missing. Update Ryoku, then try again.");
  if (/permission denied|read-only file system|operation not permitted/i.test(text)) return tr("Card Studio is not allowed to write in %1. Check the folder's permissions, then press Retry.", pictures);
  if (/video changed/i.test(text)) return tr("The video changed. Share the card again.");
  if (/no such file|not a directory/i.test(text)) return tr("%1 is not there. Create it, then press Retry.", pictures);
  return tr("The card could not be made. Press Retry.");
}

/** CardShare.run's result line. `signed` is a Free canvas card: its copy is the original file. */
export function result(kind: ShareKind, job: ShareJob, signed: boolean, shown: string): string {
  const moving = kind === "gif";
  if (job === "save") return tr("Saved to %1", shown);
  if (kind === "card") return tr("Playable file copied. Send it as an attachment. Your friend can choose Open a card in Binder.");
  if (signed && kind !== "sticker") {
    return moving ? tr("GIF file copied. Send it as an attachment to keep the card playable.")
      : tr("PNG file copied. Send it as an attachment to keep the card playable.");
  }
  return moving ? tr("GIF copied. It moves in chat and opens as a still in Binder.") : tr("Picture copied. Send the original without resizing it.");
}

export const explainer = (video: boolean, free: boolean) => video
  ? tr("Send the original PNG as a file. It includes your video, its sound, your profile and machine specs. A screenshot or a compressed preview loses playback.")
  : free
    ? tr("Send the original as an attachment. Both files include your profile, machine specs and any music clip. Binder verifies the signature, keeps your creator credit and lets friends tap to listen.")
    : tr("Both include your profile and machine specs. Friends can paste the picture into Binder to collect your classic card.");

const TIERS: Record<string, () => string> = {
  common: () => tr("Common"), uncommon: () => tr("Uncommon"), rare: () => tr("Rare"), "ultra-rare": () => tr("Ultra Rare"),
  epic: () => tr("Epic"), legendary: () => tr("Legendary"), mythical: () => tr("Mythical"), holographic: () => tr("Holographic"),
  master: () => tr("Master"),
};
export const tierName = (tier: { id: string; name: string }) => TIERS[tier.id]?.() ?? tier.name;
export const partName = (id: string) => ({ cpu: tr("Processor"), ram: tr("Memory"), gpu: tr("Graphics"), display: tr("Display") })[id] ?? id;

/** The rarity of this machine from the card's facts, as geometry.ts reads them for the card. */
export function rarityOf(f: CardFacts) {
  return Rarity.of({
    threads: f.threads, cpu: f.cpu, ramGb: f.ramGb, gpus: [f.gpu, f.gpu2], displays: f.displays, refresh: f.refresh, width: f.width,
  });
}
