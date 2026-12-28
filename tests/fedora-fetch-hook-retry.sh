#!/usr/bin/env bash
# A Fedora fetch hook that fails on a transient network error is run again,
# up to three times with 15s and 30s waits; a hook that always fails ends the
# package with its last message still visible. A hook that fails its checksum
# or meets a 404 exits 65 and is never asked again. This test is offline.
set -euo pipefail

ROOT=${RYOKU_PATH:-$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)}
fail() { echo "fedora-fetch-hook-retry: $*" >&2; exit 1; }

sleep() { waits+=("$1"); }
# shellcheck source=../fedora/packages/rpm/fetch/release-source.sh
source "$ROOT/fedora/packages/rpm/fetch/release-source.sh"

work=$(mktemp -d)
trap '[[ -z ${srv_pid:-} ]] || kill "$srv_pid" 2>/dev/null || true; rm -rf "$work"' EXIT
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

# release-source.sh takes https only, so the local server needs a certificate
openssl req -x509 -newkey rsa:2048 -nodes -days 1 \
	-keyout "$work/tls.pem" -out "$work/tls.pem" \
	-subj '/CN=127.0.0.1' -addext 'subjectAltName=IP:127.0.0.1' 2>/dev/null \
	|| fail "openssl could not make the fixture certificate"
printf 'payload bytes for the flaky server\n' > "$work/served.tar.gz"
sum=$(sha256sum "$work/served.tar.gz")
sum=${sum%% *}
cat > "$work/server.py" <<'PY'
import http.server
import json
import pathlib
import ssl
import sys
root, portfile = pathlib.Path(sys.argv[1]), pathlib.Path(sys.argv[2])
scen = json.loads((root / 'scenarios.json').read_text())
class Handler(http.server.BaseHTTPRequestHandler):
    protocol_version = 'HTTP/1.0'
    def do_GET(self):
        (root / 'asks.txt').open('a').write(self.path + '\n')
        mode = scen.get(self.path, 'always404')
        times = (root / 'asks.txt').read_text().splitlines().count(self.path)
        if mode == 'always404' or (mode != 'ok' and times <= 1):
            self.send_error(int(mode) if mode != 'always404' else 404)
            return
        body = (root / 'served.tar.gz').read_bytes()
        self.send_response(200)
        self.send_header('Content-Length', str(len(body)))
        self.end_headers()
        self.wfile.write(body)
    def log_message(self, *args):
        pass
server = http.server.ThreadingHTTPServer(('127.0.0.1', 0), Handler)
ctx = ssl.SSLContext(ssl.PROTOCOL_TLS_SERVER)
ctx.load_cert_chain(str(root / 'tls.pem'))
server.socket = ctx.wrap_socket(server.socket, server_side=True)
portfile.write_text('%d\n' % server.server_address[1])
server.serve_forever()
PY
printf '{"/missing.tar.gz": "always404", "/slow503.tar.gz": "503", "/slow429.tar.gz": "429"}' \
	> "$work/scenarios.json"
: > "$work/asks.txt"
python3 "$work/server.py" "$work" "$work/port" &
srv_pid=$!
until [[ -s $work/port ]]; do
	kill -0 "$srv_pid" 2>/dev/null || fail "the local http.server died"
	command sleep 0.1
done
port=$(cat "$work/port")
export CURL_CA_BUNDLE=$work/tls.pem
base=https://127.0.0.1:$port

for case_name in http404 http503 http429; do
case $case_name in
	http404) url=$base/missing.tar.gz ;;
	http503) url=$base/slow503.tar.gz ;;
	http429) url=$base/slow429.tar.gz ;;
esac
cat > "$work/$case_name.sh" <<HOOK
#!/usr/bin/env bash
set -euo pipefail
# shellcheck source=../fedora/packages/rpm/fetch/release-source.sh
source "$ROOT/fedora/packages/rpm/fetch/release-source.sh"
printf 'try\n' >> "\$RYOKU_FETCH_SOURCES/$case_name.txt"
fetch_pinned_source "$url" "\$RYOKU_FETCH_SOURCES/$case_name.tar.gz" \\
	$sum
HOOK
chmod +x "$work/$case_name.sh"
done

waits=()
log=$work/http404.log
rc=0
run_fetch_hook demo "$work/http404.sh" local "$work/tree" "$sources" 2>"$log" || rc=$?
[[ $rc == 65 ]] || fail "a 404 download must end the hook with 65, got $rc"
[[ $(wc -l < "$sources/http404.txt") == 1 ]] || fail "the hook ran again after a 404"
[[ $(grep -c '^/missing.tar.gz$' "$work/asks.txt") == 1 ]] || fail "a 404 was asked more than once"
[[ ${#waits[@]} == 0 ]] || fail "a 404 must not wait, got: ${waits[*]}"
! grep -q 'retrying in' "$log" || fail "a 404 must not print a retry notice"

waits=()
log=$work/http503.log
if ! run_fetch_hook demo "$work/http503.sh" local "$work/tree" "$sources" 2>"$log"; then
	fail "a 503 that answers on the second ask must pass: $(tail -n 1 "$log")"
fi
[[ $(grep -c '^/slow503.tar.gz$' "$work/asks.txt") == 2 ]] \
	|| fail "a 503 must be asked again inside one hook run, got $(grep -c '^/slow503' "$work/asks.txt") asks"
[[ $(wc -l < "$sources/http503.txt") == 1 ]] || fail "the hook ran more than once for a 503"
[[ -f $sources/http503.tar.gz ]] || fail "the 503 download did not land"
[[ ${#waits[@]} == 0 ]] || fail "a retried 503 must not make the hook wait, got: ${waits[*]}"

waits=()
log=$work/http429.log
if ! run_fetch_hook demo "$work/http429.sh" local "$work/tree" "$sources" 2>"$log"; then
	fail "a 429 that answers on the second ask must pass: $(tail -n 1 "$log")"
fi
[[ $(grep -c '^/slow429.tar.gz$' "$work/asks.txt") == 2 ]] \
	|| fail "a 429 must be asked again inside one hook run, got $(grep -c '^/slow429' "$work/asks.txt") asks"
[[ -f $sources/http429.tar.gz ]] || fail "the 429 download did not land"

echo "fedora-fetch-hook-retry: fetch hooks are re-run up to three times, a wrong checksum stops at once, a 404 ends the hook with 65 at the first ask, and 503 and 429 are asked again"
