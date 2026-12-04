#!/usr/bin/env bash
# Nested Umbriel smoke (P1 scaffold). Opt-in on a dev box or VM with a DRM render
# node: set RYOKU_NESTED_SMOKE=1. Stages the shipped config, starts a nested
# compositor on a private socket, exercises the seam verbs and a virtual-output
# round-trip against it, then tears it down. Skips everywhere else so CI and a
# normal checkout never start a session, and never touches the user's live one.
set -euo pipefail

[[ "${RYOKU_NESTED_SMOKE:-0}" == 1 ]] || {
	echo "nested-smoke: set RYOKU_NESTED_SMOKE=1 on a DRM-capable box to run; skipped"
	exit 0
}
repo="$(git rev-parse --show-toplevel)"
command -v umbriel >/dev/null 2>&1 || { echo "nested-smoke: umbriel absent; skipped"; exit 0; }
[[ -e /dev/dri/renderD128 ]] || { echo "nested-smoke: no DRM render node; skipped"; exit 0; }

stage="$(mktemp -d)"
run="$(mktemp -d)"
pid=""
# shellcheck disable=SC2317
cleanup() {
	[[ -n $pid ]] && kill "$pid" 2>/dev/null || true
	rm -rf "$stage" "$run"
}
trap cleanup EXIT

cp -a "$repo/ryoku/umbriel/." "$stage/"
for gen in settings.toml rebinds.toml; do
	[[ -f $stage/$gen ]] || : > "$stage/$gen"
done

sock="$run/umbriel-smoke.sock"
UMBRIEL_SOCKET="$sock" umbriel -c "$stage/config.toml" &
pid=$!
for _ in $(seq 1 50); do
	[[ -S $sock ]] && break
	sleep 0.1
done
[[ -S $sock ]] || { echo "nested-smoke: compositor socket never appeared" >&2; exit 1; }

bin="$run/ryoku-wm-umbriel"
(cd "$repo/ryoku/wm/umbriel" && go build -o "$bin" .)
export UMBRIEL_SOCKET="$sock"
"$bin" caps >/dev/null
"$bin" state >/dev/null
umbriel msg output-create smoke-1 1920x1080@60
umbriel msg output-destroy smoke-1
echo "nested-smoke: seam verbs and a virtual-output round-trip passed"
