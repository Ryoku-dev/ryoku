// The Design workspace, laid out as StudioWindow.qml's design item at 324f8fda8: the top bar, Add
// and Layers on the left, the stage, the inspector on the right and the timeline below. Below
// 1050 px, or for a video card, one side pane holds Add, Layers and Edit (R10, G3, G27).
import { XIcon } from "@phosphor-icons/react";
import { useEffect, useRef, useState } from "react";
import { dropped } from "../flows/arrivals.tsx";
import { AssistantPanel, setAssistantOpen, useAssistantOpen, useWide } from "../assistant/index.tsx";
import { tr } from "../shared/i18n.ts";
import { toast } from "../shell/toasts.tsx";
import { store, useStore } from "../store/index.ts";
import { Button } from "../ui/button";
import * as act from "./actions.ts";
import { AddPane } from "./add.tsx";
import { EditorCanvas } from "./canvas.tsx";
import { Segmented } from "./controls.tsx";
import { Inspector } from "./inspector.tsx";
import { LayersPane } from "./layers.tsx";
import { Notices, say } from "./notice.tsx";
import { DEFAULTS, session, update, useSession, type Tab } from "./session.ts";
import { slots } from "./slots.ts";
import { Timeline } from "./timeline.tsx";
import { CanvasMenu, ToolPlates } from "./tools.tsx";
import { setPreviewing, TopBar } from "./topbar.tsx";
import { VideoPane } from "./video.tsx";
import "./editor.css";

export const COMPACT = 1050;
const editable = (target: EventTarget | null) => target instanceof HTMLElement && (target.isContentEditable || /^(INPUT|TEXTAREA|SELECT)$/.test(target.tagName));

// Undo, Redo and the clipboard act wherever focus is in Design, except in a field (StudioBody.qml);
// while a dialog holds the window (Music, Video, Designs: StudioWindow.qml editing) they do nothing
const modal = () => !!document.querySelector('[aria-modal="true"], dialog:modal');
function globalKeys(event: KeyboardEvent) {
  const s = session();
  if (event.key === "Escape" && s.previewing) {
    setPreviewing(false);
    return event.preventDefault();
  }
  if (event.key.toLowerCase() === "s" && (event.ctrlKey || event.metaKey) && !event.altKey && !event.shiftKey) {
    event.preventDefault();
    return void store.flush().then(() => say(tr("Saved. Card Studio saves every change by itself.")), error => toast((error as Error).message, { error: true }));
  }
  if (editable(event.target) || !(event.ctrlKey || event.metaKey) || s.previewing || modal() || slots.videoOpen?.()) return;
  const key = event.key.toLowerCase(), video = !!store.video;
  if (key === "z" && !event.shiftKey) store.undo();
  else if ((key === "z" && event.shiftKey) || key === "y") store.redo();
  else if (key === "c" && !video) void act.copy();
  else if (key === "x" && !video) void act.cut();
  else if (key === "v" && !video) void act.paste();
  else return;
  event.preventDefault();
}

function Exact() {
  const exact = useSession(s => s.exact);
  if (!exact) return null;
  return <figure className="ed-exact">
    <img src={exact.url} alt={tr("The card as Ryoku draws it, revision %1", exact.revision)} />
    <figcaption>{tr("Exact preview, revision %1", exact.revision)}</figcaption>
    <Button variant="ghost-muted" size="icon-xs" aria-label={tr("Close")} title={tr("Close")}
      onClick={() => { URL.revokeObjectURL(exact.url); update({ exact: null }); }}><XIcon /></Button>
  </figure>;
}

export function Workspace() {
  const root = useRef<HTMLDivElement>(null);
  const [width, setWidth] = useState(1280);
  const [menu, setMenu] = useState<{ x: number; y: number } | null>(null);
  const id = useStore(s => s.id);
  const video = useStore(s => !!s.video);
  const selected = useStore(s => s.selection.length > 0);
  const previewing = useSession(s => s.previewing);
  const tab = useSession(s => s.tab);
  const compact = width < COMPACT || video;
  // below 1050 px the chat is the side pane's AI tab while it is open (R29); a video card has no tabs
  // the window decides, not this pane: with the sidebar docked the pane is narrower than 1050 px, and a
  // second chat in its AI tab would show beside the first
  const open = useAssistantOpen(), docked = useWide();
  const chat = open && !docked;
  const ai = compact && !video && chat;

  useEffect(() => {
    const observer = new ResizeObserver(([entry]) => setWidth(entry.contentRect.width));
    observer.observe(root.current!);
    window.addEventListener("keydown", globalKeys);
    return () => {
      observer.disconnect();
      window.removeEventListener("keydown", globalKeys);
    };
  }, []);
  // another design starts with the whole card fitted, paused, on the select tool
  useEffect(() => {
    const { tab: keep, exact } = session();
    if (exact) URL.revokeObjectURL(exact.url);
    update({ ...DEFAULTS, tab: keep });
  }, [id]);
  // choosing a layer in the compact pane shows its controls (G3)
  useEffect(() => { if (compact && selected && !session().previewing && !ai) update({ tab: "edit" }); }, [compact, selected]);
  useEffect(() => { if (!compact && tab === "edit") update({ tab: "layers" }); }, [compact, tab]);

  const side = previewing ? 0 : compact ? Math.min(322, width * .39) : Math.max(276, Math.min(330, width * .23));
  const tabs: [Tab, string][] = [["add", tr("Add")], ["layers", tr("Layers")], ...(compact ? [["edit", tr("Edit")] as [Tab, string]] : []), ...(ai ? [["ai", tr("AI")] as [Tab, string]] : [])];
  const shownTab: Tab = ai ? "ai" : tab === "ai" ? "layers" : tab;
  // leaving the AI tab closes the chat, so the rail button and the pane agree
  const pick = (next: Tab) => { if (ai && next !== "ai") setAssistantOpen(false); update({ tab: next }); };
  return <div ref={root} className="ed-workspace" data-compact={compact || undefined} data-previewing={previewing || undefined}>
    <TopBar width={width} compact={compact} />
    <div className="ed-columns" style={{ ["--side" as string]: `${side}px` }}>
      {!previewing && <aside className="ed-pane" aria-label={tr("Left side")}>
        {video ? <VideoPane /> : <>
          <Segmented<Tab> label={tr("Left side")} value={shownTab} options={tabs} onChange={pick} />
          {shownTab === "add" && <AddPane />}
          {shownTab === "layers" && <LayersPane />}
          {shownTab === "edit" && <div className="ed-pane-body"><Inspector /></div>}
          {shownTab === "ai" && <AssistantPanel store={store} />}
        </>}
      </aside>}
      <div className="ed-centre">
        <div className="ed-stage-wrap">
          <EditorCanvas onDrop={(files, at) => void dropped(files, at).catch(error => toast((error as Error).message, { error: true }))} onMenu={setMenu} />
          {!previewing && <Notices />}
          {!previewing && !video && <ToolPlates />}
          <Exact />
        </div>
        {!compact && !previewing && !video && <Timeline />}
      </div>
      {!compact && !previewing && <aside className="ed-pane" aria-label={tr("Right side")}><div className="ed-pane-body"><Inspector /></div></aside>}
    </div>
    <CanvasMenu at={menu} onClose={() => setMenu(null)} />
  </div>;
}
