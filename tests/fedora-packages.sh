#!/usr/bin/env bash
# Package closure, Fedora translation, and RPM dependency checks. This test is offline.
set -euo pipefail

ROOT=${RYOKU_PATH:-$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)}
PACKAGES="$ROOT/fedora/packages"
TABLE="$PACKAGES/translations.tsv"
RESOLVE="$ROOT/system/packages/resolve"
SPECS="$PACKAGES/rpm"

fail() { echo "fedora-packages: $*" >&2; exit 1; }

(($# == 0)) || fail "usage: ${0##*/}"
[[ -f $TABLE ]] || fail "missing translation table: $TABLE"
[[ -x $RESOLVE ]] || fail "resolver is not executable: $RESOLVE"
[[ $(IFS= read -r line < "$RESOLVE"; printf '%s' "$line") == '#!/bin/sh' ]] \
	|| fail "resolver must use #!/bin/sh"

package_lines() {
	awk '{ sub(/#.*/, ""); gsub(/^[[:space:]]+|[[:space:]]+$/, ""); if (length) print }' "$1"
}

strip_dep() {
	local name=${1%%:*}
	name=${name%%[<>=]*}
	printf '%s\n' "$name"
}

declare -A pkgbuilds=()
while IFS=$'\t' read -r pkg path; do
	[[ -n $pkg ]] || continue
	pkgbuilds[$pkg]=$path
done < <(
	for path in "$ROOT"/release/packages/*/PKGBUILD; do
		bash -c '
			source "$1" >/dev/null 2>&1
			for pkg in "${pkgname[@]:-}"; do
				[[ -n $pkg ]] && printf "%s\t%s\n" "$pkg" "$1"
			done
		' _ "$path"
	done
)

pkgbuild_field() {
	local path=$1 field=$2
	bash -c '
		source "$1" >/dev/null 2>&1
		case $2 in
			depends) printf "%s\n" "${depends[@]:-}" ;;
			optdepends) printf "%s\n" "${optdepends[@]:-}" ;;
		esac
	' _ "$path" "$field"
}

# shellcheck disable=SC2034 # the closure is written through namerefs
walk_closure() {
	local root=$1 hard_name=$2 opt_name=$3 seen_name=$4
	local -n hard_ref=$hard_name opt_ref=$opt_name seen_ref=$seen_name
	local -a queue=("$root")
	local raw name path

	while ((${#queue[@]})); do
		raw=${queue[0]}
		queue=("${queue[@]:1}")
		name=$(strip_dep "$raw")
		[[ -n $name ]] || continue
		hard_ref[$name]=1
		path=${pkgbuilds[$name]:-}
		[[ -n $path ]] || continue
		# -v rather than ${seen_ref[$name]:-}: bash 5.3 rejects the latter through a nameref under set -u
		! [[ -v seen_ref[$name] ]] || continue
		seen_ref[$name]=1
		while IFS= read -r raw; do
			name=$(strip_dep "$raw")
			[[ -n $name ]] && queue+=("$name")
		done < <(pkgbuild_field "$path" depends)
		while IFS= read -r raw; do
			name=$(strip_dep "$raw")
			[[ -n $name ]] && opt_ref[$name]=1
		done < <(pkgbuild_field "$path" optdepends)
	done
}

# shellcheck disable=SC2034 # filled by walk_closure through namerefs
declare -A neutral_hard=() neutral_opt=() neutral_seen=() \
	niri_hard=() niri_opt=() niri_seen=() \
	hypr_hard=() hypr_opt=() hypr_seen=() \
	umbriel_hard=() umbriel_opt=() umbriel_seen=()
walk_closure ryoku-desktop neutral_hard neutral_opt neutral_seen
walk_closure ryoku-desktop-niri niri_hard niri_opt niri_seen
walk_closure ryoku-desktop-hyprland hypr_hard hypr_opt hypr_seen
walk_closure ryoku-desktop-umbriel umbriel_hard umbriel_opt umbriel_seen

declare -A closure=() expected_lanes=()
lane_order=(desktop dev system extra optional hyprland hardware:amd hardware:intel hardware:nvidia hardware:vm)

add_lane() {
	local pkg=$1 lane=$2 current=${expected_lanes[$1]:-}
	closure[$pkg]=1
	[[ $current == *"|$lane|"* ]] || expected_lanes[$pkg]="$current|$lane|"
}

boot_chain=(base base-devel linux linux-firmware mkinitcpio sudo btrfs-progs cryptsetup dosfstools efibootmgr limine plymouth snapper snap-pac limine-mkinitcpio-hook limine-snapper-sync)
declare -A boot=()
for pkg in "${boot_chain[@]}"; do boot[$pkg]=1; done
while IFS= read -r pkg; do
	if [[ -n ${boot[$pkg]:-} ]]; then add_lane "$pkg" system; else add_lane "$pkg" desktop; fi
done < <(package_lines "$ROOT/system/packages/base.packages")
while IFS= read -r pkg; do [[ -n ${closure[$pkg]:-} ]] || add_lane "$pkg" optional; done < <(package_lines "$ROOT/system/packages/phone.packages")
while IFS= read -r pkg; do add_lane "$pkg" dev; done < <(package_lines "$ROOT/system/packages/dev.packages")
while IFS= read -r pkg; do add_lane "$pkg" extra; done < <(package_lines "$ROOT/system/packages/aur.packages")
while IFS=$'\t' read -r section pkg; do
	add_lane "$pkg" "hardware:$section"
done < <(awk '
	{
		sub(/#.*/, "")
		gsub(/^[[:space:]]+|[[:space:]]+$/, "")
		if (!length) next
		if ($0 ~ /^\[/) { section = substr($0, 2, length($0) - 2); next }
		print section "\t" $0
	}
' "$ROOT/system/packages/hardware.packages")

for pkg in "${!neutral_hard[@]}" "${!niri_hard[@]}" "${!umbriel_hard[@]}"; do add_lane "$pkg" desktop; done
for pkg in "${!hypr_hard[@]}" "${!hypr_opt[@]}"; do
	[[ -z ${neutral_hard[$pkg]:-}${neutral_opt[$pkg]:-}${niri_hard[$pkg]:-}${niri_opt[$pkg]:-} ]] \
		&& add_lane "$pkg" hyprland
done
for pkg in "${!neutral_opt[@]}" "${!niri_opt[@]}" "${!hypr_opt[@]}" "${!umbriel_opt[@]}"; do
	closure[$pkg]=1
	[[ -n ${expected_lanes[$pkg]:-} ]] || add_lane "$pkg" optional
done
add_lane bash desktop
add_lane ryoku-keyring desktop
add_lane ryoku-palette-bridge desktop
# Empty transitional package that carries v1 Wayfire boxes to v2.
add_lane ryoku-desktop-wayfire optional
add_lane udev desktop
for pkg in dualsensectl dbus hidapi libusb; do add_lane "$pkg" optional; done
# Sight installs trained data only when a recognition language is enabled.
for code in ara chi_sim chi_tra deu fra hin ita jpn kor nld pol por rus spa tha tur ukr vie; do
	add_lane "tesseract-data-$code" optional
done
# Theia installs its reading voice on demand
add_lane espeak-ng optional
# ryoku-gpu-lib32 installs the 32-bit GPU baseline on demand for games.
for pkg in lib32-mesa lib32-vulkan-icd-loader lib32-vulkan-nouveau; do add_lane "$pkg" optional; done
# Ryofiles is optional and sandboxes the decoders these bring.
for pkg in libarchive poppler shared-mime-info util-linux; do add_lane "$pkg" optional; done
# Ryoport ships from its own repository, but it still installs and advises these
# clients through ryoku-host, so their translations stay.
for pkg in freerdp inetutils libisoburn picocom quickemu spice-gtk tigervnc; do
	[[ -n ${closure[$pkg]:-} ]] || add_lane "$pkg" optional
done
# The radio player remains in Arch's base set so ISO pacstrap installs it, but
# Fedora owns it through RPM weak dependencies and the default-on radio
# component. It must not re-enter the Fedora desktop lane as a hard package.
for pkg in mpv mpv-mpris; do expected_lanes[$pkg]='|optional|'; done


canonical_lanes() {
	local encoded=$1 lane out=
	for lane in "${lane_order[@]}"; do
		if [[ $encoded == *"|$lane|"* ]]; then
			[[ -z $out ]] || out+=,
			out+=$lane
		fi
	done
	printf '%s\n' "$out"
}

awk -F '\t' -v table="$TABLE" '
function bad(reason) {
	printf "%s: line %d: %s\n", table, NR, reason > "/dev/stderr"
	failed = 1
}
function package_name(name) { return name ~ /^[A-Za-z0-9][A-Za-z0-9+_.-]*$/ }
NR == 1 {
	if ($0 != "arch\tfedora\tlanes\tnotes") bad("bad header")
	next
}
/^[[:space:]]*#/ || /^[[:space:]]*$/ { next }
{
	if (NF != 4) { bad("expected four tab-separated columns"); next }
	if (!package_name($1)) bad("invalid Arch package name")
	if (seen[$1]++) bad("duplicate Arch package " $1)
	count = split($3, lanes, ",")
	delete row_lane
	for (i = 1; i <= count; i++) {
		if (lanes[i] !~ /^(desktop|dev|system|extra|optional|hyprland|hardware:(amd|intel|nvidia|vm))$/)
			bad("invalid lane " lanes[i])
		if (row_lane[lanes[i]]++) bad("duplicate lane " lanes[i])
	}
	if ($2 == "-") {
		if ($4 == "") bad("unavailable mapping requires notes")
	} else {
		if ($2 ~ /^@/) bad("Fedora mappings must name RPM packages or use -")
		count = split($2, names, /[[:space:]]+/)
		for (i = 1; i <= count; i++) if (!package_name(names[i])) bad("invalid Fedora package " names[i])
	}
}
END { exit failed ? 1 : 0 }
' "$TABLE" || fail "translation table is malformed"

declare -A rows=() row_fedora=() mapped_rpms=()
while IFS=$'\t' read -r arch fedora row_lanes _; do
	[[ $arch == arch || $arch == '#'* || -z $arch ]] && continue
	rows[$arch]=1
	row_fedora[$arch]=$fedora
	if [[ $fedora != - ]]; then
		for pkg in $fedora; do mapped_rpms[$pkg]=1; done
	fi
	[[ -n ${closure[$arch]:-} ]] || fail "translation lies outside the Arch closure: $arch"
	expected=$(canonical_lanes "${expected_lanes[$arch]}")
	[[ $row_lanes == "$expected" ]] || fail "$arch lanes are '$row_lanes', expected '$expected'"
done < "$TABLE"
for pkg in "${!closure[@]}"; do
	[[ -n ${rows[$pkg]:-} ]] || fail "Arch closure package has no Fedora row: $pkg"
done
((${#rows[@]} == ${#closure[@]})) || fail "translation row count does not match closure"

spec_field() {
	local path=$1 field=$2
	awk -v field="$field" '
		$1 == field ":" {
			name = $2
			sub(/%\{\?_isa\}$/, "", name)
			print name
		}
	' "$path"
}

# a plugin RPM pins the exact compositor build it was compiled against
build_locked() {
	local spec=${spec_paths[$1]:-}
	[[ -n $spec ]] && grep -qE '^Requires:[[:space:]]+[^[:space:]]+[[:space:]]+=[[:space:]]+%\{[a-z_]+_evr\}' "$spec"
}

# a weak dependency on one keeps the desktop installable when its COPR moves on
weak_build_locked() {
	[[ -n ${weak[$1]:-} ]] && build_locked "$1"
}

hard_dependency_satisfied() {
	local arch_dep=$1 expected_dep=$2 file_requirement
	[[ -n ${hard[$expected_dep]:-}${provided[$expected_dep]:-} ]] && return 0
	weak_build_locked "$expected_dep" && return 0
	case $arch_dep in
		ffmpeg)
			file_requirement=/usr/bin/ffmpeg
			[[ -n ${hard[$file_requirement]:-} ]]
			;;
		*) return 1 ;;
	esac
}

declare -A spec_names=() spec_paths=() spec_refs=()
spec_count=0
for spec in "$SPECS"/*.spec; do
	[[ -f $spec ]] || continue
	((spec_count += 1))
	mapfile -t names < <(spec_field "$spec" Name)
	((${#names[@]} == 1)) || fail "spec must declare exactly one Name: $spec"
	name=${names[0]}
	[[ ${spec##*/} == "$name.spec" ]] || fail "spec file ${spec##*/} declares Name: $name"
	[[ -z ${spec_names[$name]:-} ]] || fail "duplicate RPM spec name: $name"
	spec_names[$name]=1
	spec_paths[$name]=$spec
	# Fedora and RPM Fusion both provide the commands, but their packages conflict.
	if grep -Eq '^Requires:[[:space:]]+ffmpeg-free([[:space:]]|$)' "$spec"; then
		fail "$name must require /usr/bin/ffmpeg to accept RPM Fusion"
	fi
	while IFS= read -r dep; do
		[[ -n $dep ]] && spec_refs[$dep]=1
	done < <({ spec_field "$spec" Requires; spec_field "$spec" Recommends; spec_field "$spec" Suggests; })
