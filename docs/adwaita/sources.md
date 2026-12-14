# Sources

Where every number and rule in this folder comes from. All were read on 2026-12-13.
Nothing was copied: the stylesheet and C code are described in our own words, and no font,
icon or artwork was taken.

## Primary sources

| Source | Version | Licence | What it settled |
|---|---|---|---|
| [libadwaita](https://gitlab.gnome.org/GNOME/libadwaita) | tag 1.10.0, commit `c9ab118612eee92324143783c4641c98eaded3f0`, 2026-09-14 | LGPL-2.1-or-later | colours, sizes, radii, shadows, states, springs, durations |
| [GTK](https://gitlab.gnome.org/GNOME/gtk) | tag 4.24.2, commit `2938ffc815387baf7c7894dfe6e345fa35761eaf`, 2026-11-22 | LGPL-2.1-or-later | the switch's travel, tooltip and scrollbar timing, key repeat, the popover's arrow, the revealer, roles |
| [GNOME Human Interface Guidelines](https://developer.gnome.org/hig/) ([source](https://gitlab.gnome.org/Teams/Websites/developer.gnome.org-hig)) | commit `97028eac37922e787cad5796215f7e986451883a`, 2026-06-20 | none stated in the source; `COPYING.md` lists authors only | arrangement, wording, when to use which part, the keyboard |
| [libadwaita's documentation](https://gnome.pages.gitlab.gnome.org/libadwaita/doc/1-latest/) | `doc/*.md` at the same tag | as libadwaita | names of colours and style classes, adaptive layouts |

1.10.0 was the newest stable libadwaita and 4.24.2 the newest stable GTK by their tags.
GTK 4.25 is a development series and was not used.

Because the guidelines state no licence, treat their text as reserved: paraphrase it and
link to it.

## libadwaita, file by file

Under `src/stylesheet/`:

| File | Settled |
|---|---|
| `_common.scss` | radii, menu and popover margins, the easing, wash and backdrop timing |
| `_colors.scss`, `_palette.scss` | every named colour, opacities, high contrast |
| `_drawing.scss` | the focus ring, scroll edges, the shade beside a moving page |
| `widgets/_buttons.scss`, `_linked.scss` | button sizes, tiers, split and joined buttons |
| `widgets/_entries.scss`, `_spin-button.scss`, `_dropdowns.scss` | fields, steppers, pickers |
| `widgets/_switch.scss`, `_checks.scss`, `_scale.scss` | switch, check, radio, slider |
| `widgets/_toggle-group.scss`, `_view-switcher.scss`, `_tab-view.scss` | segments and tabs |
| `widgets/_lists.scss`, `_preferences.scss`, `_misc.scss` | rows, groups, cards, toasts, banners, empty pages, badges |
| `widgets/_sidebars.scss`, `_header-bar.scss`, `_toolbars.scss`, `_window.scss` | the frame and the backdrop |
| `widgets/_popovers.scss`, `_menus.scss`, `_tooltip.scss` | what opens over a page |
| `widgets/_dialogs.scss`, `_message-dialog.scss`, `_bottom-sheet.scss` | dialogs and sheets |
| `widgets/_progress-bar.scss`, `_level-bar.scss`, `_scrolling.scss` | progress, meters, scroll thumbs |
| `widgets/_labels.scss`, `_color-chooser.scss`, `_shortcuts-dialog.scss` | type, swatches, key caps |

Under `src/`:

| File | Settled |
|---|---|
| `adw-spring-animation.c`, `adw-spring-params.c` | the spring's equation, its end, the clamp |
| `adw-easing.c`, `adw-timed-animation.c` | the curves and the default one |
| `adw-floating-sheet.c`, `adw-dialog.c` | the dialog's spring, scale, margins and sheet threshold |
| `adw-bottom-sheet.c` | the sheet's spring and margins |
| `adw-alert-dialog.c` | its widths and stacking |
| `adw-navigation-view.c`, `adw-overlay-split-view.c`, `adw-navigation-split-view.c` | page and sidebar springs, sidebar widths |
| `adw-toast-overlay.c`, `adw-toast.c` | one toast at a time, its life and motion |
| `adw-clamp.c`, `adw-clamp-layout.c` | 600, 400 and the easing between |
| `adw-spinner-paintable.c` | the arc |
| `adw-entry-row.c`, `adw-switch-row.c`, `adw-banner.c`, `adw-tab-box.c`, `adw-tab-view.c` | row titles, the row's role, the banner, tab motion and keys |
| `adw-toggle-group.c`, `adw-view-stack.c`, `adw-style-manager.c` | that a toggle does not slide, view cross-fades, the pause on a mode change |

## GTK

Under `gtk/`: `gtkswitch.c` (100 ms, ease-out-cubic), `gtktooltip.c` (500 and 60 ms),
`gtkscrolledwindow.c` (2000 and 1000 ms), `gtkspinbutton.c` (500 and 50 ms),
`gtkrevealer.c` and `gtkstack.c` (250 and 200 ms), `gtkpopover.c` (a 24 by 12 arrow, and
no animation code), `gtkpopovermenu.c` (sliding submenus), `gtkrange.c` (fine adjustment).

## Guidelines

| Page in `source/` | Settled |
|---|---|
| `principles.rst` | the four principles |
| `guidelines/adaptive.rst`, `navigation.rst` | smallest sizes, one level of hierarchy |
| `guidelines/typography.rst`, `ui-icons.rst`, `ui-styling.rst` | the system font, no capitals or italics, icon sizes, high contrast |
| `guidelines/keyboard.rst`, `reference/keyboard.rst` | focus order and shortcuts |
| `guidelines/writing-style.rst` | capitalisation, which Ryoku does not follow |
| `patterns/containers/` | header bars, boxed lists, popovers, utility panes |
| `patterns/controls/` | buttons, fields, menus, sliders, switches |
| `patterns/feedback/` | toasts, banners, dialogs, spinners, progress, tooltips, empty pages |
| `patterns/nav/` | sidebars, view switchers, tabs, search, browsing |

## Measurements

Some sizes are the sum of several rules, so stock widgets were measured with
`compute_bounds()` in a PyGObject program under Xvfb, on the installed libadwaita 1.10.0
and GTK 4.24.2, at scale 1, with the reader's own theme kept out
([working.md](working.md#compare-with-the-real-thing)). This settled:

- 34 for buttons, fields, dropdowns and toggle groups; 44 for a pill; 42 over media
- 46 by 26 for the switch
- 4 for the slider's groove, also read from the rendered pixels
- 54 for a boxed row, 55 with its line, 44 and 45 for a button row
- 32 for a menu item, 36 for a dropdown option, 42 for a sidebar row
- 47 for the header bar, tab bar and bottom switcher; 46 for a toast with buttons and a
  banner
- 120 by 44 for each button of a 300 wide alert dialog
- the light wash: 10 percent renders as 8
- every spring time and value in [motion.md](motion.md), from `AdwSpringAnimation`
- the Tab order through a boxed list

Contrast ratios in [palette.md](palette.md) were computed with the WCAG 2 formula from
`signature` in [`tokens.json`](../lithic/tokens.json).

## Where sources disagree

| Question | One says | Another says | Ryoku follows |
|---|---|---|---|
| destructive button | HIG: "a strong color" | code: red text on a 15% wash | the code |
| focus in a settings row | HIG: the control, not the row | code: the row, for switch and combo rows | the code |
| `headerbar-darker-shade`, dark | docs: `rgb(0 0 6 / 90%)` | code: `rgb(0 0 12 / 90%)` | the code |
| `scrollbar-outline`, dark | docs: `rgb(0 0 6 / 50%)` | code: `rgb(0 0 12 / 95%)` | the code |
| slider groove | stylesheet: 10 | rendered: 4 | what is rendered |

## Not published

GNOME gives no value for these. The page named says what Ryoku does.

| What | Where |
|---|---|
| line heights of headings and titles | [design.md](design.md#type) |
| a filter chip | [components.md](components.md#filters) |
| a navigation rail | [components.md](components.md#rail) |
| a skeleton | [components.md](components.md#skeleton) |
| a floating action button | [components.md](components.md#new-button) |
| a small button | [components.md](components.md#button) |
| a menu's maximum width | [components.md](components.md#menu) |
| padding in a card with free content | [components.md](components.md#card) |
| a colour for work in progress | [palette.md](palette.md#roles) |

## Ryoku sources

Checked in this repository on the same day, while the shared library was being changed:
`docs/lithic/library/qml/Lithic/Lithic.qml` (roles, `planes()`, `paint()`, the Matugen
mapping), `docs/lithic/tokens.json` (values and size keys), `docs/lithic/style.json`
(style file keys), `docs/lithic/library/go/cmd/lithic-tokens/styles.go` (what a style file
may say), `docs/lithic/library/go/anim/` and the pages of `docs/lithic/`.
