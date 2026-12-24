// The Design top bar, ported from StudioWindow.qml (top bar), ToolBar.qml's play and loop,
// BudgetMeter.qml and WearPlaque.qml at 324f8fda8: name, Designs, Undo, Redo, play with the
// loop scrubber, the budget once it runs out, Video, Music, Preview, Exact preview, Share, Wear.
import * as Studio from "@hub/studio/editor/Studio.js";
import * as PlaneNames from "@hub/studio/panels/PlaneNames.js";
import { Menu } from "@base-ui/react/menu";
import { Popover } from "@base-ui/react/popover";
import {
  ArrowClockwiseIcon, ArrowCounterClockwiseIcon, CheckCircleIcon, CircleDashedIcon, DotsThreeIcon, EyeIcon, FilmStripIcon, FloppyDiskIcon, FolderOpenIcon, ImageSquareIcon,
  MusicNoteIcon, PauseIcon, PlayIcon, RepeatIcon, ShareNetworkIcon, UserSquareIcon, WarningCircleIcon,
} from "@phosphor-icons/react";
import { useEffect, useState } from "react";
import { exportProject } from "../shared/api/flows.ts";
import { tr } from "../shared/i18n.ts";
import { navigate } from "../shell/router.ts";
import { toast } from "../shell/toasts.tsx";
import { store, useStore } from "../store/index.ts";
import { Button } from "../ui/button";
import * as api from "./api.ts";
import { IconButton, LabelButton } from "./controls.tsx";
import * as edits from "./edits.ts";
import { say } from "./notice.tsx";
import { wore } from "./profile.ts";
import { session, TICKS, update, useSession } from "./session.ts";
import { slots } from "./slots.ts";

const fail = (error: Error) => toast(error.message, { error: true });

/** Preview mode (G2): the whole card, playing; leaving it brings back the selection and play state. */
export function setPreviewing(on: boolean) {
  const s = session();
  if (on === s.previewing) return;
  if (on) {
    update({ previewing: true, replays: 0, kept: { selection: store.selection, playing: s.playing }, playing: true });
    store.select([]);
  } else {
    update({ previewing: false, replays: 0, playing: s.kept?.playing ?? false, kept: null });
    store.select(s.kept?.selection ?? []);
    (document.querySelector(".stage") as HTMLElement | null)?.focus();
  }
}

// the QML card at the saved revision, beside the canvas; never automatic, never shared
export async function exactPreview() {
  try {
    await store.flush();
    const id = store.id, md5 = store.md5;
    if (!id || !md5) return;
    const bytes = await api.render(id, md5);
    if (store.id !== id) return; // another design opened meanwhile
    const old = session().exact;
    if (old) URL.revokeObjectURL(old);
    update({ exact: URL.createObjectURL(new Blob([bytes as Uint8Array<ArrayBuffer>], { type: "image/png" })) });
  } catch (error) {
    fail(error as Error);
  }
}

/** Every layer and picture as one file, for another drive or another PC. */
async function backUp() {
  await store.flush();
  const { id, project } = store;
  const saved = id && project && await exportProject(id, project.name);
  if (saved) toast(tr("Saved to %1. It holds every layer and picture, but not a song or video.", saved.shown));
}

function Budget() {
  const project = useStore(s => s.project);
  const b = Studio.budget(project);
  if (b.fraction < 0.85) return null; // below that it is a number with nothing to do about it
  const hint = b.heaviest ? tr(b.heaviestMoves ? "%1 uses the most while it moves" : "%1 uses the most", PlaneNames.label(b.heaviest, tr)) : "";
  return <span className="ed-budget" title={hint} data-over={b.fraction > 1 || undefined} data-near={b.fraction >= 0.85 || undefined}>
    <span>{tr("Motion budget")}</span>
    <meter min={0} max={1} low={0.85} high={1} optimum={0} value={Math.min(1, b.fraction)} aria-label={tr("Motion budget")} />
    <output>{tr("%1%", Math.round(b.fraction * 100))}</output>
  </span>;
}

