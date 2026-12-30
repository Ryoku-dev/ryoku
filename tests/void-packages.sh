#!/usr/bin/env bash
# Package closure and Void translation checks. The default path is offline;
# --repo adds one live XBPS repository pass in a disposable container.
set -euo pipefail

ROOT=${RYOKU_PATH:-$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)}
PACKAGES="$ROOT/void/packages"
TABLE="$PACKAGES/translations.tsv"
RESOLVE="$ROOT/system/packages/resolve"
SRCPKGS="$PACKAGES/srcpkgs"
COMPONENTS="$ROOT/installation/installerplan/components.tsv"
MODE=${1:-}

fail() { echo "void-packages: $*" >&2; exit 1; }

case $MODE in
	''|--repo) ;;
	*) fail "usage: ${0##*/} [--repo]" ;;
esac

[[ -f $TABLE ]] || fail "missing translation table: $TABLE"
[[ -x $RESOLVE ]] || fail "resolver is not executable: $RESOLVE"
[[ $(head -n 1 "$RESOLVE") == '#!/bin/sh' ]] || fail "resolver must use #!/bin/sh"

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
gaming_arch=(
	steam
	lib32-mesa
	lib32-vulkan-icd-loader
	lib32-gcc-libs
	lib32-libglvnd
	lib32-libdrm
	lib32-libva
)
gaming_packages=$(IFS=,; printf '%s' "${gaming_arch[*]}")
gaming_row=$(awk -F '\t' '$1 == "void-gaming" {
	if (++found > 1) exit 1
	print $5 "|" $7 "|" $8 "|" $9 "|" $10
}
END { if (found != 1) exit 1 }' "$COMPONENTS") \
	|| fail "installer plan must contain exactly one void-gaming component"
[[ $gaming_row == "$gaming_packages|off|gaming|false|void" ]] \
	|| fail "void-gaming must be Void-only, offline, default-off, and keep the expected package list"

add_lane() {
	local pkg=$1 lane=$2 current=${expected_lanes[$1]:-}
	closure[$pkg]=1
	[[ $current == *"|$lane|"* ]] || expected_lanes[$pkg]="$current|$lane|"
}

for pkg in "${gaming_arch[@]}"; do add_lane "$pkg" desktop; done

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
# Empty transitional packages that carry v1 Rashin and Wayfire boxes to v2.
for pkg in ryoku-desktop-wayfire ryoku-rashin; do add_lane "$pkg" optional; done
add_lane udev desktop
for pkg in dualsensectl dbus hidapi libusb; do add_lane "$pkg" optional; done
# Sight installs trained data only when a recognition language is enabled.
for code in ara chi_sim chi_tra deu fra hin ita jpn kor nld pol por rus spa tha tur ukr vie; do
	add_lane "tesseract-data-$code" optional
done
# Theia installs its reading voice on demand
add_lane espeak-ng optional
# Ryofiles is optional and sandboxes the decoders these bring.
for pkg in libarchive poppler shared-mime-info util-linux; do add_lane "$pkg" optional; done
# Ryoport ships from its own repository, but it still installs and advises these
# clients through ryoku-host, so their translations stay.
for pkg in freerdp inetutils libisoburn picocom quickemu spice-gtk tigervnc; do
	[[ -n ${closure[$pkg]:-} ]] || add_lane "$pkg" optional
done
# The radio player remains in Arch's base set so ISO pacstrap installs it, but
# Void owns it through the default-on radio component rather than the desktop
# package. It must not re-enter the Void desktop lane as a hard package.
for pkg in mpv mpv-mpris; do expected_lanes[$pkg]='|optional|'; done

# The GPU helper still requests Nouveau on demand; the gaming component owns
# its baseline Mesa and Vulkan packages.
add_lane lib32-vulkan-nouveau optional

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
	if ($0 != "arch\tvoid\tlanes\tnotes") bad("bad header")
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
	if ($2 == "@fetch") bad("@fetch mappings are no longer supported")
	if ($2 == "@repo" || $2 == "-") {
		if ($4 == "") bad("special mapping requires notes")
		if ($4 ~ /^repo=/) bad("special mapping cannot declare a repository")
		if ($2 == "@repo" && $4 != "Ryoku-owned package built from the checkout.")
			bad("@repo mapping has the wrong ownership note")
	} else {
		if ($4 != "" && $4 !~ /^repo=(ryoku|multilib|nonfree|multilib-nonfree|universal)$/)
			bad("invalid repository declaration " $4)
		count = split($2, names, /[[:space:]]+/)
		for (i = 1; i <= count; i++) if (!package_name(names[i])) bad("invalid Void package " names[i])
	}
	if ($1 == "snapper" && ($2 != "snapper" || $4 != ""))
		bad("snapper must map to the Void package")
	if ($1 == "limine-snapper-sync" && ($2 != "limine-snapper-sync" || $4 != "repo=ryoku"))
		bad("limine-snapper-sync must map to the Ryoku repository")
	if ($1 == "snap-pac" && ($2 != "-" || $4 != "XBPS has no transaction hooks; ryoku update creates snapshots itself."))
		bad("snap-pac must explain the XBPS snapshot boundary")
	if ($1 == "limine-mkinitcpio-hook" && ($2 != "-" || $4 != "Void uses dracut; Ryoku'\''s kernel hook writes Limine entries."))
		bad("limine-mkinitcpio-hook must explain the dracut path")
}
END { exit failed ? 1 : 0 }
' "$TABLE" || fail "translation table is malformed"

declare -A rows=() row_void=() template_refs=()
while IFS=$'\t' read -r arch void row_lanes notes; do
	[[ $arch == arch || $arch == '#'* || -z $arch ]] && continue
	rows[$arch]=1
	row_void[$arch]=$void
	if [[ $void == @repo ]]; then
		template_refs[$arch]=1
	elif [[ $notes == repo=ryoku ]]; then
		for pkg in $void; do template_refs[$pkg]=1; done
	fi
	[[ -n ${closure[$arch]:-} ]] || fail "translation lies outside the Arch closure: $arch"
	expected=$(canonical_lanes "${expected_lanes[$arch]}")
	[[ $row_lanes == "$expected" ]] || fail "$arch lanes are '$row_lanes', expected '$expected'"
done < "$TABLE"
for pkg in "${!closure[@]}"; do
	[[ -n ${rows[$pkg]:-} ]] || fail "Arch closure package has no Void row: $pkg"
