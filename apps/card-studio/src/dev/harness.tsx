// One card, plane, pass or scene at a fixed time for shots and parity:
//   #/harness/<card|plane|fx|scene>/<name>?t=<seconds>&w=&h=&...
// Each kind is a function its area exports, so areas fill their own route and nobody edits this
// file. It draws through the window's one renderer, whose canvas it shows at w x h (630 x 880),
// and sets window.__harnessReady (or __harnessError) and __harnessInfo; scripts/shot.mjs captures.
import { useEffect, useRef } from "react";
import { harnessCard } from "../render/card/harness.ts";
import { createRenderContext } from "../render/core/context.ts";
import { harnessPlane } from "../render/core/harness.ts";
import type { RenderContext } from "../render/core/types.ts";
import { harnessFx } from "../render/fx/harness.ts";
import { harnessScene } from "../render/scenes/harness.ts";

const kinds: Record<string, (ctx: RenderContext, name: string, query: URLSearchParams) => Promise<void>> = {
  card: harnessCard, plane: harnessPlane, fx: harnessFx, scene: harnessScene,
};

async function draw(host: HTMLElement, route: string) {
  const [path, search = ""] = route.slice("#/harness/".length).split("?");
  const [kind, ...name] = path.split("/");
  const query = new URLSearchParams(search);
  const ctx = createRenderContext();
  const { renderer } = ctx;
  renderer.setSize(Number(query.get("w")) || 630, Number(query.get("h")) || 880);
  renderer.domElement.className = "harness";
  host.append(renderer.domElement);
  const gl = renderer.getContext();
  const debug = gl.getExtension("WEBGL_debug_renderer_info");
  window.__harnessInfo = { webgl2: gl instanceof WebGL2RenderingContext, renderer: gl.getParameter(debug ? debug.UNMASKED_RENDERER_WEBGL : gl.RENDERER) };
  const run = kinds[kind];
  if (!run) throw new Error(`There is no harness kind ${kind}.`);
  await run(ctx, name.join("/"), query);
  gl.finish();
}

export function Harness({ route }: { route: string }) {
  const host = useRef<HTMLDivElement>(null);
  useEffect(() => {
    draw(host.current!, route).then(
      () => requestAnimationFrame(() => { window.__harnessReady = true; }),
      error => { window.__harnessError = String(error?.message ?? error); },
    );
  }, []);
  return <div ref={host} />;
}