// the one piece of the bar that moves with the clock, so playing renders this and nothing around it
function Scrub() {
  const seconds = useSession(s => s.playing ? Math.floor(s.seconds * TICKS) / TICKS : s.seconds);
  const previewing = useSession(s => s.previewing);
  const loop = useStore(s => s.project?.loop ?? 2.4);
  return <input type="range" className="ed-scrub" min={0} max={loop} step={0.01} value={Math.min(seconds, loop)} aria-label={tr("Moment")}
    disabled={previewing} onChange={event => update({ playing: false, seconds: Number(event.target.value) })} />;
}

function Clock() {
  const playing = useSession(s => s.playing);
  const loop = useStore(s => s.project?.loop ?? 2.4);
  const ready = useStore(s => !!s.project && !s.readOnly);
  return <div className="ed-clock">
    <IconButton icon={playing ? PauseIcon : PlayIcon} label={playing ? tr("Pause") : tr("Play")} shortcut={tr("Space")}
      onClick={() => update({ playing: !playing })} />
    <Scrub />
    <Popover.Root>
      <Popover.Trigger render={<Button variant="ghost-muted" size="compact" aria-label={tr("Loop length")} disabled={!ready} />}>
        <RepeatIcon />{tr("%1 s", loop.toFixed(1))}
      </Popover.Trigger>
      <Popover.Portal>
        <Popover.Positioner sideOffset={6} className="ed-pop-positioner">
          <Popover.Popup className="ed-pop">
            <p>{tr("Every motion starts over after this long")}</p>
            <input type="range" min={1} max={6} step={0.1} value={loop} aria-label={tr("Loop length")}
              onChange={event => store.change("loop", p => edits.setLoop(p, Math.round(Number(event.target.value) * 10) / 10))} />
          </Popover.Popup>
        </Popover.Positioner>
      </Popover.Portal>
    </Popover.Root>
    <Budget />
  </div>;
}

function Wear({ short }: { short: boolean }) {
  const id = useStore(s => s.id);
  const [worn, setWorn] = useState<string | null>(null);
  useEffect(() => { api.worn().then(r => setWorn(r.live?.id ?? ""), () => setWorn("")); }, [id]);
  const on = !!id && worn === id;
  async function put(next: string, said: () => void) {
    try {
      await api.wear(next);
      setWorn(next);
      void wore();
      said();
    } catch (error) {
      toast(`${tr("Your card could not be changed.")} ${(error as Error).message}`, { error: true });
    }
  }
  async function toggle() {
    const before = worn ?? "";
    if (on) return put("", () => say(tr("Your card is back to how it was."), tr("Undo"), () => void put(before, () => undefined)));
    try { await store.flush(); } catch (error) { return fail(error as Error); }
    await put(id!, () => say(tr("On your card. Changes here show on it at once."), tr("Undo"), () => void put(before, () => undefined)));
  }
  return <LabelButton icon={UserSquareIcon} label={on ? tr("On your card") : tr("Use on my card")} short={short} on={on}
    variant={on ? undefined : "default"} disabled={!id || worn === null} onClick={() => void toggle()} />;
}

/** Every change saves itself, so the bar says that it did. */
function Saved({ short }: { short: boolean }) {
  const state = useStore(s => s.conflict || s.error || s.readOnly ? "off" : s.dirty || s.saving ? "saving" : "saved");
  const words = state === "off" ? tr("Not saved") : state === "saving" ? tr("Saving…") : tr("Saved");
  return <span className="ed-saved" data-state={state} title={tr("Every change is saved by itself. Find it again under Designs.")} role="status">
    {state === "saved" ? <CheckCircleIcon weight="fill" aria-hidden="true" /> : state === "off" ? <WarningCircleIcon weight="fill" aria-hidden="true" /> : <CircleDashedIcon aria-hidden="true" />}
    <span className={short ? "ed-sr" : undefined}>{words}</span>
  </span>;
}

