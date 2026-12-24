# The system card

The reader's card shows on Settings Home, in their binder and in pictures they
share. **Card Studio** designs it: `ryoku-shell studio open`, or Settings Home ›
Customise. Everything the window sets, `ryoku-hub studio` and `ryoku-hub profile`
set too, and an open window shows each change and can undo it.

Read the guide the installed version carries before you design anything; it has
the planes, the sizes, the layer settings and the limits:

```bash
ryoku-hub studio guide            # then: interactive, agent, layers, motion, qml, share, card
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

- **Design → Video** makes a local video card from a clip up to 60
  seconds. Pause on the cover frame, save and share the original signed
  PNG file. It contains the video and its sound. The owner opens it in
  Binder and chooses **Play video**. Remove the video to restore the design.
  See `studio guide agent` for the preview and revision commands.
- **Design → Music** trims a local song to 5–60 seconds. Use
  `ryoku-hub studio guide agent` for the CLI. Only the saved excerpt rides
  in the original signed Free canvas PNG or GIF. The owner opens it in Binder
  and chooses **Play music**. Chat previews are silent.
- For chat, choose **Share → Show it**, a **Moving GIF** or a **Still PNG**. Both carry a
  Free canvas design for offline playback. Send the original file as an attachment.
  A friend drops the file on Card Studio or uses **Binder → Add a card**. Screenshots
  and single GIF frames fail verification. The original credit stays on forwarded files.
- To let a friend wear or change the design, choose **Share → Trade the design** and send
  both files, the `.ryocard` and its key. It holds every picture of the design, hidden and
  cropped art too, so check for private ones first. Their copies keep the maker's name.
  A design with QML of its own only plays, in a locked box.
- A `.ryokuproject` (**Share → Other files → Editable copy**) is a backup or a copy for
  another PC. Projects containing QML stay local.
- Run `studio check <id>` and `studio pack <id>` before sharing a design pack.

## Rules

- Bring in QML only when you wrote it or the reader asked for that file: it runs with
  their rights.
- Never write in `~/.local/share/ryoku/card-studio/` or `profile.json` by hand; the
  commands check what they save.
- The tier comes from the hardware and the badge from Ryoku's team. Neither has a
  setting, and a design must not imitate them.
