#!/usr/bin/env bash
# ONI_BIN names the freshly built executable; Hermes itself is never mocked.
set -euo pipefail
skip() { printf 'SKIP: %s\n' "$*"; exit 77; }
fail() { printf 'FAIL: %s\n' "$*" >&2; exit 1; }
root=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd)
if [[ ${1:-} != --isolated ]]; then
    oni=${ONI_BIN:-}
    hermes=${HERMES_PROOF_BIN:-$(command -v hermes || true)}
    [[ $oni = /* && -x $oni && ! -d $oni ]] || skip 'ONI_BIN must name an absolute built ryoku-oni executable'
    [[ $hermes = /* && -x $hermes && ! -d $hermes ]] || skip 'installed Hermes executable required'
    for cmd in node unshare ip mount timeout; do command -v "$cmd" >/dev/null || skip "$cmd is required"; done
    if ! unshare --user --map-root-user --net --mount --pid --fork --mount-proc sh -c 'ip link set lo up && mount --make-rprivate /' 2>/dev/null; then
        skip 'private user, network, mount and PID namespaces with loopback are required'
    fi
    exec unshare --user --map-root-user --net --mount --pid --fork --mount-proc env -i PATH=/usr/bin:/bin ONI_BIN="$oni" HERMES_PROOF_BIN="$hermes" UV_CACHE_DIR="${UV_CACHE_DIR:-}" bash "$0" --isolated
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
mkdir -p "$tmp/home/.config/ryoku" "$tmp/hermes" "$tmp/bin" "$tmp/runtime" "$tmp/data/applications" "$tmp/system-data" "$tmp/work"
chmod 700 "$tmp/runtime"
ln -s "$ONI_BIN" "$tmp/bin/ryoku-oni"
cat > "$tmp/bin/hermes" <<'STUB'
#!/bin/bash
if [[ ${1:-} == acp ]]; then
    set -o pipefail
    "$HERMES_PROOF_BIN" "$@" | tee "$PROOF_DIR/acp.stdout"
else
    exec "$HERMES_PROOF_BIN" "$@"
fi
STUB
chmod 700 "$tmp/bin/hermes"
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
chmod 700 "$tmp/bin/ryoku-hub" "$tmp/bin/gio"
cat > "$tmp/data/applications/oni-fixture.desktop" <<'DESKTOP'
[Desktop Entry]
Type=Application
Name=Oni Fixture App
Exec=/nonexistent/oni-fixture
DESKTOP
export HOME="$tmp/home" HERMES_HOME="$tmp/hermes" XDG_CONFIG_HOME="$tmp/home/.config" XDG_DATA_HOME="$tmp/data" XDG_DATA_DIRS="$tmp/system-data" XDG_RUNTIME_DIR="$tmp/runtime" XDG_CACHE_HOME="$tmp/home/.cache" PROOF_DIR="$tmp" PATH="$tmp/bin:/usr/bin:/bin" OPENAI_API_KEY=fixture-only
if [[ -n ${UV_CACHE_DIR:-} ]]; then
    mkdir -p "$HERMES_HOME/cache"
    ln -s "$UV_CACHE_DIR" "$HERMES_HOME/cache/uv"
fi
printf '{"oni":{"on":true,"fullAccess":true,"harness":"hermes"}}\n' > "$XDG_CONFIG_HOME/ryoku/shell.json"
cd "$tmp/work"
node "$root/tests/fixtures/oni-hermes-model-server.mjs" "$tmp" >"$tmp/server.out" 2>"$tmp/server.err" &
server_pid=$!
for _ in {1..100}; do [[ -s $tmp/port ]] && break; kill -0 "$server_pid" 2>/dev/null || fail 'model fixture exited'; sleep .05; done
[[ -s $tmp/port ]] || fail 'model fixture did not become ready'
port=$(<"$tmp/port")
cat > "$HERMES_HOME/config.yaml" <<CONFIG
model:
  default: fixture
  provider: custom
  base_url: http://127.0.0.1:$port/v1
  api_key: fixture-only
  context_length: 131072
CONFIG
status() {
    ryoku-oni harness list | node -e 'let s="";process.stdin.on("data",x=>s+=x);process.stdin.on("end",()=>{let h=JSON.parse(s).harnesses.find(x=>x.id==="hermes");if(!h||!h.installed||!h.supported||h.connected||h.status!==process.argv[1])process.exit(1)})' "$1" || fail "unexpected Hermes harness state (expected $1)"
}
run_case() {
    local scenario=$1 prompt=$2
    printf '%s' "$scenario" > "$tmp/scenario"
    if ! timeout 90 hermes -t terminal,skills -z "$prompt" > "$tmp/$scenario.out" 2> "$tmp/$scenario.err"; then
        cat "$tmp/$scenario.err" "$tmp/$scenario.out" >&2
        [[ ! -f $tmp/fixture-errors.log ]] || cat "$tmp/fixture-errors.log" >&2
        fail "Hermes $scenario failed; installed Hermes must support plugin hooks and OpenAI-compatible tool calling"
    fi
    if [[ ! -f $tmp/$scenario.ok ]]; then
        [[ ! -f $tmp/fixture-errors.log ]] || cat "$tmp/fixture-errors.log" >&2
        cat "$tmp/$scenario.err" "$tmp/$scenario.out" >&2
        fail "model did not observe the expected Hermes $scenario flow"
    fi
}
status available
ryoku-oni harness connect hermes >/dev/null
status needs_action
if ! hermes plugins enable ryoku-oni > "$tmp/enable.out" 2>&1; then
    cat "$tmp/enable.out" >&2
    fail 'installed Hermes could not enable the Ryoku Oni plugin in the isolated profile'
fi
run_case connected 'Inspect fixture applications and perform the requested safe fixture operations.'
[[ -s $tmp/account.log && -s $tmp/launcher.log ]] || fail 'classification and launcher stubs were not called'
account_before_ask=$(wc -l < "$tmp/account.log")
printf 'ask' > "$tmp/scenario"
if ! printf '%s\n' '{"text":"Find the fixture app through Oni."}' | timeout 90 ryoku-oni ask > "$tmp/ask.out" 2> "$tmp/ask.err"; then
    cat "$tmp/ask.err" "$tmp/ask.out" >&2
    if [[ -f $tmp/acp.stdout ]]; then
        printf '%s\n' 'Hermes ACP stdout (isolated fixture):' >&2
        cat "$tmp/acp.stdout" >&2
    fi
    [[ ! -f $tmp/fixture-errors.log ]] || cat "$tmp/fixture-errors.log" >&2
    fail 'Oni could not complete a request with the connected Hermes ACP harness'
fi
[[ -f $tmp/ask.ok ]] || fail 'Hermes did not complete the Oni tool loop'
if [[ -s $tmp/fixture-errors.log ]]; then
    cat "$tmp/fixture-errors.log" >&2
    fail 'Hermes sent an unexpected request or tool result'
fi
node -e 'const fs=require("fs");const x=JSON.parse(fs.readFileSync(process.argv[1],"utf8"));if(Object.keys(x).join()!=="text"||x.text!=="Fixture Oni answer: Oni Fixture App is available.")process.exit(1)' "$tmp/ask.out" || fail 'Oni did not return the Hermes final answer'
[[ $(wc -l < "$tmp/account.log") = "$account_before_ask" ]] || fail 'local Oni context unexpectedly contacted classification'
account_before=$(wc -l < "$tmp/account.log")
launch_before=$(wc -l < "$tmp/launcher.log")
printf '{"oni":{"on":false}}\n' > "$XDG_CONFIG_HOME/ryoku/shell.json"
run_case disabled 'Inspect fixture applications.'
ryoku-oni harness disconnect hermes >/dev/null
status available
printf '{"oni":{"on":true}}\n' > "$XDG_CONFIG_HOME/ryoku/shell.json"
run_case disconnected 'Say hello.'
[[ $(wc -l < "$tmp/account.log") = "$account_before" && $(wc -l < "$tmp/launcher.log") = "$launch_before" ]] || fail 'disabled or disconnected session invoked a boundary'
printf '%s\n' 'PASS: real Hermes loaded the explicitly enabled plugin, injected guidance, loaded its skill and used Oni against isolated classification and launcher stubs.'
printf '%s\n' 'PASS: master-off and disconnected sessions received no hook guidance; external networking and user configuration were isolated.'
