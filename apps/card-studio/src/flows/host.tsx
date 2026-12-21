// Slots open dialogs without adding another host to the editor. A completed layer releases
// its React root and focus; the next one (for example Share after Music) gets a fresh layer.
import { Dialog } from "@base-ui/react/dialog";
import { createRoot } from "react-dom/client";
import type { ReactNode } from "react";
import { useWords, wordsDir } from "../shared/i18n.ts";
import { TooltipProvider } from "../ui/tooltip.tsx";
import "./flows.css";

let closeCurrent: (() => void) | undefined;

function Layer({ children }: { children: () => ReactNode }) {
  useWords();
  return <TooltipProvider delay={400}>{children()}</TooltipProvider>;
}

export function show(render: (close: () => void) => ReactNode): () => void {
  closeCurrent?.();
  const focus = document.activeElement;
  const host = document.createElement("div");
  document.body.append(host);
  const root = createRoot(host);
  const close = () => {
    if (closeCurrent !== close) return;
    closeCurrent = undefined;
    root.unmount();
    host.remove();
    if (focus instanceof HTMLElement && focus.isConnected) focus.focus();
  };
  closeCurrent = close;
  root.render(<Layer>{() => render(() => queueMicrotask(close))}</Layer>);
  return close;
}

export function FlowDialog({ title, close, locked, wide, children, footer }: {
  title: string; close(): void; locked?: boolean; wide?: boolean; children: ReactNode; footer: ReactNode;
}) {
  return <Dialog.Root open onOpenChange={open => { if (!open && !locked) close(); }}>
    <Dialog.Portal>
      <Dialog.Backdrop className="dialog-backdrop" />
      <Dialog.Popup className="dialog-popup flow-dialog" dir={wordsDir()} data-wide={wide || undefined}>
        <Dialog.Title className="dialog-title">{title}</Dialog.Title>
        <div className="flow-dialog-body">{children}</div>
        <footer className="dialog-actions">{footer}</footer>
      </Dialog.Popup>
    </Dialog.Portal>
  </Dialog.Root>;
}
