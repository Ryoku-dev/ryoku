// Whatever a person drops, pastes or opens, put where it belongs: a card in the Binder, a design in
// Design, a picture, song or clip on the design that is open, or on a new one. One way in for all
// of it, so nobody has to know which place takes which file.
import { FileArrowDownIcon, SpinnerGapIcon } from "@phosphor-icons/react";
import { useEffect, useState } from "react";
import { planeFor, took } from "../editor/actions.ts";
import * as editor from "../editor/api.ts";
import type { Spec } from "../editor/edits.ts";
import { showArrived } from "../sections/binder/state.ts";
import * as api from "../shared/api/files.ts";
import * as flows from "../shared/api/flows.ts";
import { tr } from "../shared/i18n.ts";
import { here } from "../shell/router.ts";
import { toast } from "../shell/toasts.tsx";
import { store } from "../store/index.ts";
import { giveKey, openCardFile } from "./add-card.tsx";
import { flush, makeDesign, openDesign } from "./design-project.ts";
import { openMusic } from "./music/index.tsx";
import { openVideo } from "./video/index.tsx";

const inDesign = () => here() === "design" || here() === "assistant";
const inBinder = () => here() === "binder" || here() === "import";
const fail = (error: unknown) => { toast(error instanceof Error ? error.message : String(error), { error: true }); };
const baseName = (name: string) => name.replace(/\.[^.]*$/, "");

/** `at` is the spot on the card a picture was let go over. */
export async function arrive(items: readonly api.Arrival[], at?: Spec): Promise<void> {
  const sealed = items.find(item => item.kind === "cardfile");
  if (sealed) {
    openCardFile(sealed.file, items.flatMap(item => item !== sealed && item.file ? [item.file] : []), showArrived);
    if (items.filter(item => item.kind === "cardfile").length > 1) toast(tr("Card files are added one at a time. Add the next one after this."));
    return;
  }
  for (const item of items) await one(item, at).catch(fail);
}

async function one(item: api.Arrival, at?: Spec): Promise<void> {
  switch (item.kind) {
    case "key":
      if (!giveKey(item.file || undefined)) throw new Error(tr("That is the key of a card. Drop it together with its .ryocard file."));
      return;
    case "card": return addCard(item);
    case "project": {
      await flush();
      const { id } = await flows.importProject(item.file);
      await openDesign(id);
      toast(tr("%1 is now one of your designs", baseName(item.name)));
      return;
    }
    case "picture": return picture(item, at);
    case "song": case "video": {
      // a chat may hand a moving card over as a video
      if (inBinder()) {
        if (item.kind === "video") return addCard(item);
        throw new Error(notACard(item.name));
      }
      if (!inDesign() || !store.id) await makeDesign({ media: item.name });
      return item.kind === "song" ? openMusic(store, item.file) : openVideo(store, item.file);
    }
    default: throw new Error(tr("Card Studio does not open %1.", item.name));
  }
}

const notACard = (name: string) => tr("%1 is not a Ryoku card. Ask for the original file, because a screenshot loses the card.", name);

async function addCard(item: api.Arrival): Promise<void> {
  if (item.own) {
    toast(tr("That is your own card. Friends add it to theirs; your Binder is for their cards."));
    return;
  }
  const added = await flows.addCard(item.file);
  const prints = added.editions?.length ?? 0;
  showArrived(added.id, prints > 1 ? tr("Added. You now have %1 prints from %2.", prints, added.name) : tr("Added to your binder"));
}

async function picture(item: api.Arrival, at?: Spec): Promise<void> {
  if (inBinder()) throw new Error(notACard(item.name));
  if (!inDesign() || !store.id) return makeDesign({ picture: item.file });
  if (store.readOnly) throw new Error(store.readOnly);
  if (store.project?.face) throw new Error(tr("This design draws its own face. Choose the standard face before adding a picture."));
  const id = store.id, plane = at?.plane ?? planeFor(store.project!);
  took(await editor.importFile(id, item.file, plane), { name: baseName(item.name), ...at, plane }, false, id);
}

/** Files let go over the window. The preload told main their paths; a picture dragged out of a
 *  browser has none, so its bytes go instead. */
export async function dropped(files: readonly File[], at?: Spec): Promise<void> {
  const found = await api.take();
  if (!found.length) for (const file of files) found.push(await api.bytes(file.name, new Uint8Array(await file.arrayBuffer())));
  await arrive(found, at);
}

/** The Binder's and Create's Paste, and Ctrl+V outside Design. */
export async function pasted(): Promise<void> {
  const found = await api.paste();
  if (!found.length) throw new Error(tr("There is no card or picture on the clipboard."));
  await arrive(found);
}

/** The file chooser, for everything or for cards alone. */
export async function chosen(only?: "cards"): Promise<void> {
  const found = await api.choose(only);
  if (found.length) await arrive(found);
}

const modal = () => !!document.querySelector('[aria-modal="true"], [role="dialog"], [role="alertdialog"]');
const holdsFiles = (event: DragEvent) => !!event.dataTransfer?.types.includes("Files");

/** Mounted once in the shell: the drop anywhere in the window and Ctrl+V outside Design. */
export function Arrivals() {
  const [state, setState] = useState<"" | "over" | "reading">("");
  useEffect(() => {
    let left: ReturnType<typeof setTimeout> | undefined;
    // dragover repeats while something is held over the window, so silence means it went away
    const over = (event: DragEvent) => {
      if (!holdsFiles(event) || document.querySelector('[role="alertdialog"]')) return;
      event.preventDefault();
      setState("over");
      clearTimeout(left);
      left = setTimeout(() => setState(""), 700);
    };
    const drop = (event: DragEvent) => {
      if (!holdsFiles(event)) return;
      clearTimeout(left);
      setState("");
      if (event.defaultPrevented) return; // the card took it, at the spot it was let go
      event.preventDefault();
      if (document.querySelector('[role="alertdialog"]')) return;
      const files = [...event.dataTransfer!.files];
      setState("reading");
      void dropped(files).catch(fail).finally(() => setState(""));
    };
    const key = (event: KeyboardEvent) => {
      if (event.key.toLowerCase() !== "v" || !(event.ctrlKey || event.metaKey) || event.shiftKey || event.altKey) return;
      if (event.target instanceof HTMLElement && (event.target.isContentEditable || /^(INPUT|TEXTAREA|SELECT)$/.test(event.target.tagName))) return;
      if (modal()) { if (giveKey()) event.preventDefault(); return; }
      if (inDesign() && store.id) return; // Design pastes on the card, layers and words included
      event.preventDefault();
      void pasted().catch(fail);
    };
    window.addEventListener("dragover", over);
    window.addEventListener("drop", drop);
    window.addEventListener("keydown", key);
    return () => {
      clearTimeout(left);
      window.removeEventListener("dragover", over);
      window.removeEventListener("drop", drop);
      window.removeEventListener("keydown", key);
    };
  }, []);
  if (!state) return null;
  return <div className="arrivals" data-state={state} role="status">
    <div className="arrivals-note">
      {state === "over" ? <FileArrowDownIcon weight="fill" aria-hidden="true" /> : <SpinnerGapIcon className="flow-spin" aria-hidden="true" />}
      <strong>{state === "over" ? tr("Drop it here") : tr("Reading the file")}</strong>
      {state === "over" && <span>{tr("Friends' cards go to your Binder. Designs, pictures, songs and videos open in Design.")}</span>}
    </div>
  </div>;
}
