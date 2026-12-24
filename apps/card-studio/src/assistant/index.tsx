// The AI chat panel (design.md R29, R30): StudioAssistant.qml at desktop 1f47947a0, docked as a
// sidebar on the window's end edge that pushes the page aside. Below 1050 px the sidebar steps
// aside and WP6's side pane shows AssistantPanel as its AI tab while useAssistantOpen() is true.
import type { Scope } from "@hub/studio/panels/AssistantTools.js";
import {
  ArrowClockwiseIcon, ArrowCounterClockwiseIcon, ArrowUpIcon, CaretDownIcon, CaretUpIcon, CheckIcon, NotePencilIcon,
  PencilSimpleIcon, SparkleIcon, StopIcon, WarningIcon,
} from "@phosphor-icons/react";
import { useEffect, useLayoutEffect, useRef, useState, useSyncExternalStore, type KeyboardEvent, type PointerEvent } from "react";
import * as core from "../shared/api/core.ts";
import { call, listen } from "../shared/bridge.ts";
import { tr } from "../shared/i18n.ts";
import type { Project } from "../shared/project.ts";
import type { ProjectStore } from "../shared/store.ts";
import { makeDesign } from "../flows/design-project.ts";
import { navigate, useRoute } from "../shell/router.ts";
import { toast } from "../shell/toasts.tsx";
import { Button } from "../ui/button";
import "./assistant.css";
import { recall, remember } from "./chats.ts";
import { editText, plain } from "./edits.ts";
import { Session, stepText, type Exit, type Library, type Message, type Outcome, type Step } from "./session.ts";

// main's side, electron/ipc/assistant.mts; the library as editor/Library.qml takes it
const engine = {
  rpc: (request: Record<string, unknown>) => call("studio:assistant:rpc", request),
  send: (turn: number, request: unknown) => call("studio:assistant:send", { turn, request }),
  stop: () => call("studio:assistant:stop"),
  validate: (id: string, project: Project) => call("studio:assistant:validate", { id, project }),
  schema: core.schema,
  async library(): Promise<Library | null> {
    const response = await fetch("studio://library/manifest.json");
    if (!response.ok) return null;
    const manifest = await response.json() as { items?: { id: string; set?: string; name?: string; tags?: string[] }[] };
    const items = (Array.isArray(manifest.items) ? manifest.items : []).map(it => ({
      id: it.id,
      kind: it.set === "shape" ? "shape" : "icon",
      haystack: [it.name || "", it.id].concat(Array.isArray(it.tags) ? it.tags : []).join(" ").toLowerCase(),
    }));
    return { items, byId: Object.fromEntries(items.map(item => [item.id, item])) };
  },
  listen(line: (turn: number, line: string) => void, exit: (exit: Exit) => void) {
    const stops = [
      listen<{ turn: number; line: string }>("studio:assistant:line", payload => line(payload.turn, payload.line)),
      listen<Exit>("studio:assistant:exit", exit),
    ];
    return () => { for (const stop of stops) stop(); };
  },
  recall, remember,
};

// One conversation per store, so it survives moving between the sidebar and the side pane
const sessions = new WeakMap<ProjectStore, Session>();
function sessionFor(store: ProjectStore): Session {
  let session = sessions.get(store);
  if (!session) sessions.set(store, session = new Session(store, engine));
  return session;
}

/** The AI is on a reply, for the empty card that waits for it. */
export function useAnswering(store: ProjectStore): boolean {
  const session = sessionFor(store);
  return useSyncExternalStore(session.subscribe, () => session.busy);
}

/** Create's field: the words a person described their card in, sent once the chat is ready. */
export function askFor(store: ProjectStore, text: string): void {
  const session = sessionFor(store);
  session.setScope("card");
  setAssistantOpen(true);
  void session.ask(text);
}

export const COMPACT = 1050;
const OPEN = "card-studio.assistant.open";
const WIDTH = "card-studio.assistant.width";
// Ryoku's side sheet (docs/material/components.md): 256 to 400 and never over half the window,
// which a sidebar shown only from 1050 px always keeps
const MIN = 300;
const MAX = 400;
const DEFAULT = 380;
const fit = (width: number) => Math.round(Math.min(MAX, Math.max(MIN, width)));

