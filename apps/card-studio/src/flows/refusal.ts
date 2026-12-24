// Why a share failed, as a sentence a person can act on (CardShare.qml's refusal).
import { StudioError } from "../shared/bridge.ts";
import { tr } from "../shared/i18n.ts";

export function refusal(error: unknown, pictures: string): string {
  if (error instanceof StudioError) {
    if (error.kind === "timeout") return tr("That took too long, so Card Studio stopped waiting. Try again.");
    if (error.kind === "missing") return tr("The card tool is missing from this Ryoku install. Update Ryoku, then try again.");
    if (error.kind === "input") return error.message;
  }
  const text = (error instanceof Error ? error.message : String(error ?? "")).trim();
  if (/no space left/i.test(text)) return tr("The disk is full, so the card could not be saved. Free some space, then press Retry.");
  if (/wl-copy/i.test(text)) return tr("The card could not be put on the clipboard. Save it instead, or press Retry.");
  if (/too large to send in a chat/i.test(text)) return tr("The GIF is too large to send. Try Share PNG or shorten your music clip.");
  if (/picture exceeds the size limit/i.test(text)) return tr("The card is too large. Shorten the music clip or reduce the artwork size.");
  if (/music|audio/i.test(text)) return tr("The music could not be included. Choose the clip again or remove it in Card Studio.");
  if (/could not be read back|read back as another card/i.test(text)) return tr("The moving card's code did not come out readable, so it was not shared. Press Retry.");
  if (/needs ffmpeg/i.test(text)) return tr("Sharing a moving card needs ffmpeg, which this Ryoku install is missing. Update Ryoku, then try again.");
  if (/permission denied|read-only file system|operation not permitted/i.test(text)) return tr("Card Studio is not allowed to write in %1. Check the folder's permissions, then press Retry.", pictures);
  if (/video changed/i.test(text)) return tr("The video changed. Share the card again.");
  if (/no such file|not a directory/i.test(text)) return tr("%1 is not there. Create it, then press Retry.", pictures);
  return tr("The card could not be made. Press Retry.");
}
