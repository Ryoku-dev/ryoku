// SysInfo.qml, CardCode.qml and Updates.qml at 1f47947a0. The helpers describe
// the focused display. A code carries the best display, which can be another one.
import { execFile } from "node:child_process";
import { existsSync } from "node:fs";
import { readFile } from "node:fs/promises";
import { connect } from "node:net";
import { uptime } from "node:os";
import { join } from "node:path";
import { promisify } from "node:util";
import { run } from "./hub.mts";
import { xdg } from "./paths.mts";
import type { Display } from "../src/qmljs/registry/rarity.js";

export interface CardFacts {
  user: string; distro: string; wm: string; kernel: string; cpu: string; cores: string;
  gpu: string; gpu2: string; ram: string; packages: string; resolution: string;
  refresh: number; width: number; threads: number; ramGb: number; upSeconds: number;
  memoryKb: number; release: string; gloss: boolean;
  displays: Display[]; displayWidth: number; refreshRate: number; strongestGpu: string;
  graphicsClass: number; builtInBeside: boolean; distroId: string; provider: string;
}

export function cardCodeFlags(f: CardFacts): string[] {
  const gpu = f.strongestGpu.replace(/NVIDIA |GeForce |AMD |Radeon |Intel | Laptop GPU| Max-Q/gi, "").trim();
  return ["--threads", String(f.threads), "--ram", String(f.ramGb), "--refresh", String(f.refreshRate),
    "--width", String(f.displayWidth), "--gpu-class", String(f.graphicsClass), "--igpu=" + f.builtInBeside,
    "--gpu", gpu, "--distro", f.distroId, "--wm", f.provider];
}

const read = (path: string) => readFile(path, "utf8").catch(() => "");
// bash looks for a script in the working folder before PATH, and the app can
// start from any folder, so helpers run from the root
const command = (file: string, ...args: string[]) => promisify(execFile)(file, args, { timeout: 10_000, cwd: "/" })
  .then(result => result.stdout.trimEnd(), () => "");
const num = (s: string, re = /(\d+)/) => Number(re.exec(s)?.[1] || 0);

// A short subscription gets the same two snapshots as Settings and Updates.
// It serves no targets and never keeps the shell connection open.
function desktop(): Promise<{ provider?: string; release?: string }> {
  return new Promise(resolve => {
    const socket = connect(join(xdg.runtime(), "ryoku-shell.sock"));
    let provider: string | undefined, release: string | undefined, buffer = "";
    function finish() {
      clearTimeout(timer);
      socket.destroy();
      resolve({ provider, release });
    }
    const timer = setTimeout(finish, 500);
    socket.on("error", finish).on("end", finish).setEncoding("utf8");
    socket.on("connect", () => socket.write('bus {"v":1,"client":"card-facts","pid":' + process.pid +
      '}\n{"op":"sub","topics":["wm","updates"]}\n'));
    socket.on("data", chunk => {
      buffer += chunk;
      if (buffer.length > 1 << 20) return finish();
      const lines = buffer.split("\n");
      buffer = lines.pop()!;
      for (const line of lines) {
        try {
          const { op, topic, data } = JSON.parse(line);
          if (op !== "state" || !data) continue;
          if (topic === "wm") provider = data.provider || "";
          if (topic === "updates") release = data.releaseName || (data.release && data.channelRelease ? data.release : data.installedVersion) || "";
        } catch { continue; }
      }
      if (provider !== undefined && release !== undefined) finish();
    });
  });
}

// Main runs outside the renderer's Vite plugin. The package has the
// transformed Hub module beside this file. Source tests use the Node hook.
async function rarity(): Promise<typeof import("../src/qmljs/registry/rarity.js")> {
  const bundled = new URL("./card-rarity.mjs", import.meta.url);
  if (existsSync(bundled)) return import(bundled.href);
  await import(new URL("../src/qmljs/hook.mjs", import.meta.url).href);
  const id = "@hub/registry/rarity.js";
  return import(id);
}

export async function cardFacts(): Promise<CardFacts> {
  const [base, mem, os, rows, session, Rarity, prefs] = await Promise.all([
    command("bash", "ryoku-sysinfo"), read("/proc/meminfo"),
    read("/etc/os-release"), run(["outputs"]).catch(() => []), desktop(), rarity(),
    read(join(xdg.config(), "ryoku", "shell.json")),
  ]);
  const displays: Display[] = Array.isArray(rows) ? rows.filter(o => o && !o.disabled && o.width > 0 && o.height > 0) : [];
  const best = Rarity.displayStats({ displays }).best;
  const field = (key: string) => new RegExp("^" + key + "=(.*)$", "m").exec(os)?.[1].replace(/^["']|["']$/g, "").trim() || "";
  const lines = base.split("\n").map(s => s.trim());
  if (lines.length < 17) {
    lines.length = 0;
    const pci = (await command("lspci")).split("\n").find(s => /vga compatible|3d controller|display controller/i.test(s));
    const name = pci?.replace(/^[^ ]+ [^:]*: | \(rev [0-9a-f]+\)|NVIDIA Corporation |Advanced Micro Devices, Inc\. |Intel Corporation |\[AMD\/ATI\] /g, "")
      .replace(/.*\[([^\]]+)\].*/, "$1").trim() || "";
    lines[8] = name.length > 30 ? name.slice(0, 31).replace(/[ /][^ /]*$/, "").slice(0, 30).replace(/[ /,-]+$/, "") : name;
  }
  const wm = process.env.XDG_CURRENT_DESKTOP || "";
  const gpu = lines[8] || "-", gpu2 = lines[9] || "", cores = lines[7] || "-", ram = lines[10] || "- / -";
  const strongestGpu = Rarity.strongest([gpu, gpu2]);
  const resolution = lines[16] || "-", refresh = num(lines[17] || ""), width = num(resolution, /^(\d+)/);
  const memoryKb = num(mem, /^MemTotal:\s*(\d+)/m);
  let gloss = true;
  try { gloss = JSON.parse(prefs).showJapaneseGloss !== false; } catch { /* first login */ }
  return {
    user: lines[0] || process.env.USER || await command("id", "-un") || "user",
    distro: lines[2] || field("PRETTY_NAME") || "Linux", distroId: field("ID"),
    wm: wm.charAt(0).toUpperCase() + wm.slice(1) || "-",
    // the Hub sends Settings.provider, which stays empty without the shell
    provider: session.provider ?? "", release: session.release || "", gloss,
    kernel: lines[4] || "-", cpu: lines[6] || "-", cores, gpu, gpu2, ram, memoryKb,
    upSeconds: Math.floor(uptime()), packages: lines[15] || "-", resolution, refresh, width,
    threads: num(cores, /(\d+)\s*T/) || num(cores), ramGb: num(ram, /\/\s*(\d+)/) || Math.round(memoryKb / 1048576),
    displays, displayWidth: displays.length ? Number(best.width) || 0 : width,
    refreshRate: displays.length ? Math.round(Number(best.refresh) || 0) : refresh,
    strongestGpu, graphicsClass: Rarity.gpuClass(strongestGpu), builtInBeside: Rarity.bothGraphics([gpu, gpu2]),
  };
}
