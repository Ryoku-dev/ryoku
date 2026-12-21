# Make a playable Ryoku card

## Choose a starting point

Open **Card Studio → Create**. Explore an example before making a copy.
**Create design** opens the selected example in Design. Nothing replaces
your Home card until you choose **Use on my card**. To continue editing
the design on Home, use **Your card → Current → Edit this design**.

| Start with | What to do |
| --- | --- |
| A normal machine card | Pick **Classic**. Keep the portrait window, hardware and signed badge. To change the underlying portrait use **Your card → Classic picture**. |
| A photo or a GIF | Pick **Picture or GIF**. Select the layer, then use **Size and place → Fit** to recover cropped edges or **Fill** for a full card. |
| An animated drawing | Try **GIF loops → Dream keeper**. Select an ear or the tail in Layers. Change its pivot or motion and watch how it follows its parent. |
| A scene | Choose **Playable** and drag the preview. Most scenes also support taps and wheel zoom. |
| Someone else's card | Go to **Import → Paste a card** or **Open a card**. The card opens in Binder. |
| Editable source | Use **Import → Open project** for a .ryokuproject. This creates a new local design. |

On small displays **Add**, **Layers** and **Edit** share a panel. Select
one or more unlocked layers to try **Breathe**, **Glide**, **Breeze**
or **Firefly**. The last one staggers successive layers. The presets
replace motion tracks and keep SVG morphs. Use Undo to compare or restore.
On the main canvas, **Preview** hides the tools. Escape brings them back.

## Build with Ryoni

Open a design, choose **Assistant** and pick a connected model. Use
**Card** for the design, **Selection** for chosen layers, or **Ask** for
advice. Try “Move these stars in staggered orbits and keep the fox still.”
Switch between **Original** and **Preview**. **Apply** makes one undoable
edit. **Discard** leaves the design alone. Saving updates Home if you
are editing the worn design. Change projects or models to clear the chat.

The chosen provider receives your prompt, recent conversation, available
design tools and layout data, including colours and motion. Artwork,
custom QML, filenames, saved text and hardware details stay out of the
automatic context. Anything you type goes to the provider. Its usage
charges can apply. Manual creation works without Ryoni or an account.

## Start with a scene

Use **Create → Playable** or run
`ryoku-hub studio create --template garden` and open the returned ID with
`ryoku-hub studio open ID`. Use a recent Ryoku build on both machines.

Click empty space to show **The card**. Open **Interactive scene**. Selecting
a world turns on Free canvas. A world can fill the whole card by itself.
An opaque background layer covers the world, so hide that layer to see it.
Choose **2D art** if your picture is the whole scene. Use **Play** to
interact, then pause to arrange your layers, code and pin. **Preview**
lets you explore without saving camera or mesh changes. Press Escape to
return to editing. **Opening shot** sets the arrival animation.

| Template ID | Try this |
| --- | --- |
| dragon | In Moonfang, drag sideways to circle the dragon through 360°. Drag vertically to move between side and overhead views. Even when you stop dragging, the dragon breathes, turns its head and looks around. |
| tidepool | Try Moon jelly. Move through the water and tap to send a ripple through the school. |
| fox | Open Dream keeper under GIF loops. Each part of the fox is an editable shape. |
| pond | Orbit the bridge, tap the water and watch the fish through the ripples. |
| garden | Try Pixel Play. Pull a branch, then release it. Change wind and atmosphere. |
| city | Switch to night and follow the light moving down the street. |
| aurora | Orbit the waves and change elevation. |
| cosmos | Rotate the star cloud. Its particles live at different depths. |
| mesh | Move a colour while playing. Adjust the four colours and their start and end positions. |
| ascii | Move the pointer through the lit characters. Reduce cell size to recover detail. |
| press | Adjust halftone spacing. Try Dither for a two-colour print. |
| morph | Select a shape. Change its target in SVG morph, then edit timing in Motion. |
| puppet | Follow a lantern from its cord down to the tassel. Change a pivot and watch its children follow. |

Use **Import PLY points** for a small sculpture. Export ASCII PLY 1.0
with 1 to 4,096 vertices in a file up to 1 MiB. Provide float or double
x, y, z, and optionally uchar red, green, blue. Omit faces. Ryoku centres
and scales the points. The file cannot supply a shader or texture URL.

## Build a 2D piece

