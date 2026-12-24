// VideoDialog.qml at 3dd4b8264. Go compresses the chosen file; only the resulting private preview
// or verified saved clip reaches the player. Choosing a frame does not edit project.json.
import { PauseIcon, PlayIcon } from "@phosphor-icons/react";
import { useEffect, useRef, useState } from "react";
import { IconButton } from "../../editor/controls.tsx";
import { update } from "../../editor/session.ts";
import * as api from "../../shared/api/flows.ts";
import { tr } from "../../shared/i18n.ts";
import { toast } from "../../shell/toasts.tsx";
import type { EditorStore } from "../../store/store.ts";
import { Button } from "../../ui/button.tsx";
import { FlowDialog, show } from "../host.tsx";
import { TimeControl, videoFacts } from "../media-controls.tsx";
import { clock, mediaJob } from "../media-job.ts";

let current: { finish(): Promise<void> } | null = null;
export const finish = (): Promise<void> => current?.finish() ?? Promise.resolve();
export const videoOpen = () => !!current;

export function openVideo(store: EditorStore, file?: string) {
  const id = store.id;
  if (!id || current) return;
  let element: HTMLVideoElement | null = null;
  const job = mediaJob(revision => api.video("cancel", id, { revision }), () => { detach(); current = null; });
  const close = () => {
    element?.pause();
    return job.finish();
  };
  const leave = () => void close().catch(error => toast(error.message, { error: true }));
  const detach = show(() => <VideoDialog store={store} id={id} job={job} leave={leave} dropped={file} bind={video => { element = video; }} />,
    () => { if (!job.closing) void close().catch(error => toast(error.message, { error: true })); });
  current = { finish: close };
}

