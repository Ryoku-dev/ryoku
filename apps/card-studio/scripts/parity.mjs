// The web plane renderer against the QML one (npm run build first; src/render/core/README.md):
//   node scripts/parity.mjs [--only crest,fox] [--at 0,1.25] [--fixtures] [--out <dir>]
//   node scripts/parity.mjs --drag [frames]
//   node scripts/parity.mjs --goldens [--update]
// Both sides draw the project.json Go saved, at the plane's bake size. Errors and difference
// pictures go to <dir>, outside the repo, where QML references belong.
// --drag measures on a mapped window in the sandbox's weston instead. --goldens draws the
// synthetic fixtures on SwiftShader at device pixel ratio 1 against src/render/core/goldens.
import { mkdirSync, readdirSync, readFileSync, writeFileSync } from "node:fs";
import { join, resolve } from "node:path";
import { fileURLToPath } from "node:url";
import { crc32, deflateSync, inflateSync } from "node:zlib";

const SCRIPT = fileURLToPath(import.meta.url);

if (!process.versions.electron) {
  const { sandbox, sharedDir } = await import("./sandbox.mjs");
  const { default: electron } = await import("electron");
  const args = process.argv.slice(2);
  const option = (name, fallback) => { const at = args.indexOf(name); return at >= 0 ? args[at + 1] : fallback; };
  const electronRun = async (box, job) => {
    const child = box.spawn(electron, ["--force-device-scale-factor=1", SCRIPT], { stdio: ["ignore", "pipe", "inherit"], env: { CARD_STUDIO_PARITY: JSON.stringify(job) } });
    let stdout = "";
    child.stdout.setEncoding("utf8").on("data", chunk => { stdout += chunk; });
    const code = await new Promise(done => child.once("error", () => done(1)).once("exit", done));
    if (code !== 0) throw new Error(`electron ended with ${code}`);
    return JSON.parse(stdout.trim().split("\n").pop());
  };

  if (args.includes("--drag")) {
    const frames = Number(option("--drag", "")) || 240;
    const box = await sandbox({ gpu: true });
    try {
      const answer = await electronRun(box, { drag: frames });
      console.log(JSON.stringify(answer, null, 2));
    } finally {
      await box.close();
    }
    process.exit(0);
  }

  if (args.includes("--goldens")) {
    const goldens = fileURLToPath(new URL("../src/render/core/goldens/", import.meta.url));
    const out = resolve(option("--out", join(sharedDir(), "goldens-wp2")));
    mkdirSync(out, { recursive: true });
    const shots = ["_kinds", "_styles"].flatMap(name => [0, 1.25].map(at => ({ name, at, file: `${name}-background-${at}.png` })));
    const box = await sandbox();
    try {
      await electronRun(box, { goldens: shots.map(shot => ({ ...shot, out: join(out, shot.file) })) });
    } finally {
      await box.close();
    }
    let differ = 0;
    for (const { file } of shots) {
      const made = readFileSync(join(out, file));
      if (args.includes("--update")) {
        writeFileSync(join(goldens, file), made);
        continue;
      }
      const golden = decodePng(readFileSync(join(goldens, file))), web = decodePng(made);
      const { mean, max, over, picture } = compare(golden, web);
      // room for SwiftShader rounding a few edges otherwise on another processor
      const same = mean <= 0.1 && over <= 0.001;
      if (!same) differ++;
      writeFileSync(join(out, file.replace(/\.png$/, ".diff.png")), encodePng(web.width, web.height, picture));
      console.log(`${file}: mean ${mean.toFixed(3)} max ${max} over16 ${(over * 100).toFixed(3)}% ${same ? "same" : "DIFFERS"}`);
    }
    process.exit(differ ? 1 : 0);
  }

  const out = resolve(option("--out", join(sharedDir(), "parity-wp2")));
  const times = option("--at", "0,1.25").split(",").map(Number);
  const only = option("--only", "")?.split(",").filter(Boolean) ?? [];
  const fixtures = args.includes("--fixtures") ? ["_kinds", "_styles"] : [];
  mkdirSync(out, { recursive: true });
  // the fixtures' projects, as the harness makes them
  if (fixtures.length) {
    const box = await sandbox();
    try {
      await electronRun(box, { projects: fixtures.map(name => ({ name, file: join(out, `${name}.web.json`) })) });
    } finally {
      await box.close();
    }
  }

  // 1. QML: a project per template, made and rendered by the worktree's ryoku-hub in a private weston.
  // It draws the worktree's Hub QML: the installed one can need commands this Go does not have yet
  const qml = await sandbox({ gpu: true });
  qml.env.RYOKU_SHELL_DIR = fileURLToPath(new URL("../../../ryoku/shell", import.meta.url));
  const work = [];
  try {
    const templates = fileURLToPath(new URL("../../../ryoku/hub/quickshell/studio/templates", import.meta.url));
    const names = readdirSync(templates).filter(f => f.endsWith(".json")).map(f => f.slice(0, -5))
      .filter(name => JSON.parse(readFileSync(join(templates, `${name}.json`), "utf8")).layers?.length && (!only.length || only.includes(name))).sort();
    for (const name of [...names, ...fixtures]) {
      const made = await hub(qml, ["studio", "create", ...(fixtures.includes(name) ? [] : ["--template", name])]);
      const id = JSON.parse(made.stdout.split("\n")[0]).id;
      let assets = {};
      if (fixtures.includes(name)) assets = await bringIn(qml, id, join(out, `${name}.web.json`));
      // the project as Go saved it (it clamps what the template leaves loose): both sides draw this
      const project = (await hub(qml, ["studio", "load", id])).stdout;
      writeFileSync(join(out, `${name}.json`), project);
      const planes = [...new Set(JSON.parse(project).layers.filter(l => l.visible).map(l => l.plane))];
      for (const plane of planes) for (const at of times) {
        const file = join(out, `${name}-${plane}-${at}.qml.png`);
        const started = Date.now();
        const rendered = await qml.run("timeout", ["400", "ryoku-hub", "studio", "render", id, file, "--plane", plane, "--at", String(at)]);
        if (rendered.code !== 0) throw new Error(`studio render ${name} ${plane} ${at}: ${rendered.stdout}${rendered.stderr}`);
        console.error(`qml ${name} ${plane} ${at}: ${Date.now() - started} ms`);
        const { width, height } = decodePng(readFileSync(file));
        work.push({ name, plane, at, width, height, assets, project: join(out, `${name}.json`), qml: file, web: join(out, `${name}-${plane}-${at}.web.png`) });
      }
    }
  } finally {
    await qml.close();
  }

  // 2. the web: the same project drawn by the harness at the same size, SwiftShader
  const web = await sandbox();
  try {
    await electronRun(web, { captures: work });
  } finally {
    await web.close();
  }

  // 3. the error per plane, and its picture
  const rows = work.map(item => {
    const a = decodePng(readFileSync(item.qml)), b = decodePng(readFileSync(item.web));
    const { mean, max, over, picture } = compare(a, b);
    writeFileSync(join(out, `${item.name}-${item.plane}-${item.at}.diff.png`), encodePng(a.width, a.height, picture));
    return { template: item.name, plane: item.plane, at: item.at, size: `${a.width}x${a.height}`, mean: +mean.toFixed(3), max, over16: +(over * 100).toFixed(3) };
  });
  writeFileSync(join(out, "parity.json"), JSON.stringify(rows, null, 2));
  console.log("template plane at size mean max over16%");
  for (const r of rows) console.log(`${r.template} ${r.plane} ${r.at} ${r.size} ${r.mean} ${r.max} ${r.over16}`);
  const all = rows.reduce((sum, r) => sum + r.mean, 0) / Math.max(1, rows.length);
  console.log(`planes ${rows.length}, mean of means ${all.toFixed(3)}, worst max ${Math.max(...rows.map(r => r.max))}; pictures in ${out}`);
} else {
  const job = JSON.parse(process.env.CARD_STUDIO_PARITY ?? "{}");
  const { app } = await import("electron");
  const built = new URL("../dist-electron/", import.meta.url);
  const { registerScheme, serveScheme } = await import(new URL("protocol.mjs", built).href);
  const { openWindow } = await import(new URL("window.mjs", built).href);
  const { createContext } = await import(new URL("ipc/context.mjs", built).href);
  const { registerAll } = await import(new URL("ipc/index.mjs", built).href);
  const { registerTheme } = await import(new URL("theme.mjs", built).href);
  const { registerWords } = await import(new URL("i18n.mjs", built).href);
  registerScheme();
  app.on("window-all-closed", () => undefined);
  // waits for the harness; answers what `read` reads then, or throws its error
  const settle = async (win, read, seconds = 60) => {
    for (const deadline = Date.now() + seconds * 1000; Date.now() < deadline;) {
      const seen = await win.webContents.executeJavaScript(`({ ready: !!window.__harnessReady, error: window.__harnessError ?? null })`).catch(() => null);
      if (seen?.error) throw new Error(seen.error);
      if (seen?.ready) return win.webContents.executeJavaScript(read);
      await new Promise(done => setTimeout(done, 100));
    }
    throw new Error("the harness was not ready in time");
  };
  void app.whenReady().then(async () => {
    serveScheme();
    let win = null;
    const ctx = createContext(() => win);
    registerAll(ctx);
    registerTheme(ctx);
    registerWords(ctx);
    ctx.handle("studio:app:ready", () => ({ section: "", project: null }));
    ctx.handle("studio:app:quit-ready", () => undefined);
    if (job.drag) {
      // a mapped window on the box's weston, as a person would drag in it
      win = openWindow({ route: `#/harness/plane/_drag/background?w=630&h=880&drag=${job.drag}&share=100&views=1`, width: 960, height: 900 });
      win.once("ready-to-show", () => win.show());
      const info = await settle(win, "window.__harnessInfo", 120);
      const gpu = app.getGPUFeatureStatus().webgl;
      console.log(JSON.stringify({ webgl: gpu, mapped: win.isVisible(), ...info }));
      return app.exit(0);
    }
    for (const item of job.projects ?? []) {
      win = openWindow({ route: `#/harness/plane/${item.name}/background?w=64&h=64`, hidden: true, width: 320, height: 240 });
      writeFileSync(item.file, await settle(win, "JSON.stringify(window.__harnessProject)"));
      win.destroy();
    }
    for (const item of job.goldens ?? []) {
      win = openWindow({ route: `#/harness/plane/${item.name}/background?t=${item.at}&w=315&h=440&capture=1`, hidden: true, width: 320, height: 240 });
      const [png, renderer] = await settle(win, "[window.__harnessCapture ?? null, window.__harnessInfo.renderer]");
      if (!png) throw new Error(`no capture for ${item.name} ${item.at}`);
      if (!/SwiftShader/.test(renderer)) throw new Error(`goldens are drawn on SwiftShader, not ${renderer}`);
      writeFileSync(item.out, Buffer.from(png, "base64"));
      win.destroy();
    }
    for (const item of job.captures ?? []) {
      win = openWindow({ route: `#/harness/plane/_given/${item.plane}?t=${item.at}&w=${item.width}&h=${item.height}&capture=1`, hidden: true, width: 320, height: 240 });
      const project = readFileSync(item.project, "utf8");
      await new Promise(done => win.webContents.once("did-finish-load", done));
      await win.webContents.executeJavaScript(`window.__harnessProject = ${project}; window.__harnessAssets = ${JSON.stringify(item.assets)}; 0`);
      const png = await settle(win, "window.__harnessCapture ?? null");
      if (!png) throw new Error(`no capture for ${item.name} ${item.plane}`);
      writeFileSync(item.web, Buffer.from(png, "base64"));
      console.error(`web ${item.name} ${item.plane} ${item.at}`);
      win.destroy();
    }
    console.log(JSON.stringify({ captured: job.captures?.length ?? 0 }));
    app.exit(0);
  }).catch(error => {
    console.error(`parity: ${error?.stack ?? error}`);
    app.exit(1);
  });
}

