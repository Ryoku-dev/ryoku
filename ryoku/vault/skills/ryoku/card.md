# The system card

The reader's card shows on Settings Home, in their binder and in pictures they
share. **Card Studio** designs it: `ryoku-shell studio open`, or Settings Home ›
Customise. Everything the window sets, `ryoku-hub studio` and `ryoku-hub profile`
set too, and an open window shows each change and can undo it.

Read the guide the installed version carries before you design anything; it has
the planes, the sizes, the layer settings and the limits:

```bash
ryoku-hub studio guide            # then: layers, motion, qml, share, submit, card
ryoku-hub studio schema           # every setting, its range and its choices
ryoku-hub studio templates        # designs to start from
```

Work in a loop: `create`, a few `set` and `add`, then `studio render <id>
/tmp/card.png` and look at the picture. Finish with `studio wear <id>`, which puts
it on this machine's card and sends nothing.

## Ask once: is it for this machine, or for friends?

- **For this machine**: no limits. Any size, any motion, the reader's own QML. A GIF
  from `studio render <id> card.gif` can go anywhere, but a friend who adds it to
  their binder keeps a still picture. Say so before they share it.
- **For friends to see it move**: it goes to Ryoku's server and a person reviews it.
  Read `studio guide submit` first and design inside its limits from the start: data
  only, 64 million pixels, 8 MB, six effects, readable words, safe for work, and
  nothing the reader has no right to use. `studio check <id>` and `studio pack <id>`
  must both pass.

`studio submit <id>` packs the design and opens Submit. Stop there. The reader signs
in, confirms the rights and the rules and sends it; never do that for them, and
never send a refused design again under another name.

## Rules

- Bring in QML only when you wrote it or the reader asked for that file: it runs with
  their rights.
- Never write in `~/.local/share/ryoku/card-studio/` or `profile.json` by hand; the
  commands check what they save.
- The tier comes from the hardware and the badge from Ryoku's team. Neither has a
  setting, and a design must not imitate them.
