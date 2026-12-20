#!/usr/bin/env bash
# Real project, save, validation and QML. Never contact a model.
set -euo pipefail
here="$(cd "$(dirname "$0")" && pwd)"
repo="$here/../.."
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT
mkdir -p "$work"/{bin,qml,home,run,cache,data,state,config/ryoku,Ryoku}
chmod 700 "$work/run"
ln -s "$repo/ryoku/ui" "$work/Ryoku/Ui"
ln -s "$repo/docs/lithic/library/qml/Lithic" "$work/qml/Lithic"
ln -s "$repo/docs/lithic/library/go" "$work/go"
cp -a "$repo/ryoku/hub/quickshell" "$work/hub"
cp "$here/studio-assistant-probe.qml" "$work/hub/Probe.qml"
(cd "$repo/ryoku/hub/backend" && go build -o "$work/bin/ryoku-hub" .)

cat >"$work/bin/ryoku-ryoni-engine" <<'PY'
#!/usr/bin/env python3
import json, sys, time
request = json.load(sys.stdin)
if sys.argv[1:] == ["rpc"]:
    replies = {
        "harnesses":{"defaultHarness":"pi", "harnesses":[{"id":"pi","installed":True,"enabled":True,
            "models":[{"provider":"test","id":"fake","default":True}]},{"id":"omp","installed":True,"enabled":True}]},
        "providers":{"providers":[{"id":"connected","connected":True,"modelCount":1}]},
        "omp-model-picker":{"ompModelPicker":{"rows":[{"provider":"connected","id":"ok"},{"provider":"offline","id":"skip"}]}}
    }
    print(json.dumps(replies[request["op"]]))
    sys.exit()
assert sys.argv[1:] == ["oni-helper"]
assert request["harness"] == "pi" and request["provider"] == "test" and request["model"] == "fake"
messages = request["messages"]
assert messages[0]["role"] == "system" and "parentPart" in messages[0]["content"]
assert "Never send this" not in str(messages)
prompt = messages[-1]["content"]
if prompt == "cancel":
    print(json.dumps({"delta":"Waiting"}), flush=True)
    time.sleep(20)
if prompt == "error":
    assert any(row["role"] == "assistant" for row in messages)
    print(json.dumps({"error":"Mock provider failure"}))
    sys.exit(1)
edits = [{"op":"set","fields":{"card.scene.preset":"pond","card.scene.night":True}},
         {"op":"add","kind":"text","fields":{"text":"Halo","motion":[{"preset":"float","amount":0.5,"speed":1}]}}]
print(json.dumps({"delta":"Night"}))
print(json.dumps({"delta":" sky.\n```studio\n"+json.dumps(edits)+"\n```"}))
print(json.dumps({"done":True}))
PY
chmod +x "$work/bin/ryoku-ryoni-engine"
export PATH="$work/bin:$PATH" QML2_IMPORT_PATH="$work/qml:$work:$HOME/.local/lib/qt6/qml"
export HOME="$work/home" XDG_RUNTIME_DIR="$work/run" XDG_CONFIG_HOME="$work/config"
export XDG_STATE_HOME="$work/state" XDG_DATA_HOME="$work/data" XDG_CACHE_HOME="$work/cache"
[[ "$(command -v ryoku-ryoni-engine)" == "$work/bin/ryoku-ryoni-engine" ]]
PROJECT_ID=$(ryoku-hub studio create --name 'Never send this' | jq -er .id)
export PROJECT_ID
if ! env -u WAYLAND_DISPLAY -u DISPLAY -u NIRI_SOCKET -u HYPRLAND_INSTANCE_SIGNATURE \
    QT_QPA_PLATFORM=offscreen QT_QUICK_BACKEND=software QML_XHR_ALLOW_FILE_READ=1 \
    timeout -k 2 18 dbus-run-session -- qs -p "$work/hub/Probe.qml" --no-color >"$work/log" 2>&1 ||
    grep -Eq 'TypeError|ReferenceError|Binding loop|ASSISTANT-FAIL' "$work/log" ||
    ! grep -q ASSISTANT-PASS "$work/log"; then
    tail -60 "$work/log"
    exit 1
fi
grep ASSISTANT-PASS "$work/log"
