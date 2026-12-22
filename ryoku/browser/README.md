# Ryoku browser extension

Live-recolors Firefox and Chromium-family browsers from the Ryoku desktop palette.

Plain JavaScript, no bundler, no npm: it ships and loads as-is.

## Palette

- Connects to the native-messaging host `ryoku_theme` (`ryoku-shell
  browser-host`) and receives `{ mode, colors }` on connect and on every
  palette change.
- Firefox: applies the palette to browser chrome live via `browser.theme.update`.
  Chromium has no runtime theme API, so its manifest ships a fixed frame.
- Every engine: persists the last palette to `storage.local`, exposes each M3
  role to web pages as a `:root` CSS variable (`--ryoku-primary`, ...), and can
  optionally recolor page content when the popup toggle is on.

## Native host

Host name `ryoku_theme`, standard framing (4-byte length + UTF-8 JSON). The
host is `ryoku-shell browser-host` (`ryoku/shell/ipc/browserhost*.go`). Its
manifests are written by `ryoku doctor` (reconcileBrowserTheme).

## Installing

This palette-only extension is retired: Oni Helper ships one Ryoku extension
that follows the palette and answers selections, and `ryoku doctor` no longer
adds this one to Zen. A Zen that already carries it is switched to Oni's signed
add-on by `ryoku browser install zen`. For other browsers, install it by hand:

- Chromium family: open the extension manager, enable developer mode, choose
  **Load unpacked**, and select `/usr/share/ryoku/browser/dist/chromium`.
- Firefox family: install the signed `ryoku-theme.xpi` when available. For a
  temporary development copy, open `about:debugging`, choose **Load Temporary
  Add-on**, and select `/usr/share/ryoku/browser/dist/firefox/manifest.json`.

## Building and signing

```sh
./build.sh   # dist/chromium and dist/firefox, each with a plain manifest.json
```

`sign.sh` makes the signed files the package installs; each needs its own key,
which never leaves the signing machine and is never committed:

```sh
export RYOKU_CRX_KEY=~/.local/share/ryoku-release-keys/ryoku-browser-crx.pem
export WEB_EXT_API_KEY='user:12345:67' WEB_EXT_API_SECRET='...'   # AMO unlisted key
sh sign.sh   # ryoku-theme.crx and/or ryoku-theme.xpi (git-ignored)
```

The Chromium id is derived from the CRX key; `manifest.chromium.json` pins its
public half in `key` (id `anelliohcjmclnbdmacmnnbjoogpifaa`), and `sign.sh`
refuses a key that would sign another id. `crx3/` is the standard-library
CRX3 packer and checker it uses (`go run ./crx3 -verify ryoku-theme.crx`).
Firefox release builds refuse unsigned add-ons, so the xpi must come from AMO.
Every version bump needs a fresh run.

## Files

- `src/background.js`: native-host bridge, theme apply (Firefox), persist and
  broadcast.
- `src/content.js`: `:root` CSS vars always, optional guarded page recolor.
- `src/popup.html` / `src/popup.js`: optional page recolor toggle.
- `manifest.chromium.json` (MV3) / `manifest.firefox.json` (MV2).
- `build.sh`, `sign.sh`, `crx3/`.
