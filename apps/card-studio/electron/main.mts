// Card Studio's main process: one window, one instance, studio:// for files, ryoku-hub for every
// change and the shell bus for `ryoku-shell studio open`. `--job <json>` runs headless instead
// and exits with the job's answer.
import { app, BrowserWindow, dialog, session, type Event } from "electron";
import { mkdirSync, readdirSync, rmSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { startBus } from "./bus.mts";
import { runJob } from "./ipc/bake.mts";
import { check, createContext } from "./ipc/context.mts";
import { registerAll } from "./ipc/index.mts";
import { xdg } from "./paths.mts";
import { registerScheme, serveScheme } from "./protocol.mts";
import { argvTarget, checkTarget, jobArg, parseOpen, type Target } from "./target.mts";
import { look, registerTheme } from "./theme.mts";
import { openWindow } from "./window.mts";

app.setName("Card Studio");
app.setDesktopName("ryoku-card-studio.desktop");
app.commandLine.appendSwitch("class", "ryoku-card-studio");
// the window needs no network; links open in the person's browser
app.commandLine.appendSwitch("host-resolver-rules", "MAP * ~NOTFOUND");
registerScheme();

let win: BrowserWindow | null = null;
const ctx = createContext(() => win ?? BrowserWindow.getAllWindows()[0] ?? null);

function common(): void {
  serveScheme();
  session.defaultSession.setPermissionRequestHandler((_contents, _permission, callback) => callback(false));
  session.defaultSession.setPermissionCheckHandler(() => false);
  registerAll(ctx);
}

const job = jobArg(process.argv);
if (job !== undefined) runHeadless(job);
else runApp();

// Chromium writes to its folder while it shuts down, so a job cannot remove its own: each job
// removes those of jobs whose process is gone.
function runHeadless(text: string): void {
  const alive = (pid: number) => {
    try { return process.kill(pid, 0); } catch (error) { return (error as NodeJS.ErrnoException).code === "EPERM"; }
  };
  for (const name of readdirSync(tmpdir())) {
    const pid = Number(/^card-studio-job-(\d+)$/.exec(name)?.[1]);
    if (pid && pid !== process.pid && !alive(pid)) rmSync(join(tmpdir(), name), { recursive: true, force: true });
  }
  const state = join(tmpdir(), `card-studio-job-${process.pid}`);
  mkdirSync(state, { mode: 0o700 });
  app.setPath("userData", state);
  app.on("window-all-closed", () => undefined);
  const finish = (code: number, answer: unknown) => {
    process.stdout.write(JSON.stringify(answer) + "\n");
    app.exit(code);
  };
  void app.whenReady().then(async () => {
    common();
    registerTheme(ctx);
    finish(0, await runJob(ctx, JSON.parse(text)));
  }).catch(error => finish(1, { error: (error as Error)?.message ?? String(error) }));
}

function runApp(): void {
  app.setPath("userData", join(xdg.state(), "ryoku", "card-studio"));
  const first = argvTarget(process.argv);
  if (!app.requestSingleInstanceLock(first as unknown as Record<string, unknown>)) {
    app.quit();
    return;
  }

  // a target that arrives before the window asked for its first one waits here
  let pending: Target | null = first;
  let ready = false;
  function present(target: Target): void {
    if (ready) ctx.send("studio:app:open", target);
    else if (target.section || target.project) pending = target;
    if (win?.isMinimized()) win.restore();
    win?.focus();
  }
  app.on("second-instance", (_event, argv, _cwd, data) => present(checkTarget(data) ?? argvTarget(argv)));

  // Quit waits for the window to say its design is saved. A window that does not answer in
  // 30 s gets a native question, so a stuck save never traps the person.
  let leaving = false;
  let waiting: NodeJS.Timeout | undefined;
  function holdQuit(event: Event): void {
    if (leaving) return;
    event.preventDefault();
    if (waiting) return;
    if (!ready || !win || win.webContents.isCrashed()) {
      leaving = true;
      app.quit();
      return;
    }
    ctx.send("studio:app:quit");
    waiting = setTimeout(async () => {
      const owner = win;
      const choice = owner && await dialog.showMessageBox(owner, {
        type: "warning", title: "Card Studio", message: "Card Studio is not answering",
        detail: "Your latest changes may not be saved.", buttons: ["Keep open", "Quit without saving"],
        defaultId: 0, cancelId: 0, noLink: true,
      });
      waiting = undefined;
      if (!choice || choice.response === 1) {
        leaving = true;
        app.quit();
      }
    }, 30_000);
  }
  ctx.handle("studio:app:ready", () => {
    ready = true;
    const target = pending ?? { section: "", project: null };
    pending = null;
    return target;
  });
  // {quit: true} once saved or the person chose to discard; {quit: false} keeps the window
  ctx.handle("studio:app:quit-ready", payload => {
    clearTimeout(waiting);
    waiting = undefined;
    if (check.object(payload).quit === true) {
      leaving = true;
      app.quit();
    }
  });
  app.on("before-quit", holdQuit);
  app.on("window-all-closed", () => app.quit());

  void app.whenReady().then(async () => {
    common();
    const stopTheme = registerTheme(ctx);
    const paper = (await look())?.variables["--paper"];
    win = openWindow({ background: /^#[0-9a-f]{6}/.test(paper ?? "") ? paper!.slice(0, 7) : "#050506" });
    win.on("close", holdQuit);
    win.on("closed", () => { win = null; ready = false; });
    win.webContents.on("render-process-gone", (_event, details) => {
      console.error(`card-studio: the window stopped (${details.reason})`);
      ready = false;
    });
    const bus = startBus({ open: arg => present(parseOpen(arg)) });
    app.on("will-quit", () => { bus.stop(); stopTheme(); });
  });
}