export function TopBar({ width, compact }: { width: number; compact: boolean }) {
  const name = useStore(s => s.project?.name ?? "");
  const ready = useStore(s => !!s.project);
  const readOnly = useStore(s => !!s.readOnly);
  const canUndo = useStore(s => s.canUndo);
  const canRedo = useStore(s => s.canRedo);
  const video = useStore(s => !!s.video);
  const moves = useStore(s => !!s.project && edits.plays(s.project)); // a still card has nothing to play
  const previewing = useSession(s => s.previewing);
  const [typed, setTyped] = useState<string | null>(null);
  const leave = (then?: () => void) => () => { setPreviewing(false); then?.(); };
  const designs = leave(() => slots.designs ? slots.designs() : navigate("create"));
  const share = leave(slots.share);
  const commitName = () => {
    const next = (typed ?? "").trim();
    if (next && next !== name) store.change("name", p => edits.setName(p, next));
    setTyped(null);
  };

  return <header className="ed-topbar">
    <div className="ed-topbar-start">
      <input className="ed-name" data-slot="input-group" aria-label={tr("Design name")} maxLength={Studio.LIMITS.name}
        value={typed ?? name} disabled={!ready || readOnly || previewing}
        onChange={event => setTyped(event.target.value)} onBlur={commitName}
        onKeyDown={event => {
          if (event.key === "Enter") (event.target as HTMLInputElement).blur();
          if (event.key === "Escape") setTyped(null);
        }} />
      {ready && <Saved short={compact || width < 1180} />}
      {!compact && <LabelButton icon={FolderOpenIcon} label={tr("Designs")} short={width < 820} onClick={designs} />}
      <IconButton icon={ArrowCounterClockwiseIcon} label={tr("Undo")} shortcut="Ctrl Z" disabled={previewing || !canUndo} onClick={() => store.undo()} />
      <IconButton icon={ArrowClockwiseIcon} label={tr("Redo")} shortcut="Ctrl Shift Z" disabled={previewing || !canRedo} onClick={() => store.redo()} />
      {!video && moves && <Clock />}
    </div>
    <div className="ed-topbar-end">
      <LabelButton icon={FilmStripIcon} label={tr("Video")} short={width < 940} on={video} disabled={!ready || !slots.video} onClick={leave(slots.video)} />
      {!video && <LabelButton icon={MusicNoteIcon} label={tr("Music")} short={compact || width < 960} disabled={!ready || !slots.music} onClick={leave(slots.music)} />}
      <LabelButton icon={EyeIcon} label={tr("Preview")} short={compact || width < 820} on={previewing} disabled={!ready} onClick={() => setPreviewing(!previewing)} />
      <LabelButton icon={ShareNetworkIcon} label={tr("Share")} short={width < 680} variant="outline" disabled={!ready} onClick={share} />
      <Wear short={width < 615} />
      <Menu.Root>
        <Menu.Trigger render={<Button variant="ghost-muted" size="icon-sm" aria-label={tr("More")} title={tr("More")} />}><DotsThreeIcon weight="bold" /></Menu.Trigger>
        <Menu.Portal>
          <Menu.Positioner sideOffset={6} align="end" className="ed-pop-positioner">
            <Menu.Popup className="ed-menu">
              {compact && <Menu.Item className="ed-menu-item" onClick={designs}><FolderOpenIcon />{tr("Designs")}</Menu.Item>}
              <Menu.Item className="ed-menu-item" disabled={!ready} onClick={() => void exactPreview()}><ImageSquareIcon />{tr("Exact preview")}</Menu.Item>
              <Menu.Item className="ed-menu-item" disabled={!ready} onClick={() => void backUp().catch(fail)}><FloppyDiskIcon />{tr("Save a backup…")}</Menu.Item>
            </Menu.Popup>
          </Menu.Positioner>
        </Menu.Portal>
      </Menu.Root>
    </div>
  </header>;
}