done
((${#rows[@]} == ${#closure[@]})) || fail "translation row count does not match closure"

for pkg in "${!template_refs[@]}"; do
	[[ -f $SRCPKGS/$pkg/template ]] \
		|| fail "Ryoku repository mapping has no template: $pkg"
done

template_count=0
for template in "$SRCPKGS"/*/template; do
	[[ -f $template ]] || continue
	((template_count += 1))
	dir_pkg=${template%/template}
	dir_pkg=${dir_pkg##*/}
	template_pkg=$(bash -c 'source "$1"; printf "%s" "$pkgname"' _ "$template") \
		|| fail "could not read template: $template"
	[[ $template_pkg == "$dir_pkg" ]] \
		|| fail "template directory $dir_pkg declares pkgname=$template_pkg"
	[[ $template_pkg == ryoku-keyring || -n ${template_refs[$template_pkg]:-} ]] \
		|| fail "template is not referenced by @repo or repo=ryoku: $template_pkg"

	pkgbuild=${pkgbuilds[$template_pkg]:-}
	[[ -n $pkgbuild ]] || continue
	declare -A template_depends=()
	template_dep_list=$(bash -c 'source "$1"; printf "%s\n" ${depends:-}' _ "$template") \
		|| fail "could not read depends from $template"
	while IFS= read -r raw; do
		[[ -n $raw ]] || continue
		name=$(strip_dep "${raw#virtual?}")
		template_depends[$name]=1
	done <<< "$template_dep_list"
	template_provides=$(bash -c 'source "$1"; printf "%s\n" ${provides:-}' _ "$template") \
		|| fail "could not read provides from $template"

	while IFS= read -r raw; do
		arch_dep=$(strip_dep "$raw")
		[[ -n $arch_dep ]] || continue
		[[ -n ${row_void[$arch_dep]+set} ]] \
			|| fail "$template_pkg PKGBUILD dependency has no translation: $arch_dep"
		mapping=${row_void[$arch_dep]}
		case $mapping in
			-) continue ;;
			@repo) expected_list=$arch_dep ;;
			*) expected_list=$mapping ;;
		esac
		for expected_dep in $expected_list; do
			# A compositor variant is pulled by the base through its virtual;
			# xbps-src cannot build the reverse edge, so the variant omits it.
			if [[ $expected_dep == ryoku-desktop && $template_provides == *ryoku-desktop-compositor-* ]]; then
				continue
			fi
			# Void installs the snapshot stack from the system lane.
			if [[ $template_pkg == ryoku && $expected_dep == snapper ]]; then
				continue
			fi
			# Desktop notifications are optional; the service is headless.
			if [[ $template_pkg == limine-snapper-sync && $expected_dep == libnotify ]]; then
				continue
			fi
			[[ -n ${template_depends[$expected_dep]:-} ]] \
				|| fail "$template_pkg template misses translated dependency $expected_dep (from $arch_dep)"
		done
	done < <(pkgbuild_field "$pkgbuild" depends)
	unset template_depends
done
((template_count > 0)) || fail "no XBPS templates found under $SRCPKGS"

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
grep -qxF fish-shell <<< "$desktop" || fail "desktop lane did not translate fish"
grep -qxF ryoku <<< "$desktop" || fail "desktop lane omitted an @repo package"
grep -qxF gpk <<< "$desktop" || fail "desktop lane omitted the packaged gpk frontend"
grep -qxF snapper <<< "$desktop" || fail "desktop lane omitted snapper"
# Void's plain syntax-highlighting is the Qt 5 build. It has no QML module, so
# every shell part that colours code stays blank with it.
template_depends=$(bash -c 'source "$1" >/dev/null 2>&1; printf "%s\n" $depends' _ "$SRCPKGS/ryoku-desktop/template")
for list in "$desktop" "$template_depends"; do
	grep -qxF kf6-syntax-highlighting <<< "$list" || fail "the Void desktop omits kf6-syntax-highlighting, the Qt 6 build"
	! grep -qxF syntax-highlighting <<< "$list" || fail "the Void desktop installs the Qt 5 build of syntax-highlighting"
done

declare -A gaming_void=(
	[steam]=steam
	[lib32-mesa]=mesa-dri-32bit
	[lib32-vulkan-icd-loader]=vulkan-loader-32bit
	[lib32-gcc-libs]='libgcc-32bit libstdc++-32bit'
	[lib32-libglvnd]=libglvnd-32bit
	[lib32-libdrm]=libdrm-32bit
	[lib32-libva]=libva-32bit
)
grep -qxF void-repo-nonfree <<< "$desktop" \
	|| fail "Void gaming did not enable nonfree for Steam"
grep -qxF void-repo-multilib <<< "$desktop" \
	|| fail "Void gaming did not enable multilib for 32-bit libraries"

gaming_drop_args=()
for arch in "${gaming_arch[@]}"; do gaming_drop_args+=(--drop "$arch"); done
desktop_no_gaming=$(check_resolve_output --lane desktop "${gaming_drop_args[@]}")
for arch in "${gaming_arch[@]}"; do
	single_drop=$(check_resolve_output --lane desktop --drop "$arch")
	for package in ${gaming_void[$arch]}; do
		grep -qxF "$package" <<< "$desktop" \
			|| fail "Void gaming omitted $package translated from $arch"
		! grep -qxF "$package" <<< "$desktop_no_gaming" \
			|| fail "default-off Void gaming left $package installed"
		! grep -qxF "$package" <<< "$single_drop" \
			|| fail "--drop $arch left translated package $package"
	done
done
! grep -q '^void-repo-' <<< "$desktop_no_gaming" \
	|| fail "default-off Void gaming enabled an unnecessary Void repository"
system=$(check_resolve_output --lane system)
grep -qxF snapper <<< "$system" || fail "system lane omitted snapper"
grep -qxF limine-snapper-sync <<< "$system" || fail "system lane omitted limine-snapper-sync"
amd=$(check_resolve_output --lane hardware:amd)
grep -qxF void-repo-multilib <<< "$amd" || fail "AMD 32-bit packages did not enable Void multilib"
! grep -q '^void-repo-.*nonfree$' <<< "$amd" || fail "AMD lane enabled an unnecessary nonfree repository"
intel=$(check_resolve_output --lane hardware:intel)
grep -qxF void-repo-multilib <<< "$intel" || fail "Intel 32-bit packages did not enable Void multilib"
grep -qxF void-repo-nonfree <<< "$intel" || fail "Intel microcode did not enable Void nonfree"
nvidia=$(check_resolve_output --lane hardware:nvidia)
# Void's nvidia package blacklists nouveau, and its open kernel modules only
# drive Turing and newer: installed blindly it leaves an older card with no
# driver at all. It stays out until the driver step picks a branch per GPU.
! grep -qE '^nvidia($|-libs)' <<< "$nvidia" ||
	fail "NVIDIA lane installs the proprietary driver before the Void driver step chooses a branch"
