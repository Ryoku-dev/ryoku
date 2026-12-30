// The inspector, ported from ryoku/hub/quickshell/studio/panels at 324f8fda8: PropertiesPanel.qml
// with QuickActions, WordsControls, PixelControls, MotionEditor, PuppetControls, EffectControls and
// PlaceControls for what is chosen; CardSettingsPanel.qml with SceneControls, StickerControls,
// CardColours, CardEffects, CardWords, CardDepth and CardOwnQml when nothing is.
import { Menu } from "@base-ui/react/menu";
import * as Arrange from "@hub/studio/editor/Arrange.js";
import * as Lettering from "@hub/studio/editor/Lettering.js";
import * as Morph from "@hub/studio/editor/Morph.js";
import * as Motion from "@hub/studio/editor/Motion.js";
import * as Studio from "@hub/studio/editor/Studio.js";
import * as Palettes from "@hub/studio/panels/Palettes.js";
import * as PlaneNames from "@hub/studio/panels/PlaneNames.js";
import {
  AlignBottomIcon, AlignCenterHorizontalIcon, AlignCenterVerticalIcon, AlignLeftIcon, AlignRightIcon, AlignTopIcon, ArrowCounterClockwiseIcon,
  ArrowsInLineHorizontalIcon, ArrowsInLineVerticalIcon, CopyIcon, FlipHorizontalIcon, LockIcon, LockOpenIcon, PauseIcon, PlayIcon, SelectionPlusIcon,
  SelectionSlashIcon, StackMinusIcon, StackPlusIcon, TextAlignCenterIcon, TextAlignLeftIcon, TextAlignRightIcon, TextItalicIcon, TrashIcon, XCircleIcon,
} from "@phosphor-icons/react";
import { useEffect, useState } from "react";
import * as core from "../shared/api/core.ts";
import { typeface } from "../render/core/raster.ts";
import { tr } from "../shared/i18n.ts";
import type { Card, Effect, Layer, Project, Sticker } from "../shared/project.ts";
import { useLook } from "../shell/look.ts";
import { toast } from "../shell/toasts.tsx";
import { store, useStore } from "../store/index.ts";
import { Button } from "../ui/button";
import * as act from "./actions.ts";
import * as api from "./api.ts";
import { lastStage } from "./canvas.tsx";
import { Choice, Colour, Field, Fold, IconButton, NumberField, Slider, Switch, type Swatch } from "./controls.tsx";
import { DepthAssist } from "./depth.tsx";
import * as edits from "./edits.ts";
import * as geo from "./geometry.ts";
import { session, update, useSession } from "./session.ts";

const fail = (error: unknown) => toast(error instanceof Error ? error.message : String(error), { error: true });
const same = <T,>(layers: Layer[], read: (l: Layer) => T): T | undefined =>
  layers.length && layers.every(l => JSON.stringify(read(l)) === JSON.stringify(read(layers[0]))) ? read(layers[0]) : undefined;
const pct = (v: number) => tr("%1%", Math.round(v * 100));
const tidy = (v: number, places: number) => Math.round(v * 10 ** places) / 10 ** places;

// ---- what is chosen

function useChosen(): { project: Project; layers: Layer[]; ids: string[] } | null {
  const project = useStore(s => s.project);
  const selection = useStore(s => s.selection);
  if (!project) return null;
  const layers = selection.map(id => edits.layerOf(project, id)).filter((l): l is Layer => !!l);
  return { project, layers, ids: layers.map(l => l.id) };
}
// a slider's moves coalesce by key; anything else is its own step
// parts (fill, shadow, adjust, outline) patch field by field, so a patch is looser than a Layer
type Patch = Record<string, unknown>;
const set = (ids: string[], patch: Patch, slide?: string) => act.update(ids, patch as edits.Spec, slide ? `${slide}:${ids.join(",")}` : act.keyFor("set"));
const setEach = (ids: string[], patchOf: (l: Layer) => Patch, slide?: string) =>
  store.change(slide ? `${slide}:${ids.join(",")}` : act.keyFor("each"), p => ({ ...p, layers: p.layers.map(l => ids.includes(l.id) ? edits.patched(p, l, patchOf(l) as edits.Spec) : l) }));

// one layer lines up with its plane, several with each other (Canvas.qml alignSelected)
function lineUp(how: "left" | "centre" | "right" | "top" | "middle" | "bottom" | "across" | "down") {
  const s = lastStage();
  if (!s) return;
  const live = { ...s, project: store.project! };
  const layers = act.selected().filter(l => !l.locked && geo.cornersOf(live, l.id));
  if (!layers.length) return;
  const rects = layers.map(l => Arrange.ofPoints(geo.cornersOf(live, l.id)!));
  const moves = how === "across" || how === "down" ? Arrange.spread(rects, how)
    : Arrange.align(rects, how, layers.length === 1 ? Arrange.ofPoints([geo.planeToView(live, layers[0].plane, 0, 0), geo.planeToView(live, layers[0].plane, Studio.planeSize(layers[0].plane)!.width, Studio.planeSize(layers[0].plane)!.height)]) : Arrange.bounds(rects));
  const shift = new Map(layers.map((l, i) => [l.id, moves[i]]));
  store.change(act.keyFor("arrange"), p => ({
    ...p, layers: p.layers.map(l => {
      const m = shift.get(l.id);
      if (!m) return l;
      const size = Studio.planeSize(l.plane)!, scale = geo.planeScale(live, l.plane);
      return { ...l, x: l.x + m.dx / scale / size.width, y: l.y + m.dy / scale / size.height };
    }),
  }));
}

