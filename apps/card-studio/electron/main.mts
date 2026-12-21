// Card Studio's main process: one window, one instance, studio:// for files, ryoku-hub for every
// change and the shell bus for `ryoku-shell studio open`.
import { app, BrowserWindow, dialog, ipcMain, session, type Event } from "electron";
import { once } from "node:events";
import { join } from "node:path";
import { setTimeout as sleep } from "node:timers/promises";
import { startBus } from "./bus.mts";
import { hasWebGL2 } from "./gates.mts";
import { registerWords, tr } from "./i18n.mts";
import { check, createContext } from "./ipc/context.mts";
import { registerAll } from "./ipc/index.mts";
import { xdg } from "./paths.mts";
import { onQuitWaitPause, QUIT_WAIT_MS, quitWaitPaused, whileAsking, windowAsking } from "./quit.mts";
import { registerScheme, serveScheme } from "./protocol.mts";
import { argvTarget, checkTarget, parseOpen, type Target } from "./target.mts";
import { look, registerTheme } from "./theme.mts";
import { openWindow, trustedFrame } from "./window.mts";

app.setName("Card Studio");
app.setDesktopName("ryoku-card-studio.desktop");
app.commandLine.appendSwitch("class", "ryoku-card-studio");
// the window needs no network; links open in the person's browser
app.commandLine.appendSwitch("host-resolver-rules", "MAP * ~NOTFOUND");
// the window needs no network and no second service process: the network service runs inside the
// browser process, which leaves out one process and about 80 MiB of resident memory (R15)
app.commandLine.appendSwitch("enable-features", "NetworkServiceInProcess2");
registerScheme();

// the launcher's sign to open the QML Studio instead (R5); 75 is the shell's qsLockBusy
const NO_WEBGL2 = 78;

let win: BrowserWindow | null = null;
const ctx = createContext(() => win ?? BrowserWindow.getAllWindows()[0] ?? null);

runApp();

function runApp(): void {
  // a run with its own --user-data-dir (every sandboxed one) keeps its state there
  if (!app.commandLine.hasSwitch("user-data-dir")) app.setPath("userData", join(xdg.state(), "ryoku", "card-studio"));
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
    // a window still hidden behind the WebGL2 check stays hidden until it passes
    if (!win?.isVisible()) return;
    if (win.isMinimized()) win.restore();
    win.focus();
  }
  app.on("second-instance", (_event, argv, _cwd, data) => present(checkTarget(data) ?? argvTarget(argv)));

  // Quit waits for the window to say its design is saved and its media jobs are done. A window
  // that does not answer in QUIT_WAIT_MS gets a native question, so a stuck save never traps the
  // person. The wait is paused while a question is on screen, and a second close during a quit does nothing.
  let leaving = false;
  let quitting = false;
  let waiting: NodeJS.Timeout | undefined;
  function arm(): void {
    clearTimeout(waiting);
    waiting = undefined;
    if (!quitting || quitWaitPaused()) return;
    waiting = setTimeout(async () => {
      waiting = undefined;
      const owner = win;
      const choice = owner && await whileAsking(dialog.showMessageBox(owner, {
        type: "warning", title: "Card Studio", message: tr("Card Studio is not answering"),
        detail: tr("Your latest changes may not be saved."), buttons: [tr("Keep open"), tr("Quit without saving")],
        defaultId: 0, cancelId: 0, noLink: true,
      }));
      if (!choice || choice.response === 1) {
        leaving = true;
        app.quit();
      }
    }, QUIT_WAIT_MS);
  }
  onQuitWaitPause(arm); // a question closing starts the whole wait again
  function holdQuit(event: Event): void {
    if (leaving) return;
    event.preventDefault();
    if (quitting) return;
    if (!ready || !win || win.webContents.isCrashed()) {
      leaving = true;
      app.quit();
      return;
    }
    quitting = true;
    ctx.send("studio:app:quit");
    arm();
  }
  ctx.handle("studio:app:ready", () => {
    ready = true;
    const target = pending ?? { section: "", project: null };
    pending = null;
    return target;
  });
  // the window's own question is on screen (or answered): the quit watchdog waits for it
  ctx.handle("studio:app:asking", payload => windowAsking(check.object(payload).asking === true));
  // {quit: true} once saved or the person chose to discard; {quit: false} keeps the window
  ctx.handle("studio:app:quit-ready", payload => {
    quitting = false;
    arm();
    if (check.object(payload).quit === true) {
      leaving = true;
      app.quit();
    }
  });
  app.on("before-quit", holdQuit);
  app.on("window-all-closed", () => app.quit());
  // the preload's one report: did this window get a real WebGL2 context
  const webgl = new Promise<unknown>(resolve =>
    ipcMain.once("studio:app:webgl", (event, report) => resolve(trustedFrame(event.senderFrame) ? report : null)));

  void app.whenReady().then(async () => {
    serveScheme();
    session.defaultSession.setPermissionRequestHandler((_contents, _permission, callback) => callback(false));
    session.defaultSession.setPermissionCheckHandler(() => false);
    registerAll(ctx);
    const stopTheme = registerTheme(ctx);
    const stopWords = registerWords(ctx);
    let stopBus = () => {};
    app.on("will-quit", () => { stopBus(); stopTheme(); stopWords(); });
    const paper = (await look())?.variables["--paper"];
    win = openWindow({ background: /^#[0-9a-f]{6}/.test(paper ?? "") ? paper!.slice(0, 7) : "#050506" });
    win.on("close", holdQuit);
    win.on("closed", () => { win = null; ready = false; });
    // A window that dies is reloaded once (the open design is saved or lost with it); one that dies
    // again quits cleanly, so the next open starts fresh instead of serving a dead window.
    let reloaded = false;
    win.webContents.on("render-process-gone", (_event, details) => {
      console.error(`card-studio: the window stopped (${details.reason})`);
      ready = false;
      quitting = false;
      windowAsking(false);
      if (!win || win.isDestroyed() || details.reason === "clean-exit") return;
      if (reloaded) {
        leaving = true;
        app.quit();
      } else {
        reloaded = true;
        win.webContents.reload();
      }
    });
    // R5: the studio draws with WebGL2; without it (or a window that never paints) the launcher
    // opens the QML Studio. R28: the bus serves only once the window is up to be seen.
    const report = await Promise.race([
      Promise.all([webgl, once(win, "ready-to-show"), app.getGPUInfo("basic")]).then(([report]) => report),
      sleep(20_000, null),
    ]);
    if (!win || win.isDestroyed()) return; // quit while it started
    if (!hasWebGL2(app.getGPUFeatureStatus(), report)) {
      console.error("card-studio: this session has no WebGL2, so the QML Studio opens instead");
      app.exit(NO_WEBGL2);
      return;
    }
    win.show();
    const bus = startBus({ open: arg => present(parseOpen(arg)) });
    stopBus = () => bus.stop();
  });
}