done
((spec_count > 0)) || fail "no RPM specs found under $SPECS"
grep -Fxq /usr/bin/ffprobe < <(spec_field "$SPECS/ryoku-hub.spec" Requires) \
	|| fail "Hub media tools require /usr/bin/ffprobe"

# A transitional RPM only replaces a retired package on a box that has it, so
# nothing installs it and no table names it (tests/v1-stable-upgrade.sh).
spec_refs[ryoku-rashin]=1
for pkg in "${!spec_names[@]}"; do
	[[ -n ${mapped_rpms[$pkg]:-}${spec_refs[$pkg]:-} ]] \
		|| fail "RPM spec is not referenced by the translation table or another RPM: $pkg"
done

for spec_pkg in "${!spec_names[@]}"; do
	pkgbuild=${pkgbuilds[$spec_pkg]:-}
	[[ -n $pkgbuild ]] || continue

	declare -A hard=() weak=() provided=()
	while IFS= read -r dep; do [[ -n $dep ]] && hard[$dep]=1; done < <(spec_field "${spec_paths[$spec_pkg]}" Requires)
	while IFS= read -r dep; do [[ -n $dep ]] && weak[$dep]=1; done < <({
		spec_field "${spec_paths[$spec_pkg]}" Recommends
		spec_field "${spec_paths[$spec_pkg]}" Suggests
	})
	while IFS= read -r dep; do [[ -n $dep ]] && provided[$dep]=1; done < <(spec_field "${spec_paths[$spec_pkg]}" Provides)
	if [[ $spec_pkg == ryoku-desktop-* ]]; then
		for dep in "${!hard[@]}"; do
			! build_locked "$dep" \
				|| fail "$spec_pkg hard-requires $dep, which is locked to one compositor build; make it Recommends"
		done
		for dep in "${!weak[@]}"; do
			build_locked "$dep" || continue
			# A release tagged with the compositor ABI cannot match the desktop release.
			grep -qE '^Release:.*%\{[a-z_]+_build\}' "${spec_paths[$dep]}" || continue
			awk -v dep="$dep" '
				$1 == "Recommends:" && $2 == dep && $3 == "=" && $4 == "%{epoch}:%{version}" { found=1 }
				END { exit !found }
			' "${spec_paths[$spec_pkg]}" || fail "$spec_pkg must recommend $dep by epoch and version"
		done
	fi

	while IFS= read -r raw; do
		[[ -n $raw ]] || continue
		arch_dep=$(strip_dep "$raw")
		[[ -n ${row_fedora[$arch_dep]+set} ]] \
			|| fail "$spec_pkg PKGBUILD dependency has no translation: $arch_dep"
		mapping=${row_fedora[$arch_dep]}
		[[ $mapping != - ]] || continue
		for expected_dep in $mapping; do
			hard_dependency_satisfied "$arch_dep" "$expected_dep" \
				|| fail "$spec_pkg spec misses translated dependency $expected_dep (from $arch_dep)"
		done
	done < <(pkgbuild_field "$pkgbuild" depends)

	while IFS= read -r raw; do
		[[ -n $raw ]] || continue
		arch_dep=$(strip_dep "$raw")
		[[ -n ${row_fedora[$arch_dep]+set} ]] \
			|| fail "$spec_pkg PKGBUILD optional dependency has no translation: $arch_dep"
		mapping=${row_fedora[$arch_dep]}
		[[ $mapping != - ]] || continue
		for expected_dep in $mapping; do
			[[ -n ${hard[$expected_dep]:-}${weak[$expected_dep]:-}${provided[$expected_dep]:-} ]] \
				|| fail "$spec_pkg spec misses translated optional dependency $expected_dep (from $arch_dep)"
		done
	done < <(pkgbuild_field "$pkgbuild" optdepends)
	unset hard weak provided
