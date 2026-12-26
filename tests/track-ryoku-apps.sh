#!/usr/bin/env bash
# A PC on the unstable track gets the track's Ryoku apps, not only the desktop
# the checkout builds. The older ryoku that starts an update never moved
# Ryofiles or Ryoni, so deploy.sh, which it runs from the new checkout, has to.
# Runs deploy.sh's own package section against stand-in tools.
set -euo pipefail
root=$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)
fail() { echo "FAIL: $*" >&2; exit 1; }
work=$(mktemp -d); trap 'rm -rf "$work"' EXIT
section=$(sed -n '/^# Packaged externals on a checkout box/,/^piece config /{/^piece config /!p}' "$root/ryoku/shell/deploy.sh")
[[ $section == *'apps update'* ]] || fail "deploy.sh's package section does not move the Ryoku apps"
mkdir -p "$work/bin" "$work/home"
for tool in ryoku ryoku-host; do
  printf '#!/bin/bash\necho "%s $*" >>"%s/calls"\n[[ "$*" != "repo channel" ]] || cat "%s/channel" 2>/dev/null\n[[ "$*" != "apps update" || ! -e "%s/broken" ]]\n' "$tool" "$work" "$work" "$work" >"$work/bin/$tool"
done
printf '#!/bin/bash\nexec "$@"\n' >"$work/bin/sudo"
printf '#!/bin/bash\n[[ $1 != -Q ]] || echo "$2 1-1"\n' >"$work/bin/pacman"
printf '#!/bin/bash\necho 0\n' >"$work/bin/vercmp"
chmod +x "$work"/bin/*

# run MANAGER CHANNEL [ENV...]: the section on a PC with that package manager
run() {
  local manager=$1 channel=$2; shift 2
  : >"$work/calls"
  # /etc/pacman.conf stays the machine's own: the copy below is what is read and written
  printf '[options]\n[ryoku]\nServer = https://repo.ryoku.dev/stable/$arch\n' >"$work/pacman.conf"
  env -i PATH="$work/bin:/usr/bin:/bin" HOME="$work/home" RYOKU_CHANNEL="$channel" "$@" \
    bash -c 'set -euo pipefail; say() { echo "$*"; }; bindir=$1 repo_root=$2 package_manager=$3; eval "$4"' _ \
    "$work/bin" "$root" "$manager" "${section//\/etc\/pacman.conf/$work/pacman.conf}" >"$work/out" 2>&1 ||
    { cat "$work/out"; fail "the package section failed on $manager"; }
}

run pacman unstable-dev
grep -q '/channels/testing/' "$work/pacman.conf" || fail "[ryoku] was not pointed at testing"
[[ $(tail -1 "$work/calls") == 'ryoku apps update' ]] || fail "an older ryoku's update leaves the apps behind: $(cat "$work/calls")"
run pacman unstable-dev RYOKU_UPDATE_APPS=1
! grep -q 'ryoku apps update' "$work/calls" || fail "a newer ryoku moves the apps itself; deploy.sh did it as well"

# apps that cannot move do not end the deploy
touch "$work/broken"; run pacman unstable-dev; rm "$work/broken"
grep -q 'the Ryoku apps stay as they are' "$work/out" || fail "nothing says that the apps stayed"

# Fedora: the switch points the RPM repository at the track and back. Without
# pacman on the PC, or the first branch would run.
rm "$work/bin/pacman"; section=${section//command -v pacman/false}
for case in 'unstable-dev stable testing' 'main testing stable'; do
  read -r channel now want <<<"$case"
  echo "$now" >"$work/channel"; run dnf "$channel"
  grep -qx "ryoku-host repo set-channel $want" "$work/calls" || fail "dnf on $channel stays on $now"
  [[ $(tail -1 "$work/calls") == 'ryoku apps update' ]] || fail "the apps were moved before the repository was pointed at $want"
done
echo testing >"$work/channel"; run dnf unstable-dev
! grep -q set-channel "$work/calls" || fail "dnf already on testing was pointed there again"
rm "$work/channel"; run dnf unstable-dev
! grep -q set-channel "$work/calls" || fail "a repository Ryoku does not publish was changed"
echo "track-ryoku-apps: ok"
