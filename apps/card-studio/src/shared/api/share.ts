// Typed calls for the system card's Share place (electron/ipc/share.mts). The own card leaves
// through Go only: `cards render own` draws it and `cards copy` hands the file to the clipboard,
// so the app never puts re-encoded pixels on the clipboard (design.md R24).
import { call } from "../bridge.ts";

/** What the worn design is, so the place can offer the shares the card can actually carry. */
export interface ShareState {
  /** the design this machine wears live, from `studio worn` */
  worn: { id: string; name: string } | null;
  /** the worn design draws a sticker: it is a Free canvas card, so its shares are signed */
  free: boolean;
  /** the worn design carries a verified video (design.md R40): the PNG alone can carry it */
  video: boolean;
  /** a video is there but could not be verified, so sharing is refused until Video opens again */
  videoFailed: boolean;
}

/** One share that finished. `path` is the file Go wrote; `shown` is it with ~ for the home folder. */
export interface ShareDone {
  path: string;
  shown: string;
  copied: boolean;
}

export interface ShareJob {
  job: "copy" | "save";
  /** false asks for the moving GIF, true for the still PNG */
  still: boolean;
}

export const state = () => call<ShareState>("studio:share:state");

/** Share PNG and Share GIF: `cards render own still|moving`, then `cards copy` for Copy. */
export const own = (job: ShareJob) => call<ShareDone>("studio:share:own", job);

/**
 * The Advanced rows of the system card's share, made from the worn design the way the design
 * share dialog makes them: `studio render <id>` with `--plane sticker` for the legacy sticker.
 */
export const worn = (options: { id: string; kind: "sticker" | "card"; job: "copy" | "save" }) =>
  call<ShareDone>("studio:share:worn", options);

/** The folder a share lands in, for the words that name it (CardShare.qml's tilde). */
export const pictures = () => call<string>("studio:share:pictures");

/** Back to stock (design.md R33): `profile reset`, with the old profile kept for the undo. */
export const stock = () => call<{ before: Record<string, unknown> }>("studio:share:stock");

/** Undo of Back to stock: the saved profile written back through `profile set`. */
export const restore = (profile: Record<string, unknown>) => call<void>("studio:share:restore", { profile });
