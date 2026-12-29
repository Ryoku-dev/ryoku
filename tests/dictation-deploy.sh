#!/usr/bin/env bash
# deploy.sh must install the Vulkan build dependencies when only SPIRV-Headers is missing.
# Every other tool is stubbed as present, so the only reason to install is the CMake package.
set -euo pipefail

ROOT=${RYOKU_PATH:-$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)}
DEPLOY="$ROOT/ryoku/dictation/deploy.sh"

fail() { echo "dictation-deploy: $*" >&2; exit 1; }

work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT

stub() {
	local name=$1 body=$2
	printf '#!/bin/sh\n%s\n' "$body" > "$work/bin/$name"
	chmod +x "$work/bin/$name"
}

# $1 = pkgmgr, $2 = whether SPIRV-Headers resolves (yes|no), $3 = an older
# ryoku-desktop is installed without ryoku-dictation (yes|no), $4 = whether
# Cargo is present (yes|no); prints what sudo was asked to run.
run_deploy() {
	rm -rf "${work:?}/bin" "${work:?}/sudo.log"
	mkdir -p "$work/bin" "$work/sysbin"
	ln -sf /usr/bin/mktemp "$work/sysbin/mktemp"
	ln -sf /usr/bin/rm "$work/sysbin/rm"
	ln -sf /usr/bin/dirname "$work/sysbin/dirname"
	ln -sf /usr/bin/mkdir "$work/sysbin/mkdir"
	stub cmake "case \"\$*\" in *SPIRV-Headers*) [ '$2' = yes ] ;; *) exit 1 ;; esac"
	for tool in ninja c++ glslc pkg-config; do stub "$tool" 'exit 0'; done
	if [[ ${4:-yes} == yes ]]; then stub cargo 'exit 0'; fi
	stub ryoku-host "case \"\$1\" in init) echo systemd ;; pkgmgr) echo $1 ;; *) exit 0 ;; esac"
	stub sudo "echo \"\$*\" >> '$work/sudo.log'; if [ \"\$1\" = xbps-install ] && read -r answer; then printf '%s\n' \"\$answer\" >> '$work/stdin.log'; fi; exit 99"
	stub pacman "[ '${3:-no}' = yes ] && [ \"\$*\" = '-Q ryoku-desktop' ]"
	set +e
	PATH="$work/bin:$work/sysbin" /usr/bin/bash "$DEPLOY" --no-reload <"$work/tty" >"$work/out" 2>&1
	status=$?
	set -e
	if ((status != 0)); then cat "$work/out" >&2; fi
	cat "$work/sudo.log" 2>/dev/null || true
}

# What a terminal would hand a package tool that asks about a key of its own,
# and the answer the xbps-install call could read.
printf 'y\n' >"$work/tty"
: >"$work/stdin.log"

for case_ in pacman:spirv-headers xbps:SPIRV-Headers dnf:spirv-headers-devel; do
	mgr=${case_%%:*} want=${case_#*:}
	got=$(run_deploy "$mgr" no)
	[[ $got == *" $want"* || $got == *" $want" ]] \
		|| fail "$mgr: a host without SPIRV-Headers must have $want installed, ran: ${got:-nothing}"
done

# XBPS asks about a new signing key even under -y and waits for an answer nobody
# can see, so the install must be handed no input at all.
[[ ! -s $work/stdin.log ]] ||
	fail "xbps-install was handed terminal input: $(cat "$work/stdin.log")"

got=$(run_deploy pacman yes)
[[ -z $got ]] || fail "SPIRV-Headers is present, nothing should be installed, ran: $got"

got=$(run_deploy pacman yes no no)
[[ $got == *'pacman -S'* && $got == *' rust'* ]] ||
	fail "Cargo is required for TinyASR and Rust must be installable by deploy, ran: ${got:-nothing}"

# #1151: the package brings the engine, so the deploy builds nothing and lays
# nothing in /usr that would abort that package's install.
got=$(run_deploy pacman no yes)
[[ $got != *"pacman -S"* ]] || fail "an older ryoku-desktop box must not build the engine, ran: $got"
grep -q 'ryoku-dictation package' "$work/out" || fail "an older ryoku-desktop box is not told where the engine comes from"
[[ $(grep -v '^rm -f /usr/' <<<"$got") == "" ]] || fail "an older ryoku-desktop box may only clear unowned copies, ran: $got"

# 0.5 to 0.6 of the engine failed over the folder left by the older build, and
# with it every update from a source checkout. The deploy starts over once.
tree="$work/tree"
mkdir -p "$tree/ryoku/dictation/build" "$tree/release/packages"
cp "$DEPLOY" "$ROOT/ryoku/dictation/CMakeLists.txt" "$tree/ryoku/dictation/"
cp -R "$ROOT/release/packages/ryoku-dictation" "$tree/release/packages/"
touch "$tree/ryoku/dictation/build/stale"
rm -rf "${work:?}/bin"; mkdir -p "$work/bin"
ln -sf /usr/bin/mkdir "$work/bin/mkdir"
stub cmake "case \"\$*\" in --build*) echo build >>'$work/builds'; [ ! -e '$tree/ryoku/dictation/build/stale' ] ;; esac"
for tool in ninja c++ glslc pkg-config cargo; do stub "$tool" 'exit 0'; done
stub ryoku-host 'case "$1" in init) echo systemd ;; pkgmgr) echo pacman ;; *) exit 0 ;; esac'
stub sudo 'exit 99'
stub pacman 'exit 1'
PATH="$work/bin:/usr/bin:/bin" bash "$tree/ryoku/dictation/deploy.sh" --no-reload >"$work/out" 2>&1 || true
[[ $(wc -l <"$work/builds") == 2 && ! -e $tree/ryoku/dictation/build/stale ]] \
	|| fail "a build folder from an older engine must be cleared and built again"
grep -q 'cmake_policy(SET CMP0135 NEW)' "$ROOT/ryoku/dictation/CMakeLists.txt" \
	|| fail "unpacked engine sources must carry today's date, or a kept folder skips them"

# Nix and other sandboxed packages fetch engine sources ahead of time. The
# shared payload must forward both source paths and avoid a network fetch.
rm -rf "${work:?}/bin"; mkdir -p "$work/bin"
stub cmake "printf '%s\\n' \"\$*\" >>'$work/cmake.log'"
PATH="$work/bin:/usr/bin:/bin" RYOKU_SRC="$ROOT" RYOKU_BUILD_DIR="$work/prefetched" \
	TRANSCRIBE_SRC="$work/transcribe" TINYASR_SRC="$work/tinyasr" \
	bash "$ROOT/release/packages/ryoku-dictation/payload.sh" build
grep -q -- "-DTRANSCRIBE_SRC=$work/transcribe" "$work/cmake.log" ||
	fail "the payload did not forward TRANSCRIBE_SRC to CMake"
grep -q -- "-DTINYASR_SRC=$work/tinyasr" "$work/cmake.log" ||
	fail "the payload did not forward TINYASR_SRC to CMake"

echo "dictation-deploy: ok"
