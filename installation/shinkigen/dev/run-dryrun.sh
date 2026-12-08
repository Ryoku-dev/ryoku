#!/usr/bin/env bash
# run the Shinkigen GUI on a dev machine as a dry run: full screen, real
# read-only facts, every write a no-op, and the install played by the mock
# backend (installation/shinkigen/dev/mock-backend). No disk is touched.
#
#   run-dryrun.sh [--windowed] [--cage] [--fail-at <step>] [--speed <x>]
#                 [--release <version>:<codename>]
#
#   --windowed        a normal window instead of full screen (SHINKIGEN_WINDOWED=1)
#   --cage            run inside a nested cage window, like the ISO's kiosk
#   --fail-at <step>  make the mock install fail at a step id (MOCK_FAIL_AT),
#                     e.g. partition, filesystems, mount, pacstrap, configure, bootloader
#   --speed <x>       mock install speed factor (MOCK_SPEED)
#   --release <version>:<codename>
#                     show this release instead of the checkout's VERSION and
#                     CODENAME files (SHINKIGEN_VERSION, SHINKIGEN_CODENAME),
#                     e.g. --release 2.0.0:Hyperion
set -euo pipefail

die() { printf 'run-dryrun.sh: error: %s\n' "$*" >&2; exit 1; }

[[ $EUID -ne 0 ]] || die "refusing to run as root; the dry run needs no privileges"

repo=$(cd "$(dirname "${BASH_SOURCE[0]}")/../../.." && pwd)
gui=$repo/installation/shinkigen/gui
mock=$repo/installation/shinkigen/dev/mock-backend

windowed=0 use_cage=0 fail_at="" speed="" release=""
while (($#)); do
  case $1 in
    --windowed) windowed=1 ;;
    --cage) use_cage=1 ;;
    --fail-at) [[ $# -ge 2 ]] || die "--fail-at needs a step id"; fail_at=$2; shift ;;
    --fail-at=*) fail_at=${1#*=} ;;
    --speed) [[ $# -ge 2 ]] || die "--speed needs a value"; speed=$2; shift ;;
    --speed=*) speed=${1#*=} ;;
    --release) [[ $# -ge 2 ]] || die "--release needs <version>:<codename>"; release=$2; shift ;;
    --release=*) release=${1#*=} ;;
    -h | --help) awk 'NR > 1 && /^#/ { sub(/^# ?/, ""); print; next } NR > 1 { exit }' "${BASH_SOURCE[0]}"; exit 0 ;;
    *) die "unknown option: $1 (try --help)" ;;
  esac
  shift
done

if [[ -n $release ]]; then
  [[ $release == ?*:?* ]] || die "--release takes <version>:<codename>, e.g. 2.0.0:Hyperion"
  release_version=${release%%:*}
  release_codename=${release#*:}
fi

[[ -n ${WAYLAND_DISPLAY:-} ]] || die "no Wayland session (WAYLAND_DISPLAY is unset)"
[[ -f $gui/shell.qml ]] || die "GUI not found at $gui"
[[ -x $mock ]] || die "mock backend not found or not executable at $mock"
command -v go >/dev/null 2>&1 || die "go is required to build ryoku-tui"
command -v qs >/dev/null 2>&1 || die "quickshell (qs) is required"
((!use_cage)) || command -v cage >/dev/null 2>&1 || die "--cage needs cage (pacman -S cage)"

# the ISO carries these Ryoku QML modules (ryoku/shell/plugin/dist); link only
# them so an import the ISO lacks (Ryoku.Ui) fails here too.
plugins=$HOME/.local/lib/qt6/qml/Ryoku
[[ -d $plugins/Blobs ]] ||
  die "Ryoku QML plugins not found at $plugins (build them: ryoku/shell/plugin/build.sh ~/.local/lib/qt6/qml)"

tmp=$(mktemp -d "${XDG_RUNTIME_DIR:-/tmp}/shinkigen-dev.XXXXXX")
trap 'rm -rf "$tmp"' EXIT

echo "shinkigen: building ryoku-tui"
(cd "$repo/installation/tui" && go build -o "$tmp/ryoku-tui" .)

# a private QML import root: Lithic from the checkout (its fonts land beside it
# at $tmp/go/fonts) plus the Ryoku modules the ISO ships.
"$repo/docs/lithic/library/qml/install.sh" "$tmp/qml" >/dev/null
mkdir -p "$tmp/qml/Ryoku"
for module in Blobs Spatial3D Bus Text; do
  if [[ -d $plugins/$module ]]; then
    ln -s "$plugins/$module" "$tmp/qml/Ryoku/$module"
  fi
done

export RYOKU_DRYRUN=1
export RYOKU_DRYRUN_DEMO_DISK=1 # the bridge adds "Demo drive" (/dev/demo0) with Windows on it
export RYOKU_BACKEND=$mock
export RYOKU_REPO=$repo
export SHINKIGEN_BRIDGE=$tmp/ryoku-tui
export SHINKIGEN_DEV=1
export SHINKIGEN_REPO=$repo
export LITHIC_MODE=dark
export LITHIC_DESIGN=lithic
export QML_IMPORT_PATH=$tmp/qml
export QML2_IMPORT_PATH=$tmp/qml
unset QT_QPA_PLATFORM CI NO_COLOR QS_CONFIG_NAME QS_CONFIG_PATH QS_MANIFEST
if ((windowed)); then export SHINKIGEN_WINDOWED=1; fi
if [[ -n $fail_at ]]; then export MOCK_FAIL_AT=$fail_at; fi
if [[ -n $speed ]]; then export MOCK_SPEED=$speed; fi
if [[ -n $release ]]; then
  export SHINKIGEN_VERSION=$release_version SHINKIGEN_CODENAME=$release_codename
else
  unset SHINKIGEN_VERSION SHINKIGEN_CODENAME   # read the checkout's VERSION and CODENAME
fi

# every dry run starts at the beginning; answers saved by an earlier run would resume it
# (within this run they still carry a keyboard relaunch over)
rm -f "${XDG_RUNTIME_DIR:-/tmp}/shinkigen-answers.json"

echo "shinkigen: dry run, no disk is touched. Ctrl+Q quits."

# like the ISO session: exit 75 means the keyboard layout changed, so relaunch.
while true; do
  rc=0
  if ((use_cage)); then
    cage -- qs -p "$gui" || rc=$?
  else
    qs -p "$gui" || rc=$?
  fi
  ((rc == 75)) || exit "$rc"
  echo "shinkigen: keyboard changed, relaunching"
done
