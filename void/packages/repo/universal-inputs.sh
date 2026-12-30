#!/usr/bin/env bash
set -euo pipefail

arch=$1
dest=$2
table=$3
shift 3

# xbps-src checks runtime dependencies even for a provider that builds
# without them. Use only third-party packages needed by the selected templates.
declare -A external=() wanted=()
while IFS=$'\t' read -r _ names _ notes; do
	[[ $notes == repo=universal ]] || continue
	read -ra words <<< "$names"
	for name in "${words[@]}"; do external[$name]=1; done
done < "$table"
for row in "$@"; do
	read -ra words <<< "$row"
	for dep in "${words[@]}"; do
		name=${dep%%[\<\>\=]*}
		[[ -z ${external[$name]:-} ]] || wanted[$dep]=$name
	done
done
(( ${#wanted[@]} )) || exit 0

url=https://universalrepo.pages.dev/void
dir=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
export XBPS_ARCH=$arch XBPS_TARGET_ARCH=$arch
mkdir -p "$work/root"

# xbps-query exits 95 when it could not open the repository at all, which this
# address does now and then. A missing package exits 2 and fails at once.
remote_pkgver() {
	local try status
	for try in 1 2 3 4; do
		status=0
		xbps-query -r "$work/root" -i -M --repository="$url" -R -p pkgver "$1" || status=$?
		((status == 95 && try < 4)) || return "$status"
		printf 'UniversalRepository did not open, retrying %s\n' "$1" >&2
		sleep $((try * 10))
	done
}

# The remote index selects a version. Check the archive itself against the
# pinned key before allowing xbps-src to use it in its local repository.
for dep in "${!wanted[@]}"; do
	version=$(remote_pkgver "$dep")
	[[ $version =~ ^[A-Za-z0-9+_.-]+_[0-9]+$ && $(xbps-uhelper getpkgname "$version") == "${wanted[$dep]}" ]] \
		|| { printf 'Invalid UniversalRepository result for %s: %s\n' "$dep" "$version" >&2; exit 1; }
	file=$version.$arch.xbps
	for suffix in '' .sig2; do
		curl -fsSL --proto '=https' --retry 3 --retry-all-errors --connect-timeout 10 --max-time 90 \
			-o "$work/$file$suffix" "$url/$file$suffix"
	done
	openssl dgst -sha256 -verify "$dir/universal.pub" -signature "$work/$file.sig2" "$work/$file" || {
		printf 'UniversalRepository signed %s with another key than the pinned %s\n' "$file" \
			"$(ssh-keygen -i -m PKCS8 -f "$dir/universal.pub" 2>/dev/null | ssh-keygen -E md5 -lf - 2>/dev/null | awk '{print $2}')" >&2
		exit 1
	}
	wanted[$dep]=$version
done
xbps-rindex -a "$work"/*.xbps
for dep in "${!wanted[@]}"; do
	actual=$(xbps-query -r "$work/root" -i --repository="$work" -R -p pkgver "$dep")
	[[ $actual == "${wanted[$dep]}" ]] \
		|| { printf 'Unexpected package for %s: %s\n' "$dep" "$actual" >&2; exit 1; }
done
mkdir -p "$dest"
mv "$work"/*.xbps "$dest/"
