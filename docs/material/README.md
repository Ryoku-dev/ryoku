# Material

Material is one of the four styles a reader can pick for the whole desktop (Lithic, Material,
Adwaita, Fluent). In Ryoku it means **Material 3 as Google publishes it today**, with the 2025
Expressive shapes, sizes and springs, drawn in Ryoku's dense desktop windows. It is not Lithic
with round corners: each part has its own size, corner, padding, state and motion, and Lithic's
printed-sheet ornaments are gone.

The style decides shape, size, type and motion, and which colour role each part wears. The
colours themselves are the reader's: Ryoku's or the wallpaper's, light or dark, chosen
separately. Both arrive as Material roles; Ryoku's come from [colours.json](colours.json)
([styles and colours](../lithic/styles.md#style-and-colour)).

## Folder map

| Path | One job |
|---|---|
| `README.md` | Start here: what Material means in Ryoku, what to read, the ten rules. |
| [design.md](design.md) | Principles, vocabulary, and the shape, elevation, state, type and space scales. |
| [palette.md](palette.md) | Material's colour roles, and how Ryoku's colours and the wallpaper's fill them. |
| [layout.md](layout.md) | The window, panes, sidebar and page: widths, margins and spacing. |
| [components.md](components.md) | Every shared part: anatomy, exact numbers, states, keys, accessibility. |
| [motion.md](motion.md) | The motion schemes, which spring moves what, and reduced motion. |
| [working.md](working.md) | How to build and check it in QML, C++, Gio and the web. |
| [checklist.md](checklist.md) | Yes or no checks a Material surface must pass. |
| [sources.md](sources.md) | Every source with its version, date, licence, and what it settled. |
| [style.json](style.json) | The numbers the shared library is generated from. |

`style.json` has the same keys as the other styles' files. The pages explain and justify its
numbers; if they disagree with it, one of them is a bug to report, not a choice to make.

## Read order

1. [design.md](design.md), then [palette.md](palette.md): the words and the roles the other pages
   use.
2. [components.md](components.md): its [shared rules](components.md#shared-rules) first, then
   only the parts you are drawing.
3. [layout.md](layout.md) while composing a page, [motion.md](motion.md) while making it move.
4. [working.md](working.md) to build it, and [checklist.md](checklist.md) before calling it done.

To change a number, start at its section's sources in [components.md](components.md) and the
version in [sources.md](sources.md).

## Ten rules

1. **Use the shared part.** Draw a surface from the library's parts, which take their numbers from
   the style. An app holds no Material sizes, corners or colours of its own.
2. **The part decides its corner.** Never compute one from a height. A field is 4, a card 12, a
   list group 16, a dialog 28; buttons and search are pills
   ([corners](components.md#shared-rules)).
3. **No text inside a curve.** Keep the published padding, and keep glyphs at least 8 clear of
   the edge ([the rule and its sum](components.md#no-text-inside-a-corners-curve)).
4. **Colours are roles, in pairs.** `primary` carries `onPrimary`, `secondaryContainer` carries
   `onSecondaryContainer`, always. No colour value appears in an app ([palette.md](palette.md)).
5. **Tone separates, lines do not.** Panes, rows and cards step through the `surfaceContainer`
   roles. Outlines belong to outlined parts.
6. **State is a layer and a corner.** Hover 0.08, focus and pressed 0.10, in the content's colour,
   inside the part's own shape; Expressive parts also change corner.
7. **One filled button in a view.** The rest are tonal, outlined or text.
8. **Nothing of Lithic's is left.** No tick rulers, registration marks, section numbers, kanji,
   triangle notches, hatching, chamfers, barcodes, watermarks or drain lines. If it was decoration,
   drop it; if it told the reader something, say it in a part Material has.
9. **Move with the scheme.** Springs come from [motion.md](motion.md): spatial for shape and
   place, effects for colour and opacity. Reduced motion keeps the state change and drops the
   movement.
10. **Keep it reachable.** 48 targets where there is room, a visible
    [focus ring](components.md#focus-ring), a name on every icon button, and the same keys in all
    four styles.

## Baseline, Expressive and Ryoku

Google publishes an older *baseline* form and a newer *Expressive* form of many parts. Ryoku
follows Expressive. Where the sources disagree, or Ryoku departs from them on purpose, the page
says so: see
[Where the sources disagree](components.md#where-the-sources-disagree). The largest departures
are a 40 tall sidebar item, a 36 tall field inside a setting row, an Undo notice that leaves after
10 seconds, and a steady focus ring.
