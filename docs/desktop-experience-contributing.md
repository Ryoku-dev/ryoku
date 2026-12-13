# Contributing to Gokko enhanced customization

Develop on the paired branches. The standalone checkpoint at Ryoku commit `2b006f97c` remains available for comparison.

| Project | Branch | Responsibility |
|---|---|---|
| Ryoku-dev/ryoku | feat/desktop-experience | Shell entry point, enhanced Dock, Launchpad, fullscreen music and layout data |
| Ryoku-dev/ryostore-app | feat/gokko-enhanced | Gokko 0.6.2, the settings switch, surface ownership, widget material and manifests |

These are local development checkpoints. Use matching checkouts. Work in a disposable session. Keep the installed desktop and personal data separate from fixtures.

## Verification

Run from the Ryoku checkout with the catalogue path set to the matching worktree. The commands require Bash, jq, Node, Go, Python and a compatible Ryostore. Use the repository hooks and the Go version specified by each module.

```bash
catalogue=../Ryoku-Gokko-Enhanced
helper=$(mktemp -d)/ryostore-content
(cd "$catalogue" && go build -o "$helper" ./cmd/ryostore-content)
python3 "$catalogue/tools/test-content.py" "$helper"
python3 "$catalogue/content/subshells/gokko/tests/test_components.py"
node --test tests/ui/desktop-experience.test.mjs
(cd ryoku/shell/ipc && go test -mod=vendor -run '^TestIndependentCityForecast$' .)
bash tests/ui/desktop-experience.sh ryoku/shell/quickshell/shell "$catalogue/content" "$helper"
data=$(nix build --no-link --no-write-lock-file --print-out-paths .#ryoku-desktop-data)
bash tests/ui/desktop-experience.sh "$data/share/ryoku/config/quickshell/shell" "$catalogue/content" "$helper"
```

The switch test uses temporary XDG directories and a separate bus address. With no arguments it checks the shipped entry point and rejects standalone selection. With all three arguments it also installs the full Gokko release, checks the preset, and restores the previous dock and saved layouts twice.

For interactive work use a spare Wayland session with a matching Ryoku shell and weather daemon. Install the full Gokko desktop from the paired development catalogue. Select Gokko in Ryoku and make sure the global Dock is enabled. Open Gokko General settings with `qs -c shell ipc call macshell-settings open`. Under Shell, test **Enhanced customization** off, on, then off again. Confirm one dock, unchanged Spotlight, the separate Launchpad button, saved placements after restarting and the original Gokko dock after disabling. Test an unavailable host and missing entry point before deployment.

For NixOS build the shell data and integrate the matching packages in a disposable generation. Local preview files can disappear on the next materialization. No startup script is needed for a paired release. The official NixOS generation and cross-distribution installations still need end-to-end validation.

## Source map

All paths below are relative to `ryoku/shell/quickshell/shell/modules/gokkoEnhanced/qml/`.

| Area | Entry points |
|---|---|
| Launchpad | Launcher.qml, Desktop.qml, LaunchGrid.qml, AppTile.qml |
| Widget picker and faces | LaunchPanel.qml, LaunchWidget.qml, DockTile.qml, WeatherFace.qml, DigitalClock.qml, LaunchMusic.qml |
| Dock | Shelf.qml, DockStudio.qml, Catalogue.js |
| Lifecycle and desktop widgets | Enhanced.qml, Host.qml, Scene.qml, DesktopWidgets.qml |
| Fullscreen music | Player.qml, VinylRecord.qml, Tonearm.qml, MusicTransport.qml, BeatsEdge.qml |
| Materials | GlassPanel.qml, then Gokko WidgetMaterial.qml, WidgetAppearance.qml and CardWidget.qml |
| Layout and saved state | Layouts.js, Catalogue.js, Preferences.qml |

Shared services live in `ryoku/shell/quickshell/shell/services/`. Independent city forecasts use `ryoku/shell/ipc/weather_city.go`. The Gokko manifest and shader live in the catalogue. Keep their checksums and part sizes consistent.

## Priorities for contributors

- **Glass:** preserve the Gokko/MacShell shader and its MIT attribution. Verify against actual Gokko widgets on the same wallpaper, at native output resolution. Check offsets, blur, borders, and scaling. Current capture does not include other live windows.
- **Widget quality:** audit every supported design at every offered shape, with long text, real data, missing data and preview data. Correct any overlap or clipping. Verify typography and control hit areas at fractional scale. The grouped catalogue now offers 99 Launchpad designs, not 99 fully validated designs. Launchpad cards use flat fills or translucency over its blurred wallpaper, not refractive Gokko glass. Preserve the actual Gokko widget material for the Dock glass mode.
- **Music:** compare the sleeve, record, tonearm, transport, particles and artwork modes with the official demonstrations. Improve the record material and Auto mode. Test with real MPRIS artwork, seeking, pause and silence. Glowing Beats should react to audio, not a timer.
- **Dock:** validate widget editing, layout persistence, per-output behaviour, hover, smart hiding, side dock limitations and switching away.
- **Delivery:** test the complete branch package on NixOS and other supported distributions, test rollback, and measure steady-state CPU, memory and GPU usage.

Reference: [LaunchMe](https://launchmeapp.com/), its public feature pages and [MacShell](https://github.com/0-ss/MacShell). Use native screenshots from your own lawful access where available. Do not commit proprietary application code, assets or personal screenshots. The current Mac reference installation does not grant Pro access, so fullscreen native behaviour has not been directly verified.

Include before/after screenshots or recordings, output resolution and scale, compositor, Qt version, renderer, reproduction steps and test results with visual changes. Report anything you could not reproduce. Use synthetic artwork and fixture data, not personal media or configuration.

The [development history](desktop-experience.md) records previous implementation checkpoints and outstanding gaps. Its machine-local paths refer to the original development environment and are not required for contributors.
