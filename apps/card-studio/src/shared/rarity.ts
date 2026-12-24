// How rare a machine makes its card, from the card's facts through the Hub's registry/rarity.js.
import { tr } from "./i18n.ts";
import { Rarity } from "./studio/index.ts";
import type { CardFacts } from "./api/card.ts";

const TIERS: Record<string, () => string> = {
  common: () => tr("Common"), uncommon: () => tr("Uncommon"), rare: () => tr("Rare"), "ultra-rare": () => tr("Ultra Rare"),
  epic: () => tr("Epic"), legendary: () => tr("Legendary"), mythical: () => tr("Mythical"), holographic: () => tr("Holographic"),
  master: () => tr("Master"),
};
export const tierName = (tier: { id: string; name: string }) => TIERS[tier.id]?.() ?? tier.name;
export const partName = (id: string) => ({ cpu: tr("Processor"), ram: tr("Memory"), gpu: tr("Graphics"), display: tr("Display") })[id] ?? id;

/** The rarity of this machine from the card's facts, as geometry.ts reads them for the card. */
export const rarityOf = (f: CardFacts) => Rarity.of({
  threads: f.threads, cpu: f.cpu, ramGb: f.ramGb, gpus: [f.gpu, f.gpu2], displays: f.displays, refresh: f.refresh, width: f.width,
});

/** This machine as a friend's binder reads it from the card's code, so two cards compare alike. */
export const asSent = (f: CardFacts) => ({
  threads: f.threads, ramGb: f.ramGb, refresh: f.refreshRate, width: f.displayWidth, gpuClass: f.graphicsClass, igpu: f.builtInBeside,
  gpu: f.strongestGpu.replace(/NVIDIA |GeForce |AMD |Radeon |Intel | Laptop GPU| Max-Q/gi, "").trim(),
});
