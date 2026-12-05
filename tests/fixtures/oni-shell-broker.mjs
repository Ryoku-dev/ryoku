import net from 'node:net';
import fs from 'node:fs';
import path from 'node:path';
import {spawn} from 'node:child_process';

const runtime = process.env.XDG_RUNTIME_DIR;
const bin = process.env.ONI_BIN;
if (!runtime || !bin) throw new Error('isolated Oni runtime and executable required');
const dir = path.join(runtime, `ryoku-oni-${process.getuid()}`);
fs.mkdirSync(dir, {mode: 0o700, recursive: true});
let child;
const server = net.createServer(socket => {
  let buffer = '';
  socket.on('data', data => {
    buffer += data;
    if (buffer.length > 64) return socket.destroy();
    if (!buffer.includes('\n')) return;
    if (buffer !== 'start\n') return socket.destroy();
    if (!child || child.exitCode !== null || child.signalCode !== null) {
      const env = {...process.env, RYOKU_ONI_LIFELINE_FD: '3'};
      const extra = path.join(process.env.PROOF_DIR, 'broker-env.json');
      if (fs.existsSync(extra)) Object.assign(env, JSON.parse(fs.readFileSync(extra, 'utf8')));
      child = spawn(bin, ['_serve'], {stdio: ['ignore', 'ignore', 'ignore', 'pipe'], env});
      child.on('error', () => {});
    }
    fs.appendFileSync(path.join(process.env.PROOF_DIR, 'broker.log'), 'start requested\n');
    socket.end('ok\n');
  });
});
server.listen(path.join(dir, 'start.sock'));
process.on('SIGTERM', () => {
  if (child && child.exitCode === null && child.signalCode === null) child.kill('SIGTERM');
  server.close(() => process.exit(0));
});
