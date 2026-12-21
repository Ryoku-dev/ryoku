// The parts of the classic card's forms, in the shape CardEditor.qml's SettingRow, Segmented,
// Slider and Tile have: a title, a line of detail, the control at the end, and a reset that only
// shows once the setting moved. Colour roles and the style's corners only, from the look.
import type { ReactNode } from "react";
import { ArrowCounterClockwiseIcon } from "@phosphor-icons/react";
import { tr } from "../../shared/i18n.ts";
import { Button } from "../../ui/button.tsx";

export function Field({ title, detail, changed, onReset, control, wide }: {
  title: string; detail?: string; changed?: boolean; onReset?: () => void; control: ReactNode; wide?: boolean;
}) {
  return <div className={"field" + (wide ? " field-wide" : "")}>
    <div className="field-text">
      <span className="field-title">{title}</span>
      {detail && <span className="field-detail">{detail}</span>}
    </div>
    <div className="field-control">
      {control}
      {changed && onReset && <Button variant="ghost-muted" size="icon-sm" title={tr("Reset")} aria-label={tr("Reset")} onClick={onReset}>
        <ArrowCounterClockwiseIcon />
      </Button>}
    </div>
  </div>;
}

/** Segmented: the style's connected choices, one of which is on. */
export function Choice({ name, options, value, onChange }: {
  name: string; options: { value: string; label: string }[]; value: string; onChange: (value: string) => void;
}) {
  return <div className="choice" role="radiogroup" aria-label={name}>
    {options.map(option => <button type="button" role="radio" key={option.value} aria-checked={option.value === value}
      data-on={option.value === value || undefined} onClick={() => onChange(option.value)}>{option.label}</button>)}
  </div>;
}

/** Slider with its own reset, as CardEditor.qml's tune rows are. */
export function Slide({ name, from, to, step = 0.001, value, onChange, onCommit }: {
  name: string; from: number; to: number; step?: number; value: number;
  onChange: (value: number) => void; onCommit?: (value: number) => void;
}) {
  return <input className="slide" type="range" aria-label={name} min={from} max={to} step={step} value={value}
    onChange={event => onChange(Number(event.target.value))}
    onPointerUp={event => onCommit?.(Number((event.target as HTMLInputElement).value))}
    onKeyUp={event => onCommit?.(Number((event.target as HTMLInputElement).value))} />;
}

/** Toggle: the style's switch, named. */
export function Toggle({ name, checked, disabled, onChange }: { name: string; checked: boolean; disabled?: boolean; onChange: (on: boolean) => void }) {
  return <button type="button" role="switch" aria-checked={checked} aria-label={name} data-slot="switch" disabled={disabled}
    data-state={checked ? "checked" : "unchecked"} onClick={() => onChange(!checked)}><span data-slot="switch-thumb" /></button>;
}

/** A word the person types, kept until they leave the field, as QML's editingFinished does. */
export function Word({ name, value, placeholder, refusal, onChange, onDone }: {
  name: string; value: string; placeholder: string; refusal?: string;
  onChange: (text: string) => void; onDone: (text: string) => void;
}) {
  return <label className={"word" + (refusal ? " word-bad" : "")}>
    <span>{name}</span>
    <input type="text" value={value} placeholder={placeholder} aria-label={name} aria-invalid={!!refusal || undefined}
      onChange={event => onChange(event.target.value)}
      onBlur={event => onDone(event.target.value)}
      onKeyDown={event => { if (event.key === "Enter") (event.target as HTMLInputElement).blur(); }} />
    {refusal && <span className="field-detail">{refusal}</span>}
  </label>;
}

/** Tile: one picture of many, chosen or not, with its name under it. */
export function Tile({ label, art, chosen, onClick }: { label: string; art?: string; chosen: boolean; onClick: () => void }) {
  return <button type="button" className="tile" aria-pressed={chosen} onClick={onClick}>
    <span className="tile-art">
      {art ? <img src={art} alt="" loading="lazy" /> : <span className="tile-empty">+</span>}
    </span>
    <span className="tile-label">{label}</span>
  </button>;
}
