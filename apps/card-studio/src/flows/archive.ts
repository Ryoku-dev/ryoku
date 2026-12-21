// StudioImport.qml at 3dd4b8264: editable project export is separate from sharing a print.
import { exportFolder, exportProject } from "../shared/api/flows.ts";
import { tr } from "../shared/i18n.ts";
import { store } from "../store/index.ts";
import { savedDesign } from "./design-project.ts";

export async function saveEditable(): Promise<string> {
  const id = store.id;
  if (!id || !store.project) throw new Error(tr("Open a project in Design to save an editable copy."));
  const save = () => savedDesign(store, id).catch((error: Error) => {
    throw new Error(tr("Save the current project before making a copy. %1", error.message));
  });
  await save();
  const folder = await exportFolder(tr("Where should the editable copy go?"));
  if (!folder) return "";
  await save();
  const result = await exportProject(id, store.project?.name ?? "", folder);
  return tr("Editable copy saved to %1", result.path);
}

let handedOff = false;
export const requestEditable = () => { handedOff = true; };
export function takeEditable() {
  const requested = handedOff;
  handedOff = false;
  return requested;
}
