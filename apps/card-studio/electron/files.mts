// What a file dialog offers, by what the caller wants the file for. Each name goes through main's
// tr when a dialog opens: main's words arrive after this module loads, and change with the language.
import { tr } from "./i18n.mts";

interface Kind { name: () => string; extensions: string[]; folder?: "music" | "videos" }
// as the QML choosers (parity.md G22); Go's inspect verbs still judge every file
const FILES = {
  picture: { name: () => tr("Pictures"), extensions: ["png", "jpg", "jpeg", "webp", "gif", "bmp", "avif", "svg", "ase", "aseprite"] },
  qml: { name: () => "QML", extensions: ["qml"] },
  project: { name: () => tr("Card Studio designs"), extensions: ["ryokuproject"] },
  cloud: { name: () => tr("Point clouds"), extensions: ["ply"] },
  png: { name: () => tr("PNG pictures"), extensions: ["png"] },
  gif: { name: () => tr("GIF animations"), extensions: ["gif"] },
  // Open a card: a card file, or the picture or short video a chat app saved it as. A save of
  // this kind still names its file .ryokucard, the first extension.
  card: { name: () => tr("Ryoku cards"), extensions: ["ryokucard", "png", "jpg", "jpeg", "webp", "gif", "bmp", "mp4", "webm", "mkv"] },
  song: { name: () => tr("Music"), extensions: ["mp3", "m4a", "aac", "ogg", "opus", "wav", "flac"], folder: "music" },
  video: { name: () => tr("Videos"), extensions: ["mp4", "mov", "webm"], folder: "videos" },
} satisfies Record<string, Kind>;
export type FileKind = keyof typeof FILES;
export const FILE_KINDS = Object.keys(FILES) as FileKind[];
const kinds: Record<FileKind, Kind> = FILES;

/** A dialog's filter for the kind, named in the language in force. */
export const fileFilter = (kind: FileKind) => ({ name: kinds[kind].name(), extensions: kinds[kind].extensions });
/** Where an open dialog for the kind starts, as an app.getPath() name, if not where it last was. */
export const fileFolder = (kind: FileKind) => kinds[kind].folder;
