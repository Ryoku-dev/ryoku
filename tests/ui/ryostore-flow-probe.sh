#!/usr/bin/env bash
set -euo pipefail

# Exercise the installed Gio window in a private nested compositor, never the
# user's desktop or backend. Pass RYOSTORE_APP_BIN to use an already built binary.
here="$(cd "$(dirname "$0")" && pwd)"
repo="$(cd "$here/../.." && pwd)"
mode="${1:-flow}"
case "$mode" in flow|components|shell) ;; *) echo "unknown probe: $mode" >&2; exit 2;; esac
for tool in weston niri grim wlrctl wtype bwrap tesseract python3; do
    command -v "$tool" >/dev/null || { echo "missing probe dependency: $tool" >&2; exit 1; }
done
work="$(mktemp -d)"
weston_pid='' niri_pid='' market_pid=''
cleanup() {
    local status=$?
    for pid in "$market_pid" "$niri_pid" "$weston_pid"; do
        if [[ -n "$pid" ]]; then kill "$pid" 2>/dev/null || :; wait "$pid" 2>/dev/null || :; fi
    done
    if (( status )); then
        echo "probe artifacts: $work" >&2
    else
        rm -rf "$work"
    fi
}
printf '%s' 'R0lGODlhBAACAPAAALI6SAAAACH5BAAAAAAALAAAAAAEAAIAAAIDhG8FADs=' | base64 -d >"$work/preview.gif"
trap cleanup EXIT
mkdir -p "$work"/{run,home,config,cache,state,data,bin}
chmod 700 "$work/run"
if [[ -n "${RYOSTORE_APP_BIN:-}" ]]; then
    market="$RYOSTORE_APP_BIN"
else
    (cd "${RYOSTORE_SOURCE:-$repo/.ryostore-source}" && go build -mod=vendor -o "$work/ryostore-app" ./cmd/ryostore-app)
    market="$work/ryostore-app"
fi
cat >"$work/bin/ryostore" <<'PY'
#!/usr/bin/env python3
import json, os, pathlib, sys
root = pathlib.Path(os.environ['PROBE_WORK'])
args = sys.argv[1:]
with (root/'commands').open('a') as f: f.write(json.dumps(args)+'\n')
if args and args[0] == 'catalog':
    installed = (root/'installed').exists()
    print(json.dumps({'offline':False,
      'categories':[{'id':'subshells','name':'Subshells','count':2},
                    {'id':'docks','name':'Docks','count':1}],
      'items':[{'id':'clock','category':'subshells','name':'Clockwork',
                'summary':'An installed subshell','installed':True,'updateAvailable':True,
                'screenshots':[str(root/'preview.gif'),str(root/'preview.gif')]},
               {'id':'broken','category':'subshells','name':'Broken',
                'summary':'Retry fixture subshell','installed':installed},
               {'id':'foreign','category':'docks','name':'Foreign'}]}))
elif args == ['install','subshells','broken']:
    if not (root/'failed').exists():
        (root/'failed').touch()
        print('fixture install failed', file=sys.stderr)
        sys.exit(9)
    (root/'installed').touch()
elif args == ['install','subshells','clock']:
    (root/'updated').touch()
else:
    print('unexpected backend command: '+repr(args), file=sys.stderr)
    sys.exit(2)
PY
chmod +x "$work/bin/ryostore"
export PROBE_WORK="$work" PATH="$work/bin:$PATH"
export HOME="$work/home" XDG_CONFIG_HOME="$work/config" XDG_CACHE_HOME="$work/cache"
export XDG_STATE_HOME="$work/state" XDG_DATA_HOME="$work/data" XDG_RUNTIME_DIR="$work/run"
export DBUS_SESSION_BUS_ADDRESS="unix:path=$work/run/no-bus" DBUS_SYSTEM_BUS_ADDRESS="unix:path=$work/run/no-system-bus"
export HTTP_PROXY=http://127.0.0.1:9 HTTPS_PROXY=http://127.0.0.1:9 ALL_PROXY=http://127.0.0.1:9 NO_PROXY=
unset WAYLAND_DISPLAY DISPLAY NIRI_SOCKET
weston --backend=headless --renderer=gl --width=1280 --height=820 --socket=weston-test --idle-time=0 --no-config --log="$work/weston.log" &
weston_pid=$!
for _ in {1..100}; do [[ -S "$work/run/weston-test" ]] && break; sleep .1; done
[[ -S "$work/run/weston-test" ]] || { cat "$work/weston.log" >&2; exit 1; }
cat >"$work/niri.kdl" <<'KDL'
output "winit" { scale 1.0; }
gestures { hot-corners { off; }; }
hotkey-overlay { skip-at-startup; }
KDL
WAYLAND_DISPLAY=weston-test niri --config "$work/niri.kdl" >"$work/niri.log" 2>&1 &
niri_pid=$!
display=
for _ in {1..100}; do
    for socket in "$work"/run/wayland-*; do
        if [[ -S "$socket" ]]; then display="${socket##*/}"; break; fi
    done
    [[ -n "$display" ]] && break
    sleep .1
