#!/usr/bin/env bash
# fixture test for D3: the bounded four-tier mirror resilience in
# installation/backend/lib/mirrors.sh (reflector -> mirror-status API -> shipped
# list, emergency mirrors always appended, install-time pacman.conf tuned) and
# the --needed retry across tiers in lib/pacstrap.sh. reflector, curl, and
# pacstrap are stubs and the mirrorlist + pacman.conf are temp files, so nothing
# here touches the system config or the network.
# the mocks and the $repo/$arch placeholders are single-quoted on purpose: they
# are shell snippets eval'd in a subshell, or literal mirrorlist syntax, and
# must not expand here.
# shellcheck disable=SC2016
set -euo pipefail

here="$(cd "$(dirname "$0")" && pwd)"
root="$here/.."
fail() { echo "FAIL: $1" >&2; exit 1; }

# the static list the ISO ships; every ranking case seeds the temp list with it.
shipped='# shipped
Server = https://shippedA.example/$repo/os/$arch
Server = https://shippedB.example/$repo/os/$arch'

# a realistic mirror-status payload for the tier-2 curl stub: two https mirrors
# fully synced (one low score = better, one high), one http (must be dropped),
# one https but only half-synced (must be dropped).
status_json='{"urls":[
  {"url":"https://t2low.example/archlinux/","protocol":"https","active":true,"completion_pct":1.0,"score":0.9},
  {"url":"https://t2high.example/archlinux/","protocol":"https","active":true,"completion_pct":1.0,"score":3.2},
  {"url":"http://insecure.example/archlinux/","protocol":"http","active":true,"completion_pct":1.0,"score":0.1},
  {"url":"https://stale.example/archlinux/","protocol":"https","active":true,"completion_pct":0.5,"score":0.2}
]}'

# a reflector that writes two mirrors to its --save target (last arg); and one
# that mimics `timeout` killing a hung probe (exit 124).
reflector_ok='reflector() { printf "Server = https://t1a.example/\$repo/os/\$arch\nServer = https://t1b.example/\$repo/os/\$arch\n" >"${!#}"; }'
reflector_timeout='reflector() { return 124; }'

# run_rank <mock> [env-pre]: seed a temp mirrorlist ($shipped) + a stock-ish
# pacman.conf, run ryoku_rank_mirrors with the mock applied. resulting list in
# $ranked, log in $out, tuned pacman.conf in $conf_out. timeout runs its tail
# in-shell so the reflector *function* mock is reachable; curl defaults to a
# succeeding status API.
run_rank() {
  local mock=$1 env_pre=${2:-} list conf
  list="$(mktemp)"; conf="$(mktemp)"
  printf '%s\n' "$shipped" >"$list"
  printf '[options]\n#ParallelDownloads = 5\nArchitecture = auto\n' >"$conf"
  out="$(RYOKU_MIRRORLIST="$list" RYOKU_PACMAN_CONF="$conf" ROOT="$root" \
        MOCK="$mock" ENVPRE="$env_pre" STATUS_JSON="$status_json" bash -c '
    source "$ROOT/installation/backend/lib/common.sh"
    source "$ROOT/installation/backend/lib/mirrors.sh"
    timeout() { shift; "$@"; }              # drop the duration, run in-shell
    curl() { printf "%s" "$STATUS_JSON"; }  # default: the status API succeeds
    eval "$ENVPRE"
    eval "$MOCK"
    set -euo pipefail                       # ranking must never abort the install
    ryoku_rank_mirrors
  ')"
  ranked="$(cat "$list")"; conf_out="$(cat "$conf")"
  rm -f "$list" "$conf"
}

# the emergency mirrors (tier 4) must be present in every generated list.
assert_emergency() {
  grep -qF 'geo.mirror.pkgbuild.com' <<<"$1" || fail "$2: geo emergency mirror missing"
  grep -qF 'fastly.mirror.pkgbuild.com' <<<"$1" || fail "$2: fastly emergency mirror missing"
  grep -qF 'mirrors.kernel.org' <<<"$1" || fail "$2: kernel.org emergency mirror missing"
  [[ $(grep -c 'geo.mirror.pkgbuild.com' <<<"$1") -eq 1 ]] || fail "$2: emergency block was stacked twice"
}

