// Your card's writes (WP10a): the pairs `profile set` takes, and the card record's one debounced
// publish (R34), against a fake ryoku-hub on PATH. The channels themselves run in the sandbox
// journey (src/sections/current/current-ui.test.mjs), where the real main process checks them.
import assert from "node:assert/strict";
import { chmod, mkdir, mkdtemp, readdir, readFile, rm, writeFile } from "node:fs/promises";
import { tmpdir } from "node:os";
import { dirname, join } from "node:path";
import { after, before, test } from "node:test";
import { setTimeout as sleep } from "node:timers/promises";
import { argument, publisher } from "../electron/profile-edit.mts";

let dir = "", calls = "", hero = '{"kind":"default"}';

const said = async () => (await readFile(calls, "utf8").catch(() => "")).trim().split("\n").filter(Boolean);
const offline = () => rm(join(dir, "data", "ryoku", "badge", "online"), { force: true });

before(async () => {
  dir = await mkdtemp(join(tmpdir(), "card-studio-profile-"));
  process.env.XDG_CONFIG_HOME = join(dir, "config");
  process.env.XDG_DATA_HOME = join(dir, "data");
  process.env.XDG_STATE_HOME = join(dir, "state");
  process.env.XDG_CACHE_HOME = join(dir, "cache");
  process.env.XDG_RUNTIME_DIR = dir;
  calls = join(dir, "calls");
  await mkdir(join(dir, "data", "ryoku", "badge"), { recursive: true });
  await writeFile(join(dir, "data", "ryoku", "badge", "online"), "on");
  // the fake answers whatever the test last wrote, and keeps every argv it was called with
  await writeFile(join(dir, "ryoku-hub"), `#!/bin/sh
echo "$*" >> "${"$"}XDG_RUNTIME_DIR/calls"
case "$1 $2 $3" in
  "profile get hero") printf '%s\\n' "$(cat "${"$"}XDG_RUNTIME_DIR/hero")" ;;
  "cards render") printf 'picture' > "$6"; printf '{"file":"%s"}\\n' "$6" ;;
  "badge sync") sleep 0.4; printf '{"online":true}\\n' ;;
  outputs) printf '[]\\n' ;;
  *) printf '{}\\n' ;;
esac
`);
  await writeFile(join(dir, "ryoku-sysinfo"), "#!/bin/sh\nprintf 'Mira\\nhost\\nKite\\nx86_64\\n6.19\\nsh\\nCPU\\n2C / 4T\\nSample RTX 3070\\n\\n1 / 8 GB\\n10\\n10 / 128 GB\\n7\\n2h\\n916\\n1280x720\\n60 Hz\\n'\n");
  await writeFile(join(dir, "ryoku-profile-stats"), "#!/bin/sh\nprintf '0 0\\n0 0\\n'\n");
  await chmod(join(dir, "ryoku-hub"), 0o755);
  await chmod(join(dir, "ryoku-sysinfo"), 0o755);
  await chmod(join(dir, "ryoku-profile-stats"), 0o755);
  await writeFile(join(dir, "hero"), hero);
  process.env.PATH = `${dir}:${process.env.PATH}`;
  process.env.RYOKU_STUDIO_SURFACE = "window";
});
after(() => rm(dir, { recursive: true, force: true }));

const ask = async (write: (p: ReturnType<typeof publisher>) => void, wait = 3600) => {
  const lines = (await said()).length;
  const publish = publisher();
  write(publish);
  await sleep(wait);
  return (await said()).slice(lines);
};
const withHero = async (answer: string) => writeFile(join(dir, "hero"), answer);

test("text stays text and everything else is JSON", () => {
  assert.equal(argument("hero.zoom", 1.4), "hero.zoom=1.4");
  assert.equal(argument("text.name", "2026"), "text.name=2026");
  assert.equal(argument("text.name", 2026), "text.name=2026");
  assert.equal(argument("text.epithets", ["Daybreak", "Kite"]), 'text.epithets=["Daybreak","Kite"]');
  assert.equal(argument("blocks", { specs: true }), 'blocks={"specs":true}');
  assert.equal(argument("hero.invert", false), "hero.invert=false");
});

test("a change publishes once, with the card's own flags and no designed code", async () => {
  const runs = await ask(publish => { publish.schedule(); publish.schedule(); });
  const sync = runs.filter(line => line.startsWith("badge sync"));
  assert.equal(sync.length, 1, `sync ran ${sync.length} times`);
  assert.ok(!runs.some(line => line.startsWith("cards render")), "a stock figure needs no picture of the card");
  const argv = sync[0].split(" ");
  assert.deepEqual(argv.slice(0, 2), ["badge", "sync"]);
  for (const flag of ["--threads", "--ram", "--refresh", "--width", "--gpu-class", "--gpu", "--distro", "--wm"]) assert.ok(argv.includes(flag), `missing ${flag}`);
  assert.ok(argv.some(word => word.startsWith("--igpu=")), "no --igpu=");
  assert.ok(!argv.includes("--design"), "badge sync never asks for the designed code");
  assert.ok(!argv.includes("--picture"));
});

test("a custom figure is published as a still of the card, and the still is not left behind", async () => {
  await withHero('{"kind":"custom"}');
  const runs = await ask(publish => publish.schedule());
  assert.ok(runs.some(line => line.startsWith("cards render own sync ")), "the sync picture was never drawn");
  const sync = runs.find(line => line.startsWith("badge sync"))!.split(" ");
  const picture = sync[sync.indexOf("--picture") + 1];
  assert.match(picture, /card-studio-sync-[^/]+\/card\.png$/);
  assert.equal(await readFile(picture, "utf8").catch(() => "gone"), "gone", "the publish picture is deleted");
  assert.equal(await readdir(dirname(picture)).catch(() => "gone"), "gone", "its folder goes with it");
});

test("a card that stays home is never published", async () => {
  await offline();
  assert.deepEqual(await ask(publish => publish.schedule()), []);
});
test("changes while one publish runs wait for it to land", async () => {
  const publish = publisher();
  publish.schedule();
  await sleep(3100);           // the first run has started and is still waiting on the service
  publish.schedule();
  await sleep(1500);
  const runs = (await said()).filter(line => line.startsWith("badge sync"));
  assert.equal(runs.length, 2, `sync ran ${runs.length} times in a row`);
});
