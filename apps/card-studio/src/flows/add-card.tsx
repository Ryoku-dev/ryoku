// A card file from someone else, on its way into the binder: find its key, check it, warn, and add it
// only after a five second wait and a hold (CardSheet.js, the Hub's own gate, which main enforces
// too). Nothing in the file is drawn before that. The picture shown is the one its key came in, which
// the person already saw in the chat.
import * as Sheet from "@hub/components/about/CardSheet.js";
import { ClipboardTextIcon, ImageSquareIcon, KeyIcon, LockKeyIcon, ShieldWarningIcon, SpinnerGapIcon } from "@phosphor-icons/react";
import { useEffect, useRef, useState, type KeyboardEvent, type RefObject } from "react";
import * as api from "../shared/api/cardfile.ts";
import * as files from "../shared/api/files.ts";
import { tr } from "../shared/i18n.ts";
import { useLook } from "../shell/look.ts";
import { Button } from "../ui/button.tsx";
import { Checks } from "./checks.tsx";
import { FlowDialog, show } from "./host.tsx";

let waiting: ((picture?: string) => void) | null = null;
/** A key let go while a card file is open is that card's, needed or not; false when none is open. */
export function giveKey(picture?: string): boolean {
  waiting?.(picture);
  return !!waiting;
}

/** Check a card file and offer to add it. `beside` is what came with it: its key may be among them. */
export function openCardFile(file: string, beside: string[], added: (id: string, note: string) => void): void {
  show(close => <AddCard file={file} beside={beside} close={close} added={added} />, () => { waiting = null; void api.close().catch(() => undefined); });
}

function AddCard({ file, beside, close, added }: { file: string; beside: string[]; close(): void; added(id: string, note: string): void }) {
  const [opened, setOpened] = useState<api.Opened | null>(null);
  const [busy, setBusy] = useState<"" | "check" | "add">("check");
  const [error, setError] = useState("");
  const [round, setRound] = useState(0); // an add that failed starts over, with its wait and its hold
  const cancel = useRef<HTMLButtonElement>(null);
  const live = useRef(true);

  async function step(as: "check" | "add", run: () => Promise<void>) {
    setBusy(as); setError("");
    try { await run(); } catch (error) { if (live.current) setError((error as Error).message); } finally { if (live.current) setBusy(""); }
  }
  const unlock = (picture?: string) => void step("check", async () => setOpened(await api.unlock(picture)));
  useEffect(() => {
    live.current = true;
    void step("check", async () => setOpened(await api.open(file, beside)));
    return () => { live.current = false; };
  }, []);
  waiting = opened?.locked && !busy ? unlock : () => undefined;
  useEffect(() => { if (opened?.report) cancel.current?.focus(); }, [opened]);

  const report = opened?.report;
  const accept = (older: boolean) => void step("add", async () => {
    try {
      const { id, designError } = await api.accept(older);
      close();
      added(id, designError ? tr("The card is in your binder, but its design could not be read, so it can only be played.") : tr("Added to your binder"));
    } catch (error) {
      setRound(round + 1);
      const text = (error as Error).message;
      throw new Error(/changed since/.test(text) ? tr("The file changed after it was checked. Cancel and add it again.")
        : /newer version/.test(text) ? tr("You already have a newer version. Add it again and tick the box.") : text);
    }
  });

  const cancelButton = <Button ref={cancel} variant="outline" disabled={busy === "add"} onClick={close}>{tr("Cancel")}</Button>;
  if (!report) return <FlowDialog title={opened?.locked ? tr("This card needs its key") : tr("Open a card")} close={close} footer={<>
    {cancelButton}
    {opened?.locked && <>
      <Button variant="outline" disabled={!!busy} onClick={() => void files.choose("cards").then(found => { if (found[0]) unlock(found[0].file); }, error => setError(error.message))}>
        <ImageSquareIcon />{tr("Choose a picture")}</Button>
      <Button disabled={!!busy} onClick={() => unlock()}><ClipboardTextIcon />{tr("Paste the key")}</Button>
    </>}</>}>
    {opened?.locked ? <div className="add-locked">
      <LockKeyIcon weight="fill" aria-hidden="true" />
      <div><p className="add-file" dir="ltr">{opened.file}</p>
        <p>{tr("Your friend sent two files: this card, and a picture of its key. Drop the key here, paste it, or choose it.")}</p></div>
    </div> : <p role="status">{busy ? <><SpinnerGapIcon className="flow-spin" aria-hidden="true" /> {tr("Checking the card")}</> : null}</p>}
    {error && <p role="alert">{error}</p>}
  </FlowDialog>;

  return <FlowDialog title={tr("Add this card?")} close={close} locked={busy === "add"} warning={report.ok} footer={<>
    {cancelButton}
    {report.ok && <HoldToAdd key={round} program={report.program} older={report.older} busy={busy === "add"} accept={accept} />}</>}>
    <div className="add-warning"><ShieldWarningIcon weight="fill" aria-hidden="true" /><strong>{tr("Only add cards from people you trust")}</strong></div>
    <div className="add-what">
      {report.picture && <img src={report.picture} alt={tr("The key picture they sent")} onLoad={event => {
        const { naturalWidth: w, naturalHeight: h } = event.currentTarget;
        event.currentTarget.hidden = w < h * 1.1; // a plain code shows nothing of the card
      }} />}
      <div className="add-who"><h2>{report.name || opened?.file}</h2>
        {report.by && <p>{tr("Design by %1", report.by)}</p>}
        {report.from && <p>{tr("From %1", report.from)}</p>}</div>
    </div>
    <p>{report.program ? tr("This card contains code. Ryoku runs it in a locked box, which lowers the risk but can't remove it. The Ryoku team isn't responsible for damage from a malicious card.")
      : report.design ? tr("This card is a design of layers, pictures and motion, with no code of its maker's own. You can put it on your card and change your copy.")
        : tr("This card holds no code of its maker's own. You can keep it and play it.")}</p>
    {!report.ok && <p role="alert">{tr("This card did not pass its checks, so it can't be added.")}</p>}
    <Checks checks={report.checks} />
    {error && <p role="alert">{error}</p>}
  </FlowDialog>;
}

