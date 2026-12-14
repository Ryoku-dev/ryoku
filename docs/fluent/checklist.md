# Checklist

Every answer must be yes. Check with the style set to Fluent, in light and in dark, on Ryoku's
colours and on a colourful wallpaper's. This list adds to the shared one in
[../lithic/checklist.md](../lithic/checklist.md), except for the sheet's ornaments, which
Fluent does not draw.

## Shape

- [ ] Every control, card and row backplate has a radius of 4.
- [ ] Every menu, flyout and dialog has a radius of 8, and every tooltip 4.
- [ ] Edges that touch are square: split button halves, an open expander, a field and its
      list.
- [ ] Only switches, slider thumbs, radios and badges are fully round. No button is a pill.
- [ ] The content layer is round at its top left corner only.

## Outline

- [ ] Every control, card and floating surface has a 1 px outline.
- [ ] The heavy edge of a neutral control is at the bottom in light mode, at the top in dark.
- [ ] The heavy edge of an accent button is at the bottom in both modes.
- [ ] The heavy edge disappears while a control is pressed.
- [ ] A text field has a stronger line at the bottom, and a 2 px accent line when focused.
- [ ] Lines stay sharp at a scale of 1.25 and 1.5.

## Colour

- [ ] No colour value is written in the surface; everything is a role with a share.
- [ ] Base, content layer and card get lighter in that order, also on the wallpaper's light
      palette.
- [ ] Selected rows and navigation items are neutral; only the pill has the accent.
- [ ] One view has at most one accent button.
- [ ] Empty switches, empty boxes and slider rails reach 3:1 on their plane.
- [ ] All text that must be read reaches 4.5:1.
- [ ] Status has an icon and a word, not only a colour.

## Depth

- [ ] Only tooltips, menus, flyouts, dialogs and placards have a shadow.
- [ ] The shadow is stronger in dark mode than in light.
- [ ] Behind a dialog the window is dimmed by black at 0.30.
- [ ] Nothing is translucent over content.

## Parts

- [ ] Buttons, fields and pickers are 32 high.
- [ ] A setting is its own card, at least 68 high, with 4 to the next one.
- [ ] The switch is 40 by 20 and its knob grows on hover and stretches on press.
- [ ] The slider thumb keeps its size and its accent dot changes.
- [ ] A segmented choice is a raised neutral button with a mark, not an accent fill.
- [ ] Tabs have a short 3 px mark under the text and no line across the bar.
- [ ] A picker opens over its field with the current item level with it.
- [ ] A dialog has two tones, its safe button last at the right, and its buttons equally wide.
- [ ] The progress bar is 3 high on a 1 px track.
- [ ] The scroll bar is 2 wide and grows to 6 under the pointer.

## Type and space

- [ ] Text sizes are 12, 14, 18, 20, 28, 40 or 68. Only a number in a badge is 11.
- [ ] Weights are regular and semibold.
- [ ] Everything is in sentence case, titles and section headers too.
- [ ] Gaps are 4, 8, 12, 16, 24 or 56.
- [ ] Every target is at least 32 high, and 40 by 40 where touch matters.

## States and keyboard

- [ ] Everything that can be clicked shows hover, and nothing else does.
- [ ] In light mode a pressed neutral button gets fainter, not darker.
- [ ] Keyboard focus shows two rings, on every plane and on the accent. A click shows none.
- [ ] Segments, tabs, radios and lists are one tab stop, with arrow keys inside.
- [ ] Escape closes the top surface and focus returns to what opened it.

## Motion

- [ ] No movement inside a control is longer than 250 ms, apart from the navigation pill.
- [ ] Closing is never slower than opening.
- [ ] Nothing overshoots or bounces.
- [ ] A menu unrolls from its button and does not fade in. It fades out.
- [ ] A dialog settles from 1.05 down to 1.
- [ ] A fast second choice never queues behind the first.
- [ ] With reduced motion everything is in place at once, and progress still says so in words.

## What must be gone

- [ ] No chamfer, notch, tick ruler, registration mark, hatching or barcode.
- [ ] No page, section or folder numbers, and no kanji gloss.
- [ ] No progress blade, waiting seal or liquid mark.
- [ ] No ruled rows outside an expander.
- [ ] Nothing the reader needed disappeared with them.

## Windows

- [ ] The surface works at 320, 640, 1007 and 1280 wide.
- [ ] The navigation collapses at 1007 and hides at 640.
- [ ] A setting's control drops below its text when its card is 476 wide or less.
- [ ] Switching the style away and back, with the window open, changes everything at once.
