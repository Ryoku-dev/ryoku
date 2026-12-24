// The bottom timeline on a wide window: one row per chosen layer (every moving layer when nothing
// is chosen) with its motions over one loop, and the playhead. Pressing a row moves the moment;
// below 1050 px it folds into the top bar's scrubber.
import * as Motion from "@hub/studio/editor/Motion.js";
import type { PointerEvent } from "react";
import { tr } from "../shared/i18n.ts";
import { store, useStore } from "../store/index.ts";
import { TICKS, update, useSession } from "./session.ts";

// the moving part of a row, so playing renders this and not the rows
function Playhead({ loop }: { loop: number }) {
  const seconds = useSession(s => s.playing ? Math.floor(s.seconds * TICKS) / TICKS : s.seconds);
  return <i className="ed-playhead" style={{ insetInlineStart: `${seconds / loop * 100}%` }} />;
}

export function Timeline() {
  const project = useStore(s => s.project);
  const selection = useStore(s => s.selection);
  if (!project) return null;
  const loop = Math.max(1, project.loop);
  const rows = (selection.length ? project.layers.filter(l => selection.includes(l.id)) : project.layers.filter(l => l.motion.length)).slice().reverse();
  const scrub = (event: PointerEvent<HTMLDivElement>) => {
    if (!(event.buttons & 1)) return;
    const box = event.currentTarget.getBoundingClientRect();
    const along = getComputedStyle(event.currentTarget).direction === "rtl" ? box.right - event.clientX : event.clientX - box.left;
    update({ playing: false, seconds: Math.max(0, Math.min(1, along / box.width)) * loop });
  };
  return <section className="ed-timeline" aria-label={tr("Timeline")}>
    {!rows.length ? <p className="ed-note">{tr("Choose a layer, then open Motion on the right. Every motion starts over after %1 s.", loop.toFixed(1))}</p>
      : rows.map(layer => <div key={layer.id} className="ed-timeline-row">
        <button type="button" className="ed-timeline-name" onClick={() => store.select([layer.id])}>{layer.name}</button>
        <div className="ed-timeline-track" onPointerDown={scrub} onPointerMove={scrub}>
          {layer.motion.length ? layer.motion.map(m => <span key={m.preset} className="ed-timeline-chip">
            {tr(Motion.presets.find(p => p.id === m.preset)?.label ?? m.preset)} · {tr("%1 per loop", m.speed)}</span>)
            : <span className="ed-timeline-still">{tr("Still")}</span>}
          <Playhead loop={loop} />
        </div>
      </div>)}
  </section>;
}