done

check_resolve_output() {
	local out line sorted
	out=$($RESOLVE --table "$TABLE" "$@") || fail "resolve failed for: $*"
	while IFS= read -r line; do
		[[ -z $line || $line =~ ^[A-Za-z0-9][A-Za-z0-9+_.-]*$ ]] \
			|| fail "resolve printed a non-package value: $line"
	done <<< "$out"
	if [[ -n $out ]]; then
		sorted=$(printf '%s\n' "$out" | LC_ALL=C sort -u)
		[[ $out == "$sorted" ]] || fail "resolve output is not sorted and unique: $*"
	fi
	printf '%s' "$out"
}

for lane in "${lane_order[@]}"; do check_resolve_output --lane "$lane" >/dev/null; done
check_resolve_output >/dev/null

desktop=$(check_resolve_output --lane desktop)
dev=$(check_resolve_output --lane dev)
both=$(check_resolve_output --lane desktop --lane dev)
union=$(printf '%s\n%s\n' "$desktop" "$dev" | awk 'NF' | LC_ALL=C sort -u)
[[ $both == "$union" ]] || fail "repeated --lane arguments do not resolve their union"
grep -qxF fish <<< "$desktop" || fail "desktop lane did not translate fish"
grep -qxF ryoku <<< "$desktop" || fail "desktop lane omitted the Ryoku CLI"
grep -qxF gpk <<< "$desktop" || fail "desktop lane omitted the packaged gpk frontend"
grep -qxF snapper <<< "$desktop" || fail "desktop lane omitted snapper"

