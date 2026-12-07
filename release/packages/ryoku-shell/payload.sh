#!/bin/sh
set -eu

: "${RYOKU_SRC:?RYOKU_SRC is required}"
: "${RYOKU_BUILD_DIR:?RYOKU_BUILD_DIR is required}"

stage_prebuilt() {
	[ -n "${RYOKU_PREBUILT_DIR:-}" ] || return 1
	mkdir -p "$RYOKU_BUILD_DIR"
	cp -a "$RYOKU_PREBUILT_DIR/." "$RYOKU_BUILD_DIR/"
}

# The Ryoni app is Gio, which needs cgo and the Wayland, X11, EGL and Vulkan
# headers; every other program here is built without cgo.
build_ryoni_app() {
	mkdir -p "$RYOKU_BUILD_DIR"
	(
		cd "$RYOKU_SRC/ryoku/oni/app"
		CGO_ENABLED=1 GOPROXY=off go build -trimpath -mod=vendor -o "$RYOKU_BUILD_DIR/ryoni-app" ./cmd/ryoni-app
	)
}

case "${1:-}" in
build)
	if stage_prebuilt; then
		if [ ! -x "$RYOKU_BUILD_DIR/onid-pointer" ] || [ ! -x "$RYOKU_BUILD_DIR/onid-keyboard" ]; then
			"$RYOKU_SRC/ryoku/oni/wayland/build.sh" "$RYOKU_BUILD_DIR"
		fi
		if [ ! -x "$RYOKU_BUILD_DIR/ryoni-app" ]; then
			build_ryoni_app
		fi
		exit 0
	fi
	mkdir -p "$RYOKU_BUILD_DIR"
	cd "$RYOKU_SRC/ryoku/shell/ipc"
	CGO_ENABLED=0 go build -trimpath -mod=vendor -o "$RYOKU_BUILD_DIR/ryoku-shell" .
	cd "$RYOKU_SRC/ryoku/oni"
	CGO_ENABLED=0 go build -trimpath -mod=vendor -o "$RYOKU_BUILD_DIR/onid" ./cmd/onid
	CGO_ENABLED=0 go build -trimpath -mod=vendor -o "$RYOKU_BUILD_DIR/ryoni" ./cmd/ryoni
	build_ryoni_app
	"$RYOKU_SRC/ryoku/oni/wayland/build.sh" "$RYOKU_BUILD_DIR"
	"$RYOKU_SRC/ryoku/shell/livewall/build.sh" "$RYOKU_BUILD_DIR/ryoku-livewall"
	cd "$RYOKU_SRC/ryoku/shell/ryoget"
	CGO_ENABLED=0 go build -trimpath -mod=vendor -tags nosqlite,purego_utp \
		-o "$RYOKU_BUILD_DIR/ryoget" .
	CGO_ENABLED=0 go build -trimpath -mod=vendor \
		-o "$RYOKU_BUILD_DIR/ryoseek" ./cmd/ryoseek
	;;
