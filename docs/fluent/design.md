# Design

What Fluent on Windows 11 looks like and why, with the numbers every part shares. Source
paths are relative to `src/controls/dev/` in microsoft-ui-xaml unless they say otherwise;
[sources.md](sources.md) has the commits. "Docs" means Microsoft's Windows app design pages.

## Principles

The Windows 11 design principles (docs: `design/design-principles.md`), and what each one
asks of a Ryoku surface:

| Principle | In practice |
|---|---|
| Effortless | The default action is obvious; a setting applies when it changes |
| Calm | Neutral surfaces, one accent, nothing moving at rest |
| Personal | The reader's accent, light or dark, followed live |
| Familiar | The same control looks and behaves the same in every app |
| Complete and coherent | The same parts in QML, Gio and on the web |

## Words

| Word | Meaning |
|---|---|
| base layer | The window itself: title bar, navigation, command area |
| content layer | The page that sits on the base |
| card | A grouped surface on the content layer, with a 1 px outline |
| flyout | Any surface that opens over the page and closes on an outside click |
| accent | The reader's colour. In Ryoku, the role `sel` |
| fill | A translucent colour laid over whatever is behind it |
| elevation edge | The one side of a control's outline that is heavier |
| rest, hover, pressed, disabled | The four states of every control |
| pill | The short accent mark beside or under a selected item |
| backplate | The rounded area behind an item that shows hover and selection |
| epx | Effective pixel. One epx is one logical pixel in Ryoku |

## Shape

Sources: `CommonStyles/CornerRadius_themeresources.xaml`, docs
`design/signature-experiences/geometry.md`.

| Radius | Where |
|---|---|
| 8 | windows, flyouts, menus, combo box lists, dialogs, teaching tips, a floating command bar (`corner.toolbar`) |
| 4 | buttons, fields, check boxes, cards, expanders, info bars, list and navigation backplates, tooltips |
| 3 | the check box in a list row, an item inside a combo box list |
| 3 | the scroll bar |
| 2 | the slider rail |
| 1.5 | the progress bar, the pill beside a list or combo box item |
| full | switch track and knob, slider thumb, radio button, badge |
| 0 | any edge that touches another: split button halves, a list attached to its field, a snapped or maximised window |

The docs say bars have a radius of 4. The code draws 2 for the slider and 1.5 for the
progress bar, because the bars are only 4 and 3 high. Ryoku follows the code.

A tooltip is a floating surface and still has a radius of 4. It is the docs' one named
exception: 8 is too much on something that small.

An outline sits inside the shape. A shape drawn 1 px inside another takes a radius 1 smaller.

### Corners in Ryoku

The shared library turns a part's name into its corner (`Lithic.partCorner()`,
`docs/lithic/library/qml/Lithic/Lithic.qml`). Name the part; do not write a radius. A shape
that belongs to no part uses 4 inside the page and 8 when it floats.

## Outline

The outline does as much work as the fill. Four kinds:

| Kind | Width | Where |
|---|---|---|
| control stroke | 1 | buttons, combo boxes, the selected segment |
| strong stroke | 1 | switches, check boxes and radios that are off; the bottom line of a text field |
| card stroke | 1 | cards, expanders, info bars, the content layer's top and left edges |
| surface stroke | 1 | flyouts, menus, tooltips, dialogs |

### The elevation edge

A control's outline is a vertical gradient measured in pixels, not a share of the height. It
changes between 1 px and 3 px from one edge and is flat after that
(`CommonStyles/Common_themeresources_any.xaml`, `ControlElevationBorderBrush`).

| Outline | Heavy edge, dark | Heavy edge, light | Heavy colour | Rest of the ring |
|---|---|---|---|---|
| neutral control | top | bottom | control stroke secondary | control stroke default |
| accent control | bottom | bottom | on-accent stroke secondary | on-accent stroke default |
| text field | bottom | bottom | strong stroke default | control stroke default |

