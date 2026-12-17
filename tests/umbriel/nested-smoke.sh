#!/usr/bin/env bash
# Nested Umbriel smoke. Opt-in on a dev box or VM with a DRM render node: set
# RYOKU_NESTED_SMOKE=1. Renders the shipped config through the provider exactly
# as a deploy would, validates it against the installed compositor, starts a
# headless instance on a private runtime dir and session bus, exercises the
# seam verbs (window acts, a release bind, a virtual-output round-trip)
# against it, then tears it down. Skips everywhere else so CI and a normal
# checkout never start a session. It never touches the user's live one: a
# compositor started on the live bus would point the user manager's
# WAYLAND_DISPLAY and XDG_CURRENT_DESKTOP at itself, so that is checked too.
set -euo pipefail

[[ "${RYOKU_NESTED_SMOKE:-0}" == 1 ]] || {
	echo "nested-smoke: set RYOKU_NESTED_SMOKE=1 on a DRM-capable box to run; skipped"
	exit 0
}
repo="$(git rev-parse --show-toplevel)"
command -v umbriel >/dev/null 2>&1 || { echo "nested-smoke: umbriel absent; skipped"; exit 0; }
for c in jq dbus-run-session; do
	command -v "$c" >/dev/null 2>&1 || { echo "nested-smoke: $c absent; skipped"; exit 0; }
done
[[ -e /dev/dri/renderD128 ]] || { echo "nested-smoke: no DRM render node; skipped"; exit 0; }

# Re-run inside a private session bus, with no handle to a live compositor.
if [[ -z ${RYOKU_NESTED_SMOKE_INNER:-} ]]; then
	before=""
	if command -v systemctl >/dev/null 2>&1; then
		before="$(systemctl --user show-environment 2>/dev/null || true)"
	fi
	status=0
	env -u WAYLAND_DISPLAY -u WAYLAND_SOCKET -u DISPLAY -u NIRI_SOCKET -u UMBRIEL_SOCKET \
		-u HYPRLAND_INSTANCE_SIGNATURE -u DBUS_SESSION_BUS_ADDRESS RYOKU_NESTED_SMOKE_INNER=1 \
		dbus-run-session -- bash "${BASH_SOURCE[0]}" || status=$?
	if [[ -n $before && "$(systemctl --user show-environment 2>/dev/null || true)" != "$before" ]]; then
		echo "nested-smoke: the user manager's environment changed during the run" >&2
		exit 1
	fi
	exit "$status"
fi

