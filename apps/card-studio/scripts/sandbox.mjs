// Every Electron and ryoku-hub run from scripts/ and test/ goes through here (design.md R1), so a
// test window never joins the owner's shell bus, takes their Electron lock or reads their designs.
//
//   node scripts/sandbox.mjs [--gpu] -- <command...>
//   const box = await sandbox({ gpu }); box.spawn(...) or await box.run(...); await box.close();
//
// A box is a fresh folder under /tmp holding HOME, the XDG roots, TMPDIR and a private
// XDG_RUNTIME_DIR (mode 0700, no ryoku-shell.sock). The child's environment is built from an
// allowlist, so the owner's WAYLAND_DISPLAY, DISPLAY, DBUS_SESSION_BUS_ADDRESS,
// HYPRLAND_INSTANCE_SIGNATURE, NIRI_SOCKET and XDG_RUNTIME_DIR never reach it. ryoku-hub built from
// this worktree comes first on PATH; quickshell/hub and the QML import path point at the installed
// Hub QML, read only, so studio render and pack work. Electron gets a fresh --user-data-dir (its
// single-instance lock lives there) and draws with SwiftShader on the headless platform, opted in
// as Chromium now asks (the app's own pages are all it draws); --gpu starts a private headless
// weston in the box and runs Electron on it. Every child leads its own process group, which close()
// kills before it deletes the box, as does an exit or Ctrl-C. Four boxes at most run at once
// across all worktrees. Nothing run here needs a session bus (Electron logs that it has none and
// carries on); a run that does can wrap its command in dbus-run-session inside the box.
//
// The box never reaches the real Ryoni engine: a ryoku-ryoni-engine that fails and leaves a mark
// comes first on PATH, close() throws when the mark is there, and box.mockEngine() swaps in a quiet
// stand-in for a journey that can open the AI chat. A journey with a mock of its own puts it before
// box.env.PATH, as test/assistant-ui.test.mjs does.
import { execFileSync, spawn } from "node:child_process";
import { once } from "node:events";
import { chmodSync, copyFileSync, existsSync, lstatSync, mkdirSync, mkdtempSync, readFileSync, rmSync, symlinkSync, writeFileSync } from "node:fs";
import { constants, homedir, tmpdir } from "node:os";
import { basename, isAbsolute, join } from "node:path";
import { setTimeout as sleep } from "node:timers/promises";
import { fileURLToPath } from "node:url";

const REPO = fileURLToPath(new URL("../../../", import.meta.url));
const KEEP = /^(PATH|LANG|LC_[A-Z]+|TERM|TZ)$/;
export const SWIFTSHADER = ["--ozone-platform=headless", "--use-gl=angle", "--use-angle=swiftshader", "--enable-unsafe-swiftshader"];
export const GPU = ["--ozone-platform=wayland"];

// The cache every worktree of this user shares: the built ryoku-hub, the run slots and the parity
// output. It lives under the XDG cache dir, mode 0700 and owned by the caller, so another user
// cannot plant a ryoku-hub that a later run puts first on PATH.
export function sharedDir() {
  const dir = join(process.env.XDG_CACHE_HOME || join(homedir(), ".cache"), "ryoku-card-studio-dev");
  mkdirSync(dir, { recursive: true, mode: 0o700 });
  const info = lstatSync(dir);
  if (!info.isDirectory() || info.uid !== process.getuid()) throw new Error(`sandbox: ${dir} is not a folder of yours`);
  if (info.mode & 0o077) chmodSync(dir, 0o700);
  return dir;
}

// A shared machine may ask runs to queue for a display: CARD_STUDIO_GATE names the program that
// waits (exit 0 = go). Nothing runs when it is unset.
function gate() {
  const program = process.env.CARD_STUDIO_GATE;
  if (!program) return;
  if (!isAbsolute(program)) throw new Error("sandbox: CARD_STUDIO_GATE must be an absolute path");
  execFileSync(program, { stdio: "inherit" });
}