// A fixture into project `id`: its raster pictures through `studio import`, its layers renamed to
// what Go named them, its SVG pictures and its QML layer left out. Answers Go's names to the fixtures'.
async function bringIn(box, id, file) {
  const project = JSON.parse(readFileSync(file, "utf8"));
  const names = {};
  for (const [name, path] of [["00000000000000a1.png", "still.png"], ["00000000000000a2.webp", "anim.webp"]]) {
    const got = await hub(box, ["studio", "import", id, fileURLToPath(new URL(`../src/render/core/fixtures/${path}`, import.meta.url))]);
    const asset = JSON.parse(got.stdout.split("\n")[0]).asset;
    if (!asset) throw new Error(`studio import ${path}: ${got.stdout}${got.stderr}`);
    names[name] = asset;
  }
  const kept = JSON.parse((await hub(box, ["studio", "load", id])).stdout).assets;
  project.layers = project.layers.filter(layer => !/\.svg$/.test(layer.src) && layer.kind !== "qml");
  for (const layer of project.layers) layer.src = names[layer.src] ?? layer.src;
  project.assets = kept;
  const saved = await hub(box, ["studio", "save", id], { input: JSON.stringify(project) });
  if (/"error"/.test(saved.stdout)) throw new Error(`studio save: ${saved.stdout}`);
  return Object.fromEntries(Object.entries(names).map(([fixture, go]) => [go, fixture]));
}

