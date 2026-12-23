# The look, in numbers

Read this page first. It is Lithic on one page: the layers, the cut, how things
move and how they answer the hand, each with its numbers. The owner chose this
look from a working study of a file manager. Ryofiles draws it, and it is the
picture to compare with. What carries over to every app is the corner, the colours
and the way things answer; an app keeps its own layout, and a folder tab belongs
to Ryofiles alone. The other pages explain and place it. Where another page seems to disagree
with this one, this one is right.

Take the values from the library, by name. The numbers are here so you can check
a picture, and so a stack without the library can be built to match.

## Layers

**The step from the side to the page is the look.** Never paint the sidebar and
the content in the same tone. A window in one tone reads as text on a black
screen, whatever is written on it.

![Lithic's planes, each with its role's name, on an amber wallpaper](media/layers-dark.png)

| Layer | Role | L dark | L light | On an amber wallpaper, dark |
|---|---|---:|---:|---|
| the window, and the side that lies on it | `ground` | .150 | .930 | `#0e0b06` |
| a list between the side and the page | `stone1` | .189 | .947 | `#18130a` |
| the page: what the window is for | `stone2` | .230 | .964 | `#211c13` |
| a card, a search field, a tile on the page | `slab` | .280 | .996 | `#2e281e` |
| what floats: menu, dialog, notice | `stone4` | .306 | 1 | `#342e25` |
| a row or tile under the pointer | `stone3` | .322 | .940 | `#383228` |
| a control standing on a card or the page | `field` | .335 | .888 | `#3c362c` |
| a hairline | `vein` | .383 | .850 | `#494236` |
| a chosen place, view, tab or chip | `field` | .335 | .888 | `#3c362c` |
| a chosen thing: a row, a file, a value in a menu | `container` | the accent at .21 | at .16 | `#4b3e25` on the page |
| the fine line round a page, a card | `fg` at .13, at .08 | | | `#3c362c`, `#3d372d` |
| the one main action | `gold` | .82 | .78 | `#e9bd6a` |
| a mark, a value, a control that is on | `sel` | .82 | .48 | `#e9bd6a` |
| ink: read, explain, quiet | `fg`, `fg2`, `fg3` | .918 .815 .700 | .215 .400 .480 | `#ede2d5` `#cbc1b4` `#a79d90` |

L is OKLCH lightness, and it is the same on every wallpaper; the wallpaper gives
the planes their hue and the accent its colour ([palette.md](palette.md)). The
hexes only show one result: never copy them into code. Two layers that touch are
at least .04 apart in dark. `TestPlanesReadAsLayers` holds that.

How to lay a window out:

1. Fill the window with `ground`. The sidebar has no plane of its own.
2. Lay the page on it as one `stone2` sheet with an 8 to 12 px margin, cut 14.
   In QML that is `Pane { kind: "work" }`, in Go `kit.Pane`, on the web
   `.l-work-pane`.
3. Group what belongs together on `slab` cards. The page and its cards carry a
   fine line, a little of the ink over their own tone (`paneStroke`,
   `cardStroke`): it gives the cut its edge. It never replaces the step in tone.
4. Stand controls on `field`. A box of text inside a card steps back down to
   `stone2`.
5. Where you are is neutral, what you picked is tinted. The open place, view or
   tab stands on `field` with `fg` words and its icon in `sel`; a picked row or
   file takes `container`.
6. The accent is rare. Fill the one main action with `gold`, and keep `sel` for
   small marks: a switch, a slider, a caret, the open place's icon.

In light the order is the same: grey side, lighter page, white cards.

## The cut

One straight 45° face on each square corner, and no face on a corner that
already slants. The face meets both edges over a small soft shoulder, about a
quarter of the cut, so the outline looks cut and not kinked.

| Shape | Cut | Pressed |
|---|---:|---:|
| page, dialog, menu, drawer | 14 | |
| card, tile, row, search | 8 | |
| button, field, tab, place | 4 | 6 |
| small button, chip | 3 | 5 |
| floating button | 8 | 11 |
| joined parts, where they meet | 3 | 5 |

