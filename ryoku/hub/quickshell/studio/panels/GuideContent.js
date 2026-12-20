.pragma library

// the design guide's text, as it stands against today's checks and review ceilings.
// tr is I18n.tr; numbers mirror ryoku/hub/backend (design.go, designpack.go, mediaisolation.go,
// submissionprecheck.go) and the studio baker, so fix them here when those move

function sections(tr) {
    return [
        {
            title: tr("Start with an editable card"),
            blocks: [
                { kind: "p", text: tr("Open Design, then Designs. Choose Lantern garden for hanging puppets, Lunar tide for SVG morphs or Pixel Play for a garden you can touch. Each template opens as a new design.") },
                { kind: "li", text: tr("Click outside the artwork to show The card. In Interactive scene, choose a world or 2D art. A world fills the card on its own. Hide an opaque background layer to see it.") },
                { kind: "li", text: tr("Press Play to interact. Drag to orbit Moonfang while the dragon looks around on its own. In other scenes you can scroll to zoom, pull a branch in Pixel Play or drag a colour point in Mesh gradient.") },
                { kind: "li", text: tr("Preview fits the whole card. Try the arrow keys and Space. Press Escape to return to editing. Camera and mesh changes made in Preview disappear when you leave.") }
            ]
        },
        {
            title: tr("Move a part or change its shape"),
            blocks: [
                { kind: "li", text: tr("Select a layer and open Motion. Choose Puppet and set its pivot at the joint. Select a second part on the same plane and use Attach to a layer. It follows the first part’s movement and turns. Adjust its phase for a delayed swing.") },
                { kind: "li", text: tr("On a path layer, turn on SVG morph. Pick a shape or copy another drawing. Pair two open paths or two closed outlines. Tune the speed and amount under Motion.") },
                { kind: "li", text: tr("Choose Text on a path to bend words around a curve. For sprites, switch on Pixel perfect and snap the image to a whole multiple of its source size.") }
            ]
        },
        {
            title: tr("Place the code and team pin"),
            blocks: [
                { kind: "p", text: tr("Clear the selection. In Layout and sticker, choose Free canvas. Keep the system code on Back and choose Show back to move it, or choose Front to place it over the artwork. Drag it or use the position sliders. Share PNG and Share GIF put the Ryoku mark inside the code.") },
                { kind: "p", text: tr("In Words and badge, choose Seal, Halo or Crest. Set the size and drag the pin on the front. The pin stays clear of the system code. Draw its centre on the Emblem plane.") },
                { kind: "note", text: tr("A pin preview is for arranging the design. A friend’s binder shows a genuine team pin on a shared print only when the matching device signed that print and Ryoku verifies the team badge. This check is separate from design review.") }
            ]
        },
        {
            title: tr("Send a playable card"),
            blocks: [
                { kind: "p", text: tr("Choose Share PNG for a still picture or Share GIF for a loop in chat. Copy or save either one. Both carry your Free canvas design for Binder without an account or an upload.") },
                { kind: "note", text: tr("Shared images include your card ID, profile and system specs. The sticker appears on the shared image so friends can scan it. Binder restores your chosen sticker position and visibility during playback.") },
                { kind: "p", text: tr("Send the original PNG or GIF as a file attachment. Friends can paste the file into Binder or download it and choose Open a card. Screenshots, single frames and compressed previews lose the file signature.") },
                { kind: "p", text: tr("If someone forwards the original file, Binder still shows the name you signed and your device ID. The signature identifies the device. A team pin has its own verification.") },
                { kind: "p", text: tr("To let a sticker retrieve custom artwork, choose Advanced and use Hosted PNG or Hosted GIF. An active team badge or Ember subscription is required to upload. Anyone with the sticker can retrieve that edition, including your profile and specs, for 30 days. Reuse the saved image to keep one of your 12 slots.") },
                { kind: "p", text: tr("Binder also reads classic ruler cards and older .ryokucard files. To let a friend edit your original layers and source pictures, choose Advanced and Save project.") }
            ]
        },
        {
            title: tr("Review and automatic updates"),
            blocks: [
                { kind: "p", text: tr("Refresh checks the online card. For each new playable scene, send the new PNG or GIF. For automatic updates, submit a Classic design pack for review with Card updates or an Ember plan that includes it. A team badge alone does not give access to submission.") },
                { kind: "p", text: tr("A reviewed pack contains design.json and flat images. Ryoku draws the name, hardware figures and code over its artwork. QML layers are rendered as pictures. The custom QML face, scripts and shaders stay on your computer.") }
            ]
        },
        {
            title: tr("Review limits"),
            blocks: [
                {
                    kind: "table",
                    cols: [0.26, 0.20, 0.54],
                    head: [tr("Ceiling"), tr("Limit"), tr("Where it bites")],
                    rows: [
                        [tr("Uploaded zip"), "8 MiB", tr("What you save or send for review.")],
                        [tr("Canonical copy"), "8 MiB", tr("Review re-encodes your pack losslessly: stills become PNG, moving frames become lossless WebP. This is the wall that refuses big packs, not the upload. The Settings precheck weighs it first (a still WebP is charged at 1.6 times its size) and stops you early. Trust the precheck, not your zip.")],
                        [tr("Files"), "24", tr("design.json plus every image.")],
                        [tr("Image canvas"), "2048 x 2048", tr("Each frame of an image counts its full canvas.")],
                        [tr("Decoded pixels"), "64,000,000", tr("Across the whole pack. Every frame of every animation counts, so motion is what fills this. Studio's Motion meter is live against it.")],
                        [tr("Frames"), "96", tr("Per image. Studio bakes a shorter maximum: a six second loop at twelve frames a second is 72 frames.")],
                        [tr("Effects"), "6", tr("Distinct ids, no repeats.")],
                        [tr("Art layers"), "4", tr("Plus background, frame, glow and emblem.")],
                        [tr("Text"), "24 / 12 / 4 / 36 / 12", tr("Name, badge title, kanji, tagline, epithet, in characters.")],
                        [tr("Contrast"), "4.5 to 1", tr("Ink against plate. The check says the ratio it found.")]
                    ]
                },
                { kind: "note", text: tr("Flat pixels are nearly free. A lossless encoder collapses large uniform areas, so painting one colour under Ryoku's plates turns a refused pack into a passing one. Detail lives where it is seen.") }
            ]
        },
        {
            title: tr("Where art shows on Classic cards"),
            blocks: [
                { kind: "p", text: tr("The card is 630 by 880 units. Your art fills the window at x 35, y 112, 560 by 390. Background and frame paint the whole card, but Ryoku's plates cover the header (28, 22, 574 by 74), the window and the bottom block (28, 530, 574 by 332). Around them only margins and thin bands show through.") },
                { kind: "li", text: tr("Design the background for its bands, not the card: real work near the edges, flat colour where a plate will cover it.") },
                { kind: "li", text: tr("Each art layer is cover-fit to the window and zoomed by its depth, and it slides against the others as the pointer moves. Keep anything important inside the middle 88 percent.") },
                { kind: "li", text: tr("The three tick rulers sit at the lower left. They must stay flat ink on flat paper, never under art, dither or effects, or the card code breaks and your card cannot be shared or read.") },
                { kind: "li", text: tr("The frame overlay draws under the plates, so it reads as an edge, not a border across the card. The glow mask (560 to 390 aspect) is the map the circuit and atmosphere effects follow: draw it as the paths you want lit.") }
            ]
        },
        {
            title: tr("Motion that costs nothing"),
            blocks: [
                { kind: "p", text: tr("A card is perfectly still at rest, and everything below wakes only while the pointer is on it. None of it costs a byte of your pack.") },
                { kind: "li", text: tr("Parallax. A layer's depth sets how far it slides against the layers under it. Spread the depths for the strongest separation: 0.2 scene, 0.4 atmosphere, 0.75 figure, 0.95 glyphs.") },
                { kind: "li", text: tr("The effects below are animated by the card itself. Each takes strength, speed and a colour. They are free because they are computed, not shipped.") },
                { kind: "li", text: tr("The epithet is drawn huge and faint behind the deeper layers, so it already moves with the parallax. A short epithet works as graphic design, not as a sentence.") },
                { kind: "li", text: tr("Badge accent, emblem and kanji feed the plate chrome, so the badge half of the pack designs the chrome too.") }
            ]
        },
        {
            title: tr("The nine effects"),
            blocks: [
                {
                    kind: "table",
                    cols: [0.16, 0.62, 0.22],
                    head: [tr("Id"), tr("What it does"), tr("Cost")],
                    rows: [
                        ["foil", tr("A metal sheen travelling over the plate. Strong on a bright accent against a dark plate."), tr("free")],
                        ["sweep", tr("One clean band of light crossing the card with the pointer."), tr("free")],
                        ["diamond", tr("A gold edge on the border only. It reads as secret-rare, so spend it on the edge, not the middle."), tr("free")],
                        ["glitch", tr("Tears and channel offsets, timed. Pairs with flat bold colour and menace."), tr("free")],
                        ["hexgrid", tr("A faint hex mesh following the glow mask."), tr("glow pixels")],
                        ["circuit", tr("Light running along the glow mask, like traces waking. Draw the mask as paths from the window out, and this becomes the cheapest drama per pixel in a pack."), tr("glow pixels")],
                        ["scan", tr("Scan lines crawling over the masked area. Good on dark, terminal-like art."), tr("glow pixels")],
                        ["embers", tr("Small sparks rising over the mask. Needs a dark base behind them to be seen at all."), tr("glow pixels")],
                        ["aurora", tr("A slow colour drift across the mask. Quiet on obsidian plates."), tr("glow pixels")]
                    ]
                },
                { kind: "li", text: tr("Pick up to six, no repeats. Strength near 0.2 to 0.5 keeps the art the subject; save the high values for the one effect that is the theme.") },
                { kind: "li", text: tr("Match effect colours to the accent. Five unrelated hues is what makes a pack look like a toy.") }
            ]
        },
        {
            title: tr("Moving layers: the expensive kind of motion"),
            blocks: [
                { kind: "p", text: tr("Each layer can combine up to three motions over a loop of one to six seconds. A moving plane bakes as animated WebP at twelve frames per second for review. Make the first frame work as a still, too.") },
                { kind: "li", text: tr("Layer motion, moving pictures and QML can all make a plane animate. Every frame counts toward the 64 million pixel budget. The stored pack must fit in 8 MiB after lossless encoding.") },
                { kind: "li", text: tr("Short loops win. One second is twelve frames; six seconds is seventy-two that read nearly the same. Keep flames, glyphs and sparkles at one to two seconds.") },
                { kind: "li", text: tr("Animate small things, not the window. Flames in one corner, a glyph band, a bobbing cutout, all on their own 560 by 390 or smaller image that is mostly empty. A full-window moving scene is the classic refused pack.") },
                { kind: "li", text: tr("Zero the colour under transparency: a fully transparent pixel must also be black-transparent. The lossless encoder keeps the colour you leave there, so an uncleaned transparent layer costs as much as an opaque one.") },
                { kind: "li", text: tr("Downscale soft layers. Flames and glow read fine at 560 by 390; only the figure needs the full 1120 by 780, and only as a still.") },
                {
                    kind: "table",
                    cols: [0.34, 0.24, 0.42],
                    head: [tr("What you bake"), tr("Decoded pixels"), tr("Rough lossless bytes")],
                    rows: [
                        [tr("Art plane, still, 1120 x 780"), "0.87M", tr("About 0.5 to 1 MB of painterly detail")],
                        [tr("Art plane, moving, 10 frames at 560 x 390"), "2.2M", tr("0.5 to 2 MB; the empty area is nearly free once transparency is clean")],
                        [tr("Background, still, 1260 x 1760"), "2.2M", tr("Flat under the plates: tens of KB. Photographic noise across the whole card: megabytes")],
                        [tr("Background, moving, 24 frames at 630 x 880"), "13.2M", tr("Do not. The lossless re-encode is the wall")]
                    ]
                },
                { kind: "note", text: tr("The Motion budget meter is pixels, not bytes. For bytes: flatten what the plates cover, keep loops to one or two seconds, clean the transparency, then let the precheck weigh the canonical copy before you submit.") }
            ]
        },
        {
            title: tr("A worked pack that fits"),
            blocks: [
                { kind: "p", text: tr("The Menacing pack, a manga-style card that passed review with room to spare, sized by the studio bake:") },
                {
                    kind: "table",
                    cols: [0.20, 0.16, 0.30, 0.34],
                    head: [tr("Plane"), tr("Kind"), tr("Budget share"), tr("What it carries")],
                    rows: [
                        ["background", tr("still"), "2.2M px", tr("Flat obsidian under the plates; screentone only in the bands")],
                        ["art 1", tr("still"), "0.87M px", tr("Scene with the figure baked in, matted on white then cut")],
                        ["art 2", tr("moving"), "2.2M px", tr("Flames only, 10 frames at 560 by 390, remap-shifted inside the flame mask")],
                        ["art 3", tr("still"), "0.87M px", tr("Front figure cutout")],
                        ["art 4", tr("moving"), "2.2M px", tr("Go glyphs, 10 frames, small and bright")],
                        ["frame", tr("still"), "2.2M px", tr("Speed lines on transparency; the empty card compresses to almost nothing")],
                        ["glow + emblem", tr("still"), "0.5M px", tr("Paths for the circuit light; the badge seal")],
                        ["effects", tr("free"), "0 px", tr("foil, circuit, embers, glitch, tuned to the accent")],
                        [tr("Total"), "", tr("About 11M of 64M"), tr("About 5 MB canonical of 8 MiB")]
                    ]
                },
                { kind: "p", text: tr("Depths spread 0.2 through 0.95, so the whole window separates under the pointer. The two moving planes are small, short and mostly empty. That is the whole trick: a still skeleton of detail, animated in two or three cheap places, effects doing the rest.") }
            ]
        },
        {
            title: tr("Check, wear, submit"),
            blocks: [
                { kind: "li", text: tr("Studio bakes stills at twice the card's scale and moving planes at its own, and the Motion meter reads the pixel budget while you edit. The bake and the stored precheck have the last word.") },
                { kind: "li", text: tr("Outside Studio the same gates are: ryoku-hub design check <folder>, fix every listed error, design pack <folder> out.zip, then design wear <folder> to try it on your own card.") },
                { kind: "li", text: tr("Choose Use on my card to wear the design locally while review is pending.") },
                { kind: "li", text: tr("Submit from Card Studio with your Ryoku account. Review the pack, confirm your rights and send it for review. A person approves it or explains what to change.") }
            ]
        },
        {
            title: tr("When review says no"),
            blocks: [
                {
                    kind: "table",
                    cols: [0.42, 0.58],
                    head: [tr("Sign"), tr("What to cut")],
                    rows: [
                        [tr("inspection rejected: ContainerFailure"), tr("The canonical copy went over 8 MiB. Cut frames first, then shrink the moving planes, flatten the background under the plates, and zero the colour under transparency.")],
                        [tr("invalid pack entry"), tr("A file that is not an image. Take the code out. A custom card face is a style: ask the owner to integrate it.")],
                        ["frame budget", tr("More than 96 frames in one image. Shorten the loop.")],
                        ["image/frame budget", tr("An image over 2048 pixels wide or high, or over 96 frames.")],
                        [tr("pack decoded pixels over budget"), tr("Every frame counts its canvas: fewer frames or smaller images.")],
                        [tr("ink and plate contrast is below 4.5"), tr("Darken the plate or lighten the ink.")],
                        [tr("text length must be 0..N"), tr("Trim the name, title, kanji, tagline or epithet.")],
                        ["json: unknown field", tr("design.json fields are exact. Background, art, frame, glow, effects and words live under card.")]
                    ]
                }
            ]
        },
        {
            title: tr("A skeleton to start from"),
            blocks: [
                { kind: "p", text: tr("An animated four-layer pack, every field real. Copy it, keep the shape, change everything else.") },
                { kind: "code" }
            ]
        }
    ];
}