function VideoDialog({ store, id, job, leave, dropped, bind }: {
  store: EditorStore; id: string; job: ReturnType<typeof mediaJob>; leave(): void; dropped?: string; bind(video: HTMLVideoElement | null): void;
}) {
  const [clip, setClip] = useState<api.VideoClip | null>(null);
  const [draft, setDraft] = useState("");
  const [at, setAt] = useState(0);
  const [position, setPosition] = useState(0);
  const [ready, setReady] = useState(false);
  const [fallback, setFallback] = useState(false);
  const [posterReady, setPosterReady] = useState(false);
  const [playing, setPlaying] = useState(false);
  const [busy, setBusy] = useState("");
  const [message, setMessage] = useState("");
  const player = useRef<HTMLVideoElement | null>(null);
  const duration = clip?.durationMs ?? 0, last = Math.max(0, duration - 100);
  const playhead = playing ? position : at;
  const changed = !!draft || at !== (clip?.posterMs ?? 0);
  const saving = busy === "set" || busy === "remove";
  const select = (next: number) => {
    const chosen = Math.min(last, Math.max(0, Math.round(next)));
    setAt(chosen);
    if (player.current) { player.current.pause(); if (ready) player.current.currentTime = chosen / 1000; }
  };
  const failed = () => { setFallback(true); setReady(false); setPlaying(false); setAt(clip?.posterMs ?? 0);
    setMessage(tr("Video preview unavailable. Check your media codecs or choose another file.")); };
  const toggle = () => {
    const video = player.current;
    if (!video || !ready) return;
    if (video.paused) { video.volume = .5; void video.play().catch(() => { if (!job.closing) failed(); }); }
    else select(video.currentTime * 1000);
  };
  async function run(action: "get" | "inspect" | "set" | "remove", given?: string) {
    if (busy || store.id !== id || job.closing) return;
    if (playing) select(playhead);
    setBusy(action);
    setMessage("");
    let written = false;
    try {
      await job.run(async () => {
        const file = action === "inspect" ? given ?? await api.choose("video", tr("Choose a video")) : undefined;
        if (action === "inspect" && (!file || job.closing)) return;
        if (action === "set" || action === "remove") {
          await store.flush();
          if (store.id !== id) return;
        }
        const answer = await api.video(action, id, { file: file ?? undefined, at, revision: clip?.revision });
        if (action === "inspect" || action === "set") job.preview(action === "inspect" ? answer?.revision ?? null : null);
        if (action === "set" || action === "remove") {
          written = true;
          if (store.id === id) { await store.refreshVideo(); update({ back: false }); }
        }
        if (job.closing || written) return;
        setClip(answer);
        setDraft(file?.split("/").pop() ?? "");
        setReady(false);
        setPosterReady(false);
        setFallback(false);
        setAt(answer?.posterMs ?? 0);
      });
    } catch (error) { setMessage((error as Error).message || tr("The video could not be opened.")); }
    finally { setBusy(""); }
    if (written && !job.closing) { if (action === "set") toast(tr("Video saved to this design.")); leave(); }
  }
  useEffect(() => {
    void run("get").then(() => { if (dropped) void run("inspect", dropped); });
    const unsubscribe = store.subscribe(() => {
      if (store.id !== id) void finish().catch(error => toast(error.message, { error: true }));
    });
    const stop = () => player.current?.pause();
    window.addEventListener("blur", stop);
    return () => { unsubscribe(); window.removeEventListener("blur", stop); stop(); };
  }, []);
  return <FlowDialog title={tr("Video card")} close={leave} locked={saving} footer={<>
    <Button variant="ghost-muted" disabled={saving} onClick={leave}>{changed ? tr("Cancel") : tr("Done")}</Button>
    {clip && <Button disabled={!!busy || playing || !changed || !(fallback ? posterReady : ready) || !!store.readOnly} onClick={() => void run("set")}>
      {draft ? tr("Save video") : tr("Save thumbnail")}</Button>}
  </>}>
    <div className="flow-setting"><div><h3>{busy === "inspect" ? tr("Compressing on this device…") : draft || (clip ? tr("Saved video") : tr("Choose a local video"))}</h3>
      <p>{clip && busy !== "inspect" ? videoFacts(clip) : tr("MP4, MOV or WebM · up to 60 seconds and 256 MiB")}</p></div>
      <Button variant={clip ? "outline" : "default"} size="compact" disabled={!!busy || !!store.readOnly} onClick={() => void run("inspect")}>
        {clip ? tr("Replace") : tr("Choose video")}</Button></div>
    {message && <p role="status">{message}</p>}
    {clip && <div className="flow-video-editor">
      <div className="flow-video-screen">
        {fallback ? <img src={clip.cover} alt={tr("Thumbnail")} onLoad={() => setPosterReady(true)} />
          : <video key={clip.clip} src={clip.clip} poster={clip.cover} preload="auto" playsInline aria-label={tr("Video preview")}
            ref={node => { player.current = node; bind(node); }} onLoadedMetadata={event => { event.currentTarget.currentTime = at / 1000; }}
            onLoadedData={() => setReady(true)} onPlay={() => setPlaying(true)} onPause={() => setPlaying(false)}
            onTimeUpdate={event => setPosition(event.currentTarget.currentTime * 1000)} onEnded={() => select(at)} onError={failed} />}
      </div>
      <div className="flow-video-tools"><h3>{tr("Thumbnail")}</h3>
        <div className="flow-actions"><IconButton label={playing ? tr("Pause video") : tr("Play video")} icon={playing ? PauseIcon : PlayIcon}
          disabled={!ready || !!busy} onClick={toggle} /><output dir="ltr">{tr("%1 / %2", clock(playhead), clock(duration))}</output></div>
        <TimeControl label={tr("Thumbnail time")} lower={tr("Back 0.1 seconds")} higher={tr("Forward 0.1 seconds")}
          max={last} value={playhead} disabled={!ready || !!busy} adjust={select} />
        <p>{fallback ? tr("Your saved PNG will use the frame shown.") : tr("Pause or drag to choose the thumbnail for your signed PNG.")}</p>
        {!draft && <Button size="compact" variant="outline" disabled={!!busy || !!store.readOnly} onClick={() => void run("remove")}>{tr("Remove video")}</Button>}
      </div>
    </div>}
    <p>{tr("Anyone with the original PNG can play the full clip in Binder. Removing the video restores your artwork and music.")}</p>
  </FlowDialog>;
}
