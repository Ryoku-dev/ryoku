#!/usr/bin/env bash
# ok and bad always succeed, so `cond && ok || bad` reads as if/else here
# shellcheck disable=SC2015
# Nested Umbriel computer-use check. Opt-in: RYOKU_NESTED_SMOKE=1. Builds
# ryoku and ryoku-wm-umbriel from this checkout, renders the shipped config
# into a private XDG tree, starts Umbriel on a private runtime dir, session bus
# and AT-SPI bus, and drives zenity dialogs through `ryoku agent`: state,
# screenshot, click, type, keys, AT-SPI snapshot, window focus, fullscreen,
# floating, the quiet move, MCP, the libei server and the Super+Ctrl+Escape
# stop bind, the look tool and Esc twice, and checks that a terminal, a custom
# bind, Super+Alt+E and an
# autostart entry the compositor spawns can find the libei server. Never
# touches the live session or its user manager.
# HOST=headless (default) runs Umbriel's headless backend; HOST=weston nests
# Umbriel's wayland backend inside a headless weston. KEEP=1 keeps the sandbox.
set -uo pipefail

[[ "${RYOKU_NESTED_SMOKE:-0}" == 1 ]] || { echo "agent-computer-use: set RYOKU_NESTED_SMOKE=1 to run; skipped"; exit 0; }
for c in umbriel jq zenity grim wtype dbus-daemon python3 go; do
	command -v "$c" >/dev/null || { echo "agent-computer-use: $c absent; skipped"; exit 0; }
