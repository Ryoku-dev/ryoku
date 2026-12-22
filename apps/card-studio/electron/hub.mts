// The one place Card Studio runs ryoku-hub. Go owns every lasting change, so this is the only
// writer the app has. Pure Node, so the unit tests run it against a fake ryoku-hub on PATH.
import { spawn } from "node:child_process";
import { stat } from "node:fs/promises";

// "conflict": a save whose --base no longer matches the disk; data.md5 is the disk's
export type HubFailure = "error" | "conflict" | "refusal" | "timeout" | "missing" | "canceled" | "output" | "input";

export class HubError extends Error {
  kind: HubFailure;
  // the parsed answer, when there was one: {"error":"conflict","md5":...} or a refusal's report
  data?: unknown;
  constructor(message: string, kind: HubFailure, data?: unknown) {
    super(message);
    this.kind = kind;
    this.data = data;
  }
}

export interface RunOptions {
  stdin?: string | Buffer;
  timeout?: number; // ms, for callers that know better than the table below
  signal?: AbortSignal; // aborting kills the child and everything it started
  // a command that writes this file and prints nothing (profile card ... <file>) answers {output}
  output?: string;
}

const DEFAULT_TIMEOUT = 20_000;
// Above Go's own deadlines (design.md R4), so Go always reports first: render draws for up to 6 min,
// pack draws 6 min then encodes 5, bake and depth encode or run a model for 5, paste fetches a
// link for 20 s, import decodes a picture for up to 3 min (mediaDeadline). export-project has no
// deadline of its own: it gets the 120 s the QML Studio waited for an editable copy.
export const TIMEOUTS: Record<string, number> = {
  render: 390_000, pack: 690_000, bake: 315_000, depth: 315_000, paste: 40_000, import: 195_000, "import-project": 195_000,
  "export-project": 120_000,
};
// Card Studio never sends a card or a design anywhere, and never uses an owner tool. ryoku-hub no
// longer has these commands; refusing them here as well keeps a stale or swapped binary from
// running one. Account is the opposite: only `status` is ever asked.
const REMOVED: Record<string, readonly string[]> = {
  studio: ["submit"],
  badge: ["online", "sync", "erase", "issue", "revoke"],
  design: ["fetch", "upload-pending", "approve", "retire"],
  cards: ["refresh"],
};
export function refused(argv: readonly string[]): boolean {
  const [group, verb] = argv;
  if (group === "account") return verb !== "status";
  return !!REMOVED[group]?.includes(verb) || (group === "studio" && verb === "guide" && argv[2] === "submit")
    || (group === "cards" && argv.includes("--refresh"))
    || argv.some(word => word === "--linked" || word === "--pending" || word === "--issuer" || word === "--edition");
}
const TEXT = new Set(["help", "guide"]);
const STDIN_LIMIT: Record<string, number> = { paste: 4 << 20 };
const PROJECT_STDIN = 256 << 10;
const OUTPUT_LIMIT = 16 << 20;
// Verbs that write project.json run one at a time per project. depth runs a model for minutes and
// edits under Go's lock, so it does not hold up saves.
const WRITES = new Set(["save", "rename", "delete", "import", "paste", "set", "unset", "add", "update", "remove", "order", "cloud"]);
const queues = new Map<string, Promise<unknown>>();

export function studio(verb: string, args: string[] = [], options: RunOptions = {}): Promise<unknown> {
  const go = () => run(["studio", verb, ...args], {
    timeout: TIMEOUTS[verb], stdinLimit: STDIN_LIMIT[verb], text: TEXT.has(verb), ...options,
  });
  const id = args[0];
  if (!WRITES.has(verb) || !id || !/^[0-9a-f]{12}$/.test(id)) return go();
  const turn = (queues.get(id) ?? Promise.resolve()).then(go);
  const tail = turn.catch(() => undefined);
  queues.set(id, tail);
  void tail.then(() => { if (queues.get(id) === tail) queues.delete(id); });
  return turn;
}