const now = () => performance.now();
/** The Hub's gate drawn on the web: off for five seconds with the window in front, then held. */
function HoldToAdd({ program, older, busy, accept }: { program: boolean; older: boolean; busy: boolean; accept(older: boolean): void }) {
  const gate = useRef<Sheet.Gate>(null) as RefObject<Sheet.Gate>;
  gate.current ??= Sheet.make(older, false);
  const [, tick] = useState(0);
  const reduced = !!useLook()?.reduceMotion;
  const [ticked, setTicked] = useState(false);
  useEffect(() => {
    const timer = setInterval(() => {
      Sheet.setFocus(gate.current, document.hasFocus() && document.visibilityState === "visible", now());
      if (Sheet.complete(gate.current, now())) accept(older);
      tick(n => n + 1);
    }, 40);
    return () => clearInterval(timer);
  }, []);
  const phase = Sheet.phase(gate.current, now()), held = Sheet.progress(gate.current, now());
  const left = Math.ceil(Sheet.waitLeft(gate.current, now()) / 1000);
  const down = (by: string, repeat = false) => { Sheet.press(gate.current, now(), by, repeat); };
  const [tapped, setTapped] = useState(false); // let go too early: say what it wants
  const up = (by: string) => { setTapped(phase === "hold" && held > 0 && held < 1); Sheet.release(gate.current, by, false); };
  const key = (event: KeyboardEvent, act: (by: string) => void) => {
    if (event.key !== " " && event.key !== "Enter") return;
    event.preventDefault();
    act(`key:${event.code}`);
  };
  return <>
    {older && <label className="add-older"><input type="checkbox" checked={ticked} disabled={busy}
      onChange={event => { setTicked(event.target.checked); Sheet.tickOlder(gate.current, event.target.checked); }} />
      <span>{tr("I know this is older than the card I already have, and I want it instead")}</span></label>}
    <Button className="add-hold" variant={program ? "destructive" : "default"} aria-disabled={phase !== "hold" || busy || undefined} style={{ ["--held" as string]: held }}
      aria-label={phase === "wait" ? tr("Add, available in %1 seconds", left) : phase === "older" ? tr("Add, tick the box first") : tr("Add, hold to confirm")}
      onPointerDown={event => { if (event.button === 0) { event.currentTarget.setPointerCapture(event.pointerId); down("pointer"); } }}
      onPointerUp={() => up("pointer")} onPointerCancel={() => up("pointer")}
      onPointerMove={event => { const r = event.currentTarget.getBoundingClientRect();
        if (event.clientX < r.left || event.clientX > r.right || event.clientY < r.top || event.clientY > r.bottom) up("pointer"); }}
      onKeyDown={event => key(event, by => down(by, event.repeat))} onKeyUp={event => key(event, up)}
      onBlur={() => { for (const by of ["pointer", "key:Space", "key:Enter", "key:NumpadEnter"]) up(by); }}>
      {busy ? <SpinnerGapIcon className="flow-spin" /> : <KeyIcon weight="fill" />}<span>{busy ? tr("Adding, a few seconds") : phase === "wait" ? tr("Add in %1", left) : phase === "older" ? tr("Tick the box to continue")
        : held > 0 ? reduced ? tr("Keep holding: %1 s", (1.5 * (1 - held)).toFixed(1)) : tr("Keep holding") : tapped ? tr("Press and keep holding") : tr("Hold to add")}</span>
    </Button>
  </>;
}
