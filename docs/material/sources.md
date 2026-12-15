# Material sources

Where every number and rule in [design.md](design.md), [palette.md](palette.md) and
[layout.md](layout.md) comes from. [components.md](components.md), [motion.md](motion.md)
and [working.md](working.md) name their own sources beside their tables.

Everything was read on 2026-12-13. Nothing was copied: rules are paraphrased and values
are facts restated in our own tables. No font or artwork was taken.

## Order of trust

1. **Compose tokens**, for a number on a component. They are generated from Google's
   design system and are the newest public set.
2. **m3.material.io**, for a rule, and for a number when Compose is silent.
3. **material-color-utilities**, for a colour role's tone or contrast.
4. **material-web**, only where the others publish nothing: shadows and the focus ring.
   Its token set is v0.192 and predates Expressive.

Checked a second time the same day against androidx `main` and the rendered motion page: all
twelve springs, the six curves, the corner scale, the state opacities and 58 component numbers
in `style.json`. Four differ on purpose, and [components.md](components.md) says why: a list
row's padding is 12 with a mouse (touch 10), a sidebar's search bar is 48 tall (56 published),
a tooltip is 200 wide as Compose draws it (its token says 320), and a menu in the dark is two
tones lighter than published.

When a number changes, read the source again at its newest commit and change the table,
this page and `style.json` together.

## Code

All five are Apache-2.0 (the `LICENSE` file in each).

