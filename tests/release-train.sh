#!/usr/bin/env bash
# The release train against a fake GitHub: every main moves only forward, the
# plan refuses a Store pin main cannot reach, a push or a wrong confirm moves
# nothing, a re-run moves nothing twice, a mirror behind its split gets one App
# mirrors dispatch, a missing app release stops the run, the stable app refresh
# holds while main's VERSION is untagged, and App tokens come from one commit.
set -euo pipefail
root=$(cd "$(dirname "$0")/.." && pwd)
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
fake=$work/github desk=$work/desktop
mkdir -p "$fake/static" "$fake/tags" "$work/bin"
export FAKE=$fake DESK=$desk PATH="$work/bin:$PATH" RYOKU_GITHUB_API=https://api.invalid
export RYOKU_TRAIN_POLL_SEC=0 RYOKU_TRAIN_WAIT_SEC=0 RYOKU_TRAIN_WRITE_TOKEN=app-token
unset GITHUB_STEP_SUMMARY GH_TOKEN GITHUB_TOKEN GITHUB_EVENT_NAME
fail() { echo "release-train: $*" >&2; exit 1; }

# The push trigger only registers the workflow: every step that can move a main
# needs a dispatch with dry_run off.
workflow=$root/.github/workflows/release-train.yml
grep -q '^  push:$' "$workflow" || fail "Release train has no push trigger to register it"
unguarded=$(awk -v guard="if: \${{ github.event_name == 'workflow_dispatch' && !inputs.dry_run }}" '
  function check() { if (moves && !guarded) print name }
  /^      - / { check(); name = $0; moves = 0; guarded = 0 }
  /create-github-app-token|ryoku-release-train run|gh workflow run|RYOKU_TRAIN_WRITE_TOKEN/ { moves = 1 }
  index($0, guard) { guarded = 1 }
  END { check() }' "$workflow")
[[ -z $unguarded ]] || fail "a push could reach a step that moves: $unguarded"
grep -q "if: \${{ github.event_name != 'workflow_dispatch' || inputs.dry_run }}" "$workflow" \
  || fail "a push does not run the plan"
# The real run moves in windows, each with a fresh token: together they must
# run phases 1 to 5 in order, or Stable Release tags with mains left behind.
windows=$(grep -o 'ryoku-release-train run "$CONFIRM" [0-9]-[0-9]' "$workflow" | awk '{print $NF}' | paste -sd' ')
next=1
for w in $windows; do
  [[ ${w%-*} == "$next" ]] || fail "release train windows leave a gap: $windows"
  next=$((${w#*-} + 1))
done
((next == 6)) || fail "release train windows do not reach phase 5: $windows"

# Every App token that can push or move a main comes from one reviewed commit.
unpinned=$(grep -n 'create-github-app-token@' "$root"/.github/workflows/*.yml \
  | grep -v '@f418cff399f7aef4c2f0ad47e25ca7a6abbdd6fc # v3.4.0$' || true)
[[ -z $unpinned ]] || fail "an App token action is not pinned to v3.4.0 by commit: $unpinned"

# The App passes main's ruleset, so a workflow that pushes with it to the ref it
# was dispatched on must only commit on unstable-dev; main moves by the train.
for wf in $(grep -l 'create-github-app-token@' "$root"/.github/workflows/*.yml); do
  grep -qE 'HEAD:\$\{?GITHUB_REF_NAME|HEAD:\$\{\{ *github\.ref_name' "$wf" || continue
  grep -q "github.ref == 'refs/heads/unstable-dev'" "$wf" \
    || fail "${wf##*/} pushes with the App token to any dispatched ref, main included"
done

# A hand-written commit that names a CI skip marker, even quoted, would stop
# every workflow for its push; the commit hook refuses it.
for marker in '[skip ci]' '[CI Skip]' '[no ci]' '[skip actions]' '[actions skip]' 'skip-checks: true'; do
  printf '[release] ci: plain subject\n\nquoted body\n%s\n' "$marker" >"$work/msg"
  if bash "$root/.githooks/commit-msg" "$work/msg" 2>/dev/null; then fail "the commit hook let $marker through"; fi
done
printf '[release] ci: plain subject\n\nbody with no marker\n' >"$work/msg"
bash "$root/.githooks/commit-msg" "$work/msg" || fail "the commit hook refused a plain message"

# The fake API answers from branch files and the desktop clone's own objects.
cat >"$fake/respond" <<'STUB'
#!/usr/bin/env bash
set -euo pipefail
method=$1 path=${2%%\?*}
shift 2
field() { local f; for f in "$@"; do [[ $f != "$want="* ]] || printf "%s" "${f#*=}"; done; }
case "$method $path" in
  "GET repos/"*/*/compare/*)
    repo=${path#repos/}; repo=${repo%/compare/*}; spec=${path##*/compare/}
    sha() { if [[ -f $FAKE/branches/$repo/$1 ]]; then cat "$FAKE/branches/$repo/$1"; else printf '%s' "$1"; fi; }
    base=$(sha "${spec%...*}") head=$(sha "${spec#*...}")
    git -C "$DESK" cat-file -e "$base^{commit}" 2>/dev/null && git -C "$DESK" cat-file -e "$head^{commit}" 2>/dev/null || exit 1
    if [[ $base == "$head" ]]; then status=identical
    elif git -C "$DESK" merge-base --is-ancestor "$base" "$head"; then status=ahead
    elif git -C "$DESK" merge-base --is-ancestor "$head" "$base"; then status=behind
    else status=diverged; fi
    mb=$(git -C "$DESK" merge-base "$base" "$head" || true)
    jq -n --arg s "$status" --arg b "$base" --arg m "$mb" '{status:$s, base_commit:{sha:$b}, merge_base_commit:{sha:$m}}' ;;
  "GET repos/"*/*/branches/*)
    repo=${path#repos/}; f=$FAKE/branches/${repo%/branches/*}/${path##*/branches/}
    [[ -f $f ]] && jq -n --arg s "$(<"$f")" '{commit:{sha:$s}}' ;;
  "GET repos/"*/*/commits/*)
    repo=${path#repos/}; f=$FAKE/tags/${repo%/commits/*}/${path##*/commits/}
    if [[ $path == */commits/main ]]; then f=$FAKE/branches/${repo%/commits/*}/main; fi
    [[ -f $f ]] && jq -n --arg s "$(<"$f")" '{sha:$s}' ;;
  "PATCH repos/"*/*/git/refs/heads/main)
    repo=${path#repos/}; repo=${repo%/git/refs/heads/main}; f=$FAKE/branches/$repo/main
    want=sha new=$(field "$@"); want=force; force=$(field "$@")
    [[ $force == false && -f $f ]] && git -C "$DESK" merge-base --is-ancestor "$(<"$f")" "$new" || exit 1
    printf '%s' "$new" >"$f"; echo "PATCH $repo main $new force=$force" >>"$FAKE/writes"; echo '{}' ;;
  "POST repos/"*/*/git/refs)
    repo=${path#repos/}; repo=${repo%/git/refs}; f=$FAKE/branches/$repo/main
    want=ref; [[ $(field "$@") == refs/heads/main && ! -e $f ]] || exit 1
    want=sha; field "$@" >"$f"; echo "POST $repo main $(<"$f")" >>"$FAKE/writes"; echo '{}' ;;
  "GET repos/"*)
    if [[ -f $FAKE/static/$path ]]; then cat "$FAKE/static/$path"
    elif [[ -d $FAKE/branches/${path#repos/} ]]; then jq -n --arg r "${path#repos/}" '{full_name:$r}'
    else exit 1; fi ;;
  *) exit 1 ;;
esac
STUB
cat >"$work/bin/gh" <<'STUB'
#!/usr/bin/env bash
if [[ $1 == workflow ]]; then echo "$*" >>"$FAKE/dispatches"; exit 0; fi
[[ $1 == api ]] || exit 2
shift
method=GET filter='' path='' fields=()
while (($#)); do
  case $1 in
    -X) method=$2; shift 2 ;;
    --jq) filter=$2; shift 2 ;;
    -f|-F) fields+=("$2"); shift 2 ;;
    *) path=$1; shift ;;
  esac
done
body=$(bash "$FAKE/respond" "$method" "$path" "${fields[@]}") || { echo '{"message":"Not Found"}'; exit 1; }
if [[ -n $filter ]]; then jq -r "$filter" <<<"$body"; else printf '%s\n' "$body"; fi
STUB
cat >"$work/bin/curl" <<'STUB'
#!/usr/bin/env bash
bash "$FAKE/respond" GET "${!##https://api.invalid/}" || exit 22
STUB
chmod +x "$work/bin/gh" "$work/bin/curl"

git init -q -b store "$desk"
cd "$desk"
git config user.name test && git config user.email test@example.invalid
commit() { git commit -q --allow-empty -m "$1" && git rev-parse HEAD; }
branch() { mkdir -p "$fake/branches/Ryoku-dev/$1" && printf '%s' "$3" >"$fake/branches/Ryoku-dev/$1/$2"; }
store_main=$(commit 'store base')
pin=$(commit 'store pin')
branch ryostore-app main "$store_main"
branch ryostore-app unstable-dev "$pin"
mkdir -p "$fake/static/repos/Ryoku-dev/ryostore-app/releases"
echo "{\"tag_name\":\"ryostore-$pin\"}" >"$fake/static/repos/Ryoku-dev/ryostore-app/releases/latest"
mkdir -p "$fake/static/repos/Ryoku-dev/ryostore-app/releases/tags"
echo "{\"tag_name\":\"ryostore-$pin\"}" >"$fake/static/repos/Ryoku-dev/ryostore-app/releases/tags/ryostore-$pin"
for app in hikari ryomanager ryoni ryoport ryotunes ryofiles ryoku-hyprdrive ryoku-hub-companion ryoku-telemetry; do
  git checkout -q --orphan "$app"
  old=$(commit "$app main")
  tip=$(commit "$app unstable-dev")
  branch "$app" unstable-dev "$tip"
  case $app in
    ryoku-hub-companion|ryoku-telemetry) ;;
    *) branch "$app" main "$old" ;;
  esac
  case $app in
    hikari|ryomanager|ryoni|ryoport|ryotunes)
      prefix=v; [[ $app != ryoni ]] || prefix=ryoni-v
      mkdir -p "$fake/tags/Ryoku-dev/$app"
      printf '%s' "$tip" >"$fake/tags/Ryoku-dev/$app/${prefix}1.0.0"
      printf '%s' "$tip" >"$fake/tags/Ryoku-dev/$app/${prefix}0.9.0"
      jq -n --arg tag "${prefix}1.0.0" --arg pre "${prefix}0.9.0" --arg asset "$app-1.0.0-1-x86_64.pkg.tar.zst" \
        '[{draft:false, prerelease:false, tag_name:$tag, target_commitish:"main", assets:[{name:$asset}]},
          {draft:false, prerelease:true, tag_name:$pre, target_commitish:"unstable-dev", assets:[{name:$asset}]}]' \
        >"$work/$app.releases"
      # Ryoni's newest unstable-dev commit failed its build: no prerelease.
      if [[ $app == ryoni ]]; then ryoni_pre=$tip; branch ryoni unstable-dev "$(commit 'ryoni tip whose build failed')"; fi
      cp "$work/$app.releases" "$fake/static/repos/Ryoku-dev/$app/releases" 2>/dev/null \
        || { mkdir -p "$fake/static/repos/Ryoku-dev/$app"; cp "$work/$app.releases" "$fake/static/repos/Ryoku-dev/$app/releases"; }
      ;;
  esac
done

git checkout -q --orphan desktop
git rm -rqf . 2>/dev/null || true
mkdir -p bin release/repo release/packages/ryoku-desktop apps/oni-helper
cp "$root/bin/ryoku-release-train" "$root/bin/ryoku-ryostore-pin" bin/
cp "$root/release/repo/resolve-ryotunes-release.sh" release/repo/
echo 1.1.0 >VERSION
printf 'revision=%s\n' "$pin" >release/packages/ryoku-desktop/ryostore-source.sh
git add -A && main=$(commit 'desktop main')
echo 2.0.0 >VERSION
echo 'Oni Helper' >apps/oni-helper/README
git add -A && target=$(commit 'desktop target with an imported app')
git update-ref refs/remotes/origin/main "$main"
git update-ref refs/remotes/origin/unstable-dev "$target"
branch ryoku main "$main"
branch ryoku unstable-dev "$target"
split=$(git subtree split -q --prefix=apps/oni-helper "$target")
branch oni-helper unstable-dev "$split"
branch oni-helper main "$split"
mkdir -p "$fake/static/repos/Ryoku-dev/ryoku/actions/workflows/testing-gate.yml" "$fake/static/repos/Ryoku-dev/ryoku/git/ref/tags"
echo '{"ref":"refs/tags/v1.1.0"}' >"$fake/static/repos/Ryoku-dev/ryoku/git/ref/tags/v1.1.0"
echo "{\"workflow_runs\":[{\"head_sha\":\"$target\"}]}" >"$fake/static/repos/Ryoku-dev/ryoku/actions/workflows/testing-gate.yml/runs"
train() { bash "$desk/bin/ryoku-release-train" "$@" >"$work/out" 2>"$work/err"; }
writes() { cat "$fake/writes" 2>/dev/null || true; }

train plan || { cat "$work/out" "$work/err"; fail "the plan failed on a ready train"; }
grep -q "Desktop target \`$target\`" "$work/out" || fail "the plan did not name the gate commit"
grep -q '| Ryoku-dev/oni-helper .*mirror job pushes the split of apps/oni-helper | ok |' "$work/out" \
  || fail "an imported app did not take the mirror path"
grep -q '| Ryoku-dev/ryoku-telemetry | none -> .* | create main at its unstable-dev | ok |' "$work/out" \
  || fail "a repository without main was not planned for creation"
grep -q "| Ryoku-dev/ryoni | .* -> ${ryoni_pre:0:12} | fast-forward to its newest prerelease;" "$work/out" \
  || { cat "$work/out"; fail "Ryoni was not planned to its newest prerelease"; }
[[ -z $(writes) ]] || fail "the plan wrote to GitHub"

# A Store app main that left the pin's history cannot fast-forward.
stray=$(git commit-tree -p "$store_main" -m 'store main only' "$store_main^{tree}")
branch ryostore-app main "$stray"
if train plan; then fail "the plan accepted a Store pin main cannot reach"; fi
grep -q "ryostore-app.*cannot fast-forward" "$work/out" || { cat "$work/out" "$work/err"; fail "the Store pin refusal is unclear"; }
branch ryostore-app main "$store_main"

# A Store pin whose build published no release would stall the train.
mv "$fake/static/repos/Ryoku-dev/ryostore-app/releases/tags/ryostore-$pin" "$work/pin-release"
if train plan; then fail "the plan accepted a Store pin with no release"; fi
grep -q "has no ryostore release" "$work/out" || { cat "$work/out"; fail "the Store release refusal is unclear"; }
mv "$work/pin-release" "$fake/static/repos/Ryoku-dev/ryostore-app/releases/tags/ryostore-$pin"

# An app with no prerelease from unstable-dev has nothing tested to release.
cp "$fake/static/repos/Ryoku-dev/ryoport/releases" "$work/ryoport-releases"
jq '[.[] | select(.prerelease | not)]' "$work/ryoport-releases" >"$fake/static/repos/Ryoku-dev/ryoport/releases"
if train plan; then fail "the plan accepted an app with no prerelease"; fi
grep -q "ryoport.*no prerelease built from its unstable-dev" "$work/out" || { cat "$work/out"; fail "the prerelease refusal is unclear"; }
cp "$work/ryoport-releases" "$fake/static/repos/Ryoku-dev/ryoport/releases"
# A lookup that errors (rate limit, network) must not read as no prerelease.
rm "$fake/static/repos/Ryoku-dev/ryoport/releases"
if train plan; then fail "the plan accepted a failed prerelease lookup"; fi
grep -q "ryoport.*prerelease lookup failed" "$work/out" || { cat "$work/out"; fail "a failed lookup reads as no prerelease"; }
cp "$work/ryoport-releases" "$fake/static/repos/Ryoku-dev/ryoport/releases"

if GITHUB_EVENT_NAME=push train run 2.0.0; then fail "a push ran the train"; fi
grep -q 'a push only checks' "$work/err" || fail "the push refusal is unclear"
[[ -z $(writes) ]] || fail "a push moved a main"

if train run 9.9.9; then fail "a wrong confirm ran the train"; fi
grep -q "does not match VERSION 2.0.0" "$work/out" || fail "the confirm refusal is unclear"
[[ -z $(writes) ]] || fail "a wrong confirm moved a main"

train run 2.0.0 || { cat "$work/out" "$work/err"; fail "the train did not run"; }
for repo in ryoku hikari ryomanager ryoni ryoport ryotunes ryostore-app ryofiles ryoku-hyprdrive; do
  grep -q "^PATCH Ryoku-dev/$repo main [0-9a-f]\{40\} force=false$" "$fake/writes" || fail "$repo main did not fast-forward"
done
grep -q "^PATCH Ryoku-dev/ryoku main $target " "$fake/writes" || fail "desktop main did not move to the gate commit"
grep -q "^PATCH Ryoku-dev/ryostore-app main $pin " "$fake/writes" || fail "Store app main did not move to the pin"
grep -q "^PATCH Ryoku-dev/ryoni main $ryoni_pre " "$fake/writes" || fail "Ryoni main did not stop at its newest prerelease"
for repo in ryoku-hub-companion ryoku-telemetry; do
  grep -q "^POST Ryoku-dev/$repo main " "$fake/writes" || fail "$repo main was not created"
done
! grep -q oni-helper "$fake/writes" || fail "the train wrote to a mirror"
[[ ! -e $fake/dispatches ]] || fail "the train dispatched App mirrors for a mirror at its split"
[[ $(grep -n ryostore-app "$fake/writes" | cut -d: -f1) -gt $(grep -n ryotunes "$fake/writes" | cut -d: -f1) ]] \
  || fail "the Store app moved before the apps released"

# A re-run finishes the untagged release on main, even after the version bot
# put a newer commit through the gate.
moved=$(writes)
# Hikari promotes its one prerelease in place. Later phases must still see
# that package at main, even when there is no prerelease left.
jq --arg sha "$(<"$fake/branches/Ryoku-dev/hikari/main")" \
  '[.[] | select(.prerelease == false) | .target_commitish=$sha]' \
  "$work/hikari.releases" >"$fake/static/repos/Ryoku-dev/hikari/releases"
echo 2.0.1 >VERSION
git add VERSION && bump=$(commit 'release: bump unstable to 2.0.1')
git update-ref refs/remotes/origin/unstable-dev "$bump"
echo "{\"workflow_runs\":[{\"head_sha\":\"$bump\"}]}" >"$fake/static/repos/Ryoku-dev/ryoku/actions/workflows/testing-gate.yml/runs"
train run 2.0.0 || { cat "$work/out" "$work/err"; fail "a re-run failed"; }
[[ $(writes) == "$moved" ]] || fail "a re-run moved a main again"
grep -q 'keep the promoted Hikari release at main' "$work/out" || fail "missing promoted Hikari release"
grep -q "Desktop target \`$target\`, main's untagged release" "$work/out" || fail "a re-run did not resume the release"

# Only desktop main's push fires App mirrors. A re-run finds main moved, so it
# dispatches App mirrors on main once and says so when the mirror stays behind.
mirror_main=$(<"$fake/branches/Ryoku-dev/oni-helper/main")
rm "$fake/branches/Ryoku-dev/oni-helper/main"
if train run 2.0.0; then fail "the train passed a mirror behind its split"; fi
[[ $(cat "$fake/dispatches") == 'workflow run app-mirrors.yml --repo Ryoku-dev/ryoku --ref main' ]] \
  || fail "the train did not dispatch App mirrors on main exactly once"
grep -q 'waiting for Ryoku-dev/oni-helper main at the split .*; App mirrors was dispatched on main' "$work/err" \
  || fail "the mirror timeout does not say App mirrors was dispatched"
[[ $(writes) == "$moved" ]] || fail "a mirror wait moved a main"
printf '%s' "$mirror_main" >"$fake/branches/Ryoku-dev/oni-helper/main"

# A stable release older than the commit main moved to stops the run, and so
# does no release at all.
branch ryoport main "$(git rev-parse ryoport~1)"
branch ryostore-app main "$store_main"
git rev-parse ryoport~1 | tr -d '\n' >"$fake/tags/Ryoku-dev/ryoport/v1.0.0"
if train run 2.0.0; then fail "the train took a stale app release"; fi
grep -q 'timed out after 0s waiting for ryoport stable release' "$work/err" || fail "the stale release error is unclear"
jq '[.[] | select(.prerelease)]' "$work/ryoport-releases" >"$fake/static/repos/Ryoku-dev/ryoport/releases"
if train run 2.0.0; then fail "the train ran past a missing app release"; fi
grep -q 'timed out after 0s waiting for ryoport stable release' "$work/err" || fail "the release wait error is unclear"
[[ $(cat "$fake/branches/Ryoku-dev/ryostore-app/main") == "$store_main" ]] || fail "the Store app moved without every app release"

# The stable app refresh holds while main's VERSION has no tag, before it opens
# the signing key. Testing and a tagged main go on to the publish.
cp "$root/release/repo/refresh-ryotunes.sh" release/repo/
printf '#!/bin/sh\necho gpg reached; exit 1\n' >"$work/bin/gpg"
chmod +x "$work/bin/gpg"
refresh() {
  GITHUB_STEP_SUMMARY=$work/summary R2_BUCKET=bucket GPG_PRIVATE_KEY=key RYOKU_APP=ryotunes \
    RYOKU_CHANNEL=$1 bash release/repo/refresh-ryotunes.sh >"$work/out" 2>&1
}
: >"$work/summary"
refresh stable || { cat "$work/out"; fail "the held stable refresh failed"; }
grep -q 'gpg reached' "$work/out" && fail "the stable refresh went on during a release train"
grep -q "^Stable keeps Ryotunes: main's VERSION 2.0.1 has no v2.0.1 tag yet" "$work/summary" \
  || fail "the held stable refresh left no summary line"
if refresh testing; then fail "the testing refresh stopped before the publish"; fi
grep -q 'gpg reached' "$work/out" || fail "the testing refresh held for a release train"
echo 1.1.0 >VERSION
if refresh stable; then fail "the tagged stable refresh stopped before the publish"; fi
grep -q 'gpg reached' "$work/out" || fail "the stable refresh held on a tagged main"
echo "verified the release train plan, run, re-run and its refusals, and the stable refresh hold"