const LOOKS = [
  { title: () => tr("Breathe"), tracks: [["pulse", .28, 1, 0], ["bob", .12, 1, .08]] },
  { title: () => tr("Glide"), tracks: [["drift", .72, 1, 0], ["float", .4, 2, .2]] },
  { title: () => tr("Breeze"), tracks: [["puppet", .55, 2, 0], ["wobble", .22, 1, .08]] },
  { title: () => tr("Firefly"), stagger: true, tracks: [["orbit", .7, 1, 0], ["shimmer", .96, 2, 0], ["pulse", .42, 2, .25]] },
] as const;
// a look's tracks on every chosen layer, keeping each path's own morph; null clears motion. The
// last one stays marked, with Undo quick motion, while the design is as it left it
let motionEdit: { project: Project; selection: string; look: string } | null = null;
function quickMotion(ids: string[], look: typeof LOOKS[number] | null, reduced: boolean) {
  const before = store.project;
  store.change(act.keyFor("motion"), p => {
    let changed = false;
    const layers = p.layers.map(l => {
      const at = ids.indexOf(l.id);
      if (at < 0) return l;
      const offset = look && "stagger" in look ? at / ids.length : 0;
      const motion = look ? [...l.motion.filter(m => m.preset === "morph"), ...look.tracks.map(([preset, amount, speed, phase]) => ({ preset, amount, speed, phase: (phase + offset) % 1 }))] : [];
      const next = edits.patched(p, l, { motion });
      if (JSON.stringify(next.motion) === JSON.stringify(l.motion)) return l;
      changed = true;
      return next;
    });
    return changed ? { ...p, layers } : p;
  });
  if (store.project !== before) motionEdit = { project: store.project!, selection: ids.join(","), look: look?.title() ?? "" };
  if (look) update(reduced ? { back: false } : { back: false, playing: true });
}

// the card's three letterings, or any font on this computer. A design set in a font that is not
// here keeps its name in the list. A picked font travels as a picture on what friends get
let installed: Promise<string[]> | undefined;
function FontChoice({ layers }: { layers: Layer[] }) {
  const [families, setFamilies] = useState<string[]>([]);
  useEffect(() => { void (installed ??= core.fonts().then(all => all.filter(Studio.fontName), () => [])).then(setFamilies); }, []);
  const roles = [["display", tr("Display")], ["text", tr("Text")], ["mono", tr("Mono")]] as const;
  const value = same(layers, l => l.family ? `=${l.family}` : l.font as string) ?? "";
  const names = value.startsWith("=") && !families.includes(value.slice(1)) ? [value.slice(1), ...families] : families;
  return <Choice label={tr("Font")} value={value}
    options={[...value ? [] : [["", tr("Mixed")] as const], ...roles, ...names.map(name => [`=${name}`, name] as const)]}
    onChange={next => { if (next) set(layers.map(l => l.id), next.startsWith("=") ? { family: next.slice(1) } : { font: next, family: "" }); }} />;
}

// Text on a path, or a drawing's SVG morph (MorphControls.qml): a ready shape, or another drawing's
// outline copied by value, so changing that drawing later never breaks this one
function MorphControls({ project, layer }: { project: Project; layer: Layer }) {
  const lettering = layer.kind === "text";
  const motion = layer.motion ?? [];
  const target = (lettering ? layer.textPath : layer.pathTo) || "";
  const on = lettering ? !!target : motion.some(m => m.preset === "morph");
  const full = !lettering && !on && motion.length >= Studio.LIMITS.motions;
  const single = lettering || Morph.single(layer.path || "");
  const closed = Morph.closed(layer.path || "");
  const shapes = lettering ? edits.LETTERING : closed ? edits.CLOSED : edits.OPEN;
  const drawings = project.layers.filter(l => l.kind === "path" && l.id !== layer.id && Morph.single(l.path || "") && (lettering || Morph.closed(l.path || "") === closed));
  const choose = (path: string) => set([layer.id], lettering ? { textPath: path } : { pathTo: path });
  return <>
    <Switch label={lettering ? tr("Text on a path") : tr("SVG morph")} checked={on} disabled={full || !single}
      onChange={next => lettering ? choose(next ? shapes[0].path : "") : set([layer.id], edits.morphPatch(layer, next, shapes))} />
    {on && <div className="ed-chips">
      {shapes.map(shape => <button key={shape.path} type="button" className="ed-chip" aria-pressed={target === shape.path} onClick={() => choose(shape.path)}>{shape.label()}</button>)}
      {drawings.length > 0 && <Menu.Root>
        <Menu.Trigger render={<Button size="compact" variant="outline" />}>{tr("Copy another drawing")}</Menu.Trigger>
        <Menu.Portal>
          <Menu.Positioner sideOffset={4} className="ed-pop-positioner">
            <Menu.Popup className="ed-menu">
              {drawings.map(d => <Menu.Item key={d.id} className="ed-menu-item" onClick={() => choose(d.path!)}>{d.name}</Menu.Item>)}
            </Menu.Popup>
          </Menu.Positioner>
        </Menu.Portal>
      </Menu.Root>}
    </div>}
    {(on || full || !single) && <p className="ed-note">{lettering ? tr("Resize the text box to change the curve. Draw a path to use your own.")
      : !single ? tr("Draw one continuous path to morph it.") : full ? tr("Turn off a motion to make room for a morph.")
      : tr("Press Space to watch. Set the speed and amount under Motion.")}</p>}
  </>;
}

// Pixel perfect, and for one picture the whole multiples of its pixels that fit the plane it bakes
// on (PixelControls.qml)
function PixelControls({ project, layers }: { project: Project; layers: Layer[] }) {
  const on = layers.every(l => l.pixelPerfect);
  const first = layers[0];
  const asset = project.assets?.[first.src] ?? null;
  const size = Studio.bakedSize(first.plane, Studio.planeAnimated(project, first.plane));
  const fits = layers.length === 1 && asset ? [1, 2, 4, 8, 16].map(n => [n, Studio.pixelFit(first, asset, size, n)] as const).filter(([, box]) => box) : [];
  return <>
    <Switch label={tr("Pixel perfect")} checked={on} onChange={next => set(layers.map(l => l.id), { pixelPerfect: next })} />
    {on && layers.length === 1 && asset && size && <p className="ed-note">{tr("%1 × %2 source pixels. Snap to a whole multiple on the exported plane.", asset.width, asset.height)}</p>}
    {on && fits.length > 0 && <div className="ed-chips">
      {fits.map(([n, box]) => <button key={n} type="button" className="ed-chip" aria-pressed={first.w === box!.w && first.h === box!.h}
        onClick={() => set([first.id], { ...box! })}>{tr("%1×", n)}</button>)}
    </div>}
  </>;
}

const MASKS = ["circle", "square", "hexagon", "diamond", "shield", "star-5", "octagon", "triangle", "flame", "splatter-1", "splatter-2", "crescent", "banner", "burst-12", "cut-rect", "ellipse"].map(id => `shape/${id}`);