# --- tier 1: reflector succeeds, ranks by rate, emergency trails --------------
run_rank "$reflector_ok"
grep -qF 't1a.example' <<<"$ranked" || fail "tier 1 reflector mirror missing from the result"
grep -qF 'tier 1' <<<"$out" || fail "did not announce tier 1"
assert_emergency "$ranked" "tier 1"
[[ $(grep -n 't1a.example' <<<"$ranked" | head -1 | cut -d: -f1) -lt \
   $(grep -n 'geo.mirror.pkgbuild.com' <<<"$ranked" | head -1 | cut -d: -f1) ]] \
   || fail "emergency mirrors are not trailing the ranked mirrors"

# --- pacman.conf tuning: ParallelDownloads uncommented + DisableDownloadTimeout
grep -qE '^ParallelDownloads = 5' <<<"$conf_out" || fail "ParallelDownloads not set to 5"
grep -qF 'DisableDownloadTimeout' <<<"$conf_out" || fail "DisableDownloadTimeout not set"
grep -qE '^[[:space:]]*#[[:space:]]*ParallelDownloads' <<<"$conf_out" && fail "left the commented ParallelDownloads in place"

# --- tier 2: reflector times out -> the mirror-status API is used -------------
run_rank "$reflector_timeout"
grep -qF 't2low.example' <<<"$ranked" || fail "tier 2 status API not used after a reflector timeout"
grep -qF 'tier 2' <<<"$out" || fail "did not announce tier 2"
[[ $(grep -n 't2low.example' <<<"$ranked" | head -1 | cut -d: -f1) -lt \
   $(grep -n 't2high.example' <<<"$ranked" | head -1 | cut -d: -f1) ]] \
   || fail "status API mirrors are not sorted by score"
grep -qF 'insecure.example' <<<"$ranked" && fail "tier 2 kept a non-https mirror"
grep -qF 'stale.example' <<<"$ranked" && fail "tier 2 kept an unsynced mirror"
assert_emergency "$ranked" "tier 2"

# --- tier 3: reflector times out AND the status API fails -> shipped list kept -
run_rank "$reflector_timeout"$'\ncurl() { return 1; }'
grep -qF 'shippedA.example' <<<"$ranked" || fail "tier 3 lost the shipped list"
grep -qF 't2low.example' <<<"$ranked" && fail "tier 3 somehow used the status API"
grep -qF 'tier 3' <<<"$out" || fail "did not announce tier 3"
assert_emergency "$ranked" "tier 3"

# --- offline: never ranks, keeps the shipped list, still appends emergency ----
run_rank "$reflector_ok" 'RYOKU_ONLINE=0'
grep -qF 'shippedA.example' <<<"$ranked" || fail "offline dropped the shipped list"
grep -qF 't1a.example' <<<"$ranked" && fail "offline ran reflector"
grep -qF 'offline install' <<<"$out" || fail "did not announce the offline skip"
assert_emergency "$ranked" "offline"

# --- dry run: narrates the plan, mutates nothing ------------------------------
run_rank "$reflector_ok" 'RYOKU_DRYRUN=1'
grep -qF 'geo.mirror.pkgbuild.com' <<<"$ranked" && fail "dry run mutated the mirrorlist"
grep -qF 'would' <<<"$out" || fail "dry run did not narrate the plan"
grep -qE '^[[:space:]]*#[[:space:]]*ParallelDownloads' <<<"$conf_out" || fail "dry run tuned pacman.conf"

# ============================================================================
# pacstrap retry (installation/backend/lib/pacstrap.sh)
# ============================================================================

