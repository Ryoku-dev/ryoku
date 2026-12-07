#!/usr/bin/env sh
# Sign the Ryoku browser extension for automatic installs.
#
# Two independent outputs, each made only when its key is set:
#
#   Firefox family (Firefox, LibreWolf, Zen): release builds refuse unsigned
#   extensions, so AMO signs the build as an unlisted add-on. Mint a key at
#   https://addons.mozilla.org/developers/addon/api/key/ and export
#     WEB_EXT_API_KEY='user:12345:67'  WEB_EXT_API_SECRET='...'
#   -> ryoku-theme.xpi
#
#   Chromium family: a CRX3 signed with Ryoku's own key. The extension id is
#   derived from that key, and manifest.chromium.json pins the public half in
#   "key", so only the matching private key can sign. Point at it with
#     RYOKU_CRX_KEY=/path/to/ryoku-browser-crx.pem
#   -> ryoku-theme.crx
#
# Keys never leave the signing machine and are never committed. The
# ryoku-desktop package installs whatever this wrote to /usr/share/ryoku/browser/,
# and `ryoku-host oni-helper` installs from there when Oni Helper is turned on.
# Without a signed file that browser family falls back to the manual
# developer-mode path. Every version bump needs a fresh run.
set -eu

here=$(cd "$(dirname "$0")" && pwd)
cd "$here"

have_amo=0
if [ -n "${WEB_EXT_API_KEY:-}" ] && [ -n "${WEB_EXT_API_SECRET:-}" ]; then have_amo=1; fi
have_crx=0
if [ -n "${RYOKU_CRX_KEY:-}" ]; then have_crx=1; fi
if [ "$have_amo" = 0 ] && [ "$have_crx" = 0 ]; then
	echo "sign.sh: set WEB_EXT_API_KEY and WEB_EXT_API_SECRET (an AMO unlisted key) for the xpi," >&2
	echo "         and/or RYOKU_CRX_KEY (the Chromium signing key) for the crx." >&2
	exit 2
fi

sh build.sh

if [ "$have_crx" = 1 ]; then
	[ -r "$RYOKU_CRX_KEY" ] || { echo "sign.sh: cannot read $RYOKU_CRX_KEY" >&2; exit 2; }
	crx3() { (cd crx3 && GOFLAGS='' go run . "$@"); }
	key=$(cd "$here" && realpath "$RYOKU_CRX_KEY")
	want=$(sed -n 's/.*"key": *"\([^"]*\)".*/\1/p' manifest.chromium.json | base64 -d | sha256sum | cut -c1-32 | tr '0-9a-f' 'a-p')
	got=$(crx3 -key "$key" -id)
	if [ "$got" != "$want" ]; then
		echo "sign.sh: $RYOKU_CRX_KEY signs id $got, but manifest.chromium.json pins $want" >&2
		exit 1
	fi
	crx3 -key "$key" -dir "$here/dist/chromium" -out "$here/ryoku-theme.crx"
	[ "$(crx3 -verify "$here/ryoku-theme.crx")" = "$want" ] || { echo "sign.sh: crx did not verify" >&2; exit 1; }
	echo "sign.sh: wrote $here/ryoku-theme.crx (id $want)"
fi

if [ "$have_amo" = 1 ]; then
	webext="web-ext"
	command -v web-ext >/dev/null 2>&1 || webext="npx --yes web-ext"
	rm -rf web-ext-artifacts
	# shellcheck disable=SC2086  # $webext may be "npx --yes web-ext", two words on purpose.
	$webext sign \
		--channel=unlisted \
		--source-dir=dist/firefox \
		--artifacts-dir=web-ext-artifacts \
		--api-key="$WEB_EXT_API_KEY" \
		--api-secret="$WEB_EXT_API_SECRET"
	signed=$(find web-ext-artifacts -maxdepth 1 -name '*.xpi' 2>/dev/null | head -1)
	[ -n "$signed" ] || { echo "sign.sh: AMO returned no signed xpi" >&2; exit 1; }
	cp "$signed" ryoku-theme.xpi
	echo "sign.sh: wrote $here/ryoku-theme.xpi"
fi
