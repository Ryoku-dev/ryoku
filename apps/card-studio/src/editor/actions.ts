// What the workspace's buttons, keys and menus do to the open design: each is one undo step
// through the store, with the QML Studio's messages (Project.qml, Clipboard.qml and
// StudioWindow.qml takeFiles at 324f8fda8). Nothing here reads a .qml file (design.md, Security).
import * as Resources from "@hub/studio/panels/Resources.js";
import * as core from "../shared/api/core.ts";
import { tr } from "../shared/i18n.ts";
import type { Layer, PlaneName, Project } from "../shared/project.ts";
import { toast } from "../shell/toasts.tsx";
import { store } from "../store/index.ts";
import * as api from "./api.ts";
import * as edits from "./edits.ts";
import { session } from "./session.ts";

let serial = 0;
export const keyFor = (name: string) => `${name}:${++serial}`;
const fail = (message: string) => toast(message, { error: true });
const say = (error: unknown) => fail(error instanceof Error ? error.message : String(error));
export const selected = (): Layer[] => (store.project?.layers ?? []).filter(l => store.selection.includes(l.id));

export const STALE = () => tr("The design changed before this arrived. Try again.");
// a layer made from a file is named after it, as Project.qml importFile does
const baseName = (file: string) => file.replace(/^.*[/\\]/, "").replace(/\.[^.]*$/, "");

/** One edit that may make layers: the store takes it, the new layers are chosen. An answer Go
 * gave for design `asked` is dropped once another is open (Project.qml importFile). */
function making(key: string, make: (p: Project) => { project: Project; ids: string[] } | { error: string } | null, asked = store.id): string[] {
  let ids: string[] = [];
  const landed = asked !== null && store.changeFor(asked, key, p => {
    const made = make(p);
    if (!made) { fail(edits.fullText()); return p; }
    if ("error" in made) { fail(made.error); return p; }
    ids = made.ids;
    return made.project;
  });
  if (!landed && asked) fail(STALE());
  if (ids.length) store.select(ids);
  return ids;
}

// the plane something new lands on: the focused one, the chosen layer's, the frame on a sticker
// card or outside the picture window, else the front art plane in use (Canvas.qml planeFor)
export function planeFor(p: Project, inWindow = true): PlaneName {
  const focus = session().focus;
  if (focus) return focus;
  const one = store.selection.length === 1 ? edits.layerOf(p, store.selection[0]) : null;
  if (p.card.sticker?.enabled) return one ? one.plane : "frame";
  if (one && one.plane.startsWith("art") === inWindow) return one.plane;
  return inWindow ? edits.homePlane(p) : "frame";
}

export function add(spec: edits.Spec): string | null {
  return making(keyFor("add"), p => {
    const made = edits.addLayer(p, { plane: planeFor(p), ...spec });
    return made && { project: made.project, ids: [made.id] };
  })[0] ?? null;
}
export const update = (ids: readonly string[], patch: edits.Spec, key = `set:${ids.join(",")}:${Object.keys(patch).join(",")}`) =>
  store.change(key, p => edits.updateMany(p, ids, patch));
export const remove = (ids = store.selection) => ids.length && store.change(keyFor("remove"), p => edits.remove(p, ids));
// the copies that fit are made, and a full design says so (Project.qml duplicate)
export function duplicate(ids = store.selection, by = 0.03): string[] {
  let capped = false;
  const fresh = making(keyFor("duplicate"), p => {
    const made = edits.duplicate(p, ids, by);
    capped = made.full;
    return capped && !made.ids.length ? null : made;
  });
  if (capped && fresh.length) fail(edits.fullText());
  return fresh;
}
export const order = (how: edits.Restack, ids = store.selection) => store.change(keyFor("order"), p => edits.order(p, ids, how));
export const group = (ids = store.selection) => store.change(keyFor("group"), p => edits.group(p, ids));
export const ungroup = (ids = store.selection) => store.change(keyFor("ungroup"), p => edits.ungroup(p, ids));
export function chooseAll() {
  const focus = session().focus;
  store.select((store.project?.layers ?? []).filter(l => l.visible && !l.locked && (!focus || l.plane === focus)).map(l => l.id));
}

// ---- the clipboard: layers of any design, a file path, an SVG or link, a picture, or words