# run_pacstrap <pacstrap-stub>: source pacstrap + mirrors + common, neutralize
# the cache-clear rm, let the tier-2 fallback (curl) succeed, and run
# ryoku_pacstrap_install with two fake packages. combined output in $pout, exit
# in $prc, one line per pacstrap invocation in $calls.
run_pacstrap() {
  local stub=$1 d
  d="$(mktemp -d)"
  printf 'Server = https://x/$repo/os/$arch\n' >"$d/mirrorlist"
  cp "$d/mirrorlist" "$d/shipped"
  set +e
  pout="$(CALLS="$d/calls" ROOT="$root" STUB="$stub" STATUS_JSON="$status_json" \
        MLIST="$d/mirrorlist" MSHIP="$d/shipped" bash -c '
    source "$ROOT/installation/backend/lib/common.sh"
    source "$ROOT/installation/backend/lib/mirrors.sh"
    source "$ROOT/installation/backend/lib/pacstrap.sh"
    run_sh() { :; }                         # neutralize the /mnt cache-clear
    curl() { printf "%s" "$STATUS_JSON"; }  # tier-2 fallback succeeds
    RYOKU_MIRRORLIST="$MLIST"
    RYOKU_MIRROR_SHIPPED="$MSHIP"
    RYOKU_MIRROR_TIER=1
    RYOKU_MIRROR_TIERS_TRIED="tier 1 (reflector)"
    eval "$STUB"
    set -euo pipefail
    ryoku_pacstrap_install fake-base fake-linux
  ' 2>&1)"
  prc=$?
  set -e
  calls="$(cat "$d/calls" 2>/dev/null || true)"
  rm -rf "$d"
}

# fails the first attempt, succeeds on the retry. Every call passes --needed
# (a prebuilt image may already hold the packages), so --overwrite marks the retry.
stub_once='pacstrap() { echo "$*" >>"$CALLS"; for a in "$@"; do [[ $a == --overwrite ]] && return 0; done; return 1; }'
# always fails, emitting a pacman-style "failed retrieving file" line to stderr.
stub_fail=$'pacstrap() { echo "$*" >>"$CALLS"; echo "error: failed retrieving file \047core.db\047 from t2low.example : Operation too slow" >&2; return 1; }'

# --- one failure -> exactly one retry, then success ---------------------------
run_pacstrap "$stub_once"
[[ $prc -eq 0 ]] || fail "pacstrap should have recovered on the retry (rc=$prc)"
[[ $(grep -c . <<<"$calls") -eq 2 ]] || fail "expected exactly two pacstrap invocations, got: [$calls]"
[[ $(grep -c -- '--needed' <<<"$calls") -eq 2 ]] || fail "every pacstrap call must pass --needed, got: [$calls]"
[[ $(grep -c -- '--overwrite' <<<"$calls") -eq 1 ]] || fail "expected exactly one --overwrite retry, got: [$calls]"
grep -qF 'next mirror tier' <<<"$pout" || fail "did not announce the tier fallback before the retry"

# --- both attempts fail -> abort with an actionable, tier-listing message -----
run_pacstrap "$stub_fail"
[[ $prc -ne 0 ]] || fail "a double pacstrap failure must abort the install"
[[ $(grep -c -- '--overwrite' <<<"$calls") -eq 1 ]] || fail "double failure should still retry exactly once"
grep -qF 'tier 1 (reflector)' <<<"$pout" || fail "final message did not list tier 1"
grep -qF 'tier 2 (mirror-status API)' <<<"$pout" || fail "final message did not list the tier-2 fallback"
grep -qF 'Last mirror error' <<<"$pout" || fail "final message did not extract the failing mirror URL"
grep -qF 't2low.example' <<<"$pout" || fail "final message did not name the failing mirror"

# a file conflict from a partial first extract (the gamemode "exists in
# filesystem" report on a resumed install): fails until --overwrite lets the
# retry adopt the orphaned files.
stub_conflict_resumable='pacstrap() { echo "$*" >>"$CALLS"; for a in "$@"; do [[ $a == --overwrite ]] && return 0; done; echo "gamemode: /usr/lib/sysusers.d/gamemode.conf exists in filesystem" >&2; return 1; }'

