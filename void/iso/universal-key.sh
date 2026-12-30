#!/usr/bin/env bash
# Materialize the repository's pinned public key outside the live trust store.
set -euo pipefail
here=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)
[[ $# == 1 && -n $1 ]] || { echo "usage: $0 <key directory>" >&2; exit 2; }
universal_key=$1/24:31:74:2d:c9:be:6e:67:29:4b:1a:54:8c:54:9a:e7.plist
mkdir -p "${universal_key%/*}"
encoded=$(base64 "$here/../packages/repo/universal.pub")
cat > "$universal_key" <<EOF
<?xml version="1.0" encoding="UTF-8"?>
<plist version="1.0">
<dict>
	<key>public-key</key>
	<data>$encoded</data>
	<key>public-key-size</key>
	<integer>4096</integer>
	<key>signature-by</key>
	<string>UniversalRepository</string>
	<key>signature-type</key>
	<string>rsa</string>
</dict>
</plist>
EOF
printf '%s\n' "$universal_key"