dropped=$(check_resolve_output --lane desktop --drop fish --drop chromium)
! grep -qxF fish <<< "$dropped" || fail "repeated --drop left the fish translation"
! grep -qxF chromium <<< "$dropped" || fail "repeated --drop left the chromium package"

fixture=$(mktemp -d)
trap 'rm -rf "$fixture"' EXIT

# The pin refresh runs this check before publishing a new upstream version.
for package in quickshell hyprland-qt-support; do
	grep -qE '^Release:[[:space:]]+[0-9]+\.qt%\{qt_build\}' "$SPECS/$package.spec" \
		|| fail "$package must distinguish builds against different Qt versions"
	if grep -qw "$package" "$PACKAGES"/{build-coprs,coprs}.tsv; then
		fail "$package must use the same Qt build as the desktop"
	fi
done

# Both channels ship Ryotunes 2; keeping Name and Epoch lets RPM remove v1's
# QML files on upgrade.
[[ $(spec_field "$SPECS/ryotunes.spec" Name) == ryotunes && $(spec_field "$SPECS/ryotunes.spec" Epoch) == 1 ]] \
	|| fail "Ryotunes must upgrade in place"
grep -q '^BuildRequires:.*golang' "$SPECS/ryotunes.spec" || fail "Ryotunes 2 needs Go"