vm=$(check_resolve_output --lane hardware:vm)
grep -qxF void-repo-multilib <<< "$vm" || fail "VM 32-bit packages did not enable Void multilib"
dropped=$(check_resolve_output --lane desktop --drop fish --drop chromium)
! grep -qxF fish-shell <<< "$dropped" || fail "repeated --drop left the fish translation"
! grep -qxF chromium <<< "$dropped" || fail "repeated --drop left the chromium package"

session=$(check_resolve_output --lane hyprland --session)
while IFS= read -r pkg; do
	grep -qxF "$pkg" <<< "$session" || fail "--session omitted $pkg"
done < <(package_lines "$PACKAGES/sets/session.packages")
build=$(check_resolve_output --lane hyprland --build)
while IFS= read -r pkg; do
	grep -qxF "$pkg" <<< "$build" || fail "--build omitted $pkg"
done < <(package_lines "$PACKAGES/sets/build.packages")
for pkg in pipewire-devel libdrm-devel qt6-quick3d-devel; do
	grep -qxF "$pkg" <<< "$build" || fail "Hub and Blobs source builds need $pkg"
done

fixture=$(mktemp -d)
trap 'rm -rf "$fixture"' EXIT

(
	cd "$fixture"
	mkdir -p etc/xbps.d
	old=etc/xbps.d/10-universalrepository.conf
	opt=etc/xbps.d/ryoku-universal.repo
	migrate() { ACTION=post sh "$SRCPKGS/ryoku/INSTALL"; }
	migrate
	[[ ! -e $opt ]] || fail "enabled UniversalRepository on an unconfigured host"
	printf 'repository=https://universalrepo.pages.dev/void\n' > original
	cp original "$old"
	migrate
	migrate
	[[ ! -e $old ]] && cmp -s original "$opt" || fail "failed to lower the managed repository's priority"
	mv "$opt" "$old"
	printf '# custom\n' >> "$old"
	migrate
	[[ -f $old && ! -e $opt ]] || fail "migrated customized repository settings"
	ln -sf "$PWD/original" "$old"
	migrate
	[[ -L $old && ! -e $opt ]] || fail "migrated a repository symlink"
	rm "$old"
	cp original "$old"
	ln -s /dev/null "$opt"
	migrate
	[[ -f $old && -L $opt ]] || fail "overwrote a local repository mask"
)

(
	export RYOKU_VOID_ISO_OFFLINE_WORK="$fixture/iso-work"
	export RYOKU_VOID_ISO_VERIFY_ROOT="$fixture/iso-verify"
	export RYOKU_VOID_ISO_KEYRING_DIR="$SRCPKGS/ryoku-keyring/files"
	export RYOKU_VOID_ISO_KEYS_OUT="$fixture/iso-keys"
	export RYOKU_VOID_ISO_RYOKU_REPO=https://example.invalid/ryoku
	export FIXTURE_VERSION
	FIXTURE_VERSION=$(<"$ROOT/VERSION")
	export PATH="$fixture/iso-bin:$PATH"
	mkdir -p "$fixture/iso-bin"
	cat > "$fixture/iso-bin/xbps-install" <<'STUB'
#!/usr/bin/env bash
set -eu
[[ $3 == -c ]] || exit 0
key=$2/var/db/xbps/keys/24:31:74:2d:c9:be:6e:67:29:4b:1a:54:8c:54:9a:e7.plist
[[ -s $key ]] || exit 1
if [[ ${TAMPER:-} && $2 == */root-nvidia ]]; then
	printf 'changed\n' > "$key"
fi
for name in ryoku-desktop ryoku-blobs; do
	printf package > "$4/$name-$FIXTURE_VERSION.r123.gabc1234_1.x86_64.xbps"
done
printf headers > "$4/linux6.12-headers-1.0_1.x86_64.xbps"
STUB
	cat > "$fixture/iso-bin/xbps-rindex" <<'STUB'
#!/usr/bin/env bash
[[ $1 != --add ]] || echo index > "${2%/*}/$XBPS_TARGET_ARCH-repodata"
STUB
	chmod +x "$fixture/iso-bin"/xbps-*
	offline=(bash "$ROOT/void/iso/offline-repo.sh" "$ROOT" "$fixture/iso")
	if FIXTURE_VERSION=0.0.0 "${offline[@]}" >"$fixture/stale" 2>&1; then
		fail "accepted an incompatible Void desktop"
	fi
	grep -q 'expected one ryoku-desktop archive' "$fixture/stale" || fail "wrong Void version error"
	"${offline[@]}" > /dev/null
	grep -q 'ryoku-blobs-' "$fixture/iso/package-sizes" || fail "missing live plugin in package sizes"
	[[ ! -e $fixture/iso-keys/24:31:74:2d:c9:be:6e:67:29:4b:1a:54:8c:54:9a:e7.plist ]] || fail "added Universal to the live keyring"
	sed -n '/<data>/,/<\/data>/{s/<[^>]*>//g;p;}' "$fixture"/iso/keys/universal/*.plist |
		tr -d '[:space:]' | base64 -d | cmp -s - "$PACKAGES/repo/universal.pub" || fail "ISO signer mismatch"
	if TAMPER=1 "${offline[@]}" >"$fixture/iso-tamper" 2>&1; then
		fail "accepted a changed key in a secondary ISO download"
	fi
	grep -q 'signing keys changed during the nvidia sync' "$fixture/iso-tamper" || fail "wrong ISO sync failure"
)

(
	pin=$(openssl pkey -pubin -in "$PACKAGES/repo/universal.pub" -outform DER | sha256sum)
	grep -Eq "universalRepoPublicKeyDERHash[[:space:]]*=[[:space:]]*\"${pin%% *}\"" \
		"$ROOT/ryoku/cli/internal/host/repo.go" || fail "builder and installed host trust different UniversalRepository keys"

	export INPUT_REPO="$fixture/input"
	mkdir -p "$INPUT_REPO/bin"
	cp "$PACKAGES/repo/universal-inputs.sh" "$INPUT_REPO"
	openssl genrsa -out "$INPUT_REPO/test.key" 2048 2>/dev/null
	openssl pkey -in "$INPUT_REPO/test.key" -pubout -out "$INPUT_REPO/universal.pub"
	printf 'example\tfirst second\tdesktop\trepo=universal\nother\tother\tdesktop\t\n' > "$INPUT_REPO/table"
	for pkg in first second; do
		file=$INPUT_REPO/$pkg-1.0_1.x86_64.xbps
		printf '%s\n' "$pkg" > "$file"
		openssl dgst -sha256 -sign "$INPUT_REPO/test.key" -out "$file.sig2" "$file"
	done
	cat > "$INPUT_REPO/bin/stub" <<'STUB'
#!/usr/bin/env bash
set -eu
last=${!#}
case ${0##*/} in
	xbps-query)
		calls=$(($(cat "$INPUT_REPO/calls" 2>/dev/null || echo 0) + 1))
		echo "$calls" > "$INPUT_REPO/calls"
		if ((calls <= ${FAKE_FAILS:-0})); then
			echo "ERROR: failed to open repository: https://example.invalid: Input/output error" >&2
			exit 95
		fi
		[[ ${MODE:-} != missing ]] || exit 2
		[[ ${MODE:-} != wrong-name ]] || last=other
		if [[ ${MODE:-} == swapped && " $* " != *' -M '* ]]; then last=second; fi
		printf '%s-1.0_1\n' "${last%%>*}" ;;
	xbps-uhelper) printf '%s\n' "${last%-*}" ;;
	xbps-rindex) [[ ${MODE:-} != invalid-index ]] ;;
	curl)
		[[ ${MODE:-} != interrupted ]] || exit 56
		cp "$INPUT_REPO/${last##*/}" "${@: -2:1}" ;;
	sleep) printf '%s ' "$1" >> "$INPUT_REPO/sleeps" ;;
