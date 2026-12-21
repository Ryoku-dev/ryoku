// What a file dialog offers, by what the caller wants the file for. Each name goes through main's
// tr when a dialog opens: main's words arrive after this module loads, and change with the language.
import { tr } from "./i18n.mts";

const FILES = {
  picture: { name: () => tr("Pictures"), extensions: ["png", "jpg", "jpeg", "webp", "gif", "svg"] },
  qml: { name: () => "QML", extensions: ["qml"] },
  project: { name: () => tr("Card Studio designs"), extensions: ["ryokuproject"] },
  cloud: { name: () => tr("Point clouds"), extensions: ["ply"] },
  png: { name: () => tr("PNG pictures"), extensions: ["png"] },
  gif: { name: () => tr("GIF animations"), extensions: ["gif"] },
  card: { name: () => tr("Ryoku cards"), extensions: ["ryokucard"] },
};
export type FileKind = keyof typeof FILES;
export const FILE_KINDS = Object.keys(FILES) as FileKind[];

/** A dialog's filter for the kind, named in the language in force. */
export const fileFilter = (kind: FileKind) => ({ name: FILES[kind].name(), extensions: FILES[kind].extensions });
