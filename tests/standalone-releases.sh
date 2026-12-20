#!/usr/bin/env bash
# Keep the two signed package channels separate, even across a version reset.
set -euo pipefail
root=$(cd "$(dirname "$0")/.." && pwd)
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
export PATH="$work:$PATH" FIXTURES="$work" RYOKU_GITHUB_API=https://api.invalid RYOKU_GITHUB_DL=https://downloads.invalid
unset GH_TOKEN GITHUB_TOKEN RYOKU_REPO_KEY RYOKU_IMPORT_RESOLVE_ONLY RYOKU_RYOTUNES_REPO RYOKU_RYOPORT_REPO RYOKU_RYOMANAGER_REPO RYOKU_RYONI_REPO
export GOOD=aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa OLD=bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb
export MAIN=cccccccccccccccccccccccccccccccccccccccc
cat >"$work/curl" <<'STUB'
#!/usr/bin/env bash
set -eu
case "${!#}" in
    https://api.invalid/repos/*/releases\?per_page=100\&page=1) cat "$FIXTURES/list" ;;
    https://api.invalid/repos/*/releases\?per_page=100\&page=2) cat "$FIXTURES/page2" ;;
    */commits/*v2.13.0) echo "{\"sha\":\"$OLD\"}" ;;
    */commits/*v2.12.0) echo "{\"sha\":\"$GOOD\"}" ;;
    */commits/*v1.22.0) echo "{\"sha\":\"$MAIN\"}" ;;
    */commits/*v1.25.0) echo "{\"sha\":\"$OLD\"}" ;;
    */hikari/commits/main) jq -n --arg sha "$MAIN" '{sha:$sha}' ;;
    */compare/"$MAIN"...main\?per_page=1)
        echo "{\"status\":\"ahead\",\"base_commit\":{\"sha\":\"$MAIN\"},\"merge_base_commit\":{\"sha\":\"$MAIN\"}}" ;;
    */compare/"$OLD"...main\?per_page=1)
        echo "{\"status\":\"diverged\",\"base_commit\":{\"sha\":\"$OLD\"},\"merge_base_commit\":{\"sha\":\"$MAIN\"}}" ;;
    */compare/"$GOOD"...unstable-dev\?per_page=1)
        echo "{\"status\":\"ahead\",\"base_commit\":{\"sha\":\"$GOOD\"},\"merge_base_commit\":{\"sha\":\"$GOOD\"}}" ;;
    */compare/"$OLD"...unstable-dev\?per_page=1)
        echo "{\"status\":\"diverged\",\"base_commit\":{\"sha\":\"$OLD\"},\"merge_base_commit\":{\"sha\":\"$GOOD\"}}" ;;
    https://downloads.invalid/ryoku-dev/*/releases/download/*v2.12.0/*)
        [[ "$4" == -o ]]
        cp "$FIXTURES/$(basename "${!#}")" "$5" ;;
    *) echo "unexpected request ${!#}" >&2; exit 22 ;;
