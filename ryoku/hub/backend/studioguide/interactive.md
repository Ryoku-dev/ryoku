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

### Share through chat

On Home, choose **Share → Linked PNG** or **Linked GIF** and confirm.
In Studio, choose **Share → Link images**, then copy or save the linked
PNG or GIF. Keep the whole front sticker readable. The other person can
paste the image into Binder. Even a single GIF frame can open the scene.
Playback uses the design's original sticker position.

Hosting needs an active team badge **or** a paid Ember subscription on
a linked device. Anyone with the image can retrieve this edition, including
its card ID, profile, hardware and visible art, for 30 days. A device can
host up to 12 editions at once. Each linked export creates a new edition.
Resend a saved image to reuse it. Once imported, the card plays offline.
An old picture without a link cannot retrieve a scene.

### Send a file without hosting

On Home, choose **Share → Playable file for Binder**. In Studio, choose
**Share → Copy playable file** or **Save playable card**. Paste the file
into chat as an attachment. If the chat cannot paste files, attach the
saved .ryokucard. You can also send the original **Interactive PNG**.
Both contain the same personal card ID, profile and hardware information
even when no code is visible. Send as an original file. In the other
person's binder, use **Open a card** or paste the unchanged PNG. Open its
detail view to play. A newly pasted scene opens immediately, even if
the friend also has a signed online card. Drag to orbit or focus the scene
and use the arrow keys. Moonfang has a fixed camera distance and moves
on its own. Other scenes also support wheel zoom and Space to interact.
Flip to inspect the system sticker. Changes made
by a visitor stay local. A grid uses posters. Reduced motion stops automatic
animation. Software graphics may use a still.

If a friend sees “That card could not be read”, check their Ryoku version.

* **Ryoku 2.0.6** can collect a full-size still. In **Share**, turn on
  **Include front code** and send the **Interactive PNG**. A code on the
  back alone is invisible to this reader.
* **Ryoku 2.0.5** needs a Classic card. Its binder cannot read stickers.
* **For interaction**, update to a build with playable cards and paste the
  original PNG again. The code can stay on the back.

A visible sticker may preserve the card identity through resizing. An unlinked GIF,
screenshot or compressed preview can show the right art but have no scene.
If Binder reports a still picture, download the .ryokucard attachment and
choose **Open a card**. A renderer warning means the file has a scene but
the current graphics setup can only display the preview.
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

Use a GIF to show a layered animation in chat. A playable file preserves
supported scenes and interactions. Some layers are flattened into a
picture for Binder. Use the editable project to preserve individual layers,
rigs and motion tracks.