# --- a resumed online install adopts orphaned files: the retry passes --overwrite
run_pacstrap "$stub_conflict_resumable"
[[ $prc -eq 0 ]] || fail "pacstrap should recover a file conflict on the --overwrite retry (rc=$prc)"
[[ $(grep -c -- '--overwrite' <<<"$calls") -eq 1 ]] || fail "the retry must pass --overwrite to adopt orphaned files, got: [$calls]"
[[ $(grep -c . <<<"$calls") -eq 2 ]] || fail "expected exactly two pacstrap invocations for the resume, got: [$calls]"

# ============================================================================
# offline pacstrap failure (installation/backend/lib/{pacstrap,offline}.sh)
# ============================================================================

# run_pacstrap_offline <stub>: the offline path -- source offline.sh, point
# RYOKU_OFFLINE_REPO at a fake baked repo (a stub offline.db makes
# ryoku_offline_active true) and set RYOKU_ONLINE=0, so ryoku_pacstrap_install
# takes the offline branch. ryoku_mirrors_fallback is stubbed to a tripwire: the
# offline path must never call it. output in $opout, exit in $oprc, calls in $ocalls.
run_pacstrap_offline() {
  local stub=$1 d
  d="$(mktemp -d)"
  mkdir -p "$d/repo"; echo index >"$d/repo/offline.db"
  printf '[offline]\nServer = file://%s/repo\n' "$d" >"$d/off.conf"
  set +e
  opout="$(CALLS="$d/calls" ROOT="$root" STUB="$stub" REPO="$d/repo" OFFCONF="$d/off.conf" bash -c '
    source "$ROOT/installation/backend/lib/common.sh"
    source "$ROOT/installation/backend/lib/mirrors.sh"
    source "$ROOT/installation/backend/lib/offline.sh"
    source "$ROOT/installation/backend/lib/pacstrap.sh"
    run_sh() { :; }
    ryoku_mirrors_fallback() { echo "MIRROR-FALLBACK-RAN"; }   # tripwire: never offline
    RYOKU_ONLINE=0
    RYOKU_OFFLINE_REPO="$REPO"
    RYOKU_PACMAN_CONF="$OFFCONF"
    eval "$STUB"
    set -euo pipefail
    ryoku_pacstrap_install fake-base fake-linux
  ' 2>&1)"
  oprc=$?
  set -e
  ocalls="$(cat "$d/calls" 2>/dev/null || true)"
  rm -rf "$d"
}

# a pacstrap that always fails with a pacman-style file-conflict (no owner form).
stub_conflict=$'pacstrap() { echo "$*" >>"$CALLS"; echo "error: failed to commit transaction (conflicting files)" >&2; echo "default-cursors: /usr/share/icons/default/index.theme exists in filesystem" >&2; return 1; }'

# --- offline failure: retry once, surface the REAL error, and
#     never run the mirror fallback or blame the mirror tiers ------------------
run_pacstrap_offline "$stub_conflict"
[[ $oprc -ne 0 ]] || fail "an offline pacstrap file conflict must abort the install"
[[ $(grep -c . <<<"$ocalls") -eq 2 ]] || fail "offline path should retry exactly once, got: [$ocalls]"
[[ $(grep -c -- '--needed' <<<"$ocalls") -eq 2 ]] || fail "every offline pacstrap call must pass --needed, got: [$ocalls]"
grep -qF 'MIRROR-FALLBACK-RAN' <<<"$opout" && fail "offline path must not run the mirror-tier fallback"
grep -qF 'across mirror tiers' <<<"$opout" && fail "offline failure must not blame the mirror tiers"
grep -qF 'next mirror tier' <<<"$opout" && fail "offline failure must not announce a mirror-tier drop"
grep -qF 'No network or mirror is involved' <<<"$opout" \
  || fail "offline failure must say no network or mirror is involved"
