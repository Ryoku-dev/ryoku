# Card Studio for Arch

From `apps/card-studio` on x86-64 Linux, use Node 24, npm and Go. Staging
downloads the pinned Electron runtime if needed. Give it a new directory.

```sh
npm ci
npm run check
npm test
npm run build
export CARD_STUDIO_BUNDLE="$(mktemp -d)/ryoku-card-studio"
export CARD_STUDIO_VERSION="$(node -p 'require("./package.json").version')"
release/stage.sh "$CARD_STUDIO_BUNDLE"
(cd release && makepkg)
```

The package installs the bundle in `/opt/ryoku-card-studio` and links
`/usr/bin/ryoku-card-studio` to its launcher. The desktop still supplies
the menu entry, icon and Quickshell fallback. Open the app with
`ryoku-shell studio open` so the shell can focus an existing window.

Publishing to `[ryoku]` waits for the owner's go.
