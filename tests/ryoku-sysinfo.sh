#!/usr/bin/env bash
set -euo pipefail

repo=$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
export XDG_STATE_HOME="$tmp"

lscpu() { printf '%s\n' '# Socket,Core' "$TOPOLOGY"; }
nproc() { echo 8; }
ryoku-host() { return 1; }
ryoku-hub() { return 1; }
export -f lscpu nproc ryoku-host ryoku-hub

check_cpu() {
    local got
    got=$(TOPOLOGY=$1 bash "$repo/ryoku/shell/scripts/ryoku-sysinfo" | sed -n '8p')
    [[ $got == "$2" ]] || { echo "Expected $2, got $got" >&2; exit 1; }
}

check_cpu $'0,0\n0,1\n0,2\n0,3\n0,0\n0,1\n0,2\n0,3' '4C / 8T'
check_cpu $'0,0\n0,1\n0,2\n0,3\n1,0\n1,1\n1,2\n1,3' '8C / 8T'
check_cpu '' '8T'
