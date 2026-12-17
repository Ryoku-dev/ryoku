#!/usr/bin/env bash
# Every ShellCheck fallback download must not be older than apt's v0.11.0:
# v0.10.0 raised SC2120 and SC2093 false warnings on the full tree and on the
# ISO preflight's installer files (Dec 17).
set -euo pipefail
root=$(cd "$(dirname "$0")/.." && pwd)
mapfile -t wfs < <(grep -l 'koalaman/shellcheck/releases' "$root"/.github/workflows/*.yml)
((${#wfs[@]})) || { echo "FAIL: no workflow downloads ShellCheck" >&2; exit 1; }
for wf in "${wfs[@]}"; do
  ver=$(sed -n 's/^ *ver=\(v[0-9.]*\)$/\1/p' "$wf")
  [[ -n $ver ]] || { echo "FAIL: no fallback ver= pin in ${wf#"$root"/}" >&2; exit 1; }
  [[ $(printf '%s\n' v0.11.0 "$ver" | sort -V | head -n1) == v0.11.0 ]] \
    || { echo "FAIL: ${wf#"$root"/} falls back to ShellCheck $ver, older than v0.11.0" >&2; exit 1; }
  echo "PASS: ${wf#"$root"/} falls back to ShellCheck $ver"
done
