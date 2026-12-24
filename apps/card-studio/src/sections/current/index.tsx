// Your card (design.md R33): one place, its tabs, and the card itself beside them. The classic QML
// window's sections come here, so the whole system card is edited in this one window.
// The tabs are files in tabs/, each one a column of the form; badge.tsx is WP10b's.
// Deep links: `picture`, `adjust`, `words`, `layout` and `badge` open that tab, and `current` — the
// rail's own line (parity.md G23) — opens the Card tab every time.
import { useEffect, useMemo, useRef, useState } from "react";
import { ArrowClockwiseIcon, ArrowCounterClockwiseIcon, IdentificationCardIcon } from "@phosphor-icons/react";
import { useRoute, useVisits } from "../../shell/router.ts";
import { useLook } from "../../shell/look.ts";
import { tr } from "../../shared/i18n.ts";
import { Button } from "../../ui/button.tsx";
import { useCard, useFace } from "./card.ts";
import { useBadge } from "./badge/use.ts";
import { previewFace } from "./badge/store.ts";
import { Covered, takeOff } from "./banner.tsx";
import { heroOf } from "./hero.ts";
import { useEdits } from "./edit.ts";
import { Preview } from "./preview.tsx";
import { Provide, type Current } from "./context.ts";
import { tabFor, type Tab } from "./tabs.ts";
import "./current.css";
import type { Section } from "../registry.ts";

const files = import.meta.glob<{ default: Tab }>("./tabs/*.tsx", { eager: true });
export const tabs: Tab[] = Object.values(files).map(file => file.default).sort((a, b) => a.order - b.order);
// the tabs of the classic card: the banner says a design covers them (CardEditor.qml:27)
const COVERED = ["picture", "adjust", "words"];
const ids = tabs.map(tab => tab.id);

function YourCard() {
  const card = useCard();
  const own = useFace(card);
  const badge = useBadge();
  const edits = useEdits();
  const look = useLook();
  const route = useRoute();
  const visits = useVisits();
  const [tab, setTab] = useState(() => tabFor(route, ids) ?? "card");
  // the scene's play state is shared with the Card tab's music button
  const [playing, setPlaying] = useState(true);
  const [run, setRun] = useState(0);
  const [view, setView] = useState<"card" | "home">("card");
  const form = useRef<HTMLDivElement>(null);
  const [narrow, setNarrow] = useState(false);
  // coming back to the place, by the rail or by a link, opens the tab that link names (G23)
  useEffect(() => { setTab(tabFor(route, ids) ?? "card"); }, [route, visits]);
  // a 960 x 540 window leaves the form a narrow column, where the choices shorten
  useEffect(() => {
    const box = form.current;
    if (!box) return;
    const seen = new ResizeObserver(() => setNarrow(box.clientWidth < 400));
    seen.observe(box);
    return () => seen.disconnect();
  }, []);

  const hero = heroOf(card?.profile.hero);
  // only your own picture can be framed and tuned; without one, Adjust's links open Picture
  const usable = hero.kind === "custom" ? tabs : tabs.filter(entry => entry.id !== "adjust");
  const active = usable.find(entry => entry.id === tab) ?? usable.find(entry => tab === "adjust" && entry.id === "picture") ?? tabs[0];
  // a design the Badge tab previews covers the card while that tab is open (Badge.preview)
  const shown = useMemo(() => active.id === "badge" ? previewFace({ previewing: badge.previewing, candidate: badge.candidate }) : null,
    [active.id, badge.previewing, badge.candidate]);
  const face = shown ?? own;
  const editing = active.id === "picture" || active.id === "adjust";
  const worn = !!card?.worn.live || !!card?.badge?.design?.spec?.card || !!card?.badge?.worn;
  const classic = editing && worn;

  const choose = (name: string) => {
    setTab(name);
    setView(name === "layout" ? "home" : "card");
  };

  const place = useMemo<Current>(() => ({
    card, face, hero, view, classic, editing, narrow, tab: active.id, onTab: choose, onView: setView, edits, paused: !playing || !!look?.reduceMotion, run,
  }), [card, face, hero, view, classic, editing, narrow, active.id, edits, playing, look?.reduceMotion, run]);

  return <Provide value={place}>
    <div className="current">
      <nav className="card-tabs" aria-label={tr("Your card")}>
        <div role="tablist" aria-label={tr("Your card")}>
          {usable.map(entry => <button type="button" role="tab" key={entry.id} id={`tab-${entry.id}`}
            aria-selected={entry.id === active.id} data-on={entry.id === active.id || undefined}
            onClick={() => choose(entry.id)}>{entry.title}</button>)}
        </div>
        <span className="card-tab-tools">
          <Button variant="ghost-muted" size="icon-sm" disabled={!edits.canUndo} onClick={() => void edits.undo()}
            aria-label={tr("Undo")} title={tr("Undo")}><ArrowCounterClockwiseIcon /></Button>
          <Button variant="ghost-muted" size="icon-sm" disabled={!edits.canRedo} onClick={() => void edits.redo()}
            aria-label={tr("Redo")} title={tr("Redo")}><ArrowClockwiseIcon /></Button>
        </span>
      </nav>
      <div className="card-body">
        <Preview face={face} card={card} hero={hero} view={view} onView={setView} reduced={!!look?.reduceMotion}
          classic={classic} playing={playing} onPlaying={setPlaying} run={run} onReplay={() => { setRun(run + 1); setPlaying(true); }} onHero={(patch, label) => void edits.setHero(patch, label)} />
        <div className="card-form" ref={form} role="tabpanel" id={`panel-${active.id}`} aria-labelledby={`tab-${active.id}`}>
          {COVERED.includes(active.id) && <Covered card={card} editing={editing} onUnwear={() => takeOff(card)} />}
          <active.Component />
        </div>
      </div>
    </div>
  </Provide>;
}

export default {
  id: "current", aliases: ["picture", "adjust", "words", "layout", "badge"],
  get title() { return tr("Your card"); },
  icon: IdentificationCardIcon, order: 2, Component: YourCard,
} satisfies Section;
