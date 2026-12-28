#!/usr/bin/env bash
# A Fedora fetch hook that fails on a transient network error is run again,
# up to three times with 15s and 30s waits; a hook that always fails ends the
# package with its last message still visible. A hook that fails its checksum
# exits 65 and is never asked again. This test is offline.
set -euo pipefail

ROOT=${RYOKU_PATH:-$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)}
fail() { echo "fedora-fetch-hook-retry: $*" >&2; exit 1; }

sleep() { waits+=("$1"); }
# shellcheck source=../fedora/packages/rpm/fetch/release-source.sh
source "$ROOT/fedora/packages/rpm/fetch/release-source.sh"

work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
sources=$work/sources
mkdir -p "$sources"

cat > "$work/fail-once.sh" <<'HOOK'
#!/usr/bin/env bash
set -euo pipefail
printf '%s\n' "$RYOKU_CHANNEL" "$RYOKU_FETCH_TREE" "$RYOKU_FETCH_SOURCES" > "$RYOKU_FETCH_SOURCES/env.txt"
if [[ -e $RYOKU_FETCH_SOURCES/.seen ]]; then exit 0; fi
: > "$RYOKU_FETCH_SOURCES/.seen"
echo "fail-once.sh: fatal: unable to access https://github.com/x/y.git: Recv failure" >&2
exit 1
HOOK
cat > "$work/always.sh" <<'HOOK'
#!/usr/bin/env bash
printf 'try\n' >> "$RYOKU_FETCH_SOURCES/attempts.txt"
echo "always.sh: fatal: unable to access https://github.com/x/y.git: Could not resolve host" >&2
exit 1
HOOK
printf 'bytes that do not match the pin\n' > "$work/blob.tar.gz"
cat > "$work/badsum.sh" <<HOOK
#!/usr/bin/env bash
set -euo pipefail
# shellcheck source=../fedora/packages/rpm/fetch/release-source.sh
source "$ROOT/fedora/packages/rpm/fetch/release-source.sh"
printf 'try\n' >> "\$RYOKU_FETCH_SOURCES/tries.txt"
fetch_pinned_source "file://$work/blob.tar.gz" "\$RYOKU_FETCH_SOURCES/blob.tar.gz" \\
	0000000000000000000000000000000000000000000000000000000000000000
HOOK
chmod +x "$work/fail-once.sh" "$work/always.sh" "$work/badsum.sh"

waits=()
if ! run_fetch_hook demo "$work/fail-once.sh" testing "$work/tree" "$sources"; then
	fail "a hook that fails once must pass on the second run"
fi
[[ ${waits[*]} == 15 ]] || fail "expected one 15s wait, got: ${waits[*]-none}"
[[ $(head -n 1 "$sources/env.txt") == testing ]] || fail "RYOKU_CHANNEL not passed"
[[ $(sed -n 2p "$sources/env.txt") == "$work/tree" ]] || fail "RYOKU_FETCH_TREE not passed"
[[ $(sed -n 3p "$sources/env.txt") == "$sources" ]] || fail "RYOKU_FETCH_SOURCES not passed"

waits=()
log=$work/always.log
if run_fetch_hook demo "$work/always.sh" local "$work/tree" "$sources" 2>"$log"; then
	fail "a hook that always fails must not pass"
fi
[[ $(wc -l < "$sources/attempts.txt") == 3 ]] \
	|| fail "expected three runs, got $(wc -l < "$sources/attempts.txt")"
[[ ${waits[*]} == "15 30" ]] || fail "expected waits 15 and 30, got: ${waits[*]-none}"
[[ $(grep -c 'retrying in' "$log") == 2 ]] \
	|| fail "expected two retry notices, got $(grep -c 'retrying in' "$log")"
tail -n 1 "$log" | grep -q 'Could not resolve host' \
	|| fail "the last failure message must be the final line of the log"

waits=()
log=$work/badsum.log
if run_fetch_hook demo "$work/badsum.sh" local "$work/tree" "$sources" 2>"$log"; then
	fail "a hook whose source fails its checksum must not pass"
fi
[[ $(wc -l < "$sources/tries.txt") == 1 ]] \
	|| fail "a wrong checksum was asked again: $(wc -l < "$sources/tries.txt") runs"
[[ ${#waits[@]} == 0 ]] || fail "a wrong checksum must not wait, got: ${waits[*]}"
! grep -q 'retrying in' "$log" || fail "a wrong checksum must not print a retry notice"
tail -n 1 "$log" | grep -q 'checksum mismatch' \
	|| fail "the checksum line must be the last line of the log"

echo "fedora-fetch-hook-retry: fetch hooks are re-run up to three times, a wrong checksum stops at once, and the last error stays visible"
