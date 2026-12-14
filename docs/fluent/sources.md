# Sources

Everything here was read on 13 December 2026. Numbers come from source code where there is
source code, from the documentation otherwise. Nothing was taken from a blog, a screenshot or
a community copy. No font, icon or picture was downloaded into this repository, and no source
code was copied: the snippets in [working.md](working.md) are Ryoku's own.

## Read in full or in part

| Source | Version | Licence | What it settled |
|---|---|---|---|
| [microsoft/microsoft-ui-xaml](https://github.com/microsoft/microsoft-ui-xaml) | tag `winui3/release/2.7.2`, commit `1b5b1a0ccc05ce5c8b5931dc303666975b57f498`, 17 November 2026; the head of `winui3/release/2.0-stable` | MIT | nearly every size, colour, duration and curve |
| [MicrosoftDocs/windows-dev-docs](https://github.com/MicrosoftDocs/windows-dev-docs) | commit `a3812316d9d6678be4e526ffb4b1c4f3958d956d`, 14 October 2026; published at learn.microsoft.com/windows/apps | CC BY 4.0 | principles, corners, elevation levels, line heights, spacing, when to use a part |
| [CommunityToolkit/Windows](https://github.com/CommunityToolkit/Windows) | commit `432b639f10efa455c11fcc58a093fc643ff226c2`, 9 December 2026 | MIT | settings card, settings expander, segmented |
| [microsoft/fluentui](https://github.com/microsoft/fluentui) | commit `7f3f5ea258edc85bc2181dd27f47c24def198c8a`, 12 December 2026 | MIT | skeleton, tag, toast, drawer, colour swatch |

Not used for any number: [fluent2.microsoft.design](https://fluent2.microsoft.design). The
Windows docs point to it for background, but no page of it was read for these pages.

Ryoku's own facts come from this repository: `docs/lithic/`, `docs/fluent/style.json` and
`ryoku/hub/quickshell/schema/style.js`. The shared library was being changed while this was
written, so its functions are named here without line numbers.

## Where to look in WinUI

Paths in these pages are relative to `src/controls/dev/` unless they start with `src/`.

| For | File |
|---|---|
| colours, strokes, durations | `CommonStyles/Common_themeresources_any.xaml` |
| corners | `CommonStyles/CornerRadius_themeresources.xaml` |
| type | `CommonStyles/TextBlock_themeresources.xaml` |
| acrylic and its fallbacks | `Materials/Acrylic/AcrylicBrush_themeresources.xaml` |
| flyout and field sizes | `src/dxaml/xcp/dxaml/themes/generic.xaml` |
| shadow recipe | `src/dxaml/xcp/components/graphics/inc/DropShadowRecipe.h` |
| list row chrome | `src/dxaml/xcp/core/core/elements/ListViewBaseItemChrome.cpp` |
| menu and picker motion | `src/dxaml/xcp/dxaml/lib/LayoutTransition_partial.cpp` |
| page transitions | `src/dxaml/phone/lib/` |
| the selection pill | `NavigationView/NavigationView.cpp` |
| tooltip timing | `src/dxaml/xcp/dxaml/lib/ToolTipService_Partial.cpp` |

Many controls also have a `*_perf2026.xaml` file, a faster template. All of them were compared
with the standard file: every named number is the same.

## Where sources disagree

| Subject | One says | The other says | Ryoku follows |
|---|---|---|---|
| radius of bars | docs: 4 | code: slider 2, progress 1.5 | the code |
| direct connected animation | docs and a code comment: 150 ms | the value in the code: 200 ms | the value |
| second tooltip's wait | code comment: 1.5 times | the code: once, as the fraction is cut | the code |
| progress ring stroke | resource: 4 | the drawn animation: 3 at 32 | what is drawn |
| header height | docs: 52 | template: a 44 margin and the title | the template |
| card shadow | docs: a card has depth 8 | WinUI's cards draw none | no shadow |
| toast life | React: 3 s | Ryoku's shared placard: 5 s | Ryoku |
| corners, motion, shadow | React: its own scale | WinUI | WinUI |

## Not published

No source read here gives these. The pages say what Ryoku does instead.

- The time of the switch's knob travel, of fade in and fade out theme animations (tooltips),
  and of the check and chevron animations. The first two come from Windows itself.
- How WinUI's shadow blur maps to another renderer's blur.
- Danger buttons, and the look of a text field in error.
- A rail with labels under its icons.
- An empty state.
- A minimum width for buttons, and the gap between filters or swatches.
- The height of a two-line list row.

## Derived here

Marked "derived" in the pages: the height of a button, menu item and tab (padding plus a 19 px
line of 14 px text plus the border), the composited plane colours, contrast ratios and the
corner of the focus ring. Contrast uses the WCAG 2 formula on the role values the library
resolved for `LITHIC_DESIGN=fluent`, with Ryoku's colours and with the two sample palettes in
`docs/lithic/library/parity/testdata/`. Another wallpaper gives other ratios.

## Read again when

- a new WinUI release branch appears, for the colours, corners and the pill;
- the toolkit changes `SettingsCard`;
- Windows changes its type ramp or corner pages.

Compare the named resources first. If they match, the tables still hold.