esac
STUB
	chmod +x "$INPUT_REPO/bin/stub"
	for cmd in xbps-query xbps-uhelper xbps-rindex curl sleep; do ln -s stub "$INPUT_REPO/bin/$cmd"; done
	export PATH="$INPUT_REPO/bin:$PATH"
	inputs=(bash "$INPUT_REPO/universal-inputs.sh" x86_64 "$fixture/binpkgs" "$INPUT_REPO/table")
	"${inputs[@]}" 'other' ''
	[[ ! -e $fixture/binpkgs ]] || fail "unrelated build fetched third-party inputs"
	for mode in wrong-name interrupted swapped invalid-index; do
		if MODE=$mode "${inputs[@]}" 'other first>=1.0 second' > /dev/null 2>&1; then
			fail "accepted invalid UniversalRepository input ($mode)"
		fi
		[[ ! -e $fixture/binpkgs ]] || fail "failed verification left partial build inputs"
	done
	printf 'tampered\n' >> "$INPUT_REPO/first-1.0_1.x86_64.xbps"
	if "${inputs[@]}" 'first second' >"$fixture/signer" 2>&1; then fail "accepted a tampered archive"; fi
	grep -Eq 'signed first-1\.0_1\.x86_64\.xbps with another key than the pinned MD5:' "$fixture/signer" ||
		fail "a failed signature check does not name the file and the pinned key"
	[[ ! -e $fixture/binpkgs ]] || fail "an unsigned archive reached the build cache"
	printf 'first\n' > "$INPUT_REPO/first-1.0_1.x86_64.xbps"
	"${inputs[@]}" 'first>=1.0 other second' 'second' >/dev/null
	[[ $(ls -A "$fixture/binpkgs") == $'first-1.0_1.x86_64.xbps\nsecond-1.0_1.x86_64.xbps' ]] \
		|| fail "build cache should contain only selected dependency archives"

	# An unreachable UniversalRepository is retried; a missing package fails at once.
	rm -rf "$fixture/binpkgs" "$INPUT_REPO/calls" "$INPUT_REPO/sleeps"
	FAKE_FAILS=2 "${inputs[@]}" 'first second' >/dev/null 2>"$fixture/err" \
		|| fail "a briefly unreachable UniversalRepository failed the build: $(<"$fixture/err")"
	[[ $(<"$INPUT_REPO/sleeps") == '10 20 ' ]] || fail "wrong retry waits: $(<"$INPUT_REPO/sleeps")"
	rm -rf "$fixture/binpkgs" "$INPUT_REPO/calls" "$INPUT_REPO/sleeps"
	if MODE=missing "${inputs[@]}" 'first' >/dev/null 2>&1; then fail "accepted a missing UniversalRepository package"; fi
	[[ $(<"$INPUT_REPO/calls") == 1 && ! -e $INPUT_REPO/sleeps ]] || fail "a missing package was retried"
	rm -f "$INPUT_REPO/calls"
	if FAKE_FAILS=99 "${inputs[@]}" 'first' >/dev/null 2>&1; then fail "accepted a UniversalRepository that never opened"; fi
	[[ $(<"$INPUT_REPO/calls") == 4 ]] || fail "gave up after the wrong number of attempts: $(<"$INPUT_REPO/calls")"
	[[ ! -e $fixture/binpkgs ]] || fail "a failed fetch left partial build inputs"
)

