# Components

Every shared part in its Fluent form. Numbers are logical pixels. Colour names are WinUI's;
[palette.md](palette.md) has their values and the Ryoku role that draws each. Motion is in
[motion.md](motion.md). Sources are paths under `src/controls/dev/` in microsoft-ui-xaml
(WinUI 2.7.2); "toolkit" is the Windows Community Toolkit and "React" is Fluent UI React, both
at the commits in [sources.md](sources.md).

"Not published" means no primary source gives a number. The line then says what Ryoku does.

## Index

| Shared part | Fluent form | Section |
|---|---|---|
| Button, Plaque | Button, accent button, subtle button, hyperlink | [Button](#button) |
| IconButton, IconPlaque | subtle icon button | [Icon button](#icon-button) |
| SplitPlaque | split button | [Split button](#split-button) |
| TextField | text box, password box | [Text field](#text-field) |
| Search | auto suggest box | [Search](#search) |
| Picker | combo box | [Picker](#picker) |
| Menu | menu flyout | [Menu](#menu) |
| Popover | flyout, teaching tip | [Popover](#popover) |
| Tooltip | tooltip | [Tooltip](#tooltip) |
| Dialog | content dialog | [Dialog](#dialog) |
| Drawer | overlay drawer (React) | [Drawer](#drawer) |
| Placard | toast (React), info bar | [Placard](#placard) |
| Toggle | toggle switch, toggle button | [Toggle](#toggle) |
| check box, radio | check box, radio button | [Check box and radio](#check-box-and-radio) |
| Slider | slider | [Slider](#slider) |
| Stepper | number box | [Stepper](#stepper) |
| Segmented | segmented (toolkit) | [Segmented](#segmented) |
| Tabs | selector bar | [Tabs](#tabs) |
| Filters | tag (React), toggle button | [Filters](#filters) |
| RowList, SettingRow | list view item, settings card | [Rows](#rows) |
| Slab | card | [Card](#card) |
| Pane | content layer | [Pane](#pane) |
| Rail | compact navigation pane | [Rail](#rail) |
| NavRow | navigation view item | [Navigation row](#navigation-row) |
| Header | page header | [Header and section](#header-and-section) |
| Section | section header | [Header and section](#header-and-section) |
| Disclosure | expander, settings expander | [Disclosure](#disclosure) |
| BladeProgress | progress bar | [Progress](#progress) |
| Working | progress ring | [Working](#working) |
| ScrollRail | scroll bar | [Scroll bar](#scroll-bar) |
| FocusRing | focus visual | [Focus ring](#focus-ring) |
| ColorSwatch | color swatch (React) | [Colour swatch](#colour-swatch) |
| badge, Notch | info badge | [Badge](#badge) |
| Skeleton | skeleton (React) | [Skeleton](#skeleton) |
| Empty | no Fluent part | [Empty](#empty) |

## Button

Source: `CommonStyles/Button_themeresources.xaml`, `CommonStyles/HyperlinkButton_*`.

| Property | Value |
|---|---|
| height | 32 (derived: 5 + 6 padding, 2 border, a 19 px text line) |
| padding | 11 left, 5 top, 11 right, 6 bottom, inside a 1 px border |
| corner | 4 |
| label | 14 regular, never semibold |
| icon | 16, with 8 to the label |
| space between buttons | 8 |
| minimum width | not published; Ryoku: none, and 120 for a dialog's only button |

| State | Neutral fill, stroke, text | Accent fill, stroke, text | Subtle fill |
|---|---|---|---|
| rest | control default, elevation edge, primary | accent, accent edge, on accent | none |
| hover | control secondary, edge, primary | accent 0.9, accent edge, on accent | subtle secondary |
| pressed | control tertiary, flat ring, secondary | accent 0.8, no stroke, on accent | subtle tertiary, text secondary |
| disabled | control disabled, flat ring, disabled | accent disabled, no stroke, on accent disabled | none, disabled |

Ryoku's button kinds:

| Plaque kind | Fluent button |
|---|---|
| `gold` | accent; one in a view |
| `line`, `tonal` | neutral |
| `quiet` | subtle in a toolbar, a row or a card corner; neutral anywhere it stands alone |
| `on` | toggle button, checked: the accent recipe |
| `danger`, `dangerLine` | not published. Ryoku: a neutral button with a `jasper` label. Put the warning in a dialog |

A hyperlink is a button with the same padding, no fill at rest, accent text and subtle fills.
It has no underline in WinUI. Use it to go somewhere, never to do something.

Space and Enter press it. The press happens on release and is cancelled by leaving the button.
A busy button keeps its width, shows a 16 px ring and stays focusable.

## Icon button

| Property | Value | Source |
|---|---|---|
| size | 32 by 32 | button height; not published as its own size |
| in a title bar or navigation pane | 40 wide, 36 high | `NavigationView/NavigationView_themeresources.xaml` |
| close button on a tip | 40 by 40, icon 16 | `TeachingTip/TeachingTip_themeresources.xaml` |
| close button on an info bar | 38 by 38, icon 16 | `InfoBar/InfoBar_themeresources.xaml` |
| icon | 16 | the same |
| corner | 4 | |
| fill | none, then subtle secondary and tertiary | `SubtleButtonStyle` |

Every icon button has an accessible name and a tooltip with the same words.

## Split button

Source: `SplitButton/SplitButton_themeresources.xaml`.

| Property | Value |
|---|---|
| height | 32 |
| action half | at least 35 wide, padding 11, 6, 11, 7 |
| menu half | 35 wide, chevron 12 in text secondary |
| divider | 1, control stroke default; on-accent stroke tertiary when checked |
| corners | 4 outside, 0 where the halves meet |

One outline and one elevation edge go round both halves. Only the half under the pointer
changes its fill. Two tab stops are not needed: the whole is one stop, Space and Enter run the
action, and Alt with Down, or F4, opens the menu.

## Text field

Source: `CommonStyles/TextBox_themeresources.xaml`, `src/dxaml/xcp/dxaml/themes/generic.xaml`.

| Property | Value |
|---|---|
| minimum size | 64 wide, 32 high |
| padding | 10, 5, 6, 6 |
| corner | 4 |
| header | above, 14 regular, 8 below it |
| button inside (clear, reveal) | icon 12, margin 4 above, right and below |
| placeholder | text secondary |
| selected text | white on the accent |

| State | Fill | Ring | Bottom line |
|---|---|---|---|
| rest | control default | 1, control stroke | 1, strong stroke |
| hover | control secondary | the same | the same |
| focused | input active | 1, control stroke | 2, accent |
| disabled | control disabled | 1, control stroke | none |
| error | not published | | Ryoku: 2, `jasper`, with a message below in caption |

The bottom line follows the rounded corners: it is the ring's own gradient, not a bar laid
across the field. On focus the bottom border grows from 1 to 2 and the padding must not move.

A focused field does not also get the two focus rings. The accent line is its focus mark, for
pointer and keyboard.

The clear button appears only while the field is focused and holds text. Escape clears a
search field; in other fields it puts the old value back.

## Search

Source: `AutoSuggestBox/AutoSuggestBox_themeresources.xaml`.

| Property | Value |
|---|---|
| field | a text field, 32 high |
| search icon | 12 in the template, at the right |
| suggestion list | flyout fill, flyout stroke, depth 32 |
| corner while open | the field keeps its top corners; the list squares its top and keeps 8 below |

Ryoku puts the icon at the left, 16 px, 10 from the edge, because the Hub's search filters as
the reader types and has no button to press. Down moves into the list, Enter opens the choice,
Escape closes the list and then clears the text.

## Picker

Source: `ComboBox/ComboBox_themeresources.xaml`.

| Property | Value |
|---|---|
| field | 32 high, at least 64 wide, padding 12, 5, 0, 7 |
| chevron | 12, 14 from the right, in a 38 column, text secondary |
| fills, stroke, states | the same as a neutral button |
| list | at least 80 wide, at most 504 high and 15 items |
| list padding | 4 above and below |
| list surface | flyout fill, 1 flyout stroke, radius 8, depth 32 |
| item | padding 11, 5, 11, 7; margin 5 sideways, 2 up and down; radius 3 |
| item for touch | padding 11, 11, 11, 13 |
| chosen item | subtle secondary and the pill |
| pill | 3 by 16, radius 1.5, accent; 10 high while pressed (0.625) |
| focus | 2 px ring 4 outside the field, radius 7 |

The list opens over the field with the chosen item level with the field's text, so the pointer
is already on the current value. It is not a menu hanging below.

Up and Down change the value while closed. Alt with Down, F4, Space or Enter open it. Typing
jumps to a match. Escape closes it without a change.

## Menu

Source: `CommonStyles/MenuFlyout_themeresources.xaml`.

| Property | Value |
|---|---|
| surface | flyout fill, 1 flyout stroke, radius 8, depth 32 |
| padding | 2 above and below |
| width | 96 to 456 |
| item backplate | margin 4 sideways, 2 up and down; radius 4 |
| item padding, pointer | 11, 4, 11, 5 |
| item padding, touch | 11, 8, 11, 9 |
| space an item takes | 32 by pointer, 40 by touch (derived with a 19 px line) |
| icon | 16; text starts 28 further in when any item has one |
| check mark | 12, in its own column |
| icon and check together | text starts 56 further in |
| shortcut | caption, text secondary, right aligned, 24 from the label |
| submenu chevron | 12, text secondary, 24 from the label |
| separator | 1, divider colour, 1 above and below, the full width |

An open submenu's parent keeps the hover fill. A submenu opens beside its parent and overlaps
it by 4 (`src/dxaml/xcp/dxaml/lib/CascadingMenuHelper.h`).

Items are verbs. Put the destructive one last, after a separator. Arrow keys move and wrap,
Right and Left open and close a submenu, Escape closes one level, a letter jumps. Focus returns
to the button when the menu closes.

## Popover

Sources: `CommonStyles/FlyoutPresenter_themeresources.xaml`, `generic.xaml`,
`TeachingTip/TeachingTip_themeresources.xaml`.

| Property | Flyout | Teaching tip |
|---|---|---|
| fill | flyout fill | solid tertiary plane |
| stroke | 1, flyout stroke | 1, surface stroke |
| corner | 8 | 8 |
| padding | 16, 15, 16, 17 | 12 |
| width | 96 to 456 | 320 to 336 |
| height | 40 to 758 | 40 to 520 |
| depth | 32 | 32 |
| tail | none | 16 wide, 8 deep |
| gap to the target | 8 | the tail |
| title | body strong | body strong, then body |
| buttons | 8 apart | two equal halves, 12 above |

Use a flyout for a small task beside its button. Use a teaching tip to point at something new,
once, with a title of three to five words. Both close on Escape and on an outside click, and
give focus back.

## Tooltip

Source: `CommonStyles/ToolTip_themeresources.xaml`,
`src/dxaml/xcp/dxaml/lib/ToolTipService_Partial.cpp`.

| Property | Value |
|---|---|
| text | caption, 12 regular, text primary |
| padding | 9, 6, 9, 8, with a 1 px flyout stroke |
| corner | 4 |
| width | 320 at most, then it wraps |
| depth | 16 |
| gap | 20 from the pointer, 12 from a focused control, 44 for touch |
| delay, pointer | 800 ms: twice the system hover time of 400 |
| delay, keyboard focus | 800 ms |
| delay, the next tip within 200 ms | 400 ms |
| stays | 5 s by default, the system's message time |

The source's own table says the second pointer tip waits 1.5 times the hover time. The code
drops the fraction, so it is once, 400 ms. Ryoku follows the code. The whole library may keep
one shared delay; if it does, the Fluent value is 800.

A tip adds something. It never repeats a visible label and never holds a button.

## Dialog

Source: `CommonStyles/ContentDialog_themeresources.xaml`, docs
`develop/ui/controls/dialogs-and-flyouts/dialogs.md`.

| Property | Value |
|---|---|
| size | 320 to 548 wide, 184 to 756 high |
| corner | 8 |
| outline | 1, surface stroke |
| upper part | the lighter layer (`LayerFillColorAlt`), padding 24 |
| lower part | the solid base, padding 24, behind the buttons |
| between them | 1, card stroke |
| title | 20 semibold, 12 below it |
| text | 14 |
| buttons | 32 high, equal widths, across the whole row, 8 apart |
| a single button | the right half |
| depth | 128, over smoke |

The two-tone body is the part most often missed. The button row sits on its own darker strip.

Order, left to right: the main action, a second action, then the safe one. The safe button is
always there and always last. The default button wears the accent and answers Enter. Escape is
the safe button. Focus starts on the default button unless the content has a field, stays
inside, and returns when the dialog closes.

This is the reverse of Lithic, Material and Adwaita, where the main action is at the right.

## Drawer

WinUI has no drawer. Source: React `react-drawer`.

| Property | Value |
|---|---|
| width | 320 small, 592 medium, 940 large |
| place | full height, at the right edge for details |
| padding | 24 |
| title | 20/28 semibold |
| scrim | smoke |
| shadow | the dialog's, depth 128 |
| corner | 0 in React. Ryoku: 8 on the two free corners, because WinUI rounds its overlay pane |

Escape and a click on the scrim close it. Focus goes in and comes back.

## Placard

Windows sends a notification to the system. Inside a window WinUI has the info bar, which
stays in the page. A bar that floats and leaves by itself exists only in React, as a toast.

| Property | Toast, React | Ryoku placard |
|---|---|---|
| width | 292 | 292 to 560 |
| padding | 12 | 12 above and below, 16 sideways |
| corner | 4 | 8: it floats over the page |
| text | 14/20 semibold | 14/20 regular |
| surface | neutral background, shadow 8 | flyout fill, flyout stroke, depth 32 |
| life | 3 s, pausing under the pointer | 5 s, pausing under the pointer or focus |
| action | a link | a subtle button, such as Undo |

React's 3 s is too short to read a change and undo it, so Ryoku keeps its shared 5 s.

The **info bar** is for a state that lasts. Source: `InfoBar/InfoBar_themeresources.xaml`.

| Property | Value |
|---|---|
| size | at least 48 high, the full width of the content |
| corner, outline | 4; 1, card stroke |
| fill | by status, see [palette.md](palette.md#status) |
| icon | 16, with 16 before and 14 after it |
| title | body strong; the message follows 12 after it on one line, or below |
| action | 16 after the text; a button or a link |
| close button | 38 by 38, icon 16 |

Announce a placard politely. Announce an error at once. Never move focus to either.

## Toggle

Source: `CommonStyles/ToggleSwitch_themeresources.xaml`.

| Property | Value |
|---|---|
| track | 40 by 20, fully round |
| knob | 12 at rest, 14 on hover, 17 by 14 while pressed |
| knob inset | 4 at rest, 3 while pressed |
| travel | 20 |
| label | 12 after the track; WinUI writes On and Off |
| header | above, 4 below it |
| control width | at least 154 with its label |
| off | alt fill, 1 strong stroke, knob in text secondary |
| on | accent, no stroke, knob in on accent |
| disabled, off / on | disabled stroke and knob / disabled accent fill |

While pressed the knob grows towards the middle: its outer side stays put. The knob can be
dragged and snaps to the nearer end.

In a setting card the words On and Off are optional when the header already says what is
switched. Space toggles; Enter does nothing in WinUI. The role is switch and it reports on or
off.

A **toggle button** (`CommonStyles/ToggleButton_themeresources.xaml`) is a button off and the
accent button on. Use it in a toolbar, not for a setting.

## Check box and radio

Sources: `CommonStyles/CheckBox_themeresources.xaml`, `CommonStyles/RadioButton_*`.

| Property | Check box | Radio |
|---|---|---|
| mark | 20 by 20, radius 4 | 20, round |
| row | at least 32 high, 120 wide | the same |
| label | 8 after the mark | 8 after the mark |
| off | alt fill, 1 strong stroke | the same |
| on | accent fill, 12 px check in on accent | accent ring, dot of 12 in on accent |
| hover, on | accent 0.9 | accent 0.9, dot 14 |
| pressed, on | accent 0.8, check at part strength | accent 0.8, dot 10 |
| pressed, off | alt quarternary, weaker stroke | the same, with a dot growing to 10 |
| mixed | accent fill with a dash | none |

Radios in a group are one tab stop. Arrow keys move and choose.

## Slider

Source: `CommonStyles/Slider_themeresources.xaml`.

| Property | Value |
|---|---|
| height | 32 |
| rail | 4 high, radius 2, strong fill |
| filled part | the same, accent, 0.9 on hover, 0.8 pressed |
| thumb | 22 across: solid control fill with a 1 px elevation edge |
| dot inside the thumb | 12, drawn at 0.86 |
| tick marks | 4 high, 4 from the rail |

The thumb never changes size. Its **accent dot** does:

| State | Scale | Dot across |
|---|---|---|
| rest | 0.86 | 10.3 |
| hover | 1.167 | 14 |
| pressed | 0.71 | 8.5 |
| disabled | 1.167 | 14, in the disabled fill |

The value shows beside the slider, or in a tooltip over the thumb while dragging. A click on
the rail moves the thumb there. Arrow keys change one step, Page Up and Page Down a large step,
Home and End go to the ends.

## Stepper

Source: `NumberBox/NumberBox_themeresources.xaml`.

| Property | Value |
|---|---|
| shape | a text field with two buttons inside its right end |
| minimum width | 120 with its buttons |
| buttons | subtle, 24 high, 4 from the edges and from each other |
| room kept for them | 72, so 30 each |
| order | up, then down |
| compact form | the buttons open in a small flyout beside the field, padding 6, radius 8, depth 16 |

Not minus, value, plus in three boxes: the value is a field the reader can type in. Up and
Down step once, Page Up and Page Down ten times, the wheel steps while focused. Holding a
button repeats. A value out of range goes to the nearest end when the field is left.

## Segmented

Source: toolkit `components/Segmented`.

| Property | Value |
|---|---|
| track | alt fill, 1 control stroke, radius 4 |
| item padding | 11 sideways, 5 above, 6 below the text |
| height | 32 |
| gap between items | 1 |
| hover plate | 3 inside the track, 1 towards a neighbour |
| selected item | control fill, elevation edge, radius 4, the full track height |
| mark | 16 by 3 at the bottom, radius 1.5, accent |
| icon | 16 |
| disabled | 0.55 |

The selected segment is a raised neutral button with a short accent line, not an accent fill.
Text stays text primary in both states. While pressed, the text shrinks to 0.96 and the mark to
8 wide.

Two to five short choices. With more, or longer words, use a picker. One tab stop; arrow keys
move and choose.

## Tabs

Source: `SelectorBar/SelectorBar_themeresources.xaml`. This is the replacement for Pivot:
Microsoft's page on Pivot says it is "not recommended" for Windows 11.

| Property | Value |
|---|---|
| bar padding | 4 above and below |
| item padding | 12, 10, 12, 7 |
| space to an item's icon | 8; the icon is drawn at 0.8 |
| item height | about 40 (derived) |
| mark | 3 high, 16 wide when selected, accent, centred under the text |
| text | 14 regular; primary at rest and selected, secondary on hover, tertiary pressed |
| backplate | none |
| line under the bar | none |

Hover is a change of ink, not of fill. The bar does not reflow when there is no room; scroll
it, or use a picker. Tab reaches the bar once; arrow keys move.

Tabs for open documents are a different part, TabView: 32 high, 100 to 240 wide, text 12,
radius 8 at the top, the selected one joined to the page.

## Filters

WinUI has no chip. Two sources, by job:

| Property | Filter that turns on and off | A removable tag, React `react-tags` |
|---|---|---|
| drawn as | a toggle button | a tag |
| height | 32 | 32, 24 small |
| padding | 11 | 7, 5 small |
| corner | 4 | 4 |
| off | neutral button | neutral fill, no stroke |
| on | accent button | accent fill |
| icon | 16 | 20, 16 small |
| gap | 8 | not published; Ryoku 8 |

React also has a fully round form. Windows does not, so Ryoku uses 4. Arrow keys move along the
row; Space toggles; Delete or Backspace removes a tag.

## Rows

### A setting: settings card

Source: toolkit `components/SettingsControls/src/SettingsCard`.

| Property | Value |
|---|---|
| height | at least 68 |
| padding | 16 on all sides |
| corner, outline | 4; 1, card stroke |
| fill | card default |
| icon | 20 at most, with 2 before and 20 after it |
| title | 14 regular, text primary |
| description | 12, text secondary |
| control | right, centred, at least 120 wide |
| clickable card | a 13 px chevron, 14 after the control |
| hover, pressed | only when clickable: control secondary and the elevation edge; control tertiary and the flat ring |
| control drops below the text | at a card width of 476; 8 between them |
| icon drops | at 286 |

The title is regular weight. Only the section header above is semibold. The whole card is the
target when it opens something, and only its control is when it does not.

### A row in a list

Source: `CommonStyles/ListViewItem_themeresources.xaml`,
`src/dxaml/xcp/core/core/elements/ListViewBaseItemChrome.cpp`.

| Property | Value |
|---|---|
| height | at least 40, which is a 36 px backplate; two lines: not published, Ryoku 56 |
| padding | 16 left, 12 right |
| backplate | radius 4; 4 from the list's sides, 2 between rows |
| rest, hover, pressed | none, subtle secondary, subtle tertiary |
| selected | subtle secondary; hovered subtle tertiary |
| pill | 3 by 16, radius 1.5, accent, 4 from the left |
| pill in a tall row | the row's height less 40, at least 16 |
| pill while pressed | 6 shorter |
| check box for many | 20, radius 3 |
| disabled | the whole row at 0.3 |
| line between rows | none |

Up and Down move, Space selects, Enter opens, Home and End go to the ends, letters jump. The
list is one tab stop.

## Card

| Property | Value |
|---|---|
| fill | card default |
| outline | 1, card stroke |
| corner | 4 |
| padding | 16 |
| space between cards | 4 in settings, 12 elsewhere |
| shadow | none |

The geometry page names only app windows and things that float for 8, and WinUI's own cards and
expanders use 4. A card that is not clickable does not react to the pointer.

## Pane

The content layer. Fill layer default, 1 px card stroke along the top and left, radius 8 at the
top left only. See [layout.md](layout.md#the-window). A pane beside another pane is separated by
a 1 px divider or by space, never by a shadow.

## Rail

The navigation pane at its compact width. Source:
`NavigationView/NavigationView_themeresources.xaml`.

| Property | Value |
|---|---|
| width | 48 |
| item | 40 by 36, margin 4 sideways and 2 up and down, radius 4 |
| icon | 16, text primary in every state |
| selected | subtle secondary and the 3 by 16 pill at the left |
| menu button | 40 by 36, at the top |
| label | none; a tooltip carries it |

Windows has no rail with a label under each icon in WinUI. If a Ryoku surface needs one, keep
the 16 to 20 px icon, set the label in caption, and mark the choice with the pill at the left.
The Microsoft Store and Teams draw such rails, but no source gives their numbers.

## Navigation row

Source: the same file.

| Property | Value |
|---|---|
| height | 36, margin 4 sideways and 2 up and down, radius 4 |
| icon | 16, in a box 40 wide |
| text | 14 regular, text primary at rest, hover and selected; secondary pressed |
| rest | no fill |
| hover | subtle secondary |
| pressed | subtle tertiary |
| selected | subtle secondary |
| selected, hovered / pressed | subtle tertiary / subtle secondary |
| pill | 3 by 16, radius 2, accent, at the item's left edge |
| child item | 31 further in for each level |
| chevron of a folder | 8 glyph, at the right |
| group header | 14 semibold, 16 from the left, text secondary |
| separator | 1, divider; 3 above, 4 below |

When a folder is closed and holds the selected page, the folder shows the pill. The chevron
turns when it opens. The text and icon of the selected item do **not** take the accent.

Up and Down move, Right and Left open and close a folder, Enter or Space goes there. Mark the
selected item as the current page for a screen reader.

## Header and section

| Part | Value | Source |
|---|---|---|
| page title | 28/36 semibold, text primary | `TextBlock_themeresources.xaml` |
| place above the title | a breadcrumb: the same size, earlier steps in text secondary, 12 px chevrons | `Breadcrumb/` |
| page actions | right, level with the title, 8 apart | content basics |
| page description | 14/20, text secondary, 8 under the title | Ryoku |
| section header | 14/20 semibold; 30 above, 6 below | toolkit sample |
| section description | 12/16, text secondary | Ryoku |

No rule under a title, no number before it, no capitals. Mark both as headings at the right
level.

The breadcrumb control's own size is 14; the title-size form is how Windows Settings draws it
and is not a resource. Ryoku uses it on sub-pages only.

## Disclosure

Sources: `Expander/Expander_themeresources.xaml`, toolkit `SettingsExpander`.

| Property | Expander | Settings expander |
|---|---|---|
| header | at least 48 high, 16 left | a settings card, padding 16, 16, 4, 16 |
| chevron | 12, in a 32 by 32 button, 20 before and 8 after | the same |
| chevron fill | subtle, when the header is hovered | the same |
| content fill | card secondary | card secondary |
| content padding | 16 | rows: 58 left, 8, 44 right, 8 |
| outline | 1 all round, 1 between header and content | the same, 1 above every row |
| corner | 4; square where header and content meet | the same |

The whole header opens it, not only the chevron. The content is darker than the header in both
modes, as it sits behind it. Rows inside are ruled with the card stroke; this is the one place
Fluent rules rows.

Space and Enter toggle. It reports expanded or collapsed. A switch in the header works on its
own and does not open it.

## Progress

Source: `ProgressBar/ProgressBar_themeresources.xaml`.

| Property | Value |
|---|---|
| bar | 3 high, radius 1.5, accent |
| track | **1 high**, radius 0.5, strong stroke |
| width | not published; Ryoku: the width of its container |
| paused | warning colour |
| failed | error colour, and say why in text |
| unknown length | two bars over 2 s, no track |

The track is a thin line through the middle and the bar is three times as thick. A 3 px track
in a pale colour is the older Windows look.

Use the bar when the reader can go on working. Show a percentage or a count only when it is
true.

## Working

Source: `ProgressRing/ProgressRing_themeresources.xaml` and its Lottie source.

| Property | Value |
|---|---|
| size | 32; 16 at least; 16 in a button, 20 in a row |
| stroke | about 3 at 32, round ends |
| stroke at another size | 0.094 of the size |
| colour | accent; the ink of the button inside one |
| track | none |
| one turn | 2 s |

`ProgressRingStrokeThickness` is 4, but the animation that WinUI plays draws a 1.5 line on a
16 box, which is 3 at 32. Ryoku follows what is drawn.

Use the ring when the reader has to wait for it. Show it after one second, with a word about
what is happening.

## Scroll bar

Source: `CommonStyles/ScrollBar_themeresources.xaml`.

| Property | Thin | Wide |
|---|---|---|
| thumb | 2 across | 6 across |
| from the window edge | 3 | 3 |
| track | none | 12 wide, flyout fill, radius 6 at most |
| arrows | none | 8 px glyphs at both ends |
| thumb length | at least 30 | at least 30 |
| thumb colour | strong fill | strong fill |

Where the 2 and 6 come from: the thumb is a shape 8 then 12 wide with a 6 px transparent
outline, which covers 3 px on each side. The thin one is also moved 2 towards the edge.

It widens when the pointer reaches the bar, after 400 ms, over 167 ms. It narrows 500 ms after
the pointer leaves. It hides 2 s after scrolling stops. A touch scroll shows a 2 px mark that
cannot be dragged.

The bar lies over the content and takes no room. Keep 12 clear at the right of anything that
would sit under it. With "always show scroll bars" in the system it stays wide.

## Focus ring

Values in [design.md](design.md#focus): 2 px of ink outside, 1 px of the opposite tone inside,
3 outside the control. Both rings follow the control's corner. A text field uses its accent
line instead. Inside something that clips, such as a list, the ring moves inside the row by 1.

## Colour swatch

WinUI has only the full colour picker. Source: React `react-swatch-picker`.

| Property | Value |
|---|---|
| size | 28 medium; 20, 24 and 32 exist |
| corner | 4, 0 or fully round. Ryoku: 4 |
| outline | 1; needed when the colour is close to the plane |
| hover | 2 accent ring inside, then 1 of the opposite tone |
| pressed | 3, then 1 |
| selected | 3 accent ring inside, then 2 of the opposite tone |
| gap | not published; Ryoku 8 |

The rings are drawn inside the swatch, so the grid does not move. Add a check for readers who
cannot tell the ring's colour. Each swatch has the colour's name.

## Badge

Source: `InfoBadge/InfoBadge_themeresources.xaml`.

| Kind | Value |
|---|---|
| dot | 4 across |
| number | 16 high, at least 16 wide, text 11 regular, 4 at each side |
| icon | 16, icon 8 to 9 |
| corner | fully round |
| colour | accent with on accent; the status colours for a status |

On a navigation row it sits at the right, before the chevron. On a compact item it sits on the
icon's top right corner. 11 px is under the type ramp's minimum of 12, and the badge is the one
place Windows allows it.

Fluent has no notch. Lithic's triangle becomes this badge.

## Skeleton

WinUI has only a shimmer in the toolkit. Source: React `react-skeleton`.

| Property | Value |
|---|---|
| shape | text lines as bars, radius 4; circles for pictures |
| height | the text's own: 12, 16 or 20 |
| colour | React's stencil grey. Ryoku: `fg` at 0.06 |
| wave | a lighter band crosses in 3 s, ease in and out, without end |
| pulse | opacity 1 to 0.4 to 1 in 1 s |

Draw the layout that is coming, in the cards that will hold it, and change nothing else when it
arrives. After ten seconds say what is slow. With reduced motion it stands still.

## Empty

Not published. Ryoku's form, from the type ramp and spacing steps:

| Part | Value |
|---|---|
| place | centred in the content layer, at most 400 wide |
| icon | 48, text secondary, no frame |
| title | 20/28 semibold, 12 under the icon |
| text | 14/20, text secondary, 4 under the title |
| action | one button, 16 under the text; accent only if it is the way forward |

Say what will be here and how to start. No joke and no picture of an empty box.

## Keys in style.json

The shared library draws [`style.json`](style.json). Read on 2026-12-13, it follows this page
except in the two tables below.

### Different on purpose

| Key | Published | File | Why |
|---|---|---|---|
| `paint.cardStroke`, `menuStroke`, `dialogStroke`, `tooltipStroke` | black or grey shares | `vein` | the planes are nearly black ([palette.md](palette.md#fills-and-strokes)) |
| `paint.field`, `chip`, `key`, and `buttonTonal` in light | shares of white | `stone4`, or a `ground` pair in light | a plane role, solid on any palette |
| `type.title`, `type.group` | semibold, 600 | 500 | the library ships 400, 500 and 700, so `section`, `sentence` and `name` are 700 |
| `corner.pane` | 8 at the top left only | 8 on all | one corner a part |

### Not followed yet

| Key | Published | File |
|---|---|---|
| `paint.tooltip`, `paint.snackbar` in light | the lightest plane | `stone4`, the darkest of the planes; a `stone4\|ground` pair would do |
| `paint.sliderHandle` in light | white | `stone4` |
| `paint.navOn`, `menuOn`, `railOn` in light | 0.035 | `fg@0.06` in both modes |
| `paint.rowOn` | 0.06 dark, 0.035 light, with the accent mark | `fg@0.12` |
| `paint.progressRest`, `size.bladeTrack` | a strong stroke, 1 high | `fg3@0.5`, 3 high |
| `shadow.menu`, `shadow.tooltip` | 0.26 dark, 0.14 light | 0.2 in both |
| `shadow.dialog` | 0.37 dark, 0.19 light, plus an ambient layer | 0.28 in both, one layer |
| `size.toggleKnobPress` | 17 wide, 14 high; 14 on hover | 14, round; no change on hover |
| `size.sliderHandleWidth`, `size.sliderHandleHeight` | 22 | 20 |
| `size.scrollThumb` | 2 thin, 6 wide | 6 in both states |
| `size.rowHeight` | 68 for a setting card, 40 for a list row | 68; the list row has no key |
| `size.tooltipPaddingVertical` | 6 above, 8 below | 6 |
| `size.menuPaddingVertical` | 2 | 4 |
| `size.menuWidthMin`, `size.menuWidthMax` | 96, 456 | 220, 360 |
| `size.popoverAnchorGap`, `size.tooltipAnchorGap` | 8; 12 from a focused part, 20 from the pointer | 4, 4 |
| the focus ring | two rings, `fg` outside and the page's colour inside | one ring, `paint.focus` |
