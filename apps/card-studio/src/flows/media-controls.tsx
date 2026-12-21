import { MinusIcon, PlusIcon } from "@phosphor-icons/react";
import { IconButton } from "../editor/controls.tsx";
import { tr } from "../shared/i18n.ts";

export function TimeControl({ label, min = 0, max, value, disabled, lower, higher, adjust }: {
  label: string; min?: number; max: number; value: number; disabled?: boolean; lower: string; higher: string; adjust(at: number): void;
}) {
  return <div className="flow-time">
    <IconButton label={lower} icon={MinusIcon} disabled={disabled || value <= min} onClick={() => adjust(value - 100)} />
    <input type="range" aria-label={label} min={min} max={Math.max(min + 1, max)} step={100} value={Math.min(value, max)}
      disabled={disabled || max <= min} onChange={event => adjust(Number(event.target.value))} />
    <IconButton label={higher} icon={PlusIcon} disabled={disabled || value >= max} onClick={() => adjust(value + 100)} />
  </div>;
}

export const videoFacts = (clip: { width: number; height: number; bytes: number; audio: boolean }) =>
  tr("%1 × %2 · %3 MiB · %4", clip.width, clip.height, (clip.bytes / 1048576).toFixed(2), clip.audio ? tr("With sound") : tr("Silent video"));
