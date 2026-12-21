#!/usr/bin/env bash
set -euo pipefail
here=$(cd "$(dirname "$0")" && pwd)
work=$(mktemp -d)
window=
trap 'if [[ -n $window ]]; then kill "$window" 2>/dev/null || true; fi; rm -rf -- "$work"' EXIT
export HOME="$work/home" PATH="$work/tools:/usr/bin:/bin"
repo_root="$work/repo"
bindir="$HOME/.local/bin"
state_dir="$HOME/.local/state/ryoku"
project="$HOME/.local/share/ryoku/card-studio/projects/0123456789ab/project.json"
app="$repo_root/apps/card-studio"
target="$HOME/.local/lib/ryoku-card-studio"
lithic="$repo_root/docs/lithic/library/go"
# any Hub file the app imports through @hub/
hubjs="$repo_root/ryoku/hub/quickshell/lib/shared.js"
# the Lithic mark the card draws
mark="$repo_root/docs/lithic/library/qml/Lithic/RyokuMark.qml"
mkdir -p "$work/tools" "$bindir" "$state_dir" "$(dirname "$project")" "$app/licenses" "$lithic" "$(dirname "$hubjs")" "$(dirname "$mark")"
printf 'keep me\n' >"$project"
echo v1 >"$lithic/main.go"
echo v1 >"$mark"
echo v1 >"$hubjs"
cp -a "$here"/../../apps/card-studio/{bin,release,.gitignore} "$app/"
echo '{}' >"$app/package.json"
echo 'notice' >"$app/licenses/NOTICE"
cat >"$work/tools/npm" <<'STUB'
#!/usr/bin/env bash
set -eu
echo "$*" >>"$HOME/npm.log"
case "$*" in
  "ci --prefer-offline")
    if [[ -e $HOME/hang-ci ]]; then
      echo $$ >"$HOME/npm.pid"
      sleep 30 &
      echo $! >"$HOME/sleep.pid"
      wait
    fi
    [[ ! -e $HOME/interrupt-ci ]] || exit 130
    [[ ! -e $HOME/fail-ci ]]
    # An editor saves while the build runs
    [[ ! -e $HOME/edit-during-ci ]] || echo '{"edit":"half"}' >package.json
    ;;
  "run build")
    [[ ! -e $HOME/fail ]] || exit 1
    mkdir -p dist dist-native dist-electron node_modules/electron/dist
    cp package.json dist/index.html
    touch dist-electron/main.mjs dist-electron/preload.cjs dist-electron/card-rarity.mjs
    if [[ -e $HOME/fail-stage ]]; then rm dist-electron/preload.cjs; fi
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
piece() { echo "$*" >>"$HOME/pieces.log"; }
# shellcheck disable=SC2329
piece_end() { :; }
# shellcheck disable=SC2329
piece_note() { echo "$*" >>"$HOME/notes.log"; }
# The tools dir cannot hide a go that /usr/bin has, so a flag does it
# shellcheck disable=SC2329
command() {
  if [[ ${1:-} == -v && -e $HOME/no-$2 ]]; then return 1; fi
  builtin command "$@"
}
failed="$state_dir/card-studio.failed"

# The deploy key: one tree holding the app, the Hub QML it imports, the
# Lithic exporter it builds and the Lithic mark it draws
key() {
  printf '040000 tree %s\tapp\n040000 tree %s\thub\n040000 tree %s\tlithic\n100644 blob %s\tmark\n' \
    "$(git rev-parse HEAD:apps/card-studio)" "$(git rev-parse HEAD:ryoku/hub/quickshell)" \
    "$(git rev-parse HEAD:docs/lithic/library/go)" "$(git rev-parse HEAD:docs/lithic/library/qml/Lithic/RyokuMark.qml)" | git mktree
}

