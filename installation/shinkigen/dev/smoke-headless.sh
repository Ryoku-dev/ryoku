#!/usr/bin/env bash
# Start the real QML session and bridge in a private, offline Linux namespace.
# Given a live root, first check that its tty1 login starts the session.
#   smoke-headless.sh /path/to/mounted/live-root
#   smoke-headless.sh --checkout   # installed cage, qs and Ryoku.Blobs + Go
# The checkout mode also needs Bubblewrap's --tmp-overlay support.
set -euo pipefail

here=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)
payload=/usr/share/ryoku
bin=/usr/local/bin
# Namespaced root cannot traverse the runner's private home directory.
# Re-expose just the image and test double inside a private mount namespace.
if [[ $EUID == 0 && $# == 1 && $1 != --checkout ]]; then
	exec unshare --mount --propagation private -- bash "$0" --mounted "$1"
fi
backend=$here/mock-backend
work=$(mktemp -d /tmp/ryoku-smoke.XXXXXXXX)
trap 'rm -rf "$work"' EXIT

case ${1:-} in
	--checkout)
		repo=$(cd "$here/../../.." && pwd)
		blobs=$HOME/.local/lib/qt6/qml/Ryoku/Blobs
		[[ -d $blobs ]] || { echo "Missing Ryoku.Blobs at $blobs" >&2; exit 1; }
		cage=$(command -v cage) || { echo 'Install cage to test the checkout' >&2; exit 1; }
		(cd "$repo/installation/tui" && CGO_ENABLED=0 go build -trimpath -o "$work/ryoku-tui" .)
		# Keep installed Ryoku modules out of the import path. Use only the
		# module on the image and the Lithic sources from this checkout.
		image=(--overlay-src /usr --tmp-overlay /usr --symlink usr/bin /bin
			--symlink usr/lib /lib --symlink usr/lib /lib64
			--ro-bind /etc/fonts /etc/fonts --ro-bind /etc/passwd /etc/passwd
			--ro-bind /etc/group /etc/group --tmpfs /usr/lib/qt6/qml/Ryoku
			--ro-bind "$repo" "$payload" --tmpfs "$payload/ryoku/shell/plugin"
			--ro-bind "$blobs" "$payload/ryoku/shell/plugin/dist/Ryoku/Blobs"
			--tmpfs "$bin" --ro-bind "$cage" "$bin/cage"
			--ro-bind "$work/ryoku-tui" "$bin/ryoku-tui"
			--ro-bind "$here/../airootfs$bin/shinkigen-session" "$bin/shinkigen-session")
		;;
	*)
		mounted=false
		if [[ $EUID == 0 && $# == 2 && $1 == --mounted ]]; then
			mounted=true
			shift
		fi
		[[ $# == 1 && -x $1$bin/shinkigen-session && -x $1$bin/ryoku-tui ]] || {
			echo "usage: $0 --checkout | <mounted live root>" >&2
			exit 2
		}
		# tty1 must reach the session: root logs in there to bash, which sources
		# Shinkigen's .zlogin. Every offline and universal image runs this.
		no_tty1() { echo "tty1 on $1 does not start Shinkigen: $2" >&2; exit 1; }
		cmp -s "$here/../airootfs/root/.zlogin" "$1/root/.zlogin" || no_tty1 "$1" "/root/.zlogin differs"
		grep -qs -- '--autologin root' "$1"/etc/systemd/system/getty@tty1.service.d/autologin.conf \
			"$1"/etc/sv/agetty-tty1/conf || no_tty1 "$1" "no root autologin"
		grep -Eq '^root:.*:(/usr)?/bin/bash$' "$1/etc/passwd" || no_tty1 "$1" "root's shell is not bash"
		grep -Fqx '[[ -f /root/.zlogin ]] && source /root/.zlogin' "$1/root/.bash_profile" ||
			no_tty1 "$1" "/root/.bash_profile does not source .zlogin"
		if $mounted; then
			install -m755 "$backend" "$work/mock-backend"
			backend=$work/mock-backend
			mkdir "$work/image"
			trap 'umount -R "$work/image" && rm -rf "$work"' EXIT
			mount --rbind "$1" "$work/image"
			image=(--ro-bind "$work/image" /)
		else
			image=(--ro-bind "$1" /)
		fi
		;;
esac

# Runs only inside the private namespace. The fake display is visible to the
# session's probe. Cage always uses its headless backend, Qt uses llvmpipe.
probe() {
	local root=$SHINKIGEN_TEST_ROOT log=/var/log/shinkigen.log pid beat first='' lite=no
	mkdir -p "$root"/{proc,dev/dri,sys/class/drm/card0-HDMI-A-1}
	ln -s /usr /var /run /tmp "$root/"
	echo quiet >"$root/proc/cmdline"
	echo connected >"$root/sys/class/drm/card0-HDMI-A-1/status"
	touch "$root/dev/dri/card0"
	if [[ $1 == lite ]]; then
		lite=yes
	else
		touch "$root/dev/dri/renderD128"
	fi

	shinkigen-session </dev/null &
	pid=$!
	for ((i = 0; i < 120; i++)); do
		kill -0 "$pid" 2>/dev/null || break
		if beat=$(stat -c %y /run/shinkigen.alive 2>/dev/null); then
			[[ -n $first ]] || first=$beat
			if [[ $beat != "$first" ]] && grep -qF "lite: $lite" "$log" &&
				grep -qF 'set_app_id("ryoku-shinkigen")' "$log" &&
				grep -Eq 'wl_surface[@#][0-9]+\.attach\(wl_buffer' "$log" &&
				[[ $(grep -c '^shinkigen: starting the GUI' "$log") == 1 ]]; then
				echo "Shinkigen $1: window rendered and bridge heartbeat advanced"
				return 0
			fi
		fi
		sleep 0.5
	done
	echo "Shinkigen $1 failed to render or reach the bridge" >&2
	grep -Ei 'shinkigen:|warn|error|fatal|failed' "$log" | tail -40 >&2 || true
	return 1
}

for mode in full lite; do
	timeout -k 2 70 bwrap --unshare-all --uid 0 --gid 0 --clearenv --die-with-parent --new-session \
		"${image[@]}" --dev /dev --proc /proc --tmpfs /tmp --tmpfs /run --tmpfs /var/log --tmpfs /root \
		--ro-bind "$backend" "$bin/ryoku-install" \
		--setenv HOME /root --setenv PATH "$bin:/usr/bin:/bin" --setenv LANG C.UTF-8 \
		--setenv SHINKIGEN_TEST_ROOT /tmp/probe --setenv RYOKU_DRYRUN 1 --setenv RYOKU_DRYRUN_DEMO_DISK 1 \
		--setenv WLR_BACKENDS headless --setenv WLR_RENDERER pixman --setenv WAYLAND_DEBUG client \
		--setenv LIBGL_ALWAYS_SOFTWARE 1 --setenv LP_NUM_THREADS 2 --setenv QSG_RHI_BACKEND opengl \
		/usr/bin/bash -euc "$(declare -f probe); probe $mode"
done