// a design.json that passes the check as-is once the four images exist beside it
function skeleton() {
    return [
        "{",
        "  \"version\": 1,",
        "  \"name\": \"Menacing\",",
        "  \"badge\": { \"emblem\": \"emblem.png\", \"title\": \"FOUNDER\", \"kanji\": \"\", \"accent\": \"#ff8a3d\" },",
        "  \"card\": {",
        "    \"palette\": { \"ink\": \"#14141a\", \"accent\": \"#ff8a3d\", \"plate\": \"#1c1c26\", \"rim\": \"#2e2e3a\" },",
        "    \"background\": \"background.png\",",
        "    \"art\": [",
        "      { \"image\": \"scene.png\", \"depth\": 0.2, \"blend\": \"normal\" },",
        "      { \"image\": \"flames.webp\", \"depth\": 0.26, \"blend\": \"screen\" },",
        "      { \"image\": \"figure.png\", \"depth\": 0.75, \"blend\": \"normal\" },",
        "      { \"image\": \"glyphs.webp\", \"depth\": 0.95, \"blend\": \"screen\" }",
        "    ],",
        "    \"frame\": \"frame.png\",",
        "    \"glow\": \"glow.png\",",
        "    \"effects\": [",
        "      { \"id\": \"foil\", \"strength\": 0.3, \"speed\": 0.2, \"color\": \"#c8a050\" },",
        "      { \"id\": \"circuit\", \"strength\": 0.25, \"speed\": 0.15, \"color\": \"#ff8a3d\" },",
        "      { \"id\": \"embers\", \"strength\": 0.2, \"speed\": 0.1, \"color\": \"#ff6a2a\" },",
        "      { \"id\": \"glitch\", \"strength\": 0.15, \"speed\": 0.3, \"color\": \"#ffffff\" }",
        "    ],",
        "    \"words\": { \"tagline\": \"all of the menace, none of the wait\", \"epithet\": \"MENACING\" }",
        "  }",
        "}"
    ].join("\n");
}
