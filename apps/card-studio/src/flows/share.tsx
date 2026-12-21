// ShareDialog.qml, ShareImages.qml and CardShare.qml at 3dd4b8264. A hosted action needs its
// own consent every time. A local failure offers Retry, but never an automatic render.
import * as Studio from "@hub/studio/editor/Studio.js";
import { useEffect, useState, useSyncExternalStore } from "react";
import * as api from "../shared/api/flows.ts";
import { StudioError } from "../shared/bridge.ts";
import { tr } from "../shared/i18n.ts";
import { navigate } from "../shell/router.ts";
import type { EditorStore } from "../store/store.ts";
import { Button } from "../ui/button.tsx";
import { requestEditable } from "./archive.ts";
import { savedDesign } from "./design-project.ts";
import { FlowDialog, show } from "./host.tsx";
import { videoFacts } from "./media-controls.tsx";
import { openMusic } from "./music/index.tsx";
import { openVideo } from "./video/index.tsx";

type Job = { kind: api.ShareKind; way: "copy" | "save"; linked?: boolean };

export function shareResult(job: Job, signed: boolean, path: string) {
  if (job.way === "save") return tr("Saved to %1", path);
  if (job.linked) return job.kind === "gif" ? tr("Linked GIF copied. Friends can paste it into Binder to play.") : tr("Linked PNG copied. Friends can paste it into Binder to play.");
  if (job.kind === "card") return tr("Playable file copied. Send it as an attachment. Your friend can choose Open a card in Binder.");
  if (signed && job.kind !== "sticker") return job.kind === "gif" ? tr("GIF file copied. Send it as an attachment to keep the card playable.") : tr("PNG file copied. Send it as an attachment to keep the card playable.");
  return job.kind === "gif" ? tr("GIF copied. It moves in chat and opens as a still in Binder.") : tr("Picture copied. Send the original without resizing it.");
}

export function openShare(store: EditorStore) {
  const id = store.id;
  if (id) show(close => <Share store={store} id={id} close={close} />);
}