run="$(mktemp -d)"
mkdir -m 700 "$run/rt"
export XDG_RUNTIME_DIR="$run/rt" WLR_BACKENDS=headless WLR_LIBINPUT_NO_DEVICES=1
pid=""
client=""
# shellcheck disable=SC2317
cleanup() {
	[[ -n $client ]] && kill "$client" 2>/dev/null || true
	[[ -n $pid ]] && kill "$pid" || true
	# what the compositor spawned carries the private runtime dir
	local e
	for e in /proc/[0-9]*/environ; do
		grep -qzx "XDG_RUNTIME_DIR=$run/rt" "$e" 2>/dev/null || continue
		e=${e#/proc/}
		[[ ${e%/environ} != "$$" ]] && kill "${e%/environ}" 2>/dev/null || true
	done
	rm -rf "$run"
}
trap cleanup EXIT

bin="$run/ryoku-wm-umbriel"
(cd "$repo/ryoku/wm/umbriel" && go build -o "$bin" .)

# Render through the provider with an empty store, the way a first deploy
# would, and require the real compositor to accept the generated dialect.
mkdir -p "$run/xdg/umbriel"
cp -a "$repo/ryoku/umbriel/." "$run/xdg/umbriel/"
umbriel config validate -c "$run/xdg/umbriel/autostart.toml" --json | jq -e '.valid == true' >/dev/null ||
	{ echo "nested-smoke: the shipped autostart.toml does not validate" >&2; exit 1; }
# the login helpers (keyring, power, lighting) are not for a test session
printf '[general]\nautostart = []\n' >"$run/xdg/umbriel/autostart.toml"
for value in true false; do
	printf '{"desktop":{"appearance":{"titleBars":%s}}}' "$value" > "$run/store.json"
	XDG_CONFIG_HOME="$run/xdg" "$bin" apply "$run/store.json" >/dev/null
	umbriel config validate -c "$run/xdg/umbriel/config.toml" --json |
		jq -e '.valid == true' >/dev/null
done
# a release-only custom bind, the push-to-talk shape, renders and validates
printf '{"desktop":{"keybinds":[{"keys":"SUPER + F9","action":"exec","value":"touch %s/released","release":true}]}}' "$run" > "$run/store.json"
XDG_CONFIG_HOME="$run/xdg" "$bin" apply "$run/store.json" >/dev/null
umbriel config validate -c "$run/xdg/umbriel/config.toml" --json |
	jq -e '.valid == true' >/dev/null ||
	{ echo "nested-smoke: rendered config does not validate" >&2; exit 1; }

# Umbriel 1.0 names its socket umbriel-$WAYLAND_DISPLAY.sock in the runtime
# dir. A new socket there is not proof it is ours (another compositor could
# start concurrently), so accept only the socket inode the compositor we
# launched actually holds open.
owns_socket() {
	local inode
	inode="$(awk -v p="$1" '$8 == p { print $7; exit }' /proc/net/unix)"
	[[ -n $inode ]] || return 1
	local fd
	for fd in /proc/"$pid"/fd/*; do
		[[ $(readlink "$fd" 2>/dev/null) == "socket:[$inode]" ]] && return 0
	done
	return 1
}
before="$(ls "$XDG_RUNTIME_DIR"/umbriel-*.sock 2>/dev/null || true)"
umbriel -c "$run/xdg/umbriel/config.toml" &
pid=$!
sock=""
for _ in $(seq 1 50); do
	for cand in "$XDG_RUNTIME_DIR"/umbriel-*.sock; do
		[[ -S $cand ]] || continue
		case "
$before
" in
		*"
$cand
"*) ;;
		*) owns_socket "$cand" && sock="$cand" && break ;;
		esac
	done
	[[ -n $sock ]] && break
	sleep 0.1
done
[[ -n $sock ]] || { echo "nested-smoke: compositor socket never appeared" >&2; exit 1; }
export UMBRIEL_SOCKET="$sock"
display=${sock##*/umbriel-}
export WAYLAND_DISPLAY="${display%.sock}"

# Output and window changes arrive asynchronously over Wayland.
await_state() {
	local filter="$1"
	shift
	for _ in $(seq 1 50); do
		if "$bin" state | jq -e "$@" "$filter" >/dev/null; then
			return 0
		fi
		sleep 0.1
	done
	echo "nested-smoke: timed out waiting for $filter" >&2
	return 1
}

"$bin" caps | jq -e '.supports | index("titleBar") != null' >/dev/null
wsid="$("$bin" state | jq -r '.workspaces[0].id')"
[[ -n $wsid && $wsid != null ]] || { echo "nested-smoke: state has no workspace id" >&2; exit 1; }
"$bin" act workspace.focus "$wsid"
umbriel output-create smoke-1 1920x1080@60
await_state 'any(.outputs[]?; .name == "smoke-1" and .width == 1920 and .height == 1080)'
umbriel output-destroy smoke-1
await_state '(.outputs | length) > 0 and all(.outputs[]?; .name != "smoke-1")'

if command -v wtype >/dev/null 2>&1; then
	wtype -s 50 -M logo -P F9 -s 300
	[[ ! -e $run/released ]] || { echo "nested-smoke: the release bind ran on the press" >&2; exit 1; }
	wtype -p F9 -m logo
	for _ in $(seq 30); do [[ -e $run/released ]] && break; sleep 0.1; done
	[[ -e $run/released ]] || { echo "nested-smoke: the release bind never ran" >&2; exit 1; }
fi

if command -v weston-simple-shm >/dev/null 2>&1; then
	weston-simple-shm &
	client=$!
	wid=""
	for _ in $(seq 1 50); do
		wid=$("$bin" state | jq -r --argjson pid "$client" '.windows[]? | select(.pid == $pid) | .id')
		[[ -n $wid ]] && break
		sleep 0.1
	done
	[[ -n $wid ]] || { echo "nested-smoke: missing test window" >&2; exit 1; }
	"$bin" act window.focus "$wid"
	"$bin" act window.float "$wid"
	await_state 'any(.windows[]?; .id == $id and .floating)' --arg id "$wid"
	"$bin" act window.setFloating "$wid" off
	await_state 'any(.windows[]?; .id == $id and (.floating | not))' --arg id "$wid"
	# window-toggle-fullscreen takes no window field; a bad request fails here
	width="$("$bin" state | jq '.outputs[0].width')"
	"$bin" act window.fullscreen "$wid"
	await_state 'any(.windows[]?; .id == $id and .width == $w)' --arg id "$wid" --argjson w "$width"
	"$bin" act window.fullscreen "$wid"
	"$bin" act app.focus org.freedesktop.weston.simple-shm
	empty="$("$bin" state | jq -r '[.workspaces[] | select(.windows == 0)][0].id')"
	"$bin" act window.moveToWorkspaceQuiet "$wid" "$empty"
	await_state 'any(.windows[]?; .id == $id and .workspace == $ws)' --arg id "$wid" --arg ws "$empty"
	# A second display. window-focus moves the keyboard but not the focused
	# output the bare toggle acts on, and Umbriel marks every workspace's
	# remembered window "focused": the acts must still hit the window named
	# and leave the keyboard where the user had it.
	weston-simple-shm &
	client2=$!
	wid2=""
	for _ in $(seq 1 50); do
		wid2=$("$bin" state | jq -r --argjson pid "$client2" '.windows[]? | select(.pid == $pid) | .id')
		[[ -n $wid2 ]] && break
		sleep 0.1
	done
	[[ -n $wid2 ]] || { echo "nested-smoke: missing second test window" >&2; exit 1; }
	umbriel output-create smoke-2 800x600@60
	await_state 'any(.outputs[]?; .name == "smoke-2")'
	ws2="$("$bin" state | jq -r '.workspaces[] | select(.output == "smoke-2" and .active) | .id')"
	"$bin" act window.focus "$wid2"
	"$bin" act window.moveToWorkspaceQuiet "$wid" "$ws2"
	await_state 'any(.windows[]?; .id == $id and .workspace == $ws)' --arg id "$wid" --arg ws "$ws2"
	await_state '[.windows[] | select(.focusOrder == 0) | .id] == [$id]' --arg id "$wid2"
	width2="$("$bin" state | jq --arg id "$wid2" '.windows[] | select(.id == $id) | .width')"
	"$bin" act window.fullscreen "$wid"
	await_state 'any(.windows[]?; .id == $id and .width == 800)' --arg id "$wid"
	await_state 'any(.windows[]?; .id == $id and .width == $w)' --arg id "$wid2" --argjson w "$width2"
	"$bin" act window.fullscreen "$wid"
	"$bin" act window.focus "$wid2"
	"$bin" act window.moveToWorkspaceQuiet "$wid" "$empty"
	await_state 'any(.windows[]?; .id == $id and .workspace == $ws)' --arg id "$wid" --arg ws "$empty"
	await_state '[.windows[] | select(.focusOrder == 0) | .id] == [$id]' --arg id "$wid2"
	kill "$client2" 2>/dev/null || true
	umbriel output-destroy smoke-2
	await_state 'all(.outputs[]?; .name != "smoke-2")'

	"$bin" act window.close "$wid"
	await_state '(.workspaces | length) > 0 and all(.windows[]?; .id != $id)' --arg id "$wid"
	for _ in $(seq 1 50); do
		kill -0 "$client" 2>/dev/null || break
		sleep 0.1
	done
	if kill -0 "$client" 2>/dev/null; then
		echo "nested-smoke: test client stayed open after window.close" >&2
		exit 1
	fi
	wait "$client" || true
	client=""
fi
echo "nested-smoke: rendered config validates and seam verbs passed against $sock"
