// The one place Card Studio runs ryoku-hub. Go owns every lasting change, so this is the only
// writer the app has. Pure Node, so the unit tests run it against a fake ryoku-hub on PATH.
import { execFile } from "node:child_process";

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
  stdin?: string;
  timeout?: number; // ms, for callers that know better than the table below
  signal?: AbortSignal; // aborting kills the child
}

const DEFAULT_TIMEOUT = 20_000;
// per verb, from the QML callers and Go's own limits (map-critic 3.12)
const TIMEOUTS: Record<string, number> = {
  import: 120_000, "export-project": 120_000, "import-project": 120_000, cloud: 120_000,
  bake: 300_000, pack: 300_000, depth: 310_000, render: 360_000,
};
const TEXT = new Set(["help", "guide"]);
const STDIN_LIMIT: Record<string, number> = { paste: 4 << 20 };
const PROJECT_STDIN = 256 << 10;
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

export function run(argv: string[], options: RunOptions & { text?: boolean; stdinLimit?: number } = {}): Promise<unknown> {
  return new Promise((resolve, reject) => {
    const { stdin, signal, text } = options;
    if (stdin !== undefined && Buffer.byteLength(stdin) > (options.stdinLimit ?? PROJECT_STDIN)) {
      reject(new HubError("That is more than Card Studio can send at once.", "input"));
      return;
    }
    if (signal?.aborted) {
      reject(new HubError("Canceled.", "canceled"));
      return;
    }
    const child = execFile("ryoku-hub", argv, { timeout: options.timeout ?? DEFAULT_TIMEOUT, maxBuffer: 16 << 20, signal },
      (error, stdout, stderr) => {
        if (error) {
          const code = (error as NodeJS.ErrnoException).code;
          if (code === "ENOENT") reject(new HubError("ryoku-hub is missing. Run ryoku update, then try again.", "missing"));
          else if (signal?.aborted) reject(new HubError("Canceled.", "canceled"));
          else if (error.killed) reject(new HubError(`ryoku-hub ${argv.slice(0, 2).join(" ")} did not finish in time.`, "timeout"));
          else if (code === "ERR_CHILD_PROCESS_STDIO_MAXBUFFER") reject(new HubError("ryoku-hub answered with too much.", "output"));
          else {
            const data = parse(stdout);
            const said = data && typeof data === "object" && typeof (data as { error?: unknown }).error === "string"
              ? (data as { error: string }).error : "";
            reject(new HubError(said || stderr.trim().replace(/^ryoku-hub: /, "").slice(0, 500) || `ryoku-hub stopped with code ${code}.`,
              said === "conflict" ? "conflict" : "error", data));
          }
          return;
        }
        if (text) {
          resolve(stdout.trim());
          return;
        }
        const data = parse(stdout);
        if (data === undefined) {
          reject(new HubError("ryoku-hub gave an answer Card Studio cannot read.", "output"));
          return;
        }
        // exit 0 with ok:false (bake, pack, paste, submit) or canSubmit:false (check) is a refusal
        const answer = data as { ok?: unknown; canSubmit?: unknown; error?: unknown };
        if (answer && typeof answer === "object" && (answer.ok === false || answer.canSubmit === false)) {
          reject(new HubError(typeof answer.error === "string" && answer.error ? answer.error : "ryoku-hub refused.", "refusal", data));
          return;
        }
        resolve(data);
      });
    child.stdin?.on("error", () => undefined);
    child.stdin?.end(stdin);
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
