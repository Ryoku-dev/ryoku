# The system card

The reader's card shows on Settings Home, in their binder and in pictures they
share. **Card Studio** designs it: `ryoku-shell studio open`, or Settings Home ›
Customise. Everything the window sets, `ryoku-hub studio` and `ryoku-hub profile`
set too, and an open window shows each change and can undo it.

Read the guide the installed version carries before you design anything; it has
the planes, the sizes, the layer settings and the limits:

```bash
ryoku-hub studio guide            # then: interactive, agent, layers, motion, qml, share, submit, card
ryoku-hub studio schema           # every setting, its range and its choices
ryoku-hub studio templates        # designs to start from
```

Work in a loop: `create`, a few `set` and `add`, then `studio render <id>
/tmp/card.png` and look at the picture. Finish with `studio wear <id>`, which puts
it on this machine's card and sends nothing.

## Choose the output with the owner

- For chat, save a still PNG or animated GIF. An ordinary GIF imports as a still.
- For playable scenes, send a .ryokucard or the original interactive PNG from
  a Free canvas design. Anyone can open these through Studio → Import or Binder.
- For chat services that resize images, **Link images** hosts an edition for
  30 days. It requires a team badge or paid Ember. Get consent before hosting.
  Anyone with the image can retrieve the art, profile and specs.
- To collaborate, share a .ryokuproject. Check for private source images before
  sharing. This includes hidden and cropped art. Projects containing QML stay local.
- For automatic updates in friends' binders, read `studio guide submit` first.
  Run `studio check <id>` and `studio pack <id>` before review.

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
