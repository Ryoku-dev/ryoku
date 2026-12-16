#!/usr/bin/env bash
# First-party apps move into apps/<name>/ with `git subtree add`, history and all.
# Their old commits must not reach the desktop's release notes, superseded
# versions, Discord feed or push checks, and the compositor gate must leave apps/
# alone. This builds a desktop, imports an app with a higher root VERSION, Note:
# trailers, long subjects, a ShellCheck warning and a compositor probe, and runs
# the real tools on it. Last, the workflows keep apps/ out of the publishes.
set -uo pipefail

ROOT=$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
fail=0
check() { if [[ $1 == "$2" ]]; then echo "  ok: $3"; else echo "::error::FAIL: $3 (got '$1' want '$2')" >&2; fail=1; fi; }
has() { if grep -qE -- "$2" <<<"$1"; then echo "  ok: $3"; else echo "::error::FAIL: $3 (no '$2')" >&2; fail=1; fi; }
lacks() { if grep -qE -- "$2" <<<"$1"; then echo "::error::FAIL: $3 (found '$2')" >&2; fail=1; else echo "  ok: $3"; fi; }

export GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_NOSYSTEM=1
export GIT_AUTHOR_NAME=Dev GIT_AUTHOR_EMAIL=dev@example.com GIT_COMMITTER_NAME=Dev GIT_COMMITTER_EMAIL=dev@example.com
export GITHUB_REPOSITORY=Ryoku-dev/ryoku GITHUB_SERVER_URL=https://github.com
unset DISCORD_WEBHOOK

app="$work/app"
git init -q -b unstable-dev "$app"
a() { git -C "$app" "$@"; }
mkdir -p "$app/bin"
echo 2.13.4 >"$app/VERSION"
printf '#!/bin/bash\necho "$root"\n' >"$app/bin/launch"
printf 'package main\n\nconst probe = "hyprctl"\n' >"$app/windows.go"
a add -A
a commit -q -m "[ryoku] Let the owner choose the computer use model and use Ember by default" \
  -m "Note: New: the app chooses its own model"
echo 2.13.5 >"$app/VERSION"
a commit -q -am "[ryoku] bump" -m "Note: Fixed: an app-only fix"
app_tip=$(a rev-parse HEAD)

desk="$work/desk"
git init -q -b unstable-dev "$desk"
d() { git -C "$desk" "$@"; }
echo 2.1.0 >"$desk/VERSION"
d add VERSION
d commit -q -m "[release] cut 2.1.0"
rolled_back=$(d rev-parse HEAD)
echo 2.0.0 >"$desk/VERSION"
d commit -q -am "[release] roll back to 2.0.0"
git init -q --bare "$work/origin.git"
d remote add origin "$work/origin.git"
d push -q origin unstable-dev
base=$(d rev-parse HEAD)
d commit -q --allow-empty -m "[ryoku] dock: pin apps" -m "Note: New: pin an app from its menu"

# the merge `git subtree add` makes: the app tip as second parent, its tree
# under the prefix and the git-subtree-* trailers
if [[ -z ${NO_GIT_SUBTREE:-} && -x "$(git --exec-path)/git-subtree" ]]; then
  d subtree add -q --prefix=apps/app "$app" unstable-dev >/dev/null 2>&1
else
  echo "  note: building the subtree merge by hand"
  d fetch -q "$app" unstable-dev
  d read-tree --prefix=apps/app -u "$app_tip"
  mainline=$(d rev-parse HEAD)
  d update-ref HEAD "$(d commit-tree "$(d write-tree)" -p "$mainline" -p "$app_tip" \
    -m "Add 'apps/app/' from commit '$app_tip'" \
    -m "git-subtree-dir: apps/app
git-subtree-mainline: $mainline
git-subtree-split: $app_tip")"
fi
check "$(d rev-parse HEAD^2)" "$app_tip" "the import keeps the app's own commits"
d commit -q --allow-empty -m "[system] power: keep the lid closed" -m "Note: Fixed: the lid no longer wakes the screen"
tip=$(d rev-parse HEAD)

# the tools run from the desktop's bin/ untracked, so the push range holds only
# the synthetic history
mkdir -p "$desk/bin" "$desk/.githooks"
for t in ryoku-subtree-imports ryoku-release-version ryoku-release-notes ryoku-discord ryoku-dev-verify-wm-isolation; do
  cp "$ROOT/bin/$t" "$desk/bin/"
done
cp "$ROOT/.githooks/pre-push" "$desk/.githooks/"

echo "the shared list of imported history"
check "$(cd "$desk" && bin/ryoku-subtree-imports "$base..$tip" | sort)" "$(a rev-list HEAD | sort)" "lists exactly the app's commits"
check "$(cd "$desk" && bin/ryoku-subtree-imports --dirs)" "apps/app" "names the subtree folder"
check "$(cd "$desk" && bin/ryoku-subtree-imports "$base")" "" "lists nothing before an import"

echo "superseded versions"
check "$("$desk/bin/ryoku-release-version" --superseded)" \
  "2.1.0.r$(d rev-list --count "$rolled_back").g${rolled_back:0:7}" \
  "only the desktop's own 2.1.0 is superseded, not the app's 2.13"

