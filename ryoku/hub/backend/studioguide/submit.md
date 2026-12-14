# Submitting a design so friends see it

A submission goes to Ryoku's server. It is opened and redrawn on an isolated
machine, an AI check looks it over, and a person approves it or says why not. Only
then do friends see it. It needs a Ryoku account with the Creator plan, or an Ember
plan that includes Creator. A team badge does not stand in for it.

    ryoku-hub studio check <id>     # what to change, before anything is drawn
    ryoku-hub studio pack <id>      # draws and packs it; "ok": true means it fits
    ryoku-hub studio submit <id>    # packs it and opens Submit in Card Studio

`submit` sends nothing. The person whose card it is signs in, reads three
statements and confirms them: that they hold the rights, that it follows the
rules, and that it may be reviewed. **An agent must not confirm these, sign in
or send it for them.** Stop there and say what is left to do.

## What passes

Limits the server enforces:

- The pack holds pictures and colours only. QML, scripts, shaders and fonts are
  never sent; QML layers go as the pictures they draw, and a QML face is left out.
- 64 million pixels, counting every frame at 12 a second. A moving whole-card plane
  (`background`, `frame`) costs 554,400 a frame, a moving art plane 218,400, a
  moving emblem 65,536. At a 2 second loop everything may move; at 6 seconds one
  whole-card plane and one art plane, or the four art planes.
- 8 MB stored without loss, 24 files. Motion is what fills it: short loops, and
  small moving things on an otherwise empty plane, stay well under.
- At most six effects, each once. Ink on plate has a contrast of at least 4.5.
- Words: tagline 36 characters, epithet 12, badge title 12, badge kanji 4.

What the person sending it states, and the reviewer checks:

- **Rights.** Every picture, icon, font and word is their own, openly licensed, or
  used with permission. Game and film artwork, brand logos, photos found online and
  other people's cards are not. Ryoku's library is fine to use.
- **Safe for work.** No sexual content, gore, hate or harassment.

A reviewer may also turn down a design that shows someone's private details,
imitates a badge, rank or staff mark the person does not hold, makes the card
unreadable, or flashes hard.

If it comes back with changes to make, make those and submit again. The review's
answer stands: do not send the same design under another name.

## If there is no plan to submit

None of this applies. Wear it, or share a GIF: `studio guide share`.
