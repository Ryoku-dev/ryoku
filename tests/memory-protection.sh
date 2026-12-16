#!/usr/bin/env bash
# The out-of-memory rules in system/memory: every key is one systemd knows, the
# desktop package installs each file where systemd reads it, and both the
# installer and updates turn systemd-oomd on. A typo here fails silently on a
# user's machine (systemd logs "Unknown key" and ignores it).
set -euo pipefail
root=$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)
mem=$root/system/memory
payload=$root/release/packages/ryoku-desktop/payload.sh
fail() { printf 'memory-protection: FAIL: %s\n' "$*" >&2; exit 1; }
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT

# file : unit it is a drop-in for : user or system manager
drops=(
  app.slice.conf:app.slice:user
  session.slice.conf:session.slice:user
  user-memory-low.conf:user.slice:system
  user-memory-low.conf:user-1000.slice:system
  user-service-memory-low.conf:user@1000.service:system
)
if command -v systemd-analyze >/dev/null; then
  for entry in "${drops[@]}"; do
    IFS=: read -r file unit scope <<<"$entry"
    dir=$tmp/$scope-${unit//@/_}
    mkdir -p "$dir/$unit.d"
    case $unit in
      *.slice) printf '[Unit]\nDescription=fixture\n' >"$dir/$unit" ;;
      *) printf '[Service]\nExecStart=/bin/true\n' >"$dir/$unit" ;;
    esac
    cp "$mem/$file" "$dir/$unit.d/10-ryoku.conf"
    out=$(SYSTEMD_UNIT_PATH=$dir: systemd-analyze verify "--$scope" "$dir/$unit" 2>&1 || true)
    ! grep -q 'Unknown key\|Failed to parse' <<<"$out" || fail "$file: $out"
  done
else
  echo 'memory-protection: systemd-analyze missing, key check skipped'
fi

# shellcheck disable=SC2016  # literal text in payload.sh
for path in \
  oomd.conf.d/10-ryoku.conf user/app.slice.d/10-ryoku-oomd.conf \
  user/session.slice.d/10-ryoku-memory.conf 'system/$unit_dir/10-ryoku-memory.conf' \
  'system/user@.service.d/10-ryoku-memory.conf'; do
  grep -qF "usr/lib/systemd/$path" "$payload" || fail "the desktop package does not install $path"
done
grep -qx $'oomd\tsystem\tenable-once\tsystemd-oomd.service\t-\tpreserve:/var/lib/ryoku/oomd-enabled' \
  "$root/system/services/manifest.tsv" || fail 'updates do not turn systemd-oomd on'
grep -q 'systemctl enable .*systemd-oomd.service' "$root/installation/backend/lib/bootloader.sh" ||
  fail 'the installer does not turn systemd-oomd on'
grep -q 'ManagedOOMMemoryPressure=kill' "$mem/app.slice.conf" || fail 'apps are not killable'
! grep -q 'ManagedOOMSwap' "$mem"/*.conf || fail 'swap-based kills hit idle apps, not the culprit'
echo 'memory-protection: PASS'