cd "$repo_root"
git init -q -b cs/wp1
git add apps docs ryoku
git -c user.name=Test -c user.email=test@example.invalid commit -qm 'First tree'
mv "$app/package.json" "$work/package.json"
deploy_card_studio 2>"$work/log"
[[ ! -s $work/log && ! -e $HOME/npm.log && ! -e $bindir/ryoku-card-studio ]]
mv "$work/package.json" "$app/package.json"
# A missing tool skips the build before npm runs and the summary says why
for tool in go node npm; do
  touch "$HOME/no-$tool"
  : >"$HOME/notes.log"
  deploy_card_studio >"$work/out" 2>"$work/log"
  [[ ! -e $HOME/npm.log && ! -e $bindir/ryoku-card-studio ]]
  grep -q "needs $tool" "$HOME/notes.log"
  grep -q "needs $tool" "$work/out"
  rm "$HOME/no-$tool"
done
# A machine with none of the three never builds it, so it hears nothing
touch "$HOME/no-go" "$HOME/no-node" "$HOME/no-npm"
: >"$HOME/notes.log"
rm -f "$HOME/pieces.log"
deploy_card_studio >"$work/out" 2>"$work/log"
[[ ! -s $work/out && ! -s $work/log && ! -s $HOME/notes.log && ! -e $HOME/pieces.log && ! -e $HOME/npm.log ]]
rm "$HOME/no-go" "$HOME/no-node" "$HOME/no-npm"
touch "$HOME/fail"
deploy_card_studio 2>"$work/log"
grep -qi warning "$work/log"
[[ ! -e $bindir/ryoku-card-studio ]]
# A tree that failed is not retried for a day, and the summary says so
failed_at=$(<"$failed")
rm "$HOME/fail" "$HOME/npm.log"
touch "$HOME/hang-ci"
: >"$HOME/notes.log"
deploy_card_studio >"$work/out" 2>"$work/log"
[[ ! -e $HOME/npm.log ]] && grep -q "failed to build" "$HOME/notes.log"
[[ $(<"$failed") == "$failed_at" ]]
# The skip line says how to retry now
grep -q 'RYOKU_CARD_STUDIO_RETRY=1' "$work/out" && grep -q 'card-studio.failed' "$work/out"
# After a day it tries again, and the timeout bounds a hung npm
echo "${failed_at% *} $(($(date +%s) - 90000))" >"$failed"
SECONDS=0
RYOKU_CARD_STUDIO_TIMEOUT=1 deploy_card_studio 2>"$work/log"
((SECONDS < 20)) && grep -qi warning "$work/log" && [[ $(<"$HOME/npm.log") == "ci --prefer-offline" ]]
# The timeout ends npm and what npm started
! kill -0 "$(<"$HOME/npm.pid")" 2>/dev/null && ! kill -0 "$(<"$HOME/sleep.pid")" 2>/dev/null
rm "$HOME/hang-ci" "$HOME/npm.log" "$HOME/npm.pid" "$HOME/sleep.pid" "$failed"
# An update the person interrupted is not a failed tree: nothing is remembered
touch "$HOME/interrupt-ci"
deploy_card_studio 2>"$work/log"
[[ ! -e $failed ]] && [[ $(<"$HOME/npm.log") == "ci --prefer-offline" ]]
rm "$HOME/interrupt-ci" "$HOME/npm.log"
# A remembered failure can be skipped once with RYOKU_CARD_STUDIO_RETRY=1
echo "$(git rev-parse HEAD >/dev/null; key) $(date +%s)" >"$failed"
touch "$HOME/hang-ci"
RYOKU_CARD_STUDIO_RETRY=1 RYOKU_CARD_STUDIO_TIMEOUT=1 deploy_card_studio 2>"$work/log"
[[ $(<"$HOME/npm.log") == "ci --prefer-offline" ]]
rm "$HOME/hang-ci" "$HOME/npm.log" "$HOME/npm.pid" "$HOME/sleep.pid" "$failed"
# Ctrl-C reaches the whole foreground group but not timeout's own group: the step, npm and its
# child must stop at once, with nothing remembered and no later step run
{
  declare -p repo_root bindir state_dir HOME PATH
  declare -f say piece piece_end piece_note command deploy_card_studio
  echo 'deploy_card_studio'
} >"$work/runner.sh"
touch "$HOME/hang-ci"
# shellcheck disable=SC2016 # the perl program is not shell
# perl gives the runner a default SIGINT even though this shell started it in the background
setsid perl -e '$SIG{INT}="DEFAULT"; exec @ARGV' bash "$work/runner.sh" >/dev/null 2>&1 &
runner=$!
for _ in {1..100}; do [[ -s $HOME/sleep.pid ]] && break; sleep 0.1; done
npm_pid=$(<"$HOME/npm.pid")
sleep_pid=$(<"$HOME/sleep.pid")
kill -INT -- "-$runner"
SECONDS=0
rc=0
wait "$runner" || rc=$?
((SECONDS < 5 && rc == 130))
for _ in {1..50}; do kill -0 "$npm_pid" 2>/dev/null || kill -0 "$sleep_pid" 2>/dev/null || break; sleep 0.1; done
! kill -0 "$npm_pid" 2>/dev/null && ! kill -0 "$sleep_pid" 2>/dev/null
[[ ! -e $failed && $(<"$HOME/npm.log") == "ci --prefer-offline" && -z $(find "$target" -name '.stage.*' 2>/dev/null) ]]
rm "$HOME/hang-ci" "$HOME/npm.log" "$HOME/npm.pid" "$HOME/sleep.pid"
deploy_card_studio
first=$(key)
[[ $(readlink "$target/current") == "$first" ]]
[[ $("$bindir/ryoku-card-studio" --section design) == "$target/$first --section design" ]]
[[ $(cat "$state_dir/card-studio.tree") == "$first" ]]
[[ $(cat "$HOME/npm.log") == $'ci --prefer-offline\nrun build' ]]
[[ $(cat "$project") == "keep me" ]]
git -c user.name=Test -c user.email=test@example.invalid commit --allow-empty -qm 'Unchanged app'
deploy_card_studio
[[ $(wc -l <"$HOME/npm.log") == 2 ]]
echo 'local edit' >"$app/untracked.ts"
deploy_card_studio
dirty=$(readlink "$target/current")
[[ $dirty != "$first" && $(wc -l <"$HOME/npm.log") == 4 ]]
[[ $(git status --porcelain) == "?? apps/card-studio/untracked.ts" ]]
rm "$app/untracked.ts"
deploy_card_studio
[[ $(readlink "$target/current") == "$first" && $(wc -l <"$HOME/npm.log") == 4 ]]
[[ -z $(git status --porcelain) ]]
echo '{"version":"2"}' >"$app/package.json"
git -c user.name=Test -c user.email=test@example.invalid commit -qam 'New app'
second=$(key)
for failure in fail-ci fail fail-stage; do
  touch "$HOME/$failure"
  deploy_card_studio 2>"$work/log"
  grep -qi warning "$work/log"
  [[ $(cut -d' ' -f1 "$failed") == "$second" ]]
  rm "$failed"
  [[ $(cat "$state_dir/card-studio.tree") == "$first" ]]
  [[ $("$bindir/ryoku-card-studio") == "$target/$first" && ! -e $target/$second ]]
  [[ $(cat "$project") == "keep me" ]]
  rm "$HOME/$failure"
