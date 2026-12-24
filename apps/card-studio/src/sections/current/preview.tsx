// The live copy of the card beside the forms (CardEditor.qml:282-438 at cs/base 538ac4736): the
// face Home draws, the hint for what the pointer does here, the framing drag and wheel, and the
// play, replay and flip row. Picture and Adjust show the classic figure alone while a design covers
// it (G18), which is what the QML's `wearsLive: false` and `design: null` do.
import { useEffect, useMemo, useRef, useState } from "react";
import { ArrowClockwiseIcon, FlipHorizontalIcon, PauseIcon, PlayIcon } from "@phosphor-icons/react";
import { plays } from "../../editor/edits.ts";
import { CardCanvas } from "../../render/core/canvas.tsx";
import { tr } from "../../shared/i18n.ts";
import type { CardSource } from "../../render/core/types.ts";
import type { CardProfile, Hero } from "../../shared/api/card.ts";
import { Button } from "../../ui/button.tsx";
import type { Face } from "./card.ts";
import { Choice } from "./controls.tsx";
import { hintFor, focal, worldOf, zoomBy } from "./hero.ts";
import { HomePlate } from "./plate.tsx";

// the figure's box inside the card, as a share of it (CardFigure.qml's geometry)
const FIGURE = { width: 564 / 630, height: 394 / 880 };

export function Preview({ face, card, hero, view, onView, onHero, classic, reduced, playing, onPlaying, run, onReplay }: {
  face: Face; card: CardProfile | null; hero: Hero; view: "card" | "home";
  /** The scene's play state lives above, so the music button can follow it. */
  playing: boolean; onPlaying: (playing: boolean) => void; run: number; onReplay: () => void;
  onView: (view: "card" | "home") => void;
  onHero: (patch: Partial<Hero>, label: string) => void;
  classic: boolean; reduced: boolean;
}) {
  const [back, setBack] = useState(false);
  const stage = useRef<HTMLDivElement>(null);
  const drag = useRef<{ x: number; y: number } | null>(null);
  // while a design covers the card, Picture and Adjust draw the classic figure alone (G18)
  const source = useMemo<CardSource>(() => classic ? { kind: "classic" } : face.source, [classic, face.source]);
  const { world, dragon } = worldOf(face.source, classic);
  const moves = !reduced && (source.kind !== "design" || plays(source.project)); // a still design has nothing to play
  // your own picture is framed by hand: the drag moves it and the wheel zooms it, and a playing
  // world takes the pointer first (CardEditor.qml:386-437)
  const framable = hero.kind === "custom" && !classic && !world;

  // React's wheel is passive, so the page would scroll under the zoom: listen by hand
  const wheel = useRef<(event: WheelEvent) => void>(() => undefined);
  wheel.current = event => {
    if (!framable) return;
    event.preventDefault();
    onHero({ zoom: zoomBy(hero.zoom ?? 1, -event.deltaY) }, tr("Card zoom"));
  };
  useEffect(() => {
    const box = stage.current;
    const listen = (event: WheelEvent) => wheel.current(event);
    box?.addEventListener("wheel", listen, { passive: false });
    return () => box?.removeEventListener("wheel", listen);
  }, []);

  const moved = (event: React.PointerEvent) => {
    const start = drag.current, box = stage.current?.getBoundingClientRect();
    if (!start || !box || !framable || (hero.zoom ?? 1) <= 1.001 && !hero.fit) return;
    onHero({
      focalX: focal(hero.focalX ?? 0.5, event.clientX - start.x, box.width * FIGURE.width, hero.zoom ?? 1),
      focalY: focal(hero.focalY ?? 0.5, event.clientY - start.y, box.height * FIGURE.height, hero.zoom ?? 1),
    }, tr("Card framing"));
    drag.current = { x: event.clientX, y: event.clientY };
  };

  return <section className="card-preview" aria-label={tr("Preview")}>
    <Choice name={tr("Preview")} value={view} onChange={value => onView(value as "card" | "home")}
      options={[{ value: "card", label: tr("The card") }, { value: "home", label: tr("Home\u0004page") }]} />
    <div className="card-stage" ref={stage}
      onPointerDown={event => {
        if (!framable) return;
        drag.current = { x: event.clientX, y: event.clientY };
        event.currentTarget.setPointerCapture(event.pointerId);
      }}
      onPointerMove={moved}
      onPointerUp={() => { drag.current = null; }}
      onPointerCancel={() => { drag.current = null; }}>
      {view === "card"
        ? <CardCanvas key={run} className="card-view" source={source} profile={card}
            playing={playing && !reduced} turn={back ? 1 : 0} interactive={!reduced} bleed />
        : <HomePlate card={card} hero={hero} />}
    </div>
    {view === "card" && <>{(world || source.kind === "classic") && <p className="card-hint">{hintFor({ world, dragon, custom: hero.kind === "custom" })}</p>}
    <div className="card-controls">
      {moves && <Button variant="ghost-muted" size="sm" onClick={() => onPlaying(!playing)}
        aria-label={playing ? tr("Pause") : tr("Play")}>
        {playing ? <PauseIcon /> : <PlayIcon />}<span>{playing ? tr("Pause") : tr("Play")}</span>
      </Button>}
      {moves && <Button variant="ghost-muted" size="sm" onClick={() => { onReplay(); setBack(false); }}
        aria-label={tr("Replay")}><ArrowClockwiseIcon weight="bold" /><span>{tr("Replay")}</span></Button>}
      {face.source.kind !== "classic" && <Button variant="ghost-muted" size="sm" onClick={() => setBack(!back)}
        aria-label={back ? tr("Front") : tr("Back")}><FlipHorizontalIcon /><span>{back ? tr("Front") : tr("Back")}</span></Button>}
    </div></>}
  </section>;
}
