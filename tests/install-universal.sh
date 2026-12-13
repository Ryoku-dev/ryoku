#!/usr/bin/env bash
# Universal Arch-family targets. All disk operations are dry runs. The live
# preflight below uses a private configuration and fake package manager.
set -euo pipefail
here=$(cd "$(dirname "$0")" && pwd)
# shellcheck source=tests/install-dryrun-harness.sh
source "$here/install-dryrun-harness.sh"
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
out=$tmp/install
fail() { echo "install-universal: $*" >&2; exit 1; }

run_choice() {
  install_dryrun_run arch "$out" RYOKU_DISK_STRATEGY=whole \
    RYOKU_UNIVERSAL=1 RYOKU_VARIANT="$1" RYOKU_KERNEL="$2" \
    RYOKU_CACHYOS_LAYER="$3" RYOKU_ONLINE="${4:-1}" \
    RYOKU_COMPOSITOR=niri RYOKU_COMPOSITOR_CONFIG_DIR=niri
}

for pick in plain:linux:0 plain:linux-cachyos:0 plain:linux:1 plain:linux-cachyos:1 cachyos:linux-cachyos:0; do
  IFS=: read -r variant kernel gaming <<<"$pick"
  run_choice "$variant" "$kernel" "$gaming" || fail "$pick: $(<"$out")"
  grep -qx '@@RYOKU_DONE' "$out" || fail "$pick did not finish"
  awk '/Checking the .* installation with kernel/ {checked=1}
       /@@RYOKU_STEP partition/ {exit !checked}' "$out" || fail "$pick checked after partitioning"
  grep -qxF "        | $kernel" "$out" || fail "$pick lost the selected default"
  [[ $(awk '/kernel_path:/{print $NF; exit}' "$out") == "boot():/vmlinuz-$kernel" ]] ||
    fail "$pick booted a different kernel"
  strap=$(grep '^DRYRUN: pacstrap ' "$out")
  if [[ $variant == cachyos ]]; then
    [[ $strap == *' linux-cachyos-lts '* && $strap != *' linux '* && $strap == *' cachyos-hooks '* ]] ||
      fail 'CachyOS package selection'
    grep -q 'cachyos-branding' "$out" || fail 'missing CachyOS identity'
    awk '/@@RYOKU_STEP bootloader/ {boot=1}
         /CachyOS update repositories/ && boot {final=1}
         END {exit !final}' "$out" || fail 'CachyOS updates configured before installation finished'
    continue
  fi
  [[ $strap == *' linux '* && $strap == *' linux-headers '* && $strap != *' cachyos-hooks '* ]] ||
    fail "$pick lost Arch identity"
  if [[ $pick == plain:linux:0 ]]; then
    [[ $strap != *cachyos* ]] || fail 'Arch got unexpected CachyOS packages'
  else
    [[ $strap == *' linux-cachyos linux-cachyos-headers'* ]] || fail "$pick missing kernel or headers"
    [[ $(grep -c 'kernel_path:' "$out") == 2 ]] || fail "$pick missing fallback"
  fi
  if [[ $gaming == 1 ]]; then
    [[ $strap == *' cachyos-gaming-meta '* ]] || fail "$pick lost the gaming bundle"
  else
    [[ $strap != *cachyos-settings* && $strap != *steam* ]] || fail "$pick installed gaming extras"
  fi
done

for invalid in plain:unknown:0:1 cachyos:linux:0:1 cachyos:linux-cachyos:1:1 plain:linux:0:0 universal:linux:0:1; do
  IFS=: read -r variant kernel gaming online <<<"$invalid"
  if run_choice "$variant" "$kernel" "$gaming" "$online"; then fail "accepted $invalid"; fi
  if grep -q '@@RYOKU_STEP' "$out"; then fail "$invalid reached disk writes"; fi
done

if RYOKU_DROP_PACKAGES=linux run_choice plain linux-cachyos 0; then fail 'accepted missing rescue kernel'; fi
if RYOKU_DROP_PACKAGES=cachyos-keyring run_choice cachyos linux-cachyos 0; then fail 'accepted missing keyring'; fi
if RYOKU_DROP_PACKAGES=cachyos-v4-mirrorlist run_choice cachyos linux-cachyos 0; then fail 'accepted missing tier mirrors'; fi

