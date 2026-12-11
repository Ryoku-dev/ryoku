#!/usr/bin/env bash
# Nested Umbriel smoke (P1 scaffold). Opt-in on a dev box or VM with a DRM render
# node: set RYOKU_NESTED_SMOKE=1. Renders the shipped config through the provider
# exactly as a deploy would, validates it against the installed compositor,
# starts a nested instance on a private socket, exercises the seam verbs
# (including one act round-trip) and a virtual-output round-trip against it,
# then tears it down. Skips everywhere else so CI and a normal checkout never
# start a session, and never touches the user's live one.
set -euo pipefail

[[ "${RYOKU_NESTED_SMOKE:-0}" == 1 ]] || {
	echo "nested-smoke: set RYOKU_NESTED_SMOKE=1 on a DRM-capable box to run; skipped"
	exit 0
}
repo="$(git rev-parse --show-toplevel)"
command -v umbriel >/dev/null 2>&1 || { echo "nested-smoke: umbriel absent; skipped"; exit 0; }
command -v jq >/dev/null 2>&1 || { echo "nested-smoke: jq absent; skipped"; exit 0; }
[[ -e /dev/dri/renderD128 ]] || { echo "nested-smoke: no DRM render node; skipped"; exit 0; }
[[ -n "${XDG_RUNTIME_DIR:-}" ]] || { echo "nested-smoke: XDG_RUNTIME_DIR unset; skipped"; exit 0; }

stage="$(mktemp -d)"
run="$(mktemp -d)"
pid=""
# shellcheck disable=SC2317
cleanup() {
	[[ -n $pid ]] && kill "$pid" || true
	rm -rf "$stage" "$run"
}
trap cleanup EXIT

bin="$run/ryoku-wm-umbriel"
(cd "$repo/ryoku/wm/umbriel" && go build -o "$bin" .)

# Render through the provider with an empty store, the way a first deploy
# would, and require the real compositor to accept the generated dialect.
mkdir -p "$run/xdg/umbriel"
cp -a "$repo/ryoku/umbriel/." "$run/xdg/umbriel/"
printf '{}' > "$run/store.json"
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
	for fd in /proc/$pid/fd/*; do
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

"$bin" caps >/dev/null
"$bin" state >/dev/null
wsid="$("$bin" state | jq -r '.workspaces[0].id')"
[[ -n $wsid && $wsid != null ]] || { echo "nested-smoke: state has no workspace id" >&2; exit 1; }
"$bin" act workspace.focus "$wsid"
umbriel output-create smoke-1 1920x1080@60
umbriel output-destroy smoke-1
echo "nested-smoke: rendered config validates and seam verbs passed against $sock"
