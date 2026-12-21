// Dialogs the Design top bar opens that other packages own (WP7: Designs, Music, Video, Share).
// Each registers its opener here; until one has, its button is off. The video dialog's
// finish() is the shell's (G12, G30), not this bar's.
export interface Slots {
  designs?(): void;
  music?(): void;
  video?(): void;
  share?(): void;
  videoOpen?(): boolean; // while the Video dialog shows, Undo, Redo and the clipboard do nothing (G27)
}
export const slots: Slots = {};