Ask for a part by name (`part: "button"`); [style.json](style.json) has them all.
A shape the library has no part for names a cut, and the library fits it to the
shape: small things get small cuts ([design.md](design.md#5-shape-the-cut-scale)).
A cut over 8 on something the size of a button is always wrong.

## Springs

What changes place, size or shape moves on a spring. There are two:

| | Damping | Angular speed | For | As a curve |
|---|---:|---:|---|---|
| big | 1 | 17 | pages, panels, folders, menus, dialogs | `curveMove`, 400 ms |
| small | 0.8 | 21 | marks, knobs, icons, a tile's lift, a cut | `curveMark`, 300 ms |

The big one lands without passing its end; the small one passes it a little and
comes back. Colour and opacity never do: they take `curveTint`. In QML a
`ChiselNumberBehavior` is the big spring and `ChiselNumberBehavior { mark: true }`
the small one; `Spring` and Go's `anim` run the real spring when a move can be
sent elsewhere halfway. A new target starts from where the thing is now.

**The mark behind the chosen row slides, front first.** The edge in front runs
at 1.25 times the small spring's speed and the edge behind at 0.72, so the mark
stretches on its way and closes up as it lands, in about 570 ms. The choice
itself is made at once. `LiquidMark` does this in every list, tab, segment and
sidebar.

**New rows rise.** 13 px and a fade, each 24 ms after the one before, in about
300 ms. Only what is new rises, and only the first screenful; `Reveal`
holds the rest still after the first five groups.

**A sheet in flight bows.** A menu, drawer or dialog that opens bends its free
edges out by up to 9 px and settles straight; the edge it hangs from stays
straight.

## Under the hand

| | Hover | Press |
|---|---|---|
| button | its fill a step lighter, 130 ms | the cut goes 4 to 6, 80 ms |
| small button | the same | 3 to 5 |
| round button | the same | 8 to 11 |
| icon in a button | grows to 1.1 | shrinks to .86 |
| card or tile | rises 4 px, with a glow in its picture's own colour under it | shrinks to .97 in 80 ms |
| picture in a tile | zooms to 1.045 over 500 ms, inside its frame | |
| row | one step lighter, 130 ms; the row stays put | a step more |
| the page and each card | its outline lights in the accent within 190 px of the pointer | |

The tile's box keeps its place while its picture moves, or a pointer at its foot
would lose it. Nothing here asks for frames once it has landed, and all of it
stops under reduced motion.

These are parts, so an app does not write its own:

| | QML | Go | Web |
|---|---|---|---|
| lift, glow, press, zoom | `Lift` | `kit.Lift` | `.l-lift`, `.l-lift__art`, `.l-lift__glow` |
| the lit outline | `CutRect { lit: true }`, `EdgeLight`; on by itself in `Slab` and `Pane { kind: "work" }` | `kit.EdgeLight`, drawn by the app over its page and cards | `data-l-lit`; on by itself in `.l-slab` and `.l-work-pane` |
| the sliding mark | `LiquidMark` | inside the kit's lists and tabs | `liquidMark` |
| groups that rise | `Reveal` | `anim.Reveal` | none yet: a keyframe with `--lithic-size-work-pane-rise`, `--lithic-motion-reveal` and `--lithic-motion-reveal-stagger` |

In Material, Adwaita and Fluent the same parts stay still or answer in their own
way, so write them once.

## Yes or no

- [ ] The side and the page are two tones, and a card on the page is a third.
- [ ] In a grey copy of the picture you can still point at side, page, card and
      control.
- [ ] No large area is `ground` except the side.
- [ ] Nothing chosen is white, black or the full accent: a place is `field`, a
      picked thing is `container`.
- [ ] The page and its cards have their fine line, and no other box has one it
      does not need.
- [ ] One thing in view has the accent as its fill.
- [ ] Every corner is one straight face, 14, 8, 4 or 3 by the table.
- [ ] The mark slides front first when you choose another row.
- [ ] A press deepens a button's cut; a hover lifts a tile and zooms its picture.
- [ ] The outlines of the page and its cards light near the pointer and go out
      when it leaves.
- [ ] With the pointer away, nothing moves and no frames are drawn.
