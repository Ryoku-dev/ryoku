#!/usr/bin/env bash
# The online installer unpacks a prebuilt Arch system it downloads
# (installation/iso/airootfs/usr/local/bin/ryoku-image-fetch). Only parts named
# by a list the release key signs may be used; a damaged or stale part is fetched
# again; the boot-time run stays out of memory it cannot spare. The installer
# (lib/universal.sh) falls back to package by package when there is no image,
# unless the test names an image source, and only an Arch target uses it.
set -euo pipefail

here="$(cd "$(dirname "$0")" && pwd)"
root="$here/.."
fetch="$root/installation/iso/airootfs/usr/local/bin/ryoku-image-fetch"
fail() { echo "FAIL: $1" >&2; exit 1; }
command -v gpg >/dev/null && command -v gpgv >/dev/null || { echo "image-fetch: SKIP (no gpg)"; exit 0; }

tmp=$(mktemp -d)
trap 'gpgconf --homedir "$tmp/gnupg" --kill all 2>/dev/null || true; rm -rf -- "$tmp"' EXIT
mkdir -m 700 "$tmp/gnupg" "$tmp/other"
key() { # HOME_DIR KEYRING: a throwaway signing key
  gpg --homedir "$1" --batch --passphrase '' --quick-gen-key "test-$RANDOM" ed25519 sign never 2>/dev/null
  gpg --homedir "$1" --export >"$2"
}
key "$tmp/gnupg" "$tmp/key.gpg"
chmod 700 "$tmp/other"
key "$tmp/other" "$tmp/other.gpg"

mkdir -p "$tmp/repo" "$tmp/srv/arch-image/testing/r2"
echo channel=testing >"$tmp/repo/.payload"
head -c 70000 /dev/urandom >"$tmp/srv/arch-image/testing/r2/0.tar.zst"
head -c 90000 /dev/urandom >"$tmp/srv/arch-image/testing/r2/1.tar.zst"
publish() { # GNUPG_HOME: sign the list of the served parts
  (cd "$tmp/srv/arch-image/testing" && for f in r2/*.tar.zst; do
    printf '%s %s %s\n' "$(sha256sum <"$f" | cut -d' ' -f1)" "$(stat -c %s "$f")" "$f"
  done) | gpg --homedir "$1" --batch --yes --clearsign -o "$tmp/srv/arch-image-testing.asc" 2>/dev/null
}
publish "$tmp/gnupg"
run() { env RYOKU_REPO="$tmp/repo" RYOKU_IMAGE_BASE="file://$tmp/srv" RYOKU_IMAGE_KEYRING="$tmp/key.gpg" "$@"; }

dir=$tmp/dl
run bash "$fetch" "$dir" 2>"$tmp/log" || fail "a signed image did not download: $(<"$tmp/log")"
cmp -s "$dir/1.tar.zst" "$tmp/srv/arch-image/testing/r2/1.tar.zst" && [[ -s $dir/ready ]] ||
  fail "the parts or the ready mark are missing"
run bash "$fetch" "$dir" 2>"$tmp/log" || fail "a second run failed"
[[ $(<"$tmp/log") != *downloading* ]] || fail "a complete download was fetched again"

# a damaged local part and a stray file: fetched again and dropped
printf x >>"$dir/0.tar.zst"
touch "$dir/7.tar.zst"
rm "$dir/ready"
run bash "$fetch" "$dir" 2>"$tmp/log" || fail "a damaged part was not fetched again: $(<"$tmp/log")"
[[ $(<"$tmp/log") == *"downloading 1 parts"* && ! -e $dir/7.tar.zst ]] || fail "it did not refetch only the damaged part: $(<"$tmp/log")"

# a list signed by another key, and a damaged part on the server
publish "$tmp/other"
rm "$dir/ready"
if run bash "$fetch" "$dir" 2>/dev/null; then fail "a list signed by another key was used"; fi
publish "$tmp/gnupg"
printf x >>"$tmp/srv/arch-image/testing/r2/1.tar.zst"
rm -rf "$dir"
if run bash "$fetch" "$dir" 2>/dev/null; then fail "a part that fails its checksum was used"; fi
[[ ! -e $dir/1.tar.zst && ! -e $dir/ready ]] || fail "a damaged part was kept"

# the boot-time run only downloads into memory it can spare
printf 'MemAvailable: %s kB\n' $((3 * 1024 * 1024)) >"$tmp/meminfo"
set +e
run RYOKU_MEMINFO="$tmp/meminfo" bash "$fetch" "$tmp/ram" --if-memory 2>"$tmp/log"
rc=$?
set -e
[[ $rc == 2 && $(<"$tmp/log") == *skipped* ]] || fail "the boot-time run took memory it cannot spare ($rc): $(<"$tmp/log")"

# the installer: no image means package by package, unless a source was named
lib() {
  bash -c '
    set -euo pipefail
    log() { printf "LOG %s\n" "$*"; }
    die() { printf "DIE %s\n" "$1"; exit 1; }
    systemctl() { :; }
    mountpoint() { return 1; }
    ryoku_image_unpack() { echo "UNPACK $1"; }
    systemd-machine-id-setup() { :; }
    source "$1/installation/backend/lib/universal.sh"
    ryoku_universal_image
    echo "USED=${RYOKU_IMAGE_USED:-0}"' _ "$root"
}
export RYOKU_UNIVERSAL=1 RYOKU_IMAGE_RAM=$tmp/none
out=$(RYOKU_VARIANT=plain RYOKU_IMAGE_FETCH=false lib) || fail "a missing image failed the install: $out"
[[ $out == *"package by package"*USED=0 ]] || fail "a missing image did not fall back: $out"
if out=$(RYOKU_VARIANT=plain RYOKU_IMAGE_FETCH=false RYOKU_IMAGE_BASE=http://x lib); then
  fail "a named image source that failed was ignored: $out"
fi
out=$(RYOKU_VARIANT=cachyos RYOKU_IMAGE_FETCH=true lib)
[[ $out == USED=0 ]] || fail "a CachyOS target used the Arch image: $out"
out=$(RYOKU_VARIANT=plain RYOKU_IMAGE_FETCH=true lib)
[[ $out == *UNPACK*USED=1 ]] || fail "a downloaded image was not unpacked: $out"
grep -q 'if ((!RYOKU_IMAGE_USED)); then' "$root/installation/backend/ryoku-install" ||
  fail "the installer prefetches packages the image already holds"
echo "image-fetch: OK"
