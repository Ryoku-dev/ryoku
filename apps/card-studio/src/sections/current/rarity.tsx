// What makes this machine's card rare: its tier and points in a line, and the count behind a fold.
import { Rarity } from "../../shared/studio/index.ts";
import { tr } from "../../shared/i18n.ts";
import type { CardFacts } from "../../shared/api/card.ts";
import { partName, rarityOf, tierName } from "../../shared/rarity.ts";

export function RarityOfThisPC({ facts }: { facts: CardFacts }) {
  const rarity = rarityOf(facts), name = tierName(rarity.tier);
  return <section className="sb-rarity" aria-label={tr("Rarity")}>
    <h3>{["uncommon", "ultra-rare", "epic"].includes(rarity.tier.id) ? tr("Your machine draws an %1 card", name) : tr("Your machine draws a %1 card", name)}</h3>
    <p className="sb-note">{rarity.next ? tr("%1 points. %2 more for %3.", rarity.points, rarity.toNext, tierName(rarity.next)) : tr("%1 points, the rarest card there is.", rarity.points)}</p>
    <details className="flow-fold"><summary>{tr("How it is counted")}</summary>
      <dl className="sb-parts">
        {rarity.parts.map(part => <div key={part.id}><dt>{partName(part.id)}</dt><dd data-zero={part.points > 0 ? undefined : ""}>+{part.points}</dd></div>)}
      </dl>
      {rarity.displays.count > 1 && <ul className="sb-screens">
        {rarity.displays.screens.slice(0, 6).map((screen, at) => <li key={at}>
          <span>{`${screen.name || tr("Display")} · ${screen.width}×${screen.height} · ${Math.round(screen.refresh)} Hz`}</span>
          <span data-zero={screen.points > 0 ? undefined : ""}>+{screen.points}</span>
        </li>)}
      </ul>}
      <ol className="sb-tiers">
        {Rarity.tiers.map((tier, at) => <li key={tier.id} aria-current={at === rarity.level ? "true" : undefined} data-reached={at <= rarity.level ? "" : undefined}>
          <span aria-hidden>{tier.mark}</span><span>{tierName(tier)}</span><span>{tr("%1 pts", tier.min)}</span>
        </li>)}
      </ol>
    </details>
  </section>;
}
