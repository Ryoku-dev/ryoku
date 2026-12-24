# Ryoku

A hand-built Linux distribution built on Arch Linux: a Hyprland or niri desktop
(the Ryoku shell), a guided installer, and the system definition that produces
both. This repository is the single source of truth. It deploys one way, into a
live system; live machines are never the source.

New here? Read these in order, then keep them open while you work:

- `docs/ryoku.md` what Ryoku is, who it is for, and how the parts fit.
- `docs/structure.md` the repo map: where everything lives and the one job it has.
- `docs/compositors.md` the window-manager seam: the provider contract, what
  each compositor can do, and how to add another.
- `docs/adding-a-window-manager.md` the walkthrough for putting Ryoku on a
  compositor it has never met.
- `docs/conventions.md` how code and configuration are written here.
- `docs/ui-ux.md` the desktop's look and motion, and how to build or replicate it.
- `docs/lithic/` the Lithic design language itself: roles from the palette, cuts,
  type, components, motion, and the kits for building it in any stack. Start
  with `docs/lithic/styles.md`, the rule every Ryoku UI meets.
- `docs/material/`, `docs/adwaita/`, `docs/fluent/` the other three styles: sizes,
  roles, motion and recipes, one folder each.
- `docs/development.md` the workflow: deploy, test, the commit gates, and research.
- `docs/updates.md` how a change reaches a running machine, and the delivery contract.

## Cardinal rules

These are not negotiable. Most are enforced by the git hooks in `.githooks/`.

1. **Organization is the point.** Every file and every folder has exactly one
   purpose. Before adding anything, search the repo first; if it already exists,
   reuse it. Never keep two copies of the same thing. See `docs/structure.md`.

2. **A compositor's config is authored in that compositor's own language.**
   Hyprland is Lua modules under `ryoku/hyprland/`; niri is KDL under
   `ryoku/niri/`. One concern per file, and never a hand-written
   `hyprland.conf`. A standalone daemon or app that cannot read either keeps its
   own native config under its own directory (for example `hypridle.conf`,
   `matugen/config.toml`, `kitty.conf`); that is the only reason another config
   format exists. Nothing outside `ryoku/wm/` may name a compositor at all:
   ask capabilities, see `docs/compositors.md`.

3. **One concern per file.** A Lua module does one thing. A QML component is one
   component in one file. Split things out; do not pile unrelated logic together.

4. **The repo is the source of truth.** Deployment is one way: repo to
   `~/.config` (and a few system paths). Never hand-copy a live tweak back into
   the repo; change the repo and redeploy.

5. **Always pass the git hooks. Never bypass them** (`--no-verify` is forbidden).
   Commit subjects start with an area label
   `[global|installation|system|ryoku|apps|docs|test|tooling|release]`, stay 72
   characters or fewer, and end without a period. No em-dash, no
   authorship/attribution trailers, no filler. For anything a user would notice,
   add a plain-language `Note: New|Fixed|Removed: ...` trailer; the release bot
   harvests it into the GitHub release notes. See `CONTRIBUTING.md`.

6. **Do not bury code in comments.** Code and config should read on their own.
   Comment the *why* when it is not obvious, never the *what*. Delete dead code
   instead of commenting it out. A file that is mostly comments is a smell.

7. **The desktop ships as signed packages.** The Go programs and the QML plugin
   build from source into the `[ryoku]` pacman repo (`release/packages/`); the
   installer adds that repo and installs `ryoku-desktop`, and AUR packages
   install in the post-install step. The live ISO prebuilds only the installer;
   the installed target has no build toolchain assumptions. See
   `docs/development.md`.

8. **Every change must reach users.** A dev box runs the checkout; users run
   packages, and `ryoku update` delivers them through `materialize` (the config)
   and `doctor` (drift). A user-facing config must be shipped by a package or
   seeded by the installer; user edits live in the `user_edits` overlay
   (`~/.config/ryoku/user_edits`), never in shipped files, and survive updates. A
   removed or renamed `shell.json` key needs a doctor
   reconciler, and work reaches users only once `main` fast-forwards. See
   `docs/updates.md`; `ryoku-dev-verify-delivery` enforces it.

9. **Every Ryoku UI wears the reader's style and colours.** Anything Ryoku draws,
   in any stack, draws in the four styles (Lithic, Material, Adwaita, Fluent),
   in Ryoku's own colours (the default) or the wallpaper's, light or dark, as
   chosen once in Settings › Appearance › Style, and follows a change live. No
   app keeps its own style or colour picker, and no surface sets a corner
   radius or a colour value by hand, or names a style: it names a part, and the
   style files (`docs/<style>/style.json`) decide. See `docs/lithic/styles.md`.

