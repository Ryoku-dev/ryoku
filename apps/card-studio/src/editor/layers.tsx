// The Layers pane, ported from ryoku/hub/quickshell/studio/panels/LayersPanel.qml at 324f8fda8:
// planes front to back then the emblem, rows front first; Ctrl toggles, Shift takes a run, a
// press takes the whole group; dragging restacks a row or moves it to another plane.
import * as Studio from "@hub/studio/editor/Studio.js";
import * as PlaneNames from "@hub/studio/panels/PlaneNames.js";
import {
  CopyIcon, CubeFocusIcon, EyeIcon, EyeSlashIcon, LockIcon, LockOpenIcon, PathIcon, SelectionPlusIcon, SelectionSlashIcon, StackIcon,
  TextTIcon, TrashIcon, WindIcon,
} from "@phosphor-icons/react";
import { useState, type DragEvent, type KeyboardEvent, type MouseEvent } from "react";
import { tr } from "../shared/i18n.ts";
import type { Layer, PlaneName } from "../shared/project.ts";
import { store, useStore } from "../store/index.ts";
import * as act from "./actions.ts";
import { Choice, IconButton } from "./controls.tsx";
import * as edits from "./edits.ts";
import { SCENES } from "./inspector.tsx";
import { update, useSession } from "./session.ts";

const PLANES: PlaneName[] = [...Studio.planes.filter(p => p !== "emblem").reverse(), "emblem"];

export function Thumb({ layer, project }: { layer: Layer; project: string }) {
  if (layer.kind === "image") return <img className="ed-thumb" alt="" src={`studio://project/${project}/asset/${layer.src}`} />;
  if (layer.kind === "shape" || layer.kind === "icon") return <span className="ed-thumb"><i className="ed-glyph" style={{ maskImage: `url("studio://library/${layer.src}.svg")` }} /></span>;
  const Glyph = layer.kind === "text" ? TextTIcon : layer.kind === "path" ? PathIcon : StackIcon;
  return <span className="ed-thumb"><Glyph aria-hidden="true" /></span>;
}

