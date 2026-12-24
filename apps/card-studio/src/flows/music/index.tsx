// MusicDialog.qml and MusicWaveform.qml at 3dd4b8264. Audition is local; the revision handed back
// by inspect is the only preview this dialog may save or cancel.
import { PlayIcon, StopIcon } from "@phosphor-icons/react";
import { useEffect, useRef, useState } from "react";
import { IconButton } from "../../editor/controls.tsx";
import { setCard } from "../../editor/edits.ts";
import * as api from "../../shared/api/flows.ts";
import { tr } from "../../shared/i18n.ts";
import type { ProjectStore } from "../../shared/store.ts";
import { toast } from "../../shell/toasts.tsx";
import { Button } from "../../ui/button.tsx";
import { FlowDialog, show } from "../host.tsx";
import { TimeControl } from "../media-controls.tsx";
import { clock, cut, mediaJob } from "../media-job.ts";
import { Waveform } from "./waveform.tsx";

let current: { finish(): Promise<void> } | null = null;
export const finish = (): Promise<void> => current?.finish() ?? Promise.resolve();

export function openMusic(store: ProjectStore, file?: string) {
  const id = store.id;
  if (!id || current) return;
  let element: HTMLAudioElement | null = null;
  const job = mediaJob(revision => api.music("cancel", id, { revision }), () => { detach(); current = null; });
  const stopListening = () => element?.pause();
  const close = () => {
    stopListening();
    return job.finish();
  };
  const leave = () => void close().catch(error => toast(error.message, { error: true }));
  const detach = show(() => <MusicDialog store={store} id={id} job={job} leave={leave} dropped={file} bind={audio => { element = audio; }} />,
    () => { if (!job.closing) void close().catch(error => toast(error.message, { error: true })); });
  current = { finish: close };
}