(
	# Both channels replace the same XBPS package with Ryotunes 2, including v1's QML files.
	# shellcheck source=void/packages/srcpkgs/ryotunes/template
	source "$SRCPKGS/ryotunes/template"
	[[ $pkgname == ryotunes && $version == 2.* && $hostmakedepends == *go* && $checksum == UNSTAMPED ]] \
		|| fail "Ryotunes needs the vendored v2 sources"

	# The update track is linked in, and build-repo.sh stamps it: false on
	# stable, true on testing. An unstamped template refuses to build.
	msg_error() { printf '%b' "$*" >&2; exit 1; }
	go() { printf '%s\n' "$@" >> "$fixture/void-go.log"; }
	(cd "$(mktemp -d "$fixture/void-build.XXXXXX")" && do_build) 2>"$fixture/err" \
		&& fail "built Ryotunes without a stamped track"
	grep -q 'did not stamp _prerelease' "$fixture/err" || fail "the unstamped Ryotunes refusal is unclear"
	stamp=$(grep -F 's/^_prerelease=UNSTAMPED' "$PACKAGES/repo/build-repo.sh" || true)
	[[ $stamp == *'_prerelease=$ryotunes_prerelease/'* ]] && grep -q '((testing == 0)) || ryotunes_prerelease=true' "$PACKAGES/repo/build-repo.sh" \
		|| fail "build-repo.sh does not stamp the Ryotunes track by channel"
	for pre in false true; do
		sed "s/^_prerelease=UNSTAMPED\$/_prerelease=$pre/" "$SRCPKGS/ryotunes/template" > "$fixture/ryotunes.template"
		# shellcheck source=/dev/null
		source "$fixture/ryotunes.template"
		: > "$fixture/void-go.log"
		(cd "$(mktemp -d "$fixture/void-build.XXXXXX")" && do_build)
		[[ $(grep -c "^-ldflags=-s -w -X github.com/ryoku-dev/ryotunes/internal/version.Version=$version -X github.com/ryoku-dev/ryotunes/internal/version.prerelease=$pre\$" "$fixture/void-go.log") == 2 ]] \
			|| fail "Void Ryotunes does not link prerelease=$pre: $(<"$fixture/void-go.log")"
	done
	unset -f go

	# Ryotunes tags a release without a commit, so VERSION at the tag holds the
	# floor of its line; the vendored archive carries the tag's version.
	src=$fixture/ryotunes-git
	mkdir -p "$src" "$fixture/gobin"
	git -C "$src" init -q
	printf '2.1.0\n' > "$src/VERSION"
	printf 'module github.com/ryoku-dev/ryotunes\n' > "$src/go.mod"
	: > "$src/go.sum"
	git -C "$src" add -A
	git -C "$src" -c user.name=test -c user.email=test@example.invalid commit -qm floor
	printf '#!/bin/sh\n[ "$2" != vendor ] || { mkdir -p vendor && echo "# example.invalid/dep v1.0.0" > vendor/modules.txt; }\n' \
		> "$fixture/gobin/go"
	chmod +x "$fixture/gobin/go"
	source_build() {
		PATH="$fixture/gobin:$PATH" GIT_CONFIG_COUNT=2 GIT_CONFIG_KEY_0="url.file://$src.insteadOf" \
			GIT_CONFIG_VALUE_0=https://github.com/Ryoku-dev/ryotunes.git \
			GIT_CONFIG_KEY_1=uploadpack.allowAnySHA1InWant GIT_CONFIG_VALUE_1=true \
			bash "$ROOT/release/repo/ryotunes-source.sh" "$1" "$(git -C "$src" rev-parse HEAD)" "$fixture/ryotunes-$1"
	}
	source_build 2.1.3 || fail "Void could not build a tag-only Ryotunes release"
	[[ $(tar -xzOf "$fixture/ryotunes-2.1.3/ryotunes-2.1.3.tar.gz" ryotunes-2.1.3/VERSION) == 2.1.3 ]] \
		|| fail "the Void Ryotunes source does not carry the release version"
	source_build 2.0.9 2>"$fixture/err" && fail "built a Ryotunes release older than its VERSION"
	grep -q 'VERSION 2.1.0 is not on the line of release 2.0.9' "$fixture/err" || fail "the VERSION refusal is unclear"

	source "$PACKAGES/repo/release-source.sh"
	export RYOKU_GITHUB_DL="file://$fixture"
	dir=$fixture/example/ryoport/releases/download/v2.0.0
	mkdir -p "$dir"
	archive=ryoport-2.0.0.tar.gz
	expected=$(printf 'a%.0s' {1..64})
	printf '%s  %s\n' "$expected" "$archive" > "$dir/$archive.sha256"
	release=$(jq -n --arg file "$archive" '{
		draft:false, prerelease:true, tag_name:"v2.0.0", ryoku_commit:("b"*40),
		assets:[{name:$file},{name:($file+".sha256")}] }')
	ryoport_sum() {
		release_source_checksum ryoport example/ryoport "$1" '^v2\.[0-9]+\.[0-9]+$'
	}
	[[ $(RYOKU_CHANNEL=testing ryoport_sum "$release") == "$expected" ]] \
		|| fail "verified Ryoport prerelease did not reach testing"
	if RYOKU_CHANNEL=stable ryoport_sum "$release" >/dev/null; then
		fail "accepted a prerelease for stable"
	fi
	for invalid in 'del(.ryoku_commit)' '.draft = true' '.assets += [.assets[0]]'; do
		if RYOKU_CHANNEL=testing ryoport_sum "$(jq "$invalid" <<<"$release")" >/dev/null; then
			fail "accepted invalid release metadata ($invalid)"
		fi
	done
	printf '%s  wrong.tar.gz\n' "$expected" > "$dir/$archive.sha256"
	if RYOKU_CHANNEL=testing ryoport_sum "$release" >/dev/null; then
		fail "accepted a Ryoport checksum for another archive"
	fi
)

(
	# the whole build-repo.sh needs a Void container, so only its two helpers run here
	repo_sh=$PACKAGES/repo/build-repo.sh
	grep -qF 'retry_download git -C "$VP" fetch' "$repo_sh" \
		|| fail "the void-packages fetch does not ask again"
	grep -qF 'retry_download ./xbps-src binary-bootstrap' "$repo_sh" \
		|| fail "the bootstrap does not ask again"
	! grep -E '^[[:space:]]*xbps-install' "$PACKAGES/repo/container-runner.sh" \
		|| fail "container-runner.sh asks Void's mirror only once"
	grep -qF 'build_package "$pkg"' "$repo_sh" \
		|| fail "the build loop does not call build_package"
	grep -qF -- '--retry-all-errors' "$PACKAGES/repo/universal-inputs.sh" \
		|| fail "universal-inputs.sh gives up on a reset connection"
	grep -qF -- '--retry-all-errors' "$PACKAGES/repo/release-source.sh" \
		|| fail "release-source.sh gives up on a reset connection"
	eval "$(sed -n '/^retry_download() {/,/^}/p' "$repo_sh")"
	eval "$(sed -n '/^build_package() {/,/^}/p' "$repo_sh")"
	WORK=$fixture/pkg-build VP=$fixture/vp
	PKG_STATE=$fixture/pkgstate GIT_STATE=$fixture/gitstate
	mkdir -p "$WORK" "$VP"
	log() { printf '%s\n' "$*"; }
	sleep() { printf '%s ' "$1" >> "$WORK/sleeps"; }
	cat > "$VP/xbps-src" <<'STUB'
#!/usr/bin/env bash
n=$(($(cat "$PKG_STATE/n" 2>/dev/null || echo 0) + 1))
echo "$n" > "$PKG_STATE/n"
case $PKG_MODE in
	flaky)
		if ((n > 1)); then printf 'do_build: done\n'; exit 0; fi
		printf "ryoku-desktop: failed to fetch 'x.tar.gz'.\n" >&2; exit 1 ;;
	dead)
		printf "ryotunes: failed to fetch 'y.tar.gz'.\n" >&2; exit 1 ;;
	mismatch)
		printf "SHA256 mismatch for 'y.tar.gz':\n"
		printf "ryotunes: failed to fetch 'y.tar.gz'.\n" >&2; exit 1 ;;
	mirror)
		if ((n > 1)); then exit 0; fi
		printf "[trans] failed to download \`unzip-6.0_16.x86_64.xbps' package\n" >&2; exit 1 ;;
	compile)
		printf 'ERROR: do_compile: detected error\n' >&2; exit 7 ;;
