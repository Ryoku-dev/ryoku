// Renders a route of the built app in a hidden window and saves a PNG (npm run build first):
//   node scripts/shot.mjs '<route>' out.png [--size 630x880] [--swiftshader]
// The route is a hash such as '#/harness/scene/_demo?t=1' or '#/' for the shell. It waits for
// window.__harnessReady with nothing marked aria-busy or moving, and fails on __harnessError or
// after 30 s.
// Under node this starts Electron on itself; under Electron it does the work. It never joins
// the shell bus, and its Electron state lives in a temporary folder it removes afterwards.
import { spawn } from "node:child_process";
import { mkdtempSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join, resolve } from "node:path";
import { fileURLToPath } from "node:url";

if (!process.versions.electron) {
  const args = process.argv.slice(2);
  const flag = name => args.includes(name);
  const option = name => { const at = args.indexOf(name); return at >= 0 ? args.splice(at, 2)[1] : undefined; };
  const size = option("--size") ?? "630x880";
  const swiftshader = flag("--swiftshader");
  const [route, out] = args.filter(arg => arg !== "--swiftshader");
  const [width, height] = size.split("x").map(Number);
  if (!route || !out || !(width > 0 && height > 0)) {
    console.error("usage: node scripts/shot.mjs '<route>' out.png [--size 630x880] [--swiftshader]");
    process.exit(2);
  }
  const { default: electron } = await import("electron");
  const switches = ["--force-device-scale-factor=1"];
  // SwiftShader draws WebGL on the CPU, and the headless platform needs no display at all
  // (its screen is 1 x 1 unless told otherwise, and a window never outgrows its screen)
  if (swiftshader) {
    switches.push("--use-gl=angle", "--use-angle=swiftshader", "--enable-unsafe-swiftshader", "--ozone-platform=headless",
      `--ozone-override-screen-size=${Math.max(width, 1920)},${Math.max(height, 1080) + 100}`);
  }
  // Chromium writes to its folder until it has exited, so this side removes it
  const state = mkdtempSync(join(tmpdir(), "card-studio-shot-"));
  const env = { ...process.env, CARD_STUDIO_SHOT: JSON.stringify({ route, out: resolve(out), width, height, state }) };
  delete env.ELECTRON_RUN_AS_NODE;
  const child = spawn(electron, [...switches, fileURLToPath(import.meta.url)], { stdio: "inherit", env });
  child.on("exit", code => {
    rmSync(state, { recursive: true, force: true });
    process.exit(code ?? 1);
  });
} else {
  const job = JSON.parse(process.env.CARD_STUDIO_SHOT ?? "{}");
  const { app } = await import("electron");
  const built = new URL("../dist-electron/", import.meta.url);
  const { registerScheme, serveScheme } = await import(new URL("protocol.mjs", built).href);
  const { openWindow } = await import(new URL("window.mjs", built).href);
  const { createContext } = await import(new URL("ipc/context.mjs", built).href);
  const { registerAll } = await import(new URL("ipc/index.mjs", built).href);
  const { registerTheme } = await import(new URL("theme.mjs", built).href);
  const finish = code => app.exit(code);
  registerScheme();
  app.setPath("userData", job.state);
  app.on("window-all-closed", () => undefined);
  void app.whenReady().then(async () => {
    serveScheme();
    let win = null;
    const ctx = createContext(() => win);
    registerAll(ctx);
    registerTheme(ctx);
    ctx.handle("studio:app:ready", () => ({ section: "", project: null }));
    ctx.handle("studio:app:quit-ready", () => undefined);
    win = openWindow({ route: job.route, hidden: true, width: job.width, height: job.height });
    const deadline = Date.now() + 30_000;
    let seen = null;
    while (Date.now() < deadline) {
      seen = await win.webContents.executeJavaScript(`({
        ready: !!window.__harnessReady && !document.querySelector('[aria-busy="true"]') &&
          document.getAnimations().every(animation => animation.playState !== "running"),
        error: window.__harnessError ?? null, info: window.__harnessInfo ?? null,
      })`).catch(() => null);
      if (seen?.ready || seen?.error) break;
      await new Promise(done => setTimeout(done, 100));
    }
    if (!seen?.ready) {
      console.error(`shot: ${seen?.error ?? "the page was not ready in 30 s"}`);
      return finish(1);
    }
    const image = await win.webContents.capturePage(undefined, { stayHidden: true });
    writeFileSync(job.out, image.toPNG());
    console.log(JSON.stringify({ out: job.out, size: image.getSize(), info: seen.info }));
    finish(0);
  }).catch(error => {
    console.error(`shot: ${error?.stack ?? error}`);
    finish(1);
  });
}