Import a picture, draw a shape, paste an SVG or place type. Use **background**
for a full-page illustration and **frame** for an engraving above it. Use
art0 through art3 for separately moving planes. The sides of these planes
can be cropped to fill the card. Inspect the result at both tilt extremes.

* For sprites, choose an RGB .ase or .aseprite file. Start with at most 96
  frames and 1,024 pixels on either side. Keep the flattened loop under
  8,388,608 pixels. Use ungrouped normal layers. Studio composites visible
  layers and keeps the timing. Import parts separately to rig them. Switch
  on pixel-perfect sampling and snap to a whole multiple of the source size.
* In **Motion**, choose **Puppet**. Set the pivot where the part hangs.
  Give the next part a parent on the same plane. It inherits rotation and
  travel. Its own scale, mask and colour stay independent. Set the child's
  phase a little later for a follow-through effect.
* For curved words choose a text path preset or copy a drawn contour.
  Morph between two open paths or two closed contours in a 1,000-unit square.
* Under **Foil and pixels**, pick a cinematic light, then start with low foil
  intensity. Try a spot over an eye, Ink for darker lines or Rim for a frame.
  The system code stays above the effects. Choose Original to remove a filter.

## Separate a photograph

Select an unlocked still and open **Depth from picture**. With **Lasso**,
click around the outline or draw it, then trace the cutout. This works
offline without any extra Python packages. The source remains hidden in
the layer stack. Unhide it or use Undo to try a different contour.

The optional local tools use Python 3 with NumPy, OpenCV and ONNX Runtime.
Use distribution packages or install the packages in a virtual environment
and launch Studio with that environment on PATH. A terminal setup is below.

    python3 -m venv "$HOME/.local/share/ryoku-depth"
    source "$HOME/.local/share/ryoku-depth/bin/activate"
    python -m pip install numpy opencv-python-headless onnxruntime
    ryoku-hub studio depth install

The **Get models** action downloads roughly 40 MB of pinned model weights
from Hugging Face and checks each digest. The CPU runs Depth Anything V2
Small and SlimSAM locally. The card never sends your picture to a model
service. The recipient needs no weights. Mark the subject with **Keep**,
then mark stray background with **Remove**. Cut out isolates the subject.
Depth map creates a separate greyscale layer. Parallax creates a repaired
backdrop and a moving foreground from a background or art layer. Check
edges, especially on ink drawings, hands and hair. Use the Depth controls
to reduce travel if an edge shows.

For interactive depth on a friend's PC, use two visible still planes at
different depths. The backdrop can be the background or another art plane.
Keep the frame empty and use **Foil and pixels** for finishing touches.
An extra frame, more planes, classic effects or a moving layer cause the
exporter to combine the artwork. That composite loses separate depth.
The two cropped planes can be read individually. Remove private marks
before layering. Hidden originals stay on the editing machine.

## Wear and share

Wear the design locally to see it on Home. Clear the selection and open
**Layout and sticker**. Leave the code on Back, or select Front and drag
it. In **Words and badge**, choose Seal, Halo or Crest. Set its size and
drag the pin independently on the front. It moves clear of the code.

For a badge holder, Studio signs the exact print with this device. The
recipient sees the pin in detail view when Ryoku can verify the print
against the matching team badge. An offline reader without that information
can still play the art. Registration, publication and review are separate.
Local emblem artwork stays private. A print cannot issue a badge.

### Make a video card

1. In **Design**, use the movie icon or **Share → Add video**. Choose a
   local MP4, MOV or WebM up to 60 seconds and 256 MiB. Use one video track
   with an optional audio track. Trim longer recordings before selecting.
2. Play the preview, then pause or scrub to the moment you want people to
   see in chat. Choose **Save video**. Reopen **Preview or edit video** to
   change the thumbnail. **Remove video** brings back the original artwork
   and any separate soundtrack.
3. Check the sticker and pin. Choose **Share PNG → Save** or **Copy**.
   Send the PNG as an original file attachment. It includes the entire
   compressed clip with its own sound, the cover, profile and machine specs.
   Anyone who gets the original can play it. Keep private footage out.
4. In an updated Binder, choose **Open a card** or paste the original file,
   open the thumbnail and press **Play video**. Pause, seek or mute in the
   player. The full frame keeps its aspect ratio even if the cover was
   cropped. Playback needs accelerated graphics.

