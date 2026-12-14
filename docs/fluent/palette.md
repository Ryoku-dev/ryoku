# Palette

Fluent has very few colours and many strengths. Nearly everything neutral is white or black
at a small share, laid over the plane behind it. This page gives every one, then says which
Ryoku role draws it.

Source for all values: `CommonStyles/Common_themeresources_any.xaml` in microsoft-ui-xaml.
WinUI writes `#AARRGGBB`; here each is a colour and a share, rounded to three places.
Dark is WinUI's `Default` dictionary.

## The published colours

### Planes

| WinUI name | Dark | Light | Drawn on |
|---|---|---|---|
| `SolidBackgroundFillColorBase` | `#202020` | `#F3F3F3` | the window without Mica; a dialog |
| `SolidBackgroundFillColorSecondary` | `#1C1C1C` | `#EEEEEE` | |
| `SolidBackgroundFillColorTertiary` | `#282828` | `#F9F9F9` | a teaching tip, the selected tab |
| `SolidBackgroundFillColorQuarternary` | `#2C2C2C` | `#FFFFFF` | |
| `SolidBackgroundFillColorBaseAlt` | `#0A0A0A` | `#DADADA` | the window behind tabs |
| `LayerFillColorDefault` | `#3A3A3A` at 0.298 | white at 0.502 | the content layer |
| `LayerFillColorAlt` | white at 0.051 | white | the upper part of a dialog |
| `CardBackgroundFillColorDefault` | white at 0.051 | white at 0.702 | a card, an expander header |
| `CardBackgroundFillColorSecondary` | white at 0.031 | `#F6F6F6` at 0.502 | an expander's content |
| acrylic fallback | `#2C2C2C` | `#F9F9F9` | menus, flyouts, tooltips without blur |
| `SmokeFillColorDefault` | black at 0.302 | black at 0.302 | behind a dialog |

Laid over each other they give, worked out from the table:

| Plane | Dark | Light |
|---|---|---|
| base | `#202020` | `#F3F3F3` |
| content layer on the base | `#282828` | `#F9F9F9` |
| card on the content layer | `#333333` | `#FDFDFD` |

Each plane is lighter than the one below it, **in both modes**.

### Control fills

| WinUI name | State | Dark | Light |
|---|---|---|---|
| `ControlFillColorDefault` | rest | white 0.059 | white 0.702 |
| `ControlFillColorSecondary` | hover | white 0.082 | `#F9F9F9` 0.502 |
| `ControlFillColorTertiary` | pressed | white 0.031 | `#F9F9F9` 0.302 |
| `ControlFillColorDisabled` | disabled | white 0.043 | `#F9F9F9` 0.302 |
| `ControlFillColorInputActive` | a focused field | `#1E1E1E` 0.702 | white |
| `SubtleFillColorSecondary` | item hover or selected | white 0.059 | black 0.035 |
| `SubtleFillColorTertiary` | item pressed | white 0.039 | black 0.024 |
| `ControlAltFillColorSecondary` | switch, check box, radio off | black 0.098 | black 0.024 |
| `ControlAltFillColorTertiary` | the same, hover | white 0.043 | black 0.059 |
| `ControlAltFillColorQuarternary` | the same, pressed | white 0.071 | black 0.094 |
| `ControlStrongFillColorDefault` | slider rail, scroll thumb | white 0.545 | black 0.447 |
| `ControlStrongFillColorDisabled` | the same, disabled | white 0.247 | black 0.318 |
| `ControlSolidFillColorDefault` | slider thumb | `#454545` | white |

### Accent fills

Windows makes three lighter and three darker steps of the reader's accent.

| WinUI name | State | Dark | Light |
|---|---|---|---|
| `AccentFillColorDefault` | rest | accent light 2 | accent dark 1 |
| `AccentFillColorSecondary` | hover | the same at 0.9 | the same at 0.9 |
| `AccentFillColorTertiary` | pressed | the same at 0.8 | the same at 0.8 |
| `AccentFillColorDisabled` | disabled | white 0.157 | black 0.216 |
| `AccentTextFillColorPrimary` | link at rest | accent light 3 | accent dark 2 |
| `AccentTextFillColorSecondary` | link hover | accent light 3 | accent dark 3 |
| `AccentTextFillColorTertiary` | link pressed | accent light 2 | accent dark 1 |

### Text

| WinUI name | Dark | Light | Use |
|---|---|---|---|
| `TextFillColorPrimary` | white | black 0.894 | text and icons |
| `TextFillColorSecondary` | white 0.773 | black 0.620 | descriptions, placeholder, pressed labels |
| `TextFillColorTertiary` | white 0.529 | black 0.447 | pressed secondary icons only |
| `TextFillColorDisabled` | white 0.365 | black 0.361 | disabled |
| `TextOnAccentFillColorPrimary` | black | white | on the accent |
| `TextOnAccentFillColorSecondary` | black 0.502 | white 0.702 | on a pressed accent button |
| `TextOnAccentFillColorDisabled` | white 0.529 | white | on a disabled accent |

