#!/usr/bin/env bash
# Exercise the actual image entry point with recording backends and no devices.
set -euo pipefail
cd "$(dirname "$0")/.."
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
export RYOKU_REPO=$work RYOKU_UNIVERSAL=1 RYOKU_ONLINE=1 RYOKU_DRYRUN=1
export PATH="$work/bin:$PATH"
entry=installation/iso/online/ryoku-install
mkdir -p "$work"/{bin,installation/{iso/online,backend},void/iso/backend}
cp installation/iso/online/{nixos.sh,nixos-testing.pin} "$work/installation/iso/online/"
echo universal >"$work/variant"
printf 'channel=testing\nmode=online\n' >"$work/.payload"
for prefix in installation void/iso; do
  cat >"$work/$prefix/backend/ryoku-install" <<'SH'
#!/usr/bin/env bash
echo "${0#"$RYOKU_REPO"/} $*"
SH
  chmod +x "$work/$prefix/backend/ryoku-install"
done
cat >"$work/bin/nix" <<'SH'
#!/usr/bin/env bash
[[ $1 == build && ${!#} =~ ^github:Ryoku-dev/Ryoku-on-NixOS/[0-9a-f]{40}#ryoku-install-backend$ ]] || exit 17
[[ -z ${RYOKU_PASSWORD_HASH:-} ]] || exit 18
[[ $NIX_CONFIG == *'http2 = false'* && $NIX_CONFIG == *'stalled-download-timeout = 25'* ]] || exit 20
[[ $NIX_CONFIG == *'download-attempts = 10'* ]] || exit 20
echo "$RYOKU_REPO"
SH
cat >"$work/bin/ryoku-install-backend" <<'SH'
#!/usr/bin/env bash
[[ "$*" == *"--confirm-disk /dev/demo0"* && "$*" == *"--kernel $RYOKU_KERNEL "* &&
   "$*" == *--dry-run && "$*" != *fixturehash* && $RYOKU_INSTALL_PASSWORD_HASH == fixturehash ]] || exit 19
[[ $RYOKU_INSTALL_SOURCE =~ ^github:Ryoku-dev/Ryoku-on-NixOS/[0-9a-f]{40}$ ]] || exit 22
# Like the real backend, an explicit --source is also the branch flake.nix follows.
track=$RYOKU_INSTALL_TARGET_TRACK
args=("$@")
for i in "${!args[@]}"; do [[ ${args[i]} != --source ]] || track=${args[i + 1]}; done
echo "$track"
echo '@@RYOKU_STEP configuration'
echo '@@RYOKU_STEP install'
echo '@@RYOKU_STEP finalize'
exit "${FIXTURE_EXIT:-0}"
SH
cat >"$work/bin/curl" <<'SH'
#!/usr/bin/env bash
channel=$(sed -n 's/^channel=//p' "$RYOKU_REPO/.payload")
[[ ${!#} == "https://iso.ryoku.dev/stable/nixos-$channel-1.pin.asc" ]] || exit 21
exec cat "$RYOKU_REPO/published"
SH
chmod +x "$work/bin/"*
reject() {
  if env "$@" "$entry" >"$work/out" 2>&1; then
    echo "unexpected success for $*" >&2
    exit 1
  fi
}
[[ $("$entry" probe alongside) == 'installation/backend/ryoku-install probe alongside' ]]
for pair in plain:linux plain:linux-cachyos cachyos:linux-cachyos void:linux void:linux-cachyos; do
  expected=installation
  [[ $pair != void:* ]] || expected=void/iso
  [[ $(RYOKU_VARIANT=${pair%:*} RYOKU_KERNEL=${pair#*:} "$entry") == "$expected/backend/ryoku-install " ]]
done
export RYOKU_VARIANT=plain RYOKU_KERNEL=linux
reject RYOKU_UNIVERSAL=0
reject RYOKU_ONLINE=0
reject RYOKU_OFFLINE_REPO=/tmp
reject RYOKU_VARIANT=fedora
reject RYOKU_VARIANT=cachyos
reject RYOKU_KERNEL=zen
sed -i s/mode=online/mode=offline/ "$work/.payload"
reject
sed -i s/mode=offline/mode=online/ "$work/.payload"
export RYOKU_DISK=/dev/demo0 RYOKU_WIPE_CONFIRMED=1 RYOKU_DISK_STRATEGY=whole
export RYOKU_HOSTNAME=fixture RYOKU_USERNAME=tester RYOKU_PASSWORD_HASH=fixturehash
export RYOKU_TIMEZONE=UTC RYOKU_LOCALE=en_US.UTF-8 RYOKU_LOGIN_SHELL=bash
export RYOKU_COMPOSITOR=fixture RYOKU_BROWSER=chromium RYOKU_VARIANT=nixos RYOKU_KERNEL=default
reject RYOKU_CONFIRM_DISK=
reject RYOKU_CONFIRM_DISK=/dev/demo01
export RYOKU_CONFIRM_DISK=$RYOKU_DISK
reject RYOKU_WIPE_CONFIRMED=0
reject RYOKU_DISK_STRATEGY=alongside
reject RYOKU_ENCRYPT=1
reject RYOKU_XKB_VARIANT=dvorak
reject RYOKU_EXTRA_USERS_FILE=/tmp/extra
reject RYOKU_KERNEL=linux-cachyos
reject RYOKU_DRYRUN= RYOKU_DISK=/dev/null RYOKU_CONFIRM_DISK=/dev/null
reject FIXTURE_EXIT=23
! grep -Fxq '@@RYOKU_DONE' "$work/out" || exit 1
for kernel in default latest zen; do
  RYOKU_KERNEL=$kernel "$entry" >"$work/out"
  grep -Fxq github:Ryoku-dev/Ryoku-on-NixOS/unstable-dev "$work/out"
  grep -Fxq '@@RYOKU_DONE' "$work/out"
  for step in mount pacstrap bootloader; do grep -Fxq "@@RYOKU_STEP $step" "$work/out"; done
done

# --- published NixOS version ------------------------------------------------
keyring=$work/release/packages/ryoku-keyring/ryoku.gpg
mkdir -p "${keyring%/*}" "$work"/{gpg,other}
chmod 700 "$work"/{gpg,other}
for home in gpg other; do
  gpg --homedir "$work/$home" -q --batch --passphrase '' --quick-gen-key "$home@example.com" ed25519 sign never
done
gpg --homedir "$work/gpg" --export >"$keyring"
baked=$(awk -F= '$1=="revision" {print substr($2, 1, 12)}' installation/iso/online/nixos-testing.pin)
installs() { # REVISION WHY
  "$entry" >"$work/out" 2>&1
  grep -Fq "Ryoku-on-NixOS $1, tested" "$work/out" || { echo "did not install $1: $2" >&2; exit 1; }
}
publish() { # SIGNER DATE [REVISION]
  printf 'date=%s\nrevision=%s\nnixpkgs=%040d\n' "$2" "${3:-$(printf '%040d' 7)}" 8 |
    gpg --homedir "$work/$1" -q --batch --clearsign >"$work/published"
}
installs "$baked" 'nothing is published'
publish gpg 4000000000
installs 000000000000 'a newer signed version was skipped'
sed -i s/date=4/date=5/ "$work/published"
installs "$baked" 'a changed file was trusted'
publish other 4000000000
installs "$baked" 'a foreign signature was trusted'
publish gpg 1000000000
installs "$baked" 'an older version replaced a newer one'
publish gpg 4000000000 main
installs "$baked" 'a branch name was accepted'

# A stable image has no version of its own: it needs a published one.
sed -i s/channel=testing/channel=stable/ "$work/.payload"
available() { "$work/installation/iso/online/nixos.sh" available >/dev/null 2>&1; }
rm "$work/published"
reject
grep -Fq 'No tested version for this release' "$work/out"
! available || exit 1
publish other 4000000000
! available || { echo 'a stable image trusted a foreign signature' >&2; exit 1; }
publish gpg 1000000000
available
installs 000000000000 'a stable image skipped the published version'
grep -Fxq github:Ryoku-dev/Ryoku-on-NixOS/main "$work/out"
for home in gpg other; do gpgconf --homedir "$work/$home" --kill all; done
echo 'universal dispatcher and NixOS confirmation: PASS'
