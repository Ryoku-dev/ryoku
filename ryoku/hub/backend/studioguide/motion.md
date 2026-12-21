# Animate a card

For a finished film, choose **Share → Add video**. Select a local MP4,
MOV or WebM of up to 60 seconds. Pause to set a thumbnail and save the
video. Send the original PNG attachment. Friends press **Play video** in
Binder to watch it with sound. A video plays as recorded. To share a scene
that friends can orbit, keep the interactive design active instead.
See `studio guide interactive` for the walkthrough.

Use **Design → Music** to select a 5–60 second excerpt. Drag its ends
on the waveform, preview the cut and choose **Save clip**. The visual
loop and audio length are independent. Friends can press **Play music**
in Binder after opening the original signed Free canvas PNG or GIF.
See `studio guide interactive` for trimming and `studio guide agent`
for the local commands.

In Card Studio, open **Design**, then **Designs**. Choose **Lantern garden**
for a hinged puppet, **Lunar tide** for SVG morphing, or **Pixel Play** for
an interactive garden. Each choice creates an editable copy. The terminal
equivalent below creates a new copy of Lantern garden and opens it.

    id=$(ryoku-hub studio create --template puppet | jq -er .id)
    ryoku-hub studio open "$id"

**Play** runs the design in the editor. In Moonfang, drag sideways to orbit
the dragon through 360° or vertically to look down from above. The camera
stays at a fixed distance as the dragon breathes and looks around on its own.
Other scenes support wheel zoom and Space to interact. Dragging a colour point
in Mesh gradient edits the design.
**Preview** fits the whole card and lets you try the scene. Use the arrow
keys to turn. Escape discards the preview's camera
and mesh changes and restores the editor selection.

## Move a layer

Choose a layer under **Layers** and open **Motion**. Mix up to three motions
per layer. A loop lasts one to six seconds. Write each motion as
`preset:amount:speed:phase`. Amount is 0 to 2, or 0 to 1 for morph. Speed
is one to four whole cycles per loop. Phase offsets a cycle by 0 to 1.

- **spin**, **sway** and **puppet** turn around the pivot. **pulse** changes size.
- **bob**, **drift**, **orbit**, **bounce** and **float** move the part.
- **wobble** slants it. **flicker**, **blink** and **shimmer** change opacity.
- **morph** moves a path to a second contour and back.

For a puppet, put the pivot at the joint. Horizontal and vertical values
run from 0 at the top left to 1 at the bottom right. Both default to 0.5.
Choose **Attach to a layer** to follow a parent on the same plane. The
child inherits turns and travel. Its colour, scale and mask remain its own.
Try these changes on the copy above. The cord pivots at the top and the
lantern follows with a slightly different phase.

    cord=$(ryoku-hub studio get "$id" layers | jq -er '.[] | select(.name=="Sun cord") | .id')
    lamp=$(ryoku-hub studio get "$id" layers | jq -er '.[] | select(.name=="Sun lantern") | .id')
    ryoku-hub studio update "$id" "$cord" pivotX=0.5 pivotY=0 motion=puppet:0.45:1:0
    ryoku-hub studio update "$id" "$lamp" parentPart="$cord" pivotX=0.5 pivotY=0 motion=puppet:0.3:2:0.1
    ryoku-hub studio render "$id" sample.png --plane background --at 1.5

Use `motion=none` to remove local motions and `parentPart=` to detach.
Separate multiple motions with commas, as in `motion=bob:0.5:2:0.25,pulse:0.3`.
For a GIF of the whole loop to open yourself, use `ryoku-hub studio render
"$id" loop.gif`. Like any whole card, it shows your card ID, profile and system
specs, so never send it to an assistant or upload it.

For a path layer, enable **SVG morph** and choose a shape or copy another
drawing. Both paths must be single contours, either both open or both
closed. Supply path data in a 1,000 by 1,000 box.

    pathID=$(ryoku-hub studio create --name "Shape study" | jq -er .id)
    ryoku-hub studio set "$pathID" card.sticker.enabled=true card.sticker.back=true card.sticker.finish=orbit card.sticker.x=0.5 card.sticker.y=0.5
    ryoku-hub studio add "$pathID" path plane=background w=0.65 h=0.47 color=accent 'path=M500 0L1000 500L500 1000L0 500Z' 'pathTo=M500 0A500 500 0 1 1 500 1000A500 500 0 1 1 500 0Z' motion=morph:1:1:0

For curved type, choose **Text on a path** on a text layer, or supply
`textPath` with one SVG contour. On a bitmap layer, **Pixel perfect**
(`pixelPerfect=true`) preserves hard edges. The size buttons snap to whole
multiples of the source pixels. Moving pictures keep their frame timing.
Use `ryoku-hub studio library --animated` to find icons with motion.

## Light the card

Card effects include foil, sweep, diamond, hexgrid, circuit, scan, glitch,
embers and aurora. Try a gentle aurora on the glow mask of a Classic card.
The second command removes it.

    ryoku-hub studio set "$id" card.effects.aurora.strength=0.5 card.effects.aurora.speed=0.2
    ryoku-hub studio unset "$id" card.effects.aurora

## Share the result

Clear the selection to show **The card**. Under **Layout and sticker**,
choose **Free canvas**. Leave the code on Back or choose Front. **Show back**
lets you drag the code on the reverse. Under **Words and badge**, choose
the pin style and size and drag the pin on the front. Pause playback first.

Choose **Share PNG** for a still in chat or **Share GIF** for a loop.
Both include your card ID, profile and system specs. Both carry Free canvas
playback without hosting or a subscription. In a friend's binder choose
**Paste a card** or **Open a card**. If a reviewed card is shown, choose
**Play shared card**. Send the original file as an attachment for every
playable scene. A screenshot, a converted chat preview or an extracted
frame loses the file signature. An intact forward keeps its original credit.

A team badge holder or paid Ember subscriber can also choose
**Advanced → Hosted PNG** or **Hosted GIF**. Anyone with that sticker
can retrieve the edition, profile and specs for 30 days. After import the
scene plays offline.

Ryoku displays a genuine team pin on a shared print only when the matching
device signed that print and the team badge verifies. A pin preview issues
no role. The Card updates plan provides automatic updates after design review.
See `ryoku-hub studio guide interactive` for scenes and playback and
`ryoku-hub studio guide submit` for review limits.
