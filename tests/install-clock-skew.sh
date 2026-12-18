#!/usr/bin/env bash
# fixture test for ryoku_fix_clock_skew (installation/backend/lib/network.sh) and
# its wiring into ryoku_ensure_mirrors: a dead CMOS battery leaves the clock
# years off, TLS then rejects every cert (not yet valid / expired) and pacman
# signatures fail. the helper reads the server's own clock over an UNVERIFIED
# connection (curl -k) and, only when ours is off by more than a day, sets it
# from the Date header so the caller can re-probe. curl is mocked and `date -s`
# is intercepted to a no-op, so no real clock is touched and no network is hit.
# the mocks are single-quoted on purpose: they are shell snippets eval'd in a
# subshell and must not expand here.
# shellcheck disable=SC2016
set -euo pipefail

here="$(cd "$(dirname "$0")" && pwd)"
root="$here/.."
fail() { echo "FAIL: $1" >&2; exit 1; }

# a curl mock that serves $HDR as the Date header, plus a `date` mock that
# intercepts `date -s` (the clock set) to a printed no-op while letting the real
# date parse/format calls through. shared by the unit and the wiring harness.
mocks='
curl() {
  case "${1:-}" in
    -ksI|-fsSI) : ;;
  esac
  if [[ -n ${HDR+x} ]]; then
    printf "HTTP/1.1 200 OK\r\nServer: test\r\n"
    [[ -n $HDR ]] && printf "Date: %s\r\n" "$HDR"
    printf "\r\n"
  fi
}
date() { if [[ ${1:-} == -s ]]; then echo "CLOCK-SET: $2"; return 0; fi; command date "$@"; }
'

# run_skew <date-header>: call ryoku_fix_clock_skew with curl serving that Date
# header. leaves the log+stderr in $out and the exit code in $rc. rc=0 means it
# judged the skew > 24h and set the clock.
run_skew() {
  rc=0
  out="$(ROOT="$root" HDR="$1" MOCKS="$mocks" bash -c '
    source "$ROOT/installation/backend/lib/common.sh"
    source "$ROOT/installation/backend/lib/network.sh"
    eval "$MOCKS"
    set -euo pipefail
    ryoku_fix_clock_skew https://fake.invalid/probe
  ' 2>&1)" || rc=$?
}

# --- clock > 24h off: set it from the Date header, return 0 --------------------
run_skew "Sat, 01 Jan 2000 00:00:00 GMT"
[[ $rc -eq 0 ]] || fail "a clock years off must be judged skewed (rc=$rc): $out"
grep -qF 'clock skew' <<<"$out" || fail "did not announce the clock skew heal"
grep -qF 'CLOCK-SET: Sat, 01 Jan 2000 00:00:00 GMT' <<<"$out" || fail "did not set the clock from the server Date header"

# --- clock within 24h: no clock set, return non-zero --------------------------
run_skew "$(date -u '+%a, %d %b %Y %H:%M:%S GMT')"
[[ $rc -ne 0 ]] || fail "a clock already close must not be adjusted (rc=$rc)"
grep -qF 'CLOCK-SET' <<<"$out" && fail "set the clock when the skew was under a day"
grep -qF 'clock skew' <<<"$out" && fail "announced a heal when the skew was under a day"

# --- unparseable Date header: no-op, return non-zero --------------------------
run_skew "definitely not a date"
[[ $rc -ne 0 ]] || fail "an unparseable Date header must be a no-op (rc=$rc)"
grep -qF 'CLOCK-SET' <<<"$out" && fail "set the clock from an unparseable Date header"

# --- absent Date header: no-op, return non-zero -------------------------------
run_skew ""
[[ $rc -ne 0 ]] || fail "a missing Date header must be a no-op (rc=$rc)"
grep -qF 'CLOCK-SET' <<<"$out" && fail "set the clock with no Date header at all"