done
deploy_card_studio
cmp "$target/current/dist/index.html" "$app/package.json"
[[ $(readlink "$target/current") == "$second" && $(readlink "$target/previous") == "$first" ]]
[[ $("$bindir/ryoku-card-studio") == "$target/$second" ]]
git restore --source=HEAD^ -- apps/card-studio/package.json
git -c user.name=Test -c user.email=test@example.invalid commit -qam 'Rollback'
touch "$HOME/fail-ci"
deploy_card_studio
rm -f "$failed"
[[ $(readlink "$target/previous") == "$second" && $(cat "$project") == "keep me" ]]
[[ $("$bindir/ryoku-card-studio") == "$target/$first" ]]
rm "$HOME/fail-ci"
# A window reads its bundle on demand, so cleanup spares one in use
(exec -a "$target/$second/electron/electron" sleep 30) &
window=$!
for edit in one two; do
  echo "$edit" >"$app/untracked.ts"
  deploy_card_studio
done
[[ -d $target/$second ]]
kill "$window"
wait "$window" || true
window=
echo three >"$app/untracked.ts"
deploy_card_studio
[[ ! -e $target/$second && ! -e $target/$first && $(find "$target" -mindepth 1 -maxdepth 1 | wc -l) == 4 ]]
rm "$app/untracked.ts"
# An edit saved during the build is not stored under the tree hashed before it
touch "$HOME/edit-during-ci"
deploy_card_studio 2>"$work/log"
rm "$HOME/edit-during-ci"
grep -qi warning "$work/log"
[[ ! -e $target/$first && ! -e $failed ]]
git checkout -q -- apps/card-studio/package.json
deploy_card_studio
cmp "$target/current/dist/index.html" "$app/package.json"
[[ $(readlink "$target/current") == "$first" ]]
# The bundle ships the Lithic exporter, so a Lithic-only commit rebuilds it
echo v2 >"$lithic/main.go"
git -c user.name=Test -c user.email=test@example.invalid commit -qam 'Lithic only'
builds=$(wc -l <"$HOME/npm.log")
deploy_card_studio
[[ $(readlink "$target/current") == "$(key)" && $(wc -l <"$HOME/npm.log") == $((builds + 2)) ]]
# The bundle holds the Hub JavaScript it imports, so a Hub-only commit rebuilds it
echo v2 >"$hubjs"
git -c user.name=Test -c user.email=test@example.invalid commit -qam 'Hub only'
builds=$(wc -l <"$HOME/npm.log")
deploy_card_studio
[[ $(readlink "$target/current") == "$(key)" && $(wc -l <"$HOME/npm.log") == $((builds + 2)) ]]
# The card draws Lithic's mark from its QML, so a mark-only commit rebuilds it
echo v2 >"$mark"
git -c user.name=Test -c user.email=test@example.invalid commit -qam 'Mark only'
builds=$(wc -l <"$HOME/npm.log")
deploy_card_studio
[[ $(readlink "$target/current") == "$(key)" && $(wc -l <"$HOME/npm.log") == $((builds + 2)) ]]
# Exercise the workflow's change filter on commits that touch only a file
# outside the app that its job builds or tests, such as the ryoku-hub Go
# its npm test builds. A checkout without the app must still skip its npm job.
workflow="$here/../../.github/workflows/apps.yml"
sed -n '/^          set -euo pipefail$/,/^          done$/p' "$workflow" | sed -n '1,/^          done$/p' >"$work/changes.sh"
mkdir -p ryoku/shell ryoku/hub/backend ryoku/i18n docs/lithic/library/qml/Lithic
for path in ryoku/shell/deploy.sh ryoku/shell/deploy-card-studio.test.sh docs/lithic/library/go/main.go docs/lithic/library/qml/Lithic/RyokuMark.qml ryoku/hub/quickshell/lib/shared.js ryoku/hub/backend/studiocli.go ryoku/i18n/langs.json; do
  trigger=$path
  [[ $path != docs/lithic/library/go/* ]] || trigger='docs/lithic/library/go/**'
  [[ $path != docs/lithic/library/qml/* ]] || trigger='docs/lithic/library/qml/Lithic/**'
  [[ $path != ryoku/hub/quickshell/* ]] || trigger='ryoku/hub/quickshell/**'
  [[ $path != ryoku/hub/backend/* ]] || trigger='ryoku/hub/backend/**'
  [[ $path != ryoku/i18n/* ]] || trigger='ryoku/i18n/**'
  [[ $(grep -Fc "      - '$trigger'" "$workflow") == 2 ]]
  echo change >>"$path"
  git add "$path"
  git -c user.name=Test -c user.email=test@example.invalid commit -qm 'Deploy only'
  PR_BASE=HEAD^ GITHUB_OUTPUT="$work/result" bash "$work/changes.sh" >/dev/null
  grep -qx card-studio=true "$work/result"
  rm "$work/result"
done
rm "$app/package.json"
PR_BASE=HEAD^ GITHUB_OUTPUT="$work/result" bash "$work/changes.sh" >/dev/null
grep -qx card-studio=false "$work/result"
echo "Card Studio deploy passed"