echo "release notes"
notes=$(cd "$desk" && bin/ryoku-release-notes "$base" "$tip")
has "$notes" "pin an app from its menu" "the desktop's notes stay"
has "$notes" "the lid no longer wakes the screen" "notes after the import stay"
lacks "$notes" "app-only fix|chooses its own model" "the app's old notes are left out"

echo "Discord feed"
(cd "$desk" && bin/ryoku-discord commits --from "$base" --to "$tip" --dry-run) >"$work/commits.out"
check "$(jq -r '.embeds[0].title' "$work/commits.out")" "2 new commits on unstable-dev" "the feed counts only desktop commits"
lacks "$(jq -r '.embeds[0].description' "$work/commits.out")" "computer use|bump" "the feed lists no app commit"
count_step=$(sed -n '/^ *count="\$(git log/,/|| true)"$/p' "$ROOT/.github/workflows/commit-notifications.yml" | sed 's/^ *//')
[[ -n $count_step ]] || { echo "::error::FAIL: commit-notifications.yml has no count step" >&2; fail=1; }
count=$(cd "$desk" && last=$base AFTER=$tip bot="41898282+github-actions[bot]@users.noreply.github.com" \
  bash -c "$count_step"$'\necho "$count"')
check "$count" "2" "the commit feed's batch count skips the import"

echo "compositor isolation"
(cd "$desk" && bin/ryoku-dev-verify-wm-isolation --quiet) 2>"$work/wm.err"
check "$?" "0" "a compositor probe inside apps/ is allowed"
mkdir -p "$desk/ryoku/apps/x"
printf 'const probe = "hyprctl"\n' >"$desk/ryoku/apps/x/probe.go"
d add ryoku/apps/x/probe.go
(cd "$desk" && bin/ryoku-dev-verify-wm-isolation --quiet) 2>/dev/null
check "$?" "1" "ryoku/apps is still scanned"
d rm -q --cached ryoku/apps/x/probe.go
rm -r "$desk/ryoku"

echo "pre-push"
push() { # push LOCAL_SHA REMOTE_REF REMOTE_SHA
  (cd "$desk" && printf 'refs/heads/x %s %s %s\n' "$1" "$2" "$3" | .githooks/pre-push) >"$work/push.out" 2>&1
}
zero=0000000000000000000000000000000000000000
push "$tip" refs/heads/unstable-dev "$base"
check "$?" "0" "the import push passes with the app's long subjects and scripts"
push "$tip" refs/heads/feature "$zero"
check "$?" "0" "a new branch carrying the import passes"
d commit -q --allow-empty -m "[ryoku] a desktop subject written far too long to read at a glance in the log"
push "$(d rev-parse HEAD)" refs/heads/unstable-dev "$base"
check "$?" "1" "a desktop commit's long subject is still refused"
has "$(cat "$work/push.out")" "limit 72" "and says why"
d reset -q --hard "$tip"
if command -v shellcheck >/dev/null 2>&1; then
  printf '#!/bin/bash\necho "$root" "$1"\n' >"$desk/apps/app/bin/launch"
  d commit -q -am "[ryoku] app: pass the argument on"
  push "$(d rev-parse HEAD)" refs/heads/unstable-dev "$base"
  check "$?" "1" "a desktop edit inside apps/ is still shellchecked"
  has "$(cat "$work/push.out")" "ShellCheck failed" "and says why"
  d reset -q --hard "$tip"
  # a push that edits the hook shellchecks the hook, so it must pass the
  # newest ShellCheck a rolling box has
  shellcheck -x -s bash --severity=warning "$ROOT/.githooks/pre-push" >/dev/null
  check "$?" "0" "the hook passes its own ShellCheck"
else
  echo "  note: shellcheck missing, skipped the ShellCheck half"
fi

echo "a later subtree pull"
# `git subtree pull` writes no trailer: work committed to the mirror comes back
# through a plain merge and must be treated like the first import.
echo 2.14.0 >"$app/VERSION"
a commit -q -am "[ryoku] a fix made in the mirror with a subject far too long for the desktop" \
  -m "Note: Fixed: a mirror-only fix"
pulled=$(a rev-parse HEAD)
if [[ -z ${NO_GIT_SUBTREE:-} && -x "$(git --exec-path)/git-subtree" ]]; then
  d subtree pull -q --prefix=apps/app "$app" unstable-dev >/dev/null 2>&1
else
  d fetch -q "$app" unstable-dev
  d merge -q --no-ff -Xsubtree=apps/app -m "Merge commit '$pulled'" FETCH_HEAD