10. **Verify against the source, not against the plan.** Before any claim about
    a machine, a repository, a package or a build is acted on, settle it against
    the thing itself: the distro's own package manager, the repository's own
    API, the artifact's own bytes. A plan's description of a build is not the
    build, and a package's presence in a repository is not its version. The
    cheap checks are one command each: `xbps-query -R --property=pkgver`,
    `dnf repoquery`, `pacman -Si`, a `curl` against the release API, or reading
    the template that decides the value. Run the cheap check before an hour of
    compiling, and again before reporting a result as proof.

## Top-level map

| Path | Purpose |
|---|---|
| `ryoku/` | The desktop: app configs, the window-manager seam and its per-compositor configs (Hyprland in Lua, niri in KDL), the shell UI, the lockscreen, brand assets. |
| `system/` | The machine definition: boot chain, hardware policy, package sets. |
| `installation/` | How a machine is built: the TUI, the backend installer, the ISO profile. |
| `release/` | Packaging: the desktop PKGBUILDs, the `[ryoku]` repo, the signing keyring. |
| `apps/` | Standalone first-party apps, one folder each, mirrored to their own repositories, which release them. Never materialized into `~/.config`, and not `ryoku/apps/`. |
| `docs/` | These guides. |
| `.githooks/` | The commit/push gates every change must pass. |

Drill into each in `docs/structure.md`.

<!-- prowl-agent -->
## Prowl project context

This repo has a Prowl index of its files, symbols, and how they connect. For any
semantic or structural question -- where code is, what it does, who calls it, or
what a change touches -- **run the read-only prowl CLI first**; do not grep or
read whole files just to locate things. Prowl reindexes what changed before each
query, so answers stay current and are cited to file:line, returned in one call
instead of a grep hit list you then open files to disambiguate.

| Question | First command |
|---|---|
| Map the repository | `prowl overview` |
| Locate a feature or concept | `prowl search "<question>"` |
| Locate a named symbol | `prowl find <name>` |
| Read one symbol's source | `prowl def <name-or-id>` |
| Inspect a file's structure | `prowl outline <path>` |
| Trace who uses a symbol | `prowl references <name-or-id>` |
| Size a change's blast radius | `prowl impact <path>` |
| Inspect uncommitted work | `prowl wip` / `prowl changed` |
| Read a located line range | `prowl peek <file:start-end>` |

Keep grep for exact literal or regex text and glob for filename patterns. CLI
output is token-lean TOON by default; add --format human|toon|json|markdown. If
your harness also wires Prowl as an MCP server, the same index is reachable
there; the CLI needs no server and is the first choice.
<!-- /prowl-agent -->

<!-- prowl-agent:map -->
## Prowl project map

Auto-generated from the Prowl index, refreshed on each `overview`/`init`. Prefer retrieving from Prowl (and reading the cited files) over grepping or relying on training memory; this is the current shape of the repo.

- size: 9831 files, 1129600 symbols, 55115 edges (resolved 22978, external deps 21516, unresolved 10621)
- languages: go:5464 qml:2008 bash:598 javascript:515 markdown:324 json:301 cpp:196 yaml:161
- subsystems: ryoku/shell(1934,qml) · ryoku/cli(398,go) · docs/lithic(309,go) · ryoku/shell(121,go) · ryoku/shell(59,cpp) · ryoku/hub(45,go) · release/team-badges(32,javascript) · docs/lithic(27,javascript)
- entrypoints: ryoku/cli/main.go · ryoku/cli/wm.go · docs/lithic/examples/gio/page_designs.go · docs/lithic/examples/gio/page_lists.go · docs/lithic/examples/gio/page_controls.go · docs/lithic/examples/gio/page_foundation.go · docs/lithic/examples/gio/page_settings.go · docs/lithic/examples/gio/motion.go · (+565 more)
- central files (most depended-on): docs/lithic/library/qml/Lithic/Lithic.qml · docs/lithic/library/qml/Lithic/LithicTokens.qml · release/team-badges/inspector/Quickshell.qml · ryoku/lockscreen/qylock/themes/clockwork/orbital/i18n/I18n.qml · docs/lithic/library/qml/Lithic/LithicStyles.qml
- read these guides first: README.md · AGENTS.md · CONTRIBUTING.md · docs/adwaita/design.md · docs/development.md · docs/fluent/design.md · docs/lithic/design.md · docs/material/design.md

Depth on demand: `prowl find|def|outline|references <name>`, `search <text>`, `context search "<question>"`, `sketch <ui>`.
<!-- /prowl-agent:map -->
