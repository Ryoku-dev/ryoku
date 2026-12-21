// The AI chat panel's reach into Ryoni (design.md R29, R38), as AssistantSession.qml runs it:
// `ryoku-ryoni-engine rpc` for harnesses, providers and OMP's models, and `oni-helper` for one
// streamed reply at a time. Reply lines and the exit both reach the window as events, which keep
// their order, so the panel reads every line before the exit. Pure Node apart from the types, so
// the tests run it against a fake ryoku-ryoni-engine on PATH.
import { spawn, type ChildProcess } from "node:child_process";
import { studio } from "../hub.mts";
import type { Context } from "./context.mts";

const ENGINE = "ryoku-ryoni-engine";
const RPC_TIMEOUT = 60_000; // a refresh probes every harness; nothing above it to wait for
const REPLY_TIMEOUT = 300_000; // AssistantSession.qml's timer, Ryoni's own deadline too
const OUTPUT_LIMIT = 4 << 20; // a 65,536 character reply in JSON frames fits many times over
const REQUEST_LIMIT = 4 << 20;
const HARNESSES = ["ryoni", "pi", "omp", "claude", "codex"];
// oni-helper's own checks (Ryoni engine/src/oni-helper.ts readRequest, card-studio-tools.ts)
const PROVIDER = /^[\w][\w.-]{0,127}$/;
const MODEL = /^[\w][\w.\-:@/+[\]]{0,255}$/;
const LAYER = /^[A-Za-z0-9_-]{1,32}$/; // ryoku-hub's layer ids (studio.go), as Ryoni checks them

type Send = (channel: string, payload?: unknown) => void;
type Fields = Record<string, unknown>;

// a refusal reaches the window as an error with this text; nothing reaches Ryoni
function fields(value: unknown, what: string): Fields {
  if (value && typeof value === "object" && !Array.isArray(value)) return value as Fields;
  throw new Error(`Card Studio could not read ${what}.`);
}

// The child leads its own process group, so stopping it also stops the harness it started.
function kill(child: ChildProcess, signal: NodeJS.Signals): void {
  try { process.kill(-child.pid!, signal); } catch { /* gone */ }
}
function end(child: ChildProcess): void {
  if (!child.pid) return;
  kill(child, "SIGTERM");
  setTimeout(() => kill(child, "SIGKILL"), 2000).unref();
}

// Main rebuilds each request, so the window can choose only the op and a refresh.
function rpcRequest(payload: unknown): Fields {
  const { op, refresh } = fields(payload, "this Ryoni request");
  if (op === "harnesses") return { op, refresh: refresh === true };
  if (op === "providers") return { op };
  if (op === "omp-model-picker") return { op, harness: "omp", query: "", limit: 100 };
  throw new Error("Card Studio asks Ryoni only for harnesses, providers and OMP's models.");
}

// The answer, or null when the engine is missing, fails or answers what is not JSON: the panel
// then says Ryoni could not be reached, as the QML Studio does.
export function rpc(payload: unknown): Promise<unknown> {
  const request = rpcRequest(payload);
  return new Promise(resolve => {
    const child = spawn(ENGINE, ["rpc"], { detached: true, stdio: ["pipe", "pipe", "ignore"] });
    let out = "";
    const timer = setTimeout(() => end(child), RPC_TIMEOUT);
    child.stdout.setEncoding("utf8").on("data", (chunk: string) => {
      out += chunk;
      if (out.length > OUTPUT_LIMIT) end(child);
    });
    child.stdin.on("error", () => undefined);
    child.stdin.end(JSON.stringify(request));
    child.on("error", () => undefined);
    child.on("close", code => {
      clearTimeout(timer);
      try { resolve(code === 0 ? JSON.parse(out) : null); } catch { resolve(null); }
    });
  });
}

