// Binder.qml and BinderCard.qml at 3dd4b8264. A newly added card is re-read through cards list
// before display, so CardCanvas and the media buttons see the same verified print and revision.
import { ArrowClockwiseIcon, CaretLeftIcon, CaretRightIcon, PlayIcon, StackIcon } from "@phosphor-icons/react";
import { useEffect, useState, type KeyboardEvent } from "react";
import { IconButton } from "../editor/controls.tsx";
import { CardCanvas } from "../render/core/canvas.tsx";
import { scenes } from "../render/scenes/registry.ts";
import * as api from "../shared/api/flows.ts";
import { tr } from "../shared/i18n.ts";
import { ask } from "../shell/dialogs.tsx";
import { useLook } from "../shell/look.ts";
import { Button } from "../ui/button.tsx";
import { Certificate, Compare, checkLine, holderLine, rarity, verification, verifiedBadge } from "./binder-details.tsx";
import { BinderMedia, verifiedMedia } from "./binder-media.tsx";
import { FlowDialog, show } from "./host.tsx";

type Action = "file" | "paste";
export const openBinder = (action?: Action) => show(close => <Binder close={close} action={action} />);

function Binder({ close, action }: { close(): void; action?: Action }) {
  const [view, setView] = useState<api.Binder>();
  const [id, setId] = useState<string | null>(null);
  const [busy, setBusy] = useState(true);
  const [error, setError] = useState("");
  const [message, setMessage] = useState("");
  const list = async (refresh = false) => {
    const next = await api.cardList(refresh);
    next.cards.sort((a, b) => rarity(b).points - rarity(a).points || Date.parse(b.added) - Date.parse(a.added));
    setView(next);
    return next;
  };
  const add = async (action: Action) => {
    const file = action === "file" ? await api.choose("card", tr("Open a card")) : null;
    if (action === "file" && !file) return;
    const added = await api.addCard(file);
    const next = (await list()).cards.find(card => card.id === added.id);
    if (!next) throw new Error(tr("The card was added, but could not be displayed. Close the binder and open it again."));
    setId(added.id);
    setMessage(next.linkUnavailable ? tr("Saved the still picture. Try pasting again when online. After 30 days, ask for a new link or the .ryokucard file.")
      : !next.scene && next.sceneSticker ? tr("Added as a still picture. Ask for a new PNG or GIF from Share, or open the original .ryokucard file to play.") : tr("Added to your binder"));
  };
  const fail = (error: unknown) => setError((error as Error).message);
  useEffect(() => { void (action ? add(action).then(() => list()) : list()).catch(fail).finally(() => setBusy(false)); }, []);
  async function act(run: () => Promise<void>) {
    if (busy) return;
    setBusy(true); setError(""); setMessage("");
    try { await run(); } catch (error) { fail(error); } finally { setBusy(false); }
  }
  const selected = view?.cards.find(entry => entry.id === id);
  const prints = selected?.editions ?? [];
  const index = prints.indexOf(selected?.printRev ?? "");
  function choosePrint(step: number, discard = false) {
    if (!selected || prints.length < 2) return;
    void act(async () => {
      if (discard && await ask({ title: tr("Remove this print?"), body: tr("Your friend's other prints and their signed card stay in your binder."), actions: [tr("Remove print"), tr("Cancel")] }) !== 0) return;
      await api.edition(selected.id, prints[(index + step + prints.length) % prints.length], discard ? selected.printRev : undefined);
      await list();
      if (discard) setMessage(tr("Print removed"));
    });
  }
  function remove() {
    if (!selected) return;
    void act(async () => {
      const answer = await ask({ title: tr("Remove %1's card?", selected.name || tr("this")), body: prints.length > 1
        ? tr("All %1 prints from this friend will leave your binder.", prints.length)
        : tr("It leaves your binder. To have it again, ask them for their card picture."), actions: [tr("Remove card"), tr("Cancel")] });
      if (answer !== 0) return;
      await api.removeCard(selected.id);
      await list();
      setId(null);
      setMessage(tr("Card removed from your binder"));
    });
  }
  return <FlowDialog title={tr("Binder")} close={close} wide locked={busy} footer={
    <Button variant="ghost-muted" disabled={busy} onClick={close}>{tr("Close the binder")}</Button>}>
    <div className="flow-actions">
      {selected && <Button variant="ghost-muted" size="compact" disabled={busy} onClick={() => { setId(null); setMessage(""); }}>{tr("Back")}</Button>}
      <Button size="compact" disabled={busy} onClick={() => void act(() => add("paste"))}>{tr("Paste a card")}</Button>
      <Button variant="outline" size="compact" disabled={busy} onClick={() => void act(() => add("file"))}>{tr("Open a card")}</Button>
      <Button variant="ghost-muted" size="compact" disabled={busy} onClick={() => void act(async () => {
        const next = await list(true);
        setMessage(next.checked > (view?.checked ?? 0) || next.next <= next.checked ? tr("Binder refreshed")
          : tr("Cards update again after %1", new Date(next.next * 1000).toLocaleString()));
      })}>{tr("Refresh")}</Button>
    </div>
    {error && <p role="alert">{error}</p>}
    {message && <p role="status">{message}</p>}
    {!view && busy && <p role="status">{tr("Reading your binder…")}</p>}
    {view && !selected && <>
      {checkLine(view) && <p>{checkLine(view)}</p>}
      {holderLine(view) && <p>{holderLine(view)}</p>}
      {view.cards.length === 0 ? <div className="flow-empty"><StackIcon aria-hidden="true" /><h3>{tr("A place for your friends' cards")}</h3>
        <p>{tr("Paste or open a friend’s original PNG or GIF to play it here. Older .ryokucard files still work.")}</p></div>
        : <div className="flow-projects">{view.cards.map(entry => {
          const rank = rarity(entry);
          return <button key={entry.id} type="button" className="flow-tile" data-sleeve={!!entry.sceneSticker || undefined}
            aria-label={tr("Open %1", entry.name)} disabled={busy} onClick={() => { setId(entry.id); setMessage(""); }}>
            <span className="flow-project-image"><CardCanvas className="flow-thumb-card" source={{ kind: "print", entry }} seconds={0} />
              {(entry.scene || entry.videoRev) && <PlayIcon className="flow-tile-mark" aria-hidden="true" />}</span>
            <span>{entry.name}</span><span>{tr("%1 · %2 pts", tr(rank.tier.name), rank.points)}</span>
          </button>;
        })}</div>}
    </>}
    {selected && <Detail key={`${selected.id}:${selected.printRev}`} entry={selected} busy={busy} index={index} choosePrint={choosePrint} remove={remove}
      usePicture={() => void act(async () => { await api.usePicture(selected.id); setMessage(tr("Your card uses their picture. Your words and machine stay yours.")); })} />}
    <p>{tr("Traded cards stay in your binder. They cannot be copied, saved or shared as your own.")}</p>
  </FlowDialog>;
}

