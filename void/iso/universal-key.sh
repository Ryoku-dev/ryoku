#!/usr/bin/env bash
# Materialize the repository's pinned public key outside the live trust store.
set -euo pipefail
here=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)
[[ $# == 1 && -n $1 ]] || { echo "usage: $0 <key directory>" >&2; exit 2; }
universal_key=$1/0f:fa:c3:8e:fd:cd:c9:52:88:f0:34:ca:df:6c:c6:fa.plist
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
