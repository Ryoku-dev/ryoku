// The file dialog kinds take what the QML choosers took (parity.md G22), and songs and videos
// start in their own folders as MusicDialog.qml and VideoDialog.qml do.
import assert from "node:assert/strict";
import { test } from "node:test";
import { FILE_KINDS, fileFilter, fileFolder } from "../electron/files.mts";

test("each file dialog kind offers what its QML chooser offered", () => {
  assert.deepEqual(Object.fromEntries(FILE_KINDS.map(kind => [kind, fileFilter(kind).extensions.join(" ")])), {
    picture: "png jpg jpeg webp gif bmp avif svg ase aseprite",
    qml: "qml",
    project: "ryokuproject",
    cloud: "ply",
    png: "png",
    gif: "gif",
    card: "ryokucard png jpg jpeg webp gif bmp mp4 webm mkv",
    song: "mp3 m4a aac ogg opus wav flac",
    video: "mp4 mov webm",
  });
  assert.deepEqual(Object.fromEntries(FILE_KINDS.filter(fileFolder).map(kind => [kind, fileFolder(kind)])), { song: "music", video: "videos" });
});
