#!/usr/bin/env bash
# ONI_BIN must name the freshly built executable; this proof uses real Codex.
set -euo pipefail
skip() { printf 'SKIP: %s\n' "$*"; exit 77; }
fail() { printf 'FAIL: %s\n' "$*" >&2; exit 1; }
root=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd)
if [[ ${1:-} != --isolated ]]; then
    oni=${ONI_BIN:-}
    codex=${CODEX_PROOF_BIN:-$(command -v codex || true)}
    [[ $oni = /* && -x $oni && ! -d $oni ]] || skip 'ONI_BIN must be an absolute path to the built ryoku-oni executable'
    [[ $codex = /* && -x $codex && ! -d $codex ]] || skip 'installed Codex executable required'
    for cmd in node unshare ip mount timeout; do command -v "$cmd" >/dev/null || skip "$cmd is required"; done
    if ! unshare --user --map-root-user --net --mount --pid --fork --mount-proc sh -c 'ip link set lo up && mount --make-rprivate /' 2>/dev/null; then
        skip 'private user, network, mount and PID namespaces with loopback are required'
    fi
    exec unshare --user --map-root-user --net --mount --pid --fork --mount-proc env -i PATH=/usr/bin:/bin ONI_BIN="$oni" CODEX_PROOF_BIN="$codex" bash "$0" --isolated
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
mkdir -p "$tmp/home/.config/ryoku" "$tmp/codex" "$tmp/bin" "$tmp/runtime" "$tmp/data/applications" "$tmp/system-data" "$tmp/work"
chmod 700 "$tmp/runtime"
ln -s "$ONI_BIN" "$tmp/bin/ryoku-oni"
ln -s "$CODEX_PROOF_BIN" "$tmp/bin/codex"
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
chmod 700 "$tmp/bin/ryoku-hub" "$tmp/bin/gio" "$tmp/bin/xdg-open"
cat > "$tmp/data/applications/oni-fixture.desktop" <<'DESKTOP'
[Desktop Entry]
Type=Application
Name=Oni Fixture App
Exec=/nonexistent/oni-fixture
DESKTOP
export HOME="$tmp/home" CODEX_HOME="$tmp/codex" XDG_CONFIG_HOME="$tmp/home/.config" XDG_DATA_HOME="$tmp/data" XDG_DATA_DIRS="$tmp/system-data" XDG_RUNTIME_DIR="$tmp/runtime" PROOF_DIR="$tmp" PATH="$tmp/bin:/usr/bin:/bin" ONI_TEST_KEY=fixture-only
printf '{"oni":{"on":true,"fullAccess":true,"harness":"codex"}}\n' > "$XDG_CONFIG_HOME/ryoku/shell.json"
cd "$tmp/work"
node "$root/tests/fixtures/oni-codex-model-server.mjs" "$tmp" >"$tmp/server.out" 2>"$tmp/server.err" &
server_pid=$!
for _ in {1..100}; do [[ -s $tmp/port ]] && break; kill -0 "$server_pid" 2>/dev/null || fail 'model fixture exited'; sleep .05; done
[[ -s $tmp/port ]] || fail 'model fixture did not become ready'
port=$(<"$tmp/port")
cat > "$CODEX_HOME/config.toml" <<CONFIG
model = "fixture"
model_provider = "oni-proof"
model_reasoning_effort = "low"
approval_policy = "never"
sandbox_mode = "danger-full-access"
[model_providers.oni-proof]
name = "Oni fixture"
base_url = "http://127.0.0.1:$port/v1"
env_key = "ONI_TEST_KEY"
wire_api = "responses"
[features]
hooks = true
CONFIG
status() {
    ryoku-oni harness list | node -e 'let s="";process.stdin.on("data",x=>s+=x);process.stdin.on("end",()=>{let h=JSON.parse(s).harnesses.find(x=>x.id==="codex");if(!h||!h.installed||!h.supported||h.connected!==(process.argv[1]==="true"))process.exit(1)})' "$1" || fail "unexpected Codex harness state (connected=$1)"
}
run_case() {
    local scenario=$1 prompt=$2
    printf '%s' "$scenario" > "$tmp/scenario"
    # The trust bypass applies only to this invocation, within the private
    # namespace and fresh CODEX_HOME. The model server can issue only fixed commands.
    if ! timeout 60 codex --no-daemon exec --dangerously-bypass-hook-trust --dangerously-bypass-approvals-and-sandbox --skip-git-repo-check --ephemeral --json "$prompt" > "$tmp/$scenario.out" 2> "$tmp/$scenario.err"; then
        cat "$tmp/$scenario.err" "$tmp/$scenario.out" >&2
        [[ ! -f $tmp/fixture-errors.log ]] || cat "$tmp/fixture-errors.log" >&2
        fail "Codex $scenario failed"
    fi
    if [[ ! -f $tmp/$scenario.ok ]]; then
        [[ ! -f $tmp/fixture-errors.log ]] || cat "$tmp/fixture-errors.log" >&2
        cat "$tmp/$scenario.err" "$tmp/$scenario.out" >&2
        fail "model did not observe all expected $scenario results"
    fi
}
status false
ryoku-oni harness connect codex >/dev/null
status true
run_case connected 'Inspect fixture applications and perform the requested safe fixture operations.'
[[ -s $tmp/account.log && -s $tmp/launcher.log ]] || fail 'expected account and launcher stubs were not called'
account_before_ask=$(wc -l < "$tmp/account.log")
printf 'ask' > "$tmp/scenario"
if ! printf '%s\n' '{"text":"Find the fixture app through Oni."}' | timeout 90 ryoku-oni ask > "$tmp/ask.out" 2> "$tmp/ask.err"; then
    cat "$tmp/ask.err" "$tmp/ask.out" >&2
    [[ ! -f $tmp/fixture-errors.log ]] || cat "$tmp/fixture-errors.log" >&2
    fail 'Oni could not complete a request with the connected Codex harness'
fi
[[ -f $tmp/ask.ok ]] || fail 'Codex did not complete the Oni tool loop'
node -e 'const fs=require("fs");const x=JSON.parse(fs.readFileSync(process.argv[1],"utf8"));if(Object.keys(x).join()!=="text"||x.text!=="Fixture Oni answer: Oni Fixture App is available.")process.exit(1)' "$tmp/ask.out" || fail 'Oni did not return the Codex final answer'
[[ $(wc -l < "$tmp/account.log") = "$account_before_ask" ]] || fail 'local Oni context unexpectedly contacted classification'
account_before=$(wc -l < "$tmp/account.log")
launch_before=$(wc -l < "$tmp/launcher.log")
printf '{"oni":{"on":false}}\n' > "$XDG_CONFIG_HOME/ryoku/shell.json"
run_case disabled 'Inspect fixture applications.'
ryoku-oni harness disconnect codex >/dev/null
status false
printf '{"oni":{"on":true}}\n' > "$XDG_CONFIG_HOME/ryoku/shell.json"
run_case disconnected 'Say hello.'
[[ $(wc -l < "$tmp/account.log") = "$account_before" && $(wc -l < "$tmp/launcher.log") = "$launch_before" && ! -e $tmp/browser.log ]] || fail 'disabled or disconnected session invoked a boundary'
printf '%s\n' 'PASS: real Codex received Oni guidance, read its installed skill, and invoked the real CLI against isolated account and application stubs.'
printf '%s\n' 'PASS: disabled Oni supplied no guidance and rejected a CLI call; disconnected Codex supplied no guidance. No real account, user config, application or external network was used.'