export function LayersPane() {
  const layers = useStore(s => s.project?.layers ?? []);
  const selection = useStore(s => s.selection);
  const id = useStore(s => s.id) ?? "";
  const face = useStore(s => !!s.project?.face);
  // the world behind the layers is no layer, but it is what a person looks for in this list
  const scene = useStore(s => { const { sticker, scene } = s.project?.card ?? {}; return sticker?.enabled && scene?.preset && scene.preset !== "print" ? SCENES.find(([id]) => id === scene.preset)?.[1] ?? "" : ""; });
  const focus = useSession(s => s.focus);
  const [anchor, setAnchor] = useState("");
  const [renaming, setRenaming] = useState("");
  const [dragId, setDragId] = useState("");
  const [aimed, setAimed] = useState<{ plane: PlaneName; layerId: string; above: boolean } | null>(null);
  const rows = PLANES.map(plane => ({ plane, layers: layers.filter(l => l.plane === plane).reverse() })).filter(r => r.layers.length);
  const order = rows.flatMap(r => r.layers.map(l => l.id));
  const grouped = selection.some(s => !!edits.layerOf(store.project, s)?.group);

  function pick(layer: Layer, event: { shiftKey: boolean; ctrlKey: boolean; metaKey: boolean }) {
    const ctrl = event.ctrlKey || event.metaKey;
    if (event.shiftKey && anchor) {
      const a = order.indexOf(anchor), b = order.indexOf(layer.id);
      const run = order.slice(Math.min(a, b), Math.max(a, b) + 1);
      return store.select(ctrl ? [...selection, ...run.filter(r => !selection.includes(r))] : run);
    }
    setAnchor(layer.id);
    if (ctrl) return store.select(selection.includes(layer.id) ? selection.filter(s => s !== layer.id) : [...selection, layer.id]);
    store.select(layer.group ? layers.filter(l => l.group === layer.group).map(l => l.id) : [layer.id]);
  }
  function step(delta: number, extend: boolean) {
    if (!order.length) return;
    const from = selection.length ? order.indexOf(selection[selection.length - 1]) : -1;
    const next = order[Math.max(0, Math.min(order.length - 1, from < 0 ? 0 : from + delta))];
    if (extend) return pick(edits.layerOf(store.project, next)!, { shiftKey: true, ctrlKey: false, metaKey: false });
    setAnchor(next);
    store.select([next]);
    document.getElementById(`layer-${next}`)?.scrollIntoView({ block: "nearest" });
  }
  function rename(layer: Layer, name: string) {
    setRenaming("");
    const clean = name.trim().slice(0, Studio.LIMITS.name);
    if (clean && clean !== layer.name) act.update([layer.id], { name: clean }, act.keyFor("rename"));
  }
  // above a layer is in front of it, so after it in the bottom-first list
  function drop(dragged: string, to: { plane: PlaneName; layerId: string; above: boolean }) {
    if (to.layerId === dragged) return;
    store.change(act.keyFor("restack"), p => {
      const layer = edits.layerOf(p, dragged);
      if (!layer) return p;
      const rest = p.layers.filter(l => l.id !== dragged);
      let at = rest.length;
      if (to.layerId) at = rest.findIndex(l => l.id === to.layerId) + (to.above ? 1 : 0);
      else {
        const last = rest.map(l => l.plane).lastIndexOf(to.plane);
        if (last >= 0) at = last + 1;
      }
      const moved = layer.plane === to.plane ? layer : edits.patched(p, layer, { plane: to.plane });
      return edits.withLayers(p, [...rest.slice(0, at), moved, ...rest.slice(at)]);
    });
  }
  const aim = (plane: PlaneName, layerId: string) => (event: DragEvent) => {
    if (!dragId) return;
    event.preventDefault();
    const box = (event.currentTarget as HTMLElement).getBoundingClientRect();
    setAimed({ plane, layerId, above: !!layerId && event.clientY < box.top + box.height / 2 });
  };
  function keys(event: KeyboardEvent) {
    if ((event.target as HTMLElement).tagName === "INPUT") return;
    const ctrl = event.ctrlKey || event.metaKey;
    if (event.key === "ArrowUp") step(-1, event.shiftKey);
    else if (event.key === "ArrowDown") step(1, event.shiftKey);
    else if ((event.key === "Delete" || event.key === "Backspace") && selection.length) act.remove();
    else if (event.key === "F2" && selection.length === 1) setRenaming(selection[0]);
    else if (ctrl && event.key.toLowerCase() === "d" && selection.length) act.duplicate();
    else if (ctrl && event.key.toLowerCase() === "g" && event.shiftKey && grouped) act.ungroup();
    else if (ctrl && event.key.toLowerCase() === "g" && selection.length > 1) act.group();
    else if (ctrl && event.key.toLowerCase() === "a") act.chooseAll();
    else return;
    event.preventDefault();
  }

  return <div className="ed-pane-body ed-layers">
    <Choice label={tr("Show on the canvas")} value={focus as PlaneName | ""}
      options={[["", tr("Whole card")], ...PLANES.map(p => [p, PlaneNames.label(p, tr)] as const)]}
      onChange={next => update({ focus: next, zoom: 1, pan: { x: 0, y: 0 } })} />
    {!layers.length && !scene ? <div className="ed-empty"><StackIcon aria-hidden="true" /><strong>{face ? tr("Your own QML draws this card") : tr("Nothing on the card yet")}</strong>
      {!face && <p>{tr("Everything you add shows up here, front first.")}</p>}</div>
      : <div className="ed-layer-list" role="listbox" aria-label={tr("Layers")} aria-multiselectable tabIndex={0} onKeyDown={keys}
        onDragEnd={() => { setDragId(""); setAimed(null); }}
        onDrop={event => { event.preventDefault(); if (dragId && aimed) drop(dragId, aimed); setDragId(""); setAimed(null); }}>
        {rows.map(row => <div key={row.plane} role="group" aria-label={PlaneNames.label(row.plane, tr)}>
          <div className="ed-layer-head" title={PlaneNames.hint(row.plane, tr)} onDragOver={aim(row.plane, "")}
            data-aim={aimed && !aimed.layerId && aimed.plane === row.plane || undefined}>
            <span>{PlaneNames.label(row.plane, tr)}</span><small>{row.layers.length}</small>
          </div>
          {row.layers.map(layer => <div key={layer.id} id={`layer-${layer.id}`} role="option" aria-selected={selection.includes(layer.id)}
            className="ed-layer-row" data-hidden={!layer.visible || undefined} draggable={renaming !== layer.id}
            data-aim={aimed?.layerId === layer.id ? (aimed.above ? "above" : "below") : undefined}
            onDragStart={event => { setDragId(layer.id); event.dataTransfer.effectAllowed = "move"; }}
            onDragOver={aim(row.plane, layer.id)}
            onClick={(event: MouseEvent) => pick(layer, event)} onDoubleClick={() => setRenaming(layer.id)}>
            <Thumb layer={layer} project={id} />
            {renaming === layer.id
              ? <input className="ed-layer-name" data-slot="input-group" aria-label={tr("Layer name")} autoFocus defaultValue={layer.name}
                maxLength={Studio.LIMITS.name} onClick={event => event.stopPropagation()}
                onBlur={event => rename(layer, event.target.value)}
                onKeyDown={event => {
                  if (event.key === "Enter") rename(layer, (event.target as HTMLInputElement).value);
                  if (event.key === "Escape") setRenaming("");
                  event.stopPropagation();
                }} />
              : <span className="ed-layer-name">{layer.name}</span>}
            {layer.motion.length > 0 && <WindIcon className="ed-layer-motion" aria-label={tr("Moves")} />}
            <IconButton icon={layer.visible ? EyeIcon : EyeSlashIcon} label={tr(layer.visible ? "Hide %1" : "Show %1", layer.name)}
              onClick={() => act.update([layer.id], { visible: !layer.visible }, act.keyFor("visible"))} />
            <IconButton icon={layer.locked ? LockIcon : LockOpenIcon} label={tr(layer.locked ? "Unlock %1" : "Lock %1", layer.name)} on={layer.locked}
              onClick={() => act.update([layer.id], { locked: !layer.locked }, act.keyFor("locked"))} />
          </div>)}
        </div>)}
        {scene && <button type="button" className="ed-layer-row ed-layer-scene" onClick={() => { store.select([]); update({ tab: "edit", fold: "scene" }); }}>
          <span className="ed-thumb"><CubeFocusIcon aria-hidden="true" /></span>
          <span className="ed-layer-name">{tr("Scene: %1", tr(scene))}</span><small>{tr("Background")}</small>
        </button>}
      </div>}
    <div className="ed-pane-tools">
      <IconButton icon={SelectionPlusIcon} label={tr("Group the chosen layers")} shortcut="Ctrl G" disabled={selection.length < 2} onClick={() => act.group()} />
      <IconButton icon={SelectionSlashIcon} label={tr("Ungroup")} shortcut="Ctrl Shift G" disabled={!grouped} onClick={() => act.ungroup()} />
      <IconButton icon={CopyIcon} label={tr("Duplicate")} shortcut="Ctrl D" disabled={!selection.length} onClick={() => act.duplicate()} />
      <IconButton icon={TrashIcon} label={tr("Delete")} shortcut="Del" disabled={!selection.length} onClick={() => act.remove()} />
    </div>
  </div>;
}
