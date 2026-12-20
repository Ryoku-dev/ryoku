// Card Studio on the ryoku-shell bus (ryoku/shell/ipc/bus.go): it serves target "studio" with
// fn "open", as the QML studio's IpcHandler did, so `ryoku-shell studio open` reaches a running
// window and the daemon then raises it by app id. Pure Node, tested against a fake socket.
import { connect, type Socket } from "node:net";
import { join } from "node:path";
import { xdg } from "./paths.mts";

export interface BusOptions {
  open(arg: string): void; // "", a section, or section/<12hex>
  path?: string;
}

const LINE_LIMIT = 1 << 20;

export function startBus({ open, path = join(xdg.runtime(), "ryoku-shell.sock") }: BusOptions): { stop(): void } {
  let socket: Socket | null = null;
  let timer: NodeJS.Timeout | undefined;
  let attempt = 0;
  let stopped = false;

  function answer(cmd: { id?: unknown; target?: unknown; fn?: unknown; prop?: unknown; args?: unknown }) {
    // the error words are the ones the daemon files as "missing" (runtime_ipc.go qsMissingPhrases)
    let done: Record<string, unknown> = { op: "done", id: cmd.id, ok: false, error: "target not found" };
    if (cmd.target === "studio") {
      const args = Array.isArray(cmd.args) ? cmd.args : [];
      if (cmd.fn !== "open") done.error = cmd.prop ? "property not found" : "function not found";
      else if (args.length !== 1 || typeof args[0] !== "string") done.error = "open takes one section";
      else {
        try {
          open(args[0]);
          done = { op: "done", id: cmd.id, ok: true, result: "" };
        } catch (error) {
          done.error = (error as Error).message;
        }
      }
    }
    socket?.write(JSON.stringify(done) + "\n");
  }

  function dial() {
    const conn = connect(path);
    socket = conn;
    let buffer = "";
    conn.setEncoding("utf8");
    conn.on("connect", () => {
      conn.write(`bus ${JSON.stringify({ v: 1, client: "studio", pid: process.pid })}\n${JSON.stringify({ op: "serve", targets: ["studio"] })}\n`);
    });
    conn.on("data", (chunk: string) => {
      buffer += chunk;
      for (let end = buffer.indexOf("\n"); end >= 0; end = buffer.indexOf("\n")) {
        const line = buffer.slice(0, end);
        buffer = buffer.slice(end + 1);
        let message: Record<string, unknown>;
        try { message = JSON.parse(line); } catch { continue; }
        if (message.op === "hello") attempt = 0;
        else if (message.op === "cmd") answer(message);
      }
      if (buffer.length > LINE_LIMIT) conn.destroy();
    });
    conn.on("error", () => undefined);
    conn.on("close", () => {
      if (socket === conn) socket = null;
      // the daemon restarts with the session; come back as BusWorker does, 250 ms doubling to 5 s
      if (!stopped) timer = setTimeout(dial, Math.min(5000, 250 * 2 ** Math.min(attempt++, 5)));
    });
  }

  dial();
  return {
    stop() {
      stopped = true;
      clearTimeout(timer);
      socket?.destroy();
    },
  };
}