| Repository | Commit | Commit date | Settled |
|---|---|---|---|
| [androidx/androidx](https://github.com/androidx/androidx) | `32813ea6aac5d5ea510bf691283a10506767fb16` | 2026-12-13 | shape, type, elevation, state, spacing, component colours and sizes, rail, panes |
| [material-components/material-web](https://github.com/material-components/material-web) | `cb209f390b93fbcdcf00935d061255b6796ad1a7` | 2026-12-11 | shadow values, focus ring, the older state opacities |
| [material-components/material-components-android](https://github.com/material-components/material-components-android) | `67afef0e27938ac5bba2d51e4fb0a6420a971eb8` | 2026-12-07 | a second check on the shape scale and static colour roles |
| [material-foundation/material-color-utilities](https://github.com/material-foundation/material-color-utilities) | `e7dd2e6b54aa20d9a820aa11598a020e04ff9aa1` | 2026-12-10 | role tones, contrast curves, scheme palettes, the tones for Ryoku's colours |
| AOSP [Settings](https://android.googlesource.com/platform/packages/apps/Settings/) and [SettingsLib](https://android.googlesource.com/platform/frameworks/base/+/refs/heads/android17-qpr2-release/packages/SettingsLib/) | branch `android17-qpr2-release`, read 2026-12-15 | | the sidebar's rows and icon circles, the category colours, the 2025 surface tones in use |

[RookieEnough/Orion-Store](https://github.com/RookieEnough/Orion-Store) at `0960edc3e267c3da1d75381e6c2a1252631d7dc1`
(2026-12-09), read 2026-12-15, is a community app the owner named as the reference for
Expressive motion and colour. It is GPL-3.0: Ryoku took the measures in
[motion.md](motion.md#micro-interactions) and [palette.md](palette.md#category-colours), and no code.

The Compose Material 3 version in that checkout is 1.6.0-alpha03 (`libraryversions.toml`),
and its token files carry their own set version: 123 of them 41.1.19, nine others older.
An alpha can still change.

### Files

Compose paths are under
`compose/material3/material3/src/commonMain/kotlin/androidx/compose/material3/`.

| File | Settled |
|---|---|
| `tokens/ShapeTokens.kt` | the corner scale |
| `MaterialShapes.kt` | the 35 shapes |
| `tokens/TypeScaleTokens.kt`, `tokens/TypefaceTokens.kt` | both type sets, the typefaces |
| `tokens/ElevationTokens.kt`, `tokens/ScrimTokens.kt` | levels, scrim |
| `tokens/StateLayerTokens.kt`, `Ripple.kt` | state opacities, the inset focus ring |
| `tokens/MeasurementTokens.kt` | the spacing scale |
| `tokens/ColorLightTokens.kt`, `tokens/ColorDarkTokens.kt`, `ColorScheme.kt` | static roles; the newer light on-container tone |
| `tokens/*ButtonTokens.kt`, `tokens/ConnectedButtonGroupSmallTokens.kt`, `tokens/SwitchTokens.kt`, `tokens/*ChipTokens.kt`, `tokens/*TextFieldTokens.kt`, `tokens/ListTokens.kt`, `tokens/MenuTokens.kt`, `tokens/DialogTokens.kt`, `tokens/SnackbarTokens.kt`, `tokens/*TooltipTokens.kt`, `tokens/SliderTokens.kt`, `tokens/ProgressIndicatorTokens.kt`, `tokens/*TabTokens.kt`, `tokens/BadgeTokens.kt` | which role, corner, level and type style each part takes |
| `tokens/NavigationRail*Tokens.kt`, `tokens/NavigationBar*Tokens.kt`, `tokens/NavigationDrawerTokens.kt`, `tokens/AppBar*Tokens.kt`, `WideNavigationRail.kt` | navigation sizes |

| Other file | Settled |
|---|---|
| androidx, `PaneScaffoldDirective.kt` | pane count, spacer, preferred pane widths |
| androidx, `NavigationSuiteScaffold.kt` | which navigation each window takes |
| androidx, `WindowSizeClass.kt` | breakpoint values |
| material-web, `elevation/internal/_elevation.scss` | shadows |
| material-web, `tokens/_md-comp-focus-ring.scss` | focus ring |
| material-color-utilities, `typescript/dynamiccolor/color_spec_2021.ts` | role tones and contrast curves |
| material-color-utilities, `typescript/dynamiccolor/color_spec_2025.ts` | how the newer spec differs (surfaces only were read) |
| material-color-utilities, `typescript/dynamiccolor/dynamic_scheme.ts` | chroma per scheme; the 2021 default |
| material-color-utilities, `typescript/contrast/contrast.ts` | contrast between tones |

## Site

The pages are drawn by script, so each was rendered with headless Chromium and its text
read. The site gives no version and no open content licence in its footer, only Google's
terms: paraphrase it, do not copy its text or images. An address it does not know can
return a neighbouring page without an error, so check the title.

All under [m3.material.io](https://m3.material.io/):

| Pages | Settled |
|---|---|
| [styles/color/roles](https://m3.material.io/styles/color/roles), [system overview](https://m3.material.io/styles/color/system/overview), [how the system works](https://m3.material.io/styles/color/system/how-the-system-works) | the roles, pairing, body and navigation regions, fixed-role warning, contrast levels |
| [choosing a scheme](https://m3.material.io/styles/color/choosing-a-scheme), [baseline](https://m3.material.io/styles/color/static/baseline), [dynamic](https://m3.material.io/styles/color/dynamic), [adjust existing colors](https://m3.material.io/styles/color/advanced/adjust-existing-colors) | static against dynamic, colour fidelity |
| [shape overview](https://m3.material.io/styles/shape/overview-principles), [corner radius scale](https://m3.material.io/styles/shape/corner-radius-scale), [shape morph](https://m3.material.io/styles/shape/shape-morph) | scale, nested corners, cut family, when to morph |
| [elevation overview](https://m3.material.io/styles/elevation/overview), [applying](https://m3.material.io/styles/elevation/applying-elevation), [tokens](https://m3.material.io/styles/elevation/tokens) | levels at rest, tone before shadow |
| [state layers](https://m3.material.io/foundations/interaction/states/state-layers), [applying states](https://m3.material.io/foundations/interaction/states/applying-states), [inputs](https://m3.material.io/foundations/interaction/inputs), [selection](https://m3.material.io/foundations/interaction/selection) | opacities, colour of the film, focus, disabled |
| [type overview](https://m3.material.io/styles/typography/overview), [fonts](https://m3.material.io/styles/typography/fonts), [scale](https://m3.material.io/styles/typography/type-scale-tokens), [applying type](https://m3.material.io/styles/typography/applying-type) | emphasized use, changing the typeface, line height by language |
| [spacing](https://m3.material.io/styles/spacing), [applying](https://m3.material.io/styles/spacing/applying-spacing), [tokens](https://m3.material.io/styles/spacing/tokens), [density](https://m3.material.io/foundations/layout/grids-spacing/density) | the grid, density steps, targets |
| [applying icons](https://m3.material.io/styles/icons/applying-icons) | axes, styles, baseline shift, 40 target for a 20 icon |
| [breakpoints](https://m3.material.io/foundations/layout/breakpoints), [canonical examples](https://m3.material.io/foundations/layout/canonical-examples), [scaffold](https://m3.material.io/foundations/layout/scaffold) with its bars, rails and panes pages | breakpoints, margins, panes, canonical layouts, navigation |
| [desktop](https://m3.material.io/foundations/desktop) with its layout, components and interaction pages | pointer and desktop guidance |
| [usability](https://m3.material.io/foundations/usability/overview), [applying M3 Expressive](https://m3.material.io/foundations/usability/applying-m-3-expressive) | when Expressive helps and when it hurts |
| [navigation rail](https://m3.material.io/components/navigation-rail/guidelines), [navigation drawer](https://m3.material.io/components/navigation-drawer/overview), [button specs](https://m3.material.io/components/buttons/specs), [cards](https://m3.material.io/components/cards/guidelines), [lists](https://m3.material.io/components/lists/guidelines) | the drawer's retirement, button colours |
| [Building with M3 Expressive](https://m3.material.io/blog/building-with-m3-expressive), [tone-based surface color](https://m3.material.io/blog/tone-based-surface-color-m3) | the research figures, tint to container roles |

## Where the sources disagree

| Subject | One says | Another says | Ryoku follows |
|---|---|---|---|
| focus and pressed film | material-web: 0.12 | site, Compose: 0.10 | 0.10 |
| light `onXContainer` | Compose static scheme: tone 10 | MCU, site, Compose Expressive scheme: 30 | 30 |
| rail and sidebar | Compose: `surface` | site, color roles: `surfaceContainer` | `surfaceContainer` |
| outlined button | material-web: `primary` on `outline` | Compose, site: `onSurfaceVariant` on `outlineVariant` | the second |
| disabled container | older tokens: 0.12 | Expressive buttons: 0.10 | each part's own |
| panes at extra large | site, breakpoints: 3 | site, panes: 2 | 2, a third on request |
| typeface | Compose: Roboto Flex | site: Roboto | neither: Geologica |
| dark surfaces | MCU 2025 spec: 4, then 0 to 15 | MCU 2021, Compose, matugen: 6, then 4 to 22 | 2021 |

## Not published

| What | What Ryoku does |
|---|---|
| shadow values in the design tokens | uses material-web's CSS |
| tracking for a typeface other than Roboto | measures Geologica and lowers the values |
| emphasized size, line and tracking ("minor adjustments") | changes the weight only |
| a maximum width for one column of settings | 840 |
| a role for a brand colour used as text | adds `primaryInk` |
| a Material palette for a near-black brand | computes one, [palette.md](palette.md#7-ryokus-own-colours) |

## Ryoku's own checks

| Check | How |
|---|---|
| the tones for Ryoku's colours | the script in [palette.md](palette.md#the-script), run with bun from the page itself; its output matched every value in the three tables, and every pair passed |
| what Tonal Spot does to the accent | `matugen color hex "#ce5e32" -t scheme-tonal-spot --json hex --dry-run`, matugen 4.2.0 |
| the signature's tones | each value in `docs/lithic/tokens.json` read into HCT with the same library |
| Geologica's width | fontTools over the files in `docs/lithic/library/go/fonts/`, against a static Roboto already on the machine |
| icon fonts | `fc-list` and the package file list on Arch; the Void template and the Fedora script read, not run |
