// Every pass: src/render/fx/<id>/index.ts default-exports a PassModule, found here by folder.
import type { PassModule } from "../core/types.ts";

const modules = import.meta.glob<{ default: PassModule }>("./*/index.ts", { eager: true });
export const passes: Record<string, PassModule> = Object.fromEntries(Object.values(modules).map(({ default: pass }) => [pass.id, pass]));
