# Showing it to people

Wear a project locally with `ryoku-hub studio wear ID`. Remove it with
`ryoku-hub studio unwear`. Nothing is sent by either command.

## Video cards

Choose **Share → Add video**, select a local clip up to 60 seconds, pause
on a cover frame and save. Choose **Share PNG**. The original PNG is both
the still thumbnail and the signed playback file. Send it as a file.
Use **Open a card** or paste the original in Binder and press **Play video**.
The video travels with its own sound, your profile and machine specs.
Anyone with the attachment can play it offline. A forwarded original keeps
the creator credit. Screenshots and recompressed previews lose the clip.
Video cards use only the local PNG option. Remove the video to get back
to the design and its other sharing choices.

## Card files, with your own QML

    ryoku-hub studio card-file <id> card.ryocard   # answers {"path","qr","checks"}

A card file holds the whole card: its planes, its music, and your own QML and
shaders when it has a face. It is sealed. It opens only with the QR made beside
it, so send both, and send them only to people you want to have the card.
The answer lists the same checks the other person will see. A failed check writes
no file. A warning, such as a risky word in the code, does not stop you. The
other person sees it in red before adding the card. Treat the `qr` text like a
key: whoever has it and the file can open the card. A video card cannot become a
card file yet.

## Artwork and interactive cards

Open **Share** on Home or in Studio. Choose **Share PNG** for a still
picture in chat or **Share GIF** for an animated preview. Both carry a
Free canvas design into Binder. Neither requires a subscription or upload.
The image includes your card identity, profile and machine specs.
It also includes the saved 5–60 second clip from **Design → Music**.
Use **Remove clip** before sharing if you want a silent copy. Chat
previews are silent. Open the original in Binder and choose **Play music**
to listen offline. An older reader may display the card without audio.
Only signed Free canvas PNGs and GIFs carry music. Classic,
legacy and editable project exports omit it.

    ryoku-hub studio render <id> card.png
    ryoku-hub studio render <id> card.gif

Send the original attachment. In Binder, your friend can copy the file
and choose **Paste a card**, or download it and choose **Open a card**.
Screenshots, cropped stickers, extracted GIF frames and converted previews
fail the original-file check. Keep the attachment intact.

Look for the 力 in the middle of the Ryoku sticker on new playable files.
Binder checks the signature and credits the original display name and
signing device under the username. An unchanged forward keeps that credit.
The creator chooses the name. Only a separate team check can verify a pin.

If a GIF is too large, the exporter can shrink its preview while preserving
the original signed print and frame timing. Older .ryokucard files, Classic
rulers and legacy stickers still open.
For older readers, render a still with `--front` or choose a Classic card.

Read `studio guide interactive` for playback, privacy and offline editions.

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

Advanced offers Copy and Save for a legacy identity sticker. It carries no scene. Place one sticker upright
on a design of any shape. Keep the entire sticker and its contrast intact. Use
Large if a chat will shrink it. Send just the finished picture, since the
binder stores the whole first frame, including anything around the sticker.

Friends need a version that reads stickers. Older versions read Classic.
A sticker can be copied. A print can show a team pin only when its device
signature matches a verified badge. It never grants a badge. A newly added
scene plays first. A design pack uses the classic layout
and never holds a custom QML face.
