#!/usr/bin/env bash
# A v1 stable box can take v2. v1's own updater runs the transaction:
# `pacman -S --needed` over the installed packages the repo still serves. v1's
# Rashin and Wayfire variant pinned ryoku-desktop to its exact version, so v2
# must serve newer ones that pin nothing, or pacman refuses the whole upgrade.
# pacman resolves v1's transaction here against a repo made from v2's
# PKGBUILDs, without downloading anything.
set -euo pipefail
root=$(cd "$(dirname "$0")/.." && pwd)
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
fail() { echo "v1-stable-upgrade: $*" >&2; exit 1; }
command -v pacman >/dev/null || { echo "v1-stable-upgrade: no pacman; skipped"; exit 0; }

v1=1:1.1.0.r6233.g0bf1174 v2pkgver=2.0.0.r7700.gdeadbee
# entry <dir> <name> <version> <depends...> [-- <provides...>]: one desc record.
entry() {
  local dir=$1 name=$2 version=$3; shift 3
  local -a depends=() provides=()
  while (($#)); do [[ $1 == -- ]] && { shift; provides=("$@"); break; }; depends+=("$1"); shift; done
  mkdir -p "$dir/$name-$version"
  {
    printf '%%FILENAME%%\n%s-%s-any.pkg.tar.zst\n\n%%NAME%%\n%s\n\n%%VERSION%%\n%s\n\n%%ARCH%%\nany\n\n' "$name" "$version" "$name" "$version"
    if ((${#depends[@]})); then printf '%%DEPENDS%%\n'; printf '%s\n' "${depends[@]}"; echo; fi
    if ((${#provides[@]})); then printf '%%PROVIDES%%\n'; printf '%s\n' "${provides[@]}"; echo; fi
  } >"$dir/$name-$version/desc"
}

# v2's repo: the desktop base and every variant, from their PKGBUILDs. A
# dependency outside this set (a distro package) is left out.
repo=$work/repo-entries
names=(ryoku-desktop ryoku-desktop-hyprland ryoku-desktop-niri ryoku-desktop-umbriel ryoku-rashin ryoku-desktop-wayfire)
for name in "${names[@]}"; do
  [[ -f $root/release/packages/$name/PKGBUILD ]] || continue
  mapfile -t fields < <(RYOKU_PKGVER=$v2pkgver bash -c '
    source "$1" >/dev/null 2>&1
    echo "$epoch:$pkgver-$pkgrel"
    echo "${depends[*]:-}"
    echo "${provides[*]:-}"' _ "$root/release/packages/$name/PKGBUILD")
  deps=()
  for dep in ${fields[1]}; do
    case ${dep%%[<>=]*} in ryoku-desktop*) deps+=("$dep") ;; esac
  done
  entry "$repo" "$name" "${fields[0]}" "${deps[@]}" -- ${fields[2]}
done

pacman_dry() { # <dbpath> <targets...>
  local db=$1; shift
  pacman --config "$work/pacman.conf" --dbpath "$db" --root "$work/root" --logfile /dev/null \
    -S --print --needed --noconfirm "$@" 2>&1
}
mkdir -p "$work/root"
printf '[options]\nArchitecture = auto\nSigLevel = Never\n[ryoku]\nServer = file://%s/none\n' "$work" >"$work/pacman.conf"

# box <label> <repo entries dir> <installed spec...>: v1's transaction on that box.
box() {
  local label=$1 entries=$2; shift 2
  local db=$work/db-$label
  mkdir -p "$db/local" "$db/sync"
  echo 9 >"$db/local/ALPM_DB_VERSION"
  local spec
  for spec in "$@"; do eval "entry \"$db/local\" $spec"; done
  for dir in "$db/local"/*/; do printf '%%FILES%%\n' >"$dir/files"; done
  (cd "$entries" && bsdtar -czf "$db/sync/ryoku.db" -- *)
  local -a set=()
  for dir in "$db/local"/*/; do
    local name; name=$(sed -n '/^%NAME%$/{n;p;q}' "$dir/desc")
    compgen -G "$entries/$name-[0-9]*" >/dev/null && set+=("ryoku/$name")
  done
  pacman_dry "$db" "${set[@]}"
}

v1_base="ryoku-desktop $v1-5"
v1_hypr="ryoku-desktop-hyprland $v1-2 ryoku-desktop=$v1 -- ryoku-desktop-compositor"
v1_rashin="ryoku-rashin $v1-1 ryoku-desktop=$v1"
v1_wayfire="ryoku-desktop-wayfire $v1-1 ryoku-desktop=$v1 -- ryoku-desktop-compositor"

out=$(box rashin "$repo" "$v1_base" "$v1_hypr" "$v1_rashin") || fail "a v1 box with Rashin cannot take v2: $out"
out=$(box wayfire "$repo" "$v1_base" "$v1_wayfire") || fail "a v1 Wayfire box cannot take v2: $out"
grep -q 'ryoku-desktop-hyprland-' <<<"$out" || fail "a v1 Wayfire box takes v2 without a supported variant: $out"

# Without the transitional packages the same transaction fails: the check bites.
bare=$work/repo-bare
cp -a "$repo" "$bare"
rm -rf "$bare"/ryoku-rashin-* "$bare"/ryoku-desktop-wayfire-*
if out=$(box bare "$bare" "$v1_base" "$v1_hypr" "$v1_rashin"); then
  fail "the check passed a repo without the transitional packages"
fi
grep -q "breaks dependency 'ryoku-desktop=$v1' required by ryoku-rashin" <<<"$out" \
  || fail "the bare repo failed for another reason: $out"

echo "v1-stable-upgrade: v1 boxes with Rashin or Wayfire resolve the v2 upgrade"