let open = localStorage.getItem(OPEN) === "true";
let focusNext = false; // the person opened it, so the message field takes the focus
const openers = new Set<() => void>();
export function setAssistantOpen(next: boolean): void {
  if (next === open) return;
  open = next;
  localStorage.setItem(OPEN, String(next));
  for (const fn of openers) fn();
}
export const useAssistantOpen = (): boolean => useSyncExternalStore(fn => {
  openers.add(fn);
  return () => { openers.delete(fn); };
}, () => open);

const wide = matchMedia(`(min-width: ${COMPACT}px)`);
/** The window is wide enough for the docked sidebar (R29); below that the chat is the side pane's AI tab. */
export const useWide = () => useSyncExternalStore(fn => {
  wide.addEventListener("change", fn);
  return () => wide.removeEventListener("change", fn);
}, () => wide.matches);

// The rail button and Ctrl+Alt+B: below 1050 px the panel lives in Design's side pane
function toggle(): void {
  if (open && document.activeElement?.closest(".assistant-sidebar")) document.querySelector<HTMLElement>("[data-assistant-toggle]")?.focus();
  if (!open && !wide.matches) navigate("design");
  focusNext = !open;
  setAssistantOpen(!open);
}

// the assistant deep link: open it, and the message field takes the focus
function reveal(): void {
  if (open) return void document.querySelector<HTMLElement>(".assistant textarea")?.focus();
  focusNext = true;
  setAssistantOpen(true);
}

export function AssistantToggle() {
  const pressed = useAssistantOpen();
  return <Button className="rail-action rail-end" variant="ghost-muted" size="icon" title={tr("Assistant")} tooltipSide="inline-end"
    tooltipShortcut="Ctrl+Alt+B" aria-pressed={pressed} data-assistant-toggle onClick={toggle}>
    <SparkleIcon weight="fill" />
    <span>{tr("Assistant")}</span>
  </Button>;
}

// Mounted once in the shell: the shortcut and the assistant deep link work while it is closed.
export function AssistantSidebar({ store }: { store: ProjectStore }) {
  const shown = useAssistantOpen();
  const roomy = useWide();
  const route = useRoute();
  useEffect(() => { if (route === "assistant") reveal(); }, [route]);
  useEffect(() => {
    const key = (event: globalThis.KeyboardEvent) => {
      if (event.code !== "KeyB" || !event.ctrlKey || !event.altKey || event.shiftKey || event.metaKey) return;
      event.preventDefault();
      toggle();
    };
    window.addEventListener("keydown", key);
    const stop = listen<core.Target>("studio:app:open", target => { if (target.section === "assistant") reveal(); });
    return () => {
      window.removeEventListener("keydown", key);
      stop();
    };
  }, []);
  return shown && roomy ? <Docked store={store} /> : null;
}

function Docked({ store }: { store: ProjectStore }) {
  const [width, setWidth] = useState(() => fit(Number(localStorage.getItem(WIDTH)) || DEFAULT));
  const keep = (next: number) => {
    setWidth(fit(next));
    localStorage.setItem(WIDTH, String(fit(next)));
  };
  // the sidebar's start edge: toward the page widens it, in either direction of writing
  const sign = (element: Element) => getComputedStyle(element).direction === "rtl" ? -1 : 1;
  const drag = (event: PointerEvent<HTMLDivElement>) => {
    if (event.button !== 0) return;
    const handle = event.currentTarget;
    const [start, from, way] = [event.clientX, width, sign(handle)];
    let latest = from;
    handle.setPointerCapture(event.pointerId);
    const move = (moved: globalThis.PointerEvent) => setWidth(latest = fit(from + (start - moved.clientX) * way));
    const end = () => {
      handle.removeEventListener("pointermove", move);
      handle.removeEventListener("pointerup", end);
      handle.removeEventListener("pointercancel", end);
      keep(latest);
    };
    handle.addEventListener("pointermove", move);
    handle.addEventListener("pointerup", end);
    handle.addEventListener("pointercancel", end);
  };
  const nudge = (event: KeyboardEvent<HTMLDivElement>) => {
    const step = { ArrowLeft: 16, ArrowRight: -16 }[event.key];
    if (!step) return;
    event.preventDefault();
    keep(width + step * sign(event.currentTarget));
  };
  return <aside className="assistant-sidebar" style={{ inlineSize: width }}>
    <div className="assistant-resizer" role="separator" aria-orientation="vertical" aria-label={tr("Resize the chat")} tabIndex={0}
      aria-valuemin={MIN} aria-valuemax={MAX} aria-valuenow={width}
      onPointerDown={drag} onKeyDown={nudge} onDoubleClick={() => keep(DEFAULT)} />
    <AssistantPanel store={store} />
  </aside>;
}

