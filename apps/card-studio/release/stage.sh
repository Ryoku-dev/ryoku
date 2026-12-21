#!/usr/bin/env bash
set -euo pipefail
stage=$(realpath -m -- "${1:?usage: stage.sh <new bundle directory>}")
cd "$(dirname "$0")/.."

# Electron 43 downloads its runtime separately from npm ci.
if [[ ! -x node_modules/electron/dist/electron ]]; then
  node node_modules/electron/install.js
fi
# card-rarity.mjs is the Hub module main reads the card code with (src/render/card/build-rarity.mjs)
for file in dist/index.html dist-electron/main.mjs dist-electron/preload.cjs dist-electron/card-rarity.mjs; do
  [[ -f $file ]] || { echo "Card Studio build is missing $file" >&2; exit 1; }
done
[[ -x dist-native/lithic-desktop-json && -x node_modules/electron/dist/electron ]]
mkdir "$stage"
cp -a dist dist-electron dist-native licenses package.json "$stage/"
cp -a node_modules/electron/dist "$stage/electron"
install -Dm755 bin/ryoku-card-studio "$stage/bin/ryoku-card-studio"
chmod -R a+rX "$stage"
