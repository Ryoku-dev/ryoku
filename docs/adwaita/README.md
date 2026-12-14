# Adwaita

Adwaita is GNOME's visual style, and one of the four styles a Ryoku window can wear. This
folder says what Adwaita really is, from GNOME's own guidelines and libadwaita's own
source, and how Ryoku's shared parts draw it. Read it when you build or review how a
shared part looks in Adwaita. To build an app, use the shared library and read [Lithic's
docs](../lithic/README.md) first: no app is built per style.

The numbers describe **libadwaita 1.10.0** and **GTK 4.24.2**. [sources.md](sources.md)
lists the commits, licences and what each source settled. Sizes are logical pixels, and
durations are milliseconds.

## What it looks like

A window is one soft grey plane. Controls have no outline: a button, a text field and a
track are the text colour at 10 to 15 percent. Settings sit in white (or lifted) lists
with rounded outer corners and square rows between them. Depth is a hairline of shadow,
not a step in tone. Colour is rare: one accent on what is on, and one filled button.
Motion is short, and only surfaces that arrive from somewhere use a spring.

## Folder map

| File | One job |
|---|---|
| `README.md` | What this is, the read order and the ten rules. |
| [design.md](design.md) | Principles, vocabulary, shape, elevation, state, type, space, do and don't, and what Lithic draws that Adwaita does not. |
| [palette.md](palette.md) | libadwaita's named colours, light and dark, and the Ryoku role that fills each one. |
| [layout.md](layout.md) | Windows, header bars, sidebars, boxed lists, clamps, breakpoints and the keyboard. |
| [components.md](components.md) | Every shared part: anatomy, numbers, states, behaviour, accessibility. Ends with the values for the style file. |
| [motion.md](motion.md) | The springs, curves and durations, and what does not move at all. |
| [working.md](working.md) | Building it in QML, C++, Gio and the web, with checked snippets. |
| [checklist.md](checklist.md) | Yes or no checks for a review. |
| [sources.md](sources.md) | Every source, its version, its licence and what it settled. |

`style.json` in this folder is the machine-readable form that the library's generator reads
(`docs/lithic/library/go/cmd/lithic-tokens/styles.go`). These pages explain it; they do not
generate it.

## Read order

1. [design.md](design.md) for the vocabulary and the states.
2. [palette.md](palette.md) before choosing any fill.
3. [components.md](components.md) and [layout.md](layout.md) while you build.
4. [motion.md](motion.md), then [working.md](working.md) for your stack.
5. [checklist.md](checklist.md) before review.

## Ten rules

1. **Fill with the ink.** A control at rest is the text colour at 10 percent, hover is 15
   and pressed is 30. Never outline a control at standard contrast
   ([design.md](design.md#state)).
2. **One filled button in a view.** It is the suggested action. Everything else is a
   tinted or flat button. A destructive button is tinted red, not filled red
   ([components.md](components.md#button)).
3. **Settings live in boxed lists.** One card per group, rows touching, 12 at the card's
   outer corners and square corners inside ([layout.md](layout.md#boxed-lists)).
4. **Nested corners share a centre.** 15 for the window, dialog and popover, 12 for a card,
   9 for a control, 6 for what sits inside a control ([design.md](design.md#shape)).
5. **The whole row is the control.** Clicking a switch row flips its switch
   ([components.md](components.md#setting-row)).
6. **A selected sidebar row is grey.** It is the text colour at 10 percent, not the accent
   ([components.md](components.md#sidebar-row)).
7. **Focus is a 2 pixel accent ring**, drawn inside the control, or just outside it when the
   control is filled with the accent ([design.md](design.md#focus)).
8. **Menus and popovers appear at once.** They do not fade, unfold or slide
   ([motion.md](motion.md#what-does-not-move)).
9. **Dialogs open with a small overshoot and close without one**
   ([motion.md](motion.md#springs)).
10. **The colours are still the reader's.** Adwaita decides where a colour goes and how
    strong it is. Ryoku's roles decide which colour it is ([palette.md](palette.md)).

## Where Ryoku departs from libadwaita

Each departure has one reason, and is marked again where it applies.

| libadwaita | Ryoku | Why |
|---|---|---|
| its own colour values, blue accent | the reader's roles | The colours are the reader's choice; the style says only which role each part wears ([styles.md](../lithic/styles.md#style-and-colour)). |
| focus ring at 50 percent of the accent | the accent at full strength | At 50 percent it reaches 1.7 to 2.0:1 on Ryoku's planes; the floor is 3:1 ([palette.md](palette.md#contrast)). |
| dim text at 55 percent | `fg2` | 55 percent reaches 3.6 to 5.0:1; the floor for text is 4.5:1. |
| Adwaita Sans | Geologica | The HIG asks for the system's default font, and Geologica is Ryoku's ([design.md](design.md#type)). |
| Title Case labels | sentence case | Ryoku's voice is the same in every style ([copy.md](../lithic/copy.md)). |
