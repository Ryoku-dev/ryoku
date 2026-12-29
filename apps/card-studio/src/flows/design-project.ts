import * as Studio from "@hub/studio/editor/Studio.js";
import * as editor from "../editor/api.ts";
import { addLayer, addPasted, addPicture, bare, setCard } from "../editor/edits.ts";
import { DEFAULTS, update } from "../editor/session.ts";
import { cardProfile } from "../shared/api/card.ts";
import * as core from "../shared/api/core.ts";
import * as api from "../shared/api/flows.ts";
import { tr } from "../shared/i18n.ts";
import type { ProjectStore } from "../shared/store.ts";
import { ask } from "../shell/ask.ts";
import { navigate } from "../shell/router.ts";
import { store } from "../store/index.ts";

export async function flush(s: ProjectStore = store) {
  if (!s.conflict && s.error) throw new Error(s.error);
  await s.flush();
}

export async function savedDesign(s: ProjectStore, id: string) {
  await flush(s);
  if (s.id !== id || !s.md5) throw new Error(tr("The design changed before this arrived. Try again."));
  return s.md5;
}

// a design that lost a file never opens again as it is, but the rest of it is still there
async function rescued(id: string): Promise<string | null> {
  const answer = await ask({
    title: tr("A file of this design is missing"),
    body: tr("The design cannot open as it is. A copy opens with everything that is left, and the old one stays in Designs."),
    actions: [tr("Open a copy in Design"), tr("Cancel")],
  });
  if (answer !== 0) return null;
  const designs = await core.projects();
  const lost = designs.find(design => design.id === id)?.name ?? tr("My card");
  return (await core.rescue(id, Studio.freshName(lost, designs.map(design => design.name)))).id;
}

export async function openDesign(id: string, playing = false) {
  if (store.id !== id) {
    await flush();
    try { await store.open(id); } catch (error) {
      if (!/unknown (picture|QML file) "/.test((error as Error).message)) throw error;
      const copy = await rescued(id);
      if (!copy) return;
      await store.open(id = copy);
    }
  }
  navigate("design");
  // Workspace resets its own session on mount or on a change of project. Start the requested
  // preview after that reset, rather than carrying a previous design's clock into this one.
  requestAnimationFrame(() => requestAnimationFrame(() => {
    if (store.id === id) update({ ...DEFAULTS, playing, tab: bare(store.project) ? "add" : "edit" });
  }));
}

export async function makeDesign(options: { template?: api.Template; fromWorn?: boolean; picture?: string; media?: string; playing?: boolean } = {}) {
  if (store.readOnly) throw new Error(store.readOnly);
  await flush();
  const { template, fromWorn, picture, media, playing } = options;
  const file = (picture ?? media)?.split("/").pop()?.replace(/\.[^.]+$/, "") ?? "";
  // named after the file it starts from; a pasted one has no name of its own
  const wanted = template ? tr(template.name) : /^[0-9a-f-]{36}$/.test(file) ? tr("My artwork") : file.trim() || tr("My card");
  const name = Studio.freshName(wanted, (await core.projects()).map(design => design.name));
  const { id } = await core.create({ name, template: template?.id, fromWorn });
  // the picture is read before the design opens, so one that cannot be added leaves no blank design behind
  const answer = picture ? await editor.importFile(id, picture, "background").catch(async error => {
    await core.remove(id).catch(() => undefined);
    throw error;
  }) : null;
  await store.open(id);
  if (!template && !fromWorn) store.change("free", p => setCard(p, { sticker: { enabled: true, finish: "orbit", back: true, x: .5, y: .5 } }));
  if (picture && answer) {
    const user = await cardProfile().then(({ profile, facts }) => profile.text?.name || facts.user, () => "");
    if (!store.changeFor(id, "picture", p => {
      if ("picture" in answer) return addPicture(p, answer.picture, { plane: "background" }, file, true)?.project ?? p;
      const pasted = addPasted(p, answer.paste, "background");
      if ("error" in pasted) throw new Error(pasted.error);
      return pasted.project;
    })) throw new Error(tr("The design changed before this arrived. Try again."));
    // artists asked that their name stays on the picture wherever it goes: a layer to move or to delete
    if (user) store.change("signature", p => addLayer(p, { kind: "text", plane: "frame", name: tr("Signature"), text: user, x: .4, y: .95, w: .7, h: .045,
      align: "left", color: "#ffffff", shadow: { color: "#000000", x: 0, y: .04, blur: .5, strength: .8 } })?.project ?? p);
  }
  await flush();
  if (store.id === id) store.forgetHistory();
  await openDesign(id, playing);
}

export async function startDesign() {
  if (store.id) return;
  const [{ lastProject }, all] = await Promise.all([api.state(), core.projects()]);
  if (store.id) return;
  const designs = all.filter(design => !design.damaged);
  const id = designs.find(d => d.id === lastProject)?.id ?? designs[0]?.id;
  if (id) await openDesign(id);
  else await makeDesign();
}

let last = store.id;
store.subscribe(() => {
  if (last === store.id || !store.id) return;
  last = store.id;
  void api.remember(last).catch(() => undefined);
});
