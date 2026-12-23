# Checklist

Use this to review a surface that claims to speak the Ryoku UI language: a
new app, a new page, a port of an existing screen. The Hub
(`ryoku/hub/quickshell/`) is the reference; put the surface beside the
`media/hub-*.png` renders and beside the Hub itself. Every "no" is a defect.
The words are defined in [design.md](design.md#2-vocabulary).

Go through the ten lines at the end of [look.md](look.md#yes-or-no) first. A
surface that fails one of them does not look like Lithic, whatever else it does.

Capture the surface in each of the four styles; in Ryoku's colours and the
wallpaper's (on a colourful wallpaper); in dark and in light; at Contrast
standard and high and with Tint off and on; with the Japanese gloss on and
off; with reduced motion on and off; focused and unfocused.
[working.md](working.md#render-the-hub-privately) shows how to render
without touching the reader's screen.

## Styles and colours

The rule is [styles.md](styles.md).

- [ ] The surface draws in Lithic, Material, Adwaita and Fluent from
      `theme.design`, and reshapes at once when it changes.
- [ ] It wears Ryoku's colours by default and the wallpaper's when
      `theme.colours` says so, and changes at once.
- [ ] On Ryoku's colours nothing of the wallpaper shows, even while a
      wallpaper palette exists.
- [ ] Switching the style never changes which colours you chose, only the role
      each part wears; switching the colours never changes the shapes.
- [ ] No surface sets a radius or a colour value, or names a style: it names a
      part ([styles.md](styles.md#what-an-app-names)).
- [ ] Dark and light both work in both colour sources and follow the
      desktop's mode (Dark, Light, Automatic, Sun).
- [ ] It has no style or colour picker of its own; at most it links to
      Settings › Style.
- [ ] It reloads its look when `shell.json`, `theme.json`, `colors.json` or
      `matugen.json` changes, as the Hub does (`ShellBody.qml:52-78`).

## Colour

- [ ] Every colour is a role read from `Lithic`; no colour value appears in
      chrome code. Values live in `tokens.json` only.
- [ ] Planes come from `Lithic.planes()`. In Lithic the sidebar (or its
      equivalent) is `ground`, the page `stone2`, a card `slab` and a control
      on it `field`; the page and its cards carry the style's fine line.
- [ ] The sidebar and the page are never the same tone, and no view is one flat
      tone.
- [ ] The open place, view, tab or chip stands on `field` with its icon in `sel`; a
      picked row, file or tile is `container` with `containerInk`. No white, black or
      solid accent under either.
- [ ] Text reads `fg2` for working text, `fg3` for faint notes and `fg` for
      titles, values and the selected or hovered.
- [ ] The accent (`sel`) marks place only: the current item's numeral, mark
      and gloss, its branch tick, the scroll marker, the section being read,
      lit counts; and the fills the library gives it (toggle on, slider,
      progress).
- [ ] Gold fills one consequential action per view. Line plaques carry
      `goldInk`. Gold marks elsewhere are only those the Hub uses: Home's
      motto tick and carved word, card and binder rarity.
- [ ] States use their minerals with a word: jade alive, lapis becoming,
      amber needs you, jasper failed; errors are `jasper` detail text.
- [ ] Hover and press washes are alphas of `fg` from `Tone` or the library;
      disabled controls draw at `Lithic.disabledOpacity`.
- [ ] Text, hairlines and controls read in both colour sources, dark and
      light, including when selected, hovered, pressed or focused. Read
      contrast against the actual composite, not only the base roles
      ([palette.md](palette.md#contrast-targets)).
- [ ] In grayscale the reading plane, the boundaries between panes and
      the primary action are still easy to find. Large surfaces stay quiet
      in colour, with chroma on selection, action and states.

## Shape

- [ ] Every plane and control is drawn with the library's cut (`CutRect`,
      `Plaque`, `Slab`, ...); no `radius` is set by hand. In Lithic there is
      no rounded corner and no pill.
- [ ] A part takes its corner from `style.json` by name. A shape with no part
      names a cut from the scale, and `CutRect` or `kit.Fill` fits it.
- [ ] No corner shows a kink: one 45 degree face with its two shoulders, from
      the library's outline. A corner that slants already is not cut again.
- [ ] Cuts are 14 for a page, dialog or menu, 8 for a card, tile or row, 4 for
      a button, field or tab, 3 for a chip or small button.
- [ ] A press deepens a plaque's cut from 4 to 6 (small: 3 to 5) and sinks its
      content 1 px.
- [ ] Inset cuts follow the outer contour rather than competing with it.
- [ ] Hairlines are 1 px, inside the outline: between rows, section rules,
      around a field and what floats. Not around a pane or a card.
- [ ] A quiet plaque shows no edge or fill at rest.
- [ ] No lit top edge on a plaque or plane; no vertical accent bar on the
      left of a selected option.
- [ ] No shadow on a plane, plaque, slab or dialog (the Hub's only shadows
      are the peek's hard offset and the card seal's); no gradient or inset
      well; no glow but the one under a lifted picture (`Lift`) and the light
      in a page's outline (`EdgeLight`); no blur in the chrome.
- [ ] Round marks are only where the Hub has them: section nodes and an
      Updates-style ready dot.
- [ ] Shine is restrained: any foil is smooth, never dotted; dither belongs
      to plates and art, not to shine.
- [ ] The logo is the current mark (`ryoku/assets/brand/logo-mark-v2.png`,
      drawn by `RyokuMark`, `library/qml/Lithic/RyokuMark.qml`), never the old one.

## Type

- [ ] Only Geologica and Martian Mono render, from the library's bundled
      faces; icons are Material Symbols Sharp.
- [ ] Text uses the library's type roles at their sizes; page titles are
      `sentence` at 32 / 40, section titles `section`, row titles `row`,
      details `detail` in `fg2`.
- [ ] One line per view uses `name`, if any.
- [ ] Martian Mono carries data, numbering and running heads; Geologica
      carries everything a person reads.
- [ ] Spaced capitals appear only on running lines the Hub sets that way
      (folder names, sidebar title, masthead, spec-strip labels, summaries,
      card heads) and come from `font.capitalization` with the Hub's
      tracking; the strings themselves are sentence case.
- [ ] Indexes and counts are mono and zero-padded; live figures use tabular
      figures.
- [ ] Selection is marked by DemiBold where the Hub does (the selected leaf,
      the section being read).

## Gloss

- [ ] Every kanji gloss is gated on `UiPreferences.showJapaneseGloss` and
      disappears cleanly when it is off.
- [ ] Each gloss is the real word, taken from or added to
      `registry/registry.js`, set after its Latin name, smaller and fainter
      ([design.md](design.md#kanji-gloss)).
- [ ] Only seals (力, a badge's role kanji) stay when glosses are off.

## The sheet

For a surface with pages of settings or facts:

- [ ] A masthead runs over the page with the `§` number, the place in
      spaced capitals, its gloss and facts, over a tick ruler with a scroll
      marker.
- [ ] Everything listed is numbered: `00` home, `01` onward for groups,
      `01.3` for pages, `01 / 08` for sections.
- [ ] The page head has a title, a lead in `fg2`, and a spec strip of
      zero-padded counts; a live preview or a dithered plate sits at its
      right when there is room.
- [ ] Sections are ruled heads with their ordinal, over slabs of setting
      rows 13 apart with a hairline between.
- [ ] The column is centred and at most 960 wide; there is no section index
      on the page (sections hang in the navigation, as the section outline).
- [ ] The registration sheet lies under the page and the colophon closes it.
- [ ] A changed row shows "Changed" and a quiet reset plaque.

## Space and layout

- [ ] Gaps come from 4, 8, 13, 21, 34, 55; only frame offsets copied from
      the Hub sit outside the run.
- [ ] The window is a desktop window, not phone-shaped.
- [ ] Setting rows are at least 44 tall with the control right-aligned, at
      most 320 wide, 21 from the text; text wraps and never elides.
- [ ] Plaques are small (32) unless the view needs a normal one (40).
- [ ] Controls fit their labels and values. Slabs group related content,
      and list actions sit by the heading or row they affect.
- [ ] Adjacent panes align at their headers and have a visible join. A
      secondary inspector opens beside primary work when there is room
      and has a labeled route when it occupies the detail pane.
- [ ] At the normal window size and the narrow breakpoint, the reading
      order works with short, long and empty content. A one-pane list and
      detail layout keeps its selection and has a labeled way back.
      See [Compact desktop layouts](layout.md#compact-desktop-layouts).
- [ ] Dialogs are `stone4`, cut 14, on the scrim. The standard dialog starts
      at 520 wide with 34 padding. Escape or a press outside dismisses it.
      Any open overlay closes when the surface navigates away.
- [ ] A short dialog fits its contents. The actions stay together and in
      view with wrapped labels, validation errors, or a scrolling body.
      See [Compact dialogs](components.md#dialogs-and-confirms).
- [ ] An overview presents its live data with engraved charts, as Home's
      readings do.

## Components and behaviour

- [ ] Almost every action is a quiet plaque; one gold per view; `kind` is
      set on every plaque (the library's default is gold).
- [ ] Danger confirms use the `danger` tier with Cancel quiet; a typed name
      or a countdown where the Hub uses one.
- [ ] A change applies when it is made: no Save button, no action bar.
- [ ] Every change raises a placard with Undo that drains over 5 s and
      pauses on hover or focus; at most three stack; a drag or a held key
      updates its own placard. Ctrl+Z undoes.
- [ ] No tooltips: explanations come from a peek on rest or an info button's
      popover.
- [ ] Long work shows nothing for the first second, then `Working` with a
      word, then a `BladeProgress` with Cancel past 10 s.
- [ ] Segmented controls hold 2 to 5 options and also serve as tabs.
- [ ] Search opens on `/`, Ctrl+K or Ctrl+F; results are grouped by page,
      the matched words underlined, with a "Category › Page › Section" crumb;
      no results offer nearby pages.
- [ ] Settings opens one page at a time, with common controls visible and
      only secondary rows folded. Routine actions are not hover-only.
- [ ] Tab reaches every control; keyboard focus shows the focus ring (or a
      1 px `fg2` stroke on Hub-drawn rows), pointer focus does not.
- [ ] An open dialog takes Escape first; otherwise Escape and Alt+Left step
      back one level at a time: search results, the search field, a
      sub-view, the page, Home, then the window (`Hub.qml:460-461`).
- [ ] A modal takes focus, keeps background controls out of the tab order,
      and returns focus to its opener when dismissed.
- [ ] Polling and sampling run only for what is on screen and stop when it
      is hidden.

## Motion

See [Choosing motion](motion.md#choosing-motion) and the Hub's tokens below it.

- [ ] What changes place or size runs on the big spring (`curveMove`, 400);
      marks, knobs, icons and lifts on the small one (`curveMark`, 300); colour
      and opacity on `curveTint`, with no overshoot.
- [ ] Hover is 130, press 80, an unfold 400, rows 24 apart.
- [ ] The mark behind the chosen row slides front first and closes up as it
      lands (`LiquidMark`).
- [ ] A tile or picture card lifts 4 px, its picture zooms, and a press shrinks
      it to .97 (`Lift`). An icon in a button grows to 1.1 and shrinks to .86.
- [ ] The page pane's outline lights near the pointer and goes out after it
      (`Pane { kind: "work" }`, or `lit: true`).
- [ ] Pointer follow never moves the native cursor or changes hit targets.
      Ordinary hover has no per-pointer layout work or continuous redraw.
- [ ] Page changes keep the frame and index still. The Hub's page sheet
      rises 14 px; its first five sections reveal 24 ms apart, once.
- [ ] Reversing a move mid-flight starts from where it is. Rapid input
      neither queues animation nor delays the value change.
- [ ] At rest, motion runs only inside the Ambient gate: the window is
      focused and motion is allowed. Unfocused, nothing ticks, scans or
      samples, and between beats no frames are drawn
      ([design.md](design.md#what-may-move-at-rest)).
- [ ] Every loop is finite or bound to live work: a pulse that rests, a
      progress sweep only while the job runs.
- [ ] Reduced motion makes every transition instant and turns Ambient off.

## Copy

The rules are [copy.md](copy.md).

- [ ] Sentence case in every string; capitals only through the font.
- [ ] Plain words addressed to you; no em-dash, no exclamation mark, no
      emoji, no mention of AI or design tools.
- [ ] Leads, notes, dialog text and errors end with a period; row details,
      titles and plaques do not.
- [ ] Plaques say their verb; a confirm's verb repeats its question; no
      "OK" or "Yes".
- [ ] Errors say what happened and what to do next.
- [ ] Every change has a notice ("%1 changed" or its own) with Undo.
- [ ] Separators are the Hub's: › in crumbs, / in the masthead, · in
      summaries, ・ between kanji.
- [ ] Every string goes through `I18n.tr`.

## Review artefacts

Attach to the review: captures of the surface in the four styles, in both
colour sources, dark and light, at Contrast high and with Tint on, with the
gloss off, and beside the matching `media/hub-*.png`; the output of the
palette hookup check ([palette.md](palette.md#8-verifying-the-hookup)); a
note that an unfocused window draws no frames; and a note of any item above
that was deliberately not met and why.

For a changed interaction, attach a short capture showing idle, input,
settled and reduced-motion states. A recording explains the movement; it
does not prove latency or frame pacing.