const SCOPES: Scope[] = ["card", "selection", "ask"];
const scopeName = (scope: Scope) => scope === "card" ? tr("Card") : scope === "selection" ? tr("Selection") : tr("Ask");
// [label, prompt, template picture], as StudioAssistant.qml offers them
function prompts(scope: Scope): [string, string, string][] {
  if (scope === "selection") return [
    [tr("Add motion"), tr("Animate my selection with a gentle staggered drift. Keep the rest still."), "aurora"],
    [tr("Rig parts"), tr("Rig the selected pieces to the first selected layer. Use a pivot and subtle puppet motion."), "puppet"],
  ];
  if (scope === "ask") return [
    [tr("Critique layout"), tr("What would improve the hierarchy and movement in this layout?"), "crest"],
    [tr("Explain depth"), tr("How could I stage these layers for parallax?"), "pond"],
  ];
  return [
    [tr("Jellyfish"), tr("Set the tidepool jellyfish scene at night with gentle movement and a soft glass finish."), "tidepool"],
    [tr("Dragon"), tr("Set a dragon scene with an ember glow, light wind and a slow reveal. Keep the sticker on the back."), "dragon"],
    [tr("Foil"), tr("Give this design a subtle holographic rim. Keep the artwork and lettering intact."), "aurora"],
  ];
}

function Steps({ steps }: { steps: readonly Step[] }) {
  return steps.map((step, i) => <p key={i} className="assistant-step" data-failed={step.ok ? undefined : ""}>
    {step.ok ? <CheckIcon /> : <WarningIcon />}{stepText(step.name)}
  </p>);
}

const outcomes: Record<Outcome, () => string> = { waiting: () => "", applied: () => tr("On your design"), discarded: () => tr("Not used"), failed: () => tr("Not on the card") };
function Said({ message, undo }: { message: Message; undo?: () => void }) {
  return <div className="assistant-message" data-role={message.role}>
    <b>{message.role === "user" ? tr("You") : tr("Ryoni")}</b>
    {message.steps && <Steps steps={message.steps} />}
    <p>{message.role === "user" ? message.text : plain(message.text)}</p>
    {message.outcome && message.outcome !== "waiting" && <div className="assistant-outcome" data-outcome={message.outcome}>
      <span>{message.outcome === "applied" && <CheckIcon />}{outcomes[message.outcome]()}</span>
      {undo && <Button variant="outline" size="sm" onClick={undo}><ArrowCounterClockwiseIcon />{tr("Undo changes")}</Button>}
    </div>}
  </div>;
}

