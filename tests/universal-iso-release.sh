#!/usr/bin/env bash
# The universal image publishes under its own pointer, and only after every
# package channel it installs from serves the release.
set -euo pipefail
cd "$(dirname "$0")/.."
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
fail() { echo "FAIL: $1" >&2; exit 1; }

# --- manifest ---------------------------------------------------------------
iso=ryoku-2026.12.13-r7-abcdef0-x86_64-v2.0.0-universal.iso
echo image >"$work/$iso"
echo signature >"$work/$iso.sig"
RYOKU_ISO_VARIANT=universal RYOKU_ISO_PUBLIC_BASE=https://iso.example bin/ryoku-iso-manifest "$work/$iso" >/dev/null
jq -e --arg iso "$iso" '.installer_ref == "v2.0.0" and .variant == "universal" and .files.iso == $iso
  and .urls.latest == "https://iso.example/latest-universal.json"' "$work/latest-universal.json" >/dev/null ||
  fail 'wrong universal manifest'
[[ -s $work/latest-universal.js && ! -e $work/latest.json ]] || fail 'the universal image replaced the Arch pointer'

# --- package gate -----------------------------------------------------------
mkdir -p "$work/bin" "$work/bucket"/{x86_64,void/x86_64}
cat >"$work/bin/rclone" <<'SH'
#!/usr/bin/env bash
cat "${2#remote:}"
SH
# Void lands during the first pause.
cat >"$work/bin/sleep" <<'SH'
#!/usr/bin/env bash
[[ -z ${VOID_LANDS:-} ]] || echo '{"release":"v2.0.0"}' >"$VOID_LANDS"
SH
chmod +x "$work/bin/"*
export PATH="$work/bin:$PATH" RYOKU_AWAIT_TRIES=2
void=$work/bucket/void/x86_64/release.json
wait_for() { bin/ryoku-await-release "remote:$work/bucket" v2.0.0 x86_64 void/x86_64 >"$work/out" 2>&1; }
echo '{"release":"v2.0.0"}' >"$work/bucket/x86_64/release.json"
! wait_for || fail 'passed with no Void release'
echo '{"release":"v1.1.0"}' >"$void"
! wait_for || fail 'passed with an older Void release'
grep -Fq 'void/x86_64 (v1.1.0)' "$work/out" || fail 'did not name the late channel'
VOID_LANDS=$void wait_for || fail 'did not pass once Void landed'
echo 'universal ISO release: PASS'
