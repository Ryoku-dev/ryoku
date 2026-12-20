// One question at a time, asked with buttons: ask() resolves with the index of the button
// pressed, or -1 when the person dismissed it.
import { AlertDialog } from "@base-ui/react/alert-dialog";
import { useSyncExternalStore } from "react";
import { Button } from "../ui/button";

interface Question { title: string; body?: string; actions: string[]; answer(choice: number): void }
let current: Question | null = null;
const waiting: Question[] = [];
const listeners = new Set<() => void>();
const changed = () => { for (const listener of listeners) listener(); };

export function ask(question: { title: string; body?: string; actions: string[] }): Promise<number> {
  return new Promise(resolve => {
    waiting.push({ ...question, answer: resolve });
    if (!current) {
      current = waiting.shift()!;
      changed();
    }
  });
}

function answer(choice: number) {
  current?.answer(choice);
  current = waiting.shift() ?? null;
  changed();
}

export function DialogHost() {
  const question = useSyncExternalStore(listener => {
    listeners.add(listener);
    return () => { listeners.delete(listener); };
  }, () => current);
  return <AlertDialog.Root open={!!question} onOpenChange={open => { if (!open) answer(-1); }}>
    <AlertDialog.Portal>
      <AlertDialog.Backdrop className="dialog-backdrop" />
      <AlertDialog.Popup className="dialog-popup">
        <AlertDialog.Title className="dialog-title">{question?.title}</AlertDialog.Title>
        {question?.body && <AlertDialog.Description className="dialog-body">{question.body}</AlertDialog.Description>}
        <div className="dialog-actions">
          {question?.actions.map((label, at) => <Button key={label} variant={at === 0 ? "default" : "outline"} onClick={() => answer(at)}>{label}</Button>)}
        </div>
      </AlertDialog.Popup>
    </AlertDialog.Portal>
  </AlertDialog.Root>;
}
