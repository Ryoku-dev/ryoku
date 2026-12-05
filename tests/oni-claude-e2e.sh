#!/usr/bin/env bash
# ONI_BIN must name the freshly built executable; Claude itself is not mocked.
set -euo pipefail
skip() { printf 'SKIP: %s\n' "$*"; exit 77; }
fail() { printf 'FAIL: %s\n' "$*" >&2; exit 1; }
root=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd)
if [[ ${1:-} != --isolated ]]; then
    oni=${ONI_BIN:-}
    claude=${CLAUDE_PROOF_BIN:-$(command -v claude || true)}
    [[ $oni = /* && -x $oni && ! -d $oni ]] || skip 'ONI_BIN must be an absolute path to the built ryoku-oni executable'
    [[ $claude = /* && -x $claude && ! -d $claude ]] || skip 'an installed Claude Code executable is required'
    for cmd in node unshare ip mount timeout; do command -v "$cmd" >/dev/null || skip "$cmd is required"; done
    if ! unshare --user --map-root-user --net --mount --pid --fork --mount-proc sh -c 'ip link set lo up && mount --make-rprivate /' 2>/dev/null; then
        skip 'private user, network, mount and PID namespaces with loopback are required'
    fi
    exec unshare --user --map-root-user --net --mount --pid --fork --mount-proc env -i PATH=/usr/bin:/bin ONI_BIN="$oni" CLAUDE_PROOF_BIN="$claude" bash "$0" --isolated
fi
ip link set lo up || fail 'cannot enable isolated loopback'
mount --make-rprivate / || fail 'cannot isolate mounts'
tmp=$(mktemp -d)
server_pid=
cleanup() {
    if [[ -n $server_pid ]]; then kill "$server_pid" 2>/dev/null || true; wait "$server_pid" 2>/dev/null || true; fi
    rm -rf -- "$tmp"
}
trap cleanup EXIT
mkdir -p "$tmp/home/.config/ryoku" "$tmp/claude/skills/other" "$tmp/bin" "$tmp/runtime" "$tmp/data/applications" "$tmp/system-data" "$tmp/work"
chmod 700 "$tmp/runtime"
ln -s "$ONI_BIN" "$tmp/bin/ryoku-oni"
ln -s "$CLAUDE_PROOF_BIN" "$tmp/bin/claude"
cat > "$tmp/bin/ryoku-hub" <<'STUB'
#!/bin/sh
[ "$#" -eq 2 ] && [ "$1" = oni ] && [ "$2" = route ] || exit 2
node -e 'let s="";process.stdin.on("data",x=>s+=x);process.stdin.on("end",()=>{const x=JSON.parse(s);if(Object.keys(x).join()!=="text" || x.text!=="Inspect fixture applications")process.exit(2);require("fs").appendFileSync(process.env.PROOF_DIR+"/account.log",s+"\n");console.log(JSON.stringify({area:"applications",intent:"query"}));})'
STUB
cat > "$tmp/bin/gio" <<'STUB'
#!/bin/sh
printf '%s\n' "$*" >> "$PROOF_DIR/launcher.log"
[ "$#" -eq 2 ] && [ "$1" = launch ] && [ "$2" = "$XDG_DATA_HOME/applications/oni-fixture.desktop" ]
STUB
cat > "$tmp/bin/xdg-open" <<'STUB'
#!/bin/sh
printf '%s\n' "$*" >> "$PROOF_DIR/browser.log"
[ "$#" -eq 1 ] && [ "$1" = https://example.invalid/oni-proof ]
STUB
cat > "$tmp/bin/fixture-user-hook" <<'STUB'
#!/bin/sh
printf 'user hook\n' >> "$PROOF_DIR/user-hook.log"
STUB
chmod 700 "$tmp/bin/ryoku-hub" "$tmp/bin/gio" "$tmp/bin/xdg-open" "$tmp/bin/fixture-user-hook"
cat > "$tmp/data/applications/oni-fixture.desktop" <<'DESKTOP'
[Desktop Entry]
Type=Application
Name=Oni Fixture App
Exec=/nonexistent/oni-fixture
DESKTOP
export HOME="$tmp/home" CLAUDE_CONFIG_DIR="$tmp/claude" XDG_CONFIG_HOME="$tmp/home/.config" XDG_DATA_HOME="$tmp/data" XDG_DATA_DIRS="$tmp/system-data" XDG_RUNTIME_DIR="$tmp/runtime" XDG_CACHE_HOME="$tmp/home/.cache" PROOF_DIR="$tmp" PATH="$tmp/bin:/usr/bin:/bin"
export ANTHROPIC_API_KEY=fixture-only ANTHROPIC_MODEL=fixture CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC=1 DISABLE_TELEMETRY=1 DISABLE_ERROR_REPORTING=1 DISABLE_AUTOUPDATER=1
printf '{"hasCompletedOnboarding":true,"theme":"dark"}\n' > "$HOME/.claude.json"
printf '{"hasCompletedOnboarding":true,"theme":"dark"}\n' > "$CLAUDE_CONFIG_DIR/.claude.json"
printf '%s\n' 'unrelated skill' > "$CLAUDE_CONFIG_DIR/skills/other/SKILL.md"
cat > "$CLAUDE_CONFIG_DIR/settings.json" <<'SETTINGS'
{"env":{"ONI_FIXTURE_UNRELATED":"keep"},"permissions":{"allow":["Bash(ryoku-oni tool apps find *)"],"deny":["Bash(rm -rf *)"]},"hooks":{"UserPromptSubmit":[{"hooks":[{"type":"command","command":"fixture-user-hook"}]}],"Stop":[{"hooks":[{"type":"command","command":"true"}]}]}}
SETTINGS
cp "$CLAUDE_CONFIG_DIR/settings.json" "$tmp/original-settings.json"
printf '{"oni":{"on":true,"fullAccess":true,"harness":"claude"}}\n' > "$XDG_CONFIG_HOME/ryoku/shell.json"
cd "$tmp/work"
node "$root/tests/fixtures/oni-claude-model-server.mjs" "$tmp" >"$tmp/server.out" 2>"$tmp/server.err" &
server_pid=$!
for _ in {1..100}; do [[ -s $tmp/port ]] && break; kill -0 "$server_pid" 2>/dev/null || fail 'model fixture exited'; sleep .05; done
[[ -s $tmp/port ]] || fail 'model fixture did not become ready'
port=$(<"$tmp/port")
export ANTHROPIC_BASE_URL="http://127.0.0.1:$port"
printf '{"ANTHROPIC_BASE_URL":"%s"}\n' "$ANTHROPIC_BASE_URL" > "$tmp/broker-env.json"
status() {
    ryoku-oni harness list | node -e 'let s="";process.stdin.on("data",x=>s+=x);process.stdin.on("end",()=>{let h=JSON.parse(s).harnesses.find(x=>x.id==="claude");if(!h||!h.installed||!h.supported||h.connected!==(process.argv[1]==="true"))process.exit(1)})' "$1" || fail "unexpected Claude harness state (connected=$1)"
}
settings_preserved() {
    node - "$tmp/original-settings.json" "$CLAUDE_CONFIG_DIR/settings.json" "$1" <<'NODE' || fail 'Claude settings or unrelated hooks changed'
const fs = require('fs');
const assert = require('assert');
const [original, current, connected] = process.argv.slice(2);
const expected = JSON.parse(fs.readFileSync(original));
const actual = JSON.parse(fs.readFileSync(current));
const groups = actual.hooks.UserPromptSubmit;
const owned = groups.filter(g => g.hooks?.some(h => h.command === 'ryoku-oni harness-hook claude'));
assert.strictEqual(owned.length, connected === 'true' ? 1 : 0);
actual.hooks.UserPromptSubmit = groups.filter(g => !owned.includes(g));
assert.deepStrictEqual(actual, expected);
NODE
    [[ $(<"$CLAUDE_CONFIG_DIR/skills/other/SKILL.md") = 'unrelated skill' ]] || fail 'unrelated skill changed'
}
run_case() {
    local scenario=$1 prompt=$2
    printf '%s' "$scenario" > "$tmp/scenario"
    # Bash is preapproved only inside this isolated fixture; the local model
    # emits a fixed sequence of commands and cannot reach external networks.
    if ! timeout 60 claude --print --output-format json --model fixture --tools Bash --allowedTools Bash -- "$prompt" > "$tmp/$scenario.out" 2> "$tmp/$scenario.err"; then
        cat "$tmp/$scenario.err" "$tmp/$scenario.out" >&2
        [[ ! -f $tmp/fixture-errors.log ]] || cat "$tmp/fixture-errors.log" >&2
        fail "Claude $scenario failed"
    fi
    if [[ ! -f $tmp/$scenario.ok ]]; then
        [[ ! -f $tmp/fixture-errors.log ]] || cat "$tmp/fixture-errors.log" >&2
        cat "$tmp/$scenario.err" "$tmp/$scenario.out" >&2
        fail "model did not observe all expected $scenario results"
    fi
}
status false
ryoku-oni harness connect claude >/dev/null
status true
settings_preserved true
run_case connected 'Inspect fixture applications and perform the requested safe fixture operations.'
[[ -s $tmp/account.log && -s $tmp/launcher.log && -s $tmp/browser.log ]] || fail 'expected account and launcher stubs were not called'
account_before_ask=$(wc -l < "$tmp/account.log")
printf 'ask' > "$tmp/scenario"
if ! printf '%s\n' '{"text":"Find the fixture app through Oni."}' | timeout 90 ryoku-oni ask > "$tmp/ask.out" 2> "$tmp/ask.err"; then
    cat "$tmp/ask.err" "$tmp/ask.out" >&2
    [[ ! -f $tmp/fixture-errors.log ]] || cat "$tmp/fixture-errors.log" >&2
    fail 'Oni could not complete a request with the connected Claude harness'
fi
[[ -f $tmp/ask.ok ]] || fail 'Claude did not complete the Oni tool loop'
node -e 'const fs=require("fs");const x=JSON.parse(fs.readFileSync(process.argv[1],"utf8"));if(Object.keys(x).join()!=="text"||x.text!=="Fixture Oni answer: Oni Fixture App is available.")process.exit(1)' "$tmp/ask.out" || fail 'Oni did not return the Claude final answer'
[[ $(wc -l < "$tmp/account.log") = "$account_before_ask" ]] || fail 'local Oni context unexpectedly contacted classification'
account_before=$(wc -l < "$tmp/account.log")
launch_before=$(wc -l < "$tmp/launcher.log")
browser_before=$(wc -l < "$tmp/browser.log")
printf '{"oni":{"on":false}}\n' > "$XDG_CONFIG_HOME/ryoku/shell.json"
run_case disabled 'Inspect fixture applications.'
ryoku-oni harness disconnect claude >/dev/null
status false
settings_preserved false
[[ ! -e $CLAUDE_CONFIG_DIR/skills/ryoku-oni/SKILL.md ]] || fail 'disconnected Oni skill remains'
printf '{"oni":{"on":true,"fullAccess":true}}\n' > "$XDG_CONFIG_HOME/ryoku/shell.json"
run_case disconnected 'Say hello.'
[[ $(wc -l < "$tmp/account.log") = "$account_before" && $(wc -l < "$tmp/launcher.log") = "$launch_before" && $(wc -l < "$tmp/browser.log") = "$browser_before" ]] || fail 'disabled or disconnected session invoked a boundary'
[[ -f $tmp/user-hook.log && $(wc -l < "$tmp/user-hook.log") -ge 3 ]] || fail 'existing UserPromptSubmit hook did not run in all sessions'
printf '%s\n' 'PASS: real Claude Code received the connected UserPromptSubmit hook, read the Ryoku skill, and ran Oni context and tools against isolated stubs.'
printf '%s\n' 'PASS: disabled Oni supplied no hook guidance and rejected context; disconnect removed only Oni integration. Existing settings and user hooks were preserved. No real account, model, application or external network was used.'
