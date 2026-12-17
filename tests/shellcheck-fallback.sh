#!/usr/bin/env bash
# ShellCheck's fallback download must not be older than apt's v0.11.0: v0.10.0
# raised SC2120 and SC2093 false warnings on the full tree (Dec 17).
set -euo pipefail
root=$(cd "$(dirname "$0")/.." && pwd)
ver=$(sed -n 's/^ *ver=\(v[0-9.]*\)$/\1/p' "$root/.github/workflows/shellcheck.yml")
[[ -n $ver ]] || { echo "FAIL: no fallback ver= pin in shellcheck.yml" >&2; exit 1; }
[[ $(printf '%s\n' v0.11.0 "$ver" | sort -V | head -n1) == v0.11.0 ]] \
  || { echo "FAIL: ShellCheck fallback $ver is older than v0.11.0" >&2; exit 1; }
echo "PASS: ShellCheck fallback is $ver"
