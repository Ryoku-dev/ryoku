// The workspace's small parts, on native inputs (ryoku-styles, Web): each carries its name for
// screen readers (G24) and takes its corner and paint from editor.css in the four styles.
import { CaretDownIcon, type Icon } from "@phosphor-icons/react";
import { useState, type ReactNode } from "react";
import { Button } from "../ui/button";

/** An icon-only button: its name is the tooltip and the accessible name. */
export function IconButton({ icon: Glyph, label, on, shortcut, className, ...props }: {
  icon: Icon; label: string; on?: boolean; shortcut?: string; className?: string; disabled?: boolean;
  onClick?(): void; side?: "top" | "bottom" | "left" | "right";
}) {
  return <Button variant={on ? "secondary" : "ghost-muted"} size="icon-sm" title={label} aria-label={label} tooltipShortcut={shortcut}
    aria-pressed={on === undefined ? undefined : on} data-on={on || undefined} className={className} tooltipSide={props.side}
    disabled={props.disabled} onClick={props.onClick}>
    <Glyph weight={on ? "fill" : "regular"} />
  </Button>;
}

/** A button with an icon and a name that the name leaves when room runs out (StudioWindow.qml). */
export function LabelButton({ icon: Glyph, label, short, on, variant, disabled, onClick }: {
  icon: Icon; label: string; short?: boolean; on?: boolean; variant?: "outline" | "default"; disabled?: boolean; onClick?(): void;
}) {
  return <Button variant={variant ?? (on ? "secondary" : "ghost-muted")} size={short ? "icon-sm" : "compact"} title={short ? label : undefined}
    aria-label={label} aria-pressed={on === undefined ? undefined : on} disabled={disabled} onClick={onClick} className="ed-label-button">
    <Glyph weight={on ? "fill" : "regular"} />{!short && <span>{label}</span>}
  </Button>;
}

export function Switch({ label, checked, disabled, onChange }: { label: string; checked: boolean; disabled?: boolean; onChange(next: boolean): void }) {
  return <label className="ed-row ed-switch-row">
    <span>{label}</span>
    <button type="button" role="switch" aria-checked={checked} aria-label={label} data-slot="switch" data-state={checked ? "checked" : "unchecked"}
      className="ed-switch" disabled={disabled} onClick={() => onChange(!checked)}>
      <span data-slot="switch-thumb" />
    </button>
  </label>;
}

/** A labelled range with its value; keys and drags of one control coalesce into one undo step. */
export function Slider({ label, value, min, max, step = 0.01, shown, disabled, onChange }: {
  label: string; value: number; min: number; max: number; step?: number; shown?: string; disabled?: boolean; onChange(next: number): void;
}) {
  return <label className="ed-slider">
    <span className="ed-slider-label"><span>{label}</span><output>{shown ?? String(Math.round(value * 100) / 100)}</output></span>
    <input type="range" min={min} max={max} step={step} value={value} disabled={disabled} aria-label={label}
      onChange={event => onChange(Number(event.target.value))} />
  </label>;
}

export function Colour({ label, value, disabled, onChange }: { label: string; value: string; disabled?: boolean; onChange(next: string): void }) {
  return <label className="ed-row ed-colour">
    <span>{label}</span>
    <input type="color" value={/^#[0-9a-f]{6}$/i.test(value) ? value : "#000000"} aria-label={label} disabled={disabled}
      onChange={event => onChange(event.target.value)} />
  </label>;
}

export function Choice<T extends string>({ label, value, options, disabled, onChange }: {
  label: string; value: T; options: readonly (readonly [T, string])[]; disabled?: boolean; onChange(next: T): void;
}) {
  return <label className="ed-row ed-choice">
    <span>{label}</span>
    <select className="choice-select" value={value} aria-label={label} disabled={disabled} onChange={event => onChange(event.target.value as T)}>
      {options.map(([id, name]) => <option key={id} value={id}>{name}</option>)}
    </select>
  </label>;
}

export function Field({ label, value, max, disabled, onChange, hideLabel }: {
  label: string; value: string; max?: number; disabled?: boolean; onChange(next: string): void; hideLabel?: boolean;
}) {
  return <label className="ed-field">
    {!hideLabel && <span>{label}</span>}
    <input data-slot="input-group" value={value} maxLength={max} aria-label={label} disabled={disabled} onChange={event => onChange(event.target.value)} />
  </label>;
}

/** Tabs drawn as a segmented control; the panel below is the caller's. */
export function Segmented<T extends string>({ label, value, options, onChange }: {
  label: string; value: T; options: readonly (readonly [T, string])[]; onChange(next: T): void;
}) {
  return <div role="tablist" aria-label={label} data-slot="tabs-list" data-size="segmented" className="ed-segmented"
    onKeyDown={event => {
      const at = options.findIndex(([id]) => id === value);
      const by = event.key === "ArrowRight" ? 1 : event.key === "ArrowLeft" ? -1 : 0;
      if (!by) return;
      event.preventDefault();
      onChange(options[(at + by + options.length) % options.length][0]);
    }}>
    {options.map(([id, name]) => <button key={id} type="button" role="tab" aria-selected={id === value} tabIndex={id === value ? 0 : -1}
      data-slot="tabs-trigger" data-state={id === value ? "active" : "inactive"} onClick={() => onChange(id)}>{name}</button>)}
  </div>;
}

/** A part of the inspector that folds away (Fold.qml); open ones stay open while the design is. */
export function Fold({ title, open: first = false, children }: { title: string; open?: boolean; children: ReactNode }) {
  const [open, setOpen] = useState(first);
  return <section className="ed-fold" data-open={open || undefined}>
    <button type="button" className="ed-fold-head" aria-expanded={open} onClick={() => setOpen(!open)}>
      <span>{title}</span><CaretDownIcon aria-hidden="true" />
    </button>
    {open && <div className="ed-fold-body">{children}</div>}
  </section>;
}
