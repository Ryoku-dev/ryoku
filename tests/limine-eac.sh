#!/usr/bin/env bash
# fixture test for ryoku-eac-entry: the fenced Limine entry and its idempotent
# sync. RYOKU_EAC_FORCE bypasses the package gate so no real boot files are read.
set -euo pipefail

here="$(cd "$(dirname "$0")" && pwd)"
tool="$here/../system/boot/limine/ryoku-eac-entry"
tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT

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

echo "limine-eac: all checks passed"
