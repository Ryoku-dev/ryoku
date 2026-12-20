# Layers

`studio add <id> <kind> key=value...` puts a layer on top of its plane and
answers with it, `id` included. `studio update <id> <layer> key=value...`
changes it; name several layers with commas, or `all`.

Kinds:

- `shape`, `icon`: `src` is a library id (`studio library --search star`).
- `text`: `text="TWO\nLINES"` in a shell that writes line breaks, `font`
  display, text or mono, or `family="Any installed font"`, `weight`, `italic`,
  `align`, `spacing`.
- `image`: first `studio import <id> picture.png`, then `src=` the name it
  answers with. PNG and JPEG work for stills. GIF, WebP and Aseprite
  can keep moving. For SVG, use `studio paste <id> --add < drawing.svg`.

  For pixel art, import a local `.ase` or `.aseprite` in RGB color mode.
  Studio composites the visible layers into one PNG or looping lossless WebP
  with the sprite’s frame timing. Use normal blending and up to 64 ungrouped
  layers. Flatten tilemaps, reference layers and custom Z order in a copy
  first. Raw, compressed and linked cels work. Use up to 96 frames of
  10–10,000 ms each, 60 seconds total and 1,024 pixels per side. The file
  limit is 16 MiB. Width × height × frame count must fit 8,388,608 pixels
  and the original cels together must fit 16,777,216 pixels.
- `path`: your own drawing. `path="M0 0L1000 500L0 1000Z"` is SVG path data in
  a box of 1000 by 1000 that stretches over the layer. `stroke=0` fills it,
  `stroke=20` draws it as a line 20 thousandths of the plane wide.
- `qml`: your own QML, see `studio guide qml`.

Place and size are shares of the plane: `x=0.5 y=0.5` is the middle, `w=1 h=1`
covers it. Art planes are wider than they are tall (560 by 390), so a circle has
`h = w * 560 / 390`. Leave `w` or `h` out when adding and the layer keeps its own
proportions. `rotation`, `skewX`, `flipX`, `flipY`, `opacity`, and `mirror=true`
for a second copy across the middle.

Looks, each started by its first setting and taken away with `studio unset`:

    studio update <id> <layer> fill.color=accent fill.angle=90     # gradient
    studio update <id> <layer> fill.kind=radial
    studio update <id> <layer> shadow.blur=0.6 shadow.color=accent shadow.y=0    # glow
    studio update <id> <layer> outline.width=0.03 outline.color=#000000
    studio update <id> <layer> adjust.blur=0.4 adjust.brightness=-0.2
    studio update <id> <layer> mask=shape/hexagon                  # a picture in a shape
    studio unset <id> layers.<layer>.shadow

`studio order <id> <layer> front|back|forward|backward` restacks a layer on its
own plane. `visible=false` hides one without losing it.

From other sites: `studio paste <id> --add < copied.txt` reads emblemsbf.com layers
and SVG code, or a gtalogo.com link. Those drawings belong to whoever made
them.
