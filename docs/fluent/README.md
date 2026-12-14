# Fluent in Ryoku

Fluent is one of the four styles a reader can pick in Settings, Appearance, Style. The
Style page describes it as "The Windows 11 look: small corners and layered, outlined
surfaces" (`ryoku/hub/quickshell/schema/style.js`). These pages say exactly what that
means: which numbers, which colours, which states and which motion.

The reference is Fluent 2 as Windows 11 draws it, so almost every number comes from WinUI 3,
Microsoft's own control library, at one fixed commit. Where WinUI has no such part (a
skeleton, a filter chip, a snackbar) the number comes from Microsoft's Fluent UI React
library and the table says so. [sources.md](sources.md) lists every source with its commit.

These pages describe the style. They do not replace the rule that every Ryoku surface draws
all four styles and follows the reader's colours: that is
[../lithic/styles.md](../lithic/styles.md).

## Folder map

| File | Its one job |
|---|---|
| `README.md` | Start here: what Fluent is, what to read, the ten rules |
| [design.md](design.md) | The language: principles, words, shape, outline, elevation, states, type, icons |
| [palette.md](palette.md) | Every fill, stroke and text colour, and which Ryoku role draws it |
| [layout.md](layout.md) | Windows, panes, pages, cards, spacing, breakpoints |
| [components.md](components.md) | Every shared part: anatomy, numbers, states, keyboard |
| [motion.md](motion.md) | Durations, curves and each movement in exact values |
| [working.md](working.md) | How to build it in QML, C++, Gio and the web, with tested code |
| [checklist.md](checklist.md) | Yes or no checks for a finished surface |
| [sources.md](sources.md) | Where every number came from, and what is not published |
| `style.json` | The numbers the shared library reads. Generated code comes from it |

`style.json` belongs to the shared library. A table here names the published value; where the
file differs, [components.md](components.md#keys-in-stylejson) says whether that is a choice or
still to do.

## What to read

| You are | Read |
|---|---|
| building a new app or page | [design.md](design.md), [layout.md](layout.md), then the parts you use |
| drawing a part in the shared library | [components.md](components.md), [palette.md](palette.md), [motion.md](motion.md) |
| porting an existing surface | [What Lithic leaves behind](design.md#what-lithic-leaves-behind), then [checklist.md](checklist.md) |
| choosing a colour | [palette.md](palette.md#which-ryoku-role-draws-it) |
| writing the code | [working.md](working.md) |

## The ten rules

1. **Two corners.** A control in the page has a radius of 4. A surface that floats over the
   page has a radius of 8. Edges that meet are square.
2. **One pixel of outline on everything.** Controls, cards, menus and dialogs all have a
   1 px stroke. It is a faint share of the ink, never a solid line.
3. **The control outline has a heavy edge.** It is the bottom edge in light mode and the top
   edge in dark mode. On an accent button it is the bottom edge in both.
4. **Two layers.** The base holds the window frame and navigation. The content layer sits on
   it, one step lighter, and cards sit on that. A higher layer is never darker.
5. **States are shares, not new colours.** Hover and press change how much of a fill shows.
   A pressed neutral button gets fainter, not darker.
6. **The accent is for meaning.** It marks what is on, what is selected and the one default
   action. Selected list and navigation items stay neutral; a 3 px mark carries the accent.
7. **Text fields carry their state underneath.** A stronger line at rest, a 2 px accent line
   when focused. The rest of the outline does not change.
8. **Focus is two rings.** A 2 px outer ring in the ink and a 1 px inner ring in the opposite
   tone, so it shows on any colour. Only for the keyboard.
9. **Movement is short and lands softly.** 83, 167 or 250 ms, with the curve `0, 0, 0, 1`.
   Closing is quicker than opening and mostly a fade.
10. **Shadows only under things that float.** Tooltips, menus, flyouts and dialogs. A card
    has an outline and no shadow.

## Not the same as Fluent on the web

Microsoft ships several Fluents. Fluent UI React has 2, 4, 6, 8 and larger corners, its own
durations (50 to 500 ms) and a shadow under its cards. Windows 11 does not. The reader asked
for the Windows look, so WinUI wins wherever both have an answer.
