#!/usr/bin/env bash
set -euo pipefail
here=$(cd "$(dirname "$0")" && pwd)
work=$(mktemp -d)
trap 'rm -rf -- "$work"' EXIT
export HOME="$work/home" PATH="$work/tools:/usr/bin:/bin"
repo_root="$work/repo"
bindir="$HOME/.local/bin"
state_dir="$HOME/.local/state/ryoku"
project="$HOME/.local/share/ryoku/card-studio/projects/0123456789ab/project.json"
app="$repo_root/apps/card-studio"
target="$HOME/.local/lib/ryoku-card-studio"
mkdir -p "$work/tools" "$bindir" "$state_dir" "$(dirname "$project")" "$app/licenses"
printf 'keep me\n' >"$project"
cp -a "$here"/../../apps/card-studio/{bin,release} "$app/"
echo '{}' >"$app/package.json"
echo 'notice' >"$app/licenses/NOTICE"
cat >"$work/tools/npm" <<'STUB'
#!/usr/bin/env bash
set -eu
echo "$*" >>"$HOME/npm.log"
case "$*" in
  "ci --prefer-offline") ;;
  "run build")
    [[ ! -e $HOME/fail ]] || exit 1
    mkdir -p dist dist-native dist-electron node_modules/electron/dist
    cp package.json dist/index.html
    touch dist-electron/main.mjs dist-electron/preload.cjs
    cp /usr/bin/true dist-native/lithic-desktop-json
    printf '#!/bin/sh\necho "$@"\n' >node_modules/electron/dist/electron
    chmod +x node_modules/electron/dist/electron
    ;;
  *) exit 2 ;;
esac
STUB
chmod +x "$work/tools/npm"
ln -s /usr/bin/true "$work/tools/node"

# Only run the optional step. The rest of deploy.sh manages a live session.
sed -n '/^deploy_card_studio()/,/^}/p' "$here/deploy.sh" >"$work/step.sh"
# shellcheck source=/dev/null
source "$work/step.sh"
# shellcheck disable=SC2329
say() { echo "$*"; }
# shellcheck disable=SC2329
piece() { :; }
# shellcheck disable=SC2329
piece_end() { :; }

cd "$repo_root"
git init -q -b cs/wp1
git add apps
git -c user.name=Test -c user.email=test@example.invalid commit -qm 'First tree'
touch "$HOME/fail"
deploy_card_studio 2>"$work/log"
grep -qi warning "$work/log"
[[ ! -e $bindir/ryoku-card-studio ]]
rm "$HOME/fail" "$HOME/npm.log"
deploy_card_studio
[[ $("$bindir/ryoku-card-studio" --section design) == "$target --section design" ]]
[[ $(cat "$state_dir/card-studio.tree") == "$(git rev-parse HEAD:apps/card-studio)" ]]
[[ $(cat "$HOME/npm.log") == $'ci --prefer-offline\nrun build' ]]
[[ $(cat "$project") == "keep me" ]]
git -c user.name=Test -c user.email=test@example.invalid commit --allow-empty -qm 'Unchanged app'
deploy_card_studio
[[ $(wc -l <"$HOME/npm.log") == 2 ]]
echo '{"version":"2"}' >"$app/package.json"
git -c user.name=Test -c user.email=test@example.invalid commit -qam 'New app'
touch "$HOME/fail"
deploy_card_studio 2>"$work/log"
grep -qi warning "$work/log"
[[ $(cat "$target/package.json") == '{}' && ! -x $bindir/ryoku-card-studio ]]
rm "$HOME/fail"
deploy_card_studio
cmp "$target/dist/index.html" "$app/package.json"
[[ -x $bindir/ryoku-card-studio && $(cat "$project") == "keep me" ]]
echo "Card Studio deploy passed"
