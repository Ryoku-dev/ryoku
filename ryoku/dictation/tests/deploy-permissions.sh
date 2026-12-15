#!/usr/bin/env bash
set -euo pipefail

tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
src="$tmp/repo"
dest="$tmp/root"
pkg="$src/release/packages/ryoku-dictation"
mkdir -p "$src/ryoku/dictation" "$pkg" "$src/system/services" "$tmp/bin"
cp "$(dirname "$0")/../deploy.sh" "$src/ryoku/dictation/"
touch "$src/system/services/manifest.tsv"
printf '#!/bin/bash\necho systemd\n' > "$tmp/bin/ryoku-host"
for tool in cmake ninja c++ glslc pkg-config; do
  ln -s /usr/bin/true "$tmp/bin/$tool"
done
cat > "$pkg/payload.sh" <<'SCRIPT'
#!/bin/bash
set -eu
[[ $1 == install ]] || exit 0
mkdir -p "$2/usr/lib/ryoku/dictation"
install -Dm755 /usr/bin/true "$2/usr/bin/ryoku-dictate"
install -m755 /usr/bin/true "$2/usr/lib/ryoku/dictation/test.so.1"
ln -s test.so.1 "$2/usr/lib/ryoku/dictation/test.so"
SCRIPT
chmod 755 "$pkg/payload.sh" "$tmp/bin/ryoku-host"
install -d -m755 "$dest/usr/lib"
install -d -m751 "$dest/usr/share"
(
  umask 077
  DESTDIR="$dest" PATH="$tmp/bin:$PATH" bash "$src/ryoku/dictation/deploy.sh" --no-reload
)
[[ $(stat -c %a "$dest/usr/lib") == 755 ]]
[[ $(stat -c %a "$dest/usr/share") == 751 ]]
[[ $(stat -c %a "$dest/usr/lib/ryoku/dictation") == 755 ]]
[[ $(stat -c %a "$dest/usr/bin/ryoku-dictate") == 755 ]]
[[ $(readlink "$dest/usr/lib/ryoku/dictation/test.so") == test.so.1 ]]
