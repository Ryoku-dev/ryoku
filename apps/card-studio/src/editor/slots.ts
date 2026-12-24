// Dialogs the Design top bar opens that other packages own (WP7: Designs, Music, Video, Share).
// Each registers its opener here; until one has, its button is off. The video dialog's
// finish() is the shell's (G12, G30), not this bar's. Each shows as a modal dialog
// (aria-modal), which is what stops Design's Undo, Redo and clipboard keys meanwhile.
import { openDesigns } from "../flows/designs.tsx";
import { openMusic } from "../flows/music/index.tsx";
import { openShare } from "../flows/share.tsx";
import { openVideo, videoOpen } from "../flows/video/index.tsx";
import { toast } from "../shell/toasts.tsx";
import { store } from "../store/index.ts";

export interface Slots {
  designs?(): void;
  music?(): void;
  video?(): void;
  share?(): void;
  videoOpen?(): boolean; // while the Video dialog shows, Undo, Redo and the clipboard do nothing (G27)
}
export const slots: Slots = {
  designs: openDesigns,
  music: () => openMusic(store),
  video: () => openVideo(store),
  share: () => void openShare().catch(error => toast((error as Error).message, { error: true })),
  videoOpen,
};