Colours are in [palette.md](palette.md#strokes). The gradient stops are 0.33 and 1.0 over
3 px for controls, 0.5 and 1.0 over 2 px for fields.

Light mode reads as a shadow under the control, dark mode as light on its top edge. It is
easy to copy the light drawing into dark mode and get a control that looks upside down.

Pressed controls lose the heavy edge: a neutral one gets the flat default stroke, an accent
one gets no stroke at all. That is how pressing reads as going down.

## Elevation

Docs: `design/signature-experiences/layering.md`. Every level also has a 1 px stroke.

| Surface | Depth | Shadow in practice |
|---|---|---|
| window | 128 | drawn by the compositor |
| dialog | 128 | yes |
| flyout, menu | 32 | yes |
| tooltip | 16 | yes |
| card | 8 | no; the docs give a depth, WinUI's card draws only the stroke |
| control at rest and hover | 2 | no; the elevation edge stands in |
| control pressed | 1 | no |
| layer | 1 | no |

The shadow WinUI draws for a depth `z`
(`src/dxaml/xcp/components/graphics/inc/DropShadowRecipe.h`). `E` is half of `z`, at most 64:

| Surface | z | E | Key shadow: y, blur | Key alpha, light / dark | Ambient: y, blur | Ambient alpha, light / dark |
|---|---|---|---|---|---|---|
| tooltip | 16 | 8 | 4, 8 | 0.14 / 0.26 | none | none |
| menu, flyout | 32 | 16 | 8, 16 | 0.14 / 0.26 | none | none |
| menu inside a menu | 40 | 20 | 10, 20 | 0.19 / 0.37 | 2, 6.7 | 0.15 / 0.37 |
| dialog | 128 | 64 | 32, 64 | 0.19 / 0.37 | 2, 21.3 | 0.15 / 0.37 |

The colour is always black. For 2 to 16 the light alpha is `min(E / 100 + 0.06, 0.14)`.
Below 2 there is no shadow. Each nested flyout adds 8 to `z`. `blur` is the blur radius as
CSS and Qt use the word; Microsoft does not publish how its blur maps to other renderers.

Windows draws the same shadow in both themes but more strongly in dark, where a shadow has
less to darken. The outline is what separates surfaces in dark mode.

## Materials

| Material | Windows uses it for | In Ryoku |
|---|---|---|
| Mica | the window's base, tinted by the wallpaper | the solid role for the base |
| Acrylic | flyouts, menus, tooltips, an open overlay pane | a solid role, one step above the page |
| Smoke | behind a dialog | the same: black at 0.30 in both modes |

Ryoku's planes are solid, so there is no blur and no translucency to imitate. This is a
state Windows has too. It swaps Mica for `SolidBackgroundFillColorBase` and acrylic for its
fallback colour when the reader turns transparency off, on battery saver and on slow hardware
(docs: `design/style/mica.md`, `design/style/acrylic.md`). Ryoku's Fluent is Windows 11 with
Transparency effects off. The wallpaper still reaches the base through the palette, which is
the same idea as Mica by another road.

Never fake acrylic with a half-transparent flyout. Text under it makes it unreadable.

## States

| State | Neutral control | Accent control | List or navigation item |
|---|---|---|---|
| rest | control fill default | accent | nothing |
| hover | control fill secondary | accent at 0.9 | subtle fill secondary |
| pressed | control fill tertiary, text secondary | accent at 0.8, ink at part strength | subtle fill tertiary |
| selected | as the part says | accent | subtle fill secondary, plus the pill |
| selected and hovered | | accent at 0.9 | subtle fill tertiary |
| disabled | disabled fill, disabled text | disabled accent fill | item at 0.3, or disabled text |
| keyboard focus | two rings | two rings | two rings |

Two things differ from most systems. In light mode a hovered button is *less* white than a
resting one, so it moves towards the page. And a selected item that is hovered gets fainter,
not stronger.

Fills fade over 83 ms. Outlines and text change at once
(`CommonStyles/Button_themeresources.xaml`).

Disabled is a set of colours, not one opacity. A disabled part keeps its layout and its label
stays readable enough to know what it is. Say why a setting is off in its description.

## Focus

| Property | Value | Source |
|---|---|---|
| outer ring | 2 px, focus stroke outer | `src/dxaml/xcp/components/DependencyObject/DependencyProperty.cpp` |
| inner ring | 1 px, focus stroke inner | the same |
| margin, buttons, links, segments | -3 | each control's `FocusVisualMargin` |
| margin, switch, check box, radio | -7 sideways, -3 up and down | the same |
| margin, slider | -7 sideways, 0 up and down | the same |
| margin, list row | 1, inside the row | `CommonStyles/ListViewItem_themeresources.xaml` |
| corner | the control's corner grown by the margin: 7 on a button | derived |

The outer ring is the ink (white in dark mode, near black in light) and the inner ring is the
opposite tone. With a margin of -3 the two rings sit just outside the control: 2 px of ink,
then 1 px of the other tone touching the edge. The ring appears at once, without a fade, and
only when focus came from the keyboard.

## Type

Sizes and weights: `CommonStyles/TextBlock_themeresources.xaml`. Line heights: docs
`design/signature-experiences/typography.md`.

| Style | Size / line | Weight | Use |
|---|---|---|---|
| Caption | 12 / 16 | 400 | descriptions, tooltips, badges |
| Body | 14 / 20 | 400 | all controls and text |
| Body strong | 14 / 20 | 600 | section headers, info bar titles |
| Body large | 18 / 24 | 400 | lead text |
| Body large strong | 18 / 24 | 600 | emphasis in lead text |
| Subtitle | 20 / 28 | 600 | dialog titles |
| Title | 28 / 36 | 600 | the page title |
| Title large | 40 / 52 | 600 | a hero line |
| Display | 68 / 92 | 600 | rare |

Microsoft's type rules:

- Two weights only, regular and semibold. No bold, no italic.
- Nothing smaller than 12 regular or 14 semibold.
- Sentence case everywhere, titles included.
- Left aligned. Centre only short text under an icon.
- 50 to 60 characters a line.

WinUI 18 px styles are named Body Large; Fluent UI React has no 18 px size. Follow the table.

**Ryoku's face.** Windows uses Segoe UI Variable, which Microsoft does not license for other
systems. Ryoku keeps Geologica for text and Martian Mono for figures and paths, at the sizes
above. No letter spacing. Geologica runs a little wider, so leave labels room to grow.

## Space

Docs: `design/basics/content-basics.md`. Positions and sizes are multiples of 4.

| Gap | Where |
|---|---|
| 4 | between setting cards |
| 8 | between buttons; between a button and its flyout; between a control and its header |
| 12 | between a control and its label; between content areas; between text blocks in a card |
| 16 | from a surface's edge to its text |
| 24 | a dialog's padding |
| 56 | the page's side margin in a wide window |

React also has 2, 6, 10 and 20 as optical nudges. Use 2 and 6 inside a control only.

### Targets

| Target | Size | Source |
|---|---|---|
| anything touchable | 40 by 40, or 32 high when at least 120 wide | docs `develop/input/touch-interactions.md` |
| a touch-first surface | 44 by 44 with 4 between | the same |
| pointer controls | 32 high | control sizes in [components.md](components.md) |

A 20 px check box or switch is a drawing. Its target is the whole 32 px row.

## Icons

| Property | Value |
|---|---|
| Windows' set | Segoe Fluent Icons; best at 16, 20, 24, 32, 40, 48, 64 |
| in a button, menu or navigation item | 16 |
| on a setting card | 20 |
| chevrons, checks, clear buttons | 12; 8 on a navigation item |
| colour | the text colour beside it |
| weight | thin outline; filled only for a selected state or a status |

Segoe Fluent Icons may not ship on another platform (docs:
`design/iconography/segoe-fluent-icons-font.md`). Microsoft's open set, Fluent UI System
Icons, is MIT. Ryoku keeps its one icon face, Material Symbols Sharp
(`docs/lithic/tokens.json`), at 16 or 20 px. Do not mix two sets on one surface.

## What Lithic leaves behind

Fluent has no printed-sheet language. When the style is Fluent these are not drawn:

| Lithic ornament | In Fluent |
|---|---|
| 45 degree chamfers on every plane | a radius of 4 or 8 |
| tick rulers under heads and the masthead | nothing; space separates |
| registration marks, dots and plus marks on the sheet | a plain content layer |
| page, section and folder numbers, the folio | nothing; titles carry the order |
| triangle notches and count notches | a round badge |
| hatching on unavailable or empty areas | the disabled colours |
| the colophon, barcode and motto | nothing |
| kanji gloss and vertical kanji | nothing |
| dithered plates | a picture or an icon, or nothing |
| engraved charts | plain lines and bars with 1 px dividers |
| the progress blade | a 3 px progress bar |
| the waiting seal | a progress ring |
| the liquid selection mark | the 3 by 16 pill |
| spaced capitals | body strong in sentence case |
| ruled rows with a hairline between | separate cards, 4 apart |
| the gold action | the accent button |

The marks follow the style, in every Ryoku surface: they show only where `look.engraved` is
true ([styles.md](../lithic/styles.md#lithics-ornaments-stay-in-lithic)). A surface that keeps
a tick ruler beside 4 px corners is neither style.

Meaning never disappears with an ornament. If a number or a mark told the reader something
(a count, an order, an unavailable state), say it in text or with the Fluent part instead.

## Do and don't

| Do | Don't |
|---|---|
| keep one accent button in a view | colour every action |
| let cards be slightly lighter than the page | put a shadow under a card |
| use the pill for selection | fill a selected navigation item with the accent |
| keep outlines faint | raise an outline's strength to fix a weak fill |
| show hover on everything that can be clicked | show hover on a plain card |
| open a flyout from its button | open it in the middle of the window |
| use a switch for a setting that applies now | use a check box for it |
| square the corners where two parts touch | leave a notch between a field and its list |