(
	# Stable builds Ryotunes 2 from the tag commit verified on main and refuses
	# a Ryotunes 1 release instead of feeding it to the Go spec.
	export RYOKU_GITHUB_API="file://$fixture/api" RYOKU_RYOTUNES_REPO=example/ryotunes
	export RYOKU_FETCH_SOURCES="$fixture/ryotunes-sources" RYOKU_CHANNEL=stable
	api=$fixture/api/repos/$RYOKU_RYOTUNES_REPO
	v1=1111111111111111111111111111111111111111 v2=2222222222222222222222222222222222222222
	mkdir -p "$api/commits" "$api/compare" "$fixture/bin"
	for pair in "1.2.8 $v1" "2.1.0 $v2"; do
		read -r version sha <<<"$pair"
		printf '{"sha":"%s"}\n' "$sha" > "$api/commits/v$version"
		printf '{"status":"ahead","base_commit":{"sha":"%s"},"merge_base_commit":{"sha":"%s"}}\n' \
			"$sha" "$sha" > "$api/compare/$sha...main"
	done
	release() {
		jq -n --arg v "$1" '{tag_name:("v"+$v), draft:false, prerelease:false, target_commitish:"main",
			assets:[{name:("ryotunes-"+$v+"-1-x86_64.pkg.tar.zst")}]}'
	}
	release 1.2.8 | jq -s . > "$api/releases"
	if bash "$SPECS/fetch/ryotunes.sh" 2>"$fixture/err"; then fail "stable built Ryotunes 1 with the Go spec"; fi
	grep -q 'not a Ryotunes 2 release' "$fixture/err" || fail "Ryotunes 1 refusal is unclear"
	{ release 2.1.0; release 1.2.8; } | jq -s . > "$api/releases"
	printf '#!/bin/sh\necho "$*" >> "%s/git.log"\ncase " $* " in *" fetch "*) exit 1 ;; esac\n' "$fixture" > "$fixture/bin/git"
	chmod +x "$fixture/bin/git"
	if PATH="$fixture/bin:$PATH" bash "$SPECS/fetch/ryotunes.sh" 2>/dev/null; then fail "fake source fetch succeeded"; fi
	grep -q "fetch .* https://github.com/example/ryotunes.git $v2\$" "$fixture/git.log" \
		|| fail "stable Ryotunes did not build from the verified tag commit"
	[[ ! -e $RYOKU_FETCH_SOURCES/.version ]] || fail "advanced Ryotunes after a failed fetch"
)

(
	# Ryotunes tags a release without a commit, so VERSION at the tag holds the
	# floor of its line. The archive carries the tag's version, and the spec
	# links the release's track: false for stable, true for a prerelease.
	export RYOKU_GITHUB_API="file://$fixture/api2" RYOKU_RYOTUNES_REPO=example/ryotunes
	api=$fixture/api2/repos/$RYOKU_RYOTUNES_REPO
	src=$fixture/ryotunes-git
	mkdir -p "$api/commits" "$api/compare" "$fixture/gobin" "$src"
	git -C "$src" init -q
	printf '2.1.0\n' > "$src/VERSION"
	printf 'module github.com/ryoku-dev/ryotunes\n' > "$src/go.mod"
	: > "$src/go.sum"
	git -C "$src" add -A
	git -C "$src" -c user.name=test -c user.email=test@example.invalid commit -qm floor
	sha=$(git -C "$src" rev-parse HEAD)
	export GIT_CONFIG_COUNT=2 GIT_CONFIG_KEY_0="url.file://$src.insteadOf" \
		GIT_CONFIG_VALUE_0=https://github.com/example/ryotunes.git \
		GIT_CONFIG_KEY_1=uploadpack.allowAnySHA1InWant GIT_CONFIG_VALUE_1=true
	cat > "$fixture/gobin/go" <<'STUB'
#!/usr/bin/env bash
case $1 in
	mod) [[ $2 != vendor ]] || { mkdir -p vendor && echo '# example.invalid/dep v1.0.0' > vendor/modules.txt; } ;;
	build) printf '%s\n' "$@" >> "$GO_LOG" ;;
	*) exit 1 ;;
