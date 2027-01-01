#!/usr/bin/env bash
# ryoku-app hands what follows -- to the app it launches for a role. A terminal
# runs it as a program, in the form that emulator takes. Every other role gets
# it as plain arguments, which is how a caller opens the file manager at a
# folder. This drives the real script against stub apps that print their argv.
set -euo pipefail

repo=$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)
script="$repo/ryoku/shell/scripts/ryoku-app"
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT

mkdir -p "$work/bin" "$work/config/ryoku"
for app in kitty alacritty witty wezterm nautilus thunar firefox custom-browser gio xdg-open; do
	# shellcheck disable=SC2016 # the stub expands "$@" itself, when it runs
	printf '#!/bin/sh\nprintf "%%s" "%s"\nfor a in "$@"; do printf " [%%s]" "$a"; done\nprintf "\\n"\n' "$app" >"$work/bin/$app"
	chmod +x "$work/bin/$app"
done

fails=0
run() { PATH="$work/bin:$PATH" XDG_CONFIG_HOME="$work/config" HOME="$work" bash "$script" "$@" 2>&1; }
expect() {
	local want="$1" label="$2"
	shift 2
	local got
	got=$(run "$@" || true)
	if [[ $got == "$want" ]]; then
		echo "  ok: $label"
	else
		echo "  FAIL: $label"
		echo "    want: $want"
		echo "    got:  $got"
		fails=$((fails + 1))
	fi
}
store() { printf '%s\n' "$1" >"$work/config/ryoku/desktop.json"; }

echo "the shipped defaults"
rm -f "$work/config/ryoku/desktop.json"
expect "kitty" "the terminal opens bare" terminal
expect "kitty [btop]" "kitty takes the program as trailing argv" terminal -- btop
expect "nautilus" "the file manager opens bare" files
expect "nautilus [/home/someone/My Work]" "the file manager is handed a folder, spaces kept" files -- "/home/someone/My Work"

echo "the user's own choices"
store '{"desktop":{"apps":{"terminal":"alacritty","files":"thunar"}}}'
expect "alacritty [-e] [sh] [-c] [echo hi]" "another terminal takes the program after -e" terminal -- sh -c "echo hi"
expect "thunar [/srv/share]" "the chosen file manager is handed the folder, with no -e" files -- /srv/share
store '{"desktop":{"apps":{"terminal":"wezterm"}}}'
expect "wezterm [start] [--] [btop]" "wezterm takes the program after start --" terminal -- btop
store '{"desktop":{"apps":{"terminal":"witty"}}}'
expect "witty [-e] [btop]" "witty takes the program after -e" terminal -- btop
store '{"desktop":{"apps":{"editor":"kitty -e nvim"}}}'
expect "kitty [-e] [nvim] [notes.md]" "an editor that lives in a terminal is handed the file" editor -- notes.md

echo "the browser follows the desktop, unless its launcher is pinned"
cat >"$work/bin/xdg-mime" <<'STUB'
#!/bin/sh
[ "$1" = query ] && [ "$2" = default ] || exit 2
cat "$HOME/${3##*/}" 2>/dev/null
STUB
cat >"$work/bin/gtk-launch" <<'STUB'
#!/bin/sh
[ "$1" = -- ] && shift
case "$1" in *.desktop) ;; *) exit 2 ;; esac
[ "$1" != removed.desktop ] || exit 1
printf 'desktop'; for a in "$@"; do printf ' [%s]' "$a"; done; printf '\n'
STUB
chmod +x "$work/bin/xdg-mime" "$work/bin/gtk-launch"
store '{}'
echo 'first.desktop' >"$work/https"
expect "desktop [first.desktop]" "the bare shortcut opens the registered desktop entry" browser
echo 'org.example.Second.desktop' >"$work/https"
expect "desktop [org.example.Second.desktop]" "the next launch picks up a changed default" browser
url='https://example.invalid/?q=two%20words&lang=en'
expect "gio [open] [$url]" "a web address goes to the system URL opener unchanged" browser -- "$url"
expect $'gio [open] [HTTP://example.invalid/one]\ngio [open] [https://example.invalid/two]' \
	"multiple web targets keep their own schemes and spelling" browser -- HTTP://example.invalid/one https://example.invalid/two
if message=$(run browser -- "$url" --private-window) || [[ $? != 2 || $message != "ryoku-app: set a browser command"* ]]; then
	echo "  FAIL: a browser flag looked like a filename or a link opened before the error"
	fails=$((fails + 1))
else
	echo "  ok: browser options require an explicit browser command"
fi
expect "desktop [org.example.Second.desktop] [file:///tmp/a%20b.html]" "a local HTML target stays in the browser" browser -- file:///tmp/a%20b.html
echo 'removed.desktop' >"$work/https"
echo 'alternate.desktop' >"$work/http"
expect "desktop [alternate.desktop]" "HTTP supplies a browser if the HTTPS entry is stale" browser
rm -f "$work/http"
expect "firefox" "the old binary fallback still works without a launchable desktop entry" browser
echo 'org.example.Second.desktop' >"$work/https"
store '{"desktop":{"apps":{"browser":"custom-browser --private"}}}'
expect "custom-browser [--private]" "an explicit browser shortcut wins" browser
expect "custom-browser [--private] [--new-window] [$url]" "a pinned browser still accepts its own options" browser -- --new-window "$url"
expect "custom-browser [--private] [$url]" "the explicit browser also receives targets intact" browser -- "$url"
printf '%s\n' '{"apps":{"browser":"custom-browser"}}' >"$work/config/ryoku/hypr.json"
store '{}'
expect "custom-browser" "a pre-migration choice is preserved" browser
store '{"desktop":{"apps":{"browser":""}}}'
expect "desktop [org.example.Second.desktop]" "resetting the shortcut does not revive a retired setting" browser
rm -f "$work/config/ryoku/hypr.json"

echo "the session's libei socket"
# A compositor that drops LIBEI_SOCKET from what it spawns must not leave the
# terminal without Ryoku's libei server, the input path of agents run there.
# shellcheck disable=SC2016 # the stub expands it itself, when it runs
printf '#!/bin/sh\nprintf "%%s\\n" "${LIBEI_SOCKET:-unset}"\n' >"$work/bin/kitty"
rm -f "$work/config/ryoku/desktop.json"
mkdir -p "$work/run"
libei() {
	local want="$1" label="$2" got
	shift 2
	got=$(env -u LIBEI_SOCKET "$@" XDG_RUNTIME_DIR="$work/run" PATH="$work/bin:$PATH" \
		XDG_CONFIG_HOME="$work/config" HOME="$work" bash "$script" terminal 2>&1 || true)
	if [[ $got == "$want" ]]; then
		echo "  ok: $label"
	else
		echo "  FAIL: $label (LIBEI_SOCKET = $got)"
		fails=$((fails + 1))
	fi
}
libei unset "with no socket nothing is invented"
python3 -c 'import socket,sys; socket.socket(socket.AF_UNIX).bind(sys.argv[1])' "$work/run/ryoku-eis-0"
libei ryoku-eis-0 "a dropped LIBEI_SOCKET is put back"
libei other "a LIBEI_SOCKET already set is kept" LIBEI_SOCKET=other

if ((fails > 0)); then
	echo "app role handover: $fails failed"
	exit 1
fi
echo "app role handover: ok"
