// A friend's card that came as a picture (Binder.qml's detail): what the picture shows, played when
// it was signed with its scene, the machine it belongs to, and how that compares with this one.
import { ArrowClockwiseIcon, CaretLeftIcon, CaretRightIcon, FlipHorizontalIcon, PauseIcon, PlayIcon } from "@phosphor-icons/react";
import { useState } from "react";
import { IconButton } from "../../editor/controls.tsx";
import { CardCanvas } from "../../render/core/canvas.tsx";
import { scenes } from "../../render/scenes/registry.ts";
import * as api from "../../shared/api/flows.ts";
import { tr } from "../../shared/i18n.ts";
import { tierName } from "../../shared/rarity.ts";
import { ask } from "../../shell/dialogs.tsx";
import { useLook } from "../../shell/look.ts";
import { Button } from "../../ui/button.tsx";
import { Certificate, Compare, rarity, verification, verifiedBadge } from "./details.tsx";
import { BinderMedia, verifiedMedia } from "./media.tsx";
import type { CardProps } from "./sealed.tsx";

export function Print({ entry, note, arrived, busy, change, remove, back }: CardProps) {
  const [print, setPrint] = useState(!!entry.printRev);
  const [playing, setPlaying] = useState(true);
  const [turned, setTurned] = useState(false);
  const [replay, setReplay] = useState(0);
  const [videoOpen, setVideoOpen] = useState(false);
  const reduced = !!useLook()?.reduceMotion;
  const video = print && verifiedMedia(entry, "video");
  const motion = print && !!entry.scene && !video;
  const badge = print ? entry.scenePin : verifiedBadge(entry);
  const preset = entry.scene?.preset;
  const missing = !!preset && preset !== "print" && !scenes[preset];
  const rank = rarity(entry);
  const prints = entry.editions ?? [], total = prints.length, index = prints.indexOf(entry.printRev ?? "");
  const moving = motion && playing && !turned && !reduced;
  const source = print ? entry : { ...entry, printRev: undefined, scene: undefined, scenePin: undefined };
  const choosePrint = (step: number, discard = false) => void change(async () => {
    if (discard && await ask({ title: tr("Remove this print?"), body: tr("Your friend's other prints and their signed card stay in your binder."), actions: [tr("Remove print"), tr("Cancel")] }) !== 0) return;
    await api.edition(entry.id, prints[(index + step + total) % total], discard ? entry.printRev : undefined);
    if (discard) return tr("Print removed");
  });
  const usePicture = () => void change(async () => {
    await api.usePicture(entry.id);
    return tr("Your card uses their picture. Your words and machine stay yours.");
  });

  return <section className="flow-place binder-one" aria-label={entry.name}>
    <Button className="binder-back" variant="ghost-muted" size="compact" autoFocus onClick={back}><CaretLeftIcon className="rs-flip" />{tr("All cards")}</Button>
    <div className="binder-stage" data-arrived={arrived > 0 || undefined}>
      <div className="binder-card" hidden={videoOpen} aria-label={entry.name}>
        <CardCanvas className="flow-sample-card" source={{ kind: "print", entry: source }} turn={turned ? 1 : 0} replay={replay} playing={moving} interactive={moving} sceneKeys bleed />
      </div>
      <div className="flow-actions">
        {motion && !reduced && <>
          <Button size="sm" variant="ghost-muted" disabled={turned} onClick={() => setPlaying(!playing)}>{playing ? <PauseIcon /> : <PlayIcon />}{playing ? tr("Pause") : tr("Play")}</Button>
          <Button size="sm" variant="ghost-muted" onClick={() => { setReplay(replay + 1); setTurned(false); setPlaying(true); }}><ArrowClockwiseIcon />{tr("Replay")}</Button>
        </>}
        {!videoOpen && print && !!entry.scene?.sticker && <Button size="sm" variant="ghost-muted" onClick={() => setTurned(!turned)}><FlipHorizontalIcon />{turned ? tr("Front") : tr("Back")}</Button>}
        {video && <BinderMedia key={entry.videoRev} kind="video" entry={entry} rewind={replay} showVideo={setVideoOpen} />}
        {print && !video && verifiedMedia(entry, "music") && <BinderMedia key={entry.musicRev} kind="music" entry={entry} paused={!playing || turned} rewind={replay} />}
      </div>
      {missing ? <p>{tr("This file contains a scene, but the 3D renderer is unavailable. Showing a still preview.")}</p>
        : motion && !reduced && preset !== "print" && <p>{tr("Drag to rotate, scroll to zoom, or use the arrow keys.")}</p>}
      {print && total > 1 && <div className="flow-actions">
        <IconButton icon={CaretLeftIcon} label={tr("Previous")} disabled={busy} onClick={() => choosePrint(-1)} />
        <output>{tr("Print %1 of %2", index + 1, total)}</output>
        <IconButton icon={CaretRightIcon} label={tr("Next print")} disabled={busy} onClick={() => choosePrint(1)} />
        <Button size="compact" variant="ghost-muted" disabled={busy} onClick={() => choosePrint(1, true)}>{tr("Remove this print")}</Button>
      </div>}
    </div>
    <div className="binder-about">
      {note && <p role="status" className="binder-note">{note}</p>}
      <h1>{entry.name}</h1>
      {print && entry.sceneCreator && entry.sceneCreator !== entry.name && <p className="binder-by">{tr("Original by %1", entry.sceneCreator)}</p>}
      <p><strong>{tr("%1 · %2 pts", tierName(rank.tier), rank.points)}</strong></p>
      <p>{verification(entry, print)}</p>
      {badge && <Certificate badge={badge} />}
      <Compare entry={entry} />
      <p>{tr("This is a picture of their card. To wear the design or change it, ask them to share it with Trade the design.")}</p>
      <div className="flow-actions">
        {["custom", "gallery"].includes(entry.hero?.kind) && <Button size="compact" variant="outline" disabled={busy} onClick={usePicture}>{tr("Use their picture")}</Button>}
        {entry.printRev && <Button size="compact" variant="outline" onClick={() => { setPrint(!print); setTurned(false); setVideoOpen(false); }}>
          {print ? tr("Show classic card") : entry.scene ? tr("Play shared card") : tr("Show shared picture")}</Button>}
      </div>
      <footer><small>{tr("Added %1", new Date(entry.added).toLocaleDateString())}</small>
        <Button variant="ghost-destructive" size="compact" disabled={busy} onClick={remove}>{tr("Remove")}</Button></footer>
    </div>
  </section>;
}
