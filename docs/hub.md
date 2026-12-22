# Ryoku Settings

Ryoku Settings is the desktop's settings app: one floating window that opens
on Home, the reader's profile plate, with a sidebar that holds the whole of
Settings as a folder tree, and a search over every page and row. The
product is "Ryoku Settings"; the code, the binary, the package and the config
directory keep the internal name `hub`. This guide is how it is built and how to
extend it.

| Path | What it holds |
|---|---|
| `ryoku/hub/quickshell/shell.qml` | the entry point `qs -c hub` loads: the root-only pragma and a loader for `ShellBody.qml` |
| `ryoku/hub/quickshell/ShellBody.qml` | the `FloatingWindow`, the palette watchers and the IPC targets |
| `ryoku/hub/quickshell/Hub.qml` | the frame: sidebar, page pane, search, navigation, notices |
| `ryoku/hub/quickshell/registry/` | `registry.js` (categories, pages, their glyphs, aliases, hand-offs, Needs you probes), `summaries.js` (each page's live line, shown when the tree peeks into it), `provider-map.js` (where window-manager rows go) |
| `ryoku/hub/quickshell/schema/` | one `<page-id>.js` per page: its sections and rows; `index.js` lists them for search |
| `ryoku/hub/quickshell/pages/` | one `<Name>.qml` per page, loaded into the page pane |
| `ryoku/hub/quickshell/components/` | the shared parts (`SettingsPage`, `PageHeader`, `RowControl`, `Home`, `SearchDoor`, `SearchResults`, `DesignShelf`, ...), the sidebar in `nav/`, the pages' live previews in `previews/`, and one `<page-id>/` folder per page for that page's own parts and stores |
| `ryoku/hub/quickshell/Singletons/` | `Changes` (the write path), `Settings` (the shell settings), `Tone` (its surfaces and motion), `Ambient` (life at rest), `ProviderSchema`, `Attention`, `Live`, `Host` |
| `ryoku/hub/backend/` | `ryoku-hub`, the Go program the pages call for anything outside the shell daemon |

The UI is drawn with the Lithic QML library (`docs/lithic/library/qml/Lithic`,
see `docs/lithic/`) and reads the shared singletons in `Ryoku.Ui.Singletons`
(`I18n`, `Bus`, `ShellSettings`, `Spawn`). It holds no palette of its own, and
reduce motion follows the desktop's `theme.motion.reduce` setting.

### Design and colours

Settings wears the desktop's look, set on the **Style** page (Appearance) and
kept in the shell settings, so every Ryoku surface wears it too:

- **Design** (`theme.design`): Lithic, Material, Adwaita or Fluent. Four tiles
  show each design's shapes in small (`components/style/StyleChoice.qml`);
  resting on one shows it below in a piece of Settings at its real size, made of
  real controls under a glass that keeps the pointer off, so it reads as the
  picture its caption names (`StylePreview.qml`, inside a Lithic `DesignScope`
  so every `CutRect` in it draws that design). The preview stays on the last
  design rested on until one is chosen. Lithic cuts its corners and draws every
  plane by its hairline on one paper; Material lifts the page and its cards in
  steps, Adwaita sets the sidebar apart, Fluent outlines layered planes
  (`Lithic.planes()`, which `Singletons/Tone.qml` reads). The rule every app
  meets is `docs/lithic/styles.md`.
- **Colours** (`theme.colours`): Ryoku's own signature or the desktop's
  palette (the wallpaper's, or a fixed scheme). A separate choice:
  changing the design keeps the colours and changes which role a part wears.
- **Light or dark**: the desktop's, ryogami's `theme.mode` (Dark, Light,
  Automatic from the wallpaper, Sun from the time of day), set through
  `ryogami settings`. Ryoku's colours take it too.
- **Contrast** and, for Lithic on the wallpaper's colours, **Tint**
  (`theme.contrast`, `theme.tint`).

The Lithic library reads all of it from the files (docs/lithic/palette.md §2a)
and `ShellBody.qml` reloads it whenever `shell.json`, `theme.json`,
`matugen.json` or the generated `colors.json` changes. A `LITHIC_MODE` in the
environment (a gallery or test run) wins over the colours, and `LITHIC_DESIGN`
over the design. `ryoku/ui` Tokens rounds the shell's own surfaces with the
design. Settings once had colours of its own (`hub.colours`, `hub.contrast`,
`hub.tint`, under Customise on Home); `ryoku doctor` carries them into these.

## Ryoku Account

**Paused.** `accountPaused` in `registry/registry.js` is true: the account page, its
search hits, its number and every prompt to sign in or get Ember are hidden unless
this computer already holds a sign-in (`ryoku-hub account local`, a keyring read with
no network call). A signed-in computer keeps the page without the plan and sign-in
prompts, and `ryoku-hub account ember` still answers. Set the switch to false to
bring the rest of this section back.

**Ryoku Account** is the line under Home in the sidebar (`pages/RyokuAccount.qml`,
`schema/ryoku-account.js`), the way a system's own account leads its settings. It
says what the account is for and opens the website (`https://ai.ryoku.dev`) for
the rest:

- **Your account**: the username signed in (never the email address), or Sign
  in. Signing in opens the system browser on a code; the page polls for the
  approval only while it shows. The `ra_` account ID stays hidden behind Show
  ID, so a screenshot does not hand it to someone who would quote it to
  support as theirs; it grants nothing on its own.
- **Live cards**: your system card kept online and shown on friends' desktops,
  live and animated. Only the sharer needs an account; card updates come with Ryoku Ember, $5 a month or $48 a year
  before tax, sold through Link (Get Creator opens the website's Cards page).
  Ryoku team members get it included: while a linked computer holds an active
  team badge, Creator reads Included with your team badge and offers no
  purchase. **This computer** links this computer's card in one click once
  Creator is active, or at once on a computer with its own team badge (the link
  is what turns team Creator on; until then Creator reads Included once this
  computer is linked), and the account and online-card terms are accepted on
  the website. Without either it reads Needs Creator, since a link only shows
  the card live while Creator is active. Unlink asks first.
- **Ryoku Ember**: a proposed subscription that would include Creator. It is
  not available yet; existing Creator subscriptions stay unchanged. The
  account service remains at `https://ai.ryoku.dev`.

Settings signs in to Ryoku's own account service, `https://ai.ryoku.dev`;
`RYOKU_ACCOUNTS_URL` points it at another one, such as a local test server. While
signed out, **This computer** reads Sign in to link. Link asks the service for a
challenge bound to this account, card and origin, and signs it with the exact
`LINK <cardID>` confirmation the service discloses; the private seed never
leaves the computer, and unlinking leaves offline cards alone.

The card studio's **Submit** tab sends a design or picture for online review under
the account, and leads to the Ryoku Account page while signed out. The offline
picture and design tools stay independent of it.

Submissions start with a local design folder or ZIP, or a PNG, JPEG, GIF or WebP.
The local sandbox checks every asset before a preview is shown, then the separate
rights, policy and review confirmations authorize a detached signature over the
original archive hash, complete inventory, current policy version and fresh nonce.
The signature asserts assent and exact bytes, not proof that a local check happened.
The job UUID and service state stay visible, with immutable upload retry and cancel
for eligible jobs, and queued or awaiting signature never means approved

Selecting an approved publication does not enable live-card sync, and the existing
sharing toggle stays off by default. Publication still needs current entitlement,
independent technical inspection and authorized review, not just a local preview

The native commands all start with `ryoku-hub account`:

```text
status | signin | poll | cancel | signout | website
link
link <displayed challengeID> "LINK <cardID>"
unlink <displayed accountID> <displayed cardID>
submission prepare <design|hero> <path>
submission submit <displayed nonce> <displayed originalSha> rights policy review
submission <upload|status|cancel|select> <displayed job UUID>
submission clear
```

They need an unlocked Secret Service keyring and `secret-tool`, keep bearer and
refresh tokens out of QML, argv and local state files, and use a cross-process lock
for rotating refresh tokens rather than adding an account daemon

Each configured server needs its derived `ryoku-server-<origin hash>` scope created
and assigned to the public device-grant OAuth application in Clerk's dashboard.
Unknown scopes are refused, not replaced with an unscoped sign-in. Account, Clerk,
the Gate bridge and its inspection/restricted approval keys must be configured
separately before submissions can run, and these private-test sources do not
authorize a public launch or live billing

## Independent applications

On Arch and CachyOS, open **Apps → Ryoku apps** to install,
update or remove [Ryoni](https://github.com/Ryoku-dev/ryoni). The launcher
entry opens Ryoni, where you manage bots, providers and permissions.
**Super+K → Bots** shares its conversations, drafts and tasks.

## How it opens

Everything opens Settings through the shell daemon, which keeps one instance.

- `Super+,` runs `ryoku-shell hub open` on every compositor. The bind can move
  to another chord but cannot be switched off. The launcher action, the desktop
  menus, the bar's quick actions and `ryoku-hub.desktop`
  (`Exec=ryoku-shell hub open`) do the same.
- `ryoku-shell hub open [<page>[/<row>]]` raises a running Settings and points
  it at the page, or starts one (`flock -n -o /tmp/ryoku-hub.lock qs -c hub`,
  or `qs -p` on the checkout on a dev box) with the page in `RYOKU_HUB_START`,
  so it opens there without building Home first. A page gated on what the
  desktop supports waits for the settings frame, up to 3 s, and lands on Home
  when it is not offered. `ryoku-shell hub open users <profile-id>` opens Users on one
  account profile, and `ryoku-shell hub close` asks it to quit. The verb lives
  in `ryoku/shell/ipc/control.go`.
- A few retired ids (`widgets`, `stage`, `visualizer` and their old
  `desktop-scene` forms) open the Stage Editor instead, since those settings
  moved there.

`ShellBody.qml` serves three IPC targets:

| Target | Function | Does |
|---|---|---|
| `nav` | `open(section)` | navigates to a page id, alias or `page/row` |
| `nav` | `section()` | returns the open page id, `""` on Home |
| `users` | `fromProfile(id)` | opens Users on an account profile |
| `hub` | `close()` | flushes pending writes and quits |

A deep link is a page id (`window-style`), an alias (`windowrules`), or either
with a row id after a slash (`performance/low-power`). `Registry.resolve()`
lowercases it and drops the row part; the `aliases` table in `registry.js` maps
old section names and retired page ids to the page that owns them now, so links
from older code and docs still land. An unknown id, or a page the running
window manager does not offer, lands on Home. A row id that is hidden by its
`when` condition lands on the row it depends on, and a row inside **More
options** opens the fold first.

Settings remembers the last page with `ryoku-hub config set section <id>`
(`~/.config/ryoku/hub.toml`), and Home offers "Continue in" that page.

Settings answers `nav`, `users` and `hub` on the bus (`ryoku-shell hub open
<page>`) and, under the same names, on Quickshell's own IPC, so `qs ipc call nav
open <page>` drives one instance directly. An instance run from a checkout
registers on the bus too, so run it with the installed Settings closed, or in a
sandbox whose bus is a relay. Any instance started from outside
`~/.config/quickshell` reloads QML files as you save them.

### What a start costs

`shell.qml` holds only what Quickshell reads from the root file and loads
`ShellBody.qml` by file URL, because Qt's disk cache skips `qs:` URLs and
everything imported relative to them. From the second start on, every unit but
`shell.qml` loads from that cache. Home reads its facts cheaply: the distro,
the first graphics card, the battery, the active displays, the host and user
names, the time up and the memory from one small `sh` read in
`Singletons/SysInfo.qml`. Its four readings come from `Singletons/LiveStats.qml`,
one small read of `/proc` every 3 s while Home is on screen and the window has
the focus, every 15 s while it does not, and never once Home is left.
`ryoku-sysinfo` and `ryoku-profile-stats` run only when
About calls `SysInfo.load()`. The provider schema is read once a page or search
needs it, the search index is built the first time search is used, and the
confirmation dialog and Home's editor are created the first time they are
asked for. Keep it that
way: something Home does not show waits until the page that shows it opens.

## The layout

`Hub.qml` owns the frame, so a page only draws its content. The sidebar lies on
the ground and the page pane beside it; `Singletons/Tone.qml` takes every
surface from the design and palette in use, and every shape is a `CutRect`, so
its corners follow the design.

Everything below that reads like a printed sheet belongs to Lithic alone
(`Tone.engraved`, from `look.engraved` in its style file): section numbers, the
leader lines and kanji in the tree, the registration grid, masthead, folio and
colophon, the rulers, the plates and Home's statue, spaced capitals. In Material,
Adwaita and Fluent the same places are built from that style's own parts:

| | Lithic | Material, Adwaita, Fluent |
|---|---|---|
| Sidebar | numbers, leaders, kanji, one wash | icon, name, chevron; the style's own full-width indicator (`navOn`) |
| Over the page | `Masthead` | `TopBar.qml`: 48 px, the page's name fades in once its title has scrolled away |
| Title | name, kanji, plate, facts | name, lead and actions in the style's title type |
| Section | number, name and ruler over one card | a plain heading over its rows |
| Rows | hairlines inside the card | each row draws its own plane (`RowPlane`); neighbours join into one group |

Home and each page stay loaded for 20 seconds after the reader leaves, up to five
at a time, hidden and disabled, so going back to one is instant; a page left
longer is unloaded and loads fresh. A hidden page is still alive, so anything it
polls, scans or plays must stop while it is not `visible`, and anything it opens
from a callback must check `visible` first. A page that read live data when it
loaded defines `revisited()` on its root: the frame calls it when a kept page is
shown again, and it re-reads in the background without clearing the rows, unless
an action or an unsaved edit is under way.

Large schema pages can set `SettingsPage.asynchronousSections`
to paint their first section before building the rest in reading order, spread
across frames. Completed sections stay in the page cache; unfinished sections
stop building while hidden. Search and outline jumps wait for the target and
preceding sections' rows, finish their layout and open More options when needed.
If the unfinished tail would clamp the scroll too early, enough of it is built
to reach the landing position before scrolling. Later read results keep the
landed row in position until the reader scrolls. A status refresh keeps each
unchanged section's row model, so it does not recreate unrelated controls or
open editors. Only the shown page's sidebar outline builds section links.

- **The sidebar** (`components/nav/HubSidebar.qml`). Its title line holds the
  Ryoku mark and SETTINGS, quiet, with one action at its end that shuts every
  folder but the open page's. The search field sits under it, then the tree,
  whose first line is Home, and Updates at the foot, with a dot while an
  update is ready.
- **The tree** (`nav/NavTree.qml`, `NavFolder.qml`, `NavRow.qml`). Every
  category is a folder and every page a leaf hung on its folder's guide line,
  like a project tree, and the tree reads as a sheet's index, as ryoku.dev
  numbers its sections: Home is 00, each folder its number in mono (01
  Appearance to 08 System, 09 Updates at the foot) and its name in spaced
  capitals, with a leader line to the count of its pages
  (`registry/numbering.js`). Pages carry no glyph. Every line ends in its
  Japanese gloss, the real word (`kanji` in `registry.js`). A
  folder opens and shuts on a click or Right and Left; its pages slide in one
  after another, 18 ms apart. The open page's folder opens with it and shuts
  again when the reader goes on to another folder, unless they opened it
  themselves. One
  wash marks the open page: it slides between pages of one folder and grows in
  at a page in another, and rests on the folder while that is shut. A shut
  folder shows how many pages it holds. Up and Down walk the lines on show,
  the open page's sections included; Down from the search enters the tree and
  Up from its first line goes back. Return opens a line, Right opens a folder,
  Left shuts it (from a page, its own). Ctrl+Tab and Ctrl+Shift+Tab leaf
  through the pages in the tree's order from anywhere in Settings. A page that
  hands off to another app shows an open-in-new mark. The room the tree
  leaves under itself holds the machine's live figures and an activity map
  (`components/sheet/Activity.qml`): one square a day for the last weeks, as
  a contribution graph draws it, lit by how long the machine was on that
  day, with the days on, the hours a day and the streak under it; resting on
  a square reads that day out. `ryoku-hub activity [days]` computes the hours
  from the journal: every boot's first to last entry, less the time
  systemd-sleep spent suspended or hibernated, split at local midnight. With
  no journal it reports source `none` and the map stays hidden.
- **The outline** (`nav/NavOutline.qml`). Under the open page hang its
  sections. The one being read is marked as the page scrolls, and choosing
  one brings it to the top. A page offers it through `outline` (the section
  names), `currentSection` and `chooseSection(index)`; `SettingsPage`,
  `Displays` and `Shortcuts` each do, and the frame reads it from the page or
  from the settings sheet the page wraps (its direct child, while on show).
- **The peek.** Resting the pointer on a line shows a card beside it with
  that part's live line from `registry/summaries.js`: `pageSummary(id, ctx)`
  for a page, with the fixed lines in its `still` table, and
  `categorySentence(id, ctx)` for a folder. They read live state through
  `ctx` (shell settings, the window manager store, daemon topics, watched
  files, Needs you items), so a line changes when the setting does. Moving
  along the tree slides the card with the pointer.
- **The search field** replaces the tree with results while there is a query.
  `/`, `Ctrl+K`, `Ctrl+F` and the search on Home focus it, wherever Settings
  is; Up, Down and Return move through the results. An empty search that
  loses the keys closes again. Besides pages, sections and rows it finds
  Home's own entry, Customise Home, which opens Home's editor.
- **The sheet** (`components/sheet/`). The page pane is printed like an
  instrument sheet: a faint registration grid with corner crosses
  (`RegSheet`), a masthead over the page with its number and place
  (`§ 08.1 SYSTEM / POWER & BATTERY`), its place among all pages, the window
  manager, the bar and the clock, over a tick ruler whose marker follows the
  scroll (`Masthead`), and a colophon at its foot with the page's id as a
  Code 39 barcode (`Colophon`). A page that fits leaves its foot to its folio, its
  number set huge and faint, which rolls to the next number when another
  page opens (`Folio`). Sections are numbered and ruled (`01 / 07`).
  Japanese runs through the sheet as it did through the stable Hub: the
  masthead carries the category's and page's kanji, the page's kanji stands
  vertically beside its plate or preview (`Tategaki`), the folio sets it
  huge beside the number, and the colophon carries 力と美のために. All of it
  follows Fonts & icons › Show Japanese glosses (`UiPreferences`).
- **Life at rest** (`Singletons/Ambient.qml`). Only while Settings is the
  focused window and motion is not reduced: the clock ticks, the figures
  sample, and every 11 s a scan crosses the plates at 30 frames a second.
  Between scans nothing moves, and an unfocused window draws nothing.
- **The page pane.** Home (`components/Home.qml`), to the pane's edges, or the
  open page, which slides in as it opens. A page starts with
  `components/PageHeader.qml`: its name with the page's own actions (Reset
  page) on the same line, what it is for, any note, and a spec strip of its
  sections, settings and changed settings, then its first section. A page may
  show a live preview at its head's right
  (`SettingsPage.headerPreview`, drawn from `components/previews/`): Window
  style draws a window in front of another in the page's corners, frame,
  see-through, dimming and shadow, Window behaviour three tiled windows in its
  gaps, Animations a window opening and closing in the chosen effect and
  speed (standing still while animations are off or motion is reduced), and
  Fonts & icons the chosen faces and size. Each reads the same binds
  as the rows and follows a change as it is made; they illustrate the
  settings, they are not pictures of the screen. Any other page shows its
  category's plate there (`components/sheet/Plate.qml`): a classical
  sculpture from ryoku.dev's plates set as a live ordered dither in the ink
  (`shaders/plate.frag`), which develops in from the top as it arrives, with
  its credit under it (`registry/plates.js`, `art/plates/`). The close button
  stands at the masthead's end. Escape and
  Alt+Left step back: out of the results, then out of the search, then out of
  a page's own sub-view (`back()` on the page), then Home, and then the window
  quits.
- **Sizes.** From 880 wide the sidebar stands beside the pane. Narrower, it is
  a drawer the pane's menu button draws out over a shade, and the search on
  Home draws it out too. Compact Home lists the categories under the profile.
- **Moving design previews.** A `DesignTile` with `animated` plays its picture
  (an animated WebP or GIF) fitted on the tile's own plane, only while it is on
  screen, and holds the first frame under reduced motion. Notifications &
  pop-ups uses it for Ryoku's own notification card and pop-up: each shipped
  tile and an Example above its gallery (`components/notifications/DesignExample.qml`,
  one component for both sections) play `art/notifications/` or `art/osd/`
  `<design>-<dark|light>.webp`, the design and the light or dark in use, recorded
  from the shell's real looks by `bin/art/notification-previews` and
  `bin/art/osd-previews` on the shared `bin/art/qmlrecord.py` (deterministic
  frames, true alpha, 2x, 30 fps). Re-run them after changing a look.

### Home

Home is the profile plate, the old Hub's Profile rebuilt in Lithic and
composed like the cover of ryoku.dev. It fills the page pane to its edges,
with no slab:

- **The statue and the word.** The stock figure is the site's own: the
  Caracalla Farnese, a real photograph (`art/caracalla.png`, Marie-Lan Nguyen,
  CC BY 2.5). Its museum label stands upright in a gutter at the plate's outer
  edge, beside the figure and off the marble, wherever the figure stands
  beside the column; a narrow plate leaves it to About's credits, and the root
  `NOTICE` carries the source, as the licence asks. The system card draws
  the same photograph (`components/about/CardFigure.qml`); a figure the reader
  chose (a gallery figure or their own picture) takes its place on
  both. Behind it the word Ryoku is carved, the one line set in capitals:
  oxblood on the black paper (the sun mixed 34% into it), cut into the stone
  on the light paper (the ink mixed 18% into it, since the sun's mix turns
  salmon there). The reader's first big word replaces it. Text never lies on
  the marble: the column keeps to its side, and a narrow plate stands the
  figure small beside the name, under the top bar.
- **Depth.** On a roomy Home the plate answers the pointer in three planes:
  the figure turns toward it in perspective on its own foot (up to 9° and
  5°, following it through Lithic's `Chase`
  (`docs/lithic/library/qml/Lithic/Chase.qml`), which closes 90% of a move
  in about 80 ms and never overshoots) and
  catches the accent on the edges that face it (`shaders/rim.frag`), the
  carved word drifts the other way behind it, and the column moves a little
  with it. A light of 1-bit dots follows the pointer, drawn only in a box
  around itself so moving it repaints a patch of the plate; left alone, it
  rests behind the figure's head, with a few motes of dust drifting up
  through it at 15 frames a second while Settings is in front
  (`shaders/light.frag`). A still plate (the studio's preview) stands flat
  on its own paper.
- **The name and the motto.** The name is the plate's one monument, over the
  user and host names and the clock, then the reader's line, by default the
  motto "For the sake of power and beauty." with its gloss, and a tick ruler
  whose first segment is the sun (`components/TickRuler.qml`).
- **Its entrance.** As Home opens, the column's groups rise in turn, the
  carved word stamps in and the readings count up, each once
  (Lithic's `Reveal`, `docs/lithic/library/qml/Lithic/Reveal.qml`); nothing moves after, and reduced motion plays
  none of it. This is the cover pattern of `docs/lithic/layout.md`.
- **What waits.** With nothing waiting, one claim line says Ryoku is up to
  date and which release it is. An update that is ready, the Attention items
  and failed writes stand on the one toned slab, Needs you, and the first of
  them holds the plate's one gold action.
- **This computer.** A datasheet says what stands still (the release and the
  edition's name from `os-release`, the window manager, the time up, the
  network, the battery): keys in mono, one vein column rule, values beside it.
  Then four readings draw as engraved lines: processor, graphics, memory and
  network. About keeps the table of every fact.
- **Recently changed** lists the session's changes with Undo, once there are
  any.
- **The top bar** holds "Continue in" the page the reader left off on, an
  expand button that shows the system card large over a shade
  (`components/about/CardViewer.qml`; Escape or a click beside it closes it),
  Binder, Share and Customise; in a narrow window, whose sidebar is put away, the search too.
  Share copies the system card to the clipboard as a picture that carries its
  machine, words and figure (`CardShare`), drawing it out of sight once the full
  read-out is in; the button says Copied, and a copy that failed says why on
  the bar, left of the buttons.

Open **Card Studio** from Settings Home › Customise, from the launcher,
or with
`ryoku-shell studio open [create|design|resources|assistant|import|current|picture|adjust|words|layout|badge|submit|share] [design id]`.

When `ryoku-card-studio` is on `PATH`, the shell opens the Electron
editor for every section, including the classic card controls (`picture`,
`adjust`, `words`, `layout` and `badge`, tabs of Your card). Quickshell handles
every section in one window if the launcher is missing.
If Electron lacks WebGL2 or fails in the first ten seconds, the launcher
opens that Quickshell window on the requested section. Quickshell honours
`displays.ui_scale`. The Electron editor does not apply this setting yet.

A desktop picks the Electron Studio up through `ryoku update`: the deploy
builds the app into `~/.local/lib/ryoku-card-studio/` and links
`ryoku-card-studio` onto `PATH`, and from then on `ryoku-shell studio open`
starts it. A build that fails leaves the previous install, or Quickshell.

Close Card Studio and run `ryoku-shell studio use qml` to keep using
Quickshell. Run `ryoku-shell studio use electron` to return to Electron
when installed. The shell checks `$XDG_CONFIG_HOME/ryoku/card-studio-qml`
on every open, so switching needs no daemon restart. The first command
creates the marker and the second removes it. Setting `RYOKU_CARD_STUDIO`
to `qml` or `electron` in the daemon's environment overrides the marker.

The launcher starts in **Create** with Playable, GIF loops and Classic examples.
Previewing a template creates no project. Customise opens **Your card → Current**
on the card shown at Home. **Design** holds the canvas and its layers. Compact
windows share a panel for Add, Layers and Edit. **Assistant** previews a Ryoni
proposal against this project before one undoable Apply. **Import** routes
received images and .ryokucard files to Binder. A .ryokuproject instead opens
an independent, editable design. Badge and Share keep their own destinations.

The remaining tabs of **Your card** control the classic artwork and Home.

- **Classic picture** offers the stock Caracalla or a picture chosen in
  `components/ImageChooser.qml` (a folder's pictures as thumbnails with a large
  preview, and Pictures, Wallpapers, Downloads and Home to jump to), or a
  gallery figure. A badge holder's picture may move (see Moving pictures
  below), and the tab offers **Use my live wallpaper** when Ryogami's wallpaper
  is a video within the size; everyone else reads that moving pictures come
  with a team badge. A card already wearing the Stand style, with its owner's
  own picture, also gets **Cutout for the figure breaking the frame** (see Card
  styles below).
- **Adjust** (own picture): the look (Photo, Black & white or Dots), Fill or
  Whole picture, zoom, position, brightness, contrast, colour (photo) or dot
  size and ink (dots), and Reset. Dragging the picture on the preview moves it
  and the wheel zooms it. A new picture starts as a photo filling its frame.
- **Words**: the name, the line under it and the big words; with the Stand
  card style (its owner only), the Stand's name too. A badge holder's line and
  Stand's name reach friends' binders with their live card (see "A badge
  holder's own words" below).
- **Layout**: whether Home shows the plate or the card (`homeView`), the
  plate's parts and the figure's side. There is no choice of card style here.
- **Badge**: the badge and certificate, request code, activation, and your own
  card design (check, preview, wear on this machine, save for Mika), with
  issuing and revocation tools for the owner.
- **Submit**: sends a design or picture for online review under the Ryoku
  account (see above).
- **Share**: the card's rarity, the tier ladder (resting on a tier shows its
  look on the preview), Copy, Save and Back to stock
  (`components/about/CardShare.qml`). The studio's Share tab has no Binder
  button; the binder stays on Settings Home.

**Design.** Design is a canvas with the live card on it, worked like any drawing
app. A new design starts from one of eight ready-made ones
(`studio/templates/`) or an empty card. The left side adds things (962 open
library items: Ryoku's own shapes, Tabler Icons under MIT and game-icons.net
under CC BY 3.0, plus animated icons and your own files) or lists the layers;
press an item or drag it onto the card. The right side shows only what fits the
selection: nothing selected, it is the card (a palette, finishes, words, depth,
your own QML); a layer, its colour and opacity, with Motion, Shadow outline and
effects, and Size and place folded under it.

The tools sit under the card: Select `V`, Hand `H`, Text `T`, shapes `R` and `O`,
Line `L`, Draw `B`, Pen `P` and a picture. Drag empty canvas to choose several
layers, drag a layer to move it (Shift keeps it straight, Alt drags a copy, Ctrl
leaves the guides off), a corner to size it, the knob to turn it, and double-click
words to edit them. `[` and `]` restack, `Ctrl+G` groups, `Ctrl+D` duplicates,
`Ctrl+C`, `Ctrl+X` and `Ctrl+V` work across designs, and pasting a picture or SVG
code brings it in. A right click has the same actions. Files dropped on the card
come in where they land. Every gesture is one Undo step.

Each layer sits on a plane: Background, Art 1 to Art 4, Frame or Emblem. New
layers pick their plane by where they land, so planes need no thought until you
open Layers or Depth. Motion presets (spin, sway, pulse, bob, drift, orbit,
wobble, flicker, blink, shimmer, bounce, float) loop without a seam over 1 to 6
seconds. Projects are kept in `~/.local/share/ryoku/card-studio/` (one folder
each under `projects/`), and an open window shows what a command changed there.

**Wear it.** **Use on my card** puts the project itself on this machine's card
(`ryoku-hub studio wear <id>`, `worn.json` beside `projects/`). Nothing is baked,
so there is no limit on size or motion, and later edits show on the card as they
are saved. TradingCard draws it through `studio/editor/LiveWear.qml`, for this
machine's own card only; the signed live record and its still are drawn without
it. No badge or plan is needed. The Emblem plane shows in the badge seal, which
only badge holders' cards draw.

**Your own QML.** A design on this machine may hold QML files: as layers, or as a
face that draws the whole card. They arrive only when the reader brings a file in
(**Your own QML** in the inspector, a drop, or `ryoku-hub studio import`), run with
the reader's own rights, and stay in the project's `qml/` folder. Nothing that
comes from another machine can carry one: see `docs/card-security.md`. A file that
does not load leaves the card as it was, and the canvas says what Qt said.

**Share.** **Share** saves or copies a still or a GIF of the design, or sends it for
review. A GIF plays wherever GIFs play, but **a friend who adds it to their
binder keeps a still picture**, and it does not update. Friends see a card move,
and stay up to date, only after a submission was approved. **Get it ready** checks
the design against what the service refuses (`studio check`), bakes the planes
into an ordinary pack (moving planes at the card's scale, still ones at double),
shows the **Motion budget** and hands over to Submit.

**From a terminal, or for an agent.** `ryoku-hub studio` and `ryoku-hub profile` reach
every setting the window has, answer in JSON and explain themselves:
`studio guide [start|layers|motion|qml|share|submit|card]` teaches the work and
the rules a submission must pass, `studio schema` lists every setting with its
range, and `studio render <id> card.png` shows the result. `studio submit` packs a
design and opens Submit; a person signs in, confirms the rights and the rules and
sends it, and no command does that for them. The texts are in
`ryoku/hub/backend/studioguide/`; keep their numbers with the checks in
`design.go`, `designpack.go` and `submissionprecheck.go`.

**Resources.** Resources brings designs from outside sites into your design:
press the site's Copy to clipboard button on an emblem or icon, then paste
what it copied (Paste from clipboard, or straight into the field), pick the
plane, and press **Add to my design**. Each source has a card with what it is
for and **Open site**:

- **emblemsbf.com** (Battlefield 1, 4, Hardline, 5, 2042 and 6 emblems). The
  copied code holds the emblem's layer list, and each of its layers becomes an
  editable studio layer with the same position, size, turn, flip, colour and
  opacity. Battlefield's own shapes are EA's artwork, which Ryoku cannot ship,
  so each one is drawn with the closest item from Ryoku's library: plain
  geometry (circles, squares, triangles, lines, stars and the like) matches
  exactly, anything else gets a Ryoku stand-in. For the exact look, switch to
  **Picture** and paste the emblem's page link instead; Ryoku fetches only
  that emblem's picture from the same site.
- **gtalogo.com** (GTA V crew emblems). The copied code carries the emblem as
  vector art, which comes in as one picture layer; the emblem's page link
  works too.
- **Iconify, or any SVG code.** Code from icon-sets.iconify.design, or any
  `<svg>` markup, comes in as one vector picture layer. Each Iconify set has
  its own licence, shown on the site.

A warning stays at the top of the section: designs on outside sites belong to
the people who made them and may contain game or brand artwork you have no
right to reuse, so only use what you're allowed to. Ryoku reads pasted code as
data and never runs it: SVG keeps only plain drawing (paths, shapes,
gradients), and anything that could load or run something else is refused.
Anything you publish to friends still goes through review. What came in is
added as one step, grouped and selected, so Undo takes it back, and a line
says how many layers came in and how many are Ryoku stand-ins; **Show in
Design** goes to them. A design keeps at most 64 layers, and an emblem that
would go over is refused (bring it in as a picture instead). Open it with
`ryoku-shell studio open resources`; the backend is
`ryoku-hub studio paste <id> [--add] [--plane NAME] [--mode auto|layers|picture]`,
which reads the pasted text on stdin and writes only the picture files; without
`--add` the studio adds the layers itself (`quickshell/studio/panels/ResourcesPanel.qml`).

Search reaches the studio on its tabs: Customise Home, Adjust your card's
picture, System card, Badge and Show the card on Home. Card binder opens the collection
from any page. The plate, the card and the studio share one design: they read `Ryoku.Ui.Singletons.ProfileStore`
(`profile.json`), draw the figure with `components/about/CardFigure.qml`, and
are edited through the `card` store, so every change has its notice and Undo.
CardFigure frames the reader's picture (`zoom`, `focalX`, `focalY`, `fit`),
tunes it (`brightness`, `contrast`, `saturation`) and draws it in its `style`:
`photo`, `mono`, or `dither` through `shaders/plate.frag` (a picture chosen
before there was a style was dithered, and stays so).

**Moving pictures.** Every picture the studio takes goes through
`ryoku-hub profile picture <path>` (`backend/profilepicture.go`), which reads
what the file is from its bytes, never its name, and keeps it beside
`profile.json` as `profile/hero.<ext>`. A name that says video on a picture,
or picture on a video, is refused. The rule for who may move is the one
Settings shows as `Badge.ownBadge`: an activated badge the team list has not
revoked (`ownBadge` in `backend/badge.go`, which `badge status` reports too).
A holder may keep an animated GIF or WebP, or an MP4, WebM or MKV video, up to
10 MB; ffprobe must find one picture stream (sound is allowed and never
played) and at most 60 seconds. ffmpeg keeps the first frame of a video or
WebP beside it as `hero-<ext>.png`. Anyone else keeps a still: a moving GIF or
WebP becomes its first frame as `hero.png`, and a video is refused. A refusal
names the size or length it measured. `ryoku-hub profile wallpaper` reports
Ryogami's current wallpaper (`~/.local/state/ryoku-wallpaper`, then its
`outputs.json`) when it is a video, with its size, for **Use my live
wallpaper**.

CardFigure draws a moving picture through `components/about/CardMotion.qml`
(`AnimatedImage`, or `MediaPlayer` and `VideoOutput` with no audio output),
loaded by URL inside the same frame, so zoom, position, the three looks and the
dither all apply to it. It plays only while its host passes `live` (the card or
plate pointed at) and `Ambient.on` (Settings focused, motion not reduced); at
rest the loader is inactive, nothing decodes, and the figure shows the first
frame. A badge lost later leaves the still. The shared card picture, the
record's picture and a `.ryoprofile` stay still: the card is grabbed at rest,
and export packs the first frame as `hero.png`.

**Card styles are personal.** A built-in card style is one badge holder's own
look, never a choice every holder gets: each belongs to GitHub logins in one
table, `cardStyleOwners` in `backend/cardstyles.go` (`stand`: neur0map), which
the card gate keeps word for word as `CARD_STYLE_OWNERS`; the shared test
vectors compare the two. Logins match without case. Nobody may wear or copy
another holder's style. Everyone else makes their own look through a card
design in Card Studio: wear it on their own card at once, with no badge or
plan, or have friends see it moving by submitting it with a Ryoku Account and a
Creator plan (see Badges and card designs below). A style is set up for its
owner rather than picked: Settings has no switch for it. `style` in
`profile.json` is `classic` (the trading card, the default) or a style the
badge's login owns, written on that owner's machines by hand or with
`ryoku-hub profile import`. `ryoku-hub badge status` lists the styles the
badge's login owns (`styles`, `Badge.ownStyles`), and the studio shows a style's
own controls (the Stand's cutout and name) only on a card already wearing it.
TradingCard draws a style only while the own badge's login
owns it, so a lost badge brings the classic card back. Choosing or importing a
style is refused without a badge ("a card style comes with a team badge, and
this machine holds none") and with another holder's badge ("this card style
belongs to another badge holder; make your own look through a team design"),
for `profile.json` and a `.ryoprofile` alike. A holder whose profile still
names a style they don't own publishes a classic card, with their own words. A
style is Ryoku's own code, never part of a team design pack, which carries no
QML.

The Stand style (`components/about/styles/StandCard.qml`) draws the card as a
JoJo Stand card on a manga page: the machine is the holder's Stand and its
parts are its parameters. TradingCard keeps computing every fact and keeps
drawing the card code's rulers over the page, so the code, the seal (`Emblem`,
stuck on as a sticker with a star), the picture (`CardFigure`, moving pictures
included), sharing and the binder all work as on the classic card. The page
holds:

- the title 「NAMEの奇妙な機械」 with "NAME'S BIZARRE MACHINE", set smaller to fit
  a long name, and the part line, whose part is the release's major version;
- the holder's own picture in the panel, with a speech balloon of the motto, the
  オラオラオラ sound effect in its burst and ゴゴゴ and ドドド at the edges;
- the Stand user's bar: name, edition line, up time, packages and kernel, and 力
  with the power;
- the three parts, each with the grade of the parameter it feeds;
- the Stand's parameter chart (`StandChart.qml`) and the Stand's name in 『』:
  the Words field (on a friend's card, the name their badge-vouched record
  carries), or one taken from the motto's last words
  (`registry/stand.js standName`); the stock motto names it POWER & BEAUTY;
- TO BE CONTINUED, carrying the card number, tier and points.

The grades (`registry/stand.js`, tested in `stand.test.mjs`) are A 超スゴイ to E
超ニガテ: the highest letter whose floor the value reaches, else E. Floors run D,
C, B, A on the steps `registry/rarity.js` already scores, and the card prints
them as a legend.

| Parameter | Read from | D | C | B | A |
|---|---|---|---|---|---|
| 破壊力 Destructive power | graphics class | 2 | 3 | 4 | 5 |
| スピード Speed | threads | 4 | 8 | 16 | 32 |
| 射程距離 Range | display width | 1280 | 1920 | 2560 | 3840 |
| 持続力 Durability | memory, GB | 8 | 16 | 32 | 64 |
| 精密動作性 Precision | refresh, Hz | 60 | 90 | 144 | 240 |
| 成長性 Potential | rarity points (the tier's) | 6 | 9 | 12 | 15 |

A holder may add a cutout with `ryoku-hub profile cutout <path>`
(`backend/profilecutout.go`). It is the figure cut from their own picture on a
clear ground, and the Stand card lays it over the panel's border, above and
beside the panel, never below it where the code runs. The cutout checks:

- it needs a badge and the holder's own picture (Settings offers it only to
  the Stand style's owner, whose card is the only one that draws it);
- it is a PNG of up to 8 MB, 64 to 4096 pixels a side;
- at least 2% of its pixels are clear and 2% solid;
- its shape is within 2% of the picture's (still frame or video poster).

It is kept as `profile/hero-cutout.png` with `hero.cutout: true`, and
`--clear` removes it. A new picture clears it, and a moving picture draws
without it. The cutout also lays the focus lines and a purple Stand behind the
figure. Without a cutout, the panel is a clean manga panel. A `.ryoprofile`
carries the cutout beside the picture. Import checks it as a PNG with a clear
ground, and sets `hero.cutout` to false when none came with it.

At rest the page is one still and nothing runs. Pointed at, THE WORLD stops time
from the pointer: an inverted sphere with a magenta and a cyan skin covers the
page, 「ザ・ワールド」 lands, and after 「時は動き出す」 the sphere closes. The card
code's rulers are drawn above it and never change. Then the chart draws in
corner by corner, each grade landing, and the page stirs:

- the menacing glyphs rise and throb;
- the focus lines flicker;
- the picture splits red and cyan;
- the Stand pulses;
- the sound effect shakes.

Let go, the frame freezes yellowed (`shaders/stand-world.frag`), TO BE
CONTINUED slides in above the tint, and the page settles. Reduced motion keeps
the still. The share still and the record's picture are drawn at rest; the
record's still keeps the panel clean of the balloon, sound effect, ゴゴゴ and
cutout, as it leaves off the seal.

#### Badges and card designs

Open **Home > Customise > Badge**, or search for Badge, and copy **Your request
code**. Testers and contributors run `/badge` with it in their private channel on
the Ryoku Discord and paste the returned code into Activate. Core, NixOS and
founder badges are given, changed and taken back in Ryoku Centre, on its Team
page. One given there needs no code: with the card online, this machine finds its
own badge in the signed team list the next time it checks, and a changed badge
replaces the old one the same way. Card designs do not go through Discord; see
[Submitting a card for other people](card-security.md).
Codes are signed and tied to this machine's device key, not unlocked by a setting
or by copying the codebase. The 16-hex card id comes from the first eight bytes
of SHA-256 over `ryoku-card-id-v1`, a zero byte and the device public key, not
from the hostname or machine-id. Keep the device key private.

The badge is a seal Ryoku draws itself (`components/badge/Emblem.qml`), after
the layout of certification badges: the role spelled round the rim with the
Ryoku mark and its kanji, a short code read clockwise four times round a
diamond, the card code's ruler ticks bent into the rim, and a hanko at the
centre with the role's kanji knocked out of a plate in the role's ink (試
tester, 貢 contributor, 雪 NixOS, 核 core, the Ryoku mark for the founder).
Each role keeps one ink whatever the theme, matching its Discord role. While in
view the rim turns slowly and a light runs round the code; reduced motion holds
it still. **View certificate** opens the details beside a large seal. Mika can
sign Tester and Contributor badges, and nero can sign every role, including
NixOS, Core and Founder. Every badge reads as issued by neur0map; the
certificate's fine print names the key that signed it (Mika or neur0map), and
Mika keeps revoking the tester badges it signed when someone leaves the testers.
A tester badge names the program its tester round tested, such as Ryoku v2
Hyperion: the issuer signs it into the code (`ryoku-hub badge issue --program`,
a version 3 code), so it can't be edited afterwards, and the certificate shows it
beside Issued by and Issued on, the Badge tab under the issue date. Badges from
the first round carry no program and read Ryoku v2 Hyperion, the version that
round tested. A program is 1 to 40 letters, digits, spaces, `.`, `+` and `-`,
starting and ending with a letter or digit, never two spaces in a row.
Each GitHub login may hold at most eight active badges; revoke an old machine's
badge before adding a ninth.
The owner's signing tools appear only when the owner key is available in the
keyring. **Make a code** takes the member's request, login, role and an optional
program tested, then returns a code to copy. **Revoke** accepts that code or its
badge id.

**Your own card design.** Every badge, tester and contributor as well as
NixOS, Core and Founder, may have its own card design, one per GitHub login. A
design is a folder holding `design.json` and its pictures: it sets the seal's
centre mark, code word, kanji and ink, and the card's palette, background, art,
frame, glow, effects and words (what a pack may hold is below). Ryoku still
draws the seal, the name, the hardware and the code itself. In the studio's
Badge tab, **Load design folder** checks it (`ryoku-hub design check`) and lists
what needs changing; **Preview on my card** shows it while the studio is open.

**Wear it now.** **Wear on this machine** here keeps a checked design folder on
this machine's card at
once, with no approval, badge or plan: `ryoku-hub design wear
<folder-or-zip>` (`backend/designwear.go`) copies it to
`$XDG_CONFIG_HOME/ryoku/profile/design/`. Every `ryoku-hub badge status` reads
the copy back through the checks and limits of a submitted pack and reports it
as `worn`; a link in its place, an added file or a broken picture stops it
being drawn, and `wornError` says why. It shows on this machine's own card
only: Home, the studio and the expanded card. A studio design's Emblem plane
shows in the badge seal, which only badge holders' cards draw. Copy and Save make a picture
of that card, so they show it, by your choice: its code marks the figure as
your own picture, so a friend who adds that picture keeps the design's art as a
still that does not update. It is never published: the live card record and
its still are drawn without it, nothing of it goes to Ryoku's servers, and
friends' binders show the classic card on the live record. **Stop wearing**
(`ryoku-hub design unwear`) removes it.

**Have friends see it.** **Submit** in Card Studio sends the design to
`cards.ryoku.dev`. It needs a Ryoku Account with a Creator plan, or an Ember plan
that includes Creator; a badge alone does not submit. The pack is opened only in an
isolated virtual machine, which re-encodes every picture and draws the real card.
An AI check then gives its opinion, and a maintainer approves or declines it in a
private Discord channel or in Ryoku Centre. Nothing shows to friends until then.
Submit shows where the design is, and why if it was declined.

A team design linked to a badge is the owner's to approve. An approval counts only
while the login holds an active badge: team.ryoku.dev lists it, every machine of that
login wears it, and friends' binders show it.
The approved design comes first: it takes the worn one's place, the private
copy is removed, and wearing another is refused while it stands. The owner's
Stand style is still drawn over any design on a card that wears it. The holder
is not fixed to it: `ryoku-hub design retire` takes that design off their card
for their whole login, here and in friends' binders, and `ryoku-hub design
restore` puts the same one back. The newest signed approval timestamp per login
wins, so Ryoku's next approval wears again by itself.
An owner can paste a pending pack's SHA to preview it.
The newest signed approval timestamp per login wins. Reposting the same approval
does nothing, and an older approval or a different one with the same timestamp
cannot replace it.

A design contains `design.json` and flat PNG, JPEG or WebP files. Animated WebP
is allowed. There is no QML, JavaScript, shader, executable, external URL or
subdirectory. The JSON gives the badge its centre mark, code word, kanji (up to
four characters) and ink (the seal itself is always Ryoku's), then the card palette,
background, one to four art layers, an optional frame and glow mask, up to six
stock card effects, and optional tagline and epithet. Ryoku still draws the
name, hardware, machine code, moves, traits and footer itself.

The pack is at most 8 MB, expanding to at most 24 MB and 24 files. Images are
bounded to 2048 x 2048, with at most 96 animation frames per image and 64 million
decoded pixels across the whole pack, counting every frame's full canvas and
each still once, including unused files. Design images decode at no more than
twice their drawn dimensions; animations play only while live and do not cache
all frames. Unknown fields, links, repeated names, traversal paths and overly
compressed files are rejected. Numeric effect settings are clamped and text
contrast must reach 4.5:1. Run `ryoku-hub design check <folder-or-zip>` for the
JSON result and `ryoku-hub design pack <folder> <out.zip>` to make the checked,
deterministic zip. Fetching a design verifies its hash before extraction.

Settings reads badge status on opening, after badge or design actions and
every ten minutes while open.

**Live cards.** Anyone can keep their card online: the switch **Keep my card up
to date for friends** (`components/about/CardOnlineSwitch.qml`, on the studio's
Share and Badge tabs, with an info button that explains it plainly) runs
`ryoku-hub badge online on|off` and starts off for everyone, badge holders too. While it
is on, Settings publishes a signed card record three seconds after profile or
hardware-code changes settle, and only once the machine's full read-out and the
card's code (with its distro) are in; Settings starts the read-out for it when
no page has. Published sooner, a record carried no threads, refresh rate or
width and dropped the card's rarity in every binder. The record carries the
machine's public key (`device`), whose hash is the card id, so it needs no
badge: only that machine can sign it, and binders check the signature
themselves. Turning the switch off sends a DELETE signed by the same key. A
custom picture is drawn into a fresh temporary still without the seal, which
overlaps the figure's corner and would leave a clipped copy in the picture; the
backend crops and bounds it, then the temporary still is deleted. A local
design preview is never published. Each record is stamped after the last one
this machine published, so a clock that stepped back can't get it refused as
older. When the gate refuses a record because this computer's clock is more
than ten minutes off, it is stamped again in the gate's time from its `Date`
header; when a gate replica hasn't seen a badge published a moment ago, it is
sent again six seconds later. Any other refusal is shown with the gate's
reason. A sync or status error clears itself once the next one succeeds.
cards.ryoku.dev deletes a record nobody has changed in 90 days; binders keep the
copy they have.

**Two hostnames.** Ryoku's gate answers on two hostnames. `cards.ryoku.dev` is
the card service: everyone's live cards, Creator designs, submissions, reviews
and card safety. `team.ryoku.dev` serves only org members who hold a signed
badge certificate: the badge list, issuing and revoking badges, and team design
packs. The backend reaches them through `cardsURL()` and `teamURL()`
(`backend/teamhttp.go`); `RYOKU_CARDS_URL` and `RYOKU_TEAM_URL` point them at
another HTTPS origin, or a loopback gate for tests. A failed request names the
hostname that failed. A submission and its approved publication are bound to
the cards origin.

A card with a style is published as a version 3 record (version 4 when it
carries words too). It has the version 2 fields plus `style`, signed with the
domain `ryoku-card-v3` over the version 2 payload, then the style's byte length
as two big-endian bytes, then the style in UTF-8. Only a machine whose badge's
login owns the style builds one. A classic card stays version 2 and never says
`classic`. cards.ryoku.dev refuses a styled record from a machine without an
active badge, and from one whose badges' logins don't own the style ("This card
style belongs to another badge holder"); it withholds and deletes a stored one
once its badges stop owning the style. A binder draws a friend's style only when
the gate vouches for an active badge on that card whose device signed the
record and whose login owns the style. A style id it doesn't know yet is drawn
classic, and a card added from its picture alone is always classic.

**A badge holder's own words.** A holder's live card also carries their motto
(the line under the name, up to 128 characters) and, with the Stand style, the
Stand's name from Words (up to 64), as a version 4 record: the version 2 fields,
an optional `style`, and `tagline` and `standName`, each present only when set.
It is signed with the domain `ryoku-card-v4` over the version 2 payload, then
the style, the tagline and the Stand's name, each as its UTF-8 byte length in
two big-endian bytes followed by its bytes (an absent one is length 0). A style
alone stays version 3, so binders from before words keep reading it. The words
go out trimmed, in NFC and cut to their cap (`backend/cardwords.go`); the stock
motto, an empty line, and words that break the rule are not sent, and a Stand's
name goes only with the Stand style. Words may not hold markup (`<`, `>`, `&`),
control or format characters (bidi overrides and isolates, zero-width spaces
and joiners, the soft hyphen), line or paragraph separators, private-use
characters, non-characters, Hangul fillers, the replacement character or
spaces at either end, and must be in NFC: cards.ryoku.dev and the binder apply
the same rule. Changing the words publishes the card again. cards.ryoku.dev
refuses a worded record from a machine without an active badge, and withholds
and deletes it as it does a styled one. A friend's binder shows the words only
when the gate vouches for an active badge on that card whose device signed the
record: the classic card's flavour box then holds the whole motto, and the
Stand card's balloon and 『』 name read the friend's own. Otherwise the flavour
box keeps the card code's line (its first 20 bytes) or, when the card carries
none, Ryoku's motto with its gloss, and the Stand is named after that.

**The binder's check.** One request (`POST /v1/cards/batch`,
`backend/cardpull.go`) carries every card id with the version the binder holds,
and returns only the records that changed, the active badges and approved card
designs for those cards, and the server's next check time. The binder asks nothing
before that time (`$XDG_CACHE_HOME/ryoku/team/pull.json`); all times are the
server's UTC epoch seconds, adjusted by the measured offset, so a time zone or
clock change on the reader's machine buys no extra check, and the gate rate
limits checks per address on its side. A badge holder's **Refresh** may check
early: it asks at once, whatever the next check time or a pause says, with a
proof signed by the badge's device over the badge id, the proof's time and the
exact batch (`ryoku-pull-v2`). cards.ryoku.dev gives each badge ten early
refreshes per UTC day, counted on its side per badge id, so neither the clock,
the time zone, a reinstall nor a second address buys more; an early refresh
skips the schedule and the per-address limits, and the gate takes each proof
once. Every answer to a proof says how many are left (`holderLeft`), and the
binder's line under its header says it plainly, with the time they come back
(the gate's next UTC midnight). Once they are used, Refresh keeps the usual
schedule until then. Opening the binder, or a check that is due anyway, never
spends one. When Cloudflare's daily request cap is reached, the binder says
updates are paused and resume at the next UTC midnight, taken from the server's
`Date` header; a holder with early refreshes left can still press Refresh to
ask again. Cards show as
**Live** (its owner's changes reach you), **no longer online** (the last
version you got, after its owner turned the switch off or left it unchanged for
90 days), or a picture only. Verified badges still show their role, issuer,
date and certificate. Records and pictures are kept in
`$XDG_CACHE_HOME/ryoku/team` (`record-<card id>.json` and `.jpg`), so an
unchanged picture isn't downloaded again and the last verified copy stands in
whenever the gate can't answer.

A card's picture file is rewritten in place when it changes, and Qt keeps an
image it has loaded by its URL, so the figure's URL carries a revision: a
friend's picture has the picture's digest (`hero.rev` in `ryoku-hub cards`
output), and your own `ProfileStore.pictureRevision`, bumped by the studio and
Use their picture when they install a new one.


The system card is a trading card (`components/about/TradingCard.qml`, 630 x
880, a playing card's shape): the name and its 力 power (threads, memory and a
discrete graphics card, in tens), the figure in a holo window (the reader's
own picture fills it), a type line with the first six hex characters of the
device-derived card id, the distro, window manager and graphics card, the processor, display
and memory as its moves, uptime, packages and kernel as its traits, the motto
as flavour text, and the figure's credit as "Illus.". Its text is drawn as outlines
(`Text.QtRendering`), so it stays sharp at any scale it is shown or saved at. It asks SysInfo for the
full read-out when it is drawn. Home shows it in the figure's place when
Layout says so, turning toward the pointer. The machine sets its rarity
(`registry/rarity.js`, tested by `rarity.test.mjs`): points for threads,
memory, the strongest graphics card's class and the display's rate and width.
Graphics built into the processor count too: class 1, 2 for the strong ones
(Radeon 680M to 890M, Arc 130V and 140V) and 3 for Strix Halo, recognised from
the full name or the eight characters a card carries. Built-in graphics beside a
discrete card add one point on top of the card's class. Only a discrete card adds
power, and it is the one counted when it ties with the built-in graphics. There are
six tiers from Common (no foil, a bone border) through Uncommon, Rare (the
sun's border, holo window), Holo rare (foil face, gold edge) and Ultra rare
(gold border, full art, sparkles) to Secret rare: a wider border cut like a
diamond (`shaders/diamond.frag`, facets that catch the minerals' colours as the
card tilts, some flashing white), an etched foil of every mineral, a gilded
name, twice the sparkles drifting and turning, beating stars and a light that
crosses the whole card every few seconds (`shaders/sweep.frag`), all at 30
frames a second while the card is under the pointer. The foil is
`shaders/foil.frag`: a soft wash of the four state colours and one sheen of
light, smooth and held under 60% opacity, sliding as the card tilts.

**Copy** and **Save** draw a still card at twice its size (`CardShare`).
The card travels in its pixels, because a chat app re-encodes a picture
and keeps nothing else: the three tick rulers that rule off the card's parts are
its **card code** (`backend/cardcode.go`, read by `Singletons/CardCode.qml`
through `ryoku-hub profile code`). Each tick is one of four heights, two bits;
the first and last tick of each ruler stand full height to calibrate ink, paper
and scale. Version 4 carries the name, the line under it, the first big word,
the figure (stock, a gallery figure by name, or the reader's own picture),
threads, memory, refresh rate, display width, graphics class and short name,
whether built-in graphics sit beside a discrete card (the low bit of the first
byte), distro, window manager and the eight-byte device-derived card id. Version
3 cards, the same without that bit, still open. A card that
decodes cleanly but carries another code version is refused by name: the binder
says whether the friend or the reader has to update. The body has a length, a
CRC and 20 bytes of Reed-Solomon parity (`backend/reedsolomon.go`) that repair
up to 10 misread bytes. Ticks are measured by the ink they lay down over a
period, so a resize keeps them readable. The still is drawn at twice the
display scale, so on a 133% display a 2-unit tick spans 5.33 pixels; ticks are
drawn with antialiased edges so each one lays down its exact ink. Cards shared
before that from such a display have ticks snapped to 5 or 6 pixels, so when
the ink alone does not decode, the reader divides each tick's ink by its own
width along the first unit, which every tick covers, and tries again; the CRC
and parity accept only a clean read. An own picture comes back lifted from the
card's window. A card that wears a design is coded as an own picture too
(`ryoku-hub profile code --design`, passed by `CardCode` while `Badge.ownDesign`
is set), so the design's art still comes back instead of a stock or gallery
figure. No hidden profile or full-size picture is attached to a share.

**Free canvas** in Card Studio's Layout and sticker panel replaces the
three rulers with one movable system sticker. Its 29 by 29 field carries
the same tick data, two bits per tick. The square outline locates it in
an upright image of any aspect ratio (`backend/cardsticker.go`). Keep
one sticker per design. Share can also export the sticker as a PNG to
place on artwork outside Studio. Older clients need a Classic card.

The binder stores a sticker picture's whole first frame as a local PNG,
including any surrounding pixels. Its revision travels separately from
the signed card. The sticker checks data integrity only. A signed record
still takes precedence, with Show shared picture available in the detail
view. Server review continues to use the classic layout.

**Binder** (`components/about/Binder.qml`) collects friends' cards. Ask a friend
to press Share on their Home and send the picture, then **Paste a card** or
**Open a card** here (`ryoku-hub cards add <path>|--clipboard`). Pictures Qt can
read but Go cannot, such as WebP, are turned into PNG first. A crop, part of a
screenshot or a picture shrunk too far is refused. Cards live in
`$XDG_DATA_HOME/ryoku/cards` (normally `~/.local/share/ryoku/cards`); adding a newer
card from the same machine replaces it but keeps the original added date.

The binder lays the rarest cards first, and cards as rare as each other newest
first (`rarity.js` `rarest`). It draws live cards, including their foil and
pointer tilt. Open one to compare threads, memory, refresh rate, display width,
graphics class, rarity points and power with your own machine; the higher
number is gold. **Use their picture** takes only the custom picture or gallery
figure through the `card` store, with Undo. Your words, layout and machine stay
yours. **Remove** asks first, then forgets the collected card with its cached
record and picture. Trading never replaces your design.

A traded card reads every fact from its saved entry, not from your computer.
Its traits show From, Added and Rarity points, and its footer is stamped
**TRADED · from the owner's name**. It has no copy, save or share action.
Adding your own card is refused: the binder is for friends, and your own card
always shows your own machine.

A page drawn by `components/SettingsPage.qml` is a sheet, with the same shape
everywhere:

- **The head** (`components/PageHeader.qml`). The schema's title (the masthead
  above it says where the page lives) with the page's own actions on the same
  line; its one-sentence `lead`, a state line when the page passes one, and a
  note when the window manager hides some rows. At the head's right stands the
  page's live preview when it has one, otherwise its category's dithered plate.
- **The entrance.** The first sections rise in turn as the page opens, 40 ms
  apart; a rebuild after that moves nothing, and reduced motion plays none of
  it.
- **The outline.** The page's sections hang under its line in the sidebar and
  follow the reading position; there is no index or picker on the page.
- **Sections.** Each is a title over a card of rows (`Tone.card`): a cut
  hairline box in Lithic, a filled card in the round designs. Rows
  marked `more: true` fold under **More options** at the foot of their
  section. A section whose rows were all hidden by the window manager says so
  with its `missing` text, or disappears when it has none.
- **Related.** A schema's `related` page ids end the page as links, skipping
  pages that are not available.

There is no Save and no action bar: a change applies when it is made. See
"Changes" below.

## The registry

`registry/registry.js` is the one list of what exists.

- `categories` is the tree's folders, in order, each with its `id`, `label`,
  `glyph` and its `pages` in list order.
- `pages` maps a page id to `title`, `category`, `file` (the `pages/<file>.qml`
  to load), `keywords` for search, and optionally `needs` or `handoff`. Its
  glyph in the tree comes from `glyphs`.
- `needs: { cap: "<capability>" }` shows the page only when the window manager
  claims that capability (`docs/compositors.md`); `needs: { provider: true }`
  shows it only while a provider is known. Until the first settings frame
  arrives every page shows.
- `handoff: [argv]` makes the page a hand-off: it never opens in Settings, and
  choosing it, from the list, search or a deep link, runs the command through
  `Spawn`. Wallpaper & colours is the one there is: it opens Ryogami's own
  settings (`ryogami wallpaper settings colours`), and `handoffEntries` adds
  Wallpaper, Colours, Theme, Palette and the like to search with their own
  Ryogami commands.
- `aliases` maps old ids to current pages.
- `attention` lists the Needs you probes; see "Needs you".
- `kindPage(kind)` names the page that draws a component kind's choices: the
  kind's `hubPage` when Settings draws that page, else `parts`.

### Subshell parts

Settings lists only what this computer has: it never offers store content to
install. Every list reads `ryostore catalog --category <c> --installed`, and the
page keeps one row, **Open Ryostore** (`ryostore open <section>`), for the rest.
Use, Update and Remove stay, since they act on what is here.

Settings names no store item and keeps no list of component kinds. Both come
from `shells.json` (the `kinds` table and each item's `provides`) and from that
catalogue read, so a new item or kind shows with no Settings change.

- `components/shells/ComponentDesignShelf.qml` with `kind: "<id>"` is one
  kind's shelf: the parts the installed items bring, what is in use, and Use
  Ryoku's own. Beside a page's own designs it stays out of sight while it is empty. `ComponentCatalog.qml` takes the kind's title,
  selection key and `builtin` from its row; **Use** writes the key through
  `Changes`, **Update** updates the owning item. A page with several
  shelves passes one `ShellCatalog` as `packages`, so the catalogue is read
  once, and a shelf shown again reads it afresh.
- The kind pages embed their own kind's shelf beside their built-in choices:
  Dock, App launcher, Notifications & pop-ups (`notification`, `osd`), Quick
  settings (`sidebar`), Clipboard and Lock screen.
- Desktop > **Desktop parts** (`pages/Parts.qml`, `schema/parts.js`) has a
  section for every kind `kindPage` sends to `parts`, wallpaper picker,
  overview and power menu among them.
- Desktop > **Subshell settings** (`pages/SubshellSettings.qml`) draws the
  `settings` contributions, with its schema from `schema/ItemSchemas.js`.
- The Bar and Subshells galleries show an item only when its bar, or its whole
  desktop, is on disk (`components.js` `complete`); one installed for a single
  part shows on that part's page.
- Launchers that come with Ryoku or a subshell have no pictures, only a live
  `Preview.qml`. `components/launcher/LauncherThumbs.qml` draws each once out of
  sight and gives its tile the still.
- Desktop > **Subshells** lists each installed item's presets
  (`PresetGroup`), and the Bar and Subshells pages list the parts the item in
  use brings, each opening the page that chooses it.
- Every store item's design gallery and detail show its provenance as Marks
  (`components/shells/StoreProvenance.qml`): **Upstream** when the catalogue's
  `upstreamTracked` is true, then **Official** or **Community** from its
  `official`; a catalogue without `official` shows none.

## Schemas

A page's rows live in `schema/<page-id>.js`, a `.pragma library` file with:

- `title` and `lead`, the page head.
- `sections`: `[{ id, title, missing }]` in reading order. `missing` is the line
  shown when the window manager hides every row of the section.
- `rows`: one object per setting, in reading order within each section.
- `related`: page ids to link at the foot.

Desktop parts and Subshell settings build their schema from the shells index:
`schema/index.js` `forFile(file, shellsIndex)` calls their builder, and search
passes the index it reads.

A row:

| Field | Meaning |
|---|---|
| `id` | the row's id, unique on the page; deep links and search land on it |
| `section` | the section it sits in |
| `label`, `detail` | the row's name and one line about it |
| `keywords` | extra search words, English |
| `control` | which control draws it (below) |
| `bind` | where its value is read and written (see "Binds and stores") |
| `default` | the value Reset puts back; desktop rows take the provider's default when they have none |
| `more` | `true` folds it under More options |
| `when` | `{ bind, is: [values] }`: shown only while that value is one of `is` |
| `needs` | gates on what the system can do (below) |
| `template` | `true` keeps it out of the drawn rows; the page draws it and the row only feeds search |
| `changeLabel` | the name the notice and Recently changed use, when `label` alone is unclear |
| `options` | `[{ value, label }]` for `segmented` and `picker` |
| `min`, `max`, `step`, `unit`, `pct` | for `slider` and `stepper`; `pct` shows a 0 to 1 value as a percentage |
| `placeholder`, `mono` | for `text` and `path` |
| `command` | the argv an `action` or `handoff` row runs |
| `link` | the page or `page/row` a `link` row opens |
| `actionText` | the plaque's word for `action`, `handoff` and `link` rows |
| `activatable` | `true` makes a `custom` row clickable as a whole |
| `unavailable` | a reason shown in place of the detail, with the control disabled |
| `names` | adds names from the shells index to the search words: `items` every item, `kinds` every component kind, or a kind id for that kind's parts |

`components/RowControl.qml` draws the control from `control`:

| `control` | Draws | Writes |
|---|---|---|
| `toggle` | a toggle; the whole row toggles it | `true` or `false` |
| `segmented` | a segmented control over `options` | the chosen option's `value` |
| `picker` | a picker over `options` | the chosen option's `value` |
| `slider` | a slider with its readout | a number |
| `stepper` | a stepper you can type into | a number |
| `text` | a text field, written when editing ends | a string |
| `color` | a colour field with the palette's swatches | `#rrggbb` |
| `chord` | a key chord recorder | the chord, or `""` when cleared |
| `path` | a file or folder field with a chooser (`kind`, `nameFilters`, `asUrl`) | a path, or a `file://` URL |
| `action` | a plaque that runs `command` | nothing |
| `handoff` | a plaque with an open-in-new mark that runs `command` in another app | nothing |
| `link` | a plaque that opens `link` in Settings | nothing |
| `custom` | the page's own component for this row id (`SettingsPage.controls`) | whatever it commits |

A custom control's root may declare `property var row`, `property var value`
and `property var commit`: `RowControl` fills in the row, keeps `value` bound to
the stored value, and hands over `commit(v)`, which writes through `Changes`.
A `function activate()` runs when an `activatable` row is clicked. Every built-in
control is held to the stored value, so Undo, Reset and a failed write all show
on it at once.

### Gating

A row is shown only when the system can back it, never dead. `rowAvailable()`
in `Hub.qml` checks, in turn:

- `needs.cap`: the window manager claims the capability.
- `needs.hostCap`: `ryoku-host capabilities` reports it supported (`users`,
  `snapshots`, `aur`), through `Singletons/Host.qml`. One name or a list.
- a `link` row's target page is available.
- `needs.ruleAction` and `needs.layerRule`: the provider lists that window rule
  action, or that layer rule field or action.
- a `desktop` row: the provider models the key and the store holds it.

Search applies the same gate, so it never offers a row that is not there. `when`
is not a gate: it shows a row only while another value is right (blur size
while blur is on), and search still finds the row and lands on the row it waits
on.

### Search keywords

Search indexes three things per page: the page itself (its title, its registry
`keywords` and its category), each section (landing on its first row), and
each available row (its label, detail, `keywords` and option labels). Titles and
labels are indexed in English and in the current language, so either finds a
row, and keywords stay English. Write keywords for the words people type when
they do not know Ryoku's name for a thing ("transparency" on the opacity rows,
"potato" on low power mode).

## Binds and stores

A row's `bind` names a store and a key. `Changes.value(bind)` reads it,
`Changes.set(bind, value, label, pageId)` writes it, and `bind.fallback` is
what an unset key reads as.

- `{ store: "settings", key }` is the shell's own settings (`shell.json`). The
  daemon owns the file, its schema and its validation, so Settings never parses
  or writes it: `Singletons/Settings.qml` reads the `settings` topic through
  `ShellSettings` and writes over the bus as `settings.patch` calls, batched and
  acknowledged. A write the daemon does not answer in time fails. `bind.after`
  names a daemon verb to run once the write has landed (the bar style runs
  `shells commit`).
- `{ store: "desktop", key }` is the window manager's neutral store
  (`~/.config/ryoku/desktop.json`). Keys drop the `desktop.` prefix; `wm.<name>.`
  keys keep theirs. An edit goes live through `ryoku-hub desktop preview`, is
  saved with `ryoku-hub desktop save` once edits pause, and the active provider
  writes its own config from it. `ryoku-hub desktop defaults` gives the
  defaults Reset uses.
- `{ store: "command", get: [argv], set: [argv] }` reads a value by running
  `get` (once, parsed as JSON when it is JSON) and writes it by running `set`
  with the value in place of `"{value}"`, or appended when there is none. The
  value is read again after every write.
- Any other store name is a page store: a QML object the page registers for a
  source that is neither of those (a file, a daemon topic, a set of
  `ryoku-hub` calls).

### A page store

A store is a `QtObject` in the page's `components/<page-id>/` folder with:

- `read(key)`: the current value, `undefined` until known.
- `write(key, value, done)`: apply the value, then call `done(true)` or
  `done(false, error)`. Call it exactly once per write, also when the user
  cancels a prompt the write raised: until it is called there is no notice and
  Settings keeps waiting for the store on quit.
- `unsettled` (optional): `true` while a write is still going, so quitting
  waits for it.
- `flush()` (optional): send anything held back, called on quit.

It calls `Changes.touch()` whenever its source changes, so every reader
rebinds, and registers itself with `Changes.registerStore(name, store)` in
`Component.onCompleted`. The page creates it with
`Changes.ensureStore(name, Qt.resolvedUrl("../components/<page-id>/<Name>Store.qml"))`
and reads it as `Changes.stores[name]`. `ensureStore` builds the store in
`Changes`' own context, so it outlives the page and Undo still works after you
leave. `components/performance/PerformanceStore.qml` (a JSON file kept key by
key) and `components/graphics/GraphicsStore.qml` (`ryoku-hub gpu` calls, with
prompts and a Needs you probe) are the two to read first.

## Changes

`Singletons/Changes.qml` is the one write path. A row that writes anywhere else
looks fine and never reaches the desktop, and it gets no Undo.

- **A change applies when it is made.** Shell settings and window manager rows
  apply and announce at once. A command or page store write announces only
  once the store reports success, since it can wait on a password prompt or
  fail.
- **Every change gets a notice with Undo.** A placard at the foot of the window
  says "<label> changed" and offers Undo while it drains. A drag or a held key on
  one setting is one change and updates its own notice. A change with a notice
  of its own (`Changes.set`'s fifth argument, already translated: a list item
  added or removed, a design put on) gets its own placard and never merges.
  Home keeps the session's recent changes with Undo too.
- **Undo puts back only what that change changed.** For a list or a map it
  restores the items that change touched and keeps later changes to the same
  value.
- **Ctrl+Z is scoped to the page.** On a page it undoes the newest change made
  on that page; on Home, the newest of all.
- **A failed write changed nothing.** Its notice closes, its Undo entry is
  withdrawn, the control goes back to the stored value, and the row shows the
  error with Retry. Home lists it under Needs you as "<label> did not change"
  with Retry. A failed window manager save also puts the old value back live.
- **Changed and Reset.** A row whose value differs from its default shows
  Changed and a reset plaque; Reset is an ordinary change, so it can be undone.
- **Several settings as one change.** `Changes.setMany(parts, pageId, label,
  notice)` writes `[{ bind, after, label }]` together: one notice, and one Undo
  puts every part back. Reset page and presets use it.
- **Quitting flushes.** Closing the window, from the close plaque, Escape or the
  compositor, sends every pending write, calls each store's `flush()`, and quits
  once nothing is unsettled. A dead daemon or backend cannot hold the window
  open: the wait is capped at a few seconds.

### Long work

A write or an action that can take a while says so where it was started, under
its row or in its dialog: nothing for the first second, then the Working mark
with a word for what it is doing, and past ten seconds a progress blade with
Cancel when the job can be stopped (or a line saying how to stop it when it
cannot). An error says what happened and offers Retry. There is no shared
component for this, so a page copies the pattern from the closest one:
`components/backup-import/WorkLine.qml` for a job the page runs itself,
`components/add-ons/TaskLine.qml` for a task object that reports `working`,
`longRunning` and `cancellable`. A package install, update or removal that
prints gpk's progress events runs in `Ryoku.Ui`'s `PackageJob`, which Settings
and Ryostore share, under `components/installed-apps/JobLine.qml`, whose
counts fill the blade.

### Ryoku apps

Apps › Ryoku apps (`pages/RyokuApps.qml`) lists optional apps from `ryoku apps
list --json`. RyoManager and Ryostore ship with the desktop. The store keeps
their `builtin` entries in the full catalogue so Installed apps can recognise
their launchers, but leaves them out of both sections and the installed count.
The page shares `InstalledAppsStore.qml` and its one running job with Installed
apps. It runs `ryoku-host apps --stdin-cancel ryoku install|update|remove <id>`.

### Oni Helper

Apps › Oni Helper (`pages/OniHelper.qml`) shares the installed helper's
switches with Ryoni. Open it with `ryoku-shell hub open oni-helper`. The
model button opens Ryoni's harness and model chooser. If the user service is
stopped, Start enables it at sign-in. The page links to the installation guide
if the standalone helper is missing or out of date.

`oni-helper browser list` discovers browsers without changing them.
`browser status` supplies the saved preferences and live connections.
Only a helper-capable extension reports a connection. The palette-only
extension has the same ID. Desktop repair preserves a healthy managed Oni
launcher so both features can share the native host.

Chromium can request a signed local extension when one is available.
Manual setup connects the selected browser and, after confirmation, copies
the path and opens its extension manager. Copy path alone leaves the browser
untouched. Firefox, Zen and LibreWolf share a native host. Their unpacked
add-ons need to be loaded again when the browser restarts.

Run `python3 tests/oni-helper-page.py` for the isolated controls test.

### Installed apps

With RyoManager installed, Installed apps and At sign-in open there
(`ryomanager --page storage/apps`, `ryomanager --page startup`) and Settings
shows them as hand-offs. `Hub.qml` looks for `ryoku-manager` at startup and
calls `Registry.useManager(on)`. Without it Settings draws its own pages,
described here. Hidden apps stay on the Launcher page either way.

Apps › Installed apps lists every app app search can open, read from
`gpk apps --json` (`components/installed-apps/InstalledAppsStore.qml`, one row
per shown desktop entry), without Ryoku's own apps. `apps.js` holds the pure parts (size groups, source kinds,
the space overview that counts each package once, the commands) and
`apps.test.mjs` covers it; the progress events are read by `Ryoku.Ui`'s
`PackageJob` and `lib/jobevents.js` (`jobevents.test.mjs`).
Show in app search writes the launcher's `hiddenApps` (the `launcher` store),
so it has Undo; a launcher style that cannot hide apps disables it. Remove
first runs `gpk remove -m <manager> --json` as the reader: a package others
need (`required_by`) is never offered, the row names them instead. Otherwise
the confirmation names the apps of the same package and the space that comes
back, and the removal runs where it may: `pkexec ryoku-host apps --stdin-cancel
remove --manager <m>` spawned by Settings itself (so polkit's keep lasts the
session; Cancel closes its stdin), `gpk remove -m flatpak|local --yes --events`
as the reader (Cancel sends SIGTERM), or the AUR in a terminal. The store asks
`gpk --version` first: a gpk older than 0.7.0 takes `apps` for a search, so the
page says plainly that listing apps needs gpk 0.7.0, which comes with the next
update, and points at Updates; Ryoku apps still lists its own. Output that is a
package search rather than desktop entries reads the same way, never as an
empty list.
`tests/ui/installed-apps-flow-probe.sh` drives the job and its line with a
stand-in pkexec and ryoku-host.

## Subshell settings and presets

Desktop › Subshell settings (`pages/SubshellSettings.qml`) lists every
installed subshell that brings settings, read from the shells index
(`store/shells.json`); Ryostore items installed but not in the index yet are
listed too, and the index is asked to sync. Each opens its own page,
`components/shells/ItemSettingsPage.qml`, with a back plaque, and Escape returns
to the list. A subshell whose `[shell.settings]` names an IPC call keeps
"Its own settings window", shown only while it is in use when it sets
`requiresSubshell`. The page names no item: a store item that adds
`data/settings/<id>.json` gets its page with no Settings change.

`schema/ItemSchemas.js` turns the `settings` contributions into schemas.
`schemas(index)` gives one per item and `page(index)` the one search indexes;
row ids are `<contribution>/<page>/<row>`, so search opens the item's page and
lands on the row. A descriptor (format in `docs/subshells.md` and the component
contract) maps to Settings' rows:

- Controls are `toggle`, `segmented`, `slider`, `stepper`, `picker`, `text`,
  `path` and `chord`. A row with any other control, `color` included, is left
  out, and fields the format does not name are ignored. Size caps are the
  launcher descriptor's (`LauncherSettings.js`).
- `store: "item"` binds rows to the `items` page store
  (`components/shells/ItemStore.qml`), key `<item>/<dotted key>`, which saves
  `~/.config/ryoku/subshells/<item>/settings.json` atomically, as the launcher's
  store does.
- `store: "shell"` binds rows to `shell.json` `<prefix>.<key>`. A key under
  `theme.` or `designs.`, `subshell`, or a kind's select key is refused, so a
  subshell never changes the palette, light or dark, the design, or which parts
  are chosen.
- A contribution with an `entry` is the item's own page, following the dock
  options contract (`page`, `pageRequested`, `config`; `config` is an object
  with `get(key, fallback)`, `set(key, value, label)` and `values`, over the
  item's store). It loads only while the item is unpacked and the page is on
  show. Settings does not have the desktop's modules on its import path, so an
  entry that imports them fails to load, says so, and the descriptor rows stay.

Desktop › Subshells shows each item's presets with
`components/shells/PresetGroup.qml` (`PresetGroup { item: <index record> }`).
A preset is `{ components: { <kind>: <id> }, settings: { <key>: value } }`;
the kinds table says where each kind's choice lives (`shell.json` or
`launcher.json`), and a widgets or data kind is mentioned, not chosen. Apply
writes every choice and setting with `Changes.setMany`, so Undo puts the whole
desktop back; its last shell write runs `shells commit`, and so does its Undo.
A preset that needs a part this computer does not have names it and cannot be
applied; Settings installs nothing. A preset shows In use when
every value matches; `<item>-default` is the complete desktop, which also sets
`subshell`. Its pictures come from the catalogue's `preset` previews and open
in the shared picture dialog.

## Needs you

Home's Needs you section lists what waits on the user: an update that is ready,
the items in `Singletons/Attention.qml`, and failed writes.

An item is `{ id, title, detail, actionText, page, row, command, args }`, with
English strings that Home translates and fills `%1`, `%2` into from `args`. Its
action runs `command` when there is one and otherwise opens `page/row`; the row
itself opens the page.

- The registry's `attention` probes run once when Settings opens. A probe is a
  command that prints nothing, `null`, `false` or `{ "pending": false }` when
  nothing waits, or a JSON object whose fields override the registry entry's.
  `ryoku-hub wm pending`, `gpu mode pending` and `gpu mux pending` keep a switch
  that waits for a log out or a restart listed after Settings was closed and
  opened again. `ryoku doctor --pending` lists what the last doctor run found
  broken.
- A page raises and clears items as it acts (`Attention.raise(id, item)`,
  `Attention.clear(id)`), or runs a registry probe again after it changed what
  the probe reads (`Attention.probe(id)`).

## Window manager rows

A window manager provider declares the settings only it has as rows from its
`schema` verb (`docs/compositors.md`, `docs/adding-a-window-manager.md`).
`Singletons/ProviderSchema.qml` reads them once from `ryoku-hub desktop schema`,
with the list of what it cannot honour from `ryoku-hub desktop unhonored`.

`registry/provider-map.js` places each row on a page and section by the row's
`page|tab|group` tag (a row with no page counts as `windowmanager`), trying the exact tag
first, then the tab with any group, then the group on any tab, then anything on
that page; `byKey` places one row by its store key. A `null`
place drops the rows because a page draws them itself (App rules edits shell
layers on its own). A third element gates the rows on a capability when the
row names none. `normalize()` turns a provider row into a schema row: `ctl`
picks the control (`sw` a toggle, `slid` a slider, `step` a stepper or a
slider for fractions, `seg` and `chips` a segmented control or a picker when
the labels are long, `pick` a picker, `text`, `color`, `action`), `adv` becomes
`more`, `caps` becomes `needs.cap`, and the row binds to the `desktop` store.

`SettingsPage` joins these rows to the schema's on the page they were placed
on, and search indexes them the same way. A provider row whose tag the table
does not know is left out; run Settings with `RYOKU_HUB_DEV=1` and it logs
every such row's key.

## Search

`Hub.qml` builds the entries the first time search is used (the field focused
or a query typed) and rebuilds them once per change after that. They come from
the registry, every available page's schema
(through `schema/index.js`), the provider rows and the Ryogami hand-offs, and
hands them to `HubSearchIndex` from `Ryoku.Text`, which ranks them. Its synonym
table sits in `Hub.qml` (`transparency` for `opacity`, `keybind` for
`shortcut`). `_` and `-` split words, so `wpa_supplicant` finds what `wpa
supplicant` would. Words are letters and digits in any script, compared with
full case folding ("Straße" is "strasse") and, at a slightly lower score,
without accents, so "unscharfe" finds "Unschärfe". Japanese, Chinese and Thai
run words together, so a query is also found inside a longer run:
"ショートカット" finds "キーボードショートカット". The query is split into words
the same way, and `ryoku/shell/plugin/tests/tst_hubsearch.cpp` holds the
ranking to small English, German and Japanese entry sets.
Results are grouped by page, each with its
"Category › Page › Section" crumb. When nothing matches, the pages that match
the first three letters of a word in the query are offered instead. Choosing a
result navigates to its page and row, or runs a hand-off.

A row with `template: true` is how a page puts what it draws itself into
search: landing on one scrolls to its section, and opens More options when the
row is `more: true` and the section has bespoke content there.

## Adding things

### A row

1. Add it to `rows` in `schema/<page-id>.js`, in the section and place it
   should read.
2. Pick the `control` from the table above, and bind it to the store that
   really holds the value. A shell setting is validated by the daemon when its
   namespace is one the daemon owns a schema for (`ryoku/shell/ipc/settings.go`),
   and a renamed or removed key needs a doctor reconciler (`docs/updates.md`). A
   new window manager setting needs the provider to model it
   (`docs/compositors.md`).
3. Gate it with `needs` when not every system can back it, and use `when` when
   it only means something while another setting is on.
4. Write `label`, `detail` and `keywords` for someone who has never seen the
   setting. `title`, `lead`, `label`, `detail`, `missing` and `actionText` are
   picked up for translation as written (`docs/i18n.md`); text you build in QML
   goes through `I18n.tr`.
5. Open the page from search with a few of the words someone would type, and
   change the value: the control moves, the notice offers Undo, and the change
   is live on the desktop.

### A page

1. Add the page to `pages` in `registry/registry.js` and its id to its
   category's `pages`, in the order it should be listed. Gate it with `needs`
   when it only means something on some systems.
2. Write `schema/<page-id>.js` and add it to `byFile` in `schema/index.js`, or
   search never reaches its rows.
3. Write `pages/<Name>.qml`, the `file` the registry names. A page made only of
   rows is a `SettingsPage` with its `pageId` and `schema`
   (`pages/WindowStyle.qml`). A page that needs more wraps one in an `Item`
   that declares `required property var hub` and `function focusRow(rowId)`
   (passed on to the `SettingsPage`), and gives the `SettingsPage`:
   - `controls`: row id to `Component`, for `custom` rows.
   - `bodies` and `footers`: section id to `Component`, drawn above or below the
     section's slab.
   - `slabBodies`: drawn inside the slab, above its rows.
   - `moreBodies`: drawn inside More options, after its rows.
   - `stateLine`: the line under the lead.
   - `adaptRows`: a function from rows to rows, applied after the provider rows
     join, when the page reshapes them. Game bar uses it for rows that need
     several switches on: such a row lists them in `whenAll`, outermost first,
     and `adapt()` in `schema/game-bar.js` sets its `when` to the first one that
     is off, so the row waits on that switch and a deep link lands on it.

   A page can also pass a schema it builds from live data, as Graphics does from
   what the cards report. A page that is one large surface (Displays, Keyboard
   shortcuts) draws the head, index and sections itself from its schema and
   keeps the same `focusRow` contract. Use `template: true` rows for what the
   page draws itself, so search still lands on it. A page with a sub-view of its
   own adds `function back()` and returns `true` when it stepped out of it.
4. Give it a summary line in `registry/summaries.js`: a fixed line in `still`,
   or a case in `pageSummary` that reads live state through `ctx`.
5. Put its own parts in `components/<page-id>/`, with a `qmldir`.
6. Confirmations go through `hub.confirm(options, yes, no)`, which draws over
   the whole window (`options.timeout` counts down and answers no by itself);
   popovers and pickers take `hub.overlayItem` as their `overlayParent`.

### A store

Write it as described in "A page store", register it, create it from the page
with `Changes.ensureStore`, and bind rows to `{ store: "<name>", key }`. Report
every write through `done`, and set `unsettled` while one is in flight. If the
store's source can change outside Settings, watch it and call `Changes.touch()`
when it does.

### A window manager row

The provider adds the row to its `schema`. When its `page|tab|group` tag is new,
add one line to `table` in `registry/provider-map.js` naming the page and a
section that page's schema already has.

### A Needs you item

For state that outlives the window (a switch that waits for a log out), add a
`ryoku-hub` command that prints the pending state as JSON and an entry to
`attention` in `registry.js` that runs it. For state only a page knows, raise
and clear the item from the page.

## Verifying a change

- **QML loads.** `bin/ryoku-dev-lint-qml ryoku/hub/quickshell` fails on the
  qmllint findings that mean a file will not load (a handler with no signal, a
  property that does not exist, a type that is not a type, a parse error). It
  resolves `Lithic`, `Ryoku.Ui` and `Ryoku.Text` against the installed modules,
  so run it after `ryoku/shell/deploy.sh`. CI's QML Lint job runs qmllint on the
  changed files with syntax errors fatal, plus `bin/ryoku-dev-verify-qml-bindings`,
  which the pre-commit hook runs too.
- **The backend.** `go build ./... && go vet ./... && go test ./...` in
  `ryoku/hub/backend`, as the Go unit tests workflow does.
- **The JavaScript helpers.** `tests/shell-unit-tests.sh` runs every
  `*.test.mjs` under `ryoku/shell`, `ryoku/hub` and `ryoku/ui` with node. In
  Settings that covers the pure helpers that have one beside them, such as
  `Singletons/SettingsWrites.test.mjs` (how shell settings writes are batched
  and acknowledged) and the Displays arrangement model. A new helper with
  arithmetic in it gets a test there; the runner finds it by name.
- **The Lithic components.** A change under `docs/lithic/library/qml/Lithic`
  runs its behaviour tests (`docs/lithic/working.md`):
  `QT_QPA_PLATFORM=offscreen "$(qmake6 -query QT_HOST_BINS)/qmltestrunner" -import docs/lithic/library/qml -input docs/lithic/library/qml/tests`.
- **Every style.** `tests/ui/style-faults.sh` opens every page in Lithic,
  Material, Adwaita and Fluent with its backends stubbed, and fails when words
  overlap, spill or leave their shape, or two buttons lie over each other. Name
  a style to check only that one; `STYLE_FAULTS_WIDTH=760` checks one other
  width. It cannot see ugliness: look at the page too.
- **The page itself.** Deploy with `ryoku/shell/deploy.sh` and open the page
  with `ryoku-shell hub open <page>/<row>`, or run
  `qs -p ryoku/hub/quickshell` from the checkout and open it
  with `qs -p ryoku/hub/quickshell ipc call nav open <page>/<row>`. Search for
  the row too. Change it, undo it from the notice and with Ctrl+Z, and check the
  desktop really changed. With `QT_FORCE_STDERR_LOGGING=1` the QML warnings stay
  in the terminal.
