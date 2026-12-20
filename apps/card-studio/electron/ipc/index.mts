// Every IPC area, each registering its own studio:<area>:<name> channels.
import * as assistant from "./assistant.mts";
import * as bake from "./bake.mts";
import type { Context } from "./context.mts";
import * as core from "./core.mts";
import * as editor from "./editor.mts";
import * as flows from "./flows.mts";

export function registerAll(ctx: Context): void {
  for (const area of [core, bake, editor, flows, assistant]) area.register(ctx);
}