// the weight the words are drawn in: a layer without one wears its font's own, which may stand between two choices
const WEIGHTS = [300, 400, 700, 900];

function LayerControls() {
  const chosen = useChosen();
  const playing = useSession(s => s.playing);
  const canUndo = useStore(s => s.canUndo);
  const look = useLook(), reduced = !!look?.reduceMotion;
  const [keep, setKeep] = useState(true);
  if (!chosen || !chosen.layers.length) return null;
  const { project, layers, ids } = chosen;
  const weightOf = (l: Layer) => { const drawn = typeface(l, look?.design ?? "lithic").weight; return WEIGHTS.reduce((best, w) => Math.abs(w - drawn) < Math.abs(best - drawn) ? w : best); };
  const first = layers[0], one = layers.length === 1, locked = layers.some(l => l.locked);
  const all = (...kinds: string[]) => layers.every(l => kinds.includes(l.kind));
  const pictures = all("image"), colour = same(layers, l => l.color);
  const grouped = layers.some(l => l.group);
  const palette = project.card.palette;
  const fill = first.fill ?? null;
  const shadow = first.shadow ?? null, glow = !!shadow && shadow.x === 0 && shadow.y === 0;
  const motion = first.motion ?? [];
  const differs = same(layers, l => l.motion) === undefined;
  const others = project.layers.filter(l => l.plane === first.plane && !ids.includes(l.id));
  const swatches: Swatch[] = [{ label: tr("Words"), color: palette.ink }, { label: tr("Accent"), color: palette.accent }, { label: tr("Plate"), color: palette.plate }, { label: tr("Border"), color: palette.rim }];
  const lastLook = motionEdit && motionEdit.project === project && motionEdit.selection === ids.join(",") ? motionEdit.look : null;
  const resize = (side: "w" | "h", v: number, key: string) => setEach(ids, l => {
    const other = side === "w" ? "h" : "w", tidy = (n: number) => Math.round(Studio.clamp(n, Studio.LIMITS.sizeMin, Studio.LIMITS.sizeMax) * 1e4) / 1e4;
    return keep ? { [side]: tidy(v), [other]: tidy(l[other] * v / l[side]) } : { [side]: tidy(v) };
  }, key || undefined);

  return <div className="ed-inspector">
    <header className="ed-inspector-head">
      <h2>{one ? first.name : tr("%1 layers", layers.length)}</h2>
      <IconButton icon={locked ? LockIcon : LockOpenIcon} label={locked ? tr("Unlock") : tr("Lock in place")} on={locked} onClick={() => set(ids, { locked: !locked })} />
    </header>
    {locked ? <p className="ed-note">{tr("Locked: it stays as it is until you unlock it.")}</p> : <>
      <div className="ed-actions" role="toolbar" aria-label={tr("Quick actions")}>
        <IconButton icon={AlignLeftIcon} label={tr("Line up on the left")} onClick={() => lineUp("left")} />
        <IconButton icon={AlignCenterHorizontalIcon} label={tr("Centre left to right")} onClick={() => lineUp("centre")} />
        <IconButton icon={AlignRightIcon} label={tr("Line up on the right")} onClick={() => lineUp("right")} />
        <IconButton icon={AlignTopIcon} label={tr("Line up at the top")} onClick={() => lineUp("top")} />
        <IconButton icon={AlignCenterVerticalIcon} label={tr("Centre top to bottom")} onClick={() => lineUp("middle")} />
        <IconButton icon={AlignBottomIcon} label={tr("Line up at the bottom")} onClick={() => lineUp("bottom")} />
        {layers.length > 2 && <>
          <IconButton icon={ArrowsInLineHorizontalIcon} label={tr("Same gaps across")} onClick={() => lineUp("across")} />
          <IconButton icon={ArrowsInLineVerticalIcon} label={tr("Same gaps down")} onClick={() => lineUp("down")} />
        </>}
        <IconButton icon={StackPlusIcon} label={tr("Bring to the front")} onClick={() => act.order("front")} />
        <IconButton icon={StackMinusIcon} label={tr("Send to the back")} onClick={() => act.order("back")} />
        <IconButton icon={FlipHorizontalIcon} label={tr("Flip left to right")} onClick={() => setEach(ids, l => ({ flipX: !l.flipX }))} />
        {grouped ? <IconButton icon={SelectionSlashIcon} label={tr("Ungroup")} onClick={() => act.ungroup()} />
          : layers.length > 1 && <IconButton icon={SelectionPlusIcon} label={tr("Group")} onClick={() => act.group()} />}
        <IconButton icon={CopyIcon} label={tr("Duplicate")} onClick={() => act.duplicate()} />
        <IconButton icon={TrashIcon} label={tr("Delete")} onClick={() => act.remove()} />
      </div>
      <div className="ed-looks">
        <span>{tr("Quick motion")}</span>
        <IconButton icon={playing ? PauseIcon : PlayIcon} label={playing ? tr("Pause motion") : tr("Preview motion")} onClick={() => update({ playing: !playing })} />
        <IconButton icon={ArrowCounterClockwiseIcon} label={tr("Undo quick motion")} disabled={lastLook === null || !canUndo} onClick={() => store.undo()} />
        <IconButton icon={XCircleIcon} label={tr("Clear motion")} disabled={!layers.some(l => l.motion.length)} onClick={() => quickMotion(ids, null, reduced)} />
        <div className="ed-look-grid">
          {LOOKS.map(look => <Button key={look.title()} size="compact" variant="outline" aria-pressed={lastLook === look.title()}
            onClick={() => quickMotion(ids, look, reduced)}>{look.title()}</Button>)}
        </div>
      </div>

      {all("text") && <>
        <label className="ed-field"><span>{tr("Words")}</span>
          <textarea data-slot="textarea-control" value={same(layers, l => l.text) ?? ""} maxLength={Studio.LIMITS.text} rows={2}
            placeholder={tr("Mixed")} onChange={event => set(ids, { text: event.target.value }, "text")} /></label>
        <p className="ed-note">{tr("Double-click the words on the card to edit them there, with more lines")}</p>
        <FontChoice layers={layers} />
        <Slider label={tr("Size")} value={first.h * 100} min={2} max={100} step={0.5} shown={tr("%1%", Math.round(first.h * 100))}
          onChange={v => setEach(ids, l => { const by = v / 100 / first.h; return { w: tidy(Studio.clamp(l.w * by, Studio.LIMITS.sizeMin, Studio.LIMITS.sizeMax), 4), h: tidy(Studio.clamp(l.h * by, Studio.LIMITS.sizeMin, Studio.LIMITS.sizeMax), 4) }; }, "size")} />
        <Choice label={tr("Weight")} value={String(same(layers, weightOf) ?? "")}
          options={[["300", tr("Light")], ["400", tr("Regular")], ["700", tr("Bold")], ["900", tr("Black")]]} onChange={w => set(ids, { weight: Number(w) })} />
        <div className="ed-actions">
          <IconButton icon={TextAlignLeftIcon} label={tr("Set left")} on={same(layers, l => l.align) === "left"} onClick={() => set(ids, { align: "left" })} />
          <IconButton icon={TextAlignCenterIcon} label={tr("Set centred")} on={(same(layers, l => l.align) ?? "center") === "center"} onClick={() => set(ids, { align: "center" })} />
          <IconButton icon={TextAlignRightIcon} label={tr("Set right")} on={same(layers, l => l.align) === "right"} onClick={() => set(ids, { align: "right" })} />
          <IconButton icon={TextItalicIcon} label={tr("Italic")} on={!!first.italic} onClick={() => set(ids, { italic: !first.italic })} />
        </div>
        <Slider label={tr("Space between letters")} value={first.spacing ?? 0} min={Studio.LIMITS.spacingMin} max={Studio.LIMITS.spacingMax} step={0.5}
          onChange={v => set(ids, { spacing: v }, "spacing")} />
      </>}
      {pictures && layers.every(l => !/\.svg$/.test(l.src)) && <PixelControls project={project} layers={layers} />}
      {one && pictures && /\.png$/.test(first.src) && <Fold title={tr("Depth from picture")}><DepthAssist picture={first} /></Fold>}

      {pictures && <Switch label={tr("Its own colours")} checked={colour === ""} onChange={on => set(ids, { color: on ? "" : palette.ink, fill: null })} />}
      {!all("qml") && !(pictures && colour === "") && <>
        <Colour label={tr("Colour")} value={colour} swatches={swatches} onChange={hex => set(ids, { color: hex }, "colour")} />
        <Switch label={tr("Run into a second colour")} checked={!!fill} onChange={on => set(ids, { fill: on ? {} : null })} />
        {fill && <>
          <Colour label={tr("Second colour")} value={fill.color} swatches={swatches} onChange={hex => set(ids, { fill: { color: hex } }, "fill")} />
          <Choice label={tr("How it runs")} value={fill.kind === "radial" ? "radial" : "linear"} options={[["linear", tr("Across")], ["radial", tr("Outward")]]}
            onChange={kind => set(ids, { fill: { kind } })} />
          {fill.kind !== "radial" && <Slider label={tr("Direction")} value={(fill.angle + 360) % 360} min={0} max={360} step={1} shown={`${Math.round(fill.angle)}°`}
            onChange={angle => set(ids, { fill: { angle } }, "angle")} />}
        </>}
      </>}
      {one && all("path", "text") && <MorphControls project={project} layer={first} />}
      {all("path") && <Slider label={tr("Line width")} value={first.stroke ?? 0} min={0} max={80} step={1} shown={first.stroke ? String(Math.round(first.stroke)) : tr("Filled")}
        onChange={v => set(ids, { stroke: v }, "stroke")} />}
      <Slider label={tr("Opacity")} value={first.opacity} min={0} max={1} shown={same(layers, l => l.opacity) === undefined ? tr("Mixed") : pct(first.opacity)}
        onChange={v => set(ids, { opacity: v }, "opacity")} />

      <Fold title={motion.length ? `${tr("Motion")} · ${motion.length}` : tr("Motion")}>
        <p className="ed-note">{differs ? tr("These layers move differently. A change here gives them all these motions.")
          : motion.length >= Studio.LIMITS.motions ? tr("Three at most. Turn one off to try another.") : tr("Pick one or mix up to three. Press Space to watch it.")}</p>
        <div className="ed-chips">
          {Motion.presets.filter(m => m.axis !== "path").map(m => {
            const on = motion.some(x => x.preset === m.id);
            return <button key={m.id} type="button" className="ed-chip" aria-pressed={on} disabled={!on && motion.length >= Studio.LIMITS.motions}
              onClick={() => set(ids, { motion: on ? motion.filter(x => x.preset !== m.id) : [...motion, { preset: m.id, amount: 1, speed: 1, phase: 0 }] })}>{tr(m.label)}</button>;
          })}
        </div>
        {motion.map((m, i) => {
          const change = (patch: Partial<typeof m>, key: string) => set(ids, { motion: motion.map((x, j) => j === i ? { ...x, ...patch } : x) }, `${key}${i}`);
          const label = tr(Motion.presets.find(p => p.id === m.preset)?.label ?? m.preset);
          return <div key={m.preset} className="ed-track" role="group" aria-label={label}>
            <strong>{label}</strong>
            <Slider label={tr("Amount")} value={m.amount} min={0} max={m.preset === "morph" ? 1 : Studio.LIMITS.amountMax} onChange={v => change({ amount: v }, "amount")} />
            <Slider label={tr("Speed")} value={m.speed} min={Studio.LIMITS.speedMin} max={Studio.LIMITS.speedMax} step={1} shown={tr("%1 per loop", m.speed)} onChange={v => change({ speed: v }, "speed")} />
            <Slider label={tr("Start later")} value={m.phase} min={0} max={1} onChange={v => change({ phase: v }, "phase")} />
          </div>;
        })}
        {one && motion.some(m => m.preset === "puppet") && <>
          <Choice label={tr("Attach to a layer")} value={first.parentPart ?? ""}
            options={[["", tr("Detach")], ...others.map(o => [o.id, tr("Follow %1", o.name)] as const)]} onChange={parentPart => set(ids, { parentPart })} />
          <p className="ed-note">{tr("A part follows its parent’s turns and movement. Set its own pivot where the two pieces meet.")}</p>
          <Slider label={tr("Horizontal pivot")} value={first.pivotX ?? 0.5} min={0} max={1} onChange={v => set(ids, { pivotX: v }, "pivotX")} />
          <Slider label={tr("Vertical pivot")} value={first.pivotY ?? 0.5} min={0} max={1} onChange={v => set(ids, { pivotY: v }, "pivotY")} />
        </>}
      </Fold>

      <Fold title={tr("Shadow, outline and effects")}>
        <Switch label={tr("Shadow")} checked={!!shadow && !glow} onChange={on => set(ids, { shadow: on ? Studio.PARTS.shadow : null })} />
        {shadow && !glow && <Slider label={tr("Distance")} value={shadow.y} min={0} max={0.3} onChange={v => set(ids, { shadow: { y: Math.max(0.005, v) } }, "shadowY")} />}
        <Switch label={tr("Glow")} checked={glow} onChange={on => set(ids, { shadow: on ? { color: "accent", x: 0, y: 0, blur: 1, strength: 1 } : null })} />
        {shadow && <>
          <Slider label={tr("Softness")} value={shadow.blur} min={0} max={1} onChange={v => set(ids, { shadow: { blur: v } }, "blur")} />
          <Slider label={tr("Strength")} value={shadow.strength} min={0} max={1} onChange={v => set(ids, { shadow: { strength: v } }, "strength")} />
          <Colour label={tr("Colour")} value={shadow.color} swatches={swatches} onChange={hex => set(ids, { shadow: { color: hex } }, "shadowColour")} />
        </>}
        <Switch label={tr("Outline")} checked={first.outline.width > 0} onChange={on => set(ids, { outline: { width: on ? 0.03 : 0 } })} />
        {first.outline.width > 0 && <>
          <Slider label={tr("Width")} value={first.outline.width} min={0.002} max={Studio.LIMITS.outline} step={0.001} onChange={v => set(ids, { outline: { width: v } }, "outline")} />
          <Colour label={tr("Colour")} value={first.outline.color} swatches={swatches} onChange={hex => set(ids, { outline: { color: hex } }, "outlineColour")} />
        </>}
        <Switch label={tr("Cut to a shape")} checked={!!first.mask} onChange={on => set(ids, { mask: on ? "shape/circle" : "" })} />
        {first.mask && <div className="ed-chips">
          {MASKS.map(m => <button key={m} type="button" className="ed-chip ed-chip-shape" aria-pressed={first.mask === m} aria-label={m.slice(6)}
            onClick={() => set(ids, { mask: m })}><i className="ed-glyph" style={{ maskImage: `url("studio://library/${m}.svg")` }} /></button>)}
        </div>}
        <Switch label={tr("Light and blur")} checked={!!first.adjust} onChange={on => set(ids, { adjust: on ? Studio.PARTS.adjust : null })} />
        {first.adjust && (["brightness", "contrast", "saturation", "blur"] as const).map(k =>
          <Slider key={k} label={{ brightness: tr("Brightness"), contrast: tr("Contrast"), saturation: tr("Saturation"), blur: tr("Blur") }[k]}
            value={first.adjust![k]} min={k === "blur" ? 0 : -1} max={1} onChange={v => set(ids, { adjust: { [k]: v } }, k)} />)}
      </Fold>

      <Fold title={tr("Size and place")}>
        {pictures && <div className="ed-chips">
          {[tr("Fill"), tr("Fit")].map((label, i) => <Button key={label} size="compact" variant="outline"
            onClick={() => setEach(ids, l => Studio.framePicture(l.plane, project.assets?.[l.src] ?? null, i === 0))}>{label}</Button>)}
        </div>}
        <p className="ed-note">{tr("In percent of the plane the layer is on")}</p>
        <div className="ed-place">
          <NumberField label={tr("Left to right")} value={same(layers, l => l.x)} factor={100} from={-1} to={2} onCommit={(v, k) => set(ids, { x: tidy(v, 4) }, k || undefined)} />
          <NumberField label={tr("Top to bottom")} value={same(layers, l => l.y)} factor={100} from={-1} to={2} onCommit={(v, k) => set(ids, { y: tidy(v, 4) }, k || undefined)} />
          <NumberField label={tr("Width")} value={same(layers, l => l.w)} factor={100} from={Studio.LIMITS.sizeMin} to={Studio.LIMITS.sizeMax} onCommit={(v, k) => resize("w", v, k)} />
          <NumberField label={tr("Height")} value={same(layers, l => l.h)} factor={100} from={Studio.LIMITS.sizeMin} to={Studio.LIMITS.sizeMax} onCommit={(v, k) => resize("h", v, k)} />
          <NumberField label={tr("Turn")} value={same(layers, l => l.rotation)} unit="°" onCommit={(v, k) => set(ids, { rotation: tidy(((v + 180) % 360 + 360) % 360 - 180, 2) }, k || undefined)} />
          <NumberField label={tr("Slant")} value={same(layers, l => l.skewX)} unit="°" from={-Studio.LIMITS.skew} to={Studio.LIMITS.skew} onCommit={(v, k) => set(ids, { skewX: tidy(v, 1) }, k || undefined)} />
        </div>
        <Switch label={tr("Keep the proportions")} checked={keep} onChange={setKeep} />
        <Switch label={tr("Flip upside down")} checked={first.flipY} onChange={on => set(ids, { flipY: on })} />
        <Switch label={tr("Mirrored copy on the other side")} checked={first.mirror} onChange={on => set(ids, { mirror: on })} />
        <Choice label={tr("Plane of the card")} value={first.plane} options={Studio.planes.map(p => [p, PlaneNames.label(p, tr)] as const)}
          onChange={plane => set(ids, { plane })} />
      </Fold>
    </>}
  </div>;
}