# Only the first update should see the CPU tier. Exercise the real target
# config writer with a temporary root and no mount or package operations.
# shellcheck disable=SC2034,SC2317,SC2329
(
  for lib in common deploy cachyos; do
    # shellcheck source=/dev/null
    source "$INSTALL_DRYRUN_ROOT/installation/backend/lib/$lib.sh"
  done
  RYOKU_VARIANT=cachyos RYOKU_UNIVERSAL=1 RYOKU_DRYRUN=
  RYOKU_REPO_SERVER="https://repo.example/testing/\$arch"
  log() { :; }
  ryoku_cachyos_cpu_level() { printf '%s' "${cpu#none}"; }
  ryoku_cachyos_identity() { :; }
  arch-chroot() {
    case $2 in
      pacman-key) [[ $3 == --populate && $4 == cachyos ]] ;;
      pacman-conf) echo x86_64 ;;
      *) fail "unexpected target command: $*" ;;
    esac
  }
  conf="$tmp/target.conf"
  baseline='[cachyos] [core] [extra] [multilib] [ryoku]'
  repos() { grep '^\[' "$conf" | tail -n +2 | paste -sd' '; }
  for cpu in none v3 v4 znver4; do
    ryoku_cachyos_repo "$conf"
    ryoku_repo_pacman_conf "$conf"
    echo '# keep local settings' >>"$conf"
    [[ $(repos) == "$baseline" ]] || fail "unverified tier active during $cpu install"
    ryoku_cachyos_finalize_repos "$conf"
    ryoku_cachyos_finalize_repos "$conf"
    case $cpu in
      none) expected=$baseline ;;
      znver4) expected="[cachyos-znver4] [cachyos-core-znver4] [cachyos-extra-znver4] $baseline" ;;
      *) expected="[cachyos-$cpu] [cachyos-extra-$cpu] [cachyos-core-$cpu] $baseline" ;;
    esac
    [[ $(repos) == "$expected" ]] || fail "$cpu update repositories: $(repos)"
    grep -qxF "Server = $RYOKU_REPO_SERVER" "$conf" || fail 'lost testing channel'
    grep -qxF '# keep local settings' "$conf" || fail 'lost existing settings'
    [[ $cpu == none ]] || grep -q '^Architecture = auto x86_64_v3' "$conf" || fail 'missing explicit CPU architecture'
  done
  arch-chroot() { return 1; }
  if (ryoku_cachyos_repo "$conf") 2>/dev/null; then fail 'accepted untrusted CachyOS target keys'; fi
)

# shellcheck disable=SC2034,SC2317,SC2329  # inputs and stubs for sourced libraries
resolve() (
  local scenario=$1
  RYOKU_REPO=$INSTALL_DRYRUN_ROOT
  for lib in common choices deploy pacstrap cachyos universal; do
    # shellcheck source=/dev/null
    source "$RYOKU_REPO/installation/backend/lib/$lib.sh"
  done
  RYOKU_VARIANT=plain RYOKU_KERNEL=linux-cachyos RYOKU_PROFILE=vm
  RYOKU_COMPOSITOR=niri RYOKU_ONLINE=1 RYOKU_UNIVERSAL=1 RYOKU_DROP_PACKAGES=
  RYOKU_DRYRUN='' RYOKU_PACMAN_CONF=''
  RYOKU_LIVE_PACMAN_CONF=$tmp/live.conf RYOKU_ONLINE_PACMAN_CONF=$tmp/online.conf
  RYOKU_LIVE_KEYRINGS=$tmp/keyrings RYOKU_CACHYOS_MIRRORLIST=$tmp/cachyos-list
  printf '[options]\n[core]\n[extra]\n' >"$RYOKU_LIVE_PACMAN_CONF"
  echo 'Server = https://example.invalid/' >"$RYOKU_CACHYOS_MIRRORLIST"
  if [[ $scenario == missing ]]; then rm "$RYOKU_CACHYOS_MIRRORLIST"; fi
  if [[ $scenario == cpu ]]; then RYOKU_CACHYOS_LAYER=1; fi
  ryoku_cachyos_cpu_level() { :; }
  ryoku_rank_mirrors() { :; }
  pacman-key() { [[ $scenario != trust ]]; }
  pacman() {
    [[ $* == *" --dbpath $tmp/"* ]] || return 1
    [[ $(stat -c %a "$4") == 711 && $(stat -c %a "$4/sync") == 711 ]] || return 1
    if [[ $* == *' -Sy' ]]; then [[ $scenario != sync ]]; return; fi
    [[ $* == *' -Sp '* && $* == *' linux '* && $* == *' linux-cachyos '* && $* == *' ryoku-desktop-niri '* ]] || return 1
    case $scenario in
      unresolved) return 1 ;;
      old) echo 'ryoku-desktop 1:0.1.0-1'; return ;;
      headers)
        if [[ $* != *' cachyos/pahole'* ]]; then
          echo 'unsatisfied dependency pahole>=1:1.32-2 required by linux-cachyos-headers'
          return 1
        fi ;;
    esac
    printf 'ryoku-desktop 1:%s.r12.gabcdef0-1\n' "$(<"$RYOKU_REPO/VERSION")"
  }
  export TMPDIR=$tmp
  ryoku_choice_apply_fresh Arch
  ryoku_universal_target
  ryoku_repo_select
  ryoku_universal_preflight || exit 1
  [[ $(grep '^\[' "$RYOKU_PACMAN_CONF" | paste -sd' ') == '[options] [core] [extra] [multilib] [ryoku] [cachyos]' ]] ||
    fail "CachyOS outranks Arch"
  local -a tx=()
  ryoku_pacstrap_packages tx
  if [[ $scenario == headers ]]; then
    [[ ${tx[*]} == *cachyos/pahole* ]] || fail 'kernel dependency missing at pacstrap'
  else
    [[ ${tx[*]} != *cachyos/pahole* ]] || fail 'overrode compatible Arch dependency'
  fi
)
for scenario in ok headers; do
  resolve "$scenario" >"$out" 2>&1 || fail "$scenario: $(<"$out")"
done
for scenario in missing cpu trust sync unresolved old; do
  if resolve "$scenario" >"$out" 2>&1; then fail "$scenario did not abort"; fi
done
echo 'install-universal: OK'
