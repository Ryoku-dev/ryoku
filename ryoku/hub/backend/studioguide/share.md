# Showing it to people

- **Your own card**: `studio wear <id>`. Live, at once, with no limits. Nothing
  is sent. `studio unwear` takes it off.
- **A picture or a GIF**: `studio render <id> card.png` or `card.gif`. Post it
  anywhere. The GIF plays wherever GIFs play.
- **A friend's binder**: a friend can add that picture or GIF to their binder in
  Ryoku. It reads the card's code from it and keeps a still picture: a GIF does
  not move in someone else's binder, and it does not update when you change the
  design.
- **A card that moves and updates for friends** goes through review first:
  `studio guide submit`. Only a submission that was approved does this.

Tell the person whose card it is which of these they are getting. Someone who
only wants it on their own machine needs none of the submission's rules.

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
A sticker can be copied. Only the signed record vouches for a card, and a
shared picture never grants a badge. When a signed record exists, open the
card and choose Show shared picture to view the print. Review still uses
the classic layout and never sends a custom QML face.
