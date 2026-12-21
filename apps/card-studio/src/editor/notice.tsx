// What shows over the canvas: the conflict banner (R20, R21; CanvasNotice.qml at 324f8fda8) with
// Compare, a failed save, the read-only reason (R23), and short messages with an action, as
// StudioHost.say did (Wear's Undo).
import { useEffect, useState, useSyncExternalStore } from "react";
import { CardCanvas } from "../render/core/canvas.tsx";
import { tr } from "../shared/i18n.ts";
import { toast } from "../shell/toasts.tsx";
import { store, useStore } from "../store/index.ts";
import { Button } from "../ui/button";

type Said = { text: string; action?: string; run?(): void; at: number } | null;
let said: Said = null;
const listeners = new Set<() => void>();
export function say(text: string, action?: string, run?: () => void) {
  said = { text, action, run, at: Date.now() };
  for (const fn of [...listeners]) fn();
}

const fail = (error: Error) => toast(error.message, { error: true });

export function Notices() {
  const conflict = useStore(s => s.conflict);
  const error = useStore(s => s.error);
  const readOnly = useStore(s => s.readOnly);
  const videoFailed = useStore(s => s.videoFailed);
  const dirty = useStore(s => s.dirty);
  const project = useStore(s => s.project);
  const id = useStore(s => s.id);
  const [comparing, setComparing] = useState(false);
  const message = useSyncExternalStore(fn => {
    listeners.add(fn);
    return () => { listeners.delete(fn); };
  }, () => said);
  useEffect(() => {
    if (!message) return;
    const timer = setTimeout(() => { if (said === message) say(""); }, 8000);
    return () => clearTimeout(timer);
  }, [message]);
  useEffect(() => { if (!conflict) setComparing(false); }, [conflict]);

  const resolve = (choice: "theirs" | "mine" | "copy") => () => void store.resolve(choice).catch(fail);
  return <div className="ed-notices">
    {readOnly && <div className="ed-notice" role="status">{readOnly}</div>}
    {conflict && <div className="ed-notice" role="alert" data-warning>
      <p>{conflict.gone ? tr("This design was deleted outside Card Studio. Save it as a new design first.")
        : tr("This design changed elsewhere. Save a copy or reload their version.")}</p>
      <div className="ed-notice-actions">
        <Button size="compact" onClick={resolve("copy")}>{conflict.gone ? tr("Save as a new design") : tr("Save mine as a copy")}</Button>
        {!conflict.gone && <>
          <Button size="compact" variant="outline" onClick={resolve("theirs")}>{tr("Reload theirs")}</Button>
          <Button size="compact" variant="outline" onClick={resolve("mine")}>{tr("Keep mine")}</Button>
          <Button size="compact" variant="ghost-muted" aria-pressed={comparing} disabled={!conflict.project} onClick={() => setComparing(!comparing)}>{tr("Compare")}</Button>
        </>}
      </div>
      {comparing && conflict.project && project && id && <div className="ed-compare">
        <figure><CardCanvas className="ed-compare-card" source={{ kind: "design", projectId: id, project }} /><figcaption>{tr("Yours")}</figcaption></figure>
        <figure><CardCanvas className="ed-compare-card" source={{ kind: "design", projectId: id, project: conflict.project }} /><figcaption>{tr("Theirs")}</figcaption></figure>
      </div>}
    </div>}
    {!conflict && error && <div className="ed-notice" role="alert" data-error>
      <p>{error}</p>
      <div className="ed-notice-actions">
        {dirty && <Button size="compact" variant="outline" onClick={() => void store.flush().catch(fail)}>{tr("Try again")}</Button>}
        <Button size="compact" variant="ghost-muted" onClick={() => store.dismiss()}>{tr("Dismiss")}</Button>
      </div>
    </div>}
    {videoFailed && <div className="ed-notice" role="alert" data-warning><p>{tr("The saved video could not be verified. Choose a replacement before sharing.")}</p></div>}
    {message?.text && <div className="ed-notice" role="status">
      <p>{message.text}</p>
      <div className="ed-notice-actions">
        {message.action && <Button size="compact" variant="outline" onClick={() => { say(""); message.run?.(); }}>{message.action}</Button>}
        <Button size="compact" variant="ghost-muted" onClick={() => say("")}>{tr("Dismiss")}</Button>
      </div>
    </div>}
  </div>;
}
