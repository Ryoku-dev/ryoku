#!/usr/bin/env bash
# fixture test for ryoku-eac-entry: the fenced Limine entry and its idempotent
# sync. RYOKU_EAC_FORCE bypasses the package gate so no real boot files are read.
set -euo pipefail

here="$(cd "$(dirname "$0")" && pwd)"
tool="$here/../system/boot/limine/ryoku-eac-entry"
tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT
export RYOKU_EAC_DISABLED_FILE="$tmp/eac-entry.disabled"

fail() { echo "FAIL: $1" >&2; exit 1; }

conf="$tmp/limine.conf"
cat >"$conf" <<'EOF'
timeout: 3
default_entry: 1

/Ryoku Linux
    protocol: efi
    path: boot():/EFI/Linux/ryoku.efi
EOF

# --- emit -----------------------------------------------------------------
out="$("$tool" emit)"
grep -qxF '/Fortnite (EAC)' <<<"$out" || fail "emit missing the /Fortnite (EAC) title"
grep -qF 'protocol: efi' <<<"$out" || fail "emit missing protocol efi"
grep -qF 'path: boot():/EFI/cachyos-eac/systemd-bootx64.efi' <<<"$out" \
  || fail "emit did not chainload the CachyOS-signed systemd-boot"

# --- gated by default -----------------------------------------------------
cp "$conf" "$tmp/before.conf"
"$tool" sync "$conf" >/dev/null
diff -q "$tmp/before.conf" "$conf" >/dev/null || fail "sync edited conf without the EAC packages"

# --- live sync path: gate resolves the signed loader on the ESP ------------
esp="$tmp/esp"
mkdir -p "$esp/EFI/cachyos-eac" "$esp/loader/entries" "$esp/EFI/Linux"
: >"$esp/EFI/cachyos-eac/systemd-bootx64.efi"
printf 'timeout: 3\n/Ryoku Linux\n    protocol: efi\n' >"$esp/limine.conf"
ca="$tmp/ca.crt"
: >"$ca"
RYOKU_EAC_ESP="$esp" RYOKU_EAC_PKG=1 RYOKU_EAC_CA="$ca" "$tool" sync >/dev/null
grep -qF '/Fortnite (EAC)' "$esp/limine.conf" || fail "gated sync did not add the menu entry"

# --- add, keep existing entries, no duplicates ----------------------------
RYOKU_EAC_FORCE=1 "$tool" sync "$conf" >/dev/null
grep -qF '/Ryoku Linux' "$conf" || fail "sync clobbered the existing kernel entry"
grep -qF 'path: boot():/EFI/Linux/ryoku.efi' "$conf" || fail "sync dropped the kernel entry body"
[[ "$(grep -c '^/Fortnite (EAC)$' "$conf")" == 1 ]] || fail "expected exactly one Fortnite entry"
grep -qE '^# >>> ryoku-eac-entry' "$conf" || fail "missing managed begin fence"

RYOKU_EAC_FORCE=1 "$tool" sync "$conf" >/dev/null
[[ "$(grep -c '^/Fortnite (EAC)$' "$conf")" == 1 ]] || fail "sync duplicated the Fortnite entry"
cp "$conf" "$tmp/synced.conf"
RYOKU_EAC_FORCE=1 "$tool" sync "$conf" >/dev/null
diff -q "$tmp/synced.conf" "$conf" >/dev/null || fail "second sync changed the file"

# --- stray duplicate and adopted (indented) fence are cleaned -------------
cat >>"$conf" <<'EOF'
# >>> ryoku-eac-entry (managed) >>>
/Fortnite (EAC)
    protocol: efi
    path: boot():/stale
# <<< ryoku-eac-entry (managed) <<<
EOF
RYOKU_EAC_FORCE=1 "$tool" sync "$conf" >/dev/null
[[ "$(grep -c '^/Fortnite (EAC)$' "$conf")" == 1 ]] || fail "sync did not dedup stray duplicate"
grep -qF '/stale' "$conf" && fail "sync left a stale chainload path"

# --- a missing END fence must not eat following global directives ----------
# limine-entry-tool can re-serialize the fence without its partner; the strip
# stops at the next unindented line so globals and kernel entries survive.
broken="$tmp/broken.conf"
cat >"$broken" <<'EOF'
timeout: 3
# >>> ryoku-eac-entry (managed) >>>
/Fortnite (EAC)
    protocol: efi
    path: boot():/stale
default_entry: 1
/Ryoku Linux
    protocol: efi
EOF
RYOKU_EAC_FORCE=1 "$tool" sync "$broken" >/dev/null
grep -qxF 'default_entry: 1' "$broken" || fail "missing END fence ate a global directive"
grep -qF '/Ryoku Linux' "$broken" || fail "missing END fence ate the kernel entry"
[[ "$(grep -c '^/Fortnite (EAC)$' "$broken")" == 1 ]] || fail "broken-fence sync did not dedup"

# --- disable removes only the managed block --------------------------------
RYOKU_EAC_FORCE=1 "$tool" disable "$conf" >/dev/null
grep -qF '/Fortnite (EAC)' "$conf" && fail "disable left the Fortnite entry behind"
grep -qF 'ryoku-eac-entry (managed)' "$conf" && fail "disable left the managed fences behind"
grep -qF '/Ryoku Linux' "$conf" || fail "disable removed the kernel entry"

