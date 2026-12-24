// Every IPC area, each registering its own studio:<area>:<name> channels.
import * as assistant from "./assistant.mts";
import type { Context } from "./context.mts";
import * as core from "./core.mts";
import * as card from "./card.mts";
import * as profile from "./profile.mts";
import * as editor from "./editor.mts";
import * as files from "./files.mts";
import * as flows from "./flows.mts";
import * as share from "./share.mts";
import * as badge from "./badge.mts";
import * as account from "./account.mts";
import * as face from "./face.mts";
import * as cardfile from "./cardfile.mts";

export function registerAll(ctx: Context): void {
  for (const area of [core, editor, flows, assistant, card, profile, share, badge, account, face, cardfile, files]) area.register(ctx);
}
