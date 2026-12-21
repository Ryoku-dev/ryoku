// Renders a route of the built app in a hidden window and saves a PNG (npm run build first):
//   node scripts/shot.mjs '<route>' out.png [--size 630x880] [--gpu]
// The route is a hash such as '#/harness/scene/_demo?t=1' or '#/' for the shell. It waits for
// window.__harnessReady with nothing marked aria-busy or moving, and fails on __harnessError or
// after 30 s.
// Under node this starts Electron on itself in a sandbox (scripts/sandbox.mjs): SwiftShader on the
// headless platform, or with --gpu the box's own weston, where it fails unless WebGL2 runs on the
// GPU. --swiftshader, the default, is still accepted. Under Electron it does the work.
// The words are main's, as in the app: a box has no shell.json, so LANG (the caller's) picks the
// language, and RYOKU_I18N_DIR passes into the box to name a catalogue. Pin LANG for a golden that
// shows words; the line printed at the end names the language the page spoke.
import { writeFileSync } from "node:fs";
import { resolve } from "node:path";
import { fileURLToPath } from "node:url";

if (!process.versions.electron) {
  const { sandbox } = await import("./sandbox.mjs");
  const args = process.argv.slice(2);
  const option = name => { const at = args.indexOf(name); return at >= 0 ? args.splice(at, 2)[1] : undefined; };
  const flag = name => { const at = args.indexOf(name); return at >= 0 && args.splice(at, 1).length > 0; };
  const size = option("--size") ?? "630x880";
  const gpu = flag("--gpu");
  flag("--swiftshader");
  const [route, out] = args;
  const [width, height] = size.split("x").map(Number);
  if (!route || !out || args.length > 2 || !(width > 0 && height > 0)) {
    console.error("usage: node scripts/shot.mjs '<route>' out.png [--size 630x880] [--gpu]");
    process.exit(2);
  }
  const { default: electron } = await import("electron");
  const box = await sandbox({ gpu });
  // the headless platform's screen is 1 x 1 unless told otherwise, and a window never outgrows it
  const switches = ["--force-device-scale-factor=1"];
  if (!gpu) switches.push(`--ozone-override-screen-size=${Math.max(width, 1920)},${Math.max(height, 1080) + 100}`);
  const job = JSON.stringify({ route, out: resolve(out), width, height, gpu });
  const child = box.spawn(electron, [...switches, fileURLToPath(import.meta.url)],
    { stdio: "inherit", env: { CARD_STUDIO_SHOT: job, RYOKU_I18N_DIR: process.env.RYOKU_I18N_DIR } });
  const code = await new Promise(done => child.once("error", () => done(1)).once("exit", done));
  await box.close();
  process.exit(code ?? 1);
} else {
  const job = JSON.parse(process.env.CARD_STUDIO_SHOT ?? "{}");
  const { app } = await import("electron");
  const built = new URL("../dist-electron/", import.meta.url);
  const { registerScheme, serveScheme } = await import(new URL("protocol.mjs", built).href);
  const { openWindow } = await import(new URL("window.mjs", built).href);
  const { createContext } = await import(new URL("ipc/context.mjs", built).href);
  const { registerAll } = await import(new URL("ipc/index.mjs", built).href);
  const { registerTheme } = await import(new URL("theme.mjs", built).href);
  const { registerWords } = await import(new URL("i18n.mjs", built).href);
  const finish = code => app.exit(code);
  registerScheme();
  app.on("window-all-closed", () => undefined);
  void app.whenReady().then(async () => {
    serveScheme();
    let win = null;
    const ctx = createContext(() => win);
    registerAll(ctx);
    registerTheme(ctx);
    registerWords(ctx);
    ctx.handle("studio:app:ready", () => ({ section: "", project: null }));
    ctx.handle("studio:app:quit-ready", () => undefined);
    win = openWindow({ route: job.route, hidden: true, width: job.width, height: job.height });
    const deadline = Date.now() + 30_000;
    let seen = null;
    while (Date.now() < deadline) {
      seen = await win.webContents.executeJavaScript(`({
        ready: !!window.__harnessReady && !document.querySelector('[aria-busy="true"]') &&
          document.getAnimations().every(animation => animation.playState !== "running"),
        error: window.__harnessError ?? null, info: window.__harnessInfo ?? null, lang: document.documentElement.lang,
      })`).catch(() => null);
      if (seen?.ready || seen?.error) break;
      await new Promise(done => setTimeout(done, 100));
    }
    if (!seen?.ready) {
      console.error(`shot: ${seen?.error ?? "the page was not ready in 30 s"}`);
      return finish(1);
    }
    // what draws this page's WebGL2; --gpu takes nothing that runs on the CPU
    const webgl = app.getGPUFeatureStatus().webgl;
    const renderer = await win.webContents.executeJavaScript(`(() => {
      const gl = document.createElement("canvas").getContext("webgl2");
      const debug = gl?.getExtension("WEBGL_debug_renderer_info");
      return gl ? String(gl.getParameter(debug ? debug.UNMASKED_RENDERER_WEBGL : gl.RENDERER)) : null;
    })()`);
    if (job.gpu && (!webgl.startsWith("enabled") || !renderer || /swiftshader|llvmpipe|softpipe/i.test(renderer))) {
      console.error(`shot: --gpu found no WebGL2 on the GPU (webgl ${webgl}, renderer ${renderer})`);
      return finish(1);
    }
    const image = await win.webContents.capturePage(undefined, { stayHidden: true });
    writeFileSync(job.out, image.toPNG());
    console.log(JSON.stringify({ out: job.out, size: image.getSize(), webgl, renderer, lang: seen.lang, info: seen.info }));
    finish(0);
  }).catch(error => {
    console.error(`shot: ${error?.stack ?? error}`);
    finish(1);
  });
}
