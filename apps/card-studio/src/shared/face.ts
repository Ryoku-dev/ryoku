// A design with a QML face is drawn by the Hub. This asks for the render of the saved revision once
// the revision has held still, so typing in the editor does not start a render per keystroke.
import { useEffect, useState } from "react";
import type { FaceState } from "../render/core/types.ts";
import { faceRender } from "./api/face.ts";

const SETTLE_MS = 700;

/** The face render for design `id` at its saved `md5`; null while it is not here, undefined never. */
export function useFaceRender(id: string, hasFace: boolean, md5: string | null): FaceState | null {
  const [state, setState] = useState<{ id: string; face: FaceState } | null>(null);
  useEffect(() => {
    if (!id || !hasFace || !md5) return;
    let alive = true;
    const timer = setTimeout(() => {
      // the last picture stays up while a newer revision draws
      faceRender(id, md5).then(face => { if (alive && face) setState({ id, face }); },
        error => { if (alive) setState({ id, face: { failed: (error as Error).message } }); });
    }, SETTLE_MS);
    return () => { alive = false; clearTimeout(timer); };
  }, [id, hasFace, md5]);
  return hasFace && state?.id === id ? state.face : null;
}
