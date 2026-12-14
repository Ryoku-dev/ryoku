#!/usr/bin/env bash
# A window manager picked in Settings must be the session the greeter selects,
# once, without overriding a session chosen at a later login.
set -euo pipefail

repo=${RYOKU_PATH:-$(cd "$(dirname "$0")/.." && pwd)}
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
fail() { printf 'sddm-greeter-session: %s\n' "$*" >&2; exit 1; }

dir=/usr/share/wayland-sessions
mkdir -p "$tmp/bin" "$tmp/root$dir" "$tmp/sddm"
touch "$tmp/root$dir"/{one,two}.desktop
printf '#!/bin/sh\ncat "$STATE" >"$SEEN" 2>/dev/null\n' >"$tmp/bin/weston"
printf '#!/bin/sh\n' >"$tmp/bin/logger"
printf '#!/bin/sh\nexit 1\n' >"$tmp/bin/modetest"
chmod +x "$tmp/bin"/*

state=$tmp/sddm/state.conf
greet() {
  : >"$tmp/seen"
  PATH="$tmp/bin:$PATH" STATE=$state SEEN="$tmp/seen" TMPDIR="$tmp" \
    RYOKU_GREETER_ROOT="$tmp/root" RYOKU_GREETER_STATE_CONF=$state \
    RYOKU_GREETER_SESSION_FILE="$tmp/pick" RYOKU_GREETER_DRM_ROOT="$tmp/drm" \
    RYOKU_GREETER_RETRY_LIMIT=1 \
    "$repo/ryoku/lockscreen/sddm/ryoku-greeter" >/dev/null 2>&1 || true
}
expect() { [[ $(cat "$tmp/seen") == "$1" ]] || fail "$2: greeter saw [$(cat "$tmp/seen")]"; }

old="[Last]
Session=$dir/one.desktop
User=ryo"
new="[Last]
Session=$dir/two.desktop
User=ryo"

printf '%s\n' "$old" >"$state"; touch -d '1 hour ago' "$state"
printf '%s\n' "$dir/two.desktop" >"$tmp/pick"
greet; expect "$new" 'pick not selected'

# the user then signs in to the other session by hand
printf '%s\n' "$old" >"$state"; touch -d '1 hour' "$state"
greet; expect "$old" 'an old pick overrode a later login'

for bad in /tmp/wayland-sessions/evil.desktop "$dir/../evil.desktop" "$dir/gone.desktop" ''; do
  touch -d '1 hour ago' "$state"
  printf '%s\n' "$bad" >"$tmp/pick"
  greet; expect "$old" "accepted [$bad]"
done

rm "$state"; printf '%s\n' "$dir/two.desktop" >"$tmp/pick"
greet; expect "[Last]
Session=$dir/two.desktop" 'no state yet'

printf '[Last]\nUser=ryo\n\n[Other]\nSession=keep\n' >"$state"; touch -d '1 hour ago' "$state"
greet; grep -qx 'Session=keep' "$tmp/seen" && grep -qx "Session=$dir/two.desktop" "$tmp/seen" || fail 'section edit'

echo 'sddm-greeter-session: ok'