esac
STUB
	chmod +x "$fixture/gobin/go"
	export PATH="$fixture/gobin:$PATH" GO_LOG=$fixture/go.log
	printf '{"sha":"%s"}\n' "$sha" > "$api/commits/v2.1.3"
	for branch in main unstable-dev; do
		printf '{"status":"identical","base_commit":{"sha":"%s"},"merge_base_commit":{"sha":"%s"}}\n' \
			"$sha" "$sha" > "$api/compare/$sha...$branch"
	done
	spec_build() { # <sources>: run the spec's %build with its sources
		local dir
		dir=$(mktemp -d "$fixture/build.XXXXXX")
		: > "$GO_LOG"
		awk '/^%build$/ { on = 1; next } /^%/ { on = 0 } on' "$SPECS/ryotunes.spec" \
			| sed "s|%{SOURCE1}|$1/ryotunes-prerelease|g; s|%{version}|2.1.3|g" > "$dir/build.sh"
		(cd "$dir" && bash -e build.sh)
	}
	for channel in stable testing; do
		pre=false target=main
		[[ $channel == stable ]] || pre=true target=unstable-dev
		jq -n --argjson pre "$pre" --arg target "$target" '[{tag_name:"v2.1.3", draft:false, prerelease:$pre,
			target_commitish:$target, assets:[{name:"ryotunes-2.1.3-1-x86_64.pkg.tar.zst"}]}]' > "$api/releases"
		out=$fixture/ryotunes-$channel
		RYOKU_CHANNEL=$channel RYOKU_FETCH_SOURCES=$out bash "$SPECS/fetch/ryotunes.sh" \
			|| fail "$channel could not build a tag-only Ryotunes release"
		[[ $(tar -xzOf "$out/ryotunes-2.1.3.tar.gz" ryotunes-2.1.3/VERSION) == 2.1.3 ]] \
			|| fail "the $channel Ryotunes source does not carry the release version"
		[[ $(<"$out/.version") == 2.1.3 && $(<"$out/ryotunes-prerelease") == "$pre" ]] \
			|| fail "the $channel Ryotunes source has the wrong version or track"
		spec_build "$out"
		[[ $(grep -c "^-ldflags=-s -w -X github.com/ryoku-dev/ryotunes/internal/version.Version=2.1.3 -X github.com/ryoku-dev/ryotunes/internal/version.prerelease=$pre\$" "$GO_LOG") == 2 ]] \
			|| fail "the $channel Ryotunes build does not link prerelease=$pre: $(<"$GO_LOG")"
	done
	# A tag whose VERSION is newer, or on another line, is not that release.
	if bash "$ROOT/release/repo/ryotunes-source.sh" 2.0.9 "$sha" "$fixture/ryotunes-bad" 2>"$fixture/err"; then
		fail "built a Ryotunes release older than its VERSION"
	fi
	grep -q 'VERSION 2.1.0 is not on the line of release 2.0.9' "$fixture/err" || fail "the VERSION refusal is unclear"
)

