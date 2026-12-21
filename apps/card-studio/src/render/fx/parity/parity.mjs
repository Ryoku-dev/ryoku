// The passes beside the Hub's own shaders: each route is shot on the web (scripts/shot.mjs) and
// drawn by Qt from the shipped .qsb with the same cells and pictures (qml.py, in a sandbox box on
// its own weston), then compared cell by cell. From apps/card-studio, after npm run build:
//   node --import ./src/qmljs/hook.mjs src/render/fx/parity/parity.mjs <dir> [--gpu] ['<route>'...]
// No routes draws routes.txt; a route names every uniform, colours as #rrggbb[aa]. <dir> takes QML
// renders, so it stays outside every git tree (the repo, the notes).
import { spawnSync } from "node:child_process";
import { existsSync, mkdirSync, readFileSync, writeFileSync } from "node:fs";
import { dirname, join, resolve } from "node:path";
import { fileURLToPath } from "node:url";
import { crc32, deflateSync } from "node:zlib";
import { cells, fixtures, ground } from "../fixtures.ts";

const app = fileURLToPath(new URL("../../../../", import.meta.url));
const repo = resolve(app, "../..");
const shaders = join(repo, "ryoku/hub/quickshell/shaders");
const args = process.argv.slice(2);
const gpu = args.includes("--gpu");
const [where, ...given] = args.filter(arg => arg !== "--gpu");
const dir = resolve(where ?? "");
const routes = given.length ? given.map((route, index) => [`${index}-${route.match(/fx\/([\w-]+)/)?.[1]}`, route])
  : readFileSync(new URL("routes.txt", import.meta.url), "utf8").split("\n").filter(line => line.includes(" #/")).map(line => line.split(" "));
const tracked = path => existsSync(join(path, ".git")) || (path !== dirname(path) && tracked(dirname(path)));
if (!where || tracked(dir)) {
  console.error("usage: parity.mjs <dir outside every git tree> [--gpu] '#/harness/fx/<id>?...'...");
  process.exit(2);
}
mkdirSync(dir, { recursive: true });

function png({ width, height, data }, file) {
  const rows = Buffer.alloc((width * 4 + 1) * height);
  for (let y = 0; y < height; y++) rows.set(data.subarray(y * width * 4, (y + 1) * width * 4), y * (width * 4 + 1) + 1);
  const chunk = (type, body) => {
    const head = Buffer.alloc(8);
    head.writeUInt32BE(body.length);
    head.write(type, 4);
    const tail = Buffer.alloc(4);
    tail.writeUInt32BE(crc32(Buffer.concat([head.subarray(4), body])));
    return Buffer.concat([head, body, tail]);
  };
  const header = Buffer.alloc(13);
  header.writeUInt32BE(width);
  header.writeUInt32BE(height, 4);
  header.set([8, 6], 8);
  writeFileSync(file, Buffer.concat([Buffer.from("\x89PNG\r\n\x1a\n", "latin1"), chunk("IHDR", header), chunk("IDAT", deflateSync(rows)), chunk("IEND", Buffer.alloc(0))]));
}

