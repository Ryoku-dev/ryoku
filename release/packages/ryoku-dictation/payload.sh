#!/bin/bash
set -eu

: "${RYOKU_SRC:?RYOKU_SRC is required}"
: "${RYOKU_BUILD_DIR:?RYOKU_BUILD_DIR is required}"

build="$RYOKU_BUILD_DIR/build"

case "${1:-}" in
build)
	mkdir -p "$RYOKU_BUILD_DIR"
	# The source overrides point at fixed-output fetches for network-disabled
	# package builds; CMake fetches either pinned source when no override is set.
	engine_sources=()
	[ -n "${TRANSCRIBE_SRC:-}" ] && engine_sources+=(-DTRANSCRIBE_SRC="$TRANSCRIBE_SRC")
	[ -n "${TINYASR_SRC:-}" ] && engine_sources+=(-DTINYASR_SRC="$TINYASR_SRC")
	[ -n "${SHERPA_ONNX_SRC:-}" ] && engine_sources+=(-DSHERPA_ONNX_SRC="$SHERPA_ONNX_SRC")
	cmake -S "$RYOKU_SRC/ryoku/dictation" -B "$build" -G Ninja \
		-DCMAKE_BUILD_TYPE=Release \
		-DCMAKE_BUILD_WITH_INSTALL_RPATH=ON \
		-DRYOKU_DICTATION_TEST=ON \
		-DRYOKU_DICTATION_GPU=ON \
		"${engine_sources[@]}"
	cmake --build "$build" -j"$(nproc)"
	;;
install)
	destdir=${2:?usage: payload.sh install DESTDIR systemd|runit}
	init=${3:?usage: payload.sh install DESTDIR systemd|runit}
	case "$init" in
	systemd|runit) ;;
	*) printf 'payload.sh: unsupported init system: %s\n' "$init" >&2; exit 2 ;;
	esac

	# One directory holds the engine library and every ggml backend module,
	# because that is where the daemon looks for the optional GPU backend.
	# The rpath is written at link time, so a plain copy is the installed file.
	install -Dm755 -s "$build/ryoku-dictate" "$destdir/usr/bin/ryoku-dictate"
	libdir="$destdir/usr/lib/ryoku/dictation"
	install -d -m755 "$libdir"
	while IFS= read -r -d '' lib; do
		install -m755 -s "$lib" "$libdir/$(basename "$lib")"
	done < <(find "$build" \( -name 'libtranscribe.so*' -o -name 'libggml*.so*' \) \
		-not -type d -not -type l -print0 | sort -zu)
	while IFS= read -r -d '' link; do
		ln -sfn "$(basename "$(readlink -f "$link")")" "$libdir/$(basename "$link")"
	done < <(find "$build" -type l \( -name 'libtranscribe.so*' -o -name 'libggml*.so*' \) -print0)
	install -Dm644 "$RYOKU_SRC/ryoku/dictation/NOTICE.md" \
		"$destdir/usr/share/licenses/ryoku-dictation/NOTICE.md"
	install -Dm644 "$build/ryoku-dictation-licenses/LICENSE.sherpa-onnx" \
		"$destdir/usr/share/licenses/ryoku-dictation/LICENSE.sherpa-onnx"
	install -Dm644 "$RYOKU_SRC/ryoku/dictation/LICENSES/ONNXRUNTIME-MIT.txt" \
		"$destdir/usr/share/licenses/ryoku-dictation/LICENSE.ONNXRUNTIME-MIT"
	install -Dm644 "$RYOKU_SRC/ryoku/dictation/README.md" \
		"$destdir/usr/share/doc/ryoku-dictation/README.md"


	if [ "$init" = systemd ]; then
		install -Dm644 "$RYOKU_SRC/ryoku/dictation/systemd/user/ryoku-dictate.service" \
			"$destdir/usr/lib/systemd/user/ryoku-dictate.service"
	fi
	;;
*)
	printf 'usage: payload.sh build | install DESTDIR systemd|runit\n' >&2
	exit 2
	;;
esac