# --- wiring: a TLS/reach failure heals the clock, then the mirror re-probe wins -
# ryoku_ensure_mirrors' first reach probe fails; the skew heal sets the clock;
# the second reach probe (the re-probe) succeeds, so the install proceeds.
rc=0
out="$(ROOT="$root" HDR="Sat, 01 Jan 2000 00:00:00 GMT" MOCKS="$mocks" bash -c '
  source "$ROOT/installation/backend/lib/common.sh"
  source "$ROOT/installation/backend/lib/network.sh"
  export RYOKU_MIRROR_PROBE_URLS="https://fake.invalid/core.db"
  export RYOKU_ONLINE=1
  n=0
  curl() {
    case "${1:-}" in
      -fsSI) n=$((n+1)); (( n >= 2 )) && return 0 || return 1 ;;
      -ksI)  printf "HTTP/1.1 200 OK\r\nDate: %s\r\n\r\n" "$HDR" ;;
    esac
  }
  date() { if [[ ${1:-} == -s ]]; then echo "CLOCK-SET: $2"; return 0; fi; command date "$@"; }
  set -euo pipefail
  ryoku_ensure_mirrors
' 2>&1)" || rc=$?
[[ $rc -eq 0 ]] || fail "the mirror re-probe after the clock heal must succeed (rc=$rc): $out"
grep -qF 'clock skew' <<<"$out" || fail "wiring did not heal the clock on the reach failure"
grep -qF 'CLOCK-SET' <<<"$out" || fail "wiring did not set the clock before the re-probe"
grep -qF 'reachable' <<<"$out" || fail "the re-probe after the heal did not report the mirrors reachable"

# --- live keyring made while the clock ran ahead ------------------------------
# pacman-init builds the live keyring at boot. A hardware clock kept in local
# time (a Windows dual boot) is hours ahead then, timesyncd steps it back, and
# gpg refuses to sign with the master key "created in the future", so
# pacman-key --populate ryoku died at preflight. Real gpg on a throwaway
# keyring; pacman-key is a thin stand-in for the three calls the installer makes.
command -v gpg >/dev/null || fail "gpg is needed for the keyring check"
kr="$(mktemp -d)"
trap 'gpgconf --homedir "$kr/live" --kill all 2>/dev/null; gpgconf --homedir "$kr/rel" --kill all 2>/dev/null; rm -rf "$kr"' EXIT
mkdir -m 700 "$kr/live" "$kr/rel"
gpg --homedir "$kr/rel" --batch --passphrase '' --quick-gen-key 'Release <rel@test>' ed25519 sign never 2>/dev/null
gpg --homedir "$kr/rel" --armor --export >"$kr/rel.asc"
fpr="$(gpg --homedir "$kr/rel" --with-colons --list-keys 2>/dev/null | awk -F: '$1 == "fpr" { print $10; exit }')"
keymocks='
pacman-key() {
  local g=$RYOKU_LIVE_GNUPG
  case $1 in
    --init) gpg --homedir "$g" --batch --passphrase "" ${AHEAD:+--faked-system-time "$AHEAD!"} \
              --quick-gen-key "Pacman Keyring Master Key <pacman@localhost>" ed25519 sign never 2>/dev/null ;;
    --populate) gpg --homedir "$g" --batch --quiet --import "$KR/rel.asc" 2>/dev/null &&
                printf "y\ny\n" | gpg --homedir "$g" --command-fd 0 --batch --quiet --lsign-key "$FPR" 2>/dev/null ;;
    --list-keys) gpg --homedir "$g" --batch --list-keys 2>/dev/null ;;
  esac
}
systemctl() { :; }
'
# boot: the clock is 19016s (IST, minus the minutes to the install) ahead
RYOKU_LIVE_GNUPG="$kr/live" KR="$kr" FPR="$fpr" AHEAD=$(($(date +%s) + 19016)) \
  bash -c "$keymocks pacman-key --init" || fail "could not build the ahead-of-time keyring fixture"
if RYOKU_LIVE_GNUPG="$kr/live" KR="$kr" FPR="$fpr" bash -c "$keymocks pacman-key --populate"; then
  fail "fixture: gpg signed with a master key from the future, so the fixture does not reproduce the bug"
fi
rc=0
out="$(ROOT="$root" RYOKU_LIVE_GNUPG="$kr/live" KR="$kr" FPR="$fpr" MOCKS="$keymocks" bash -c '
  source "$ROOT/installation/backend/lib/common.sh"
  source "$ROOT/installation/backend/lib/pacstrap.sh"
  eval "$MOCKS"
  set -euo pipefail
  ryoku_ensure_keyring
  pacman-key --populate || { echo "POPULATE-FAILED"; exit 1; }
