# Contributing to Desktop experience

Desktop experience is an experimental, opt-in Ryoku subshell inspired by LaunchMe. Its goal is a close, independently implemented Linux experience, not a finished release.

## Getting started

The shared integration branch is `feat/desktop-experience` in Ryoku-dev/ryoku, based on Hyperion commit `7561099c2`. It is not based on the separate NixOS port.

```bash
git clone --branch feat/desktop-experience https://github.com/Ryoku-dev/ryoku.git
cd ryoku
git config core.hooksPath .githooks
git switch -c feat/desktop-experience-your-change
```

Fork first if you do not have repository write access. Open contributions against `feat/desktop-experience`, not main or hyperion. Follow [the repository contribution guide](../CONTRIBUTING.md) and keep changes scoped to one concern.

## Development and testing

Use a spare Ryoku session or VM. A full branch-compatible installation is recommended: this branch changes the shared weather daemon and packaging as well as the QML bundle. Copying the QML folder alone onto an older release is not a supported installation.

On a compatible development machine, follow [the shell development workflow](development.md). Build and launch from the checkout with `ryoku/shell/dev-run.sh`. This builds shared QML modules and the daemon and writes development modules to the user library. Do not run a second competing shell in your primary session. Use a disposable user or VM, and stop the development shell with `ryoku/shell/dev-stop.sh`.

With the branch's shell running, discover and select the experimental subshell:

```bash
ryoku-shell shells sync
ryoku-shell shells apply desktop-experience
```

Alternatively choose Desktop experience under Settings > Desktop > Subshells. Record the previous selection before switching. To leave the experimental subshell, apply the previous selection or `ryoku-shell shells apply orpheus`. Existing launcher and dock selections may need restoring independently. Do not delete the live preferences to troubleshoot.

For Nix users the upstream flake exposes application packages, not an OS installer. Build the matching package set from the branch with `nix build .#ryoku-desktop`. Integrate it through the NixOS port's development workflow in a disposable generation. A complete branch package build and cross-distribution installation have not yet been verified.

Run the focused checks from the repository root. Node.js, Bash, jq and a compatible ryostore executable on PATH are required:

```bash
node --test tests/ui/desktop-experience.test.mjs
bash tests/ui/desktop-experience.sh
(cd ryoku/shell/ipc && go test -mod=vendor -run '^TestIndependentCityForecast$' .)
```

The switch test uses disposable HOME, XDG directories and an isolated bus. It does not select a subshell in your live session. Run the matching repository gates before committing. For shader changes, regenerate the corresponding QSB with the matching Qt 6 Shader Tools version, for example:

```bash
cd ryoku/shell/quickshell/shell/subshells/desktop-experience/qml
qsb --qt6 -o liquidglass.frag.qsb liquidglass.frag
```

Commit the source and compiled shader together. Restart the development shell to test updated shader binaries.

## Source map

All paths below are relative to `ryoku/shell/quickshell/shell/subshells/desktop-experience/qml/`.

| Area | Entry points |
|---|---|
| Launchpad | Launcher.qml, Desktop.qml, LaunchGrid.qml, AppTile.qml |
| Widget picker and faces | LaunchPanel.qml, LaunchWidget.qml, DockTile.qml, WeatherFace.qml, DigitalClock.qml, LaunchMusic.qml |
| Dock | Shelf.qml, DockStudio.qml, Catalogue.js |
| Notch and desktop widgets | Scene.qml, ConsolePanel.qml, DesktopWidgets.qml |
| Fullscreen music | Player.qml, VinylRecord.qml, Tonearm.qml, MusicTransport.qml, BeatsEdge.qml |
| Materials | Lens.qml, GlassSurface.qml, GlassPanel.qml, liquidglass.frag, CornerBorder.qml |
| Layout and saved state | Layouts.js, Catalogue.js, Preferences.qml |

Shared services live in `ryoku/shell/quickshell/shell/services/`. Independent city forecasts use `ryoku/shell/ipc/weather_city.go`. The manifest, preview and licensing information live one level above qml.

## Priorities for contributors

- **Glass:** preserve the Gokko/MacShell shader and its MIT attribution. Verify against actual Gokko widgets on the same wallpaper, at native output resolution. Check offsets, blur, borders, and scaling. Current capture does not include other live windows.
- **Widget quality:** audit every supported design at every offered shape, with long text, real data, missing data and preview data. Correct any overlap or clipping. Verify typography and control hit areas at fractional scale. The grouped catalogue retains 96 designs, not 96 fully validated designs.
- **Music:** compare the sleeve, record, tonearm, transport, particles and artwork modes with the official demonstrations. Improve the record material and Auto mode. Test with real MPRIS artwork, seeking, pause and silence. Glowing Beats should react to audio, not a timer.
- **Dock and Notch:** validate widget editing, layout persistence, per-output behaviour, hover, smart hiding, side dock limitations and switching away.
- **Delivery:** test the complete branch package on NixOS and other supported distributions, test rollback, and measure steady-state CPU, memory and GPU usage.

Reference: [LaunchMe](https://launchmeapp.com/), its public feature pages and [MacShell](https://github.com/0-ss/MacShell). Use native screenshots from your own lawful access where available. Do not commit proprietary application code, assets or personal screenshots. The current Mac reference installation does not grant Pro access, so fullscreen native behaviour has not been directly verified.

Include before/after screenshots or recordings, output resolution and scale, compositor, Qt version, renderer, reproduction steps and test results with visual changes. Report anything you could not reproduce. Use synthetic artwork and fixture data, not personal media or configuration.

The [development history](desktop-experience.md) records previous implementation checkpoints and outstanding gaps. Its machine-local paths refer to the original development environment and are not required for contributors.
