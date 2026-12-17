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
	stage_prebuilt && exit 0
	mkdir -p "$RYOKU_BUILD_DIR"
	cd "$RYOKU_SRC/ryoku/cli"
	CGO_ENABLED=0 go build -trimpath -mod=vendor -o "$RYOKU_BUILD_DIR/ryoku" .
	CGO_ENABLED=0 go build -trimpath -mod=vendor -o "$RYOKU_BUILD_DIR/ryoku-host" ./cmd/ryoku-host
	;;
install)
	destdir=${2:?usage: payload.sh install DESTDIR systemd|runit}
	init=${3:?usage: payload.sh install DESTDIR systemd|runit}
	case "$init" in
	systemd|runit) ;;
	*) printf 'payload.sh: unsupported init system: %s\n' "$init" >&2; exit 2 ;;
	esac
	install -Dm755 "$RYOKU_BUILD_DIR/ryoku" "$destdir/usr/bin/ryoku"
	install -Dm755 "$RYOKU_BUILD_DIR/ryoku-host" "$destdir/usr/bin/ryoku-host"
	if [ "$init" = systemd ]; then
		for unit in ryoku-boot-guard.service ryoku-boot-seal.path \
			ryoku-boot-seal.service ryoku-boot-seal-shutdown.service; do
			install -Dm644 "$RYOKU_SRC/ryoku/cli/systemd/$unit" \
				"$destdir/usr/lib/systemd/system/$unit"
		done
		install -Dm644 "$RYOKU_SRC/ryoku/cli/systemd/ryoku.tmpfiles.conf" \
			"$destdir/usr/lib/tmpfiles.d/ryoku.conf"
		# Easy Anti-Cheat kernel updates; pacman reads them, other managers never do.
		for hook in 05-ryoku-eac.hook 99-ryoku-eac.hook; do
			install -Dm644 "$RYOKU_SRC/ryoku/cli/hooks/$hook" \
				"$destdir/usr/share/libalpm/hooks/$hook"
		done
	else
		# ryoku-host translates Arch package names through this table on Void.
		install -Dm644 "$RYOKU_SRC/void/packages/translations.tsv" \
			"$destdir/usr/share/ryoku/packages/void.tsv"
		# XBPS loads /etc/xbps.d/*.conf before the shipped Void mirrors.
		# Read the optional repository last so it cannot replace base libraries.
		install -Dm644 "$RYOKU_SRC/void/packages/srcpkgs/ryoku/files/99-ryoku-universal.conf" \
			"$destdir/usr/share/xbps.d/99-ryoku-universal.conf"
	fi
	;;
*)
	printf 'usage: payload.sh build | install DESTDIR systemd|runit\n' >&2
	exit 2
	;;
esac
