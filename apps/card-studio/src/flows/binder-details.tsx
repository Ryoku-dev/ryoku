// BinderCompare.qml and Binder.qml at 3dd4b8264. Creator credit identifies the chosen display
// name, not the verified badge or pin. Keep the two lines separate in the reader.
import * as Rarity from "@hub/registry/rarity.js";
import { useEffect, useState } from "react";
import { compareFacts, type Received } from "../shared/api/flows.ts";
import type { BadgeView, CardFacts } from "../shared/api/card.ts";
import { tr } from "../shared/i18n.ts";
import { Button } from "../ui/button.tsx";

export const verifiedBadge = (entry: Received) => entry.verified && entry.badgeCheck === "ok" ? entry.badge : null;
export const rarity = (entry: Received) => Rarity.of(entry.hw);

export function verification(entry: Received, print: boolean) {
  if (print) {
    if (!entry.scene) return tr("Still picture · The sticker identifies the card. This copy has no interactive scene. The artwork is unverified.");
    if (entry.scenePin) return tr("Team pin verified for %1.", entry.scenePin.login);
    if (entry.sceneSticker && entry.sceneOriginal) return tr("Original file verified at import. The creator chose this display name.");
    if (entry.sceneSigned) return tr("Signed by the card owner’s device.");
    return entry.sceneSticker ? tr("The device signed the scene settings. The picture is unverified.") : tr("Shared print · The sticker identifies the card. The artwork is unverified.");
  }
  const badge = verifiedBadge(entry);
  if (badge) return tr("Verified %1 · issued by %2 · %3", tr(badge.role), badge.issuer, badge.issued);
  if (entry.badgeCheck === "offline") return tr("The team badge list could not be reached, so no badge is shown. It is checked again the next time you open the binder.");
  if (entry.badgeCheck === "unverified") return tr("The team lists a badge for this card, but this picture is not signed by the card's own device, so no badge is shown.");
  return tr("This card is a picture. It changes only when they send you a new one.");
}

export function Certificate({ badge, close }: { badge: BadgeView; close(): void }) {
  return <section className="flow-selection" aria-label={tr("Certificate")}>
    <h3>{tr("Certificate")}</h3>
    <p>{tr("Verified %1 · issued by %2 · %3", tr(badge.role), badge.issuer, badge.issued)}</p>
    <p>{badge.login}</p>
    <Button variant="outline" size="compact" onClick={close}>{tr("Close certificate")}</Button>
  </section>;
}

export function Compare({ entry }: { entry: Received }) {
  const [facts, setFacts] = useState<CardFacts>();
  const [failed, setFailed] = useState(false);
  useEffect(() => { void compareFacts().then(setFacts, () => setFailed(true)); }, []);
  const mine = facts && { threads: facts.threads, ramGb: facts.ramGb, refresh: facts.refreshRate, width: facts.displayWidth,
    gpuClass: facts.graphicsClass, igpu: facts.builtInBeside, gpu: facts.strongestGpu };
  const their = entry.hw;
  const ownScore = Rarity.of(mine).points, theirScore = rarity(entry).points;
  const power = (machine: typeof mine) => machine && Rarity.power(machine.threads, machine.ramGb, Rarity.discrete(machine.gpuClass, machine.gpu));
  const rows: [string, number | undefined, number | undefined, (n: number) => string][] = [
    [tr("Threads"), mine?.threads, their.threads, n => tr("%1", n)], [tr("Memory"), mine?.ramGb, their.ramGb, n => tr("%1 GB", n)],
    [tr("Refresh rate"), mine?.refresh, their.refresh, n => tr("%1 Hz", n)], [tr("Display width"), mine?.width, their.width, n => tr("%1 px", n)],
    [tr("Graphics class"), mine?.gpuClass, their.gpuClass, n => tr("%1 / 5", n)], [tr("Rarity points"), mine ? ownScore : undefined, theirScore, n => tr("%1", n)],
    [tr("Power"), power(mine), power(their), n => tr("%1", n)],
  ];
  return <section><h3>{tr("Compare")}</h3><table className="flow-compare">
    <thead><tr><th>{tr("Machine")}</th><th>{tr("Yours")}</th><th>{entry.name}</th></tr></thead>
    <tbody>{rows.map(([label, ours, theirs, unit]) => <tr key={label}><th scope="row">{label}</th>
      <td data-win={ours !== undefined && theirs !== undefined && ours > theirs || undefined}>{ours === undefined ? "…" : unit(ours)}</td>
      <td data-win={ours !== undefined && theirs !== undefined && theirs > ours || undefined}>{theirs === undefined ? "…" : unit(theirs)}</td></tr>)}</tbody>
  </table><p>{failed ? tr("Your machine could not be read.") : !facts ? tr("Reading your machine…") : ownScore === theirScore ? tr("Your cards share the same rarity score.")
    : ownScore > theirScore ? tr("Your machine earns the higher rarity score.") : tr("Their machine earns the higher rarity score.")}</p></section>;
}