grep -qF 'defect in the baked closure' <<<"$opout" \
  || fail "offline failure must name the baked closure as a possible defect"
grep -qF 'exists in filesystem' <<<"$opout" || fail "offline failure must surface the real file-conflict line"

# ============================================================================
# online pacstrap configuration (installation/backend/lib/{pacstrap,deploy}.sh)
# ============================================================================

# run_online_prepare <env-pre>: a live pacman.conf with only [core]/[extra] (as
# the ISO ships it), a temp keyrings dir, the real release key files from the
# checkout, and a pacman-key stub that records its arguments (PKFAIL=1 makes the
# populate fail). Writes the generated conf to $d/online.conf; output in $nout,
# exit in $nrc, generated conf in $nconf, pacman-key calls in $npk, the exported
# RYOKU_PACMAN_CONF in $nexp, the seeded keyrings dir listing in $nkeys.
run_online_prepare() {
  local pre=${1:-} d
  d="$(mktemp -d)"
  printf '[options]\nHoldPkg = pacman glibc\nParallelDownloads = 5\n\n[core]\nInclude = /etc/pacman.d/mirrorlist\n\n[extra]\nInclude = /etc/pacman.d/mirrorlist\n' >"$d/live.conf"
  printf 'Server = https://cachy.example/$arch/$repo\n' >"$d/cachyos-mirrorlist"
  set +e
  nout="$(ROOT="$root" D="$d" PRE="$pre" bash -c '
    source "$ROOT/installation/backend/lib/common.sh"
    source "$ROOT/installation/backend/lib/offline.sh"
    source "$ROOT/installation/backend/lib/deploy.sh"
    source "$ROOT/installation/backend/lib/pacstrap.sh"
    pacman-key() { echo "$*" >>"$D/pk"; [[ ${PKFAIL:-0} != 1 ]]; }
    RYOKU_REPO="$ROOT"
    RYOKU_ONLINE=1
    RYOKU_PACMAN_CONF=
    RYOKU_LIVE_PACMAN_CONF="$D/live.conf"
    RYOKU_ONLINE_PACMAN_CONF="$D/online.conf"
    RYOKU_LIVE_KEYRINGS="$D/keyrings"
    RYOKU_CACHYOS_MIRRORLIST="$D/cachyos-mirrorlist"
    eval "$PRE"
    set -euo pipefail
    ryoku_online_prepare
    echo "EXPORTED=$RYOKU_PACMAN_CONF"
  ' 2>&1)"
  nrc=$?
  set -e
  nconf="$(cat "$d/online.conf" 2>/dev/null || true)"
  npk="$(cat "$d/pk" 2>/dev/null || true)"
  nexp="$(sed -n 's/^EXPORTED=//p' <<<"$nout")"
  nkeys="$(LC_ALL=C ls "$d/keyrings" 2>/dev/null | tr '\n' ' ' || true)"
  nd=$d
}

# --- plain online: live repos kept, [multilib] and [ryoku] added, [ryoku] last,
#     the release key seeded and populated, the conf handed to pacstrap ---------
run_online_prepare
[[ $nrc -eq 0 ]] || fail "online prepare failed: $nout"
grep -qx '\[core\]' <<<"$nconf" && grep -qx '\[extra\]' <<<"$nconf" || fail "online conf lost the live [core]/[extra]"
grep -qx 'ParallelDownloads = 5' <<<"$nconf" || fail "online conf lost the live [options] (mirror tuning)"
grep -A1 -x '\[multilib\]' <<<"$nconf" | grep -x 'Include = /etc/pacman.d/mirrorlist' >/dev/null \
  || fail "online conf has no [multilib] on the live mirrorlist: $nconf"