// What oni-helper takes from the Studio: the triple, plain text messages in its order (a system
// one only first, the person's last, none empty), and the Card Studio tools only in the one shape
// Ryoni accepts. No pictures ever leave from here.
function chatRequest(value: unknown): Fields {
  const { harness, provider, model, messages, tools } = fields(value, "this message");
  if (!HARNESSES.includes(harness as string) || typeof provider !== "string" || !PROVIDER.test(provider)
    || typeof model !== "string" || !MODEL.test(model) || !Array.isArray(messages) || !messages.length || messages.length > 64) {
    throw new Error("Ryoni does not take this request.");
  }
  const said = messages.map((item, index) => {
    const { role, content } = fields(item, "a message");
    if (!(role === "user" || role === "assistant" || (role === "system" && index === 0)) || typeof content !== "string" || !content.trim()) {
      throw new Error("Ryoni does not take this message.");
    }
    return { role, content };
  });
  if (said.at(-1)!.role !== "user") throw new Error("Ryoni does not take this message.");
  const request: Fields = { harness, provider, model, messages: said };
  if (tools !== undefined) {
    const { kind, project, scope, selected } = fields(tools, "the Card Studio tools");
    if (kind !== "card-studio" || typeof project !== "string" || !/^[0-9a-f]{12}$/.test(project)
      || !["card", "selection", "ask"].includes(scope as string) || !Array.isArray(selected) || selected.length > 64
      || !selected.every(id => typeof id === "string" && LAYER.test(id))) {
      throw new Error("Ryoni does not take these Card Studio tools.");
    }
    request.tools = { kind, project, scope, selected: [...selected] };
  }
  return request;
}

let running: ChildProcess | null = null;
// a quit mid-reply ends the reply too, harness and all
process.on("exit", () => { if (running) kill(running, "SIGTERM"); });

// One reply at a time: every line of stdout as studio:assistant:line {turn, line}, then
// studio:assistant:exit {turn, code, timedOut}; only code 0 is a clean exit (a missing engine
// closes with -2, a stopped one with null).
export function chat(payload: unknown, send: Send, timeout = REPLY_TIMEOUT): void {
  const { turn, request } = fields(payload, "this message");
  if (!Number.isSafeInteger(turn) || (turn as number) < 0) throw new Error("Card Studio could not read this message.");
  if (running) throw new Error("Ryoni is still answering.");
  const text = JSON.stringify(chatRequest(request));
  if (text.length > REQUEST_LIMIT) throw new Error("This conversation is too long to send.");
  const child = spawn(ENGINE, ["oni-helper"], { detached: true, stdio: ["pipe", "pipe", "ignore"] });
  running = child;
  let buffer = "";
  let size = 0;
  let timedOut = false;
  const timer = setTimeout(() => {
    timedOut = true;
    end(child);
  }, timeout);
  const line = (text: string) => { if (text.trim()) send("studio:assistant:line", { turn, line: text }); };
  child.stdout.setEncoding("utf8").on("data", (chunk: string) => {
    size += chunk.length;
    if (size > OUTPUT_LIMIT) return end(child);
    buffer += chunk;
    for (let at = buffer.indexOf("\n"); at >= 0; at = buffer.indexOf("\n")) {
      line(buffer.slice(0, at));
      buffer = buffer.slice(at + 1);
    }
  });
  child.stdin.on("error", () => undefined);
  child.stdin.end(text);
  child.on("error", () => undefined);
  child.on("close", code => {
    clearTimeout(timer);
    if (running === child) running = null;
    line(buffer);
    send("studio:assistant:exit", { turn, code, timedOut });
  });
}

// Stop sends SIGTERM, as the QML Studio's stop does, then SIGKILL to what is left after 2 s.
export function stop(): void {
  if (running) end(running);
}

export function register(ctx: Context): void {
  ctx.handle("studio:assistant:rpc", rpc);
  ctx.handle("studio:assistant:send", payload => chat(payload, ctx.send));
  ctx.handle("studio:assistant:stop", stop);
  // the whole candidate through Go's own decoder; nothing is written
  ctx.handle("studio:assistant:validate", payload => {
    const { id, project } = fields(payload, "this proposal");
    if (typeof id !== "string" || !/^[0-9a-f]{12}$/.test(id)) throw new Error("That is not a design id.");
    return studio("validate", [id], { stdin: JSON.stringify(fields(project, "this proposal")) });
  });
}