done
repo="$(git -C "$(dirname "$0")" rev-parse --show-toplevel)"
host="${HOST:-headless}"
# short: unix socket paths stop at 108 characters
S="$(mktemp -d "${SANDBOX_TMP:-/tmp}/ucu.XXXX")"
mkdir -p "$S"/{bin,rt,cfg/ryoku,home,state,go,noinput}
chmod 700 "$S/rt"
pids=()
# every process started in the box carries its runtime dir, including what
# Umbriel and the agent spawn (notify-send --wait outlives them otherwise)
box_pids() {
	local e
	for e in /proc/[0-9]*/environ; do
		grep -qzx "XDG_RUNTIME_DIR=$S/rt" "$e" 2>/dev/null && { e=${e#/proc/}; echo "${e%/environ}"; }
	done
}
cleanup() {
	[[ -n "${PAUSE:-}" ]] && { echo "agent-computer-use: paused; . $S/env; . $S/wl"; sleep "$PAUSE"; }
	for p in "${pids[@]}"; do kill "$p" 2>/dev/null; done
	sleep 0.3
	for p in $(box_pids); do [[ $p != "$$" ]] && kill "$p" 2>/dev/null; done
	sleep 0.3
	# activated services can mount FUSE dirs (gvfs, document portal) in the runtime dir
	awk -v d="$S/" 'index($2, d) == 1 { print $2 }' /proc/mounts | xargs -r -n1 fusermount3 -uz 2>/dev/null
	[[ "${KEEP:-0}" == 1 ]] && echo "agent-computer-use: sandbox kept at $S" || rm -rf "$S"
}
trap cleanup EXIT

fails=0
ok() { printf 'ok   %s\n' "$1"; }
bad() { printf 'FAIL %s: %s\n' "$1" "${2:-}"; fails=$((fails + 1)); }

export GOTMPDIR="$S/go" GOFLAGS=-mod=vendor
# the agent pauses while the owner types; this box has no owner
(cd "$repo/ryoku/cli" && go build -ldflags "-X ryoku-cli/internal/agentdesktop.ownerInputDir=$S/noinput" -o "$S/bin/ryoku" .) ||
	{ echo "build ryoku failed"; exit 1; }
(cd "$repo/ryoku/wm/umbriel" && go build -o "$S/bin/ryoku-wm-umbriel" .) || { echo "build provider failed"; exit 1; }

# a clean environment: no live compositor handle, bus or display leaks in
envfile="$S/env"
cat >"$envfile" <<EOF
export PATH=$S/bin:/usr/local/bin:/usr/bin
export HOME=$S/home XDG_RUNTIME_DIR=$S/rt XDG_CONFIG_HOME=$S/cfg XDG_STATE_HOME=$S/state
export XDG_CACHE_HOME=$S/home/.cache XDG_DATA_HOME=$S/home/.local/share LANG=C.UTF-8 USER=${USER:-nobody}
export DBUS_SESSION_BUS_ADDRESS=unix:path=$S/rt/bus GDK_BACKEND=wayland QT_QPA_PLATFORM=wayland
export GTK_USE_PORTAL=0 GIO_USE_VFS=local LIBEI_SOCKET=ryoku-eis-0
EOF
in_box() { env -i bash -c ". '$envfile'; [[ -f '$S/wl' ]] && . '$S/wl'; $1"; }
bg() { in_box "setsid $1 >>'$S/$2.log' 2>&1 & echo \$!"; }

pids+=("$(in_box "dbus-daemon --session --address=\$DBUS_SESSION_BUS_ADDRESS --nofork --nopidfile >>'$S/dbus.log' 2>&1 & echo \$!")")
for _ in $(seq 50); do [[ -S $S/rt/bus ]] && break; sleep 0.1; done

cp -a "$repo/ryoku/umbriel/." "$S/cfg/umbriel/"
# the login helpers (keyring, power, lighting) are not for a test box
printf '[general]\nautostart = []\n' >"$S/cfg/umbriel/autostart.toml"
# a custom bind and an autostart entry, quoted the way users write them; the
# entry runs before any libei socket exists, as at a real login
jq -n --arg b "env >\"\$XDG_RUNTIME_DIR/../bind.env\" && echo \"it's ok\" >>'$S/bind.env'" \
	--arg a "env >'$S/autostart.env'" \
	'{desktop: {keybinds: [{keys: "SUPER + F9", action: "exec", value: $b}], autostart: [{command: $a}]}}' >"$S/store.json"
in_box "ryoku-wm-umbriel apply '$S/store.json'" >"$S/apply.json" || bad apply "$(cat "$S/apply.json")"
if umbriel config validate -c "$S/cfg/umbriel/config.toml" --json | jq -e .valid >/dev/null; then ok "config renders and validates"; else bad validate; fi
printf 'computer_use=true\n' >"$S/cfg/ryoku/agent.conf"

# SCALE=2 checks the image-to-logical pointer mapping on a HiDPI output
[[ -n "${SCALE:-}" ]] && printf '[output.%s]\nscale = %s\n' HEADLESS-1 "$SCALE" WL-1 "$SCALE" >>"$S/cfg/umbriel/user.toml"
if [[ $host == weston ]]; then
	pids+=("$(bg "weston --backend=headless --renderer=gl --socket=wl-host --width=1280 --height=720" weston)")
	for _ in $(seq 50); do [[ -S $S/rt/wl-host ]] && break; sleep 0.1; done
	pids+=("$(bg "env WAYLAND_DISPLAY=wl-host umbriel -c '$S/cfg/umbriel/config.toml'" umbriel)")
else
	pids+=("$(bg "env WLR_BACKENDS=headless umbriel -c '$S/cfg/umbriel/config.toml'" umbriel)")
fi
display=""
for _ in $(seq 100); do
	display="$(grep -o 'running on WAYLAND_DISPLAY=[^ ]*' "$S/umbriel.log" 2>/dev/null | cut -d= -f2)"
	[[ -n $display && -S $S/rt/umbriel-$display.sock ]] && break
	sleep 0.1
done
[[ -S $S/rt/umbriel-$display.sock ]] || { bad "umbriel start" "$(tail -5 "$S/umbriel.log")"; exit 1; }
printf 'export WAYLAND_DISPLAY=%s UMBRIEL_SOCKET=%s\n' "$display" "$S/rt/umbriel-$display.sock" >"$S/wl"
# a nested session (wayland backend) takes Alt as its mod key, a native one Super
mod=logo
grep -q 'mod key: Alt' "$S/umbriel.log" && mod=alt
ok "umbriel up on $display ($host, mod $mod)"

# AT-SPI on the private bus; dbus activation needs systemd, so start both by hand
if [[ -x /usr/lib/at-spi-bus-launcher ]]; then
	pids+=("$(bg "/usr/lib/at-spi-bus-launcher --launch-immediately" atspi)")
	sleep 1
	a11y="$(in_box "busctl --user call org.a11y.Bus /org/a11y/bus org.a11y.Bus GetAddress" | cut -d'"' -f2)"
	[[ -n $a11y ]] && echo "export AT_SPI_BUS_ADDRESS='$a11y'" >>"$S/wl"
	pids+=("$(bg /usr/lib/at-spi2-registryd registryd)")
fi

agent() { in_box "ryoku agent $*"; }
jrun() { agent "run $*" 2>&1; }

caps="$(agent manifest | jq -c '{provider, live}')"
[[ $caps == '{"provider":"umbriel","live":true}' ]] && ok "manifest names the live umbriel provider" || bad manifest "$caps"
[[ $(agent "state outputs" | jq length) -ge 1 ]] && ok "state outputs" || bad "state outputs"

zenity_pid="$(bg "zenity --entry --title=probe-a --text=probe" zenity-a)"
pids+=("$zenity_pid")
other_pid="$(bg "zenity --info --title=probe-b --text=other" zenity-b)"
pids+=("$other_pid")
win() { agent "state windows" | jq -r --arg t "$1" '.[] | select(.title == $t) | .id'; }
for _ in $(seq 50); do [[ -n $(win probe-a) && -n $(win probe-b) ]] && break; sleep 0.1; done
a="$(win probe-a)" b="$(win probe-b)"
[[ -n $a && -n $b ]] && ok "state windows lists both test windows" || bad "state windows" "$(agent 'state windows')"

focused() { umbriel_focus="$(in_box "umbriel focused-window" 2>&1)"; [[ $umbriel_focus == *"$1"* ]]; }
jrun "window.focus $b" >/dev/null; sleep 0.3
focused probe-b && ok "window.focus b" || bad "window.focus b" "$umbriel_focus"
jrun "window.focus $a" >/dev/null; sleep 0.3
focused probe-a && ok "window.focus a" || bad "window.focus a" "$umbriel_focus"

shot="$(jrun screen.capture)"
png="$(jq -r '.result.path // empty' <<<"$shot")"
[[ -s $png ]] && ok "screen.capture $(jq -c '.result | [.imageWidth, .imageHeight, .scale]' <<<"$shot")" || bad screen.capture "$shot"
[[ -n $png ]] && cp "$png" "$S/shot-1.png"

# the entry and OK button, from the window box: the snapshot is the better source
geo="$(agent "state windows" | jq -c --arg id "$a" '.[] | select(.id == $id) | [.x, .y, .width, .height]')"
snap="$(jrun ui.snapshot)"
grep -q 'OK' <<<"$snap" && ok "ui.snapshot sees the OK button" || bad ui.snapshot "$(head -c 300 <<<"$snap")"
read -r x y w h < <(jq -r '@tsv' <<<"$geo")
scale="$(jq -r '.result.scale' <<<"$shot")"
px() { python3 -c "print(round(($1) * $scale))"; }
ex="$(px "$x + $w / 2")" ey="$(px "$y + $h * 0.53")" okx="$(px "$x + $w * 0.72")" oky="$(px "$y + $h * 0.81")"

jrun "pointer.click $ex $ey" >/dev/null
jrun 'keyboard.type "first try"' >/dev/null
jrun "keyboard.key ctrl+a" >/dev/null
jrun 'keyboard.type "typed by umbriel"' >/dev/null
sleep 0.3
jrun screen.capture | jq -r .result.path | xargs -r -I{} cp {} "$S/shot-2.png"

# the stop bind goes through the compositor, which spawns `ryoku agent stop`
in_box "wtype -M $mod -M ctrl -k Escape -m ctrl -m $mod"
for _ in $(seq 30); do [[ -e $S/rt/ryoku-agent/stopped ]] && break; sleep 0.1; done
refused="$(jrun "pointer.click $okx $oky")"
[[ $refused == *"stopped computer use"* ]] && ok "Super+Ctrl+Escape stops pointer actions" || bad "stop bind" "$refused"
agent resume >/dev/null

jrun "pointer.click $okx $oky" >/dev/null
for _ in $(seq 30); do kill -0 "$zenity_pid" 2>/dev/null || break; sleep 0.1; done
got="$(tr -d '\0' <"$S/zenity-a.log" | grep -v -e Gtk -e '^$' | tail -1)"
[[ $got == "typed by umbriel" ]] && ok "zenity got the typed text and OK" || bad "type and click" "zenity printed '$got'"

# a fresh virtual keyboard per call: count how many single presses arrive
probe_pid="$(bg "zenity --entry --title=probe-k --text=keys" zenity-k)"
pids+=("$probe_pid")
for _ in $(seq 50); do [[ -n $(win probe-k) ]] && break; sleep 0.1; done
jrun "window.focus $(win probe-k)" >/dev/null; sleep 0.3
for _ in $(seq 10); do jrun "keyboard.key a" >/dev/null; done
sleep 0.3
n="$(jrun ui.snapshot | jq -r .result | sed -n 's/.*text box "keys" value="\([^"]*\)".*/\1/p' | tr -cd a | wc -c)"
[[ $n == 10 ]] && ok "keyboard.key delivered 10 of 10 presses" || bad "keyboard.key" "delivered $n of 10 presses"

# window operations the provider composes from focus and bare actions
geo_of() { agent "state windows" | jq -c --arg id "$1" '.[] | select(.id == $id) | {width, floating, workspace}'; }
# the seam's state has no fullscreen flag, so ask the compositor itself
fullscreen() {
	in_box "python3 -Ic 'import json,os,socket,sys
s=socket.socket(socket.AF_UNIX); s.connect(os.environ[\"UMBRIEL_SOCKET\"]); s.sendall(b\"{\\\"cmd\\\":\\\"windows\\\"}\\n\")
f=s.makefile(); print([w[\"fullscreen\"] for w in json.loads(f.readline())[\"ok\"] if w[\"id\"]==sys.argv[1]][0])' $1"
}
jrun "window.fullscreen $b" >/dev/null; sleep 0.3
[[ $(fullscreen "$b") == True ]] && ok "window.fullscreen" || bad window.fullscreen "fullscreen $(fullscreen "$b")"
jrun "window.fullscreen $b" >/dev/null; sleep 0.3
[[ $(fullscreen "$b") == False ]] && ok "window.fullscreen toggles back" || bad "window.fullscreen back" "fullscreen $(fullscreen "$b")"
jrun "window.floating $b on" >/dev/null; sleep 0.3
[[ $(geo_of "$b" | jq .floating) == true ]] && ok "window.floating on" || bad "window.floating on" "$(geo_of "$b")"
jrun "window.floating $b on" >/dev/null; jrun "window.floating $b off" >/dev/null; sleep 0.3
[[ $(geo_of "$b" | jq .floating) != true ]] && ok "window.floating off, on twice stays on" || bad "window.floating off" "$(geo_of "$b")"
k="$(win probe-k)"
jrun "window.focus $k" >/dev/null; sleep 0.2
empty="$(agent "state workspaces" | jq -r '[.[] | select(.windows == 0)][0].id')"
jrun "window.move-quiet $b $empty" >/dev/null; sleep 0.3
[[ $(geo_of "$b" | jq -r .workspace) == "$empty" ]] && focused probe-k && ok "window.move-quiet keeps the focus" ||
	bad window.move-quiet "$(geo_of "$b"); focus $umbriel_focus"

# the libei server agents with their own computer use reach through
# LIBEI_SOCKET: a fresh keyboard per client must not lose its first keys
pids+=("$(bg "ryoku agent eis" eis)")
for _ in $(seq 30); do [[ -S $S/rt/ryoku-eis-0 ]] && break; sleep 0.1; done
eis_pid="$(bg "zenity --entry --title=probe-e --text=eis" zenity-e)"
pids+=("$eis_pid")
for _ in $(seq 50); do [[ -n $(win probe-e) ]] && break; sleep 0.1; done
jrun "window.focus $(win probe-e)" >/dev/null; sleep 0.3
for _ in 1 2 3; do in_box "python3 -I '$repo/tests/umbriel/eisend.py' -1 -1 35 23" >/dev/null 2>&1; done
sleep 0.3
typed="$(jrun ui.snapshot | jq -r .result | sed -n 's/.*text box "eis" value="\([^"]*\)".*/\1/p')"
[[ $typed == hihihi ]] && ok "ryoku agent eis types every key" || bad "ryoku agent eis" "typed '$typed'"

# the compositor drops LIBEI_SOCKET from what it spawns; ryoku-app puts it back
printf '#!/bin/sh\nenv >"%s/kitty.env"\n' "$S" >"$S/bin/kitty"
chmod +x "$S/bin/kitty"
in_box "umbriel msg spawn '$repo/ryoku/shell/scripts/ryoku-app terminal'"
for _ in $(seq 30); do [[ -s $S/kitty.env ]] && break; sleep 0.1; done
grep -qx LIBEI_SOCKET=ryoku-eis-0 "$S/kitty.env" 2>/dev/null && ok "a spawned terminal finds the libei server" ||
	bad "spawned terminal" "no LIBEI_SOCKET"
# every other spawn the provider renders puts it back too
rm -f "$S/kitty.env"
in_box "wtype -M $mod -M alt -k e -m alt -m $mod"
in_box "wtype -M $mod -k F9 -m $mod"
for _ in $(seq 30); do [[ -s $S/kitty.env && -s $S/bind.env ]] && break; sleep 0.1; done
grep -qx LIBEI_SOCKET=ryoku-eis-0 "$S/kitty.env" 2>/dev/null && ok "Super+Alt+E finds the libei server" ||
	bad "Super+Alt+E" "no LIBEI_SOCKET"
grep -qx LIBEI_SOCKET=ryoku-eis-0 "$S/bind.env" 2>/dev/null && grep -qx "it's ok" "$S/bind.env" &&
	ok "a custom exec bind finds the libei server, quotes intact" || bad "custom exec bind" "$(tail -2 "$S/bind.env" 2>&1)"
grep -qx LIBEI_SOCKET=ryoku-eis-0 "$S/autostart.env" 2>/dev/null && ok "an autostart entry finds the libei server" ||
	bad "autostart entry" "no LIBEI_SOCKET"

mcp="$(printf '%s\n' '{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"t","version":"1"}}}' \
	'{"jsonrpc":"2.0","method":"notifications/initialized"}' \
	'{"jsonrpc":"2.0","id":2,"method":"tools/list"}' \
	'{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"screenshot","arguments":{}}}' |
	in_box "timeout 20 ryoku agent mcp" 2>&1)"
grep -q '"id":3' <<<"$mcp" && grep -q '"type":"image"' <<<"$mcp" && ok "mcp screenshot returns an image" || bad mcp "$(tail -c 400 <<<"$mcp")"

if python3 -Ic 'import gi; gi.require_version("Gtk", "4.0")' 2>/dev/null; then
	mkdir -p "$S/noinput/by-path" && mkfifo "$S/noinput/by-path/box-event-kbd"
	look="$(in_box "timeout 40 python3 -I '$repo/tests/umbriel/mcp-look.py' '$S/noinput/by-path/box-event-kbd'" 2>&1)" &&
		printf '%s\n' "$look" | grep '^ok' || bad "look, click by ref, Esc twice" "$(tail -c 500 <<<"$look")"
	# nobody holds the fifo now, and the next command would wait to open it
	rm "$S/noinput/by-path/box-event-kbd"
	agent resume >/dev/null
else
	echo "skip look and Esc twice: no GTK 4 for Python"
fi

closed="$(jrun "--confirm window.close $b")"
for _ in $(seq 30); do [[ -z $(win probe-b) ]] && break; sleep 0.1; done
[[ -z $(win probe-b) ]] && ok "window.close" || bad window.close "$closed; $(agent 'state windows')"

echo "agent-computer-use: $fails failure(s); logs in $S (KEEP=1 to keep)"
[[ $fails == 0 ]]
