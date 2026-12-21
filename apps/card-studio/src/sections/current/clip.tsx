// CardMusic.qml and CardVideo.qml at cs/base 538ac4736, owner mode (parity.md G11 and G29): the
// worn design's own clip, offered only when Go says the design has one, and only ever started by a
// deliberate press. A video takes the place of music. Nothing plays on its own; a clip stops when its
// place hides, when the card's scene pauses, and when the window loses the screen.
import { useEffect, useRef, useState } from "react";
import { ArrowCounterClockwiseIcon, MusicNoteIcon, SpeakerHighIcon, VideoCameraIcon, WarningOctagonIcon, XIcon } from "@phosphor-icons/react";
import { tr } from "../../shared/i18n.ts";
import { musicClip, videoClip, type VideoClip } from "../../shared/api/profile.ts";
import { Button } from "../../ui/button.tsx";

const HALF = 0.5;   // CardMusicPlayer.qml's volume

/** The clip the worn design carries, read once per design (R39, R40). */
export function useClip(id: string, active: boolean) {
  const [clip, setClip] = useState<{ music?: string; video?: VideoClip | null }>({});
  useEffect(() => {
    setClip({});
    if (!id || !active) return;
    let alive = true;
    void videoClip(id).then(video => alive && (video
      ? setClip({ video })
      : musicClip(id).then(music => { if (alive) setClip({ music: music?.url }); }, () => undefined)), () => undefined);
    return () => { alive = false; };
  }, [id, active]);
  return clip;
}

/** Whether the window is on screen and has the keyboard: a clip stops when it loses either (G11). */
function useAttended(): boolean {
  const [on, setOn] = useState(() => document.visibilityState === "visible" && document.hasFocus());
  useEffect(() => {
    const read = () => setOn(document.visibilityState === "visible" && document.hasFocus());
    window.addEventListener("focus", read);
    window.addEventListener("blur", read);
    document.addEventListener("visibilitychange", read);
    return () => {
      window.removeEventListener("focus", read);
      window.removeEventListener("blur", read);
      document.removeEventListener("visibilitychange", read);
    };
  }, []);
  return on;
}

/** `paused` follows the card's scene, and a new `replay` count takes the clip back to its start. */
export function MusicButton({ url, paused, replay = 0 }: { url: string; paused: boolean; replay?: number }) {
  const [state, setState] = useState<"idle" | "on" | "ended" | "bad">("idle");
  const sound = useRef<HTMLAudioElement | null>(null);
  const attended = useAttended();

  // the player is made by the first press and is gone when the button leaves the screen
  useEffect(() => () => { sound.current?.pause(); sound.current = null; }, []);
  useEffect(() => {
    const audio = sound.current;
    if (!audio) return;
    if (paused || !attended) audio.pause();
    else if (state === "on") void audio.play().catch(() => setState("bad"));
  }, [paused, attended, state]);
  useEffect(() => { if (replay && sound.current) sound.current.currentTime = 0; }, [replay]);

  const press = () => {
    let audio = sound.current;
    if (state === "bad") setState("idle");
    if (!audio) {
      audio = sound.current = new Audio(url);
      audio.volume = HALF;
      audio.addEventListener("ended", () => setState("ended"));
      audio.addEventListener("error", () => setState("bad"));
    }
    if (audio.paused) {
      if (state === "ended") audio.currentTime = 0;
      void audio.play().catch(() => setState("bad"));
      setState("on");
    } else {
      audio.pause();
      setState("idle");
    }
  };

  const label = state === "bad" ? tr("Retry music") : state === "ended" ? tr("Replay music")
    : state === "on" ? tr("Pause music") : tr("Play music");
  return <div className="card-clip">
    <Button variant={state === "on" ? "secondary" : "ghost-muted"} size="icon-sm" onClick={press} aria-label={label} title={label}>
      {state === "bad" ? <WarningOctagonIcon /> : state === "ended" ? <ArrowCounterClockwiseIcon />
        : state === "on" ? <SpeakerHighIcon /> : <MusicNoteIcon />}
    </Button>
    <span>{state === "bad" ? tr("This clip could not be played.") : label}</span>
  </div>;
}

export function VideoButton({ clip }: { clip: VideoClip }) {
  const [open, setOpen] = useState(false);
  return <div className="card-clip">
    <Button variant="ghost-muted" size="sm" onClick={() => setOpen(true)} aria-label={tr("Play video")} title={tr("Play video")}>
      <VideoCameraIcon /><span>{tr("Play video")}</span>
    </Button>
    {open && <VideoDialog clip={clip} onClose={() => setOpen(false)} />}
  </div>;
}

function VideoDialog({ clip, onClose }: { clip: VideoClip; onClose: () => void }) {
  const [bad, setBad] = useState(false);
  useEffect(() => {
    const key = (event: KeyboardEvent) => event.key === "Escape" && onClose();
    window.addEventListener("keydown", key);
    return () => window.removeEventListener("keydown", key);
  }, [onClose]);
  return <div className="clip-scrim" onClick={onClose} role="presentation">
    <div className="clip-dialog" role="dialog" aria-modal="true" aria-label={tr("Play video")} onClick={event => event.stopPropagation()}>
      <Button variant="ghost-muted" size="icon-sm" onClick={onClose} aria-label={tr("Close video")} title={tr("Close video")}>
        <XIcon />
      </Button>
      {bad
        ? <p className="card-hint">{tr("This video could not be verified or played.")}</p>
        : <video className="clip-video" src={clip.url} controls autoPlay muted onError={() => setBad(true)}
            style={{ aspectRatio: `${clip.width || 16} / ${clip.height || 9}` }} />}
    </div>
  </div>;
}
