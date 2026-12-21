// What floats over the foot of the canvas (ToolBar.qml at 324f8fda8): the making tools on one
// plate, zoom on another; play and the loop live in the top bar. Also the canvas menu
// (CanvasMenu.qml), opened by a right press on the stage.
import { Menu } from "@base-ui/react/menu";
import {
  CaretUpIcon, CircleIcon, CursorIcon, DiamondIcon, HandIcon, HexagonIcon, ImageIcon, LineSegmentIcon, MagnifyingGlassMinusIcon,
  MagnifyingGlassPlusIcon, PenNibIcon, PencilSimpleIcon, RectangleIcon, ShieldIcon, StarIcon, TextTIcon, TriangleIcon, type Icon,
} from "@phosphor-icons/react";
import { tr } from "../shared/i18n.ts";
import { store, useStore } from "../store/index.ts";
import { Button } from "../ui/button";
import * as act from "./actions.ts";
import { IconButton } from "./controls.tsx";
import { session, update, useSession, type Tool } from "./session.ts";

const SHAPES: { src: string; label: () => string; icon: Icon; shortcut?: string }[] = [
  { src: "shape/square", label: () => tr("Rectangle"), icon: RectangleIcon, shortcut: "R" },
  { src: "shape/circle", label: () => tr("Circle"), icon: CircleIcon, shortcut: "O" },
  { src: "shape/triangle", label: () => tr("Triangle"), icon: TriangleIcon },
  { src: "shape/hexagon", label: () => tr("Hexagon"), icon: HexagonIcon },
  { src: "shape/star-5", label: () => tr("Star"), icon: StarIcon },
  { src: "shape/shield", label: () => tr("Shield"), icon: ShieldIcon },
  { src: "shape/diamond", label: () => tr("Diamond"), icon: DiamondIcon },
  { src: "shape/ring", label: () => tr("Ring"), icon: CircleIcon },
];

export function zoomBy(factor: number) {
  update({ zoom: Math.max(0.25, Math.min(12, session().zoom * factor)), pan: { x: session().pan.x * factor, y: session().pan.y * factor } });
}

export function ToolPlates() {
  const tool = useSession(s => s.tool);
  const shapeSrc = useSession(s => s.shape);
  const zoom = useSession(s => s.zoom);
  const ready = useStore(s => !!s.project && !s.readOnly);
  const shape = SHAPES.find(s => s.src === shapeSrc) ?? SHAPES[0];
  const pick = (next: Tool) => () => {
    update({ tool: next });
    (document.querySelector(".stage") as HTMLElement | null)?.focus();
  };
  const T = ({ name, icon, label, shortcut }: { name: Tool; icon: Icon; label: string; shortcut?: string }) =>
    <IconButton icon={icon} label={label} shortcut={shortcut} on={tool === name} disabled={!ready} onClick={pick(name)} />;
  return <div className="ed-plates">
    <div className="ed-plate" role="toolbar" aria-label={tr("Tools")}>
      <T name="select" icon={CursorIcon} label={tr("Select and move")} shortcut="V" />
      <T name="hand" icon={HandIcon} label={tr("Move the view")} shortcut="H" />
      <T name="text" icon={TextTIcon} label={tr("Text")} shortcut="T" />
      <T name="shape" icon={shape.icon} label={shape.label()} shortcut={shape.shortcut} />
      <Menu.Root>
        <Menu.Trigger render={<Button variant="ghost-muted" size="icon-xs" aria-label={tr("Other shapes")} title={tr("Other shapes")} disabled={!ready} />}><CaretUpIcon /></Menu.Trigger>
        <Menu.Portal>
          <Menu.Positioner side="top" sideOffset={8} className="ed-pop-positioner">
            <Menu.Popup className="ed-menu">
              {SHAPES.map(s => <Menu.Item key={s.src} className="ed-menu-item" data-on={s.src === shapeSrc || undefined}
                onClick={() => { update({ shape: s.src, tool: "shape" }); }}>
                <s.icon />{s.label()}{s.shortcut && <kbd>{s.shortcut}</kbd>}
              </Menu.Item>)}
            </Menu.Popup>
          </Menu.Positioner>
        </Menu.Portal>
      </Menu.Root>
      <T name="line" icon={LineSegmentIcon} label={tr("Line")} shortcut="L" />
      <T name="draw" icon={PencilSimpleIcon} label={tr("Draw by hand")} shortcut="B" />
      <T name="pen" icon={PenNibIcon} label={tr("Pen, point by point")} shortcut="P" />
      <IconButton icon={ImageIcon} label={tr("Add a picture or GIF")} shortcut="I" disabled={!ready} onClick={() => void act.choosePicture()} />
    </div>
    <div className="ed-plate" role="toolbar" aria-label={tr("View")}>
      <IconButton icon={MagnifyingGlassMinusIcon} label={tr("Zoom out")} shortcut="Ctrl −" onClick={() => zoomBy(0.8)} />
      <Button variant="ghost-muted" size="compact" aria-label={tr("Fit the card")} title={tr("Fit the card")} className="ed-zoom"
        onClick={() => update({ zoom: 1, pan: { x: 0, y: 0 } })}>{tr("%1%", Math.round(zoom * 100))}</Button>
      <IconButton icon={MagnifyingGlassPlusIcon} label={tr("Zoom in")} shortcut="Ctrl +" onClick={() => zoomBy(1.25)} />
    </div>
  </div>;
}

/** The canvas menu at a stage point: what the selection can do, or Paste and Choose everything. */
export function CanvasMenu({ at, onClose }: { at: { x: number; y: number } | null; onClose(): void }) {
  const chosen = act.selected();
  const grouped = chosen.length > 0 && chosen.every(l => l.group && l.group === chosen[0].group);
  const ids = store.selection;
  const item = (label: string, run: () => void) => <Menu.Item key={label} className="ed-menu-item" onClick={run}>{label}</Menu.Item>;
  return <Menu.Root open={!!at} onOpenChange={open => { if (!open) onClose(); }}>
    <Menu.Portal>
      <Menu.Positioner className="ed-pop-positioner" anchor={at ? { getBoundingClientRect: () => DOMRect.fromRect({ x: at.x, y: at.y, width: 0, height: 0 }) } : null}
        side="bottom" align="start">
        <Menu.Popup className="ed-menu">
          {chosen.length === 0 ? [
            item(tr("Paste"), () => void act.paste()),
            item(tr("Choose everything"), act.chooseAll),
          ] : [
            item(tr("Copy"), () => void act.copy()),
            item(tr("Paste"), () => void act.paste()),
            item(tr("Duplicate"), () => act.duplicate()),
            item(tr("Bring to the front"), () => act.order("front")),
            item(tr("Forward"), () => act.order("forward")),
            item(tr("Backward"), () => act.order("backward")),
            item(tr("Send to the back"), () => act.order("back")),
            grouped ? item(tr("Ungroup"), () => act.ungroup()) : item(tr("Group"), () => act.group()),
            item(tr("Lock in place"), () => act.update(ids, { locked: true })),
            item(tr("Hide"), () => act.update(ids, { visible: false })),
            item(tr("Delete"), () => act.remove()),
          ]}
        </Menu.Popup>
      </Menu.Positioner>
    </Menu.Portal>
  </Menu.Root>;
}