[[ $(grep -oE '^\[[^]]+\]' <<<"$nconf" | tail -n1) == '[ryoku]' ]] || fail "[ryoku] is not the last repository: $nconf"
grep -A2 -x '\[ryoku\]' <<<"$nconf" | grep -x 'SigLevel = Required' >/dev/null || fail "[ryoku] is not SigLevel = Required"
grep -A2 -x '\[ryoku\]' <<<"$nconf" | grep -xF 'Server = https://repo.ryoku.dev/stable/$arch' >/dev/null \
  || fail "[ryoku] does not use the release server"
grep -qx '\[cachyos\]' <<<"$nconf" && fail "plain online conf gained [cachyos]"
[[ $nexp == "$nd/online.conf" ]] || fail "RYOKU_PACMAN_CONF does not point pacstrap at the online conf (got '$nexp')"
[[ $nkeys == 'ryoku-revoked ryoku-trusted ryoku.gpg ' ]] || fail "release key files not seeded into the live keyrings: '$nkeys'"
cmp -s "$root/release/packages/ryoku-keyring/ryoku.gpg" "$nd/keyrings/ryoku.gpg" || fail "seeded ryoku.gpg differs from the release key"
[[ $npk == '--populate ryoku' ]] || fail "live keyring not populated with ryoku (pacman-key calls: '$npk')"
rm -rf "$nd"

# --- test overrides of the [ryoku] source reach the online conf too -----------
run_online_prepare 'RYOKU_REPO_SERVER="http://10.0.2.2:8710/\$arch" RYOKU_REPO_SIGLEVEL=Never'
grep -A2 -x '\[ryoku\]' <<<"$nconf" | grep -xF 'Server = http://10.0.2.2:8710/$arch' >/dev/null || fail "RYOKU_REPO_SERVER ignored"
grep -A2 -x '\[ryoku\]' <<<"$nconf" | grep -x 'SigLevel = Never' >/dev/null || fail "RYOKU_REPO_SIGLEVEL ignored"
rm -rf "$nd"

# Live reachability, pacstrap and target configuration must agree on the channel.
run_online_prepare '
  source "$ROOT/installation/backend/lib/network.sh"
  RYOKU_REPO="$D"
  ln -s "$ROOT/release" "$D/release"
  echo channel=testing > "$D/.payload"
  ryoku_repo_select
  ryoku_dns_filtered() { return 1; }
  curl() { echo "${!#}" >> "$D/probes"; }
  ryoku_ensure_mirrors
'
[[ $nrc -eq 0 ]] || fail "testing online prepare failed: $nout"
grep -qxF 'https://repo.ryoku.dev/stable/channels/testing/x86_64/ryoku.db' "$nd/probes" \
  || fail "preflight did not probe the testing database"
grep -qxF 'Server = https://repo.ryoku.dev/stable/channels/testing/$arch' <<<"$nconf" \
  || fail "pacstrap did not select the testing database"
rm -rf "$nd"

# --- a live conf that already has [multilib] and [ryoku] is not doubled --------
run_online_prepare 'printf "\n[multilib]\nInclude = /etc/pacman.d/mirrorlist\n\n[ryoku]\nSigLevel = Required\nServer = https://x\n" >>"$D/live.conf"'
[[ $(grep -cx '\[multilib\]' <<<"$nconf") -eq 1 ]] || fail "[multilib] doubled"
[[ $(grep -cx '\[ryoku\]' <<<"$nconf") -eq 1 ]] || fail "[ryoku] doubled"
rm -rf "$nd"

# --- CachyOS online: [cachyos] on the live CachyOS mirrorlist, above [core] ----
run_online_prepare 'RYOKU_VARIANT=cachyos'
[[ $nrc -eq 0 ]] || fail "cachyos online prepare failed: $nout"
[[ $(grep -oE '^\[[^]]+\]' <<<"$nconf" | grep -vx '\[options\]' | head -n1) == '[cachyos]' ]] \
  || fail "[cachyos] is not above [core]: $nconf"