esac
STUB
	chmod +x "$VP/xbps-src"
	pkg_run() { # mode
		local rc=0
		rm -rf "$PKG_STATE" "$WORK/sleeps" "$WORK/build-example.log"
		mkdir -p "$PKG_STATE"
		export PKG_MODE=$1 PKG_STATE
		build_package example >"$WORK/out" 2>&1 || rc=$?
		pkg_rc=$rc
		pkg_calls=$(cat "$PKG_STATE/n")
		pkg_sleeps=$(cat "$WORK/sleeps" 2>/dev/null || printf none)
	}
	pkg_run flaky
	[[ $pkg_rc == 0 && $pkg_calls == 2 ]] \
		|| fail "one lost download failed the build: rc=$pkg_rc calls=$pkg_calls"
	[[ $pkg_sleeps == '10 ' ]] || fail "wrong pause before a build retry: $pkg_sleeps"
	grep -qF 'failed to fetch' "$WORK/out" || fail "the shown log lost the failed try"
	[[ $(cat "$WORK/build-example.log") == 'do_build: done' ]] \
		|| fail "an earlier try's output was kept for the later ones"
	pkg_run mirror
	[[ $pkg_rc == 0 && $pkg_calls == 2 ]] \
		|| fail "one lost Void package failed the build: rc=$pkg_rc calls=$pkg_calls"
	pkg_run dead
	[[ $pkg_rc == 1 && $pkg_calls == 3 ]] \
		|| fail "a fetch that never worked: rc=$pkg_rc calls=$pkg_calls"
	[[ $pkg_sleeps == '10 20 ' ]] || fail "wrong pauses between build retries: $pkg_sleeps"
	pkg_run mismatch
	[[ $pkg_rc == 1 && $pkg_calls == 1 && $pkg_sleeps == none ]] \
		|| fail "a checksum mismatch was asked for again: calls=$pkg_calls"
	pkg_run compile
	[[ $pkg_rc == 7 && $pkg_calls == 1 ]] \
		|| fail "a compile error did not keep the xbps-src exit code: rc=$pkg_rc calls=$pkg_calls"
	git() {
		local n
		n=$(($(cat "$GIT_STATE/n" 2>/dev/null || echo 0) + 1))
		echo "$n" > "$GIT_STATE/n"
		if ((n <= GIT_FAILS)); then
			printf 'fatal: unable to access: Transferred a partial file\n' >&2
			return 128
		fi
	}
	fetch_run() { # failures
		local rc=0
		rm -rf "$GIT_STATE" "$WORK/sleeps"
		mkdir -p "$GIT_STATE"
		export GIT_STATE
		GIT_FAILS=$1 retry_download git -C "$VP" fetch -q --depth=1 origin ref \
			>"$WORK/out" 2>&1 || rc=$?
		fetch_rc=$rc
		fetch_calls=$(cat "$GIT_STATE/n")
		fetch_sleeps=$(cat "$WORK/sleeps" 2>/dev/null || printf none)
	}
	fetch_run 2
	[[ $fetch_rc == 0 && $fetch_calls == 3 && $fetch_sleeps == '10 20 ' ]] \
		|| fail "a void-packages fetch that failed twice then worked: rc=$fetch_rc calls=$fetch_calls"
	fetch_run 99
	[[ $fetch_rc == 128 && $fetch_calls == 3 ]] \
		|| fail "a void-packages fetch that never worked ended wrong: rc=$fetch_rc calls=$fetch_calls"
)

(
	src=$fixture/rt-git
	mkdir -p "$src" "$fixture/rtbin"
	git -C "$src" init -q
	printf '2.1.0\n' > "$src/VERSION"
	printf 'module github.com/ryoku-dev/ryotunes\n' > "$src/go.mod"
	: > "$src/go.sum"
	git -C "$src" add -A
	git -C "$src" -c user.name=test -c user.email=test@example.invalid commit -qm floor
	head=$(git -C "$src" rev-parse HEAD)
	real_git=$(command -v git)
	cat > "$fixture/rtbin/git" <<'STUB'
#!/usr/bin/env bash
case " $* " in
	*" fetch "*)
		n=$(($(cat "$RT_STATE" 2>/dev/null || echo 0) + 1))
		echo "$n" > "$RT_STATE"
		if ((n <= ${RT_FAILS:-0})); then
			printf 'error: RPC failed; curl 56 Recv failure: Connection reset by peer\n' >&2
			exit 128
		fi ;;
esac
exec "$RT_GIT" "$@"
STUB
	cat > "$fixture/rtbin/go" <<'STUB'
#!/usr/bin/env bash
printf '%s\n' "${2:-}" >> "$GO_LOG"
if [[ ${2:-} == vendor ]] && (( $(grep -c '^vendor$' "$GO_LOG") <= ${GO_FAILS:-0} )); then
	printf 'go: module lookup: read tcp: connection reset by peer\n' >&2
	exit 1
fi
if [[ ${2:-} == vendor ]]; then
	mkdir -p vendor
	printf '# example.invalid/dep v1.0.0\n' > vendor/modules.txt
fi
STUB
	cat > "$fixture/rtbin/sleep" <<'STUB'