// a property as the Hub's QML declares it: QML premultiplies a color, never a vector4d
function property(uniform, type, value) {
  if (type === "float") return `property real ${uniform}: ${Number(value)}`;
  if (typeof value === "string") {
    const [r, g, b, a = 255] = value.match(/^#([0-9a-f]{2})([0-9a-f]{2})([0-9a-f]{2})([0-9a-f]{2})?$/i)?.slice(1).filter(Boolean).map(x => parseInt(x, 16)) ?? [];
    if (r === undefined) throw new Error(`parity: ${uniform} is ${value}, not #rrggbb[aa]`);
    return `property color ${uniform}: Qt.rgba(${[r, g, b, a].map(x => x / 255).join(", ")})`;
  }
  const v = [value, 0, 0, 0, 0].flat();
  return type === "vec2" ? `property vector2d ${uniform}: Qt.vector2d(${v[0]}, ${v[1]})` : `property vector4d ${uniform}: Qt.vector4d(${v.slice(0, 4).join(", ")})`;
}

const python = ["python3", "-I", fileURLToPath(new URL("qml.py", import.meta.url))];
function run(what, command, args) {
  const done = spawnSync(command, args, { cwd: app, encoding: "utf8" });
  if (done.status !== 0) throw new Error(`parity: ${what} failed\n${done.stderr}`);
  return done;
}
for (const [label, route] of routes) {
  const [name, search = ""] = route.replace(/^#\/harness\/fx\//, "").split("?");
  const query = new URLSearchParams(search);
  const width = Number(query.get("w")) || 630, height = Number(query.get("h")) || 880;
  const tag = join(dir, label);
  const shot = run("the web shot", "node", ["scripts/shot.mjs", route, `${tag}-web.png`, "--size", `${width}x${height}`, ...(gpu ? ["--gpu"] : [])]);
  const declared = [...readFileSync(join(app, `src/render/fx/${name}/${name}.frag`), "utf8").matchAll(/^uniform\s+(\w+)\s+(\w+)\s*;/gm)]
    .map(([, type, uniform]) => [uniform, type]).filter(([uniform]) => uniform !== "qt_Opacity");
  const input = name === "plate" ? "src" : "source"; // plate/index.ts
  const sheet = cells(name, query, width, height);
  const pictures = new Set();
  const effects = sheet.map(({ rect, params }) => {
    const lines = declared.map(([uniform, type]) => {
      const value = uniform === input ? (params.input ?? "checker") : params[uniform];
      if (value === undefined) throw new Error(`parity: ${route} gives no ${uniform}`);
      if (type !== "sampler2D") return property(uniform, type, value);
      pictures.add(value);
      return `property var ${uniform}: picture_${value}`;
    });
    return `ShaderEffect { x: ${rect[0]}; y: ${rect[1]}; width: ${rect[2]}; height: ${rect[3]}; opacity: ${params.opacity ?? 1}
    blending: ${params.blend !== "replace"}; fragmentShader: "file://${shaders}/${name}.frag.qsb"
    ${lines.join("\n    ")} }`;
  });
  // pictures through a ShaderEffectSource each, as an Image straight from the atlas samples wrong
  const sources = [...pictures].map(key => {
    const picture = fixtures[key]();
    png(picture, join(dir, `${key}.png`));
    return `Image { id: image_${key}; source: "file://${join(dir, `${key}.png`)}"; width: ${picture.width}; height: ${picture.height}; smooth: false }
  ShaderEffectSource { id: picture_${key}; sourceItem: image_${key}; hideSource: true; smooth: ${picture.smooth}; textureSize: Qt.size(${picture.width}, ${picture.height}) }`;
  });
  png(ground(width, height), `${tag}-ground.png`);
  writeFileSync(`${tag}.qml`, `import QtQuick
Item { width: ${width}; height: ${height}
  Image { source: "file://${tag}-ground.png"; smooth: false }
  ${sources.join("\n  ")}
  ${effects.join("\n  ")}
}
`);
  const qt = run("Qt", "node", ["scripts/sandbox.mjs", "--gpu", "--", "env", "QSG_RHI_BACKEND=opengl", "QSG_INFO=1", "QT_FORCE_STDERR_LOGGING=1",
    ...python, "render", `${tag}.qml`, `${tag}-qml.png`]);
  const edges = [...sheet.map(({ rect }) => rect[0]), width].join(",");
  const stats = JSON.parse(run("compare", python[0], [...python.slice(1), "compare", `${tag}-web.png`, `${tag}-qml.png`, `${tag}-side.png`, edges]).stdout);
  console.log(JSON.stringify({
    route, side: `${tag}-side.png`, cells: stats,
    web: JSON.parse(shot.stdout.trim().split("\n").at(-1)).renderer, qt: qt.stderr.match(/RENDERER: (.*?) VERSION/)?.[1],
  }));
}
