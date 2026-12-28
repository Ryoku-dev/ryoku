#!/usr/bin/env bash

# Only the channel resolver chooses a release. xbps-src verifies its archive.
release_source_checksum() {
	local package=$1 repo=$2 release=$3 tag_pattern=$4
	local download=${RYOKU_GITHUB_DL:-https://github.com}
	local tag version archive sidecar asset count sums sum file extra
	jq -e '.draft == false and (.prerelease | type == "boolean")' <<<"$release" >/dev/null || return 1
	case ${RYOKU_CHANNEL:-local} in
		testing|unstable-dev)
			jq -e '.ryoku_commit | strings | test("^[0-9a-f]{40}$")' <<<"$release" >/dev/null || return 1
			;;
		*) jq -e '.prerelease == false' <<<"$release" >/dev/null || return 1 ;;
	esac
	tag=$(jq -r '.tag_name // empty' <<<"$release")
	[[ $tag =~ $tag_pattern ]] || return 1
	version=${tag#v}
	archive="$package-$version.tar.gz"
	sidecar="$archive.sha256"

	for asset in "$archive" "$sidecar"; do
		count=$(jq --arg name "$asset" '[.assets[] | select(.name == $name)] | length' <<<"$release")
		[[ $count == 1 ]] || return 1
	done

	sums=$(curl -fsSL --retry 3 --retry-all-errors \
		"$download/$repo/releases/download/$tag/$sidecar") || return 1
	[[ $(grep -c . <<<"$sums") == 1 ]] || return 1
	read -r sum file extra <<<"$sums"
	[[ $sum =~ ^[0-9a-fA-F]{64}$ && ${file#\*} == "$archive" && -z ${extra:-} ]] \
		|| return 1
	printf '%s\n' "${sum,,}"
}
