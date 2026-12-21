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
/tmp/art.png --plane art2` and look at that plane. A whole card shows the reader's
card ID, profile and system specs: leave it for them to open, and never look at it
or upload it yourself. Finish with `studio wear <id>`, which puts it on this
machine's card and sends nothing.

An agent harness can work the same loop as tools: `ryoku agent setup <harness>
--write` registers `ryoku-studio`, which is `ryoku-hub studio mcp`. Its tools are
studio_guide, studio_schema, studio_library, studio_templates, studio_list,
studio_get, studio_check, studio_render (one plane as a picture), studio_create,
studio_duplicate, studio_open, studio_wear and studio_edit, the one write: up to 64
operations as one locked save and one undo step, with dryRun to check them first.

## Choose the output with the owner

- **Share → Add video** makes a local video card from a clip up to 60
  seconds. Pause on the cover frame, save and share the original signed
  PNG file. It contains the video and its sound. The owner opens it in
  Binder and chooses **Play video**. Remove the video to restore the design.
  See `studio guide agent` for the preview and revision commands.
- **Design → Music** trims a local song to 5–60 seconds. Use
  `ryoku-hub studio guide agent` for the CLI. Only the saved excerpt rides
  in the original signed Free canvas PNG or GIF. The owner opens it in Binder
  and chooses **Play music**. Chat previews and hosted copies are silent.
- For chat, choose **Share PNG** or **Share GIF**. Both carry a Free canvas
  design for offline playback. Send the original file as an attachment.
  Paste the file in Binder or choose Open a card. Screenshots and single
  GIF frames fail verification. The original credit stays on forwarded files.
  Older .ryokucard files still open through Studio → Import.
- For custom art in chats that resize pictures, Studio's **Advanced** menu
  offers **Hosted PNG** and **Hosted GIF**. These host an edition for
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
