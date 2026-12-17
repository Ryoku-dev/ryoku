#!/usr/bin/env bash
# The online installer hands the large packages to ryoget
# (installation/backend/lib/universal.sh: ryoku_universal_prefetch): the base set
# before pacstrap, the desktop set in the background while pacstrap unpacks.
# pacman finds a cached package only by its exact file name, so every fetched
# file must land in the target cache under its URL's name, small packages stay
# with pacman, each pass takes only its own set, and no staging folder or daemon
# may be left behind.
set -euo pipefail

here="$(cd "$(dirname "$0")" && pwd)"
root="$here/.."
fail() { echo "FAIL: $1" >&2; exit 1; }

for tool in jq python3; do
  command -v "$tool" >/dev/null 2>&1 || { echo "install-prefetch: SKIP (no $tool)"; exit 0; }
done
tmp=$(mktemp -d)
server=""
cleanup() {
  [[ -z $server ]] || kill "$server" 2>/dev/null || true
  rm -rf --one-file-system -- "${tmp:?}"
}
trap cleanup EXIT

# build the ryoget this tree ships, as the ISO build does
command -v go >/dev/null 2>&1 || { echo "install-prefetch: SKIP (no go to build ryoget)"; exit 0; }
mkdir -p "$tmp/bin"
(cd "$root/ryoku/shell/ryoget" && CGO_ENABLED=0 go build -mod=vendor -trimpath \
  -tags nosqlite,purego_utp -o "$tmp/bin/ryoget" .) || fail "ryoget does not build"

mkdir -p "$tmp/www/core" "$tmp/target"
big=linux-firmware-1:20261124-1-any.pkg.tar.zst
small=less-1:692-1-x86_64.pkg.tar.zst
desk=ryoku-desktop-1:2.0.0-1-any.pkg.tar.zst
head -c $((9 * 1024 * 1024)) /dev/urandom >"$tmp/www/core/$big"
head -c 4096 /dev/urandom >"$tmp/www/core/$small"
head -c $((9 * 1024 * 1024)) /dev/urandom >"$tmp/www/core/$desk"
port=$(python3 -c 'import socket; s=socket.socket(); s.bind(("127.0.0.1", 0)); print(s.getsockname()[1])')
python3 -m http.server "$port" --bind 127.0.0.1 --directory "$tmp/www" >/dev/null 2>&1 &
server=$!
for _ in {1..50}; do
  curl -fsI "http://127.0.0.1:$port/core/$small" >/dev/null 2>&1 && break
  sleep 0.1
done

# the preflight's '%n %v %s %l' resolve output, warnings included
cat >"$tmp/list" <<EOF
warning: some pacman warning line
linux-firmware 1:20261124-1 $((9 * 1024 * 1024)) http://127.0.0.1:$port/core/$big
less 1:692-1 4096 http://127.0.0.1:$port/core/$small
ryoku-desktop 1:2.0.0-1 $((9 * 1024 * 1024)) http://127.0.0.1:$port/core/$desk
EOF
printf 'linux-firmware\nless\n' >"$tmp/list.base"

(
  # shellcheck disable=SC2059,SC2329  # the installer's printf-style log
  log() { printf '%s\n' "$(printf "$@")"; }
  # shellcheck source=../installation/backend/lib/universal.sh
  source "$root/installation/backend/lib/universal.sh"
  PATH="$tmp/bin:$PATH" RYOKU_PREFETCH_LIST="$tmp/list" RYOKU_PREFETCH_ROOT="$tmp/target" \
    RYOKU_PREFETCH_HOME="$tmp/home" ryoku_universal_prefetch base
  [[ ! -e $tmp/target/var/cache/pacman/pkg/$desk ]] || fail "the base pass fetched a desktop package"
  export RYOKU_PREFETCH_LIST="$tmp/list" RYOKU_PREFETCH_ROOT="$tmp/target" RYOKU_PREFETCH_HOME="$tmp/home"
  PATH="$tmp/bin:$PATH"
  ryoku_universal_prefetch_start
  [[ -n $RYOKU_PREFETCH_PID ]] || fail "the desktop pass did not go to the background"
  ryoku_universal_prefetch_wait
) || fail "the prefetch failed the install"

cache="$tmp/target/var/cache/pacman/pkg"
cmp -s "$tmp/www/core/$big" "$cache/$big" \
  || fail "the large package is not in the cache under its pacman file name: $(ls -A "$cache")"
cmp -s "$tmp/www/core/$desk" "$cache/$desk" \
  || fail "the background pass did not leave the desktop package in the cache: $(ls -A "$cache")"
[[ ! -e $cache/$small ]] || fail "a package under 8 MiB went through ryoget instead of pacman"
[[ -z $(compgen -G "$tmp/target/var/cache/pacman/ryoget*") ]] || fail "a ryoget staging folder was left behind"
[[ -z $(compgen -G "$tmp/home*") ]] || fail "a private ryoget home was left behind"
sleep 0.3
for pid in $(pgrep -x ryoget || true); do
  ! grep -qzx "HOME=$tmp/home" "/proc/$pid/environ" 2>/dev/null \
    || fail "the private ryoget daemon is still running (pid $pid)"
done

# The first online ISO shipped ryoget without its execute bit: every ryoget call
# failed, the EXIT trap's kill of the daemon that never started failed too, and
# that status stopped the install at pacstrap. A ryoget that cannot run must
# leave the install going, and the ISO must ship it executable.
printf '#!/bin/sh\necho "ryoget: Permission denied" >&2\nexit 126\n' >"$tmp/bin/ryoget"
chmod +x "$tmp/bin/ryoget"
# errexit must stay live, as in ryoku-install: no `|| fail` around the call
set +e
(
  set -euo pipefail
  # shellcheck disable=SC2329  # called by the sourced library
  log() { :; }
  # shellcheck source=../installation/backend/lib/universal.sh
  source "$root/installation/backend/lib/universal.sh"
  PATH="$tmp/bin:$PATH" RYOKU_PREFETCH_LIST="$tmp/list" RYOKU_PREFETCH_ROOT="$tmp/target" \
    RYOKU_PREFETCH_HOME="$tmp/home" ryoku_universal_prefetch base
  : >"$tmp/went-on"
) 2>/dev/null
set -e
[[ -e $tmp/went-on ]] || fail "a ryoget that cannot run failed the install"
# only the online ISO has ryoget: a row in the shared profiledef.sh failed the
# offline builds with "Outside of valid path", so build.sh adds it to its copy
grep -qF 'file_permissions["/usr/bin/ryoget"]="0:0:755"' "$root/installation/iso/build.sh" \
  || fail "the online ISO does not ship ryoget executable (build.sh)"
! grep -qF '/usr/bin/ryoget' "$root/installation/iso/profiledef.sh" \
  || fail "profiledef.sh names ryoget, which the offline ISOs do not have"
grep -qE 'timed ryoku_universal_prefetch base \|\| true' "$root/installation/backend/ryoku-install" \
  || fail "ryoku-install lets a prefetch failure stop the install"
# the deploy must not start before the background desktop pass is done
awk '/ryoku_universal_prefetch_wait/ {w=NR} /timed ryoku_deploy/ {d=NR} END {exit !(w && w < d)}' \
  "$root/installation/backend/ryoku-install" || fail "ryoku-install deploys without waiting for the desktop prefetch"

echo "install-prefetch: OK"