const MARK = "ryoku-card-layers:";
export async function copy(): Promise<boolean> {
  const chosen = selected();
  if (chosen.length) await core.writeText(MARK + JSON.stringify(chosen)).catch(say);
  return chosen.length > 0;
}
export async function cut() {
  if (await copy()) remove();
}

export async function paste(plane?: PlaneName) {
  const p = store.project, id = store.id;
  if (!p || !id || store.readOnly) return;
  const text = await core.readText().catch(() => "");
  if (text.startsWith(MARK)) {
    let specs: unknown = [];
    try { specs = JSON.parse(text.slice(MARK.length)); } catch { /* shown below */ }
    // a full design says so first, as Clipboard.qml keeps project.full()'s words
    making(keyFor("paste"), q => {
      const made = edits.pasteLayers(q, specs);
      return made.full ? null : made.ids.length ? made : { error: tr("Those layers hold pictures of another design. Add the pictures here first.") };
    });
    return;
  }
  const target = plane || planeFor(p);
  const line = text.trim();
  try {
    if (/^(file:\/\/)?\/[^\n]+\.(png|jpe?g|webp|gif|svg|bmp|ase|aseprite)$/i.test(line)) {
      const file = decodeURI(line.replace(/^file:\/\//, ""));
      return took(await api.importFile(id, file, target), { plane: target, name: baseName(file) }, false, id);
    }
    if (/<svg[\s>]/i.test(text) || Resources.hasLink(text) || Resources.looksBattlefield(text)) {
      return took({ paste: await api.paste(id, text, target) }, { plane: target }, false, id);
    }
    // a copied picture often comes with text of its own, so the picture is asked for first
    const file = await core.pasteFile();
    if (file) return took(await api.importFile(id, file.path, target), { plane: target, name: tr("Picture") }, false, id);
    if (id !== store.id) return fail(STALE());
    if (line) add({ kind: "text", text: line.slice(0, 160), plane: target });
  } catch (error) {
    say(error);
  }
}

/** What `import --file-only` or `paste` answered for design `asked`, added as one undo step at `at`. */
export function took(answer: api.Imported, at: edits.Spec, cover = false, asked = store.id): string[] {
  if ("picture" in answer) {
    return making(keyFor("picture"), p => {
      const made = edits.addPicture(p, answer.picture, at, String(at.name ?? ""), cover);
      return made && { project: made.project, ids: [made.id] };
    }, asked);
  }
  return making(keyFor("paste"), p => edits.addPasted(p, answer.paste, (at.plane as PlaneName) || edits.homePlane(p)), asked);
}

// files let go over the card, one after another, each through Go (R24 keeps animation)
export async function takeFiles(files: readonly File[], at: edits.Spec) {
  const id = store.id;
  if (!id || store.readOnly) return;
  if (store.project?.face) return fail(tr("This design draws its own face. Choose the standard face before adding a picture."));
  for (const file of files) {
    if (id !== store.id) return fail(STALE());
    if (!/\.(png|jpe?g|webp|gif|bmp|svg|ase|aseprite)$/i.test(file.name)) {
      fail(tr("%1 is not a picture Card Studio can add.", file.name));
      continue;
    }
    // main refuses what is larger too, but only after this much has been read into memory
    if (!edits.fitsPicture(file)) {
      fail(tr("That picture is larger than Card Studio takes (32 MiB)."));
      continue;
    }
    try {
      took(await api.importBytes(id, file.name, new Uint8Array(await file.arrayBuffer()), (at.plane as PlaneName) || "art0"), { name: baseName(file.name), ...at }, false, id);
    } catch (error) {
      fail(tr("That file could not be added.") + " " + (error instanceof Error ? error.message : ""));
    }
  }
}

// the file chooser's picture, on the home plane
export async function choosePicture(plane?: PlaneName) {
  const id = store.id, p = store.project;
  if (!id || !p || store.readOnly) return;
  const file = await core.openFile("picture").catch(() => null);
  if (!file) return;
  if (file.toLowerCase().endsWith(".qml")) return;
  try {
    const target = plane || planeFor(p);
    took(await api.importFile(id, file, target), { plane: target, name: baseName(file) }, false, id);
  } catch (error) {
    fail(tr("That file could not be added.") + " " + (error instanceof Error ? error.message : ""));
  }
}