// ---- the card

export const SCENES = [["", "Off"], ["print", "2D art"], ["pond", "Koi pond"], ["city", "City"], ["garden", "Pixel Play"], ["dragon", "Moonfang"],
  ["tidepool", "Moon jelly"], ["aurora", "Aurora"], ["cosmos", "Star cloud"], ["mesh", "Mesh gradient"], ["cloud", "Point cloud"]] as const;
const EFFECTS = [["foil", "Foil"], ["sweep", "Sweep"], ["diamond", "Diamond"], ["hexgrid", "Hex grid"], ["circuit", "Circuit"], ["scan", "Scan lines"],
  ["glitch", "Glitch"], ["embers", "Embers"], ["aurora", "Aurora"]] as const;
const setCard = (patch: Partial<Record<keyof Card, unknown>>, slide?: string) => store.change(slide ?? act.keyFor("card"), p => edits.setCard(p, patch));

// SceneControls.edit: a first setting turns the sticker on with a scene's defaults
function sceneEdit(field: string, value: unknown, slide?: string) {
  store.change(slide ?? act.keyFor("scene"), p => {
    const card = p.card, scene = card.scene ?? {} as Card["scene"];
    const patch: { scene: Record<string, unknown>; sticker?: Partial<Sticker> } = { scene: {} };
    if (!(card.sticker?.enabled && scene.preset) && (field !== "preset" || value)) {
      patch.scene = { preset: scene.preset || "print", zoom: scene.zoom || 1, amount: scene.amount || .8, strength: scene.strength || .58, grain: scene.grain || .3 };
      if (!card.sticker?.enabled) patch.sticker = card.sticker?.finish ? { enabled: true } : { enabled: true, finish: "orbit", back: true, x: .5, y: .5 };
    }
    if (field === "foilMask" && value === "spot" && !scene.radius) Object.assign(patch.scene, { spotX: .5, spotY: .5, radius: .22 });
    if (field === "preset" && !value) Object.assign(patch.scene, { finish: "", filter: "", mood: "" });
    patch.scene[field] = value;
    return edits.setCard(p, patch);
  });
  update({ back: false });
}

