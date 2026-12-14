# The card around the design

The design is the project. The card it sits on has settings of its own, kept in
`profile.json` and shared by Home, the card and Card Studio:

    ryoku-hub profile get [path]
    ryoku-hub profile set hero.zoom=1.4 text.name="Nero" homeView=card
    ryoku-hub profile unset hero.zoom

- `homeView`: plate or card, what Settings Home shows. `preset`: full or minimal.
  `heroSide`: left or right.
- The figure: `hero.kind` default, gallery or custom, `hero.source` the file,
  `hero.style` photo, mono or dither, `hero.fit`, `hero.invert`, `hero.zoom` 1 to 4,
  `hero.focalX` and `hero.focalY` 0 to 1, `hero.brightness` and `hero.contrast`
  -0.6 to 0.6, `hero.saturation` -1 to 1, `hero.dither` 1 to 6.
- Own picture: `ryoku-hub profile picture <file>` keeps it and answers with its
  name; then `profile set hero.kind=custom hero.source=<name>`.
- Words: `text.name`, `text.tagline`, `text.epithets` as a JSON list, `text.verse`
  as a JSON list, `text.marginalia`, `text.watermarkGlyph`.
- Parts of the plate, true or false: `blocks.epithets`, `telemetry`, `specs`,
  `packages`, `palette`, `barcode`, `signal`, `watermark`, `marginalia`.
- `vitals`: up to five of core, gpu, mem, net, frac. `specs`: up to three of
  resolution, compositor, uptime. Both are JSON lists.

The tier on a card comes from the computer's hardware and the badge from Ryoku's
team. No setting changes either, and a design must not fake them.

Friends' cards: `ryoku-hub cards list`, `ryoku-hub cards add <picture>`.