(
	# Exercise the real resolver and fetch hook using a file-backed release API.
	export RYOKU_GITHUB_API="file://$fixture/api" RYOKU_GITHUB_DL="file://$fixture/download"
	export RYOKU_RYOPORT_REPO=example/ryoport RYOKU_FETCH_SOURCES="$fixture/sources"
	api=$fixture/api/repos/$RYOKU_RYOPORT_REPO
	sha=0123456789abcdef0123456789abcdef01234567
	mkdir -p "$api/commits" "$api/compare"
	printf '{"sha":"%s"}\n' "$sha" > "$api/commits/v2.0.0"
	printf '{"status":"identical","base_commit":{"sha":"%s"},"merge_base_commit":{"sha":"%s"}}\n' \
		"$sha" "$sha" > "$api/compare/$sha...unstable-dev"
	stable=89abcdef0123456789abcdef0123456789abcdef
	printf '{"sha":"%s"}\n' "$stable" > "$api/commits/v1.0.1"
	printf '{"status":"ahead","base_commit":{"sha":"%s"},"merge_base_commit":{"sha":"%s"}}\n' \
		"$stable" "$stable" > "$api/compare/$stable...main"
	: > "$fixture/releases"
	for version in 1.0.1 2.0.0; do
		name=ryoport-$version
		dir=$fixture/download/$RYOKU_RYOPORT_REPO/releases/download/v$version
		mkdir -p "$dir" "$fixture/$name"/{internal/version,vendor,cmd/ryoport}
		touch "$fixture/$name"/{go.mod,vendor/modules.txt,cmd/ryoport/main.go}
		printf 'const Version = "%s"\n' "$version" > "$fixture/$name/internal/version/version.go"
		tar -C "$fixture" -czf "$dir/$name.tar.gz" "$name"
		(cd "$dir" && sha256sum "$name.tar.gz" > "$name.tar.gz.sha256")
		jq -n --arg v "$version" --arg f "$name.tar.gz" \
			'{tag_name: ("v"+$v), draft:false, prerelease:($v|startswith("2.")),
			  target_commitish:(if ($v|startswith("2.")) then "unstable-dev" else "main" end),
			  assets:[{name:$f},{name:($f+".sha256")},{name:("ryoport-"+$v+"-1-x86_64.pkg.tar.zst")}]}' >> "$fixture/releases"
	done
	jq -s . "$fixture/releases" > "$api/releases"
	RYOKU_CHANNEL=stable bash "$SPECS/fetch/ryoport.sh"
	[[ $(<"$RYOKU_FETCH_SOURCES/.version") == 1.0.1 ]] || fail "stable fetched Ryoport 2"
	RYOKU_CHANNEL=testing bash "$SPECS/fetch/ryoport.sh"
	[[ $(<"$RYOKU_FETCH_SOURCES/.version") == 2.0.0 ]] || fail "testing missed Ryoport 2"
	rm "$RYOKU_FETCH_SOURCES/.version"
	printf 'partial' > "$dir/$name.tar.gz"
	rc=0
	RYOKU_CHANNEL=testing bash "$SPECS/fetch/ryoport.sh" 2>/dev/null || rc=$?
	[[ $rc == 65 ]] || fail "a truncated Ryoport archive must end the hook with 65, got $rc"
	[[ ! -e $RYOKU_FETCH_SOURCES/.version ]] || fail "advanced Ryoport after a failed fetch"
)

(
	source "$SPECS/fetch/release-source.sh"
	target=$fixture/source.tar.gz
	printf 'verified' > "$target"
	expected=$(sha256sum "$target")
	# Simulate a reset after writing bytes. A failed download must preserve the
	# previously verified source and leave no partial files for the next build.
	curl() {
		printf '%s\n' "$@" > "$fixture/options"
		while [[ $1 != --output ]]; do shift; done
		printf 'partial' > "$2"
		return 56
	}
	if fetch_pinned_source https://example.invalid/source "$target" "${expected%% *}"; then
		fail "accepted an interrupted package source"
	fi
	for option in --retry-all-errors --retry-max-time --max-time --speed-time --speed-limit; do
		grep -qxF -- "$option" "$fixture/options" || fail "source downloads lack $option"
	done
	[[ $(<"$target") == verified ]] || fail "replaced a verified archive after a reset"
	! compgen -G "$target.part.*" >/dev/null || fail "left a partial source archive"
)

