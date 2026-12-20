# Showing it to people

Wear a project locally with `ryoku-hub studio wear ID`. Remove it with
`ryoku-hub studio unwear`. Nothing is sent by either command.

For a Free canvas chat image, choose **Linked PNG** or **Linked GIF**
on Home, or **Share → Link images** in Studio. Keep the front sticker
intact. Anyone can paste it into Binder and play the scene. Hosting
requires a team badge or a paid Ember subscription on a linked device.
The upload includes your profile and specs. Anyone with the image can
retrieve the edition for 30 days. The limit is 12 active editions per card.

    ryoku-hub studio render <id> card.png --linked
    ryoku-hub studio render <id> card.gif --linked

For offline sharing, choose **Share → Playable file for Binder** on Home or
**Share → Copy playable file** in Studio. Send the .ryokucard as an
attachment. The recipient downloads it and chooses **Binder → Open a card**.

Anyone can export a Free canvas project with `studio render ID card.ryokucard`
or `studio render ID card.png`. Send the original file or paste the lossless PNG
into a binder. Use `--front` for a visible system sticker. An unlinked GIF plays in chat
and imports as a still. Classic ruler cards and sticker scans still work.

Read `studio guide interactive` for playback, privacy and offline editions.
Read `studio guide submit` for design review and approved automatic updates.

## Editable projects

To let another person change your layers, choose **Design → Share → Save project**.
Check every referenced picture, including hidden layers and areas outside the
crop. The file includes these sources. The recipient chooses **Import → Open
project** and gets a separate design. The size limit is 32 MiB and projects
with QML are excluded.

    ryoku-hub studio export-project <id> draft.ryokuproject
    ryoku-hub studio import-project draft.ryokuproject

For playback use **Import → Open a card** or **Paste a card**. Received
cards stay in Binder.

## Free canvas

In The card, open Layout and sticker and choose Free canvas. The frame and
background cover the whole card. The art planes cover it too, cropping their
sides to fit. Drag the system sticker or use the position sliders. Its trim
uses the card accent until you pick a colour. Foil takes that colour
through the code. Prism reflects a spectrum. Orbit surrounds the same
data with a round, engraved rim on supported GPUs. Plain keeps the original
black ink on white. Code only hides the printed details but still carries
the usual card identity, profile text and hardware.

    ryoku-hub studio set <id> card.sticker.enabled=true card.sticker.finish=prism card.sticker.x=0.92 card.sticker.y=0.94 card.sticker.details=true
    ryoku-hub studio render <id> sticker.png --plane sticker

Share offers Copy and Save for the sticker alone. Place one sticker upright
on a design of any shape. Keep the entire sticker and its contrast intact. Use
Large if a chat will shrink it. Send just the finished picture, since the
binder stores the whole first frame, including anything around the sticker.

Friends need a version that reads stickers. Older versions read Classic.
A sticker can be copied. A print can show a team pin only when its device
signature matches a verified badge. It never grants a badge. A newly added
scene plays first. To revisit it alongside a signed record, choose Play
shared card. Review still uses the classic layout
and never sends a custom QML face.
