#!/usr/bin/env bash
set -euo pipefail
root=$(cd "$(dirname "$0")/.." && pwd)
tmp=$(mktemp -d "${TMPDIR:-/tmp}/ryoku-eq-test.XXXXXX")
trap 'rm -rf "$tmp"' EXIT
mkdir -p "$tmp/bin" "$tmp/config" "$tmp/runtime"
cat >"$tmp/bin/pw-dump" <<'EOF'
#!/bin/sh
if [ "$1" = Node ]; then printf '%s\n' '[{"id":42,"info":{"props":{"node.name":"ryoku_equalizer"}}}]'; else echo '[]'; fi
EOF
cat >"$tmp/bin/pactl" <<'EOF'
#!/bin/sh
echo test_sink
EOF
cat >"$tmp/bin/pw-cli" <<'EOF'
#!/bin/sh
printf '%s\n' "$*" >> "$EQ_LOG"
EOF
cat >"$tmp/bin/pw-metadata" <<'EOF'
#!/bin/sh
exit 0
EOF
chmod +x "$tmp/bin/"*
export PATH="$tmp/bin:$PATH" XDG_CONFIG_HOME="$tmp/config" XDG_RUNTIME_DIR="$tmp/runtime" EQ_LOG="$tmp/graph.log"
eq="$root/ryoku/shell/scripts/ryoku-eq"
"$eq" set-curve -12 -9 -6 -3 0 3 6 9 12 50
jq -e '[.b1,.b2,.b3,.b4,.b5,.b6,.b7,.b8,.b9,.b10] == [-12,-9,-6,-3,0,3,6,9,12,12] and .on and .preset == "Custom"' "$tmp/config/ryoku/equalizer.json" >/dev/null
[ "$(wc -l < "$EQ_LOG")" -eq 1 ]
grep -q 'eq_band_1:Gain.*eq_band_10:Gain' "$EQ_LOG"
before=$(sha256sum "$tmp/config/ryoku/equalizer.json")
if "$eq" set-curve 1 2 3 4 5 6 7 8 9 bad >/dev/null 2>&1; then echo 'invalid curve accepted' >&2; exit 1; fi
[ "$before" = "$(sha256sum "$tmp/config/ryoku/equalizer.json")" ]
pids=()
for i in $(seq 1 10); do "$eq" set-band "$i" "$i" & pids+=("$!"); done
for pid in "${pids[@]}"; do wait "$pid"; done
jq -e '[.b1,.b2,.b3,.b4,.b5,.b6,.b7,.b8,.b9,.b10] == [1,2,3,4,5,6,7,8,9,10]' "$tmp/config/ryoku/equalizer.json" >/dev/null
echo 'equalizer curve and concurrent writes: ok'
