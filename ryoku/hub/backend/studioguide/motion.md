# Motion

Every motion repeats in the project's `loop` (1 to 6 seconds) without a jump.
A layer takes up to three:

    studio update <id> <layer> motion=spin
    studio update <id> <layer> motion=bob:0.5:2:0.25,pulse:0.3
    studio update <id> <layer> motion=none

That is `preset:amount:speed:phase`: amount 0 to 2, speed 1 to 4 whole turns a
loop, phase 0 to 1 to start layers apart. Presets: spin and sway turn; pulse
grows; bob, drift, orbit, bounce and float move; wobble slants; flicker, blink
and shimmer fade.

Moving pictures play over the same loop. `studio library --animated` lists icons
that come with a motion.

Card effects run over the finished picture: foil, sweep, diamond, hexgrid,
circuit, scan, glitch, embers and aurora.

    studio set <id> card.effects.aurora.strength=0.5 card.effects.aurora.speed=0.2
    studio unset <id> card.effects.aurora

On this machine motion costs nothing but drawing. For a submission every frame
of a moving plane counts: see `studio guide submit`. Render a moment with
`studio render <id> out.png --at 1.5`, or the whole loop with `out.gif`.