fi
check "$(d rev-parse HEAD^2)" "$pulled" "the pull merges the mirror's commit"
lacks "$(d log -1 --format=%B)" "git-subtree-dir" "the pull carries no trailer"
d commit -q --allow-empty -m "[ryoku] bar: show the clock" -m "Note: New: a clock in the bar"
check "$(cd "$desk" && bin/ryoku-subtree-imports "$tip..HEAD")" "$pulled" "lists the pulled commit"
notes=$(cd "$desk" && bin/ryoku-release-notes "$tip" HEAD)
has "$notes" "a clock in the bar" "notes after the pull stay"
lacks "$notes" "mirror-only fix" "the pulled note is left out"
check "$("$desk/bin/ryoku-release-version" --superseded | grep -c '^2\.14' || true)" "0" "the pulled 2.14.0 is no superseded desktop version"
(cd "$desk" && bin/ryoku-discord commits --from "$tip" --to HEAD --dry-run) >"$work/commits.out"
check "$(jq -r '.embeds[0].title' "$work/commits.out")" "1 new commit on unstable-dev" "the feed skips the pulled commit"
push "$(d rev-parse HEAD)" refs/heads/unstable-dev "$tip"
check "$?" "0" "the pull push passes with the mirror's long subject"
# a desktop branch that holds the import is no pull: its commits stay desktop work
pulled_tip=$(d rev-parse HEAD)
d checkout -q -b topic
echo hide >"$desk/dock.conf"
d add dock.conf
d commit -q -m "[ryoku] dock: hide on fullscreen" -m "Note: New: the dock hides on fullscreen"
d checkout -q unstable-dev
d merge -q --no-ff -m "Merge branch 'topic'" topic
check "$(cd "$desk" && bin/ryoku-subtree-imports "$pulled_tip..HEAD")" "" "a desktop branch merge lists nothing"
has "$(cd "$desk" && bin/ryoku-release-notes "$pulled_tip" HEAD)" "hides on fullscreen" "and its notes stay"

echo "workflows"
wf="$ROOT/.github/workflows"
for name in publish-repo publish-repo-void publish-repo-fedora; do
  on=$(sed -n '/^on:/,/^permissions:/p' "$wf/$name.yml")
  has "$on" "paths-ignore:" "$name skips app-only pushes"
  has "$on" "- 'apps/\*\*'" "$name ignores apps/**"
  has "$on" "- 'v\*'" "$name still publishes tags"
done
has "$(cat "$ROOT/flake.nix")" 'hasPrefix "apps/" relative' "the Nix source leaves apps/ out"
mirror=$(cat "$wf/app-mirrors.yml")
has "$mirror" "github.repository == 'Ryoku-dev/ryoku'" "mirrors run only in the desktop repository"
has "$mirror" "fetch-depth: 0" "mirrors split from full history"
has "$mirror" "merge-base --is-ancestor" "mirrors refuse a mirror that moved on its own"
lacks "$mirror" "--force|--tags|\+refs|\"\+" "mirrors never force-push or push tags"
# the plan step runs for every app on every apps/** push, so a mirror a failed
# or cancelled run left behind is caught up by the next push
plan=$(sed -n '/id: plan/,/>>"$GITHUB_OUTPUT"/p' "$wf/app-mirrors.yml" | sed -n '/run: |/,$p' | sed '1d;s/^ *//')
[[ -n $plan ]] || { echo "::error::FAIL: app-mirrors.yml has no plan step" >&2; fail=1; }
mirror_plan() { # mirror_plan APP APP_ID HAS_KEY
  (cd "$desk" && : >"$work/out" && APP=$1 APP_ID=$2 HAS_KEY=$3 GITHUB_OUTPUT="$work/out" \
    GITHUB_EVENT_NAME=push GITHUB_SHA=$(d rev-parse HEAD) bash -c "$plan" >"$work/plan.log" 2>&1)
  cat "$work/out"
}
check "$(mirror_plan app 1 true)" "push=true" "an unchanged app is still compared with its mirror"
check "$(mirror_plan absent 1 true)" "push=false" "an app not in the tree is skipped"
check "$(mirror_plan app "" false)" "push=false" "no release bot, no push"
has "$(cat "$work/plan.log")" "::warning::" "and it warns"
# apps.yml copies each app's CI, so it must keep the release guards the apps added
job() { sed -n "/^  $1:\$/,/^  [a-z-]*:\$/p" "$wf/apps.yml" | sed '$d'; }
has "$(job ryoport)" "scripts/test-release.sh" "the Ryoport job runs the release workflow guard"
has "$(job ryoni)" "release/launchers.test.mjs" "the Ryoni job runs the launcher ShellCheck test"
gate=$(cat "$ROOT/bin/ryoku-ci-gate")
has "$gate" '"PR gate"' "the PR gate does not wait on itself"
has "$gate" '"App mirrors"' "a mirror failure does not hold back testing"

# the project board files work under the same areas the commit hook accepts
labels=$(grep -o '\^\\\[([a-z|]*)' "$ROOT/.githooks/commit-msg" | head -1 | tr -dc 'a-z|' | tr '|' '\n')
areas=$(sed -n '/^ensure_field "Area"/,/^ensure_field "Type"/p' "$ROOT/bin/ryoku-project-bootstrap" \
  | grep -o '"[a-z]*" [A-Z]*' | cut -d'"' -f2)
has "$labels" '^apps$' "the commit hook accepts the apps area"
check "$areas" "$labels" "the project board's Area options are the commit areas, in order"

((fail == 0)) && echo "subtree-imports: all checks passed"
exit "$fail"
