#!/usr/bin/env bash
# the Store app is built once per pinned commit, not on every update (#1269)
set -euo pipefail

root=$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)
script=$root/release/packages/ryoku-desktop/ryostore-source.sh
work=$(mktemp -d)
trap 'rm -rf -- "$work"' EXIT
fail() { printf 'FAIL: %s\n' "$*" >&2; exit 1; }

revision=$(sed -n 's/^revision=//p' "$script")
source=$work/build/source-$revision
mkdir -p "$source"/{vendor,content/{subshells,fastfetch,lockscreens},tools,internal/{desktopcatalog,ui/assets},packaging,assets,cmd/ryostore-content,third_party/lithic/fonts} "$work/bin"
printf '%s\n' "$revision" > "$source/.revision"
printf '1.0.0\n' > "$source/VERSION"
touch "$source/vendor/modules.txt" "$source/tools/"{pack-native-content,test-content}.py \
  "$source/packaging/dev.ryoku.Ryostore."{desktop,metainfo.xml} "$source/assets/ryostore.svg" \
  "$source/LICENSE" "$source/cmd/ryostore-content/LICENSE" "$source/third_party/lithic/LICENSE" \
  "$source/internal/ui/assets/a-"{ATTRIBUTION,OFL}.txt "$source/third_party/lithic/fonts/a-OFL.txt"
for pair in registry:subshells fastfetch:fastfetch lockscreens:lockscreens; do
  printf '{}\n' | tee "$source/internal/desktopcatalog/${pair%%:*}.json" > "$source/content/${pair##*:}/registry.json"
done
cat > "$work/bin/go" <<GO
#!/usr/bin/env bash
case \$1 in
  env) printf '%s\namd64\n' "\${FAKE_GO:-go1}" ;;
  build)
    echo build >> "$work/builds"
    while [[ \$1 != -o ]]; do shift; done
    printf '#!/bin/sh\necho %s\n' "$revision" > "\$2"
    chmod +x "\$2" ;;
  test) [[ -z \${FAKE_GO_TEST_FAILS:-} ]] ;;
esac
GO
chmod +x "$work/bin/go"

run() { : > "$work/builds"; PATH="$work/bin:$PATH" "$script" build "$work/build" "$work/none" > "$work/log" 2>&1; }
builds() { wc -l < "$work/builds"; }

mkdir "$work/build/source-old"
run || { cat "$work/log"; fail 'the first build failed'; }
(( $(builds) == 4 )) || fail "the first run built $(builds) programs, not 4"
[[ ! -e $work/build/source-old ]] || fail 'the source of an older pin was kept'
run
(( $(builds) == 0 )) || fail 'an unchanged pin was built again'
RYOKU_CHANNEL=stable run
(( $(builds) == 4 )) || fail 'a change of channel kept the old build'
FAKE_GO=go2 run
(( $(builds) == 4 )) || fail 'a new Go kept the old build'
if FAKE_GO=go3 FAKE_GO_TEST_FAILS=1 run; then fail 'a failed check passed'; fi
FAKE_GO=go3 run
(( $(builds) == 4 )) || fail 'a build that failed its checks was taken as finished'
rm "$work/build/stage/bin/ryostore-app"
FAKE_GO=go3 run
(( $(builds) == 4 )) || fail 'a missing program was not built again'
echo 'ryostore source cache: ok'
