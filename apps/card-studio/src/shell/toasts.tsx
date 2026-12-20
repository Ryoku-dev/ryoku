// Short messages at the bottom of the window. Errors stay until dismissed; the rest leave after 6 s.
import { XIcon } from "@phosphor-icons/react";
import { useSyncExternalStore } from "react";

interface Toast { id: number; message: string; error: boolean }
let toasts: Toast[] = [];
let next = 0;
const listeners = new Set<() => void>();
const changed = () => { for (const listener of listeners) listener(); };

export function dismiss(id: number): void {
  toasts = toasts.filter(toast => toast.id !== id);
  changed();
}

export function toast(message: string, { error = false } = {}): void {
  const id = ++next;
  toasts = [...toasts.filter(toast => toast.message !== message), { id, message, error }].slice(-4);
  changed();
  if (!error) setTimeout(() => dismiss(id), 6000);
}

export function Toasts() {
  const list = useSyncExternalStore(listener => {
    listeners.add(listener);
    return () => { listeners.delete(listener); };
  }, () => toasts);
  return <div className="toasts" role="status" aria-live="polite">
    {list.map(item => <div key={item.id} className="toast" data-error={item.error || undefined}>
      <span>{item.message}</span>
      <button type="button" aria-label="Dismiss" onClick={() => dismiss(item.id)}><XIcon /></button>
    </div>)}
  </div>;
}