// WCAG contrast of two #rrggbb colours
function contrast(a: string, b: string): number {
  const lum = (hex: string) => {
    const [r, g, bl] = [1, 3, 5].map(i => parseInt(hex.slice(i, i + 2), 16) / 255).map(c => c <= 0.03928 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4);
    return 0.2126 * r + 0.7152 * g + 0.0722 * bl;
  };
  const [x, y] = [lum(a), lum(b)].sort((m, n) => n - m);
  return (x + 0.05) / (y + 0.05);
}

export function CardControls({ video }: { video: boolean }) {
  const project = useStore(s => s.project);
  const back = useSession(s => s.back);
  const previewPin = useSession(s => s.previewPin);
  const [stop, setStop] = useState(0);
  if (!project) return null;
  const card = project.card, scene = card.scene ?? {} as Card["scene"], s = card.sticker ?? {} as Sticker, palette = card.palette;
  const active = !!(s.enabled && scene.preset), effects = card.effects ?? [];
  const ratio = contrast(palette.ink, palette.plate);
  const swatches: Swatch[] = [{ label: tr("Words"), color: palette.ink }, { label: tr("Accent"), color: palette.accent }, { label: tr("Plate"), color: palette.plate }, { label: tr("Border"), color: palette.rim }];
  const choices = (field: string, options: readonly (readonly [string, string])[]) => <div className="ed-chips" role="radiogroup">
    {options.map(([id, name]) => <button key={id} type="button" role="radio" className="ed-chip" aria-checked={(active ? (scene as unknown as Record<string, string>)[field] || "" : "") === id}
      onClick={() => sceneEdit(field, id)}>{tr(name)}</button>)}
  </div>;
  const dial = (title: string, field: keyof Card["scene"], from = 0, to = 1, fallback = 0) =>
    <Slider label={title} value={Number(scene[field] ?? fallback) || fallback} min={from} max={to} step={to - from > 10 ? 1 : 0.01} onChange={v => sceneEdit(field, v, `scene:${field}`)} />;
  const mesh = scene.mesh ?? [];
  const node = mesh[stop];
  async function importCloud() {
    const asked = store.id;
    const file = await core.openFile("cloud").catch(() => null);
    if (!file || !asked) return;
    try {
      await store.flush();
      const res = await api.cloud(asked, file);
      let made = false;
      store.changeFor(asked, act.keyFor("cloud"), p => {
        const next = edits.applyPatch(p, res);
        made = !!next;
        return next ?? p;
      });
      if (!made) fail(tr("The design changed while the points were read. Try again."));
    } catch (error) { fail(error); }
  }
  const hint = scene.preset === "garden" ? tr("Play, then pull the branches to shake leaves loose.")
    : scene.preset === "pond" ? tr("Drag to shift the current. Tap to stir the water.")
    : scene.preset === "dragon" ? tr("Play and drag sideways to orbit 360°. Drag vertically for a side or overhead view. The dragon breathes, turns its head and looks around on its own.")
    : scene.preset === "mesh" ? tr("Play and drag a colour. Tune its two positions above.") : tr("Play and drag to orbit. Pause to arrange layers and pins.");

  return <div className="ed-inspector">
    <header className="ed-inspector-head"><h2>{tr("The card")}</h2></header>
    {project.by && <p className="ed-credit">{tr("Design by %1", project.by)}</p>}
    {!video && <p className="ed-note">{project.face ? tr("Your own QML draws this card. Choose Ryoku under Your own QML to draw with scenes and layers again.")
      : tr("Press something on the card to change it. These are the card's own colours and finishes.")}</p>}
    {!video && <Fold id="scene" title={tr("Interactive scene")}>
      <p className="ed-note">{tr("Pick a world to put behind your card. 2D art keeps only your own layers and lets them tilt and shine.")}</p>
      {choices("preset", SCENES)}
      {active && scene.preset !== "print" && <>
        <p className="ed-note">{hint}</p>
        {scene.preset === "cloud" && <Button size="compact" variant="outline" onClick={() => void importCloud()}>{tr("Import PLY points")}</Button>}
        {scene.preset === "mesh" && mesh.length > 0 && <div role="group" aria-label={tr("Gradient stop")}>
          <Choice label={tr("Gradient stop")} value={String(stop)} options={mesh.map((_, i) => [String(i), String(i + 1)] as const)} onChange={v => setStop(Number(v))} />
          {node && <>
            <Colour label={tr("Stop colour")} value={node.color} swatches={swatches} onChange={color => sceneEdit("mesh", mesh.map((n, i) => i === stop ? { ...n, color } : n), "mesh-colour")} />
            {([["x", tr("Start X")], ["y", tr("Start Y")], ["toX", tr("End X")], ["toY", tr("End Y")]] as const).map(([k, label]) =>
              <Slider key={k} label={label} value={node[k]} min={0} max={1} onChange={v => sceneEdit("mesh", mesh.map((n, i) => i === stop ? { ...n, [k]: v } : n), `mesh-${k}`)} />)}
          </>}
        </div>}
        <Choice label={tr("Lighting")} value={scene.night ? "night" : "day"} options={[["day", tr("Day")], ["night", tr("Night")]]} onChange={v => sceneEdit("night", v === "night")} />
        {dial(tr("Orbit"), "yaw", -60, 60)}
        {dial(tr("Elevation"), "pitch", -25, 25)}
        {scene.preset !== "dragon" && dial(tr("Zoom"), "zoom", .75, 1.4, 1)}
        {dial(tr("Wind"), "wind", -1, 1)}
        {dial(tr("Atmosphere"), "amount")}
      </>}
      {active && <>
        <Choice label={tr("Opening shot")} value={scene.reveal || "rise"} options={[["rise", tr("Rise")], ["turn", tr("Turn")], ["none", tr("None")]]} onChange={v => sceneEdit("reveal", v)} />
        {scene.reveal !== "none" && <Button size="compact" variant="outline" onClick={() => update({ playing: true, replays: session().replays + 1 })}>{tr("Replay entrance")}</Button>}
        <p className="ed-note">{tr("These treatments follow the pointer on Free canvas and in the binder.")}</p>
        <Choice label={tr("Cinematic light")} value={scene.mood || ""} options={[["", tr("Off")], ["noir", tr("Noir rain")], ["tide", tr("Ink tide")], ["ember", tr("Cinders")], ["signal", tr("Broadcast")]]}
          onChange={v => sceneEdit("mood", v)} />
        {!!scene.mood && dial(tr("Weather"), "amount")}
        <Choice label={tr("Foil")} value={scene.finish || ""} options={[["", tr("Off")], ["spectrum", tr("Spectrum")], ["shatter", tr("Shards")], ["emboss", tr("Emboss")], ["silk", tr("Silk")], ["radial", tr("Radial")], ["glass", tr("Glass")], ["hologram", tr("Hologram")]]}
          onChange={v => sceneEdit("finish", v)} />
        {!!scene.finish && <>
          {dial(tr("Intensity"), "strength")}
          <Choice label={tr("Foil mask")} value={scene.foilMask || ""} options={[["", tr("All")], ["rim", tr("Rim")], ["ink", tr("Ink")], ["spot", tr("Spot")]]} onChange={v => sceneEdit("foilMask", v)} />
          {scene.foilMask === "spot" && <>{dial(tr("Spot X"), "spotX")}{dial(tr("Spot Y"), "spotY")}{dial(tr("Radius"), "radius", .02)}</>}
        </>}
        <Choice label={tr("Print treatment")} value={scene.filter || ""} options={[["", tr("Original")], ["ascii", tr("ASCII")], ["pixel", tr("Pixel")], ["dither", tr("Dither")], ["press", tr("Halftone")], ["duotone", tr("Duotone")]]}
          onChange={v => sceneEdit("filter", v)} />
        {!!scene.filter && scene.filter !== "duotone" && dial(tr("Cell size"), "grain")}
      </>}
    </Fold>}
    <Fold title={tr("Layout and sticker")}>
      {!video && <>
        <Choice label={tr("Card layout")} value={s.enabled ? "free" : "classic"} options={[["classic", tr("Classic")], ["free", tr("Free canvas")]]}
          onChange={v => setCard({ sticker: v === "classic" ? { enabled: false } : s.finish ? { enabled: true } : { enabled: true, finish: "orbit", back: true, x: .5, y: .5 } })} />
        <p className="ed-note">{s.enabled ? tr("The sticker is the code with your profile and hardware. Drag it on the card or use the sliders.")
          : tr("Free canvas replaces the fixed stats and code rows with a movable system sticker.")}</p>
      </>}
      {s.enabled && <>
        <Choice label={tr("Sticker side")} value={s.back ? "back" : "front"} options={[["back", tr("Back")], ["front", tr("Front")]]} onChange={v => setCard({ sticker: { back: v === "back" } })} />
        <Button size="compact" variant="outline" onClick={() => update({ back: !back })}>{back ? tr("Show front") : tr("Show back")}</Button>
        <Choice label={tr("Sticker finish")} value={s.finish || "foil"} options={[["foil", tr("Foil")], ["prism", tr("Prism")], ["orbit", tr("Orbit")], ["plain", tr("Plain")]]}
          onChange={finish => setCard({ sticker: { finish } })} />
        <Choice label={tr("Sticker size")} value={s.large ? "large" : "compact"} options={[["compact", tr("Compact")], ["large", tr("Large")]]} onChange={v => setCard({ sticker: { large: v === "large" } })} />
        <Choice label={tr("Sticker details")} value={s.details ? "specs" : "code"} options={[["code", tr("Code only")], ["specs", tr("With specs")]]} onChange={v => setCard({ sticker: { details: v === "specs" } })} />
        <Colour label={tr("Sticker trim")} value={s.color || palette.accent} swatches={swatches} onChange={color => setCard({ sticker: { color } }, "trim")} />
        <Slider label={tr("Horizontal position")} value={s.x} min={0} max={1} onChange={x => setCard({ sticker: { x } }, "stickerX")} />
        <Slider label={tr("Vertical position")} value={s.y} min={0} max={1} onChange={y => setCard({ sticker: { y } }, "stickerY")} />
      </>}
    </Fold>
    <Fold title={tr("Colours")}>
      {active && scene.preset !== "print" && <p className="ed-note">{tr("The scene has colours of its own. These paint the border, the badge and what you add on top.")}</p>}
      <div className="ed-palettes">
        {Palettes.list.map(pal => <button key={pal.id} type="button" className="ed-palette" title={tr(pal.name)} aria-label={tr(pal.name)}
          aria-pressed={pal.ink === palette.ink && pal.accent === palette.accent && pal.plate === palette.plate && pal.rim === palette.rim}
          onClick={() => store.change(act.keyFor("palette"), p => edits.setPalette(p, { ink: pal.ink, accent: pal.accent, plate: pal.plate, rim: pal.rim }))}>
          {[pal.plate, pal.ink, pal.accent, pal.rim].map((c, i) => <i key={i} style={{ background: c }} />)}
        </button>)}
      </div>
      {([["ink", tr("Words")], ["accent", tr("Accent")], ["plate", tr("Plate")], ["rim", tr("Border")]] as const).map(([role, label]) =>
        <Colour key={role} label={label} value={palette[role]} swatches={swatches} onChange={hex => store.change(`palette:${role}`, p => edits.setPalette(p, { ...p.card.palette, [role]: hex }))} />)}
      {ratio < 4.5 && <p className="ed-note" role="status">{tr("The words are hard to read on this plate: contrast %1 to 1. A card sent to friends needs 4.5 to 1.", ratio.toFixed(1))}</p>}
    </Fold>
    {!video && <Fold title={tr("Finishes")}>
      <div className="ed-chips">
        {EFFECTS.map(([id, name]) => {
          const on = effects.some(e => e.id === id);
          return <button key={id} type="button" className="ed-chip" aria-pressed={on} disabled={!on && effects.length >= Studio.LIMITS.effects}
            onClick={() => setCard({ effects: on ? effects.filter(e => e.id !== id) : [...effects, { id, strength: 0.4, speed: 0.3, color: palette.accent }] })}>{tr(name)}</button>;
        })}
      </div>
      {effects.map((e, i) => {
        const change = (patch: Partial<Effect>, key?: string) => setCard({ effects: effects.map((x, j) => j === i ? { ...x, ...patch } : x) }, key && `${key}${i}`);
        return <div key={e.id} className="ed-track" role="group" aria-label={tr(EFFECTS.find(x => x[0] === e.id)?.[1] ?? e.id)}>
          <strong>{tr(EFFECTS.find(x => x[0] === e.id)?.[1] ?? e.id)}</strong>
          <Slider label={tr("Strength")} value={e.strength} min={0} max={1} onChange={v => change({ strength: v }, "effect-strength")} />
          <Slider label={tr("Speed")} value={e.speed} min={0} max={1} onChange={v => change({ speed: v }, "effect-speed")} />
          <Colour label={tr("Colour")} value={e.color} swatches={swatches} onChange={color => change({ color }, "effect-colour")} />
        </div>;
      })}
    </Fold>}
    {!s.enabled && <Fold title={tr("Words")}>
      <Field label={tr("Line under the name")} value={card.words.tagline} max={36} onChange={tagline => setCard({ words: { tagline } }, "tagline")} />
      <Field label={tr("Big word behind the figure")} value={card.words.epithet} max={12} onChange={epithet => setCard({ words: { epithet } }, "epithet")} />
    </Fold>}
    {!video && <Fold title={tr("Depth")}>
      {!project.layers.some(l => l.plane.startsWith("art")) ? <p className="ed-note">{tr("Put something in the card's window first. Each art plane then has its own depth.")}</p> : <>
        <p className="ed-note">{tr("Deeper planes slide more as the card tilts")}</p>
        {(["art0", "art1", "art2", "art3"] as const).map(name => <div key={name} className="ed-track" role="group" aria-label={PlaneNames.label(name, tr)}>
          <strong>{PlaneNames.label(name, tr)}</strong>
          <Slider label={tr("Depth")} value={project.planes[name].depth} min={0} max={1} onChange={depth => store.change(`depth:${name}`, p => edits.setPlane(p, name, { depth }))} />
          <Choice label={tr("%1 blend", PlaneNames.label(name, tr))} value={project.planes[name].blend}
            options={[["normal", tr("Normal")], ["screen", tr("Lighten")], ["add", tr("Glow")]]} onChange={blend => store.change(act.keyFor("blend"), p => edits.setPlane(p, name, { blend }))} />
        </div>)}
      </>}
    </Fold>}
    <Fold title={tr("Team badge")}>
      <p className="ed-note">{tr("Only team members with an issued badge can wear it.")}</p>
      {s.enabled && <>
        <Button size="compact" variant="outline" aria-pressed={previewPin} onClick={() => update({ previewPin: !previewPin })}>{previewPin ? tr("Hide pin preview") : tr("Preview pin")}</Button>
        <p className="ed-note">{tr("Drag your pin on the front. Edit its centre on the Emblem plane.")}</p>
        <Choice label={tr("Pin style")} value={s.pinStyle || "seal"} options={[["seal", tr("Seal")], ["halo", tr("Halo")], ["crest", tr("Crest")]]} onChange={pinStyle => setCard({ sticker: { pinStyle } })} />
        <Slider label={tr("Pin size")} value={s.pinSize || 1} min={0.6} max={1.4} onChange={pinSize => setCard({ sticker: { pinSize } }, "pinSize")} />
        <Slider label={tr("Horizontal position")} value={s.pinX ?? 0.5} min={0} max={1} onChange={pinX => setCard({ sticker: { pinX, pinMoved: true } }, "pinX")} />
        <Slider label={tr("Vertical position")} value={s.pinY ?? 0.5} min={0} max={1} onChange={pinY => setCard({ sticker: { pinY, pinMoved: true } }, "pinY")} />
      </>}
      <Field label={tr("Badge title")} value={card.badge.title} max={12} onChange={title => setCard({ badge: { title } }, "badgeTitle")} />
      {/* the CardWords.qml rule: joiners dropped first, then whole letters to four code points */}
      <Field label={tr("Badge kanji, up to four")} value={card.badge.kanji} fit={text => Lettering.head(text.replace(/\u200d/g, ""), 4)} onChange={kanji => setCard({ badge: { kanji } }, "kanji")} />
      <Colour label={tr("Badge colour")} value={card.badge.accent || palette.accent} swatches={swatches} onChange={accent => setCard({ badge: { accent } }, "badgeColour")} />
    </Fold>
    {Object.keys(project.qml ?? {}).length > 0 && <Fold title={tr("Your own QML")}>
      <p className="ed-note">{tr("Draw anything QML can: shaders, particles, live readings. It runs with your own rights on this machine, so add only files you wrote or have read. Friends see it in pictures. Only a .ryocard file carries the QML itself.")}</p>
      <Choice label={tr("Who draws the card")} value={project.face ?? ""} options={[["", tr("Ryoku")], ...Object.keys(project.qml ?? {}).sort().map(f => [f, f] as const)]}
        onChange={face => store.change(act.keyFor("face"), p => edits.setFace(p, face))} />
      <p className="ed-note">{tr("How to write one: ryoku-hub studio guide qml")}</p>
    </Fold>}
  </div>;
}

export function Inspector() {
  const chosen = useStore(s => s.selection.length > 0);
  const video = useStore(s => !!s.video);
  return chosen ? <LayerControls /> : <CardControls video={video} />;
}
