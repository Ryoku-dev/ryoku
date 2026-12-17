#!/usr/bin/env bash
# The Arch offline ISO ships the common system prebuilt (installation/iso/
# offline-image.sh) and drops the package files it holds from the [offline]
# repo. This builds an image from a fake repo for real, with pacstrap as root:
# the image must hold the default choices and not the others, keep hard links
# whole across its parts, leave /boot and the per-machine files out, take
# exactly its own files out of the repo, and unpack in parallel into the same
# tree (lib/offline.sh: ryoku_image_unpack). The installer's repo check
# (ryoku_offline_sizes) must accept the files it took and still catch any
# other missing one.
set -euo pipefail

here="$(cd "$(dirname "$0")" && pwd)"
root="$here/.."
fail() { echo "FAIL: $1" >&2; exit 1; }

# the image's desktop set must be what the installer would install with Hyprland
desktop=$(
  RYOKU_COMPOSITOR=hyprland RYOKU_FILE_MANAGER=x RYOKU_REPO=/nonexistent bash -c '
    log() { :; }; die() { exit 1; }
    declare -A RYOKU_CHOICE_PACKAGES=()
    source "$1/installation/backend/lib/common.sh"
    source "$1/installation/backend/lib/deploy.sh"
    ryoku_desktop_packages pkgs preflight
    printf "%s " "${pkgs[@]}"' _ "$root"
)
grep -qF "pkgs+=(${desktop% })" "$root/installation/iso/offline-image.sh" \
  || fail "offline-image.sh's desktop set differs from ryoku_desktop_packages: ${desktop% }"

for tool in pacstrap repo-add bsdtar; do
  command -v "$tool" >/dev/null 2>&1 || { echo "offline-image: SKIP (no $tool)"; exit 0; }
done
sudo -n true 2>/dev/null || { echo "offline-image: SKIP (needs passwordless sudo for pacstrap)"; exit 0; }

tmp=$(mktemp -d)
trap 'rm -rf --one-file-system -- "${tmp:?}"' EXIT
repo=$tmp/offline/repo
tree=$tmp/tree
mkdir -p "$repo" "$tree/system/packages" "$tree/installation/backend"
ln -s "$root/installation/backend/lib" "$tree/installation/backend/lib"
ln -s "$root/installation/installerplan" "$tree/installation/installerplan"
# firefox is the default browser, chromium the choice not taken
printf 'fake-base\nfirefox\nchromium\n' >"$tree/system/packages/base.packages"
: >"$tree/system/packages/dev.packages"

# mkpkg NAME [DEPENDS...]: a minimal package with one file under /usr/share/fake
mkpkg() {
  local name=$1 d=$tmp/src/$1
  shift
  mkdir -p "$d/usr/share/fake"
  printf '%s\n' "$name" >"$d/usr/share/fake/$name"
  {
    printf 'pkgname = %s\npkgbase = %s\npkgver = 1-1\npkgdesc = fake\n' "$name" "$name"
    printf 'builddate = 1\npackager = test\nsize = 10\narch = any\nlicense = MIT\n'
    local dep
    for dep in "$@"; do printf 'depend = %s\n' "$dep"; done
  } >"$d/.PKGINFO"
  (cd "$d" && bsdtar --zstd -cf "$repo/$name-1-1-any.pkg.tar.zst" .PKGINFO usr)
}
mkdir -p "$tmp/src/fake-base/usr/share/fake"
printf 'linked\n' >"$tmp/src/fake-base/usr/share/fake/one"
ln "$tmp/src/fake-base/usr/share/fake/one" "$tmp/src/fake-base/usr/share/fake/two"
mkpkg fake-base
mkpkg firefox
mkpkg chromium
mkpkg fake-lib
mkpkg ryoku-keyring
mkpkg ryoku-desktop fake-lib
for p in ${desktop% }; do [[ -e $repo/$p-1-1-any.pkg.tar.zst ]] || mkpkg "$p"; done
mkpkg fake-driver # not in the image: a hardware package stays in the repo
repo-add -q "$repo/offline.db.tar.zst" "$repo"/*.pkg.tar.zst

sudo -n env RYOKU_IMAGE_WORK="$tmp" bash "$root/installation/iso/offline-image.sh" "$tree" "$repo" >/dev/null \
  || fail "offline-image.sh failed"
sudo -n chown -R "$(id -u):$(id -g)" "$tmp/offline"

out=$tmp/offline
[[ -s $out/image/0.tar.zst ]] || fail "no image/0.tar.zst"
listing=$(for p in "$out"/image/*.tar.zst; do zstd -dcq "$p" | bsdtar -tf -; done)
for want in ./usr/share/fake/ryoku-desktop ./usr/share/fake/fake-lib ./usr/share/fake/firefox \
  ./var/lib/pacman/local/ryoku-desktop-1-1/desc; do
  grep -qxF "$want" <<<"$listing" || fail "the image lacks $want"
done
! grep -qE '^\./(boot|etc/machine-id|etc/pacman\.d/gnupg)(/|$)' <<<"$listing" \
  || fail "the image carries /boot or a per-machine file"
! grep -qxF ./usr/share/fake/fake-driver <<<"$listing" || fail "the image installed a package outside its set"
! grep -qxF ./usr/share/fake/chromium <<<"$listing" || fail "the image carries a choice the defaults do not take"
[[ $(grep -cxF ./usr/share/fake/one <<<"$listing") -eq 1 ]] || fail "a file landed in more than one part"
grep -qxF ./usr/share/fake/two < <(zstd -dcq "$out/image/0.tar.zst" | bsdtar -tf -) \
  || fail "a hard-linked file is not in part 0"

mapfile -t left < <(cd "$repo" && ls -- *.pkg.tar.zst)
[[ ${left[*]} == "chromium-1-1-any.pkg.tar.zst fake-driver-1-1-any.pkg.tar.zst" ]] \
  || fail "the repo kept the wrong files: ${left[*]}"
grep -qxF fake-lib-1-1-any.pkg.tar.zst "$out/image.files" || fail "image.files misses a dependency"
! grep -qF fake-driver "$out/image.files" || fail "image.files names a package the image lacks"

check() (
  # shellcheck disable=SC2329  # called by the sourced library
  log() { :; }
  # shellcheck source=../installation/backend/lib/offline.sh
  source "$root/installation/backend/lib/offline.sh"
  RYOKU_OFFLINE_REPO=$repo ryoku_offline_sizes
)
check || fail "the installer's repo check rejects the files the image replaced"

unpacked=$tmp/unpacked
mkdir "$unpacked"
(
  # shellcheck source=../installation/backend/lib/offline.sh
  source "$root/installation/backend/lib/offline.sh"
  ryoku_image_unpack "$out/image" "$unpacked"
) 2>/dev/null || fail "ryoku_image_unpack failed"
[[ $(<"$unpacked/usr/share/fake/ryoku-desktop") == ryoku-desktop ]] || fail "the unpacked tree lacks a package file"
[[ -f $unpacked/var/lib/pacman/local/fake-lib-1-1/desc ]] || fail "the unpacked tree lacks a pacman record"
[[ $unpacked/usr/share/fake/one -ef $unpacked/usr/share/fake/two ]] || fail "the unpack broke a hard link"
rm -f "$repo/fake-driver-1-1-any.pkg.tar.zst"
! check || fail "the installer's repo check missed a package that is really gone"

echo "offline-image: OK"
