// The bus client against a fake ryoku-shell daemon socket.
import assert from "node:assert/strict";
import { mkdtemp, rm } from "node:fs/promises";
import { createServer, type Socket } from "node:net";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { test } from "node:test";
import { startBus } from "../electron/bus.mts";

function daemon(path: string) {
  const connections: { socket: Socket; lines: string[] }[] = [];
  const waiters: (() => void)[] = [];
  const server = createServer(socket => {
    const connection = { socket, lines: [] as string[] };
    connections.push(connection);
    let buffer = "";
    socket.setEncoding("utf8");
    socket.on("data", (chunk: string) => {
      buffer += chunk;
      for (let end = buffer.indexOf("\n"); end >= 0; end = buffer.indexOf("\n")) {
        connection.lines.push(buffer.slice(0, end));
        buffer = buffer.slice(end + 1);
      }
      waiters.splice(0).forEach(wake => wake());
    });
  });
  server.listen(path);
  const until = async (ready: () => boolean) => { while (!ready()) await new Promise<void>(wake => waiters.push(wake)); };
  return { server, connections, until };
}

test("handshake, serve, open and the daemon's missing words; back after a restart", async t => {
  const dir = await mkdtemp(join(tmpdir(), "card-studio-bus-"));
  t.after(() => rm(dir, { recursive: true, force: true }));
  const path = join(dir, "ryoku-shell.sock");
  const opened: string[] = [];
  let fake = daemon(path);
  const bus = startBus({ path, open: arg => { opened.push(arg); } });
  t.after(() => bus.stop());

  await fake.until(() => fake.connections[0]?.lines.length >= 2);
  const { socket, lines } = fake.connections[0];
  assert.match(lines[0], /^bus \{"v":1,"client":"studio","pid":\d+\}$/);
  assert.deepEqual(JSON.parse(lines[1]), { op: "serve", targets: ["studio"] });

  socket.write(JSON.stringify({ op: "hello", v: 1, topics: [], methods: [] }) + "\n");
  const commands = [
    { op: "cmd", id: 1, target: "studio", fn: "open", args: ["design/0123456789ab"] },
    { op: "cmd", id: 2, target: "studio", fn: "open", args: [""] },
    { op: "cmd", id: 3, target: "studio", fn: "close", args: [] },
    { op: "cmd", id: 4, target: "hub", fn: "open", args: ["x"] },
    { op: "cmd", id: 5, target: "studio", fn: "open", args: [1] },
  ];
  socket.write("not json\n" + commands.map(command => JSON.stringify(command)).join("\n") + "\n");
  await fake.until(() => lines.length >= 7);
  assert.deepEqual(lines.slice(2).map(line => JSON.parse(line)), [
    { op: "done", id: 1, ok: true, result: "" },
    { op: "done", id: 2, ok: true, result: "" },
    { op: "done", id: 3, ok: false, error: "function not found" },
    { op: "done", id: 4, ok: false, error: "target not found" },
    { op: "done", id: 5, ok: false, error: "open takes one section" },
  ]);
  assert.deepEqual(opened, ["design/0123456789ab", ""]);

  // the daemon restarts: the client dials again on its own
  socket.destroy();
  await new Promise<void>(done => fake.server.close(() => done()));
  fake = daemon(path);
  t.after(() => fake.server.close());
  await fake.until(() => fake.connections[0]?.lines.length >= 2);
  assert.deepEqual(JSON.parse(fake.connections[0].lines[1]), { op: "serve", targets: ["studio"] });
});
