#!/usr/bin/env bash
set -euo pipefail

here="$(cd "$(dirname "$0")" && pwd)"
repo="$here/../.."
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT

cp -a "$repo/ryoku/shell/quickshell/keys/typing" "$work/typing"
cp "$here/typing-engine-probe.qml" "$work/probe.qml"

QT_QPA_PLATFORM=offscreen timeout 20 qs -p "$work/probe.qml" >"$work/log" 2>&1 || true
grep -q TYPING-ENGINE-PROBE-PASS "$work/log" || { sed -n '1,120p' "$work/log"; exit 1; }
grep -Eq ' ERROR|TypeError|ReferenceError' "$work/log" && { sed -n '1,120p' "$work/log"; exit 1; }
grep 'TYPING-ENGINE-PROBE' "$work/log" | sed 's/^.*TYPING-ENGINE-PROBE/TYPING-ENGINE-PROBE/'
echo "typing-engine-probe: one slip costs one word, and stop on error holds the caret"
