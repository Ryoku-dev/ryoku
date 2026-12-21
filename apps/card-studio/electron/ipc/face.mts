// The moving face of a design whose face is QML: the Hub draws it, the window shows it.
import { CAPABILITY, faceRender } from "../face.mts";
import { access } from "../gates.mts";
import { check, type Context } from "./context.mts";
import { hubSchema } from "./core.mts";

const capable = () => hubSchema().then(schema => access(schema).capabilities.includes(CAPABILITY));

export function register(ctx: Context): void {
  ctx.handle("studio:face:render", p => {
    const q = check.object(p);
    return faceRender(check.id(q.id), check.md5(q.md5), capable);
  });
}