// ryoku-hub from this worktree, built once per content of ryoku/hub/backend. The tree id comes from
// the working tree through a copy of the index, so uncommitted Go never reuses an older binary.
export function hubDir() {
  const git = (args, env = {}) => execFileSync("git", ["-C", REPO, ...args], { encoding: "utf8", env: { ...process.env, ...env } }).trim();
  const index = join(tmpdir(), `card-studio-index-${process.pid}`);
  let tree;
  try {
    copyFileSync(git(["rev-parse", "--path-format=absolute", "--git-path", "index"]), index);
    git(["add", "-A", "--", "ryoku/hub/backend"], { GIT_INDEX_FILE: index });
    tree = git(["write-tree", "--prefix=ryoku/hub/backend/"], { GIT_INDEX_FILE: index });
  } finally {
    rmSync(index, { force: true });
  }
  const dir = join(sharedDir(), ".hub-cache", tree);
  if (!existsSync(join(dir, "ryoku-hub"))) {
    mkdirSync(dir, { recursive: true });
    // one build per tree at a time; whoever waited finds it built
    execFileSync("flock", [join(dir, ".lock"), "sh", "-c", 'test -x "$1/ryoku-hub" || { go build -C "$2" -o "$1/ryoku-hub.part" . && mv "$1/ryoku-hub.part" "$1/ryoku-hub"; }',
      "sh", dir, join(REPO, "ryoku/hub/backend")], { stdio: ["ignore", "inherit", "inherit"] });
  }
  return dir;
}

// One of four slots, held by a flock child until the box closes or this process ends.
async function takeSlot() {
  const slots = join(sharedDir(), ".slots");
  mkdirSync(slots, { recursive: true });
  for (let waited = false; ; waited = true) {
    for (let n = 0; n < 4; n++) {
      const holder = spawn("flock", ["-n", "-E", "75", join(slots, String(n)), "sh", "-c", "echo; exec cat"], { stdio: ["pipe", "pipe", "ignore"] });
      const held = await new Promise(resolve => {
        holder.stdout.once("data", () => resolve(true));
        holder.once("exit", () => resolve(false));
      });
      if (held) {
        holder.unref();
        holder.stdin.unref();
        holder.stdout.unref();
        return () => holder.stdin.end();
      }
    }
    if (!waited) console.error("sandbox: four runs are going; waiting for a slot");
    await sleep(500);
  }
}

const alive = group => {
  try { return process.kill(-group, 0); } catch (error) { return error.code === "EPERM"; }
};
const signal = (groups, name) => {
  for (const group of groups) try { process.kill(-group, name); } catch { /* gone */ }
};

// Open boxes, each closed by its leave() when this process exits. Ctrl-C or a kill would end it
// without that "exit" event, leaving the boxes' detached children running, so while a box is open
// those signals exit instead.
const open = new Set();
const SIGNALS = ["SIGINT", "SIGTERM", "SIGHUP"];
const quit = name => process.exit(128 + constants.signals[name]);
process.on("exit", () => { for (const leave of open) leave(); });

// SIGTERM, then SIGKILL after 2 s, then a moment for the kernel to finish
async function stopGroups(groups) {
  signal(groups, "SIGTERM");
  for (const [ms, next] of [[2000, "SIGKILL"], [1000, null]]) {
    for (const end = Date.now() + ms; groups.some(alive) && Date.now() < end;) await sleep(50);
    if (next && groups.some(alive)) signal(groups, next);
  }
}