// ryoku-hub in the box, failing with its own words
async function hub(box, args, options) {
  const got = await box.run("ryoku-hub", args, options);
  if (got.code !== 0) throw new Error(`ryoku-hub ${args.slice(0, 2).join(" ")}: ${got.stdout}${got.stderr}`);
  return got;
}

// ---- PNG in and out: 8-bit RGB or RGBA, not interlaced, which is what both renderers write ----

function decodePng(buf) {
  let pos = 8, width = 0, height = 0, type = 0;
  const data = [];
  while (pos < buf.length) {
    const length = buf.readUInt32BE(pos), name = buf.toString("latin1", pos + 4, pos + 8), body = buf.subarray(pos + 8, pos + 8 + length);
    if (name === "IHDR") {
      [width, height, type] = [body.readUInt32BE(0), body.readUInt32BE(4), body[9]];
      if (body[8] !== 8 || (type !== 2 && type !== 6) || body[12]) throw new Error("only 8-bit RGB or RGBA PNGs, not interlaced");
    } else if (name === "IDAT") data.push(body);
    else if (name === "IEND") break;
    pos += 12 + length;
  }
  const bpp = type === 6 ? 4 : 3, stride = width * bpp, raw = inflateSync(Buffer.concat(data));
  const rgba = new Uint8Array(width * height * 4);
  let prev = new Uint8Array(stride), line = new Uint8Array(stride);
  for (let y = 0; y < height; y++) {
    const filter = raw[y * (stride + 1)], src = raw.subarray(y * (stride + 1) + 1);
    for (let x = 0; x < stride; x++) {
      const a = x >= bpp ? line[x - bpp] : 0, b = prev[x], c = x >= bpp ? prev[x - bpp] : 0;
      const p = a + b - c, pa = Math.abs(p - a), pb = Math.abs(p - b), pc = Math.abs(p - c);
      line[x] = src[x] + [0, a, b, (a + b) >> 1, pa <= pb && pa <= pc ? a : pb <= pc ? b : c][filter];
    }
    for (let x = 0; x < width; x++) {
      rgba.set(line.subarray(x * bpp, x * bpp + 3), (y * width + x) * 4);
      rgba[(y * width + x) * 4 + 3] = bpp === 4 ? line[x * 4 + 3] : 255;
    }
    [prev, line] = [line, prev];
  }
  return { width, height, data: rgba };
}