grep -A1 -x '\[cachyos\]' <<<"$nconf" | grep -x "Include = $nd/cachyos-mirrorlist" >/dev/null || fail "[cachyos] not on the CachyOS mirrorlist"
rm -rf "$nd"
run_online_prepare 'RYOKU_VARIANT=cachyos; rm -f "$D/cachyos-mirrorlist"'
[[ $nrc -ne 0 ]] || fail "cachyos online prepare must stop without a CachyOS mirrorlist"
grep -qF 'cachyos-mirrorlist' <<<"$nout" || fail "missing CachyOS mirrorlist not named: $nout"
rm -rf "$nd"

# --- the live populate fails: stop with the real cause, before pacstrap -------
run_online_prepare 'PKFAIL=1'
[[ $nrc -ne 0 ]] || fail "a failed live populate must stop the install"
grep -qF 'pacman-key --populate ryoku failed on the live system' <<<"$nout" || fail "populate failure not explained: $nout"
[[ -z $nexp ]] || fail "pacstrap conf exported despite the failed key trust"
rm -rf "$nd"

# --- offline: the baked [offline] conf wins, nothing online is written --------
run_online_prepare 'mkdir -p "$D/repo"; echo index >"$D/repo/offline.db"; RYOKU_ONLINE=0; RYOKU_OFFLINE_REPO="$D/repo"'
[[ $nrc -eq 0 && -z $nconf && -z $npk ]] || fail "offline install wrote an online conf or touched the live keyring"
rm -rf "$nd"

# --- target not found: fail at once, name the packages and the repositories,
#     no mirror-tier retry and no Wi-Fi hint --------------------------------------
stub_notfound=$'pacstrap() { echo "$*" >>"$CALLS"; echo "error: target not found: ttf-geologica" >&2; echo "error: target not found: lib32-vulkan-swrast" >&2; echo "error: target not found: ttf-geologica" >&2; return 1; }'
nfd="$(mktemp -d)"
printf '[options]\n[core]\nInclude = x\n[extra]\nInclude = x\n' >"$nfd/conf"
run_pacstrap "$stub_notfound"$'\n'"RYOKU_PACMAN_CONF=$nfd/conf"
[[ $prc -ne 0 ]] || fail "target not found must abort the install"
[[ $(grep -c . <<<"$calls") -eq 1 ]] || fail "target not found must not retry pacstrap, got: [$calls]"
grep -qF 'no configured repository provides lib32-vulkan-swrast ttf-geologica.' <<<"$pout" \
  || fail "target-not-found message did not name the missing packages once each: $pout"
grep -qF "Repositories searched ($nfd/conf): [core] [extra]" <<<"$pout" || fail "target-not-found message did not list the repositories: $pout"
grep -qF 'next mirror tier' <<<"$pout" && fail "target not found must not drop a mirror tier"
grep -qiF 'wi-fi' <<<"$pout" && fail "target not found must not blame Wi-Fi"
grep -qF 'across mirror tiers' <<<"$pout" && fail "target not found must not blame the mirror tiers"
rm -rf "$nfd"

# ============================================================================
# target pacman.conf (installation/backend/lib/deploy.sh)
# ============================================================================

# run_target_conf <conf-content> [env-pre]: run ryoku_repo_pacman_conf on a temp
# copy of a target pacman.conf; result in $tconf, output in $tout, exit in $trc,
# file mode in $tmode.
run_target_conf() {
  local content=$1 pre=${2:-} d
  d="$(mktemp -d)"
  printf '%s\n' "$content" >"$d/pacman.conf"
  chmod 644 "$d/pacman.conf"
  set +e
  tout="$(ROOT="$root" D="$d" PRE="$pre" bash -c '
    source "$ROOT/installation/backend/lib/common.sh"
    source "$ROOT/installation/backend/lib/deploy.sh"
    eval "$PRE"
    set -euo pipefail
    ryoku_repo_pacman_conf "$D/pacman.conf"
  ' 2>&1)"
  trc=$?
  set -e
  tconf="$(cat "$d/pacman.conf")"
  tmode="$(stat -c %a "$d/pacman.conf")"
  rm -rf "$d"
}
sections() { grep -oE '^\[[^]]+\]' <<<"$1" | tr '\n' ' '; }