# --- loader.conf default pinned, manifest recorded, drift reported --------
# Fixture kernel/initramfs so this section does not depend on the test host.
rm -f "$RYOKU_EAC_DISABLED_FILE"
mid=$(cat /etc/machine-id)
modules="$tmp/modules"
mkdir -p "$modules/9.9-1-cachyos-eac"
printf 'fake-kernel' >"$modules/9.9-1-cachyos-eac/vmlinuz"
esp2="$tmp/esp2"
mkdir -p "$esp2/EFI/cachyos-eac" "$esp2/loader/entries" "$esp2/$mid/linux-cachyos-eac"
: >"$esp2/EFI/cachyos-eac/systemd-bootx64.efi"
printf 'timeout: 3\n/Ryoku Linux\n    protocol: efi\n' >"$esp2/limine.conf"
printf 'timeout 3\ndefault other.conf\n' >"$esp2/loader/loader.conf"
printf 'fake-initramfs' >"$esp2/$mid/linux-cachyos-eac/initramfs"
RYOKU_EAC_ESP="$esp2" RYOKU_EAC_PKG=1 RYOKU_EAC_CA="$ca" \
RYOKU_EAC_MODULES_DIR="$modules" RYOKU_EAC_CMDLINE_FILE=/dev/null \
  "$tool" sync >/dev/null
grep -qx 'default cachyos-eac.conf' "$esp2/loader/loader.conf" \
  || fail "loader.conf default was not pinned to cachyos-eac.conf"
grep -qx 'timeout 3' "$esp2/loader/loader.conf" \
  || fail "loader.conf lost its untouched timeout line"
grep -q '^options ' "$esp2/loader/entries/cachyos-eac.conf" \
  || fail "EAC loader entry was not created from the fixture kernel"
[[ -f "$esp2/$mid/linux-cachyos-eac/.ryoku-eac-manifest" ]] \
  || fail "hash manifest was not recorded"

# A clean resync stays quiet.
RYOKU_EAC_ESP="$esp2" RYOKU_EAC_PKG=1 RYOKU_EAC_CA="$ca" \
RYOKU_EAC_MODULES_DIR="$modules" RYOKU_EAC_CMDLINE_FILE=/dev/null \
  "$tool" sync 2>"$tmp/err2" >/dev/null
[[ ! -s $tmp/err2 ]] || fail "clean resync warned: $(cat "$tmp/err2")"

# Tampered ESP copies are reported and the loader entry is rewritten.
printf '\ninit=/bin/evil\n' >>"$esp2/loader/entries/cachyos-eac.conf"
printf 'tampered' >>"$esp2/$mid/linux-cachyos-eac/initramfs"
RYOKU_EAC_ESP="$esp2" RYOKU_EAC_PKG=1 RYOKU_EAC_CA="$ca" \
RYOKU_EAC_MODULES_DIR="$modules" RYOKU_EAC_CMDLINE_FILE=/dev/null \
  "$tool" sync 2>"$tmp/err3" >/dev/null
grep -q 'differ from the recorded manifest' "$tmp/err3" \
  || fail "sync did not warn about ESP drift"
grep -qF 'init=/bin/evil' "$esp2/loader/entries/cachyos-eac.conf" \
  && fail "sync kept the tampered loader entry"

# --- a user LSM selection is merged, not replaced ---------------------------
esp3="$tmp/esp3"
mkdir -p "$esp3/EFI/cachyos-eac" "$esp3/loader/entries" "$esp3/$mid/linux-cachyos-eac"
: >"$esp3/EFI/cachyos-eac/systemd-bootx64.efi"
printf '/Ryoku Linux\n    protocol: efi\n' >"$esp3/limine.conf"
printf 'fake-initramfs' >"$esp3/$mid/linux-cachyos-eac/initramfs"
printf 'root=UUID=x rw lsm=landlock,lockdown,yama,apparmor quiet\n' >"$tmp/cmdline"
RYOKU_EAC_ESP="$esp3" RYOKU_EAC_PKG=1 RYOKU_EAC_CA="$ca" \
RYOKU_EAC_MODULES_DIR="$modules" RYOKU_EAC_CMDLINE_FILE="$tmp/cmdline" \
  "$tool" sync 2>"$tmp/err4" >/dev/null
grep -qF 'lsm=landlock,lockdown,yama,apparmor,integrity,bpf' \
  "$esp3/loader/entries/cachyos-eac.conf" \
  || fail "user lsm=apparmor was not merged with the EAC LSMs"
grep -q 'your kernel command line selects lsm=' "$tmp/err4" \
  || fail "lsm merge did not warn"

# --- disable persists across syncs until enable ------------------------------
RYOKU_EAC_ESP="$esp" RYOKU_EAC_PKG=1 RYOKU_EAC_CA="$ca" "$tool" disable >/dev/null
grep -qF '/Fortnite (EAC)' "$esp/limine.conf" && fail "disable left the entry"
RYOKU_EAC_ESP="$esp" RYOKU_EAC_PKG=1 RYOKU_EAC_CA="$ca" "$tool" sync >/dev/null
grep -qF '/Fortnite (EAC)' "$esp/limine.conf" \
  && fail "sync re-added a disabled entry"
RYOKU_EAC_ESP="$esp" RYOKU_EAC_PKG=1 RYOKU_EAC_CA="$ca" "$tool" enable >/dev/null
grep -qxF '/Fortnite (EAC)' "$esp/limine.conf" \
  || fail "enable did not restore the entry"

echo "limine-eac: all checks passed"
