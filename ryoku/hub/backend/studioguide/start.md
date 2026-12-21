# Designing a system card

For playable cards, run `ryoku-hub studio guide interactive`. Assistants can
follow `ryoku-hub studio guide agent` for complete command examples.

A design is a project: colours, words, effects and up to 64 layers on seven
planes of a 630 by 880 card. Everything the Card Studio window can set, these
commands can set. Answers are JSON. An open window shows a change at once, and
its Undo takes it back.

## The loop to work in

    ryoku-hub studio templates                          # something to start from
    ryoku-hub studio create --name "Night run" --template neon
    ryoku-hub studio get <id>                           # the whole project
    ryoku-hub studio set <id> card.palette.accent=#ff7a1a loop=3
    ryoku-hub studio library --search "flame"           # shapes and icons
    ryoku-hub studio add <id> icon src=game/flame plane=art2 color=accent motion=flicker
    ryoku-hub studio render <id> /tmp/art.png --plane art2   # look at a plane
    ryoku-hub studio wear <id>                          # on this machine's card

Draw a plane and look at it after every few changes; a list of numbers does
not show whether a design reads. A whole card (`studio render <id> card.png`)
shows the card's ID, your profile and system specs: open it yourself, and never
send it to an assistant or upload it. `studio schema` lists every setting with
its range.

## The planes, back to front

- `background`: the whole card, behind everything.
- `art0`, `art1`, `art2`, `art3`: the picture window in the upper half. They
  lean apart when the card tilts, by `planes.<plane>.depth`. `planes.<plane>.blend`
  is normal, screen or add; art3 starts as screen, which hides dark colours.
- `frame`: the whole card, over the picture and under the words.
- `emblem`: the round seal at the top right. Only a badge holder's card shows it.

Ryoku draws the name, readings and code over the planes, on plates that cover
the header (28, 22, 574 by 74), the window (35, 112, 560 by 390) and the bottom
block (28, 530, 574 by 332). So `background` and `frame` show only in the margins
and the thin bands between: put edge work there, and the picture in the art
planes. Those slide against each other, so keep what matters in their middle
nine tenths. A design's art takes the place of the reader's own picture.

## What makes a card look good

- Pick four colours first: `ink` for words, `plate` for the card, `accent`,
  and `rim` for edges. Write `color=accent` so a layer takes the card's own.
- One large subject in art1 or art2, something quiet behind it in art0, and
  small bits in front of it in art3.
- One or two slow motions. Everything moving at once reads as noise.
- Effects (`card.effects.foil.strength=0.4`) are finishing touches: one or two.

More: `studio guide layers`, `motion`, `qml`, `share`, `submit`, `card`.