# pacman's stock conf: [multilib] only commented out.
stock='[options]
HoldPkg = pacman glibc

[core]
Include = /etc/pacman.d/mirrorlist

[extra]
Include = /etc/pacman.d/mirrorlist

#[multilib]
#Include = /etc/pacman.d/mirrorlist'

# --- a stock target gains [multilib] (enabled) ahead of [ryoku], [ryoku] last --
run_target_conf "$stock"
[[ $trc -eq 0 ]] || fail "target conf failed: $tout"
[[ $(sections "$tconf") == '[options] [core] [extra] [multilib] [ryoku] ' ]] \
  || fail "target repos not [multilib] then [ryoku]: $(sections "$tconf")"
grep -A1 -x '\[multilib\]' <<<"$tconf" | grep -x 'Include = /etc/pacman.d/mirrorlist' >/dev/null || fail "[multilib] not on the mirrorlist"
grep -qx '#\[multilib\]' <<<"$tconf" || fail "the stock commented block was rewritten"

# --- CachyOS's conf already enables [multilib]: not doubled -------------------
run_target_conf "$stock"$'\n\n[multilib]\nInclude = /etc/pacman.d/mirrorlist'
[[ $(grep -cx '\[multilib\]' <<<"$tconf") -eq 1 ]] || fail "[multilib] doubled on a conf that had it"

# --- a re-run over a target with [ryoku] but no [multilib]: inserted above it,
#     [ryoku] not doubled, the file keeps its mode --------------------------------
run_target_conf "$stock"$'\n\n[ryoku]\nSigLevel = Required\nServer = https://repo.ryoku.dev/stable/$arch'
[[ $(sections "$tconf") == '[options] [core] [extra] [multilib] [ryoku] ' ]] \
  || fail "re-run did not place [multilib] above [ryoku]: $(sections "$tconf")"
[[ $tmode == 644 ]] || fail "rewriting the target pacman.conf changed its mode to $tmode"

# --- a second run changes nothing ---------------------------------------------
run_target_conf "$stock"
first=$tconf
run_target_conf "$first"
[[ $tconf == "$first" ]] || fail "ryoku_repo_pacman_conf is not idempotent"

# --- dry run narrates and touches nothing --------------------------------------
run_target_conf "$stock" 'RYOKU_DRYRUN=1'
[[ $tconf == "$stock" ]] || fail "dry run changed the target pacman.conf"
grep -qF '[multilib]' <<<"$tout" || fail "dry run did not narrate [multilib]"

# The final comparison may find the right version already installed. Its
# epoch, commit and pkgrel are package metadata, not a different ISO release.
(
  # shellcheck source=/dev/null
  source "$root/installation/backend/lib/deploy.sh"
  RYOKU_REPO=$(mktemp -d)
  trap 'rm -rf "$RYOKU_REPO"' EXIT
  printf 'version=2.0.0\n' >"$RYOKU_REPO/.payload"
  mock_version=1:2.0.0.r7335.g99d0405-5
  log() { echo "$*"; }
  arch-chroot() {
    case $3 in
      -Q) echo "ryoku-desktop $mock_version" ;;
      -Sl) echo "ryoku ryoku-desktop $mock_version" ;;
      -Si) echo "Version : $mock_version" ;;
      *) [[ $2 == vercmp && $3 == "$4" ]] && echo 0 ;;
    esac
  }
  targets=$(ryoku_newer_repo_targets) || fail 'current desktop caused an alignment failure'
  [[ -z $targets ]] || fail 'current desktop triggered an unnecessary package install'
  [[ -z $(ryoku_deploy_version_skew) ]] || fail 'matching ISO and desktop reported a version mismatch'
  mock_version=1:1.1.0.r6233.g0bf1174-5
  [[ $(ryoku_deploy_version_skew) == *WARNING* ]] || fail 'old desktop did not report a mismatch'
)

echo "install-mirrors: all checks passed"