function encodePng(width, height, rgba) {
  const raw = Buffer.alloc((width * 4 + 1) * height);
  for (let y = 0; y < height; y++) raw.set(rgba.subarray(y * width * 4, (y + 1) * width * 4), y * (width * 4 + 1) + 1);
  const chunk = (name, body) => {
    const head = Buffer.alloc(4), tail = Buffer.alloc(4), named = Buffer.concat([Buffer.from(name, "latin1"), body]);
    head.writeUInt32BE(body.length);
    tail.writeUInt32BE(crc32(named));
    return Buffer.concat([head, named, tail]);
  };
  const header = Buffer.alloc(13);
  header.writeUInt32BE(width, 0);
  header.writeUInt32BE(height, 4);
  header.set([8, 6], 8);
  return Buffer.concat([Buffer.from([137, 80, 78, 71, 13, 10, 26, 10]), chunk("IHDR", header), chunk("IDAT", deflateSync(raw)), chunk("IEND", Buffer.alloc(0))]);
}

// premultiplied, so a clear pixel's colour does not count
function compare(a, b) {
  if (a.width !== b.width || a.height !== b.height) throw new Error(`sizes differ: ${a.width}x${a.height} and ${b.width}x${b.height}`);
  const picture = new Uint8Array(a.data.length);
  let sum = 0, max = 0, over = 0;
  for (let i = 0; i < a.data.length; i += 4) {
    const fa = a.data[i + 3] / 255, fb = b.data[i + 3] / 255;
    let worst = Math.abs(a.data[i + 3] - b.data[i + 3]);
    let shade = 0;
    for (let c = 0; c < 3; c++) {
      const d = Math.abs(a.data[i + c] * fa - b.data[i + c] * fb);
      worst = Math.max(worst, d);
      sum += d;
      shade += a.data[i + c] * fa / 3;
    }
    sum += Math.abs(a.data[i + 3] - b.data[i + 3]);
    worst = Math.round(worst);
    max = Math.max(max, worst);
    if (worst > 16) over++;
    const dim = shade * 0.3;
    picture.set([Math.min(255, dim + worst * 4), dim, dim, 255], i);
  }
  const pixels = a.data.length / 4;
  return { mean: sum / (pixels * 4), max, over: over / pixels, picture };
}