done
[[ -n "$display" ]] || { cat "$work/niri.log" >&2; exit 1; }
export WAYLAND_DISPLAY="$display"
section=subshells
[[ "$mode" != shell ]] || section=library
"$market" --open "$section" >"$work/market.log" 2>&1 &
market_pid=$!

# OCR is used only against pixels from the real window, including for pointer
# placement. A missing label fails with logs rather than fabricating success.
locate() {
    grim "$work/screen.png" || return 1
    if [[ "$1" != Install && "$1" != Update && "$1" != Confirm ]] && tesseract "$work/screen.png" stdout --psm 11 tsv 2>/dev/null | python3 -c '
import csv, sys
word=sys.argv[1].casefold()
for row in csv.DictReader(sys.stdin, delimiter="\t"):
    if row["text"].strip().casefold().strip(":.,?()") == word:
        print(int(row["left"])+int(row["width"])//2, int(row["top"])+int(row["height"])//2)
        break
else: sys.exit(1)
' "$1"; then return; fi
    case "$1" in Install|Update|Confirm) ;; *) return 1 ;; esac
    python3 - "$work/screen.png" "$1" <<'PY'
from PIL import Image, ImageOps
import io, re, subprocess, sys
image = Image.open(sys.argv[1]).convert("RGB")
pixels = image.load()
seen = []
for y in range(image.height):
    x = 0
    while x < image.width:
        start = x
        while x < image.width:
            r, g, b = pixels[x, y]
            if not (r > 140 and 45 < g < 150 and b < 110 and r > g * 1.25):
                break
            x += 1
        if x - start >= 30 and not any(abs(y - py) < 40 and start < right and x > left for left, right, py in seen):
            seen.append((start, x, y))
            crop = image.crop((max(0, start - 3), max(0, y - 2), min(x + 3, image.width), min(y + 40, image.height)))
            crop = ImageOps.grayscale(crop).resize((crop.width * 3, crop.height * 3))
            crop = crop.point(lambda value: 255 if value > 89 else 0)
            data = io.BytesIO()
            crop.save(data, format="PNG")
            result = subprocess.run(["tesseract", "stdin", "stdout", "--psm", "7"], input=data.getvalue(), capture_output=True)
            words = re.findall(r"[^\W_]+", result.stdout.decode(errors="replace").casefold())
            if sys.argv[2].casefold() in words:
                print((start + x) // 2, min(y + 18, image.height - 1))
                sys.exit(0)
        x += 1
sys.exit(1)
PY
}
wait_label() {
    local word="$1"
    for _ in {1..80}; do
        if locate "$word" >"$work/point"; then return; fi
        kill -0 "$market_pid" 2>/dev/null || break
        sleep .15
    done
    echo "market did not display: $word" >&2
    cat "$work/market.log" "$work/niri.log" >&2
    return 1
}
wait_text() {
    local pattern="$1"
    for _ in {1..80}; do
        grim "$work/screen.png"
        if tesseract "$work/screen.png" stdout --psm 11 2>/dev/null | grep -Ei "$pattern" >/dev/null; then return; fi
        # Small antialiased gallery captions are often missed at native size.
        # Enlarge the actual capture before a second OCR pass; the same full
        # phrase must still be visible for the assertion to pass.
        python3 - "$work/screen.png" "$work/screen-large.png" <<'PY'
from PIL import Image, ImageOps
import sys
image = ImageOps.grayscale(Image.open(sys.argv[1]))
image.resize((image.width * 3, image.height * 3), Image.Resampling.LANCZOS).save(sys.argv[2])
PY
        if tesseract "$work/screen-large.png" stdout --psm 11 2>/dev/null | grep -Ei "$pattern" >/dev/null; then return; fi
        kill -0 "$market_pid" 2>/dev/null || break
        sleep .15
    done
    echo "market did not display text: $pattern" >&2
    cat "$work/market.log" "$work/niri.log" >&2
    return 1
}
click_label() {
    wait_label "$1"
    read -r x y <"$work/point"
    wlrctl pointer move -10000 -10000
    wlrctl pointer move "$x" "$y"
    # Niri resolves pointer focus on its next frame; clicking before that
    # frame can send the press to the previously focused surface instead.
    sleep .6
    wlrctl pointer click
}
wait_label Clockwork
if locate Foreign >/dev/null; then echo 'non-subshell item appeared in RyoStore' >&2; exit 1; fi
case "$mode" in
shell)
    # A second invocation sends a section to the existing window.
    "$market" --open subshells
    wait_label Broken
    "$market" --open library
    wait_label Clockwork
    for _ in {1..40}; do if ! locate Broken >/dev/null; then break; fi; sleep .15; done
    if locate Broken >/dev/null; then echo 'library still shows uninstalled item' >&2; exit 1; fi
    ;;
