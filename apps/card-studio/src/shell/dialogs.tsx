// The question ask() puts, over everything else.
import { AlertDialog } from "@base-ui/react/alert-dialog";
import { useSyncExternalStore } from "react";
import { Button } from "../ui/button";
import { answer, current, listen } from "./ask.ts";

export { ask } from "./ask.ts";

export function DialogHost() {
  const question = useSyncExternalStore(listen, () => current);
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