export function AssistantPanel({ store }: { store: ProjectStore }) {
  const session = sessionFor(store);
  useSyncExternalStore(session.subscribe, () => session.version);
  const [details, setDetails] = useState(false);
  const field = useRef<HTMLTextAreaElement>(null);
  const log = useRef<HTMLDivElement>(null);
  const follow = useRef(true);
  useEffect(() => {
    session.activate();
    if (focusNext) field.current?.focus();
    focusNext = false;
    return session.show();
  }, [session]);
  useLayoutEffect(() => {
    if (follow.current && log.current) log.current.scrollTop = log.current.scrollHeight;
  });

  const { proposal, history, busy, draft } = session;
  const write = (text: string) => {
    session.setDraft(text);
    requestAnimationFrame(() => {
      field.current?.focus();
      field.current?.setSelectionRange(text.length, text.length);
    });
  };
  // the first message makes the design it is about, and a change is watched on the card
  const fresh = !store.id && !store.readOnly && session.scope !== "ask" && !!session.model && !session.loading && !busy;
  const send = () => {
    if (fresh) {
      const text = draft.trim();
      if (!text) return;
      session.setDraft("");
      void makeDesign().then(() => askFor(store, text), error => { session.setDraft(text); toast((error as Error).message, { error: true }); });
      return;
    }
    if (!session.submit()) return;
    if (session.scope !== "ask") navigate("design");
    setDetails(false);
    follow.current = true;
  };
  const hidesCode = !!proposal && (!!proposal.data.face || proposal.data.layers.some(l => l.kind === "qml"));
  const caption = proposal?.stale ? tr("The design changed. Discard these edits and ask again.")
    : hidesCode ? tr("Custom QML is hidden in this preview. It stays in your project.")
    : proposal ? tr("This is a preview. Apply it to keep it. One Undo takes it back.")
    : !store.id ? fresh ? tr("Your message starts a new design.") : tr("Open a design to start a conversation.")
    : session.blocked ? session.blocked
    : session.scope === "selection" && !store.selection.length ? tr("Select layers in Design to edit them here.")
    : draft.length > 4000 ? tr("Shorten your request to 4,000 characters.")
    : tr("Your model receives this chat and layout settings. Artwork and saved text stay local.");

  return <section className="assistant" aria-label={tr("Ryoni")}>
    <header className="assistant-header">
      <SparkleIcon className="assistant-mark" weight="fill" aria-hidden />
      <h2>{tr("Ryoni")}</h2>
      <Button variant="ghost-muted" size="icon-sm" title={tr("New conversation")} aria-label={tr("New conversation")} disabled={busy || !history.length}
        onClick={() => { session.reset(); session.setDraft(""); }}>
        <NotePencilIcon />
      </Button>
      <Button variant="ghost-muted" size="icon-sm" title={tr("Refresh Ryoni models")} aria-label={tr("Refresh Ryoni models")} disabled={busy || session.loading}
        aria-busy={session.loading} onClick={() => void session.refresh()}>
        <ArrowClockwiseIcon />
      </Button>
    </header>
    <select className="choice-select" aria-label={tr("Ryoni model")} value={session.model ? session.modelKey : ""}
      disabled={!session.models.length || busy || session.loading} onChange={event => session.choose(event.target.value)}>
      {session.models.length ? session.models.map(model => <option key={model.key} value={model.key}>{model.label}</option>)
        : <option value="">{session.loading ? tr("Checking Ryoni models…") : tr("No models available")}</option>}
      {session.models.length > 0 && !session.model && <option value="" disabled>{tr("Choose a model")}</option>}
    </select>
    <div className="assistant-scope" role="radiogroup" aria-label={tr("What Ryoni can edit")} data-slot="tabs-list" data-size="segmented">
      {SCOPES.map(scope => <button key={scope} type="button" role="radio" aria-checked={session.scope === scope}
        data-slot="tabs-trigger" data-state={session.scope === scope ? "active" : "inactive"} disabled={busy || !!proposal}
        onClick={() => session.setScope(scope)}>{scopeName(scope)}</button>)}
    </div>

    <div className="assistant-log" ref={log} onScroll={event => {
      const el = event.currentTarget;
      follow.current = el.scrollHeight - el.scrollTop - el.clientHeight < 8;
    }}>
      {!history.length && <div className="assistant-intro">
        <h3>{session.scope === "ask" ? tr("Ask about your design")
          : session.scope === "selection" ? tr("Refine selected layers") : store.id ? tr("What would you like to change?") : tr("Describe a new card")}</h3>
        <p>{session.scope === "ask" ? tr("Get ideas and instructions without editing your card.")
          : store.id ? tr("Say it in your own words. The change shows on the card before you keep it.")
          : tr("Say it in your own words. Ryoni draws it, and you can change everything after.")}</p>
        <div className="assistant-examples">
          {prompts(session.scope).map(([label, prompt, picture]) => <button key={label} type="button" className="assistant-example"
            onClick={() => write(prompt)}>
            <img src={`studio://templates/${picture}.png`} alt="" draggable={false} />
            <span>{label}</span>
          </button>)}
        </div>
      </div>}
      {history.map((message, i) => <Said key={i} message={message}
        undo={session.canUndo && message.outcome === "applied" && i === history.findLastIndex(m => m.outcome === "applied") ? () => session.undo() : undefined} />)}
      {busy && <div className="assistant-message" data-role="assistant" aria-busy>
        <b>{tr("Ryoni")}</b>
        <Steps steps={session.steps} />
        <p>{session.state === "validate" ? tr("Checking the proposed design…") : plain(session.answer) || tr("Ryoni is working…")}</p>
      </div>}
      {session.error && <p className="assistant-error" role="alert">{session.error}</p>}
      {!!session.retry && !busy && !proposal && <Button variant="outline" size="sm" className="assistant-inline" onClick={() => write(session.retry)}>
        <PencilSimpleIcon />{tr("Edit request")}
      </Button>}
      {proposal && <>
        <Button variant="ghost-muted" size="sm" className="assistant-inline" aria-expanded={details} onClick={() => {
          follow.current = details;
          setDetails(!details);
        }}>
          {details ? <CaretUpIcon /> : <CaretDownIcon />}
          {details ? tr("Hide the list") : tr("Choose what to keep (%1)", proposal.edits.length)}
        </Button>
        {details && <ul className="assistant-edits">{proposal.edits.map((edit, i) => <li key={i}><label>
          <input type="checkbox" checked={proposal.on[i]} disabled={proposal.stale || proposal.on[i] && proposal.on.filter(Boolean).length === 1}
            onChange={() => void session.toggle(i)} />
          <span>{editText(edit, store.project!, proposal.edits)}</span>
        </label></li>)}</ul>}
        {proposal.skipped > 0 && <p className="assistant-step">{proposal.skipped === 1 ? tr("1 change did not fit this card and was left out.")
          : tr("%1 changes did not fit this card and were left out.", proposal.skipped)}</p>}
      </>}
    </div>

    <footer className="assistant-composer">
      {proposal && !proposal.stale && <div className="assistant-scope" role="radiogroup" aria-label={tr("Compare the proposed card")}
        data-slot="tabs-list" data-size="segmented">
        {[true, false].map(original => <button key={String(original)} type="button" role="radio" aria-checked={session.original === original}
          data-slot="tabs-trigger" data-state={session.original === original ? "active" : "inactive"}
          onClick={() => session.compare(original)}>{original ? tr("Original") : tr("Preview")}</button>)}
      </div>}
      <p className="assistant-caption" aria-live="polite">{caption}</p>
      {proposal ? <div className="assistant-actions">
        <Button disabled={proposal.stale} onClick={() => session.apply()}><CheckIcon />{tr("Apply edits")}</Button>
        <Button variant="ghost-muted" onClick={() => session.discard()}>{tr("Discard")}</Button>
      </div> : <div className="composer-group assistant-field" data-invalid={draft.length > 4000 ? "" : undefined}>
        <textarea ref={field} data-slot="textarea-control" rows={1} aria-label={tr("Message Ryoni")} placeholder={tr("Ask Ryoni…")}
          value={draft} onChange={event => session.setDraft(event.target.value)}
          onKeyDown={event => {
            if (event.key !== "Enter" || event.shiftKey || event.nativeEvent.isComposing) return;
            event.preventDefault();
            send();
          }} />
        <Button size="icon-sm" variant={busy ? "outline" : "default"} title={busy ? tr("Stop reply") : tr("Send message")}
          aria-label={busy ? tr("Stop reply") : tr("Send message")}
          disabled={!busy && !((session.ready || fresh) && !!draft.trim() && draft.length <= 4000)} onClick={() => busy ? session.stop() : send()}>
          {busy ? <StopIcon weight="fill" /> : <ArrowUpIcon />}
        </Button>
      </div>}
    </footer>
  </section>;
}
