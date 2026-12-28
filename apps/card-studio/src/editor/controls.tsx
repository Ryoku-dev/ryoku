// The workspace's small parts, on native inputs (ryoku-styles, Web): each carries its name for
// screen readers (G24) and takes its corner and paint from editor.css in the four styles.
import { CaretDownIcon, type Icon } from "@phosphor-icons/react";
import { useEffect, useRef, useState, type ReactNode } from "react";
import { tr } from "../shared/i18n.ts";
import { Button } from "../ui/button";
import { parseHex } from "./edits.ts";
import { update, useSession } from "./session.ts";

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

export type Swatch = { label: string; color: string };
/** A colour: one of the card's own with a press, or any other picked or typed (ColourRow.qml).
 * value is undefined while the chosen layers differ. */
export function Colour({ label, value, swatches = [], onChange }: {
  label: string; value: string | undefined; swatches?: readonly Swatch[]; onChange(next: string): void;
}) {
  const hex = parseHex(value ?? "") ?? "";
  const [typed, setTyped] = useState<string | null>(null);
  const [wrong, setWrong] = useState(false);
  function commit() {
    if (typed === null || typed === hex) return setTyped(null);
    const next = parseHex(typed);
    setWrong(!next);
    if (!next) return;
    setTyped(null);
    onChange(next);
  }
  return <div className="ed-colour" role="group" aria-label={label}>
    <span>{value === undefined ? tr("%1: mixed", label) : label}</span>
    <div className="ed-colour-line">
      {swatches.map(s => <button key={s.label} type="button" className="ed-swatch" title={s.label} aria-label={s.label}
        aria-pressed={!!hex && hex === parseHex(s.color)} style={{ background: s.color }} onClick={() => onChange(s.color)} />)}
      <input type="color" value={hex || "#ffffff"} aria-label={label} onChange={event => onChange(event.target.value)} />
      <input className="ed-hex" value={typed ?? hex} aria-label={tr("%1 hex", label)} aria-invalid={wrong || undefined} spellCheck={false}
        onChange={event => { setTyped(event.target.value); setWrong(false); }} onBlur={commit}
        onKeyDown={event => {
          if (event.key === "Enter") commit();
          else if (event.key === "Escape") { setTyped(null); setWrong(false); }
        }} />
    </div>
    {wrong && <p className="ed-note" role="status">{tr("Use a colour like #ce5e32")}</p>}
  </div>;
}

/** A number typed, or stepped with the arrow keys (Shift for ten), shown times factor (NumberField.qml).
 * Held arrows are one undo step until the field is left; a typed number is a step of its own. */
export function NumberField({ label, value, factor = 1, unit = "", from = -1e9, to = 1e9, onCommit }: {
  label: string; value: number | undefined; factor?: number; unit?: string; from?: number; to?: number; onCommit(next: number, key: string): void;
}) {
  const shown = value === undefined ? "" : `${Math.round(value * factor * 10) / 10}${unit}`;
  const [typed, setTyped] = useState<string | null>(null);
  const [visit, setVisit] = useState(0);
  const send = (next: number, key: string) => onCommit(Math.max(from, Math.min(to, next)), key);
  return <label className="ed-field">
    <span>{label}</span>
    <input data-slot="input-group" value={typed ?? shown} placeholder={tr("Mixed")} aria-label={label} inputMode="decimal" spellCheck={false}
      onFocus={() => setVisit(visit + 1)} onChange={event => setTyped(event.target.value)}
      onKeyDown={event => {
        const by = event.key === "ArrowUp" ? 1 : event.key === "ArrowDown" ? -1 : 0;
        if (by) {
          event.preventDefault();
          setTyped(null);
          send((value ?? 0) + by * (event.shiftKey ? 10 : 1) / factor, `step-${label}-${visit}`);
        } else if (event.key === "Escape") setTyped(null);
        else if (event.key === "Enter") event.currentTarget.blur();
      }}
      onBlur={() => {
        const next = parseFloat((typed ?? "").replace(",", "."));
        setTyped(null);
        if (typed !== null && typed !== shown && !isNaN(next)) send(next / factor, "");
      }} />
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

/** `fit` cuts what was typed. While an input method composes, nothing is cut: "chikara" becomes one 力. */
export function Field({ label, value, max, disabled, fit, onChange, hideLabel }: {
  label: string; value: string; max?: number; disabled?: boolean; fit?: (text: string) => string; onChange(next: string): void; hideLabel?: boolean;
}) {
  const [draft, setDraft] = useState<string | null>(null);
  const commit = (text: string) => { setDraft(null); onChange(fit ? fit(text) : text); };
  return <label className="ed-field">
    {!hideLabel && <span>{label}</span>}
    <input data-slot="input-group" value={draft ?? value} maxLength={max} aria-label={label} disabled={disabled}
      onChange={event => {
        if (fit && (event.nativeEvent as InputEvent).isComposing) return setDraft(event.target.value);
        commit(event.target.value);
      }}
      onCompositionEnd={event => { if (fit) commit(event.currentTarget.value); }} />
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

/** A part of the inspector that folds away (Fold.qml); open ones stay open while the design is.
 *  `id` lets another part of Design open it: session.fold. */
export function Fold({ title, id, children }: { title: string; id?: string; children: ReactNode }) {
  const [open, setOpen] = useState(false);
  const wanted = useSession(s => !!id && s.fold === id);
  const part = useRef<HTMLElement>(null);
  useEffect(() => { if (wanted) { setOpen(true); update({ fold: "" }); } }, [wanted]);
  // what opens below the edge of the pane comes into view
  useEffect(() => { if (open) part.current?.scrollIntoView({ block: "nearest" }); }, [open]);
  return <section ref={part} className="ed-fold" data-open={open || undefined}>
    <button type="button" className="ed-fold-head" aria-expanded={open} onClick={() => setOpen(!open)}>
      <span>{title}</span><CaretDownIcon aria-hidden="true" />
    </button>
    {open && <div className="ed-fold-body">{children}</div>}
  </section>;
}