### Strokes

| WinUI name | Dark | Light | Use |
|---|---|---|---|
| `ControlStrokeColorDefault` | white 0.071 | black 0.059 | the ring of a control |
| `ControlStrokeColorSecondary` | white 0.094 | black 0.161 | the ring's heavy edge |
| `ControlStrokeColorOnAccentDefault` | white 0.078 | white 0.078 | the ring of an accent control |
| `ControlStrokeColorOnAccentSecondary` | black 0.137 | black 0.400 | its heavy edge |
| `ControlStrokeColorOnAccentTertiary` | black 0.216 | black 0.216 | the divider in a checked split button |
| `ControlStrongStrokeColorDefault` | white 0.545 | black 0.447 | switch, check box, radio; under a field |
| `ControlStrongStrokeColorDisabled` | white 0.157 | black 0.216 | the same, disabled or pressed |
| `CardStrokeColorDefault` | black 0.098 | black 0.059 | cards, expanders, info bars |
| `SurfaceStrokeColorFlyout` | black 0.200 | black 0.059 | menus, flyouts, tooltips |
| `SurfaceStrokeColorDefault` | `#757575` 0.400 | `#757575` 0.400 | dialogs, teaching tips |
| `DividerStrokeColorDefault` | white 0.082 | black 0.059 | separators |
| `FocusStrokeColorOuter` | white | black 0.894 | the outer focus ring |
| `FocusStrokeColorInner` | black 0.702 | white 0.702 | the inner focus ring |

In dark mode a card's and a menu's stroke is *black*: a dark seam, not a light line.

### Status

| Meaning | Dark | Light | Background, dark | Background, light |
|---|---|---|---|---|
| information | accent light 2 | accent | white 0.031 | `#F6F6F6` 0.502 |
| success | `#6CCB5F` | `#0F7B0F` | `#393D1B` | `#DFF6DD` |
| warning | `#FCE100` | `#9D5D00` | `#433519` | `#FFF4CE` |
| error | `#FF99A4` | `#C42B1C` | `#442726` | `#FDE7E9` |

## Which Ryoku role draws it

Ryoku does not use Windows' greys or blue. The reader's palette fills a fixed set of roles
([../lithic/palette.md](../lithic/palette.md)), and Fluent's *shares* are laid on those roles.
That keeps Fluent's structure and the reader's colours at once. Roles come from
`Lithic.rolesFor("fluent")`: Ryoku's own colours, or the wallpaper's Matugen roles
(`docs/lithic/library/qml/Lithic/Lithic.qml`, `_materialFrom()`).

### Planes

`style.json` writes a plane as `dark|light`. Ryoku's colours and the wallpaper's both arrive as
Material roles, so one pair does it for both:

| Fluent plane | Dark | Light |
|---|---|---|
| base: window, navigation (`side`) | `ground` | `stone3` |
| content layer (`pane`) | `stone3` | `stone1` |
| card (`card`, `rowPlane`) | `stone4` | `ground` |
| menu, flyout, dialog | `stone4` | `ground` |

**Light runs the other way.** Material's surface containers get darker as they rise in light
mode; Fluent's planes get lighter. Relative luminance, on Ryoku's colours and on the palettes
in `docs/lithic/library/parity/testdata/`:

| Role | Dark, both | Ryoku light | Wallpaper light |
|---|---|---|---|
| `ground` | 0.007 | 0.949 | 0.951 |
| `stone1` | 0.011 | 0.898 | 0.899 |
| `stone3` | 0.014 | 0.854 | 0.851 |
| `stone4` | 0.023 | 0.807 | 0.810 |

`ground`, `stone3`, `stone4` in order in light would give cards that look pressed into the
page. The test for any palette: base, content and card must each be at least as light as the
one before.

A 0.051 share of white over `#282828` is a small step, and so is `stone3` to `stone4`. The
outline carries the difference. Do not widen the step.

### Fills and strokes

"Lift" is white in light mode and the role `fg` in dark mode.

