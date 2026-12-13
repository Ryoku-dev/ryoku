#!/usr/bin/env bash
# Stage only the two static tools needed to install a glibc target from Arch.
set -euo pipefail

here=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)
[[ $# == 1 && -d $1 ]] || { echo "usage: $0 <staged live root>" >&2; exit 2; }
root=$(realpath "$1")
[[ $root != / ]] || { echo 'Refusing to stage XBPS on the running system.' >&2; exit 2; }
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT

# https://repo-default.voidlinux.org/static/sha256sums.txt
archive=xbps-static-static-0.60.4_1.x86_64-musl.tar.xz
sha256=603b3c55e9cabd5af79b461b929b14e1556a443c97b5714d188681c2172d9e28
if [[ -n ${RYOKU_XBPS_STATIC_ARCHIVE:-} ]]; then
  cp "$RYOKU_XBPS_STATIC_ARCHIVE" "$work/$archive"
else
  curl --proto '=https' --retry 3 --max-time 180 -fsSL \
    "https://repo-default.voidlinux.org/static/$archive" -o "$work/$archive"
fi
(cd "$work" && printf '%s  %s\n' "$sha256" "$archive" | sha256sum -c -)
tar -xJf "$work/$archive" -C "$work" ./usr/bin/xbps-{install,query}.static ./var/db/xbps/keys
for tool in xbps-install xbps-query; do
  install -Dm755 "$work/usr/bin/$tool.static" "$root/usr/local/bin/$tool"
  XBPS_ARCH=x86_64 "$root/usr/local/bin/$tool" -V
done
install -d "$root/var/db/xbps/keys"
install -m644 "$work"/var/db/xbps/keys/*.plist "$root/var/db/xbps/keys/"
bash "$here/universal-key.sh" "$root/usr/share/ryoku/void/iso/keys/universal"