#!/bin/sh
printf '%s ' "$1" >> "$SLEEPS"
STUB
	chmod +x "$fixture/rtbin"/*
	rt_build() { # name version commit fetch-fails vendor-fails
		local rc=0
		rm -rf "$fixture/rt-$1" "$fixture/rt-$1-git" "$fixture/rt-$1-go" "$fixture/rt-$1-sleeps"
		PATH="$fixture/rtbin:$PATH" RT_STATE="$fixture/rt-$1-git" RT_GIT="$real_git" \
			GO_LOG="$fixture/rt-$1-go" SLEEPS="$fixture/rt-$1-sleeps" \
			RT_FAILS=$4 GO_FAILS=$5 \
			GIT_CONFIG_COUNT=2 GIT_CONFIG_KEY_0="url.file://$src.insteadOf" \
			GIT_CONFIG_VALUE_0=https://github.com/Ryoku-dev/ryotunes.git \
			GIT_CONFIG_KEY_1=uploadpack.allowAnySHA1InWant GIT_CONFIG_VALUE_1=true \
			bash "$ROOT/release/repo/ryotunes-source.sh" "$2" "$3" "$fixture/rt-$1" \
			>"$fixture/rt-$1-out" 2>&1 || rc=$?
		rt_rc=$rc
	}
	rt_build ok 2.1.3 "$head" 2 0
	[[ $rt_rc == 0 ]] || fail "a dropped Ryotunes fetch failed the build: $(<"$fixture/rt-ok-out")"
	[[ $(cat "$fixture/rt-ok-git") == 3 ]] || fail "the Ryotunes fetch was not asked three times"
	[[ $(cat "$fixture/rt-ok-sleeps") == '10 20 ' ]] || fail "wrong pauses after dropped fetches"
	rt_build vendor 2.1.3 "$head" 0 2
	[[ $rt_rc == 0 ]] || fail "a dropped vendor step failed the build: $(<"$fixture/rt-vendor-out")"
	[[ $(grep -c '^vendor$' "$fixture/rt-vendor-go") == 3 ]] || fail "go mod vendor was not asked three times"
	[[ $(grep -c '^verify$' "$fixture/rt-vendor-go") == 1 ]] || fail "go mod verify was asked again"
	rt_build wrong 2.1.3 "$(printf 'd%.0s' {1..40})" 0 0
	if [[ $rt_rc == 0 ]]; then fail "a release commit the remote does not have built anyway"; fi
	grep -qF 'not our ref' "$fixture/rt-wrong-out" || fail "the missing commit error was swallowed"
	rt_build dead 2.1.3 "$head" 99 0
	if [[ $rt_rc == 0 ]]; then fail "an unreachable Ryotunes source built anyway"; fi
	[[ $(cat "$fixture/rt-dead-git") == 3 ]] || fail "a dropped fetch gave up too early"
)

(
	# Stable refuses a Ryotunes 1 release before any source or container work.
	mkdir -p "$fixture/bin"
	cat > "$fixture/bin/curl" <<'STUB'
#!/usr/bin/env bash
case "${!#}" in
	*/releases\?per_page=100\&page=1)
		echo '[{"draft":false,"prerelease":false,"tag_name":"v1.2.8","target_commitish":"main","assets":[{"name":"ryotunes-1.2.8-1-x86_64.pkg.tar.zst"}]}]' ;;
	*/commits/v1.2.8) printf '{"sha":"%s"}\n' "$(printf 'c%.0s' {1..40})" ;;
	*/compare/*...main\?per_page=1)
		sha=$(printf 'c%.0s' {1..40})
		printf '{"status":"ahead","base_commit":{"sha":"%s"},"merge_base_commit":{"sha":"%s"}}\n' "$sha" "$sha" ;;
	*) exit 22 ;;
esac
STUB
	chmod +x "$fixture/bin/curl"
	if PATH="$fixture/bin:$PATH" RYOKU_GITHUB_API=https://api.invalid RYOKU_CHANNEL=stable \
		RYOKU_PKGVER=1.0 RYOKU_XBPS_REVERTS='' RYOKU_CONTAINER_ENGINE=ryoku-no-engine \
		RYOKU_XBPS_OUT="$fixture/xbps-out" RYOKU_XBPS_WORK="$fixture/xbps-work" \
		bash "$PACKAGES/repo/container-runner.sh" >/dev/null 2>"$fixture/err"; then
		fail "stable Void built Ryotunes 1 with the Go template"
	fi
	grep -q 'v1.2.8 is not a verified Ryotunes 2 release' "$fixture/err" \
		|| fail "Void Ryotunes 1 refusal is unclear: $(<"$fixture/err")"
)

printf 'arch\tvoid\tlanes\tnotes\nbroken\tonly-three\tdesktop\n' > "$fixture/bad.tsv"
if "$RESOLVE" --table "$fixture/bad.tsv" >"$fixture/out" 2>"$fixture/err"; then
	fail "resolve accepted a malformed table"
fi
grep -q 'line 2' "$fixture/err" || fail "malformed-table error did not name the bad line"

# The live repository pass. It runs in a Void container, and offline with a fake
# xbps-query below. Index fetches retry because the Void mirrors and the
# UniversalRepository redirect drop a request now and then.
repo_check='
	work=${REPO_WORK:-/tmp}
	fetch_index() {
		n=1
		until xbps-query -i -M --repository "$2" -Rs "" > "$work/repo-$1.raw"; do
			if [ "$n" -ge "${FETCH_ATTEMPTS:-4}" ]; then
				printf "void-packages: failed to fetch %s repository index\n" "$1" >&2
				return 1
			fi
			printf "void-packages: %s repository index fetch failed, retrying\n" "$1" >&2
			sleep $((n * ${FETCH_DELAY:-10}))
			n=$((n + 1))
		done
	}
	base=${BASE_REPOSITORY%/}
	for spec in \
		"main $base" \
		"multilib $base/multilib" \
		"nonfree $base/nonfree" \
		"multilib-nonfree $base/multilib/nonfree" \
		"universal ${UNIVERSAL_REPOSITORY%/}"; do
		set -- $spec
		fetch_index "$1" "$2" || exit 1
		awk "NF >= 2 { name = \$2; sub(/-[^-]*_[0-9]+$/, \"\", name); if (name != \"\") print name }" \
			"$work/repo-$1.raw" | LC_ALL=C sort -u > "$work/repo-$1"
		if [ ! -s "$work/repo-$1" ]; then
			printf "void-packages: %s repository index is empty\n" "$1" >&2
			exit 1
		fi
	done

	: > "$work/ryoku-repository-errors"
	for enabler in void-repo-multilib void-repo-nonfree void-repo-multilib-nonfree; do
		if ! grep -qxF "$enabler" "$work/repo-main"; then
			printf "void-packages: repository enabler is not in main: %s\n" "$enabler" >&2
			printf "%s\n" "$enabler" >> "$work/ryoku-repository-errors"
		fi
	done

	tab=$(printf "\t")
	printf "%s\n" "$REPO_ROWS" | while IFS="$tab" read -r declared pkg; do
		[ -n "$pkg" ] || continue
		actual=
		for repository in main multilib nonfree multilib-nonfree universal; do
			if grep -qxF "$pkg" "$work/repo-$repository"; then
				actual=$repository
				break
			fi
		done
		if [ -z "$actual" ]; then
			printf "void-packages: not in Void repositories: %s\n" "$pkg" >&2
			printf "%s\n" "$pkg" >> "$work/ryoku-repository-errors"
			continue
		fi
		if [ "$actual" != "$declared" ]; then
			printf "void-packages: %s declares %s, found in %s\n" "$pkg" "$declared" "$actual" >&2
			printf "%s\n" "$pkg" >> "$work/ryoku-repository-errors"
			continue
		fi
		case $actual in
			main) enabler= ;;
			multilib) enabler=void-repo-multilib ;;
			nonfree) enabler=void-repo-nonfree ;;
			multilib-nonfree) enabler=void-repo-multilib-nonfree ;;
			universal) enabler= ;;
		esac
		if [ -n "$enabler" ] && ! printf "%s\n" "$RESOLVED" | grep -qxF "$enabler"; then
			printf "void-packages: %s needs missing resolver output %s\n" "$pkg" "$enabler" >&2
			printf "%s\n" "$pkg" >> "$work/ryoku-repository-errors"
		fi
	done
	[ ! -s "$work/ryoku-repository-errors" ]
'

(
	# A flaky index fetch is retried; a missing package name still fails on the first pass.
	mkdir -p "$fixture/xbps/bin"
	cat > "$fixture/xbps/bin/xbps-query" <<'STUB'
#!/usr/bin/env bash
count=$FAKE_XBPS/calls-${4//[^a-z]/_}
calls=$(($(cat "$count" 2>/dev/null || echo 0) + 1))
echo "$calls" > "$count"
if ((calls <= FAKE_FAILS)); then
	echo "ERROR: failed to open repository: $4: Input/output error" >&2
	exit 1
fi
printf '[-] %s-1.0_1 fake\n' void-repo-multilib void-repo-nonfree void-repo-multilib-nonfree present
STUB
	chmod +x "$fixture/xbps/bin/xbps-query"
	fake_check() { # failures rows
		rm -rf "$fixture/xbps/state" && mkdir -p "$fixture/xbps/state"
		PATH="$fixture/xbps/bin:$PATH" FAKE_XBPS="$fixture/xbps/state" FAKE_FAILS=$1 REPO_ROWS=$2 \
			REPO_WORK="$fixture/xbps/state" FETCH_DELAY=0 RESOLVED='' \
			BASE_REPOSITORY=https://void.invalid/current UNIVERSAL_REPOSITORY=https://universal.invalid/void \
			sh -eu -c "$repo_check" 2>"$fixture/xbps/err"
	}
	calls() { cat "$fixture"/xbps/state/calls-* | sort -u | tr '\n' ' '; }
	fake_check 2 $'main\tpresent' || fail "a fetch that failed twice then worked failed the check: $(<"$fixture/xbps/err")"
	[[ $(calls) == '3 ' ]] || fail "index fetches were not retried: $(calls)"
	if fake_check 0 $'main\tpresent\nmain\tmissing'; then fail "accepted a package missing from every repository"; fi
	grep -q 'not in Void repositories: missing' "$fixture/xbps/err" || fail "missing package error is unclear: $(<"$fixture/xbps/err")"
	[[ $(calls) == '1 ' ]] || fail "a missing package refetched the indexes: $(calls)"
	if fake_check 99 $'main\tpresent'; then fail "accepted an index that never fetched"; fi
	grep -q 'failed to fetch main repository index' "$fixture/xbps/err" || fail "fetch failure is unclear: $(<"$fixture/xbps/err")"
	[[ $(calls) == '4 ' ]] || fail "fetch gave up after the wrong number of attempts: $(calls)"
)

if [[ $MODE == --repo ]]; then
	repo_rows=$(
		{
			awk -F '\t' '
				NR == 1 || /^#/ || $2 == "-" || $2 == "@repo" || $4 == "repo=ryoku" { next }
				{
					repository = "main"
					if ($4 ~ /^repo=/) repository = substr($4, 6)
					count = split($2, names, /[[:space:]]+/)
					for (i = 1; i <= count; i++) print repository "\t" names[i]
				}
			' "$TABLE"
			while IFS= read -r pkg; do printf 'main\t%s\n' "$pkg"; done < <(package_lines "$PACKAGES/sets/session.packages")
			while IFS= read -r pkg; do printf 'main\t%s\n' "$pkg"; done < <(package_lines "$PACKAGES/sets/build.packages")
		} | LC_ALL=C sort -u
	)
	resolved=$(check_resolve_output --session --build)
	docker run --rm \
		-e XBPS_ARCH=x86_64 \
		-e "BASE_REPOSITORY=${VOID_REPOSITORY:-https://repo-default.voidlinux.org/current}" \
		-e "UNIVERSAL_REPOSITORY=${VOID_UNIVERSAL_REPOSITORY:-https://universalrepo.pages.dev/void}" \
		-e "REPO_ROWS=$repo_rows" \
		-e "RESOLVED=$resolved" \
		"${VOID_IMAGE:-ghcr.io/void-linux/void-glibc}" sh -eu -c "$repo_check" || fail "Void repository declarations or resolver enablers are wrong"
fi

# Unstable-dev pushes run this test only when they change a path it reads.
for path in 'system/packages/**' 'release/packages/*/PKGBUILD' release/repo/ryotunes-source.sh \
	release/repo/resolve-ryotunes-release.sh installation/installerplan/components.tsv \
	ryoku/cli/internal/host/repo.go; do
	grep -qxF "      - '$path'" "$ROOT/.github/workflows/void-packages.yml" \
		|| fail "void-packages.yml does not run on changes to $path"
done

# RyoManager resizes and formats through UDisks; it must carry the file system tools.
ryomanager_depends=$(sed -n '/^depends="/,/"$/p' "$ROOT/void/packages/srcpkgs/ryomanager/template")
for tool in udisks2 e2fsprogs btrfs-progs ntfs-3g exfatprogs dosfstools xfsprogs f2fs-tools; do
	grep -qw -- "$tool" <<<"$ryomanager_depends" || fail "ryomanager does not depend on $tool"
done

# Void refuses programs under /usr/share, where Ryofiles keeps all of its helpers.
grep -qxF 'ignore_elf_dirs="/usr/share/ryofiles"' "$ROOT/void/packages/srcpkgs/ryofiles/template" \
	|| fail "ryofiles does not excuse its helpers under /usr/share"

echo "void-packages: package closure and translations are complete"