function Detail({ entry, busy, choosePrint, index, remove, usePicture }: {
  entry: api.Received; busy: boolean; index: number; choosePrint(step: number, discard?: boolean): void; remove(): void; usePicture(): void;
}) {
  const [print, setPrint] = useState(!!entry.printRev);
  const [playing, setPlaying] = useState(true);
  const [back, setBack] = useState(false);
  const [replay, setReplay] = useState(0);
  const [orbit, setOrbit] = useState({ yaw: 0, pitch: 0 });
  const [certificate, setCertificate] = useState(false);
  const [compare, setCompare] = useState(false);
  const [videoOpen, setVideoOpen] = useState(false);
  const reduced = !!useLook()?.reduceMotion;
  const video = print && verifiedMedia(entry, "video");
  const motion = print && !!entry.scene && !video;
  const sticker = print && !!entry.scene?.sticker;
  const badge = print ? entry.scenePin : verifiedBadge(entry);
  const preset = entry.scene?.preset;
  const missing = !!preset && preset !== "print" && !scenes[preset];
  const rank = rarity(entry);
  const total = entry.editions?.length ?? 0;
  const source = print ? { ...entry, scene: entry.scene && { ...entry.scene, yaw: entry.scene.yaw + orbit.yaw, pitch: entry.scene.pitch + orbit.pitch } }
    : { ...entry, printRev: undefined, scene: undefined, scenePin: undefined };
  const turnScene = (event: KeyboardEvent) => {
    if (!motion || !playing || back || reduced || missing || event.target instanceof HTMLButtonElement) return;
    const yaw = event.key === "ArrowLeft" ? -12 : event.key === "ArrowRight" ? 12 : 0;
    const pitch = event.key === "ArrowUp" ? 8 : event.key === "ArrowDown" ? -8 : 0;
    if (yaw || pitch) {
      event.preventDefault();
      setOrbit({ yaw: orbit.yaw + yaw, pitch: Math.max(-60, Math.min(60, orbit.pitch + pitch)) });
    }
  };
  return <div className="flow-detail">
    <div className="flow-binder-stage">
      <div className="flow-binder-card" hidden={videoOpen} tabIndex={motion && !reduced ? 0 : undefined} aria-label={entry.name} onKeyDown={turnScene}>
        <CardCanvas key={replay} className="flow-sample-card" source={{ kind: "print", entry: source }} turn={back ? 1 : 0}
          playing={motion && playing && !back && !reduced} interactive={motion && playing && !back && !reduced} />
      </div>
      <div className="flow-actions">
        {!videoOpen && sticker && <Button size="compact" variant="outline" onClick={() => setBack(!back)}>{back ? tr("Front") : tr("Back of card")}</Button>}
        {motion && !reduced && <>
          <Button size="compact" variant="ghost-muted" disabled={back} onClick={() => setPlaying(!playing)}>{playing ? tr("Pause") : tr("Play")}</Button>
          <IconButton icon={ArrowClockwiseIcon} label={tr("Replay")} onClick={() => { setReplay(replay + 1); setOrbit({ yaw: 0, pitch: 0 }); setBack(false); setPlaying(true); }} />
        </>}
        {video && <BinderMedia key={entry.videoRev} kind="video" entry={entry} rewind={replay} showVideo={setVideoOpen} />}
        {print && !video && verifiedMedia(entry, "music") && <BinderMedia key={entry.musicRev} kind="music" entry={entry} paused={!playing || back} rewind={replay} />}
      </div>
      {missing ? <p>{tr("This file contains a scene, but the 3D renderer is unavailable. Showing a still preview.")}</p>
        : motion && preset !== "print" && <p>{preset === "dragon" ? tr("Drag sideways to circle the dragon. Drag vertically to switch between side and overhead views. You can also use the arrow keys.")
          : tr("Drag to rotate, scroll to zoom, or use the arrow keys.")}</p>}
    </div>
    <div className="flow-detail-info">
      <h2>{entry.name}</h2>
      {print && entry.sceneCreator && <p>{tr("Original by %1", entry.sceneCreator)}</p>}
      <p>{tr("Traded card · added %1", new Date(entry.added).toLocaleDateString())}</p>
      <p>{verification(entry, print)}</p>
      {entry.designError && <p role="alert">{entry.designError}</p>}
      <div className="flow-actions">
        {badge && <Button size="compact" variant="outline" aria-expanded={certificate} onClick={() => setCertificate(!certificate)}>{tr("View certificate")}</Button>}
        {entry.printRev && entry.signed && <Button size="compact" variant="outline" onClick={() => { setPrint(!print); setBack(false); setVideoOpen(false); setCertificate(false); }}>
          {print ? entry.publication ? tr("Show reviewed card") : tr("Show classic card") : entry.scene ? tr("Play shared card")
            : total > 1 ? tr("Show shared prints (%1)", total) : tr("Show shared picture")}</Button>}
      </div>
      {certificate && badge && <Certificate badge={badge} close={() => setCertificate(false)} />}
      {print && total > 1 && <div className="flow-actions">
        <IconButton icon={CaretLeftIcon} label={tr("Previous")} disabled={busy} onClick={() => choosePrint(-1)} />
        <output>{tr("Print %1 of %2", index + 1, total)}</output>
        <IconButton icon={CaretRightIcon} label={tr("Next print")} disabled={busy} onClick={() => choosePrint(1)} />
        <Button size="compact" variant="ghost-muted" disabled={busy} onClick={() => choosePrint(1, true)}>{tr("Remove this print")}</Button>
      </div>}
      <p>{tr("%1 · %2 pts", tr(rank.tier.name), rank.points)}</p>
      <div className="flow-actions">
        <Button size="compact" variant="outline" aria-expanded={compare} onClick={() => setCompare(!compare)}>{tr("Compare")}</Button>
        {["custom", "gallery"].includes(entry.hero?.kind) && <Button size="compact" variant="outline" disabled={busy} onClick={usePicture}>{tr("Use their picture")}</Button>}
        <Button size="compact" variant="ghost-muted" disabled={busy} onClick={remove}>{tr("Remove")}</Button>
      </div>
      {compare && <Compare entry={entry} />}
    </div>
  </div>;
}
