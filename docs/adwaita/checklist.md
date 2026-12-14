# Checklist

Use this to review a surface or a shared part in Adwaita. Each item is yes or no, and a no
is a defect. Start with [Lithic's checklist](../lithic/checklist.md) for behaviour, words
and the style switch, and skip its sections on the sheet, the cuts and the tick rulers.

Look at the surface in Ryoku's colours and the wallpaper's, dark and light, at standard
and high contrast, focused and unfocused, with the keyboard, and with motion reduced.

## At first sight

- [ ] Beside a stock GNOME settings window, the two read as the same kind of thing.
- [ ] There is no dot grid, plus mark, corner cross, tick ruler, scroll marker, masthead,
  folio, colophon, barcode or hatching.
- [ ] No section, page or row carries a number.
- [ ] No corner is cut at 45 degrees, and no triangle marks anything.
- [ ] At most one button in a view is filled.

## Colour

- [ ] Every colour is a role. No value from [palette.md](palette.md) appears in the code.
- [ ] In light, the sidebar is darker than the page. In dark, it is lighter.
- [ ] The card is lighter than the page in both modes and both colour sources.
- [ ] Washes are taken from `fg`, at 0.8 of their number in light.
- [ ] A selected sidebar row is grey, not the accent.
- [ ] The accent appears only on what is on, on progress, on focus and on links.
- [ ] A destructive button is red text on a red wash, and reads at 4.5:1 or better at rest.
- [ ] The toast and the tooltip are dark in light mode and in dark mode.
- [ ] The switch's knob shows against its track on a pale wallpaper accent.

## Shape and depth

- [ ] Windows, dialogs, popovers and menus are 15, alert dialogs 18, cards 12, controls 9,
      toggles in a group 6.
- [ ] No text field, search field, tooltip or list row is a pill.
- [ ] Only the first and last row of a list have round corners.
- [ ] Joined controls are square where they meet.
- [ ] A card has its soft shadow and no border at standard contrast.
- [ ] A press changes a wash. It does not move, scale or reshape the control.

## Controls

- [ ] Buttons, fields, pickers and toggle groups are 34 tall.
- [ ] A text button has 17 at its sides and a bold label.
- [ ] A field has no outline at rest, at standard contrast.
- [ ] The switch is 46 by 26 with a 20 knob that keeps its size.
- [ ] The slider has a 4 groove, a round 20 knob and no stop marks.
- [ ] The chosen segment is a raised plate, not the accent.
- [ ] Tabs have no underline.
- [ ] Menu items are 32 tall and at least 12 from the menu's text edge.
- [ ] Every icon button has a tooltip and a name.

## Lists

- [ ] Each group has a bold heading outside its card, and 24 before the next group.
- [ ] Rows touch, are 54 or taller, and have one line between them.
- [ ] A one-line row and a two-line row are the same height.
- [ ] The row's title is regular weight, and its subtitle is smaller and dimmed.
- [ ] Clicking anywhere in a row works its control.
- [ ] A row holds one control, or two at most.
- [ ] A row lights under the pointer only if it does something.
- [ ] The content is capped at 600 and centred, unless the page needs the room.

## Windows and navigation

- [ ] The page's title is in the header bar and nowhere else.
- [ ] The header bar is flat, 47 tall and mostly empty.
- [ ] The main menu is at the end, or above the sidebar.
- [ ] Sidebar rows are 42 tall with a 16 icon, with no guide lines or markers.
- [ ] When narrow, the panes become pages with Back, or the switcher moves to the bottom.
- [ ] A dialog becomes a bottom sheet at 450 wide or 360 tall.
- [ ] An unfocused window's header and sidebar go quieter, and its content does not.

## Feedback

- [ ] One toast shows at a time, and it waits while hovered or focused.
- [ ] A lasting state uses a banner, not a toast.
- [ ] Undo is offered where it is possible, before a confirmation is.
- [ ] Cancel comes first, the action is a verb, and Enter does not delete.
- [ ] Waiting shows the spinner after about 3 seconds, with words if it is long.
- [ ] An empty page has a 128 icon, a title, a line of text and at most one pill.

## Focus and the keyboard

- [ ] The ring shows for the keyboard and not for a click, except in a field.
- [ ] It is 2 px, inside the control, or 1 outside a filled one, and nothing shifts.
- [ ] It reaches 3:1 on its plane.
- [ ] A switch row is one Tab stop and says switch, its title and its state.
- [ ] Escape closes the top surface and focus returns to what opened it.

## Motion

- [ ] Menus, popovers, dropdown lists and tooltips appear and go at once.
- [ ] A dialog scales up from 0.8, passes full size by less than 2 percent and settles.
- [ ] It closes without a bounce, in about 126 ms.
- [ ] The switch takes 100 ms and washes take 200 ms, in and out alike.
- [ ] The chosen segment, tab and row cross-fade. Nothing glides between them.
- [ ] A new page covers the old one, which stays still.
- [ ] Interrupting any of these starts from what is painted.
- [ ] With motion reduced, every change lands at once and says the same.
- [ ] Nothing asks for frames at rest.

## High contrast

- [ ] Buttons, fields, tracks, toggle groups, chosen rows and cards gain a 1 px outline.
- [ ] Lines and dimmed text are stronger.
- [ ] No size or position changes.

## Evidence

- [ ] Renders in all four colour cases, next to the stock widget where there is one.
- [ ] Sizes read from the running part, not from the style file.
- [ ] A spring's values match [the table](motion.md#the-maths) to three decimals.
