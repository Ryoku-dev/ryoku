// Sharing a card, in the two ways a person means it. "Show it" is one picture a chat displays, drawn
// and signed by ryoku-hub; "Trade the design" is the card itself as a sealed file and its key. The
// dialog shows the very file it sends, made ahead of the press: a Copy pressed early waits for it.
import * as Studio from "@hub/studio/editor/Studio.js";
import { CopyIcon, DownloadSimpleIcon, FileIcon, HandshakeIcon, ImageSquareIcon, KeyIcon, SpinnerGapIcon } from "@phosphor-icons/react";
import { useEffect, useRef, useState, type ReactNode } from "react";
import { Segmented } from "../editor/controls.tsx";
import { CardCanvas } from "../render/core/canvas.tsx";
import type { CardSource } from "../render/core/types.ts";
import { faceOf } from "../sections/current/card.ts";
import { cardProfile, type CardProfile } from "../shared/api/card.ts";
import * as cardfile from "../shared/api/cardfile.ts";
import * as flows from "../shared/api/flows.ts";
import * as api from "../shared/api/share.ts";
import { useFaceRender } from "../shared/face.ts";
import { tr } from "../shared/i18n.ts";
import type { Project } from "../shared/project.ts";
import { useLook } from "../shell/look.ts";
import { store, useStore } from "../store/index.ts";
import { Button } from "../ui/button.tsx";
import { Checks } from "./checks.tsx";
import { flush, savedDesign } from "./design-project.ts";
import { FlowDialog, show } from "./host.tsx";
import { drawKey } from "./key-picture.ts";
import { refusal } from "./refusal.ts";

/** Share a design, or with null the classic card. A design that is not open is opened first. */
export async function openShare(id: string | null = store.id): Promise<void> {
  if (id && store.id !== id) { await flush(); await store.open(id); }
  show(close => <Share id={id} close={close} />, () => { void api.close(); void cardfile.forget(); });
}

/** Share what this PC shows as its card: the worn design, or the classic card. */
export async function shareWorn(): Promise<void> {
  const { worn, failed } = await api.state();
  if (failed) throw new Error(tr("The card could not be made. Press Retry."));
  await openShare(worn?.id ?? null);
}

const plays = (p: Project) => Studio.planes.some(name => Studio.planeAnimated(p, name)) || !!p.card.effects?.length
  || !!p.card.scene?.preset && p.card.scene.preset !== "print";
const hasCode = (p: Project) => !!p.face || p.layers.some(layer => layer.kind === "qml");
const size = (bytes: number) => bytes >= 1e6 ? tr("%1 MB", (bytes / 1e6).toFixed(1)) : tr("%1 kB", Math.ceil(bytes / 1e3));

/** Something made before it is asked for, once per key: pressing Copy early waits for the same one. */
function useAhead<T>(key: string | null, make: () => Promise<T>) {
  const kept = useRef(new Map<string, Promise<T>>());
  const [state, setState] = useState<{ key: string; value?: T; error?: unknown } | null>(null);
  const get = (): Promise<T> => {
    if (key === null) return Promise.reject(new Error(tr("The card could not be made. Press Retry.")));
    let made = kept.current.get(key);
    if (!made) {
      kept.current.set(key, made = make());
      made.catch(() => kept.current.delete(key));
    }
    return made;
  };
  const start = () => {
    if (key === null) return;
    setState({ key });
    get().then(value => setState(now => now?.key === key ? { key, value } : now), error => setState(now => now?.key === key ? { key, error } : now));
  };
  useEffect(start, [key]);
  const now = state?.key === key ? state : null;
  return { value: now?.value, error: now?.error, get, retry: start };
}

type Way = "show" | "trade";
type Corner = "br" | "bl" | "tl";
const PLACES: Record<Corner, string> = { br: "", bl: "0.035,0.975", tl: "0.035,0.025" };

function Pick({ icon: Glyph, title, detail, on, choose }: { icon: typeof FileIcon; title: string; detail: string; on: boolean; choose(): void }) {
  return <button type="button" role="radio" aria-checked={on} className="share-way" onClick={choose}>
    <Glyph weight={on ? "fill" : "regular"} aria-hidden="true" /><span><strong>{title}</strong><small>{detail}</small></span>
  </button>;
}