function MusicDialog({ store, id, job, leave, dropped, bind }: {
  store: ProjectStore; id: string; job: ReturnType<typeof mediaJob>; leave(): void; dropped?: string; bind(audio: HTMLAudioElement | null): void;
}) {
  const [track, setTrack] = useState<api.Music | null>(null);
  const [song, setSong] = useState("");
  const [range, setRange] = useState({ start: 0, span: 0 });
  const [playhead, setPlayhead] = useState(-1);
  const [listening, setListening] = useState(false);
  const [ready, setReady] = useState(false);
  const [busy, setBusy] = useState("");
  const [message, setMessage] = useState("");
  const [free, setFree] = useState(!!store.project?.card.sticker?.enabled);
  const player = useRef<HTMLAudioElement | null>(null);
  const { start, span } = range, total = track?.durationMs ?? 0;
  const saving = busy === "set" || busy === "remove";
  const stop = () => { player.current?.pause(); setListening(false); setPlayhead(-1); };
  function load(answer: api.Music | null, name = "") {
    setReady(false);
    setTrack(answer);
    setSong(name);
    const total = answer?.durationMs ?? 0;
    setRange({ start: 0, span: name ? Math.min(15_000, total) : total });
  }
  async function run(action: "get" | "inspect" | "set" | "remove", given?: string) {
    if (busy || store.id !== id || job.closing) return;
    stop();
    setBusy(action);
    setMessage("");
    let written = false;
    try {
      await job.run(async () => {
        const file = action === "inspect" ? given ?? await api.choose("song", tr("Choose a song")) : undefined;
        if (action === "inspect" && (!file || job.closing)) return;
        if (action === "set" || action === "remove") {
          await store.flush();
          if (store.id !== id) return;
        }
        const answer = await api.music(action, id, { file: file ?? undefined, start, span, revision: track?.revision });
        if (action === "inspect" || action === "set") job.preview(action === "inspect" ? answer?.revision ?? null : null);
        if (job.closing) return;
        load(answer, file?.split("/").pop());
        written = action === "set";
      });
    } catch (error) { setMessage((error as Error).message || tr("The clip could not be opened.")); }
    finally { setBusy(""); }
    if (written && !job.closing) { toast(tr("Clip saved to this design.")); leave(); }
  }
  useEffect(() => {
    void run("get").then(() => { if (dropped) void run("inspect", dropped); });
    const unsubscribe = store.subscribe(() => {
      if (store.id !== id) void finish().catch(error => toast(error.message, { error: true }));
      else setFree(!!store.project?.card.sticker?.enabled);
    });
    window.addEventListener("blur", stop);
    return () => { unsubscribe(); window.removeEventListener("blur", stop); player.current?.pause(); };
  }, []);
  const adjust = (start: number, span: number) => { stop(); setRange(cut(total, start, span)); };
  const failed = () => { stop(); setReady(false); setMessage(tr("Audio preview unavailable. Try another song.")); };
  const audition = () => {
    const audio = player.current;
    if (!audio || !ready) return;
    audio.volume = .5;
    audio.currentTime = start / 1000;
    setListening(true);
    void audio.play().catch(() => { if (!audio.paused || !job.closing) failed(); });
  };
  function timing(label: string, value: number, min: number, max: number, apply: (at: number) => void) {
    return <div className="flow-timing"><span>{label}</span><TimeControl label={label} min={min} max={max} value={value} disabled={!!busy}
      lower={tr("Decrease %1 by 0.1 seconds", label)} higher={tr("Increase %1 by 0.1 seconds", label)} adjust={apply} /></div>;
  }
  return <FlowDialog title={tr("Music clip")} close={leave} locked={saving} footer={<>
    <Button variant="ghost-muted" disabled={saving} onClick={leave}>{song ? tr("Cancel") : tr("Done")}</Button>
    {song && <Button disabled={!!busy || !!store.readOnly} onClick={() => void run("set")}>{tr("Save clip")}</Button>}
  </>}>
    <div className="flow-setting"><div><h3>{song || (total ? tr("Saved clip") : tr("Choose a local track"))}</h3>
      <p>{song ? tr("Track length %1", clock(total)) : total ? tr("Choose the original song again to change the cut.")
        : tr("MP3, M4A, AAC, OGG, Opus, WAV or FLAC. 5 seconds to 10 minutes, up to 128 MiB.")}</p></div>
      <Button variant={total ? "outline" : "default"} size="compact" disabled={!!busy || !!store.readOnly} onClick={() => void run("inspect")}>
        {total ? tr("Change song") : tr("Choose song")}</Button></div>
    {message && <p role="status">{message}</p>}
    {track && <>
      <audio key={track.url} src={track.url} preload="auto" ref={node => { player.current = node; bind(node); }}
        onCanPlay={() => setReady(true)} onError={failed} onTimeUpdate={event => {
          if (!listening) return;
          const audio = event.currentTarget;
          if (audio.currentTime * 1000 >= start + span) audio.currentTime = start / 1000;
          setPlayhead(audio.currentTime * 1000);
        }} onEnded={event => { if (listening && !job.closing) {
          event.currentTarget.currentTime = start / 1000;
          void event.currentTarget.play().catch(failed);
        } }} />
      <div className="flow-actions">
        <IconButton label={listening ? tr("Stop preview") : tr("Loop selection")} icon={listening ? StopIcon : PlayIcon} disabled={!ready || !!busy}
          onClick={listening ? stop : audition} />
        <output dir="ltr">{tr("%1 – %2", clock(start), clock(start + span))}</output>
        <span>{tr("%1 s · ~%2 kB", (span / 1000).toFixed(1), Math.ceil(span * .0121))}</span>
      </div>
      <Waveform peaks={track.peaks} total={total} start={start} span={span} playhead={playhead} editable={!!song && !busy} move={adjust} />
      {song ? <>
        <p>{tr("Drag the selection or its edges. Use Start to jump across the track.")}</p>
        {timing(tr("Start"), start, 0, total - span, at => adjust(at, span))}
        {timing(tr("Length"), span, 5000, Math.min(60_000, total), length => adjust(start, length))}
      </> : <Button variant="outline" size="compact" disabled={!!busy || !!store.readOnly} onClick={() => void run("remove")}>{tr("Remove clip")}</Button>}
    </>}
    <p>{tr("Only this clip goes out with your card, not the whole song. Friends hear it when they open the card.")}</p>
    {!free && <Button variant="outline" size="compact" disabled={!!store.readOnly} onClick={() => store.change("free", p => setCard(p, {
      sticker: p.card.sticker.finish ? { enabled: true } : { enabled: true, finish: "orbit", back: true, x: .5, y: .5 },
    }))}>{tr("Switch to Free canvas")}</Button>}
  </FlowDialog>;
}