install)
	destdir=${2:?usage: payload.sh install DESTDIR systemd|runit}
	init=${3:?usage: payload.sh install DESTDIR systemd|runit}
	case "$init" in
	systemd|runit) ;;
	*) printf 'payload.sh: unsupported init system: %s\n' "$init" >&2; exit 2 ;;
	esac
	install -Dm755 "$RYOKU_BUILD_DIR/ryoku-shell" "$destdir/usr/bin/ryoku-shell"
	# ryoni and ryoni-app trust only the onid in their own directory, and onid
	# starts ryoni-app from its own, so all of them land in /usr/bin together.
	for program in onid ryoni ryoni-app onid-pointer onid-keyboard; do
		install -Dm755 "$RYOKU_BUILD_DIR/$program" "$destdir/usr/bin/$program"
	done
	install -Dm644 "$RYOKU_SRC/ryoku/oni/app/packaging/dev.ryoku.oni.desktop" \
		"$destdir/usr/share/applications/dev.ryoku.oni.desktop"
	install -Dm644 "$RYOKU_SRC/ryoku/oni/app/packaging/dev.ryoku.oni.svg" \
		"$destdir/usr/share/icons/hicolor/scalable/apps/dev.ryoku.oni.svg"
	# Gio, go-text, golang.org/x, godbus and the Material symbols ask for their
	# licence and notice texts to travel with the binary; so do the Geologica and
	# Martian Mono faces the Lithic library embeds.
	(cd "$RYOKU_SRC/ryoku/oni/app/vendor" && find . -type f \( -name LICENSE -o -name NOTICE -o -name PATENTS \)) |
		while IFS= read -r notice; do
			install -Dm644 "$RYOKU_SRC/ryoku/oni/app/vendor/$notice" "$destdir/usr/share/licenses/ryoku-shell/ryoni-app/${notice#./}"
		done
	install -Dm644 "$RYOKU_SRC/docs/lithic/library/go/fonts/Geologica-OFL.txt" \
		"$destdir/usr/share/licenses/ryoku-shell/LICENSE.geologica"
	install -Dm644 "$RYOKU_SRC/docs/lithic/library/go/fonts/MartianMono-OFL.txt" \
		"$destdir/usr/share/licenses/ryoku-shell/LICENSE.martian-mono"
	# the memory, skill, writing-check, grammar and dictionary work the app carries
	install -Dm644 "$RYOKU_SRC/ryoku/oni/app/packaging/THIRD-PARTY-NOTICES" \
		"$destdir/usr/share/licenses/ryoku-shell/ryoni-app/THIRD-PARTY-NOTICES"
	install -Dm644 "$RYOKU_SRC/ryoku/oni/app/packaging/LICENSE.apache-2.0" \
		"$destdir/usr/share/licenses/ryoku-shell/ryoni-app/LICENSE.apache-2.0"
	# the Arch, Fedora and Void removal scripts call it, so no harness is left wired to a Gate that is gone
	install -Dm755 "$RYOKU_SRC/ryoku/oni/packaging/oni-retire-users" "$destdir/usr/lib/ryoku/oni-retire-users"
	install -Dm644 "$RYOKU_SRC/ryoku/oni/wayland/wlr-virtual-pointer-unstable-v1.xml" "$destdir/usr/share/licenses/ryoku-shell/LICENSE.virtual-pointer.xml"
	install -Dm644 "$RYOKU_SRC/ryoku/dictation/proto/virtual-keyboard-unstable-v1.xml" "$destdir/usr/share/licenses/ryoku-shell/LICENSE.virtual-keyboard.xml"
	# onid links bbolt and golang.org/x code; their licences ask for the text to travel with the binary
	(cd "$RYOKU_SRC/ryoku/oni/vendor" && find . -type f \( -name LICENSE -o -name PATENTS \)) |
		while IFS= read -r notice; do
			install -Dm644 "$RYOKU_SRC/ryoku/oni/vendor/$notice" "$destdir/usr/share/licenses/ryoku-shell/onid/${notice#./}"
		done
	install -Dm755 "$RYOKU_BUILD_DIR/ryoku-livewall" "$destdir/usr/bin/ryoku-livewall"
	install -Dm755 "$RYOKU_BUILD_DIR/ryoget" "$destdir/usr/bin/ryoget"
	install -Dm755 "$RYOKU_BUILD_DIR/ryoseek" "$destdir/usr/bin/ryoseek"
	install -Dm644 "$RYOKU_SRC/ryoku/shell/ryoget/packaging/ryoget.desktop" \
		"$destdir/usr/share/applications/ryoget.desktop"
	# ryoget adapts download code from Prism, whose MIT license has to ship with it
	install -Dm644 "$RYOKU_SRC/ryoku/shell/ryoget/LICENSE.prism" \
		"$destdir/usr/share/licenses/ryoku-shell/LICENSE.prism"
	if [ "$init" = systemd ]; then
		install -Dm644 "$RYOKU_SRC/ryoku/shell/ryoget/packaging/systemd/ryoget.service" \
			"$destdir/usr/lib/systemd/user/ryoget.service"
		install -Dm644 "$RYOKU_SRC/ryoku/shell/ryoget/packaging/systemd/ryoseek.service" \
			"$destdir/usr/lib/systemd/user/ryoseek.service"
	fi
	for script in "$RYOKU_SRC"/ryoku/shell/scripts/ryoku-*; do
		[ -f "$script" ] || continue
		install -Dm755 "$script" "$destdir/usr/bin/${script##*/}"
	done
	install -Dm755 "$RYOKU_SRC/ryoku/shell/scripts/ryostage" "$destdir/usr/bin/ryostage"
	for script in "$RYOKU_SRC"/ryoku/shell/scripts/*.sh; do
		[ -f "$script" ] || continue
		install -Dm755 "$script" "$destdir/usr/bin/${script##*/}"
	done
	install -d "$destdir/usr/share/ryoku/reload-cover"
	cp -a "$RYOKU_SRC/ryoku/shell/quickshell/reload-cover/." "$destdir/usr/share/ryoku/reload-cover/"
	;;
*)
	printf 'usage: payload.sh build | install DESTDIR systemd|runit\n' >&2
	exit 2
	;;
esac