# Publishes stalled on git.outfoxxed.me and on Docker Hub pull limits. Quickshell
# comes from its GitHub mirror, and the pin table must keep it there.
qs_source=$(sed -n 's/^Source0:[[:space:]]*//p' "$SPECS/quickshell.spec")
qs_pattern=$(awk -F'\t' '$1 == "quickshell" { print $12 }' "$ROOT/system/packages/upstream-pins.tsv")
[[ $qs_source == https://github.com/* ]] || fail "quickshell source is not on GitHub: $qs_source"
[[ ${qs_source%%#*} == "${qs_pattern//\{version\}/%\{version\}}" ]] \
	|| fail "upstream-pins quickshell pattern '$qs_pattern' does not match Source0"
grep -qxF '%autosetup -n quickshell-%{version}' "$SPECS/quickshell.spec" \
	|| fail "quickshell must unpack the GitHub archive's quickshell-<version> folder"
for workflow in "$ROOT"/.github/workflows/*.yml; do
	! grep -qE '^[[:space:]]*image:[[:space:]]*(docker\.io/)?(library/)?fedora:' "$workflow" \
		|| fail "${workflow##*/} pulls its Fedora image from Docker Hub"
done

printf 'arch\tfedora\tlanes\tnotes\nbroken\tonly-three\tdesktop\n' > "$fixture/bad.tsv"
if "$RESOLVE" --table "$fixture/bad.tsv" >"$fixture/out" 2>"$fixture/err"; then
	fail "resolve accepted a malformed table"
fi
grep -q 'line 2' "$fixture/err" || fail "malformed-table error did not name the bad line"

# The installer pins the key it fetches; the ryoku-keyring RPM must ship that key.
key="$ROOT/keys/ryoku-release-key.pub.asc"
grep -qF 'keys/ryoku-release-key.pub.asc' "$SPECS/ryoku-keyring.spec" \
	|| fail "ryoku-keyring does not ship $key"
pinned=$(sed -n 's/^[[:space:]]*fedoraKeyFingerprint[[:space:]]*=[[:space:]]*"\([0-9A-F]*\)"$/\1/p' "$ROOT/ryoku-shell-installer/engine.go")
[[ -n $pinned ]] || fail "installer key fingerprint not found"
shipped=$(GNUPGHOME="$fixture" gpg --batch --with-colons --show-keys "$key" 2>/dev/null | awk -F: '$1 == "fpr" { print $10; exit }')
[[ $shipped == "$pinned" ]] || fail "ryoku-keyring key fingerprint '$shipped' does not match the installer's $pinned"
doctor_pinned=$(sed -n 's/^const ryokuReleaseKeyFingerprint = "\([0-9a-f]*\)"$/\1/p' "$ROOT/ryoku/cli/internal/doctor/reconcile_fedora_keyring.go")
[[ ${doctor_pinned^^} == "$pinned" ]] || fail "ryoku doctor checks for key '$doctor_pinned', not the installer's $pinned"
# ryoku doctor deletes each revoked fingerprint from the rpm keyring.
while IFS= read -r revoked || [[ -n $revoked ]]; do
	[[ -z $revoked || $revoked == '#'* ]] && continue
	[[ $revoked =~ ^[0-9A-Fa-f]{40}$ ]] || fail "ryoku-revoked entry is not a full fingerprint: $revoked"
	[[ ${revoked^^} != "$pinned" ]] || fail "ryoku-revoked lists the current release key $pinned"
done < "$ROOT/release/packages/ryoku-keyring/ryoku-revoked"

# Terra's nightly Umbriel stopped before 1.1.0 and conflicts with the stable
# pair; the Obsoletes let a plain upgrade swap a nightly box to stable.
umbriel_spec=$SPECS/ryoku-desktop-umbriel.spec
for pkg in umbriel xdg-desktop-portal-umbriel; do
	[[ ${row_fedora[$pkg]:-} == "$pkg" ]] || fail "$pkg must map to Terra's stable $pkg, not '${row_fedora[$pkg]:-}'"
	grep -qxF "$pkg" <<<"$(spec_field "$umbriel_spec" Requires)" || fail "ryoku-desktop-umbriel does not require $pkg"
	grep -qxF "$pkg-nightly" <<<"$(spec_field "$umbriel_spec" Obsoletes)" || fail "ryoku-desktop-umbriel does not obsolete $pkg-nightly"
	! grep -qxF "$pkg" <<<"$(spec_field "$umbriel_spec" Conflicts)" || fail "ryoku-desktop-umbriel conflicts with the $pkg it requires"
done
# The nightly completions require umbriel-nightly by exact version and come in
# through zsh, fish and bash-completion, so they must go in the same swap or
# the update stops on them.
for shell in bash zsh fish; do
	grep -qxF "umbriel-nightly-$shell-completion" <<<"$(spec_field "$umbriel_spec" Obsoletes)" \
		|| fail "ryoku-desktop-umbriel does not obsolete umbriel-nightly-$shell-completion"
done

# RyoManager resizes and formats through UDisks: a Suggests never installs the
# file system tools, so resize asked people to install ntfsresize.
for tool in udisks2 e2fsprogs btrfs-progs ntfsprogs exfatprogs dosfstools xfsprogs f2fs-tools; do
	grep -qE "^Requires:[[:space:]]+$tool\$" "$SPECS/ryomanager.spec" || fail "ryomanager does not require $tool"
done

# Nothing else runs the suites for the extras download and the fetch hook;
# these workflows run this script.
run_suite() {
	local output
	if ! output=$(cd "$ROOT" && "$@" 2>&1); then
		printf '%s\n' "$output" >&2
		fail "$* failed"
	fi
}
run_suite python3 fedora/tests/fedora-extras.py
run_suite bash tests/fedora-fetch-hook-retry.sh

# a hook that is called directly is never asked again
if [[ $(grep -c 'run_fetch_hook "\$package" "\$hook"' "$SPECS/prepare-srpms.sh") != 1 ]]; then
	fail "prepare-srpms.sh must run the fetch hook exactly once through run_fetch_hook"
fi
if grep -qE 'RYOKU_[A-Z_]+=.*\$hook|^[[:space:]]+"?\$\{?hook' "$SPECS/prepare-srpms.sh"; then
	fail "prepare-srpms.sh calls the fetch hook directly; it must go through run_fetch_hook"
fi

echo "fedora-packages: package closure, translations, and RPM dependencies are complete"
