# Instructions for a Card Studio assistant

Ask what the art should communicate, what can appear on the front, and
whether the owner wants local wear, a portable edition or a reviewed
publication. Reuse decisions already made. Work from the person's art.
Preserve their current design by creating a project or duplicating its ID.

1. Read `ryoku-hub studio guide interactive`, `ryoku-hub studio schema`
   and `ryoku-hub studio templates`. Use `studio get ID` before editing.
   Call the installed CLI for every edit. It validates fields, locks saves
   and keeps undo history compatible with the window.
2. Pick an image-free world or use a full-bleed background for a complete
   picture. Check whether the light, period and perspective fit the subject.
   Keep important silhouettes intact. Never add a title by default.
3. Inspect only individual art planes. They carry no card identity.
   Run `ryoku-hub studio render ID art.png --plane art0 --at 0.5`
   for a populated plane. Check several moments at full resolution and
   binder size. A scene with no layers can have an empty background plane.
4. Explain that prints carry personal profile and system data. Keep local
   paths, unapproved art, identifiers and collected files out of public
   repositories. Never sign in, attest, approve or submit for the owner.
   A badge holder's normal Studio export includes a device signature for
   the pin. Do not handle device keys or add a role to project data.
5. Whole-card renders are for the owner to open locally only. They can
   include the signed Ryoku sticker, personal profile and system specs.
   Never inspect a whole card, send it to a model or upload it. Ask the
   owner to check the pin, back, playback and reduced motion locally.

## Edit alongside the person

For embedded assistance, open **Assistant** and choose a model from any
harness Ryoni runs. Studio provides the installed schema, allowed
tools, layer geometry and current selection. Use the selected scope and
preview proposed edits. Applying is the user's decision. To change the
art by hand, return to **Design** in the same session.

An agent harness gets Card Studio as tools from `ryoku-hub studio mcp`,
which `ryoku agent setup HARNESS --write` registers as `ryoku-studio`:
studio_guide, studio_schema, studio_library, studio_templates,
studio_list, studio_get, studio_check, studio_render, studio_create,
studio_duplicate, studio_open, studio_wear and studio_edit. studio_edit
is the one write: up to 64 operations as one locked save and one undo
step, answering the values it stored. dryRun checks a batch first.

An external agent can run `ryoku-hub studio open ID assistant` or
`ryoku-hub studio open ID design`. Keep that project open. Use studio_edit
or the CLI for edits and check the result with `studio get ID` and a
local art plane.
Try `dragon` for a 3D orbit, `tidepool` for an interactive illustration or
`fox` for a layered rig. In Moonfang, horizontal drags orbit 360° and
vertical drags change elevation. Camera distance stays fixed. Breathing,
head movement and gaze are automatic. Read the project before targeting
any individual part.

For an editable handoff, run `ryoku-hub studio export-project ID draft.ryokuproject`
after checking for private source pictures, hidden layers and cropped content.
Use `ryoku-hub studio import-project draft.ryokuproject` to make an independent
copy. The project format excludes custom QML. A .ryokucard belongs in Binder.

## Start with an interactive world

The shell examples use jq. Run commands from a writable output folder.

    id=$(ryoku-hub studio create --template pond --name "Evening rain" | jq -er .id)
    ryoku-hub studio set "$id" card.scene.night=true card.scene.yaw=15 card.scene.amount=0.85
    ryoku-hub studio set "$id" card.scene.finish=glass card.scene.foilMask=rim card.scene.strength=0.28
    ryoku-hub studio set "$id" card.sticker.back=true card.sticker.pinMoved=true card.sticker.pinX=0.1 card.sticker.pinY=0.08 card.sticker.pinStyle=halo
    ryoku-hub studio open "$id"

To use your own point set, run `ryoku-hub studio cloud "$id" model.ply`.
Use `card.scene.filter=ascii`, pixel, dither, press or duotone. Set an
empty string to clear a filter. Use decimal values with a leading zero.

## Draw with layers

    id=$(ryoku-hub studio create --name "Ink tide" | jq -er .id)
    ryoku-hub studio set "$id" loop=4 card.sticker.enabled=true card.sticker.back=true card.sticker.finish=orbit card.sticker.x=0.5 card.sticker.y=0.5 card.scene.preset=print card.scene.mood=tide card.scene.amount=0.75
    asset=$(ryoku-hub studio import "$id" illustration.png | jq -er .asset)
    layer=$(ryoku-hub studio add "$id" image plane=background src="$asset" w=1 h=1 | jq -er .id)
    ryoku-hub studio depth "$id" "$layer" lasso 0.1,0.1,1 0.9,0.1,1 0.8,0.9,1 0.2,0.9,1
    ryoku-hub studio render "$id" ink.png --plane background --at 0.5

