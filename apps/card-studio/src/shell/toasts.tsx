// Short messages at the bottom of the window. Errors stay until dismissed; the rest leave after 6 s.
// A message with an action is the QML's undo placard: one per setting, so a drag updates its own.
import { XIcon } from "@phosphor-icons/react";
import { useSyncExternalStore } from "react";
import { tr } from "../shared/i18n.ts";

interface Toast { id: number; message: string; error: boolean; action?: Action }
export interface Action { label: string; run: () => void }
let toasts: Toast[] = [];
let next = 0;
const listeners = new Set<() => void>();
const changed = () => { for (const listener of listeners) listener(); };

export function dismiss(id: number): void {
  toasts = toasts.filter(toast => toast.id !== id);
  changed();
}

/** Show a message, replacing one that says the same thing, and answer with its id. */
export function toast(message: string, { error = false, action }: { error?: boolean; action?: Action } = {}): number {
  const id = ++next;
  toasts = [...toasts.filter(toast => toast.message !== message), { id, message, error, action }].slice(-4);
  changed();
  if (!error) setTimeout(() => dismiss(id), 6000);
  return id;
}

export function Toasts() {
  const list = useSyncExternalStore(listener => {
    listeners.add(listener);
    return () => { listeners.delete(listener); };
  }, () => toasts);
  return <div className="toasts" role="status" aria-live="polite">
    {list.map(item => <div key={item.id} className="toast" data-error={item.error || undefined}>
      <span>{item.message}</span>
      {item.action && <button type="button" onClick={() => { dismiss(item.id); item.action?.run(); }}>{item.action.label}</button>}
      <button type="button" aria-label={tr("Dismiss")} onClick={() => dismiss(item.id)}><XIcon /></button>
    </div>)}
  </div>;
}