esac
STUB
chmod +x "$work/curl"
import_app() { bash "$root/release/repo/import-ryotunes.sh" "$work/out"; }
version() { RYOKU_CHANNEL="$1" RYOKU_IMPORT_RESOLVE_ONLY=1 import_app; }
resolve() { RYOKU_CHANNEL="$1" bash "$root/release/repo/resolve-ryotunes-release.sh"; }
reject() {
    local status=0
    "$@" >"$work/stdout" 2>"$work/stderr" || status=$?
    if (( status != 1 )); then cat "$work/stderr"; echo "expected rejection, got $status"; exit 1; fi
}
for app in ryotunes ryoport ryomanager ryoni hikari; do
    export RYOKU_APP="$app" RYOKU_CHANNEL=testing
    epoch=''
    prefix=''
    if [[ $app == ryoni ]]; then prefix=ryoni-; fi
    if [[ $app == ryotunes ]]; then epoch=1:; fi
    asset="$app-2.12.0-1-x86_64.pkg.tar.zst"
    jq -n --arg app "$app" --arg sha "$GOOD" --arg prefix "$prefix" '
      def release($tag; $pre; $target):
        ($app + "-" + ($tag | ltrimstr("v")) + "-1-x86_64.pkg.tar.zst") as $name
        | {draft:false, prerelease:$pre, tag_name:($prefix + $tag), target_commitish:$target,
           assets:[{name:$name, browser_download_url:"https://other.invalid/pkg"},{name:($name + ".sha256")}]};
      [release("v2.14.0";true;"other"),release("v0.9.0";false;"main"),
       (release("v2.5.1";false;"main") | .assets = [{name:($app + "-2.5.1.tar.gz")}]),
       release("v2.13.0";true;"unstable-dev"),release("v2.9.9";true;"unstable-dev"),
       release("v2.12.0";true;$sha),release("v1.22.0";false;"main"),
       release("v1.9.0";false;"main"),release("v1.23.0";true;"main"),
       release("v1.25.0";false;"main"),release("v1.30.0";false;"feature"),
       (release("v2.99.0";true;"unstable-dev") | .draft=true)]' >"$work/all"
    cp "$work/all" "$work/list"
    # Stable skips a release built off main or whose tag left main, and hands the
    # source builders the verified tag commit.
    [[ $(version stable) == "${epoch}1.22.0-1" ]]
    [[ $(resolve stable | jq -r .ryoku_commit) == "$MAIN" ]]
    [[ $(version testing) == "${epoch}2.12.0-1" ]]
    [[ $(version unstable-dev) == "${epoch}2.12.0-1" ]]
    # A stable tag on unstable-dev alone is never enough, even for Hikari.
    jq --arg sha "$GOOD" '[.[] | select(.target_commitish == $sha) | .prerelease=false]' "$work/all" >"$work/list"
    rc=0
    resolve testing >"$work/stdout" 2>"$work/stderr" || rc=$?
    [[ $rc == 3 && ! -s $work/stdout ]]
    cp "$work/all" "$work/list"
    printf 'pkgname = %s\npkgver = %s2.12.0-1\narch = x86_64\n' "$app" "$epoch" >"$work/.PKGINFO"
    (cd "$work" && bsdtar --zstd -cf "$asset" .PKGINFO && sha256sum "$asset" >"$asset.sha256")
    cmp "$work/$asset" "$(import_app)"
    printf x >>"$work/$asset"
    reject import_app
    grep -q 'sha256 mismatch' "$work/stderr"
    (cd "$work" && sed -i 's/^pkgname = .*/pkgname = other/' .PKGINFO && bsdtar --zstd -cf "$asset" .PKGINFO && sha256sum "$asset" >"$asset.sha256")
    reject import_app
    grep -q "identifies as 'other'" "$work/stderr"
    jq --arg tag "${prefix}v2.12.0" '[.[] | select(.tag_name == $tag) | .target_commitish="unstable-dev"]' "$work/list" >"$work/page2"
    jq -n '[range(100) | {draft:true}]' >"$work/list"
    [[ $(version testing) == "${epoch}2.12.0-1" ]]
    jq '.[0].assets += [.[0].assets[0]]' "$work/page2" >"$work/list"
    reject version testing
    jq --arg bad "$OLD" '.[0].target_commitish=$bad' "$work/page2" >"$work/list"
    rc=0
    version testing >"$work/stdout" 2>"$work/stderr" || rc=$?
    [[ $rc == 3 && ! -s $work/stdout ]]
    # v1.25.0 alone is a stable release on main with a package, but its tag
    # commit left main, so stable has nothing to take. With v1.22.0 beside it,
    # the same list resolves, so the refusal comes from the main check.
    jq --arg tag "${prefix}v1.25.0" '[.[] | select(.tag_name == $tag)]' "$work/all" >"$work/list"
    [[ $(jq length "$work/list") == 1 ]]
    rc=0
    resolve stable >"$work/stdout" 2>"$work/stderr" || rc=$?
    [[ $rc == 3 && ! -s $work/stdout ]]
    jq --arg tag "${prefix}v1.22.0" '. + [$all[0][] | select(.tag_name == $tag)]' --slurpfile all "$work/all" "$work/list" >"$work/both"
    mv "$work/both" "$work/list"
    [[ $(resolve stable | jq -r .tag_name) == "${prefix}v1.22.0" ]]
    echo "verified $app on the stable and testing channels, provenance, package identity and checksums"
done
RYOKU_APP=unknown reject import_app
