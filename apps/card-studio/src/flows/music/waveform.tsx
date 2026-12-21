// MusicWaveform.qml at 3dd4b8264. Keep short cuts easy to grab on a long track by showing
// a window around the selection. While the pointer is down that window must not move.
import { useRef, useState, type PointerEvent } from "react";
import { cut } from "../media-job.ts";

export function Waveform({ peaks, total, start, span, playhead, editable, move }: {
  peaks: number[]; total: number; start: number; span: number; playhead: number;
  editable: boolean; move(start: number, span: number): void;
}) {
  const [held, setHeld] = useState<{ from: number; length: number } | null>(null);
  const grip = useRef({ x: 0, edge: 0, start, span });
  const length = held?.length ?? Math.min(total, Math.max(30_000, span * 2));
  const from = held?.from ?? Math.max(0, Math.min(total - length, start - (length - span) / 2));
  const x = (at: number) => (at - from) / length * 480;
  const pointer = (event: PointerEvent<SVGSVGElement>) => {
    const box = event.currentTarget.getBoundingClientRect();
    return (event.clientX - box.left) * 480 / box.width;
  };
  const bars = Array.from({ length: 120 }, (_, i) => {
    const a = (from + i * length / 120) / total * peaks.length;
    const b = a + length / 120 / total * peaks.length;
    const height = Math.max(2, Math.max(0, ...peaks.slice(Math.floor(a), Math.ceil(b))) * 76);
    return <rect key={i} x={4 * i} y={(92 - height) / 2} width="3" height={height} className={4 * i >= x(start) && 4 * i < x(start + span) ? "flow-peak-selected" : undefined} />;
  });
  return <svg className="flow-wave" viewBox="0 0 480 92" preserveAspectRatio="none" aria-hidden="true" data-editable={editable || undefined}
    onPointerDown={event => {
      if (!editable || event.button !== 0) return;
      const at = pointer(event), left = x(start), right = x(start + span), width = Math.min(16, (right - left) / 3);
      const edge = Math.abs(at - left) <= width ? -1 : Math.abs(at - right) <= width ? 1 : 0;
      const outside = edge === 0 && (at < left || at > right);
      setHeld({ from, length });
      event.currentTarget.setPointerCapture(event.pointerId);
      grip.current = { x: outside ? (left + right) / 2 : at, edge, start, span };
      if (outside) move(cut(total, from + at * length / 480 - span / 2, span).start, span);
    }} onPointerMove={event => {
      if (!held) return;
      const g = grip.current, last = g.start + g.span;
      const delta = Math.round((pointer(event) - g.x) / 480 * length / 100) * 100;
      if (g.edge < 0) {
        const a = Math.max(from, last - 60_000, Math.min(last - 5000, g.start + delta));
        move(a, last - a);
      } else if (g.edge > 0) move(g.start, Math.min(from + length, g.start + 60_000, Math.max(g.start + 5000, last + delta)) - g.start);
      else move(Math.max(from, Math.min(from + length - g.span, g.start + delta)), g.span);
    }} onLostPointerCapture={() => setHeld(null)}>
    <rect className="flow-wave-selection" x={x(start)} width={x(start + span) - x(start)} height="92" />
    {bars}
    {editable && <><rect className="flow-peak-selected" x={x(start)} width="8" height="92" /><rect className="flow-peak-selected" x={x(start + span) - 8} width="8" height="92" /></>}
    {playhead >= start && playhead < start + span && <rect className="flow-wave-playhead" x={x(playhead)} width="2" height="92" />}
  </svg>;
}