function Share({ store, id, close }: { store: EditorStore; id: string; close(): void }) {
  const [advanced, setAdvanced] = useState(false);
  const [job, setJob] = useState<Job | null>(null);
  const [retry, setRetry] = useState<Job | null>(null);
  const [consent, setConsent] = useState<Job | null>(null);
  const [message, setMessage] = useState("");
  const [error, setError] = useState("");
  const [problems, setProblems] = useState<api.Shared["problems"]>([]);
  const [clip, setClip] = useState(0);
  const [checking, setChecking] = useState(true);
  const [handingOff, setHandingOff] = useState(false);
  const project = useSyncExternalStore(store.subscribe, () => store.project);
  const video = useSyncExternalStore(store.subscribe, () => store.video);
  const videoFailed = useSyncExternalStore(store.subscribe, () => store.videoFailed);
  const free = !!video || !!project?.card.sticker?.enabled;
  const budget = Studio.budget(project);
  const busy = !!job || handingOff;
  const disabled = busy || checking || videoFailed || !!consent;
  const back = () => openShare(store);
  useEffect(() => {
    let live = true;
    void store.refreshVideo().finally(() => { if (live) setChecking(false); });
    void api.music("get", id).then(track => { if (live) setClip(track?.durationMs ?? 0); }, () => undefined);
    const unsubscribe = store.subscribe(() => { if (store.id !== id) close(); });
    return () => { live = false; unsubscribe(); };
  }, [id]);

  async function send(next: Job) {
    if (busy) return;
    setConsent(null);
    setJob(next); setRetry(null); setError(""); setProblems([]); setMessage("");
    try {
      const base = await savedDesign(store, id);
      await store.refreshVideo();
      if (store.videoFailed) throw new Error(tr("The saved video could not be verified. Choose a replacement before sharing."));
      if (store.video?.revision !== video?.revision) throw new Error(tr("The video changed. Share the card again."));
      const result = await api.share(id, base, next.kind, next.way, next.linked);
      setMessage(shareResult(next, free, result.shown));
      setProblems(result.problems);
    } catch (error) {
      setError(next.linked && error instanceof StudioError && error.kind === "timeout"
        ? tr("Card Studio stopped waiting. The card may still have been sent.") : (error as Error).message);
      if (!next.linked) setRetry(next);
    } finally { setJob(null); }
  }
  const way = (kind: api.ShareKind, title: string, detail: string, linked = false) => <div className="flow-setting">
    <div><h3>{title}</h3><p>{detail}</p></div>
    <div className="flow-actions">{(["copy", "save"] as const).map(way => {
      const next = { kind, way, linked };
      return <Button key={way} size="compact" variant={way === "copy" && !linked && kind !== "sticker" ? "default" : "outline"} disabled={disabled}
        aria-label={way === "copy" ? tr("Copy: %1", title) : tr("Save: %1", title)} onClick={() => linked ? setConsent(next) : void send(next)}>
        {way === "copy" ? tr("Copy") : tr("Save")}</Button>;
    })}</div>
  </div>;
  const closeButton = <Button variant="ghost-muted" disabled={busy} onClick={close}>{tr("Close")}</Button>;
  return <FlowDialog title={tr("Share your card")} close={close} locked={busy} footer={closeButton}>
    {consent ? <section className="flow-selection">
      <h2>{tr("Host this card on Ryoku?")}</h2>
      <p>{tr("Ryoku will host this card, including your profile and machine specs, for 30 days. Anyone with the image can play it in Binder. Uploads require a team badge or an Ember subscription.")}</p>
      <div className="flow-actions">
        <Button onClick={() => void send(consent)}>{consent.way === "copy" ? tr("Upload and copy") : tr("Upload and save")}</Button>
        <Button variant="ghost-muted" onClick={() => setConsent(null)}>{tr("Cancel")}</Button>
      </div>
    </section> : <>
      <section>
        {way("png", tr("Share PNG"), video ? tr("Thumbnail in chat · Play video in Binder") : tr("Still picture in chat"))}
        {!video && way("gif", tr("Share GIF"), tr("Animated loop in chat"))}
      </section>
      <p>{video ? tr("Send the original PNG as a file. It includes your video, its sound, your profile and machine specs. A screenshot or a compressed preview loses playback.")
        : free ? tr("Send the original as an attachment. Both files include your profile, machine specs and any music clip. Binder verifies the signature, keeps your creator credit and lets friends tap to listen.")
        : tr("Both include your profile and machine specs. Friends can paste the picture into Binder to collect your classic card.")}</p>
      {!video && <div className="flow-actions"><label>{tr("Motion budget")} <meter aria-label={tr("Motion budget")} min={0} max={1} value={Math.min(1, budget.fraction)} /></label>
        <output>{tr("%1%", Math.round(budget.fraction * 100))}</output></div>}
      {job && <p role="status">{job.kind === "gif" ? tr("Drawing the moving card, a few seconds") : tr("Drawing the card")}</p>}
      {error && <p role="alert">{error}</p>}
      {videoFailed && <p role="alert">{tr("The saved video could not be verified. Choose a replacement before sharing.")}</p>}
      {message && <p role="status">{message}</p>}
      {problems.length > 0 && <ul>{problems.map(({ layer, problem }, n) => <li key={n}>{layer ? tr("%1: %2", layer, tr(problem)) : tr(problem)}</li>)}</ul>}
      {retry && <Button size="compact" variant="ghost-muted" disabled={disabled} onClick={() => void send(retry)}>{tr("Retry")}</Button>}
      <section>
        <div className="flow-setting"><div><h3>{video ? tr("Video · %1 s", (video.durationMs / 1000).toFixed(1)) : tr("Video")}</h3>
          <p>{video ? videoFacts(video) : tr("Choose a clip up to 60 seconds and pick its thumbnail.")}</p></div>
          <Button size="compact" variant="outline" disabled={busy || checking || !!store.readOnly} onClick={() => openVideo(store, back)}>{video ? tr("Edit video") : tr("Add video")}</Button>
        </div>
        {!video && <div className="flow-setting"><div><h3>{clip ? tr("Music · %1 s", (clip / 1000).toFixed(1)) : tr("Music")}</h3>
          <p>{!free ? tr("Switch to Free canvas to share audio.") : clip ? tr("Signed PNGs and GIFs include this clip for playback in Binder.") : tr("Add a 5–60 second clip for friends to play in Binder.")}</p></div>
          <Button size="compact" variant="outline" disabled={busy || checking} onClick={() => openMusic(store, back)}>{clip ? tr("Listen or edit") : tr("Add music")}</Button>
        </div>}
      </section>
      {!video && <Button size="compact" variant="ghost-muted" disabled={busy} aria-expanded={advanced} onClick={() => setAdvanced(!advanced)}>{tr("Advanced")}</Button>}
      {!video && advanced && <>
        {free && <>
          <section>
            {way("png", tr("Hosted PNG"), tr("Let Binder retrieve custom artwork from a pasted sticker for 30 days."), true)}
            {way("gif", tr("Hosted GIF"), tr("The same hosted playback with a loop in chat."), true)}
            {way("sticker", tr("Legacy sticker"), tr("Carries identity and specs only. Use Share PNG or Share GIF above for playback."))}
          </section>
          <div className="flow-actions">
            <Button size="compact" variant="outline" disabled={disabled} onClick={() => void send({ kind: "card", way: "copy" })}>{tr("Copy .ryokucard")}</Button>
            <Button size="compact" variant="outline" disabled={disabled} onClick={() => void send({ kind: "card", way: "save" })}>{tr("Save .ryokucard")}</Button>
          </div>
        </>}
        <section>
          <div className="flow-setting"><div><h3>{tr("Editable project")}</h3>
            <p>{tr("Includes layers and source pictures. Send this only to someone you want to edit a copy.")}</p></div>
            <Button size="compact" variant="outline" disabled={busy} onClick={() => { requestEditable(); close(); navigate("import"); }}>{tr("Save project")}</Button>
          </div>
          <div className="flow-setting"><div><h3>{tr("Submit for review")}</h3>
            <p>{free ? tr("Review uses the classic layout. Share a picture to keep the free canvas. Friends need a sticker-aware Ryoku version.") : tr("A person looks at it first. Once approved it shows on your card in friends' binders.")}</p></div>
            <Button size="compact" variant="outline" disabled={busy} onClick={() => {
              setHandingOff(true); setError("");
              void savedDesign(store, id).then(() => { close(); navigate(`submit/${id}`); }, error => { setError(error.message); setHandingOff(false); });
            }}>{tr("Get it ready")}</Button>
          </div>
        </section>
      </>}
    </>}
  </FlowDialog>;
}
