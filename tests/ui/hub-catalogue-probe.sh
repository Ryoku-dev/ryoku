#!/usr/bin/env bash
set -euo pipefail
here="$(cd "$(dirname "$0")" && pwd)"
repo="$here/../.."
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT
mkdir -p "$work/Ryoku" "$work/qml" "$work/bin" "$work/run" "$work/config/ryoku" "$work/state/ryoku/store"
chmod 700 "$work/run"
ln -s "$repo/ryoku/ui" "$work/Ryoku/Ui"
ln -s "$repo/docs/lithic/library/qml/Lithic" "$work/qml/Lithic"
ln -s "$repo/docs/lithic/library/go" "$work/go"
cp -a "$repo/ryoku/hub/quickshell" "$work/hub"
cp "$here/hub-catalogue-probe.qml" "$work/hub/probe.qml"
cat > "$work/preview.svg" <<'SVG'
<svg xmlns="http://www.w3.org/2000/svg" width="320" height="180" viewBox="0 0 320 180"><rect width="320" height="180" fill="#1a1a1a"/><circle cx="160" cy="90" r="48" fill="#e86a2b"/></svg>
SVG
cat > "$work/config/ryoku/shell.json" <<'JSON'
{"barStyle":"orpheus","subshell":"","dock":{"design":"ryoku"},"theme":{"design":"lithic"}}
JSON
cat > "$work/state/ryoku/store/shells.json" <<'JSON'
{"schema":1,"active":"orpheus","fallback":"orpheus","kinds":[{"id":"dock","title":"Dock","family":"surface","select":{"file":"shell","key":"dock.design"},"builtin":"ryoku","owns":"dock","hubPage":"dock","contract":1}],"items":[{"id":"paper","category":"subshells","name":"Paper","source":"store","prepared":false,"version":"1.0.0","provides":{"dock":[{"id":"paper-dock","name":"Paper Dock","entry":"/private/dock.qml"}]}}]}
JSON
cat > "$work/bin/ryostore" <<'PY'
#!/usr/bin/env python3
import json, os, pathlib, sys
root=pathlib.Path(os.environ['HUB_CATALOGUE_FIXTURE'])
args=sys.argv[1:]
with (root/'commands').open('a') as f: f.write(json.dumps(args)+'\n')
if args[0]=='install':
    assert args==['install','subshells','paper'], args
    (root/'updated').touch()
    sys.exit(0)
assert args[0]=='catalog', args
assert args[1]=='--category' and args[3:]==['--installed'], args
category=args[2]
items=[]
if category=='subshells':
    for item, part, paused in [('paper','paper-dock',False),('new-shell','new-dock',False),('paused','paused-dock',True)]:
        shots=[str(root/'preview.svg'),str(root/'preview.svg')]
        items.append(dict(id=item, category=category,name=item.title(),version='1.1.0',installed=True,
            installedVersion='1.1.0' if (root/'updated').exists() else '1.0.0',
            updateAvailable=item=='paper' and not (root/'updated').exists(),downloadPaused=paused,
            downloadPauseReason='Native review pending' if paused else '',provides={'dock':[part]},
            previews=[dict(kind='dock',id=part,name=part.title(),screenshots=shots)]))
print(json.dumps(dict(categories=[dict(id=category)],items=items)))
PY
chmod +x "$work/bin/ryostore"
for tool in ryoku-hub ryoku ryoku-shell; do
    printf '#!/usr/bin/env bash\nexit 0\n' > "$work/bin/$tool"
    chmod +x "$work/bin/$tool"
done
modules="${QML2_IMPORT_PATH:-$HOME/.local/lib/qt6/qml}"
PATH="$work/bin:$PATH" HUB_CATALOGUE_FIXTURE="$work" \
HOME="$work/home" XDG_CONFIG_HOME="$work/config" XDG_CACHE_HOME="$work/cache" \
XDG_STATE_HOME="$work/state" XDG_DATA_HOME="$work/data" XDG_RUNTIME_DIR="$work/run" \
DBUS_SESSION_BUS_ADDRESS="unix:path=$work/run/no-bus" DBUS_SYSTEM_BUS_ADDRESS="unix:path=$work/run/no-system-bus" \
QT_QPA_PLATFORM=offscreen QML_XHR_ALLOW_FILE_READ=1 \
QML2_IMPORT_PATH="$work/qml:$work:$modules" \
    timeout 25 qs -p "$work/hub/probe.qml" > "$work/log" 2>&1 || true
if ! grep -q HUB-CATALOGUE-PASS "$work/log" || grep -Eq ' ERROR|TypeError|ReferenceError|HUB-CATALOGUE-FAIL' "$work/log"; then
    sed -n '1,80p' "$work/log"
    exit 1
fi
printf 'hub-catalogue-probe: search, isolated component selection/update, gates, modal pass\n'
