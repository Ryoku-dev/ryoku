# Showing it to people

Wear a project locally with `ryoku-hub studio wear ID`. Remove it with
`ryoku-hub studio unwear`. Nothing is sent by either command.

## Two ways to share

Open **Share** in Design or on **Your card**. It draws the very file your friends
get, so what you see there is what Copy and Save hand over.

- **Show it** makes one picture for a chat, a **Moving GIF** or a **Still PNG**. A
  Free canvas design plays in your friend's Binder from that same picture.
- **Trade the design** makes the card itself: a sealed `.ryocard` file and the key
  that opens it. Your friend can put the design on their own card and change their
  copy. Their copies keep saying "Design by" and your name, and a copy passed on says
  who it came from too.

Neither needs an account or an upload. Both carry your name. A picture carries your
PC's specs too.

## Trade a design

Choose **Trade the design**, then **Copy both files** and paste them into the chat, or
**Save both files** and send them. The card holds every layer and picture, the motion, the
song and the video. Whoever has both files can open it, so send them only to people
you want to have it.

Your friend drops both files anywhere in Card Studio, or opens the `.ryocard` with a
double click. If the key is missing the window asks for it. **Key as text** under **Other
files** helps in a chat that shrinks pictures. They read a warning and the checks, wait five
seconds and hold the button. The card then stands in their **Binder** with **Use on
my card** and **Open a copy in Design**.

A card with QML of its own travels as a program, not as a design. It plays in a locked
box in its own window and never goes on another person's card.

    ryoku-hub studio card-file <id> card.ryocard   # answers {"path","qr","checks","program","design","by","from"}

The answer lists the same checks the other person will see. A failed check writes
no file. A warning, such as a risky word in the code, does not stop you. The
other person sees it in red before adding the card. Treat the `qr` text like a
key: whoever has it and the file can open the card.

## Pictures for a chat

A Free canvas picture carries the playable scene, your card identity, profile and
machine specs, and the saved 5-60 second clip from **Design → Music**. Use **Remove
clip** before sharing if you want a silent copy. Chat previews are silent. Your friend
opens the original in Binder and chooses **Play music**. Only signed Free canvas PNGs
and GIFs carry music. Classic, legacy and editable copies omit it.

    ryoku-hub studio render <id> card.png
    ryoku-hub studio render <id> card.gif
    ryoku-hub studio render <id> card.png --code 0.035,0.975

The code can sit in another corner of the picture you send: choose it under **Code**, or
pass its middle as `--code X,Y` from 0 to 1. The design keeps its own place for it. **None**
(`--code none`) leaves it off for a picture you post anywhere: it shows and carries nothing of
the card, so a Binder cannot take it.

Send the original attachment. Your friend drops the file on Card Studio, or uses **Add a
card** or **Paste** in Binder. Screenshots, cropped stickers, extracted GIF frames and
converted previews fail the original-file check. Keep the attachment intact.

Look for the 力 in the middle of the Ryoku sticker on new playable files.
Binder checks the signature and credits the original display name. An unchanged
forward keeps that credit. The creator chooses the name. Only a separate team check
can verify a pin.

If a GIF is too large, the exporter can shrink its preview while preserving
the original signed print and frame timing. Older .ryokucard files, Classic
rulers and legacy stickers still open.
For older readers, render a still with `--front` or choose a Classic card.

Read `studio guide interactive` for playback, privacy and offline editions.

## Video cards

Choose **Video** in Design, select a local clip up to 60 seconds, pause on a cover
frame and save. **Share** then makes one PNG: the still thumbnail and the signed
playback file. Send it as a file. In Binder your friend presses **Play video**.
The video travels with its own sound, your profile and machine specs.
Anyone with the attachment can play it offline. A forwarded original keeps
the creator credit. Screenshots and recompressed previews lose the clip.
A video card is never a GIF, and it can be traded like any other design. Remove the
video to get back to the layers.

## A backup or another PC

**Design → More → Save a backup…** saves a `.ryokuproject` with every layer and
picture, hidden layers and cropped areas too, without the song or the video. Open it
with a double click or **Create → Open a file** and it becomes a separate design. The
size limit is 32 MiB and projects with QML are excluded.

    ryoku-hub studio export-project <id> draft.ryokuproject
    ryoku-hub studio import-project draft.ryokuproject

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

**Other files → Sticker only** copies or saves the code alone. It carries no scene. Place one sticker upright
on a design of any shape. Keep the entire sticker and its contrast intact. Use
Large if a chat will shrink it. Send just the finished picture, since the
binder stores the whole first frame, including anything around the sticker.

Friends need a version that reads stickers. Older versions read Classic.
A sticker can be copied. A print can show a team pin only when its device
signature matches a verified badge. It never grants a badge. A newly added
scene plays first. A design pack uses the classic layout
and never holds a custom QML face.