flow)
    # The narrow rail shows a search icon rather than the field. Ctrl+F opens
    # the sidebar and focuses the catalogue search, including in compact mode.
    bwrap --ro-bind / / --dev /dev --proc /proc --tmpfs /tmp \
        --bind "$work/run" /tmp/probe-runtime --setenv XDG_RUNTIME_DIR /tmp/probe-runtime \
        -- wtype -M ctrl -k f -m ctrl
    # The filtering assertions below verify that the shortcut focused it.
    sleep .5
    # wtype hard-codes /tmp for its keymap and silently sends a truncated
    # keymap when that filesystem hits its user quota. Give it private scratch.
    bwrap --ro-bind / / --dev /dev --proc /proc --tmpfs /tmp \
        --bind "$work/run" /tmp/probe-runtime --setenv XDG_RUNTIME_DIR /tmp/probe-runtime \
        -- wtype -s 50 Broken
    for _ in {1..80}; do if ! locate Clockwork >/dev/null; then break; fi; sleep .15; done
    if locate Clockwork >/dev/null; then echo 'search did not filter catalogue' >&2; exit 1; fi
    click_label Retry
    click_label Install
    click_label Confirm
    wait_text 'fixture install failed'
    click_label Install
    click_label Confirm
    wait_label Installed
    [[ -f "$work/installed" ]] || { echo 'retry did not reach backend' >&2; exit 1; }
    ;;
components)
    click_label Clockwork
    wait_label Update
    click_label Update
    click_label Confirm
    for _ in {1..80}; do [[ -f "$work/updated" ]] && break; sleep .1; done
    [[ -f "$work/updated" ]] || { echo 'update did not reach backend' >&2; exit 1; }
    # The preview gallery is below the action controls.
    wlrctl pointer scroll 500 0
    # Let inertial scrolling finish before locating the control; otherwise
    # the target can move beneath the pointer between OCR and the click.
    sleep 2
    wait_text 'Image[[:space:]]*1[[:space:]]*[o0]f[[:space:]]*2'
    click_label Next
    wait_text 'Image[[:space:]]*2[[:space:]]*[o0]f[[:space:]]*2'
    click_label Full-size
    wait_text 'Image viewer'
    bwrap --ro-bind / / --dev /dev --proc /proc --tmpfs /tmp \
        --bind "$work/run" /tmp/probe-runtime --setenv XDG_RUNTIME_DIR /tmp/probe-runtime \
        -- wtype -k Escape
    wait_text 'Image[[:space:]]*2[[:space:]]*[o0]f[[:space:]]*2'
    ;;
esac
printf 'ryostore-%s-probe: real Gio window and isolated backend passed\n' "$mode"
