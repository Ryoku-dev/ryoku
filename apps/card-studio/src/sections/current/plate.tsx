// Home.qml's plate, in the shape it has: the figure to one side, the words to the other, and the
// parts the Layout tab switches on. A drawing of the plate, not the shell's own page: the studio
// cannot load Home here, and the classic editor's preview was only ever a guide to it.
import { tr } from "../../shared/i18n.ts";
import type { CardProfile, Hero } from "../../shared/api/card.ts";

const figureOf = (hero: Hero) => hero.kind === "custom" ? "studio://hero/poster.png"
  : hero.kind === "gallery" && hero.source ? `studio://hero/gallery/${hero.source}`
    : "studio://hero/caracalla.png";

export function HomePlate({ card, hero }: { card: CardProfile | null; hero: Hero }) {
  const text = card?.profile.text ?? {};
  const blocks = (card?.profile.blocks ?? {}) as Record<string, unknown>;
  const on = (part: string) => blocks[part] !== false;
  const facts = card?.facts;
  const specs = [facts?.resolution, facts?.wm].filter(Boolean).join(" · ");
  return <div className="home-plate" data-side={card?.profile.heroSide === "left" ? "left" : "right"}>
    <div className="home-figure"><img src={figureOf(hero)} alt="" /></div>
    <div className="home-words">
      {on("epithets") && <span className="home-epithets">{(text.epithets ?? []).join(" · ") || "Ryoku"}</span>}
      <span className="home-name">{text.name || facts?.user || tr("Your name")}</span>
      <span className="home-line">{text.tagline || tr("For the sake of power and beauty.")}</span>
      {on("telemetry") && <span className="home-facts">{tr("Live readings")}</span>}
      {on("specs") && <span className="home-facts">{specs || tr("Display, window manager and uptime")}</span>}
    </div>
  </div>;
}