export async function sandbox({ gpu = false } = {}) {
  gate();
  const hub = hubDir();
  const release = await takeSlot();
  const root = mkdtempSync(join(tmpdir(), "card-studio-box-"));
  const groups = [];
  // a caller that never closes still leaves nothing running
  const leave = () => { signal(groups, "SIGKILL"); rmSync(root, { recursive: true, force: true }); };
  if (!open.size) for (const name of SIGNALS) process.on(name, quit);
  open.add(leave);
  const env = Object.fromEntries(Object.entries(process.env).filter(([key]) => KEEP.test(key)));
  const roots = { HOME: "home", XDG_CONFIG_HOME: "config", XDG_DATA_HOME: "data", XDG_STATE_HOME: "state", XDG_CACHE_HOME: "cache", XDG_RUNTIME_DIR: "run", TMPDIR: "tmp" };
  for (const [key, name] of Object.entries(roots)) {
    env[key] = join(root, name);
    mkdirSync(env[key]);
    chmodSync(env[key], 0o700);
  }
  // the real engine is a Ryoni run on the owner's models: a journey that reaches it has missed its mock
  const guard = join(root, "engine-guard"), reached = join(root, "real-engine-reached");
  mkdirSync(guard);
  const engine = join(guard, "ryoku-ryoni-engine");
  writeFileSync(engine, `#!/bin/sh\necho "$*" >> "${reached}"\necho "sandbox: this run reached the real Ryoni engine; put a mock first on PATH (box.mockEngine())" >&2\nexit 97\n`, { mode: 0o755 });
  env.PATH = `${guard}:${hub}:${env.PATH || "/usr/bin:/bin"}`;
  const owner = process.env.HOME || homedir();
  mkdirSync(join(env.XDG_CONFIG_HOME, "quickshell"));
  symlinkSync(join(process.env.XDG_CONFIG_HOME || join(owner, ".config"), "quickshell", "hub"), join(env.XDG_CONFIG_HOME, "quickshell", "hub"));
  // Lithic and Ryoku.Ui for render.qml; the box's weston has no layer shell, so qs draws a window
  env.QML_IMPORT_PATH = env.QML2_IMPORT_PATH = `${join(env.XDG_CONFIG_HOME, "quickshell")}:${join(owner, ".local", "lib", "qt6", "qml")}`;
  env.RYOKU_STUDIO_SURFACE = "window";
  let closing;
  const box = {
    root, env, gpu,
    // detached: the child leads its own process group, which close() kills whole
    spawn(command, args = [], options = {}) {
      const switches = basename(command) === "electron" ? [...(gpu ? GPU : SWIFTSHADER), `--user-data-dir=${join(root, "electron")}`] : [];
      const child = spawn(command, [...switches, ...args], { ...options, env: { ...env, ...options.env }, detached: true });
      if (child.pid) groups.push(child.pid);
      return child;
    },
    // runs to the end and answers {code, signal, stdout, stderr}
    async run(command, args = [], { input, ...options } = {}) {
      const child = box.spawn(command, args, { ...options, stdio: ["pipe", "pipe", "pipe"] });
      const out = { stdout: "", stderr: "" };
      child.stdout.setEncoding("utf8").on("data", chunk => { out.stdout += chunk; });
      child.stderr.setEncoding("utf8").on("data", chunk => { out.stderr += chunk; });
      child.stdin.on("error", () => undefined).end(input);
      const [code, signal] = await once(child, "close");
      return { code, signal, ...out };
    },
    // a quiet engine: no models, and a chat turn that ends at once
    mockEngine() {
      writeFileSync(engine, `#!/bin/sh\ncat >/dev/null\ncase "$1" in\n  rpc) echo '{}' ;;\n  *) echo '{"done":true}' ;;\nesac\n`, { mode: 0o755 });
    },
    close: () => closing ??= (async () => {
      await stopGroups(groups);
      release();
      const hit = existsSync(reached);
      rmSync(root, { recursive: true, force: true, maxRetries: 3 });
      open.delete(leave);
      if (!open.size) for (const name of SIGNALS) process.off(name, quit);
      if (hit) throw new Error("sandbox: a journey reached the real Ryoni engine; call box.mockEngine() or put a mock first on PATH");
    })(),
  };
  if (gpu) {
    // weston.sh from docs/material/working.md, on the box's own runtime dir
    const weston = box.spawn("weston", ["--backend=headless", "--renderer=gl", "--width=2560", "--height=1600", "--socket=wl-box", "--idle-time=0",
      `--log=${join(root, "weston.log")}`], { stdio: "ignore" });
    let missing = "";
    weston.on("error", error => { missing = error.message; }); // no weston on this machine: a message, not a crash
    for (let i = 0; i < 100 && !existsSync(join(env.XDG_RUNTIME_DIR, "wl-box")) && weston.exitCode === null && !missing; i++) await sleep(50);
    if (!existsSync(join(env.XDG_RUNTIME_DIR, "wl-box"))) {
      const log = existsSync(join(root, "weston.log")) ? readFileSync(join(root, "weston.log"), "utf8").trim().split("\n").slice(-5).join("\n") : "";
      await box.close();
      throw new Error(`sandbox: the private weston did not start\n${missing || log}`);
    }
    env.WAYLAND_DISPLAY = "wl-box";
  }
  return box;
}

if (process.argv[1] === fileURLToPath(import.meta.url)) {
  const args = process.argv.slice(2);
  const at = args.indexOf("--");
  if (at < 0 || at + 1 >= args.length || args.slice(0, at).some(arg => arg !== "--gpu")) {
    console.error("usage: node scripts/sandbox.mjs [--gpu] -- <command...>");
    process.exit(2);
  }
  const box = await sandbox({ gpu: at > 0 });
  const child = box.spawn(args[at + 1], args.slice(at + 2), { stdio: "inherit" });
  child.once("error", error => console.error(`sandbox: ${args[at + 1]}: ${error.message}`));
  const [code, signal] = await new Promise(done => child.once("close", (...end) => done(end)));
  await box.close();
  process.exit(code < 0 ? 127 : code ?? 128 + (constants.signals[signal] ?? 1));
}