' 2>&1)" || rc=$?
[[ $rc -eq 0 ]] || fail "a keyring made while the clock ran ahead must be rebuilt so populate works (rc=$rc): $out"
grep -qF 'system clock was ahead' <<<"$out" || fail "the keyring rebuild did not say the clock was the cause: $out"

# a healthy keyring is left alone: no rebuild, no second master key
rc=0
out="$(ROOT="$root" RYOKU_LIVE_GNUPG="$kr/live" KR="$kr" FPR="$fpr" MOCKS="$keymocks" bash -c '
  source "$ROOT/installation/backend/lib/common.sh"
  source "$ROOT/installation/backend/lib/pacstrap.sh"
  eval "$MOCKS"
  set -euo pipefail
  ryoku_ensure_keyring
' 2>&1)" || rc=$?
[[ $rc -eq 0 ]] || fail "a healthy keyring must pass (rc=$rc): $out"
grep -qF 'rebuilding' <<<"$out" && fail "rebuilt a keyring whose master key is not from the future"

# the clock moved back after the preflight check: the failure names the clock
mkdir -m 700 "$kr/late"
RYOKU_LIVE_GNUPG="$kr/late" KR="$kr" FPR="$fpr" AHEAD=$(($(date +%s) + 19016)) \
  bash -c "$keymocks pacman-key --init" || fail "could not build the second ahead-of-time keyring"
rc=0
out="$(ROOT="$root" RYOKU_REPO="$root" RYOKU_LIVE_GNUPG="$kr/late" RYOKU_LIVE_KEYRINGS="$kr/keyrings" \
  KR="$kr" FPR="$fpr" MOCKS="$keymocks" bash -c '
  source "$ROOT/installation/backend/lib/common.sh"
  source "$ROOT/installation/backend/lib/deploy.sh"
  source "$ROOT/installation/backend/lib/pacstrap.sh"
  eval "$MOCKS"
  set -euo pipefail
  ryoku_live_trust_ryoku
' 2>&1)" || rc=$?
gpgconf --homedir "$kr/late" --kill all 2>/dev/null || true
[[ $rc -ne 0 ]] || fail "populate with a master key from the future must fail: $out"
grep -qF 'system clock moved back' <<<"$out" || fail "the trust failure did not name the clock: $out"

# --- the new system's keyring, made while the clock ran ahead -----------------
# an offline install has no network to set the clock right, so pacstrap -K dated
# the target's master key hours ahead. On the installed system, once the clock
# was right, gpg would not sign with it and keyring updates could not trust new
# keys. ryoku_target_keyring makes that key a day old; here the install's clock
# is 19016s ahead and the trust step then runs on the right time.
rc=0
out="$(ROOT="$root" RYOKU_TARGET_GNUPG="$kr/target" bash -c '
  source "$ROOT/installation/backend/lib/common.sh"
  source "$ROOT/installation/backend/lib/pacstrap.sh"
  date() { echo $(($(command date +%s) + 19016)); }
  pacman-key() {
    [[ $1 == --gpgdir && $3 == --init ]] && gpg --homedir "$2" --batch --passphrase "" \
      --quick-gen-key "Pacman Keyring Master Key <pacman@localhost>" ed25519 sign never
  }
  set -euo pipefail
  ryoku_target_keyring
' 2>&1)" || rc=$?
[[ $rc -eq 0 ]] || fail "ryoku_target_keyring failed (rc=$rc): $out"
grep -q faked-system-time "$kr/target/gpg.conf" && fail "the target keyring kept the faked clock in gpg.conf"
gpg --homedir "$kr/target" --batch --quiet --import "$kr/rel.asc" 2>/dev/null
printf 'y\ny\n' | gpg --homedir "$kr/target" --command-fd 0 --batch --quiet --lsign-key "$fpr" 2>/dev/null ||
  fail "the new system's keyring cannot trust a key once the clock is right: its master key is from the future"
gpgconf --homedir "$kr/target" --kill all 2>/dev/null || true

echo "install-clock-skew: all checks passed"