Match the source aspect ratio when setting w and h. The lasso coordinates
above are just an example. For automatic depth, let the owner decide about
the model download, then use `studio depth ID LAYER parallax 0.48,0.5,1
0.9,0.2,0`. The final number on each mark means subject (1) or background
(0). Use cutout or map instead of parallax for a single new layer.
For a portable parallax pair, keep just two visible still planes at
different depths, with no frame or classic effects. Native scene finishes
are fine. Remove private information from both planes. The receiver can
extract them separately. Check `scene.parallax` in the imported result
and try both tilt extremes. Hidden layers stay in the project.

For an articulated part use `motion=puppet:1:1:0 pivotX=0.5 pivotY=0`.
Set `parentPart=ID` on the next layer. For a vector tween, create a path
layer with `path`, `pathTo` and `motion=morph:1:1:0`. For pixel work use
`pixelPerfect=true` on an imported sprite. Set loop to the animation length.

## Make a video thumbnail

Use a local file chosen by the owner. Keep the project ID, preview and
revision together. Run commands with separate arguments. The clip must
be at most 60 seconds, including audio. Ask the owner to watch the
normalized preview and confirm the cover time when no frame was specified.

    ryoku-hub studio video inspect "$id" "$absolute_video" > "$private_dir/preview.json"
    revision=$(jq -er .revision "$private_dir/preview.json")
    cover=$(jq -er '(.durationMs / 3 | floor)' "$private_dir/preview.json")
    ryoku-hub studio video set "$id" "$cover" "$revision"
    ryoku-hub studio video get "$id"

Use a private working directory. The example chooses a frame one third
of the way through. `set` also accepts the saved revision to change just
the cover. `cancel ID REVISION` after `studio video` discards the preview.
`remove ID REVISION` restores the artwork and its separate music. A local
duplicate retains the movie. An editable archive omits it. Check the
result with `studio video get ID`. The owner makes the original PNG with
**Share PNG**. It contains the entire clip, audio, profile and machine
specs, so never open, send or upload it. Ask the owner to test playback
on a separate profile through Binder. GIF, hosted and sticker-only
exports are unavailable while a video is active.

## Add an optional soundtrack

Use only a local recording and range chosen by the owner. The built-in
chat cannot pick files. Direct the person to **Design → Music**, or use
the local CLI with permission. Keep the path and waveform out of prompts.
Use a Free canvas project for sharing. Times are milliseconds.

    rev=$(ryoku-hub studio music inspect "$id" "$song" | jq -er .revision)
    ryoku-hub studio music set "$id" 32000 15000 "$rev" | jq .durationMs
    ryoku-hub studio music get "$id" | jq .durationMs

This example takes 0:32 through 0:47. Pick 5–60 seconds within the track.
Use `studio music cancel ID REVISION` to discard an unused preview or
`studio music remove ID` to clear a saved clip. A local duplicate keeps
its own copy. Only the original signed Free canvas PNG or GIF carries
the audio to Binder. Ask the owner to test playback on a separate profile
before delivery.

## Local checks for the owner

* Test the recipient's reader too. For Ryoku 2.0.6, export a separate
  PNG with `--front` for a full-art still. Ryoku 2.0.5 requires Classic.
  Use the original lossless PNG on a build with playable cards to test
  interaction. Keep the clean export and the project layout intact.
* Open an original file in a separate test profile with `ryoku-hub cards add FILE`.
  Check `sceneSticker`, `sceneOriginal`, the display name in `sceneCreator`
  and the expected `scene.preset`. Repeat with
  `ryoku-hub cards list`. A sticker alone grants no role. The sender needs
  a verified team badge and the matching print to display `scenePin`. It gives the print
  no review status. Do not collect the owner's own test prints in their
  everyday binder.
* Native worlds and shaders run on the reader. A composite animation can
  carry 48 samples in a bounded 224 KiB layer. Dense art may use smaller
  frames or a still. Check scene.loopMs for sampled loops. The shipped
  Lunar tide and Lantern garden drawings can also play natively when unchanged.
* Use `ryoku-hub studio wear ID` only for the requested design. Use
  `ryoku-hub studio check ID` and `ryoku-hub studio pack ID` for the separate
  Classic review format. Anyone can share an interactive file without a plan.
