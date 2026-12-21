// Depth from picture: DepthAssist.qml at 324f8fda8. The local models (Python, R16) cut the
// subject out by marks on the picture, or split it for parallax or a depth map; Lasso traces it by
// hand in Go, so it works without them. Each answer is one undo step through the store.
import { useEffect, useState, type PointerEvent } from "react";
import { tr } from "../shared/i18n.ts";
import type { Layer } from "../shared/project.ts";
import { store, useStore } from "../store/index.ts";
import { Button } from "../ui/button";
import * as act from "./actions.ts";
import * as api from "./api.ts";
import { Segmented } from "./controls.tsx";
import * as edits from "./edits.ts";

type Mark = { x: number; y: number; keep: boolean };
type Method = "models" | "lasso";
const NO_PYTHON = () => tr("Depth needs Python with numpy, opencv-python-headless and onnxruntime.");
let python: Promise<string | null> | undefined; // main asks once a run, so the window does too

export function DepthAssist({ picture }: { picture: Layer }) {
  const id = useStore(s => s.id);
  const asset = useStore(s => s.project?.assets?.[picture.src]);
  const [method, setMethod] = useState<Method>("models");
  const [marks, setMarks] = useState<Mark[]>([]);
  const [keep, setKeep] = useState(true);
  const [status, setStatus] = useState("");
  const [waiting, setWaiting] = useState(false);
  const [why, setWhy] = useState<string | null | undefined>(undefined); // undefined while asked
  const tracing = method === "lasso";
  useEffect(() => { void (python ??= api.depthReady().catch(NO_PYTHON)).then(setWhy); }, []);
  useEffect(() => setMarks([]), [picture.id, method]);

  function mark(event: PointerEvent<HTMLDivElement>, moving: boolean) {
    const box = event.currentTarget.getBoundingClientRect();
    const x = Math.max(0, Math.min(1, (event.clientX - box.left) / box.width)), y = Math.max(0, Math.min(1, (event.clientY - box.top) / box.height));
    setMarks(all => {
      const last = all[all.length - 1];
      if (all.length >= (tracing ? 512 : 32) || moving && last && Math.hypot((x - last.x) * box.width, (y - last.y) * box.height) <= 2) return all;
      return [...all, { x, y, keep }];
    });
  }

  async function run(mode: api.DepthMode | "install") {
    const asked = store.id;
    if (!asked) return;
    setWaiting(true);
    setStatus(mode === "install" ? tr("Checking model files…") : tr("Separating layers on this device…"));
    try {
      if (mode === "install") {
        await api.depthInstall();
        return setStatus(tr("Local models ready."));
      }
      await store.flush();
      const res = await api.depth(asked, picture.id, mode, marks.map(m => [m.x, m.y, m.keep]));
      let made = false;
      store.changeFor(asked, act.keyFor("depth"), p => {
        const next = edits.applyPatch(p, res);
        made = !!next;
        return next ?? p;
      });
      setStatus(made ? tr("New layers added. The original is hidden.") : tr("The design changed while the layers were made. Try again."));
    } catch (error) {
      setStatus(error instanceof Error ? error.message : String(error));
    } finally {
      setWaiting(false);
    }
  }

  const models = !waiting && why === null;
  return <div className="ed-depth">
    <p className="ed-note">{tracing ? tr("Draw around the subject or tap each corner. The last point joins the first.")
      : tr("Tap the subject. Mark anything to leave out. With no marks, the centre is selected. Your picture stays here.")}</p>
    <Segmented<Method> label={tr("Selection method")} value={method} options={[["models", tr("Local models")], ["lasso", tr("Lasso")]]} onChange={setMethod} />
    {/* the picture as wide as the pane, at most 250 px high, as DepthAssist.qml fits it */}
    <div className="ed-depth-picture" data-tracing={tracing || undefined}
      style={asset ? { aspectRatio: `${asset.width} / ${asset.height}`, width: `min(100%, ${Math.round(250 * asset.width / asset.height)}px)` } : undefined}
      onPointerDown={event => { if (waiting) return; event.currentTarget.setPointerCapture(event.pointerId); mark(event, false); }}
      onPointerMove={event => { if (tracing && !waiting && event.currentTarget.hasPointerCapture(event.pointerId)) mark(event, true); }}>
      {id && <img src={`studio://project/${id}/asset/${picture.src}`} alt={picture.name} draggable={false} />}
      {marks.map((m, i) => <i key={i} data-keep={m.keep || undefined} style={{ left: `${m.x * 100}%`, top: `${m.y * 100}%` }} />)}
    </div>
    {tracing ? <div className="ed-chips">
      <Button size="compact" variant="outline" disabled={waiting || marks.length < 3} onClick={() => void run("lasso")}>{tr("Trace cutout")}</Button>
      <Button size="compact" variant="ghost-muted" disabled={waiting} onClick={() => setMarks([])}>{tr("Reset")}</Button>
    </div> : <>
      <Segmented<"keep" | "remove" | "reset"> label={tr("Subject marks")} value={keep ? "keep" : "remove"} options={[["keep", tr("Keep")], ["remove", tr("Remove")], ["reset", tr("Reset")]]}
        onChange={next => { if (next === "reset") setMarks([]); setKeep(next !== "remove"); }} />
      <div className="ed-chips">
        <Button size="compact" variant="outline" disabled={!models} onClick={() => void run("cutout")}>{tr("Cut out")}</Button>
        <Button size="compact" variant="outline" disabled={!models} onClick={() => void run("parallax")}>{tr("Parallax")}</Button>
        <Button size="compact" variant="outline" disabled={!models} onClick={() => void run("map")}>{tr("Depth map")}</Button>
        <Button size="compact" variant="ghost-muted" disabled={!models} onClick={() => void run("install")}>{tr("Get models · 40 MB")}</Button>
      </div>
      {why && <p className="ed-note">{why}</p>}
    </>}
    {(status || !tracing) && <p className="ed-note" role="status">{status || tr("Optional CPU tools use Depth Anything V2 and SlimSAM from Hugging Face. Python setup is in the Studio guide.")}</p>}
  </div>;
}