// The child leads its own process group, so a timeout or cancel also stops what it started (the
// qs renderer of studio render and pack): SIGTERM to the group, SIGKILL after 2 s.
export function run(argv: string[], options: RunOptions & { text?: boolean; stdinLimit?: number } = {}): Promise<unknown> {
  return new Promise((resolve, reject) => {
    const { stdin, signal, text, output } = options;
    if (refused(argv)) {
      reject(new HubError("Card Studio never sends a card or a design anywhere.", "error"));
      return;
    }
    if (stdin !== undefined && Buffer.byteLength(stdin) > (options.stdinLimit ?? PROJECT_STDIN)) {
      reject(new HubError("That is more than Card Studio can send at once.", "input"));
      return;
    }
    if (signal?.aborted) {
      reject(new HubError("Canceled.", "canceled"));
      return;
    }
    const child = spawn("ryoku-hub", argv, { detached: true, stdio: ["pipe", "pipe", "pipe"] });
    let stopped: HubFailure | null = null;
    const stop = (why: HubFailure) => {
      if (stopped || !child.pid) return;
      stopped = why;
      const kill = (name: NodeJS.Signals) => { try { process.kill(-child.pid!, name); } catch { /* gone */ } };
      kill("SIGTERM");
      setTimeout(() => kill("SIGKILL"), 2000).unref();
    };
    const timer = setTimeout(() => stop("timeout"), options.timeout ?? DEFAULT_TIMEOUT);
    const abort = () => stop("canceled");
    signal?.addEventListener("abort", abort);
    let stdout = "";
    let stderr = "";
    child.stdout.setEncoding("utf8").on("data", (chunk: string) => {
      stdout += chunk;
      if (stdout.length > OUTPUT_LIMIT) stop("output");
    });
    child.stderr.setEncoding("utf8").on("data", (chunk: string) => { stderr = (stderr + chunk).slice(-4096); });
    child.stdin.on("error", () => undefined);
    child.stdin.end(stdin);
    let failed: NodeJS.ErrnoException | null = null;
    child.on("error", error => { failed = error; });
    child.on("close", async (code, killed) => {
      clearTimeout(timer);
      signal?.removeEventListener("abort", abort);
      if (failed?.code === "ENOENT") reject(new HubError("ryoku-hub is missing. Run ryoku update, then try again.", "missing"));
      else if (stopped === "canceled") reject(new HubError("Canceled.", "canceled"));
      else if (stopped === "timeout") reject(new HubError(`ryoku-hub ${argv.slice(0, 2).join(" ")} did not finish in time.`, "timeout"));
      else if (stopped === "output") reject(new HubError("ryoku-hub answered with too much.", "output"));
      else if (failed || code !== 0) {
        const data = parse(stdout);
        const said = data && typeof data === "object" && typeof (data as { error?: unknown }).error === "string"
          ? (data as { error: string }).error : "";
        reject(new HubError(said || stderr.trim().replace(/^ryoku-hub: /, "").slice(0, 500) || failed?.message || `ryoku-hub stopped (${killed ?? `code ${code}`}).`,
          said === "conflict" ? "conflict" : "error", data));
      } else if (text) resolve(stdout.trim());
      else if (output !== undefined && stdout.trim() === "") {
        const made = await stat(output).then(info => info.isFile(), () => false);
        if (made) resolve({ output });
        else reject(new HubError("ryoku-hub finished without writing the file.", "output"));
      } else {
        const data = parse(stdout);
        // exit 0 with ok:false (bake, pack, paste) or canPack:false (check) is a refusal
        const answer = data as { ok?: unknown; canPack?: unknown; error?: unknown } | undefined;
        if (data === undefined) reject(new HubError("ryoku-hub gave an answer Card Studio cannot read.", "output"));
        else if (answer && typeof answer === "object" && (answer.ok === false || answer.canPack === false)) {
          reject(new HubError(typeof answer.error === "string" && answer.error ? answer.error : "ryoku-hub refused.", "refusal", data));
        } else resolve(data);
      }
    });
  });
}

// one JSON line; a stray line before it (a warning) does not hide the answer
function parse(stdout: string): unknown {
  const lines = stdout.trim().split("\n");
  for (const text of [stdout.trim(), lines[lines.length - 1]]) {
    try { return JSON.parse(text); } catch { /* next */ }
  }
  return undefined;
}
