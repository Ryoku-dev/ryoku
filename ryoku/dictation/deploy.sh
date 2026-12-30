#!/usr/bin/env bash
set -euo pipefail
umask 022

reload=1
case "${1:-}" in
  '') ;;
  --no-reload) reload=0 ;;
  *) printf 'usage: deploy.sh [--no-reload]\n' >&2; exit 2 ;;
esac

here="$(cd "$(dirname "$0")" && pwd)"
repo="$(cd "$here/../.." && pwd)"
payload="$repo/release/packages/ryoku-dictation/payload.sh"
host="$(command -v ryoku-host)"
init="$("$host" init)"
case "$init" in
  systemd|runit) ;;
  *) printf 'dictation: unsupported init system: %s\n' "$init" >&2; exit 1 ;;
esac

# A box on an older ryoku-desktop gets the engine from the ryoku-dictation
# package it pulls in. An unowned copy here would abort that upgrade (#1151),
# so lay nothing and clear what an earlier deploy left.
if [[ ${DESTDIR:-/} == / && $("$host" pkgmgr) == pacman ]] &&
   pacman -Q ryoku-desktop >/dev/null 2>&1 && ! pacman -Q ryoku-dictation >/dev/null 2>&1; then
  for f in /usr/bin/ryoku-dictate /usr/lib/systemd/user/ryoku-dictate.service /usr/lib/ryoku/dictation/* \
    /usr/share/doc/ryoku-dictation/* /usr/share/licenses/ryoku-dictation/*; do
    if [[ -e $f || -L $f ]] && ! pacman -Qo "$f" >/dev/null 2>&1; then
      sudo rm -f "$f" || true
    fi
  done
  printf 'dictation: the voice engine comes with the ryoku-dictation package, run ryoku update --system to finish\n'
  exit 0
fi

# cmake's package probe drops CMakeFiles/ in its cwd, so it runs in a scratch dir
probe="$(mktemp -d)"
trap 'rm -rf "$probe"' EXIT
if ! command -v cmake >/dev/null 2>&1 || ! command -v ninja >/dev/null 2>&1 ||
   ! command -v c++ >/dev/null 2>&1 || ! command -v cargo >/dev/null 2>&1 || ! command -v glslc >/dev/null 2>&1 ||
   ! pkg-config --exists libpipewire-0.3 wayland-client xkbcommon vulkan ||
   ! (cd "$probe" && cmake --find-package -DNAME=SPIRV-Headers -DCOMPILER_ID=GNU -DLANGUAGE=CXX -DMODE=EXIST >/dev/null 2>&1); then
  case "$("$host" pkgmgr)" in
    pacman)
      sudo pacman -S --needed --noconfirm cmake ninja gcc rust git pkgconf libpipewire wayland libxkbcommon shaderc vulkan-headers vulkan-icd-loader spirv-headers
      ;;
    xbps)
      # No input: XBPS asks on its own about a signing key this system does not
      # have, and sudo takes its password from the terminal, not from here.
      sudo xbps-install -Sy cmake ninja gcc rust cargo git pkgconf pipewire-devel wayland-devel libxkbcommon-devel shaderc Vulkan-Headers vulkan-loader-devel SPIRV-Headers </dev/null
      ;;
    dnf)
      sudo "$host" pkg install cmake ninja-build gcc-c++ cargo git-core pkgconf-pkg-config pipewire-devel wayland-devel libxkbcommon-devel glslc vulkan-headers vulkan-loader-devel spirv-headers-devel
      ;;
    *)
      printf 'dictation: the native compiler, Rust/Cargo, PipeWire, Wayland, xkbcommon and Vulkan development tools are required\n' >&2
      exit 1
      ;;
  esac
fi
rm -rf "$probe"

export RYOKU_SRC="$repo" RYOKU_BUILD_DIR="$here"
# A build folder kept from an older engine can refuse to build; start over once.
"$payload" build || { rm -rf "$here/build"; "$payload" build; }
stage="$(mktemp -d)"
trap 'rm -rf "$stage"' EXIT
"$payload" install "$stage" "$init"
install -Dm644 "$repo/system/services/manifest.tsv" "$stage/usr/share/ryoku/services.tsv"
if [[ $init == runit ]]; then
  install -d -m755 "$stage/usr/lib/ryoku/runit/user/ryoku-dictate"
  cp -a "$repo/void/init/user/ryoku-dictate/." "$stage/usr/lib/ryoku/runit/user/ryoku-dictate/"
fi

dest="${DESTDIR:-/}"
# Archiving a staging tree onto /usr also replaces the mode of existing system directories.
copy=(cp -RP --remove-destination)
if [[ $dest == / && $EUID != 0 ]]; then
  sudo "${copy[@]}" "$stage/usr/." /usr/
else
  mkdir -p "$dest/usr"
  "${copy[@]}" "$stage/usr/." "$dest/usr/"
fi

if [[ $dest == / ]]; then
  if [[ $init == systemd ]]; then
    "$host" svc --user daemon-reload
  fi
  if (( reload )) && "$host" svc --user is-active ryoku-dictate.service >/dev/null 2>&1; then
    "$host" svc --user restart ryoku-dictate.service
  fi
fi
