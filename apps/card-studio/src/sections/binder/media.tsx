// CardMusic.qml, CardMusicPlayer.qml and CardVideo.qml at 3dd4b8264. Only a verified original
// print grants a media button. Decoding waits for the first press; a late answer cannot play.
import { MusicNoteIcon, PauseIcon, PlayIcon, XIcon } from "@phosphor-icons/react";
import { useEffect, useRef, useState } from "react";
import { IconButton } from "../../editor/controls.tsx";
import { cardMedia, type Received } from "../../shared/api/flows.ts";
import { tr } from "../../shared/i18n.ts";
import { Button } from "../../ui/button.tsx";

export const verifiedMedia = (entry: Received, kind: "music" | "video") => entry.sceneOriginal === true &&
  /^[a-f0-9]{16}$/.test(entry.id) && /^[a-f0-9]{12}$/.test((kind === "music" ? entry.musicRev : entry.videoRev) ?? "");

export function BinderMedia({ kind, entry, paused, rewind, showVideo }: {
  kind: "music" | "video"; entry: Received; paused?: boolean; rewind: number; showVideo?(active: boolean): void;
}) {
  const [mounted, setMounted] = useState(false);
  const [loading, setLoading] = useState(false);
  const [playing, setPlaying] = useState(false);
  const [ended, setEnded] = useState(false);
  const [failed, setFailed] = useState(false);
  const player = useRef<HTMLMediaElement | null>(null);
  const serial = useRef(0);
  const wanted = useRef(false);
  const latest = useRef(paused);
  latest.current = paused;
  const isVideo = kind === "video";
  function stop() {
    serial.current++;
    wanted.current = false;
    player.current?.pause();
    player.current?.removeAttribute("src");
    player.current?.load();
    setMounted(false); setLoading(false); setPlaying(false); setEnded(false); setFailed(false);
    showVideo?.(false);
  }
  useEffect(() => {
    window.addEventListener("blur", stop);
    return () => { window.removeEventListener("blur", stop); serial.current++; player.current?.pause(); };
  }, []);
  useEffect(() => {
    if (paused && loading) stop();
    if (!wanted.current || !player.current?.src) return;
    if (paused) player.current.pause();
    else void player.current.play().catch(() => setFailed(true));
  }, [paused]);
  useEffect(() => { if (player.current?.src) player.current.currentTime = 0; }, [rewind]);
  async function play() {
    if (paused || loading) return;
    if (player.current?.getAttribute("src") && !failed) {
      if (!player.current.paused) { wanted.current = false; player.current.pause(); return; }
      if (ended) player.current.currentTime = 0;
      wanted.current = true;
      await player.current.play().catch(() => setFailed(true));
      return;
    }
    const rev = isVideo ? entry.videoRev! : entry.musicRev!;
    const ticket = ++serial.current;
    setFailed(false); setLoading(true); setMounted(true);
    showVideo?.(true);
    try {
      const url = await cardMedia(kind, entry.id, rev);
      if (serial.current !== ticket || latest.current || !player.current) return;
      player.current.src = url;
      player.current.volume = .5;
      wanted.current = true;
      await player.current.play();
    } catch {
      if (serial.current === ticket) setFailed(true);
    } finally { if (serial.current === ticket) setLoading(false); }
  }
  const audioName = failed ? tr("Retry music") : ended ? tr("Replay music") : playing ? tr("Pause music") : tr("Play music");
  const videoName = failed ? tr("Retry video") : ended ? tr("Replay video") : playing ? tr("Pause video") : tr("Play video");
  const events = {
    onPlay: () => { setEnded(false); setPlaying(true); }, onPause: () => setPlaying(false),
    onEnded: () => { setEnded(true); setPlaying(false); wanted.current = false; }, onError: () => { if (wanted.current) setFailed(true); },
  };
  return <div className="flow-media">
    {mounted && (isVideo ? <div className="flow-received-video">
      <video ref={node => { player.current = node; }} controls playsInline aria-label={tr("Video")} {...events} />
      <IconButton icon={XIcon} label={tr("Close video")} onClick={stop} />
    </div> : <audio ref={node => { player.current = node; }} {...events} />)}
    {isVideo ? <Button size="compact" variant="outline" disabled={loading} onClick={() => void play()}>{videoName}</Button>
      : <IconButton icon={playing ? PauseIcon : ended || failed ? PlayIcon : MusicNoteIcon} label={audioName} disabled={loading || paused} onClick={() => void play()} />}
    {failed && <p role="alert">{isVideo ? tr("This video could not be played.") : tr("This clip could not be played.")}</p>}
  </div>;
}