function Row({ title, detail, children }: { title: string; detail: string; children: ReactNode }) {
  return <div className="flow-setting"><div><h3>{title}</h3><p>{detail}</p></div><div className="flow-actions">{children}</div></div>;
}

function Share({ id, close }: { id: string | null; close(): void }) {
  const project = useStore(s => id ? s.project : null), md5 = useStore(s => id ? s.md5 : null), dirty = useStore(s => !!id && s.dirty);
  const video = useStore(s => id ? s.video : null), videoFailed = useStore(s => !!id && s.videoFailed);
  const [profile, setProfile] = useState<CardProfile | null>(null);
  const [checked, setChecked] = useState(!id); // the clip's own proof is read before anything is drawn
  const [way, setWay] = useState<Way>("show");
  const [format, setFormat] = useState<"gif" | "png">(() => store.project && id && plays(store.project) ? "gif" : "png");
  const cornerKey = `card-studio.code.${id}`;
  const [corner, setCorner] = useState<Corner>(() => { const kept = localStorage.getItem(cornerKey) ?? ""; return kept in PLACES ? kept as Corner : "br"; });
  const [music, setMusic] = useState(false);
  const [busy, setBusy] = useState("");
  const [said, setSaid] = useState<{ text: string; bad?: boolean } | null>(null);
  const [pictures, setPictures] = useState("~/Pictures");
  const stage = useRef<HTMLDivElement>(null);
  const reduced = !!useLook()?.reduceMotion;
  const face = useFaceRender(id ?? "", !!project?.face, md5);

  useEffect(() => {
    api.pictures().then(setPictures, () => undefined);
    cardProfile().then(setProfile, () => undefined);
    if (!id) return;
    void flush().catch(error => setSaid({ text: (error as Error).message, bad: true }));
    void store.refreshVideo().finally(() => setChecked(true));
    flows.music("get", id).then(clip => setMusic(!!clip), () => undefined);
    return store.subscribe(() => { if (store.id !== id) close(); });
  }, []);

  const name = project?.name || profile?.facts.user || tr("Card");
  const signed = !!video || !!project?.card.sticker?.enabled;
  const kind = video ? "png" : format;
  const code = signed && !video ? PLACES[corner] : "";
  const settled = checked && !videoFailed && (!id || !!md5 && !dirty);
  const draw = async (as: api.ShareKind, at = "") =>
    api.draw({ ...id ? { id, base: await savedDesign(store, id) } : {}, kind: as, name, ...at ? { code: at } : {} });
  const picture = useAhead(settled && way === "show" ? `${kind}:${code}:${md5}:${video?.revision ?? ""}` : null, () => draw(kind, code));

  const tradable = !!id;
  const trade = useAhead(settled && way === "trade" && id ? `trade:${md5}` : null, async () => {
    await savedDesign(store, id!);
    const made = await cardfile.make(id!, name);
    if (made.ok) {
      const { plate, ink } = project!.card.palette;
      const png = await drawKey({ card: stage.current?.querySelector("canvas") ?? null, qr: made.qr, name, by: made.by, plate, ink }).catch(() => null);
      if (png) await cardfile.keyPicture(png).catch(() => undefined);
    }
    return made;
  });
  const made = way === "trade" ? trade.value : undefined;
  const ahead = way === "show" ? picture : trade;
  const waiting = ahead.value === undefined && ahead.error === undefined;
  // a new choice makes a new file, so what was said about the last one goes
  useEffect(() => setSaid(null), [way, kind, code]);

  async function act(what: string, run: () => Promise<string>) {
    if (busy) return;
    setBusy(what); setSaid(null);
    try {
      const text = await run();
      if (text) setSaid({ text });
    } catch (error) {
      setSaid({ text: refusal(error, pictures), bad: true });
    } finally { setBusy(""); }
  }
  const send = (as: "copy" | "save") => act(as, async () => {
    if (way === "trade") {
      if (!(await trade.get()).ok) return ""; // the checks below say why
      if (as === "save") return tr("Saved to %1, with its key beside it.", (await cardfile.save()).shown);
      await cardfile.copy();
      return tr("Both files copied. Paste them into the chat together.");
    }
    const { token } = await picture.get();
    if (as === "save") return tr("Saved to %1", (await api.save(token)).shown);
    await api.copy(token);
    if (signed) return kind === "gif" ? tr("GIF file copied. Send it as an attachment to keep the card playable.") : tr("PNG file copied. Send it as an attachment to keep the card playable.");
    return kind === "gif" ? tr("GIF copied. It moves in chat and opens as a still in Binder.") : tr("Picture copied. Send the original without resizing it.");
  });
  const other = (as: "card" | "sticker", job: "copy" | "save") => () => act(`${as}:${job}`, async () => {
    const { token } = await draw(as);
    if (job === "save") return tr("Saved to %1", (await api.save(token)).shown);
    await api.copy(token);
    return tr("Copied");
  });

  const source: CardSource = id && project ? { kind: "design", projectId: id, project, face, video: video && {
    cover: `studio://video/cover/${id}.png?v=${video.revision}`, width: video.width, height: video.height } } : faceOf(profile, null, null).source;
  const drawn = way === "show" ? picture.value : undefined;
  const failed = made && !made.ok ? made.error : ahead.error !== undefined ? refusal(ahead.error, pictures) : "";
  const both = way === "trade";
  const inside = !project ? "" : video ? tr("Your video and its sound go with it.") : music ? tr("Your song goes with it.") : "";

  return <FlowDialog title={tr("Share your card")} close={close} wide footer={<Button variant="ghost-muted" onClick={close}>{tr("Close")}</Button>}>
    <div className="share">
      <figure className="share-stage" ref={stage}>
        {drawn?.url && (kind !== "gif" || !reduced)
          ? <img src={drawn.url} alt={tr("The picture your friends get")} />
          : (id ? project : profile) && <CardCanvas className="share-card" source={source} profile={profile} playing={!reduced && kind !== "png" || both && !reduced} />}
        <figcaption aria-live="polite">{waiting && !videoFailed ? <><SpinnerGapIcon className="flow-spin" aria-hidden="true" />{both ? tr("Checking and sealing the card…") : kind === "gif" ? tr("Drawing the moving card, a few seconds") : tr("Drawing the card")}</>
          : drawn ? <>{tr("The picture your friends get")} · {size(drawn.bytes)}</> : both && made?.ok ? tr("The card your friends get") : null}</figcaption>
      </figure>
      <div className="share-side">
        {tradable && <div className="share-ways" role="radiogroup" aria-label={tr("How to share")}>
          <Pick icon={ImageSquareIcon} title={tr("Show it")} detail={tr("One picture that a chat displays")} on={!both} choose={() => setWay("show")} />
          <Pick icon={HandshakeIcon} title={tr("Trade the design")} detail={tr("The card itself, to wear and to change")} on={both} choose={() => setWay("trade")} />
        </div>}

        {!both ? <>
          {!video && <Segmented<"gif" | "png"> label={tr("Format")} value={format} options={[["gif", tr("Moving GIF")], ["png", tr("Still PNG")]]} onChange={setFormat} />}
          <p>{video ? tr("Friends see the thumbnail in the chat. In their Binder the video plays, with its sound.")
            : signed ? tr("Friends see it in the chat. In their Binder they can play with it and compare PCs.")
              : tr("Friends see it in the chat and can keep it in their Binder as a picture.")} {inside}</p>
          <p className="share-note">{tr("It carries your name and your PC's specs.")}</p>
          {signed && !video && <div className="flow-setting"><div><h3>{tr("Code")}</h3><p>{tr("Friends' Binders read the card from it.")}</p></div>
            <Segmented<Corner> label={tr("Code")} value={corner} options={[["tl", tr("Top left")], ["bl", tr("Bottom left")], ["br", tr("Bottom right")]]}
              onChange={next => { setCorner(next); localStorage.setItem(cornerKey, next); }} /></div>}
        </> : <>
          <p>{project && hasCode(project) ? tr("This card has QML of its own, so friends get it to play and not as a design to change.")
            : tr("Friends get the design itself. They can put it on their own card and change their copy.")} {inside}</p>
          <ul className="share-files">
            <li><FileIcon weight="fill" aria-hidden="true" /><span dir="ltr">{made?.name || `${name}.ryocard`}</span><small>{tr("the card, sealed")}</small></li>
            <li><KeyIcon weight="fill" aria-hidden="true" /><span dir="ltr">{(made?.name || `${name}.ryocard`).replace(/\.ryocard$/, "-key.png")}</span><small>{tr("the key that opens it")}</small></li>
          </ul>
          <p className="share-note">{made?.by ? tr("Anyone who has both files can open the card. It says “Design by %1”.", made.by) : tr("Anyone who has both files can open the card.")}</p>
        </>}

        <div className="flow-actions">
          <Button disabled={!settled || !!busy || !!failed} aria-busy={busy === "copy"} onClick={() => void send("copy")}>
            {busy === "copy" ? <SpinnerGapIcon className="flow-spin" /> : <CopyIcon />}{both ? tr("Copy both files") : tr("Copy")}</Button>
          <Button variant="outline" disabled={!settled || !!busy || !!failed} aria-busy={busy === "save"} onClick={() => void send("save")}>
            {busy === "save" ? <SpinnerGapIcon className="flow-spin" /> : <DownloadSimpleIcon />}{both ? tr("Save both files") : tr("Save")}</Button>
          {failed && <Button variant="outline" disabled={!!busy} onClick={ahead.retry}>{tr("Retry")}</Button>}
        </div>
        {videoFailed ? <p role="alert">{tr("The saved video could not be verified. Choose a replacement before sharing.")}</p>
          : failed ? <p role="alert">{failed}</p>
            : said && <p role={said.bad ? "alert" : "status"} className={said.bad ? undefined : "share-said"}>{said.text}</p>}
        {!!drawn?.problems.length && <ul>{drawn.problems.map(({ layer, problem }, n) => <li key={n}>{layer ? tr("%1: %2", layer, tr(problem)) : tr(problem)}</li>)}</ul>}
        {!!made?.checks.length && (made.ok ? <details className="flow-fold"><summary>{tr("What your friend will see")}</summary><Checks checks={made.checks} /></details> : <Checks checks={made.checks} />)}

        {id && <details className="flow-fold"><summary>{tr("Other files")}</summary>
          <Row title={tr("Editable copy")} detail={tr("Every layer and picture of this design, without its song or video. For a backup or another PC of yours.")}>
            <Button size="compact" variant="outline" disabled={!!busy} onClick={() => void act("project", async () => { await savedDesign(store, id); return tr("Saved to %1", (await flows.exportProject(id, name)).shown); })}>{tr("Save")}</Button>
          </Row>
          {both && made?.ok && <Row title={tr("Key as text")} detail={tr("For a chat that shrinks pictures. It opens the card just like the key picture.")}>
            <Button size="compact" variant="outline" disabled={!!busy} onClick={() => void act("key", async () => { await cardfile.copyKey(); return tr("Key text copied"); })}>{tr("Copy")}</Button></Row>}
          {signed && !video && <>
            <Row title=".ryokucard" detail={tr("The playable card as a file, for chats that re-draw pictures.")}>
              <Button size="compact" variant="outline" disabled={!settled || !!busy} onClick={other("card", "copy")}>{tr("Copy")}</Button>
              <Button size="compact" variant="outline" disabled={!settled || !!busy} onClick={other("card", "save")}>{tr("Save")}</Button></Row>
            <Row title={tr("Sticker only")} detail={tr("Just the code with your name and specs, to put on another picture.")}>
              <Button size="compact" variant="outline" disabled={!settled || !!busy} onClick={other("sticker", "copy")}>{tr("Copy")}</Button>
              <Button size="compact" variant="outline" disabled={!settled || !!busy} onClick={other("sticker", "save")}>{tr("Save")}</Button></Row>
          </>}
        </details>}
      </div>
    </div>
  </FlowDialog>;
}
