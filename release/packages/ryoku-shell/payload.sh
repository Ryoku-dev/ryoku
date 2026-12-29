#!/bin/sh
set -eu

: "${RYOKU_SRC:?RYOKU_SRC is required}"
: "${RYOKU_BUILD_DIR:?RYOKU_BUILD_DIR is required}"

stage_prebuilt() {
	[ -n "${RYOKU_PREBUILT_DIR:-}" ] || return 1
	mkdir -p "$RYOKU_BUILD_DIR"
	cp -a "$RYOKU_PREBUILT_DIR/." "$RYOKU_BUILD_DIR/"
}

case "${1:-}" in
build)
	if stage_prebuilt; then
		exit 0
	fi
	mkdir -p "$RYOKU_BUILD_DIR"
	cd "$RYOKU_SRC/ryoku/shell/ipc"
	CGO_ENABLED=0 go build -trimpath -mod=vendor -o "$RYOKU_BUILD_DIR/ryoku-shell" .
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
	install -Dm755 "$RYOKU_BUILD_DIR/ryoku-livewall" "$destdir/usr/bin/ryoku-livewall"
	install -Dm755 "$RYOKU_BUILD_DIR/ryoget" "$destdir/usr/bin/ryoget"
	install -Dm755 "$RYOKU_BUILD_DIR/ryoseek" "$destdir/usr/bin/ryoseek"
	install -Dm644 "$RYOKU_SRC/ryoku/shell/ryoget/packaging/ryoget.desktop" \
		"$destdir/usr/share/applications/ryoget.desktop"
	# ryoget adapts download code from Prism, whose MIT license has to ship with it
	install -Dm644 "$RYOKU_SRC/ryoku/shell/ryoget/LICENSE.prism" \
		"$destdir/usr/share/licenses/ryoku-shell/LICENSE.prism"
	install -Dm644 -t "$destdir/usr/share/licenses/ryoku-shell/" \
		"$RYOKU_SRC/LICENSE" "$RYOKU_SRC/NOTICE" "$RYOKU_SRC/CREDITS.md"
	if [ "$init" = systemd ]; then
		install -Dm644 "$RYOKU_SRC/ryoku/shell/ryoget/packaging/systemd/ryoget.service" \
			"$destdir/usr/lib/systemd/user/ryoget.service"
		install -Dm644 "$RYOKU_SRC/ryoku/shell/ryoget/packaging/systemd/ryoseek.service" \
			"$destdir/usr/lib/systemd/user/ryoseek.service"
		install -Dm644 "$RYOKU_SRC/ryoku/shell/systemd/user/ryoku-ai-usage.service" \
			"$destdir/usr/lib/systemd/user/ryoku-ai-usage.service"
	fi
	# The AI usage pill's collectors; the shell starts them only while it shows.
	for script in "$RYOKU_SRC"/ryoku/shell/usage/*; do
		install -Dm755 "$script" "$destdir/usr/bin/${script##*/}"
	done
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
