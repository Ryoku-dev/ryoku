#!/usr/bin/env bash
# A checkout deploy lays files in /usr that a Ryoku package ships later. pacman
# refuses an unowned copy ("exists in filesystem") before any package hook runs,
# so every such path must be covered by the --overwrite glob, and on a box with
# ryoku-desktop installed deploy.sh must leave it to the package (#1151).
set -euo pipefail
root=$(cd "$(dirname "$0")/.." && pwd)
fail() { echo "deploy-unowned-paths: $*" >&2; exit 1; }

glob=$(sed -n '/^const RyokuOverwriteGlob = /,/^$/p' "$root/ryoku/cli/internal/updater/update.go" |
  grep -o '"[^"]*"' | tr -d '"' | tr -d '\n')
rovw=$(grep -o "_rovw='[^']*'" "$root/ryoku/shell/deploy.sh" | sed "s/^_rovw='//; s/'$//")
[[ -n $glob && $glob == "$rovw" ]] || fail "deploy.sh _rovw differs from updater.RyokuOverwriteGlob"
IFS=, read -ra globs <<<"$glob"

# Every /usr or /etc destination either deploy script writes, with variables
# reduced to VAR. A continued line is joined first.
dests() {
  # shellcheck disable=SC2016 # the $ patterns are literal shell text
  sed -e ':a' -e '/\\$/N; s/\\\n//; ta' "$@" |
    grep -E '^\s*(_priv_install|_priv_link|_desktop_install|_desktop_link|sudo (install|cp|ln)|install|ln|cp) ' |
    sed -E 's/"//g; s/\$\{[^}]*\}/VAR/g; s/\$\([^)]*\)/VAR/g; s|\$libdir/|/usr/lib/ryoku/dictation/|g; s/\$(destdir|stage)\//\//g; s/\$[A-Za-z_]+/VAR/g' |
    grep -oE '(^|\s)/(usr|etc)/[^ ]+' | sed -E 's/^\s+//' | sort -u
}
mapfile -t paths < <(dests "$root/ryoku/shell/deploy.sh" "$root/ryoku/dictation/deploy.sh" \
  "$root/release/packages/ryoku-dictation/payload.sh")
((${#paths[@]} > 40)) || fail "found only ${#paths[@]} deploy destinations; the parser broke"

# Never laid on a pacman box: the Void and Fedora tables and runit's tree.
only_elsewhere='^(/usr/share/ryoku/packages/(void|fedora)\.tsv|/etc/elogind/.*|/etc/sv/.*|/etc/profile\.d/ryoku-environment-d\.sh|/usr/lib/ryoku/runit/.*)$'
matches() { # path: covered by a glob entry, with * kept inside one directory as Go's filepath.Match does
  local g re
  for g in "${globs[@]}"; do
    re=$(printf '%s' "$g" | sed -E 's/[.]/\\./g; s/\*/[^\/]*/g')
    [[ $1 =~ ^${re}$ ]] && return 0
  done
  return 1
}
for p in "${paths[@]}"; do
  [[ $p =~ $only_elsewhere ]] && continue
  matches "$p" || fail "deploy writes $p but the --overwrite glob does not cover it"
done
# The ISO installer seeds the console-keys hook on offline installs.
matches /usr/lib/initcpio/hooks/ryoku-console-keys || fail "glob misses the installer's initcpio hook"

# deploy.sh lays each packaged path only once the installed ryoku-desktop owns
# it. ryoku-host belongs to the ryoku package, which a checkout box keeps.
raw=$(sed -e ':a' -e '/\\$/N; s/\\\n//; ta' "$root/ryoku/shell/deploy.sh" |
  grep -E '^\s*(_priv_install|_priv_link|sudo (install|cp|ln)) ' | grep -E ' "?/(usr|etc)/' |
  grep -vE '/usr/bin/ryoku-host |/usr/share/ryoku/(services|packages/(void|fedora))\.tsv|/etc/(elogind|sv)/|/usr/lib/ryoku/runit/|/etc/profile\.d/ryoku-environment-d' || true)
[[ -z $raw ]] || fail "deploy.sh writes a packaged path without the ownership guard: $raw"
echo "deploy-unowned-paths: static ok (${#paths[@]} destinations)"

# pacman's own check: a 1.1.0 box carrying unowned copies of every path takes
# the 2.0 packages with the glob. Needs pacman and root (CI runs it in Arch's
# container; locally `unshare -r` gives a fake root).
if ! command -v pacman >/dev/null || ! command -v bsdtar >/dev/null; then
  echo "deploy-unowned-paths: no pacman; transaction skipped"; exit 0
fi
((EUID == 0)) || { echo "deploy-unowned-paths: not root; transaction skipped (try unshare -r)"; exit 0; }
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
seeded=() # the VAR placeholders stand in for one real file name each
for p in "${paths[@]}" /usr/lib/initcpio/hooks/ryoku-console-keys /usr/lib/ryoku/dictation/libggml.so.0; do
  [[ $p =~ $only_elsewhere || $p == */ ]] && continue
  seeded+=("${p//VAR/ryoku-x}")
done
islink() { [[ $1 == *.wants/* || $1 == *.so* ]]; }
pkg() { # name version paths...
  local name=$1 ver=$2 d=$work/build-$1-$2; shift 2
  mkdir -p "$d"
  for p in "$@"; do
    mkdir -p "$d${p%/*}"
    if islink "$p"; then ln -s target "$d$p"; else echo "$name" >"$d$p"; fi
  done
  printf 'pkgname = %s\npkgver = %s\narch = any\nsize = 1\n' "$name" "$ver" >"$d/.PKGINFO"
  local top=(usr)
  [[ -d $d/etc ]] && top+=(etc)
  (cd "$d" && bsdtar -cf "$work/$name-$ver.pkg.tar" .PKGINFO "${top[@]}")
}
pkg ryoku-desktop 1:1.1.0-1 /usr/share/ryoku/old
pkg ryoku-desktop 1:2.0.2-1 "${seeded[@]}"
mkdir -p "$work"/{root,db/local,cache}
echo 9 >"$work/db/local/ALPM_DB_VERSION"
printf '[options]\nArchitecture = auto\nSigLevel = Never\n' >"$work/pacman.conf"
P=(pacman --config "$work/pacman.conf" --root "$work/root" --dbpath "$work/db" --cachedir "$work/cache"
  --logfile /dev/null --noconfirm --disable-sandbox --noscriptlet --nodeps)
"${P[@]}" -U "$work/ryoku-desktop-1:1.1.0-1.pkg.tar" >/dev/null 2>&1 || fail "could not install the 1.1.0 fixture"
for p in "${seeded[@]}"; do
  mkdir -p "$work/root${p%/*}"
  if islink "$p"; then ln -s seeded "$work/root$p"; else echo seeded >"$work/root$p"; fi
done
if "${P[@]}" -U "$work/ryoku-desktop-1:2.0.2-1.pkg.tar" >/dev/null 2>&1; then
  fail "a plain upgrade took the seeded copies; the fixture no longer models the conflict"
fi
# pacman matches --overwrite against the path under --root
rooted=$(printf "$work/root%s," "${globs[@]}")
"${P[@]}" -U --overwrite "${rooted%,}" "$work/ryoku-desktop-1:2.0.2-1.pkg.tar" >"$work/out" 2>&1 ||
  fail "the upgrade still aborts with the glob: $(grep 'exists in filesystem' "$work/out" | sed 's/.*: //' | tr '\n' ' ')"
echo "deploy-unowned-paths: transaction ok (${#seeded[@]} seeded paths adopted)"
