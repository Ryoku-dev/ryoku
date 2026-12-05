#!/usr/bin/env bash
# Run with ONI_BIN pointing at the freshly built ryoku-oni executable.
set -euo pipefail
skip() { printf 'SKIP: %s\n' "$*"; exit 77; }
fail() { printf 'FAIL: %s\n' "$*" >&2; exit 1; }
root=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd)
oni=${ONI_BIN:-}
[[ $oni = /* && -x $oni && ! -d $oni ]] || skip 'set ONI_BIN to the absolute path of the built ryoku-oni executable'
omp=${OMP_PROOF_BIN:-$(command -v omp || true)}
[[ $omp = /* && -x $omp && ! -d $omp ]] || skip 'an installed omp executable is required'
for cmd in node unshare ip timeout mount; do command -v "$cmd" >/dev/null || skip "$cmd is required"; done

# The namespace is the network boundary, not omp's advisory offline mode.
if [[ ${ONI_OMP_PROOF_NETNS:-} != 1 ]]; then
    if ! unshare --user --map-root-user --net --mount sh -c 'ip link set lo up && mount --make-rprivate /' 2>/dev/null; then
        skip 'unprivileged user/network/mount namespaces and loopback setup are required'
    fi
    exec 9</proc/self/ns/net
    exec unshare --user --map-root-user --net --mount env -i PATH=/usr/bin:/bin ONI_OMP_PROOF_NETNS=1 ONI_BIN="$oni" OMP_PROOF_BIN="$omp" bash "$0"
fi
[[ -e /proc/self/fd/9 && $(readlink /proc/self/fd/9) != "$(readlink /proc/self/ns/net)" ]] || fail 'network namespace isolation not established'
ip link set lo up || fail 'cannot enable isolated loopback'
tmp=$(mktemp -d)
server_pid=
cleanup() {
    printf '{"oni":{"on":false}}\n' > "$tmp/home/.config/ryoku/shell.json" 2>/dev/null || true
    if [[ -n $server_pid ]]; then kill "$server_pid" 2>/dev/null || true; wait "$server_pid" 2>/dev/null || true; fi
    rm -rf -- "$tmp"
}
trap cleanup EXIT
mount --make-rprivate / || fail 'cannot isolate mounts'
printf 'MemTotal:       8192000 kB\nMemAvailable:   4096000 kB\n' > "$tmp/meminfo"
mount --bind "$tmp/meminfo" /proc/meminfo || skip 'cannot bind synthetic memory snapshot over /proc/meminfo'
mkdir -p "$tmp/home/.config/ryoku" "$tmp/home/.omp/agent" "$tmp/bin" "$tmp/runtime" "$tmp/data/applications" "$tmp/system-data" "$tmp/work"
chmod 700 "$tmp/runtime"
ln -s "$oni" "$tmp/bin/ryoku-oni"
ln -s "$omp" "$tmp/bin/omp"
cat > "$tmp/bin/ryoku-hub" <<'EOF'
#!/bin/sh
[ "$#" -eq 2 ] && [ "$1" = oni ] && [ "$2" = route ] || exit 2
node -e 'let s="";process.stdin.on("data",x=>s+=x);process.stdin.on("end",()=>{const x=JSON.parse(s);if(Object.keys(x).join()!=="text" || x.text!=="Inspect fixture applications")process.exit(2);require("fs").appendFileSync(process.env.PROOF_DIR+"/account.log",s+"\n");console.log(JSON.stringify({area:"applications",intent:"query"}));})'
EOF
cat > "$tmp/bin/gio" <<'EOF'
#!/bin/sh
printf '%s\n' "$*" >> "$PROOF_DIR/launcher.log"
[ "$#" -eq 2 ] && [ "$1" = launch ] && [ "$2" = "$XDG_DATA_HOME/applications/oni-fixture.desktop" ]
EOF
cat > "$tmp/bin/xdg-open" <<'EOF'
#!/bin/sh
printf '%s\n' "$*" >> "$PROOF_DIR/browser.log"
[ "$#" -eq 1 ] && [ "$1" = https://example.invalid/oni-proof ]
EOF
chmod 700 "$tmp/bin/ryoku-hub" "$tmp/bin/gio" "$tmp/bin/xdg-open"
cat > "$tmp/data/applications/oni-fixture.desktop" <<'EOF'
[Desktop Entry]
Type=Application
Name=Oni Fixture App
Exec=/nonexistent/oni-fixture
EOF
export HOME="$tmp/home" XDG_CONFIG_HOME="$tmp/home/.config" XDG_DATA_HOME="$tmp/data" XDG_DATA_DIRS="$tmp/system-data" XDG_RUNTIME_DIR="$tmp/runtime" XDG_CACHE_HOME="$tmp/home/.cache" PROOF_DIR="$tmp" PATH="$tmp/bin:/usr/bin:/bin" PI_CODING_AGENT_DIR="$tmp/home/.omp/agent" ONI_TEST_KEY=fixture-only
unset DISPLAY WAYLAND_DISPLAY DBUS_SESSION_BUS_ADDRESS
printf '{"oni":{"on":true,"fullAccess":true,"harness":"omp"}}\n' > "$XDG_CONFIG_HOME/ryoku/shell.json"
cd "$tmp/work"
node "$root/tests/fixtures/oni-omp-model-server.mjs" "$tmp" >"$tmp/server.out" 2>"$tmp/server.err" &
server_pid=$!
for _ in {1..100}; do [[ -s $tmp/port ]] && break; kill -0 "$server_pid" 2>/dev/null || fail 'model fixture exited'; sleep .05; done
[[ -s $tmp/port ]] || fail 'model fixture did not become ready'
port=$(<"$tmp/port")
cat > "$PI_CODING_AGENT_DIR/models.yml" <<EOF
providers:
  oni-proof:
    baseUrl: http://127.0.0.1:$port/v1
    apiKey: ONI_TEST_KEY
    api: openai-completions
    models:
      - id: fixture
        name: Fixture
        reasoning: false
        input: [text]
        contextWindow: 32768
        maxTokens: 2048
        cost: {input: 0, output: 0, cacheRead: 0, cacheWrite: 0}
EOF
# These choices apply only to the fresh fixture profile, not the user's OMP.
omp config set modelRoles '{"default":"oni-proof/fixture"}' >/dev/null
omp config set tools.approvalMode yolo >/dev/null
status() {
    ryoku-oni harness list | node -e 'let s="";process.stdin.on("data",x=>s+=x);process.stdin.on("end",()=>{let h=JSON.parse(s).harnesses.find(x=>x.id==="omp");if(!h||!h.installed||!h.supported||h.connected!==(process.argv[1]==="true"))process.exit(1)})' "$1" || fail "unexpected omp harness state (connected=$1)"
}
run_case() {
    local scenario=$1 prompt=$2
    printf '%s' "$scenario" > "$tmp/scenario"
    if ! timeout 60 omp --no-session --mode json --model oni-proof/fixture --offline --no-lsp --no-pty --no-title --no-context-files --auto-approve --tools bash -p "$prompt" > "$tmp/$scenario.out" 2> "$tmp/$scenario.err"; then
        cat "$tmp/$scenario.err" "$tmp/$scenario.out" >&2
        [[ ! -f $tmp/fixture-errors.log ]] || cat "$tmp/fixture-errors.log" >&2
        fail "omp $scenario failed"
    fi
    if [[ ! -f $tmp/$scenario.ok ]]; then
        [[ ! -f $tmp/fixture-errors.log ]] || cat "$tmp/fixture-errors.log" >&2
        cat "$tmp/$scenario.err" "$tmp/$scenario.out" >&2
        fail "model did not observe all expected $scenario results"
    fi
}
status false
ryoku-oni harness connect omp >/dev/null
status true
run_case connected 'Inspect fixture applications and perform the requested safe fixture operations.'
[[ -s $tmp/broker.log ]] || fail 'the first Oni request did not start through the desktop broker'
[[ -s $tmp/account.log && -s $tmp/launcher.log && -s $tmp/browser.log ]] || fail 'expected classification and launcher stubs were not called'
account_before_ask=$(wc -l < "$tmp/account.log")
printf 'ask' > "$tmp/scenario"
if ! printf '%s\n' '{"text":"Find the fixture app through Oni."}' | timeout 90 ryoku-oni ask > "$tmp/ask.out" 2> "$tmp/ask.err"; then
    cat "$tmp/ask.err" "$tmp/ask.out" >&2
    [[ ! -f $tmp/fixture-errors.log ]] || cat "$tmp/fixture-errors.log" >&2
    fail 'Oni could not complete a request with the connected OMP harness'
fi
[[ -f $tmp/ask.ok ]] || fail 'OMP did not complete the Oni tool loop'
node -e 'const fs=require("fs");const x=JSON.parse(fs.readFileSync(process.argv[1],"utf8"));if(Object.keys(x).join()!=="text"||x.text!=="Fixture Oni answer: Oni Fixture App is available.")process.exit(1)' "$tmp/ask.out" || fail 'Oni did not return the OMP final answer'
[[ $(wc -l < "$tmp/account.log") = "$account_before_ask" ]] || fail 'local Oni context unexpectedly contacted classification'
account_before=$(wc -l < "$tmp/account.log")
launch_before=$(wc -l < "$tmp/launcher.log")
browser_before=$(wc -l < "$tmp/browser.log")
printf '{"oni":{"on":false}}\n' > "$XDG_CONFIG_HOME/ryoku/shell.json"
run_case disabled 'Inspect fixture applications.'
ryoku-oni harness disconnect omp >/dev/null
status false
printf '{"oni":{"on":true}}\n' > "$XDG_CONFIG_HOME/ryoku/shell.json"
run_case disconnected 'Say hello.'
[[ $(wc -l < "$tmp/account.log") = "$account_before" && $(wc -l < "$tmp/launcher.log") = "$launch_before" && $(wc -l < "$tmp/browser.log") = "$browser_before" ]] || fail 'disabled or disconnected session invoked a boundary'
[[ ! -s $tmp/fixture-errors.log ]] || { cat "$tmp/fixture-errors.log" >&2; fail 'model fixture rejected a request'; }
printf '%s\n' 'PASS: real omp received the connected hook and skill, executed Oni CLI context and tools, and returned their results to the local model fixture.'
printf '%s\n' 'PASS: with Oni disabled, a connected omp session received no Oni hook guidance and its CLI context call was rejected; a disconnected session received no integration. Classification and launchers were stubbed; external networking was isolated.'