The sticker identifies the signed card. Its surrounding PNG carries up to
8 MiB of video plus the image. Screenshots and re-encoded chat previews
lose playback. If that happens, download the original attachment. No
subscription, upload or network connection is needed. Earlier versions of
Binder with signed PNG support can display the still.

### Pick a soundtrack

In **Design**, choose **Music** (the note on compact screens) or open
**Share → Add music**. Choose a local MP3, M4A, AAC, OGG, Opus, WAV or
FLAC recording from 5 seconds to 10 minutes long, up to 128 MiB.

1. Move **Start** to find the part you want. Drag the selected waveform
   left or right to slide the whole cut. Drag either end to trim it.
2. Set **Length** between 5 and 60 seconds. Use the plus and minus
   buttons for 0.1 second adjustments. Preview the loop before saving.
3. Choose **Save clip**. For a Classic design, use **Switch to Free canvas**
   and check the new layout before sharing. Choose the source song again
   to make a different cut, or use **Remove clip** to go silent.

The project keeps only the selected audio after saving. A 15 second clip
adds about 177 KiB, a full minute about 708 KiB. Send the original Free
canvas PNG or GIF. Chat previews stay silent. In an updated Binder, open
the card and choose **Play music**. Leaving the card stops the audio.
Classic, hosted, legacy, editable project and review exports omit music.

### Share through chat

In Studio or on Home, open **Share**. Pick **Share PNG** for a still in
chat or **Share GIF** for a loop. Copy or save either image. On Free
canvas both carry the playable card, profile, hardware specs and device
identity. They work without a subscription or an upload.

Send the original PNG or GIF as a file attachment. Your friend can copy
the file and choose **Paste a card** in Binder or download it and choose
**Open a card**. The 力 sits in the center of the new Ryoku sticker.
This sticker appears on the shared image
even if you put it on the back of the card in Studio. Playback uses your
chosen placement. Drag to orbit or use the arrow keys. Moonfang looks
around on its own. Other scenes also support wheel zoom and Space.
Controls stay local. The grid uses posters. Reduced motion pauses automatic
animation and software graphics may display a still.

Binder checks the file and the device signature before adding a new
playable card. A screenshot, a cropped sticker or a single GIF frame
cannot stand in for the attachment. If the chat converts the picture,
download the original file. Some layers travel as a flattened image or
animation. The editable project and its code stay on your machine.

Below the username, Binder credits the name on the original card and
shows the signing device ID. That credit stays with an unchanged forward.
The creator chooses the display name. Binder cannot tell who forwarded
the file or verify an account from that name. Team pins require a separate
check. The sticker reader only understands Ryoku card data and never
opens a URL from a sticker.

### Advanced options

For custom artwork that needs to survive a chat conversion, choose
**Advanced → Hosted PNG** or **Hosted GIF** and confirm the upload.
Hosting needs an active team badge **or** a paid Ember subscription on
a linked device. Anyone with the image can retrieve this edition, including
its card ID, profile, hardware and visible art, for 30 days. A device can
host up to 12 editions at once. Each hosted export creates a new edition.
Resend the saved image to reuse it. Once imported, the card plays offline.

**Advanced** also keeps the original .ryokucard format and an identity-only
legacy sticker. Older Ryoku cards still open in current Binder. Update
both machines for new stickers. For a Ryoku 2.0.6 reader, render a still
with `ryoku-hub studio render ID still.png --front`. Ryoku 2.0.5 requires
a Classic card.

A binder stores up to 12 editions under one card per friend. **Refresh**
checks their online card. To receive a new direct edition, open its original file.
When the print signature verifies, the grid shows its framed poster and
reopening plays it. **View certificate** checks the team pin without
changing the artwork. **Show classic card** opens the machine card.
A reviewed publication still opens first. Choose **Play shared card**
to return to the direct edition.

A portable file is a snapshot. Automatic updates deliver reviewed Classic packs.
An empty background plane can capture a still of your scene.
Check the pack before submitting. No scene script or
custom shader travels through review.


### Let someone edit a copy

In Design choose **Share → Save project**. A .ryokuproject contains the
design and its referenced source pictures, including hidden layers and
areas cropped out of the rendered card. Check those first. The receiver
chooses **Import → Open project**. Imports never change the worn design.
The archive limit is 32 MiB. Projects with custom QML stay on your PC.

Use the editable project to preserve individual layers, rigs and motion tracks.