| Fluent colour | Ryoku, dark | Ryoku, light |
|---|---|---|
| control fill, rest / hover / pressed | `fg` at 0.06 / 0.08 / 0.03 | white at 0.70 / 0.50 / 0.30 |
| control fill, disabled | `fg` at 0.04 | white at 0.30 |
| focused field | `ground` at 0.70 | white |
| subtle fill, hover or selected / pressed | `fg` at 0.06 / 0.04 | `fg` at 0.035 / 0.024 |
| off fill of a switch or box, rest / hover / pressed | black 0.10 / `fg` 0.04 / `fg` 0.07 | `fg` at 0.024 / 0.06 / 0.09 |
| slider thumb | `field` mixed with `fg` at 0.12 | white |
| accent, rest / hover / pressed | `sel` at 1 / 0.9 / 0.8 | the same |
| accent, disabled | `fg` at 0.16 | `fg` at 0.22 |
| control stroke, ring / heavy | `fg` at 0.07 / 0.09 | `fg` at 0.06 / 0.16 |
| accent stroke, ring / heavy | `onSel` at 0.08 / black at 0.14 | `onSel` at 0.08 / black at 0.40 |
| strong stroke and strong fill | **`fg3`** | **`fg3`** |
| strong stroke, disabled | `fg` at 0.16 | `fg` at 0.22 |
| card stroke | `vein` at 0.7 | `vein` at 0.7 |
| flyout and dialog stroke | `vein` | `vein` |
| divider | `fg` at 0.08 | `fg` at 0.06 |
| focus, outer / inner | `fg` / `ground` at 0.70 | `fg` / `ground` at 0.70 |
| smoke | black at 0.30 | black at 0.30 |

Three choices differ from WinUI on purpose:

- **Card and flyout strokes use `vein`, not black.** In dark the planes are nearly black, so a
  black seam would hardly show.
- **The heavy edge on an accent control stays black** whatever the palette, because it stands
  for a shadow.
- **Strong strokes are the role `fg3`.** An off switch, an empty check box and a slider rail
  are drawn by that line alone, so it must reach 3:1. `edge` does too, and is what the library
  draws under a resting field:

| Palette | `edge` on the content layer | `fg3` on the content layer | WinUI's own |
|---|---|---|---|
| Ryoku dark | 5.15 | 6.20 | 5.46 |
| Ryoku light | 4.05 | 4.60 | 3.29 |
| wallpaper dark | 5.16 | 6.19 | 5.46 |
| wallpaper light | 4.06 | 4.61 | 3.29 |

### Text

| Fluent text | Ryoku role |
|---|---|
| primary | `fg` |
| secondary | `fg2` |
| tertiary | `fg3` |
| disabled | `fg` at 0.36 |
| accent text (links) | `goldInk`, which is `sel` on the wallpaper's colours |
| on accent | `onSel` |
| on a pressed accent | `onSel` at full strength |

WinUI's secondary text is 9.4:1 in dark and 6.1:1 in light; `fg2` is between 8.4:1 and
9.6:1 on the content layer in the four palettes measured. WinUI's tertiary text in light
mode is only 3.3:1, under the 4.5:1 Microsoft's own accessibility page asks for, so it is for
passing states and never for something to read. `fg3` is safe: 4.6:1 or better.

WinUI fades the label on a pressed accent button to 0.5 in dark and 0.7 in light. With
Ryoku's accent the fill already drops the label to 4.0:1 when pressed in dark mode, so Ryoku
does not fade it as well.

### Accent

| | Ryoku's colours | Wallpaper |
|---|---|---|
| accent fill | `sel`, the sun | `sel`, Matugen's primary |
| ink on it | `onSel`, black in both modes | `onSel`, on-primary |
| contrast at rest | 5.27:1 | 7.72:1 dark, 6.43:1 light |

There is one accent. `gold`, the role of the consequential action, is the same colour as `sel`
here. Matugen already chose its primary for each mode, so never
lighten or darken `sel` to copy Windows' "light 2" and "dark 1" steps.

On Ryoku's light colours the sun is 3.60:1 on the content layer, and 4.12:1 in dark. That is
enough for a mark, a fill or an icon, not for text: links take `goldInk` (5.34:1 and 6.05:1).

### Status

| Fluent status | Role | Background in an info bar |
|---|---|---|
| information | `sel` | the card plane |
| success | `jade` | `jade` at 0.12 over the card |
| warning | `amber` | `amber` at 0.12 over the card |
| error | `jasper` | `jasper` at 0.12 over the card |

`jade`, `lapis` and `amber` never change with the palette. The 0.12 is Ryoku's own number:
Windows publishes fixed backgrounds for its own greys only. Always add an icon and a word.

## Contrast

**Contrast, high** in Settings raises the inks and lines through the roles, so nothing here
changes. On top of it, in high contrast:

- raise the control stroke ring from 0.07 or 0.06 to the role `vein`;
- draw the pill, the check and the switch at full `sel`, never at 0.9 or 0.8;
- keep the focus rings.

On the web, honour `forced-colors: active`: Windows maps buttons to `ButtonText` on
`ButtonFace`, selection to `HighlightText` on `Highlight`, disabled text to `GrayText` and
links to `LinkText`, and draws every edge as a solid line (docs:
`design/accessibility/high-contrast-themes.md`).

## Rules

- Lay shares on roles. Never write a colour value, and never mix your own grey.
- Set the share for dark and for light. One number for both is wrong in one of them.
- A fill goes on the plane directly behind it. Two fills do not stack on one control.
- The accent covers a small area: a button, a switch, a mark. Never a whole card or row.
- Read text contrast against the composited colour, not the role.
