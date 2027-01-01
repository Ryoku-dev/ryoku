import { spawn, spawnSync } from "node:child_process";
import fs from "node:fs";
import os from "node:os";
import path from "node:path";
import vm from "node:vm";
import assert from "node:assert/strict";
import test from "node:test";

const context = {};
vm.createContext(context);
vm.runInContext(fs.readFileSync(new URL("./TailscaleSetup.js", import.meta.url), "utf8").replace(/^\.pragma library$/m, ""), context);
const script = context.script("'already open'");

// A stand-in tailscale: its state is a file, and a saved option makes `up` refuse
// while signed out, as the real one does.
const TAILSCALE = `#!/bin/sh
echo "tailscale $*" >> "$T/log"
case "$1 $2" in
"status --json") printf '{\\n  "BackendState": "%s",\\n  "AuthURL": "%s",\\n  "Self": {}\\n}\\n' "$(cat "$T/state")" "$(cat "$T/url" 2>/dev/null)"
  # the link was opened: signed in from the next read on
  [ ! -s "$T/url" ] || echo Running > "$T/state";;
"debug prefs") printf '{\\n\\t"ControlURL": "%s"\\n}\\n' "$(cat "$T/server" 2>/dev/null)";;
"debug localapi") [ ! -e "$T/old" ] || exit 1; echo https://login.example/a/1 > "$T/url";;
"up ") if [ -s "$T/server" ] && [ "$(cat "$T/state")" = NeedsLogin ]; then echo "requires mentioning all non-default flags" >&2; exit 1; fi;;
esac
`;

function machine(files) {
    const dir = fs.mkdtempSync(path.join(os.tmpdir(), "tailscale-setup-"));
    fs.mkdirSync(path.join(dir, "bin"));
    const bin = (name, text) => fs.writeFileSync(path.join(dir, "bin", name), text, { mode: 0o755 });
    bin("tailscale", TAILSCALE);
    bin("sudo", '#!/bin/sh\n[ ! -e "$T/locked" ] || exit 1\nexec "$@"\n');
    bin("ryoku-host", '#!/bin/sh\necho "ryoku-host $*" >> "$T/log"\n');
    for (const [name, text] of Object.entries(files))
        fs.writeFileSync(path.join(dir, name), text);
    const env = { ...process.env, T: dir, XDG_RUNTIME_DIR: dir, PATH: path.join(dir, "bin") + ":" + process.env.PATH };
    return {
        dir, env,
        run() {
            const result = spawnSync("sh", ["-c", script], { env, encoding: "utf8", timeout: 15000 });
            const logFile = path.join(dir, "log");
            return { out: result.stdout + result.stderr, log: fs.existsSync(logFile) ? fs.readFileSync(logFile, "utf8") : "" };
        }
    };
}

test("a first sign-in goes through tailscale up", () => {
    const { log } = machine({ state: "NeedsLogin" }).run();
    assert.match(log, /svc --system enable --now tailscaled/);
    assert.match(log, /tailscale set --operator=\S+/);
    assert.match(log, /tailscale up$/m);
    assert.doesNotMatch(log, /localapi/);
});

test("an expired sign-in with saved options still shows one link", () => {
    const { out, log } = machine({ state: "NeedsLogin", server: "https://control.example" }).run();
    assert.equal(out.match(/https:\/\/login\.example\/a\/1/g)?.length, 1);
    assert.doesNotMatch(out, /non-default/);
    assert.match(log, /localapi POST \/localapi\/v0\/login-interactive/);
    // signed in, `up` would only complain about a login server of your own
    assert.doesNotMatch(log, /tailscale up/);
});

test("a tailscale without that call falls back to up", () => {
    const { out } = machine({ state: "NeedsLogin", server: "https://control.example", old: "" }).run();
    assert.match(out, /non-default/);
});

test("switched off on purpose, it stays off", () => {
    assert.doesNotMatch(machine({ state: "Stopped", server: "https://control.example" }).run().log, /tailscale up|localapi/);
});

test("a refused password stops before anything changes", () => {
    assert.equal(machine({ state: "NeedsLogin", locked: "" }).run().log, "");
});

test("a second window only says so, and the lock goes with the first", async () => {
    const box = machine({ state: "NeedsLogin" });
    const holder = spawn("flock", [path.join(box.dir, "ryoku-tailscale.lock"), "sh", "-c", "echo held; read _"], { stdio: ["pipe", "pipe", "inherit"] });
    await new Promise(resolve => holder.stdout.once("data", resolve));
    assert.deepEqual(box.run(), { out: "already open\n", log: "" });
    holder.stdin.end();
    await new Promise(resolve => holder.once("exit", resolve));
    assert.match(box.run().log, /tailscale up$/m);
});
