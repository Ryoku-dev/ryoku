#!/usr/bin/env bash
# Shared by the package builders. Stable takes an app's newest release from its
# main branch. Testing takes its newest prerelease built from unstable-dev.
# Both print the release with ryoku_commit, the verified tag commit, added.
# Exit 3 means no matching release is published.
set -euo pipefail

app=${RYOKU_APP:-ryotunes}
# Ryoni's tags carry its name (ryoni-v0.2.4); the others are plain v1.2.3.
prefix=v
case $app in
  ryotunes) repo=${RYOKU_RYOTUNES_REPO:-Ryoku-dev/ryotunes} ;;
  ryoport) repo=${RYOKU_RYOPORT_REPO:-Ryoku-dev/ryoport} ;;
  ryomanager) repo=${RYOKU_RYOMANAGER_REPO:-Ryoku-dev/ryomanager} ;;
  ryoni) repo=${RYOKU_RYONI_REPO:-Ryoku-dev/ryoni}; prefix=ryoni-v ;;
  hikari) repo=${RYOKU_HIKARI_REPO:-Ryoku-dev/hikari} ;;
  *) printf 'Unsupported standalone app %s\n' "$app" >&2; exit 1 ;;
esac
api=${RYOKU_GITHUB_API:-https://api.github.com}
branch=main
preview=false
case ${RYOKU_CHANNEL:-local} in
  testing|unstable-dev) branch=unstable-dev; preview=true ;;
esac

auth=()
token=${GH_TOKEN:-${GITHUB_TOKEN:-}}
[[ -z $token ]] || auth=(-H "Authorization: Bearer $token")
release_api() {
  curl -fsSL --retry 3 --max-time 45 -H 'Accept: application/vnd.github+json' \
    -H 'User-Agent: ryoku-standalone-releases' "${auth[@]}" \
    "$api/repos/$repo/$1"
}

# GitHub's latest omits prereleases. A release may name the branch or the
# commit used for the build. Check the actual tag against the branch to exclude
# releases built anywhere else. A release with only source is not usable.
for ((page = 1; page <= 10; page++)); do
  list=$(release_api "releases?per_page=100&page=$page")
  candidates=$(jq -ec --argjson preview "$preview" --arg prefix "$prefix" --arg app "$app" '
    if type != "array" then error("invalid release list") else . end
    | [ .[] | select(.draft == false and (.prerelease == $preview
        or ($app == "hikari" and .prerelease == false and ((.target_commitish // "") | test("^[0-9a-f]{40}$"))))
        and (.tag_name | type == "string")
        and (.tag_name | test("^" + $prefix + "(0|[1-9][0-9]*)[.](0|[1-9][0-9]*)[.](0|[1-9][0-9]*)$"))
        and any(.assets[]?; .name | endswith(".pkg.tar.zst"))) ]
    | sort_by(.tag_name | ltrimstr($prefix) | split(".") | map(tonumber)) | reverse' <<<"$list")
  while IFS= read -r release; do
    tag=$(jq -r '.tag_name' <<<"$release")
    target=$(jq -r '.target_commitish // empty' <<<"$release")
    [[ $target == "$branch" || $target =~ ^[0-9a-f]{40}$ ]] || continue
    sha=$(release_api "commits/$tag" | jq -er '.sha | select(test("^[0-9a-f]{40}$"))')
    [[ $target == "$branch" || $sha == "$target" ]] || continue
    # Hikari promotes its prerelease in place. Keep that package available
    # to testing only at the exact main commit, still on unstable-dev below.
    if [[ $preview == true ]] && jq -e '.prerelease == false' <<<"$release" >/dev/null; then
      main=$(release_api commits/main | jq -er '.sha')
      [[ $sha == "$main" ]] || continue
    fi
    comparison=$(release_api "compare/$sha...$branch?per_page=1")
    if jq -e --arg sha "$sha" '
      (.status == "ahead" or .status == "identical")
      and .base_commit.sha == $sha and .merge_base_commit.sha == $sha' <<<"$comparison" >/dev/null; then
      jq -c --arg sha "$sha" '. + {ryoku_commit: $sha}' <<<"$release"
      exit 0
    fi
  done < <(jq -c '.[]' <<<"$candidates")
  (( $(jq 'length' <<<"$list") == 100 )) || break
done
printf 'No published %s release matches channel %s\n' "$repo" "${RYOKU_CHANNEL:-local}" >&2
exit 3
