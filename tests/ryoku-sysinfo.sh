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

# memory: the firmware's module table first, then the kernel's memory blocks, then MemTotal
mem=$tmp/memory
meminfo=$tmp/meminfo
export RYOKU_MEMORY_PATH=$mem RYOKU_MEMINFO_PATH=$meminfo
printf 'MemTotal:       32383388 kB\n' >"$meminfo"

udevadm() { [[ -n ${MODULES:-} ]] && printf '%s\n' "$MODULES" || return 1; }
export -f udevadm

blocks() {
    rm -rf "$mem"; mkdir -p "$mem"
    printf '8000000\n' >"$mem/block_size_bytes"
    local i
    for ((i = 0; i < $1; i++)); do mkdir "$mem/memory$i"; echo 1 >"$mem/memory$i/online"; done
    for ((i = $1; i < $1 + $2; i++)); do mkdir "$mem/memory$i"; echo 0 >"$mem/memory$i/online"; done
    # a block the kernel can't take offline has no online file and still counts
    for ((i = $1 + $2; i < $1 + $2 + $3; i++)); do mkdir "$mem/memory$i"; done
}

check_mem() {
    local got
    got=$(bash "$repo/ryoku/shell/scripts/ryoku-sysinfo" | sed -n '11p')
    got=${got##*/ }
    [[ $got == "$1" ]] || { echo "Expected $1 of memory, got $got" >&2; exit 1; }
}

blocks 254 2 0
MODULES=$'MEMORY_DEVICE_0_SIZE=8589934592\nMEMORY_DEVICE_1_SIZE=8589934592\nMEMORY_DEVICE_1_LOCATOR=DIMM 1' check_mem '16G'
MODULES='' check_mem '32G'
blocks 252 0 2
MODULES='' check_mem '32G'
blocks 120 0 0
MODULES='' check_mem '15G'
rm -rf "$mem"
MODULES='' check_mem '31G'
printf 'MemTotal:        3000000 kB\n' >"$meminfo"
MODULES='' check_mem '3G'
