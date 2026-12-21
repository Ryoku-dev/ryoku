// The isolation every Electron and ryoku-hub run gets (design.md R1): scripts/ and the tests reach
// them only through scripts/sandbox.mjs, and a boxed child sees the box and nothing of the session.
import assert from "node:assert/strict";
import { existsSync, globSync, readdirSync, readFileSync, statSync } from "node:fs";
import { execFileSync } from "node:child_process";
import { chmod, mkdir, mkdtemp, rm, symlink, writeFile } from "node:fs/promises";
import { once } from "node:events";
import { tmpdir } from "node:os";
import { dirname, join, relative, resolve } from "node:path";
import { test } from "node:test";
import { GPU, hubDir, sandbox, sharedDir, SWIFTSHADER } from "../scripts/sandbox.mjs";

const app = join(import.meta.dirname, "..");
const WRAPPER = ["scripts/sandbox.mjs", "scripts/sandbox.d.mts"];
const SELF = "test/sandbox.test.ts"; // names what it looks for
// the one tool in src/ that starts processes: it runs only the sandbox's own scripts (checked below)
const PARITY = "src/render/fx/parity/parity.mjs";
const IMPORT = /\bfrom\s+"(\.[^"]+)"|\bimport\(\s*"(\.[^"]+)"/g;

// the electron/ modules a file loads, directly or through each other
function reaches(file: string, seen = new Set<string>()): Set<string> {
  for (const match of readFileSync(file, "utf8").matchAll(IMPORT)) {
    const target = resolve(dirname(file), match[1] ?? match[2]);
    if (!target.startsWith(join(app, "electron") + "/") || seen.has(target) || !existsSync(target)) continue;
    seen.add(target);
    reaches(target, seen);
  }
  return seen;
}
const runsHub = (file: string) => /child_process/.test(readFileSync(file, "utf8")) && /"ryoku-hub"/.test(readFileSync(file, "utf8"));
// a fake ryoku-hub written into a folder that then goes first on PATH, as test/hub.test.mts does
// or the whole process taking the box's environment, as test/share-real-ui.test.mjs does
const fakesHub = (text: string) => {
  if (text.includes('from "../scripts/sandbox.mjs"') && text.includes("Object.assign(process.env, box.env)")) return true;
  const dir = /writeFile\(join\((\w+), "ryoku-hub"\)/.exec(text)?.[1];
  return !!dir && text.includes(`process.env.PATH = \`\${${dir}}:`);
};

test("scripts and tests start Electron and ryoku-hub only through the sandbox", () => {
  // npm test also runs the tests kept beside the code in src/
  const files = ["scripts", "test"].flatMap(dir => readdirSync(join(app, dir), { recursive: true, withFileTypes: true })
    .filter(entry => entry.isFile()).map(entry => relative(app, join(entry.parentPath, entry.name))))
    .concat(globSync("src/**/*.test.*", { cwd: app }), globSync("src/**/*.{mjs,mts,ts,tsx,js,sh}", { cwd: app }).filter(file => !/\.test\./.test(file)));
  assert.ok(files.includes("test/hub.test.mts") && files.includes("scripts/shot.mjs") && files.includes("src/render/core/core.test.ts"));
  const found: string[] = [];
  for (const file of files) {
    if (WRAPPER.includes(file) || file === SELF) continue;
    if (file === PARITY) { // spawnSync is allowed only for the shot, the box and the compare script
      const text = readFileSync(join(app, file), "utf8");
      const runs = [...text.matchAll(/\brun\(\s*"[^"]*",\s*([^,]+),\s*\[\s*([^,\]]+)/g)].map(([, command, first]) => `${command.trim()} ${first.trim()}`);
      for (const one of runs) if (!/^("node" "scripts\/(shot|sandbox)\.mjs"|python\[0\] \.\.\.python\.slice\(1\))$/.test(one)) found.push(`${file} runs ${one} outside the sandbox`);
      assert.ok(runs.length === 3 && (text.match(/spawnSync\(/g) ?? []).length === 1, "parity.mjs starts something this scan does not know");
      continue;
    }
    const text = readFileSync(join(app, file), "utf8");
    if (/child_process/.test(text)) found.push(`${file} starts processes itself`);
    if ((/\.(sh|bash)$/.test(file) || text.startsWith("#!")) && /\b(electron|ryoku-hub)\b/.test(text) && !text.includes("sandbox.mjs")) {
      found.push(`${file} runs electron or ryoku-hub outside the sandbox`);
    }
    for (const module of /\.test\./.test(file) || !file.startsWith("src/") ? reaches(join(app, file)) : []) { // shipped src/ code may load hub.mts
      if (runsHub(module) && !fakesHub(text)) found.push(`${file} loads ${relative(app, module)}, which runs ryoku-hub, with no fake first on PATH`);
    }
  }
  assert.deepEqual(found, []);
});

// what a boxed "electron" sees: its argv and environment
async function fakeElectron(t: test.TestContext): Promise<string> {
  const dir = await mkdtemp(join(tmpdir(), "card-studio-fake-"));
  t.after(() => rm(dir, { recursive: true, force: true }));
  await writeFile(join(dir, "electron"), "#!/usr/bin/env node\nconsole.log(JSON.stringify({ argv: process.argv.slice(2), env: process.env }));\n");
  await chmod(join(dir, "electron"), 0o755);
  return join(dir, "electron");
}

// the owner's session, as a run started from their terminal would carry it
const SESSION = {
  WAYLAND_DISPLAY: "wayland-1", DISPLAY: ":0", DBUS_SESSION_BUS_ADDRESS: "unix:path=/run/user/1000/bus",
  HYPRLAND_INSTANCE_SIGNATURE: "owner", NIRI_SOCKET: "/run/user/1000/niri.sock", ELECTRON_RUN_AS_NODE: "1",
};
const SET = ["HOME", "XDG_CONFIG_HOME", "XDG_DATA_HOME", "XDG_STATE_HOME", "XDG_CACHE_HOME", "XDG_RUNTIME_DIR", "TMPDIR"];

test("a boxed child gets the box's roots, the worktree's ryoku-hub and none of the session", { timeout: 300_000 }, async t => {
  Object.assign(process.env, SESSION, { XDG_RUNTIME_DIR: "/run/user/1000" });
  const electron = await fakeElectron(t);
  const box = await sandbox();
  t.after(() => box.close());
  const { code, stdout, stderr } = await box.run(electron, ["app"]);
  assert.equal(code, 0, stderr);
  const seen = JSON.parse(stdout) as { argv: string[]; env: Record<string, string> };
  assert.deepEqual(seen.argv, [...SWIFTSHADER, `--user-data-dir=${join(box.root, "electron")}`, "app"]);
  for (const key of Object.keys(seen.env)) {
    assert.ok(/^(PATH|LANG|LC_[A-Z]+|TERM|TZ)$/.test(key) || [...SET, "QML_IMPORT_PATH", "QML2_IMPORT_PATH", "RYOKU_STUDIO_SURFACE"].includes(key), `${key} reached the box`);
  }
  for (const key of SET) assert.ok(seen.env[key].startsWith(box.root + "/"), `${key} is ${seen.env[key]}`);
  // the private runtime dir: the child's own, 0700, and no ryoku-shell.sock to reach the shell bus
  assert.equal(statSync(seen.env.XDG_RUNTIME_DIR).mode & 0o777, 0o700);
  assert.deepEqual(readdirSync(seen.env.XDG_RUNTIME_DIR), []);
  assert.equal(seen.env.PATH.split(":")[0], join(box.root, "engine-guard"));
  assert.equal(seen.env.PATH.split(":")[1], hubDir());
  assert.ok(statSync(join(hubDir(), "ryoku-hub")).mode & 0o100);
});

test("a run that reaches the real Ryoni engine fails loudly, and a mock engine is quiet", { timeout: 300_000 }, async () => {
  const loud = await sandbox();
  const hit = await loud.run("ryoku-ryoni-engine", ["oni-helper"]);
  assert.equal(hit.code, 97);
  assert.match(hit.stderr, /real Ryoni engine/);
  await assert.rejects(loud.close(), /reached the real Ryoni engine/);
  const quiet = await sandbox();
  quiet.mockEngine();
  const answer = await quiet.run("ryoku-ryoni-engine", ["rpc"], { input: "{}" });
  assert.equal(answer.code, 0, answer.stderr);
  assert.equal(answer.stdout.trim(), "{}");
  await quiet.close();
});

// every journey that starts the app can open the AI chat, so it mocks the engine (or brings its own)
test("each journey that starts Electron mocks the Ryoni engine", () => {
  const journeys = globSync(["test/*-ui.test.mjs", "src/**/*-ui.test.mjs"], { cwd: app });
  const bare = journeys.filter(file => {
    const text = readFileSync(join(app, file), "utf8");
    return /await sandbox\(/.test(text) && !/mockEngine\(\)|"ryoku-ryoni-engine"/.test(text);
  });
  assert.ok(journeys.length > 5);
  assert.deepEqual(bare, []);
});

const weston = (process.env.PATH ?? "").split(":").some(dir => existsSync(join(dir, "weston")));
test("--gpu gives the child the box's own weston", { skip: !weston && "weston is not installed", timeout: 300_000 }, async t => {
  Object.assign(process.env, SESSION);
  const electron = await fakeElectron(t);
  const box = await sandbox({ gpu: true });
  t.after(() => box.close());
  const seen = JSON.parse((await box.run(electron, ["app"])).stdout) as { argv: string[]; env: Record<string, string> };
  assert.deepEqual(seen.argv, [...GPU, `--user-data-dir=${join(box.root, "electron")}`, "app"]);
  assert.equal(seen.env.WAYLAND_DISPLAY, "wl-box");
  assert.ok(statSync(join(seen.env.XDG_RUNTIME_DIR, "wl-box")).isSocket());
  assert.ok(seen.env.XDG_RUNTIME_DIR.startsWith(box.root + "/"));
  for (const key of Object.keys(SESSION)) if (key !== "WAYLAND_DISPLAY") assert.equal(seen.env[key], undefined, key);
});

test("--gpu without a weston on PATH is an error with a reason, not a crash", { timeout: 60_000 }, async t => {
  const bin = await mkdtemp(join(tmpdir(), "card-studio-nowes-"));
  t.after(() => rm(bin, { recursive: true, force: true }));
  // only what the box itself needs; the real PATH is back before the assertion
  for (const tool of ["git", "flock", "sh", "cat"]) await symlink(execFileSync("which", [tool], { encoding: "utf8" }).trim(), join(bin, tool));
  const path = process.env.PATH;
  process.env.PATH = bin;
  try {
    await assert.rejects(sandbox({ gpu: true }), /private weston did not start[^]*weston/);
  } finally {
    process.env.PATH = path;
  }
});

test("close stops what a child started and removes the box", { timeout: 300_000 }, async () => {
  const box = await sandbox();
  const child = box.spawn("sh", ["-c", "sleep 300 & echo $!; wait"], { stdio: ["ignore", "pipe", "ignore"] });
  const [line] = await once(child.stdout!, "data");
  const grandchild = Number(String(line).trim());
  assert.ok(grandchild > 0);
  await box.close();
  assert.throws(() => process.kill(grandchild, 0), { code: "ESRCH" });
  assert.equal(existsSync(box.root), false);
});

test("npm test runs one test file at a time, as each box starts a weston of its own", () => {
  const script = JSON.parse(readFileSync(join(app, "package.json"), "utf8")).scripts.test as string;
  assert.match(script, /--test-concurrency=1\b/);
});

test("the shared cache lives under the XDG cache dir, private to its owner", async (t) => {
  const cache = await mkdtemp(join(tmpdir(), "card-studio-xdg-"));
  const before = process.env.XDG_CACHE_HOME;
  process.env.XDG_CACHE_HOME = cache;
  t.after(async () => {
    if (before === undefined) delete process.env.XDG_CACHE_HOME; else process.env.XDG_CACHE_HOME = before;
    await rm(cache, { recursive: true, force: true });
  });
  const dir = join(cache, "ryoku-card-studio-dev");
  await mkdir(dir, { mode: 0o755 });
  await chmod(dir, 0o755);
  assert.equal(sharedDir(), dir);
  assert.equal(statSync(dir).mode & 0o777, 0o700);
});

test("no tracked script, README or doc names a path in /var/tmp", () => {
  const notes = readdirSync(app, { recursive: true, encoding: "utf8" })
    .filter(file => file.endsWith(".md") && !/(^|\/)(node_modules|dist[^/]*)\//.test(file));
  assert.ok(notes.includes("README.md"));
  for (const file of ["scripts/sandbox.mjs", "scripts/parity.mjs", ...notes]) {
    assert.doesNotMatch(readFileSync(join(app, file), "utf8"), /\/var\/tmp/, file);
  }
});

test("a gate runs only when CARD_STUDIO_GATE names one", async (t) => {
  const dir = await mkdtemp(join(tmpdir(), "card-studio-gate-"));
  const before = process.env.CARD_STUDIO_GATE;
  t.after(async () => {
    if (before === undefined) delete process.env.CARD_STUDIO_GATE; else process.env.CARD_STUDIO_GATE = before;
    await rm(dir, { recursive: true, force: true });
  });
  const gate = join(dir, "gate.sh");
  await writeFile(gate, `#!/bin/sh\necho ran >> "${dir}/ran"\n`, { mode: 0o755 });
  delete process.env.CARD_STUDIO_GATE;
  await (await sandbox()).close();
  assert.equal(existsSync(join(dir, "ran")), false);
  process.env.CARD_STUDIO_GATE = gate;
  await (await sandbox()).close();
  assert.equal(readFileSync(join(dir, "ran"), "utf8"), "ran\n");
  process.env.CARD_STUDIO_GATE = "gate.sh";
  await assert.rejects(sandbox(), /absolute/);
});
