// A video card's side pane (G27), ported from ryoku/hub/quickshell/studio/panels/VideoPanel.qml
// at 324f8fda8: the clip's length, size and sound, the Video dialog (WP7's), the thumbnail note,
// and the Classic note with Switch to Free canvas, else the sticker's controls.
import { FilmStripIcon } from "@phosphor-icons/react";
import { tr } from "../shared/i18n.ts";
import { store, useStore } from "../store/index.ts";
import { Button } from "../ui/button";
import * as act from "./actions.ts";
import * as edits from "./edits.ts";
import { CardControls } from "./inspector.tsx";
import { slots } from "./slots.ts";

export function VideoPane() {
  const video = useStore(s => s.video);
  const free = useStore(s => !!s.project?.card.sticker?.enabled);
  if (!video) return null;
  return <div className="ed-pane-body ed-video">
    <h2><FilmStripIcon aria-hidden="true" /> {tr("Video card")}</h2>
    <p>{tr("%1 s · %2 MiB · %3", (video.durationMs / 1000).toFixed(1), (video.bytes / 1048576).toFixed(2), video.audio ? tr("With sound") : tr("Silent video"))}</p>
    <Button variant="outline" size="compact" disabled={!slots.video} onClick={() => slots.video?.()}>{tr("Preview or edit video")}</Button>
    <p className="ed-note">{tr("Your thumbnail appears in chat. Send the original PNG so friends can play the clip in Binder.")}</p>
    {free ? <CardControls video /> : <>
      <p className="ed-note">{tr("Classic designs use an Orbit sticker on the back of a video. Switching to Free canvas lets you edit the sticker and keeps that layout when you remove the video.")}</p>
      <Button variant="outline" size="compact" onClick={() => store.change(act.keyFor("free"), p => edits.setCard(p, { sticker: { enabled: true, finish: "orbit", back: true, x: 1, y: 1 } }))}>
        {tr("Switch to Free canvas")}
      </Button>
    </>}
  </div>;
}
