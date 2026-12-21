// Typed call for electron/ipc/face.mts: the Hub's moving render of a design's QML face.
import { call } from "../bridge.ts";
import type { FaceState } from "../../render/core/types.ts";

// null: nothing yet and nothing wrong (a newer revision or a quit took over)
export const faceRender = (id: string, md5: string) => call<FaceState | null>("studio:face:render", { id, md5 });
