# Ryoku browser extension

One extension, two features, for Firefox and the Chromium family:

- **Palette.** Live-recolors the browser from the Ryoku desktop palette.
- **Oni Helper.** Senses the selection in web pages for the desktop's Oni
  Helper, writes an accepted answer back into the field the person chose, and
  paints highlights. It draws no other UI: the shell draws the helper. It is
  dormant (no script in any page) unless Oni Helper is on in Ryoni.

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

## Oni Helper

The host reads `oni.on`, `oni.helper.on` and `oni.helper.disabledSites` from
`shell.json` and sends `{type:"settings", enabled, disabledSites}`. While
enabled, the background registers `src/helper-core.js` + `src/helper.js` for
every page except the off sites (and injects them into open tabs); while off,
nothing is registered and scripts already in pages detach. Private windows are
never included.

Content script to desktop (the background rebuilds each message, binds it to
the sender's tab and frame, drops off sites and rate-limits it):

| type | fields |
|---|---|
| `selection` | `tab, frame, text, rect{x,y,w,h}, point{x,y}\|null, dpr, zoom, mode: read\|write, editable, url, title` |
| `clear` | `tab` |
| `page` | `tab, req, text, title, url, lang, truncated` (reply to `collect`) |
| `done` | `tab, req, op, ok, reason` (`changed`, `nofield`, `secret`) |
| `site` | `origin, off` (popup's "turn off on this site") |
| `hello` | `ext, features` |

`rect` and `point` are CSS px in the top viewport (same-origin frames are
summed; for a cross-origin frame both stay in that frame, which the desktop's
pointer calibration absorbs). `point` is the pointer-up spot of a mouse
selection, null for a keyboard one. `url` is origin and path: queries and
fragments never leave the browser.

Desktop to content script: `insert{text}`, `replace{text, expect}`,
`undo{text, expect}`, `highlight{}` / `highlight{clear:true}`,
`collect{what:"page"}`, `dismiss{}`, each with `req` and `tab`.

Never touched: password, one-time-code and card fields (by type,
`autocomplete` token, `-webkit-text-security`, or a password form marked
`autocomplete=off`). Readable page text skips every form control and never
contains an input value. Highlights use the CSS Custom Highlight API (no page
DOM change) where the browser has it, and are kept per page in
`storage.local` as text-quote anchors.

The pure rules live in `src/helper-core.js` and are tested with
`node test/helper-core.test.mjs`.

## Native host

Host name `ryoku_theme`, standard framing (4-byte length + UTF-8 JSON). The
host is `ryoku-shell browser-host` (`ryoku/shell/ipc/browserhost*.go`); while
Oni Helper is on it is a bus client of the shell daemon (call
`oni.helper.browser`, event topic `oni_helper_browser`). Its manifests are
written by `ryoku doctor` (reconcileBrowserTheme) and by `ryoku-host
oni-helper install`.

## Installing

Turning Oni Helper on runs `ryoku-host oni-helper install` (the shell daemon
does it on the flip; `ryoku doctor` repairs):

- Chromium: `~/.config/chromium/External Extensions/<id>.json` naming the
  packaged `ryoku-theme.crx`. No root, no prompt.
- Google Chrome: `/usr/share/google-chrome/extensions/<id>.json` (root).
- Firefox, LibreWolf: an `ExtensionSettings` entry installing the packaged
  `ryoku-theme.xpi` as a normal, removable add-on, merged into the browser's
  `policies.json` (root). Zen gets the same entry from the theme policy.
- Brave, Vivaldi, Edge, or any build without the signed file: Ryoni shows the
  developer-mode path, `/usr/share/ryoku/browser/dist/chromium` for "Load
  unpacked" or `/usr/share/ryoku/browser/dist/firefox/manifest.json` for
  `about:debugging`.

Turning it off runs `ryoku-host oni-helper remove`, which takes back exactly
what was added (the record is `/var/lib/ryoku/oni-helper-browser.json`).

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

- `src/background.js`: native-host bridge, theme apply (Firefox), persist,
  broadcast, Oni Helper relay and script registration.
- `src/content.js`: `:root` CSS vars always, optional guarded page recolor.
- `src/helper-core.js`: Oni Helper's pure rules (shared by page script,
  background and tests).
- `src/helper.js`: Oni Helper's page script.
- `src/popup.html` / `src/popup.js`: recolor toggle, Oni Helper state and
  "turn off on this site".
- `manifest.chromium.json` (MV3) / `manifest.firefox.json` (MV2).
- `build.sh`, `sign.sh`, `crx3/`, `test/`.
