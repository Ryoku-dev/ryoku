# Changelog: ryoku/shell/

## Unreleased
- **Pointing at the right side of the bar switches panels too.** With a panel
  open, the network and volume button, the battery and the VPN ignored the
  pointer, and only a click opened them.
- **Void: apps opened from the shell start in your home folder.** They started
  in the shell service's own folder, so a terminal opened from the launcher sat in
  `~/.config/service/ryoku-shell`.
- **A window manager provider from outside Ryoku keeps its settings.** The shell
  only asked the providers on its own list which settings they have, so under any
  other one Settings hid nearly every row a compositor writes.
- **Internet Angel's quick settings stay open under another bar (#1369).** On
  Hyprland the panel showed for a moment and closed again. The same goes for
  other sidebars that open a window of their own.
- **A click on empty desktop now lets a selected icon go (#1372).** Outside the
  editor the highlight stayed until the icon was opened.
- **An app you do not have no longer reads as "Enabled".** In the list of apps
  that follow your colours it now says "Not installed".
- **An app's name in the dock is no longer hidden behind a window.** The name
  shown when you point at a dock icon sat below your windows, so a window near
  the dock covered it. It now shows above them, while the dock itself still
  stays below.
- **The desktop's right-click menu has a "Power…" row.** It opens the power
  menu: lock, log out, suspend, restart and power off.
- **The Stage Editor's preview keeps the bar.** The desktop covered it while
  editing, so the card did not show what the screen would look like.
- **AV1 video wallpapers decode on the graphics card when it can.** A 4K AV1
  clip took nearly two processor cores in software.
- **The Stage Editor shows a Wallpaper Engine wallpaper in its preview (#1340).**
  The card was empty while the live scene stayed full screen behind it, so
  nothing could be placed against the picture. It shows the scene's still now.
- **A video wallpaper no longer falls back to the full-size original after a
  monitor is replugged.** If the exact smaller copy is missing but a bigger one
  exists, that one plays.
- **Video wallpapers use much less of your CPU and GPU.** Each frame now stays
  on the graphics card from decoding to the screen instead of being copied out
  and back. The old way still plays the video where the card or the compositor
  cannot share frames, and for a wallpaper set to Fit. A video that can no
  longer be decoded or shown is restarted instead of staying frozen.
- **Plugging in a keyboard no longer shows a false Lock Off pop-up.** When the
  shell reads Caps, Num or Scroll Lock from keyboard LEDs, it checks every
  matching light together, gives a newly connected keyboard a short settle
  window, and still shows a normal lock change right away.
- **Video wallpapers no longer pile up on one monitor.** When a monitor was
  unplugged, its video moved onto another one and played there unseen. It now
  waits until its own monitor is back.
- **Each monitor's video wallpaper gets its smaller copy.** Setting a video on
  one monitor stopped the copy still being made for another, which then kept
  decoding the full-size original.
- **Orpheus shows the active Bluetooth audio profile.** Look below the battery
  percentage to see whether your headphones are in stereo or hands-free mode.
- **The notification bell no longer has its edge clipped by the unread count.**
  The count badge overlapped the bell by four pixels, so the icon looked
  squeezed. It now sits beside the bell with the same small gap the other bar
  badges use.
- **A newly picked wallpaper folder shows its pictures at once.** The picker
  went on showing the old folder until a restart, because Ryogami read the
  setting back before it was saved. "Optimise" follows the new folder too.
- **Switching folders or pressing Refresh during a scan ends right.** The older
  scan could finish last and bring the old folder back, and Refresh could leave
  cards without pictures. Scans now run one after the other, once per change.
- **A wallpaper folder that is a link shows its pictures.** A Wallpapers folder
  linked to another disk listed nothing. Ryogami now looks inside, and keeps
  writing the path the way you picked it.
- **The picker keeps up when your wallpaper folder is replaced.** A folder
  deleted, renamed or on a drive that was unplugged left the list frozen until a
  restart. It now empties, and fills again when the folder is back.
- **Your wallpapers are found on a desktop in another language.** The picker
  reads where your Pictures folder is even when the session does not say, and an
  empty Wallpapers folder there no longer hides the one that has your pictures.
- **Picking a folder no longer rewrites what is in it.** With "Auto-optimise
  new images" on, the pictures already in a folder you chose could be re-encoded
  as if they had just arrived. Only pictures added afterwards are now.
- **Your home and Pictures folders are never converted on their own.** With
  your home folder, your Pictures folder, or one that contains them, picked for
  wallpapers, "Auto-optimise new images" would have turned every screenshot and
  photo you saved there into WebP and moved the original to the trash. Automatic
  optimising and recolouring now stay off there; Pictures/Wallpapers is
  optimised as before.
- **Changing the wallpaper folder no longer leaves the old watch behind.** The
  picker could then miss the new folder being renamed, or leave a request
  unanswered.
- **A favourite stays a favourite through Optimise.** Optimising while the
  picker was still reading the folder could drop the heart from a picture.
- Reload videos can play sound on one display. Sound stays off by default.
- **A subshell can dress your apps in its own colours.** Terminals, GTK and Qt
  apps, folder icons and window borders take the palette the subshell asks for
  while it is the one you use, and go back to the desktop's when you leave it.
  Shima's ANSi and NiHiL do this, with a switch in their settings.
- **The Stars visualizer now runs on the GPU, rests on silence, and stays behind desktop widgets.** It draws the whole night sky, constellations, and shooting stars in a single fragment shader (`stars.frag.qsb`) instead of a CPU Canvas, stops animating when no music plays, when the screen is locked or dark, or when the PC is idle, and sits above Stage backgrounds while staying behind the calendar, subject layers, and other desktop widgets.
- **Sharpening a video no longer replaces another film.** The sharpened clip
  took the name next to its own, which could be another film of yours, or the
  clip itself, and that one was gone for good. It now takes the next free name
  beside the clip, and what you kept stays where it was.
- **Sharpening a video works again on systems with ffmpeg 9.** The frame step
  asked ffmpeg for an option ffmpeg 9 no longer takes, so sharpening ended in
  an error before a frame was read. It now asks in the wording every ffmpeg
  since 5.1 answers to, and every frame still comes out exactly once.
- **Ryogami's hidden working files take names of their own.** The hidden file
  beside your picture or clip had a name anyone could guess, so a file or link
  of yours under that name could be emptied, removed or written through, and a
  very long file name stopped the job. Each one is now made under a name only
  Ryogami holds, and a long name still fits.
- **Closing Ryogami right when a picture is saved no longer leaves an empty file.**
  Ryogami skipped that picture forever before, now it converts it next time.
- **Stopping a video while it is being sharpened clears up after itself.**
  The loose frames stayed on the disk when you stopped a video: about 1800
  pictures and 700 MB for a one-minute video in our measurement. They now go
  once the job has stopped. A video that was finished was sometimes reported
  as an error, even though the new file was there; that no longer happens.
- **The update confirmation card can list files.** When a checkout update names
  the untracked files it needs to back up, the card shows the full scrollable
  list instead of a shortened line. Scroll it with the arrow keys, Page Up,
  Page Down, Home or End, then use Tab to choose an answer.
- **A converted video stays your wallpaper.** Converting deleted the old file
  while the desktop still looked for it: the next login began grey, then another
  picture took its place, and the video was gone from your favourites.
- **Optimising no longer replaces another picture.** A picture in the wallpaper
  folder could be replaced by another of the same name when images were
  optimised, and was gone for good. If the name is taken, both now stay.
- **Stopping Ryogami while it shrinks a picture keeps your wallpaper.** The
  old file used to go to the trash before the new one took its place in the
  saved state, so an interrupted run could leave the desktop naming a file
  that was gone and waking to an empty background. The state now moves
  before the old file leaves; if the trash refuses, both pictures stay.
- **The first switch between light and dark on a new account repaints at once.**
  The file that holds the choice did not exist yet, and the shell did not count
  its first appearance as a change. The look stayed as it was until the second
  switch.
- **The password window no longer vanishes after the last wrong password.** It
  used to close without a word. It now stays, shows what the system says about
  it, for example that the account is locked and for how long, and waits for you
  to close it.
- **The password window says when your account is locked.** The system sends two
  lines about it, and the window showed only the second, "(10 minutes left to
  unlock)". It now shows both, in the system's own words.
- **A subshell's own password window says when your account is locked too.** Most
  subshells that draw their own window left those lines out, so a locked account
  looked like an ordinary password question. The lines now stand before the
  request itself.
- **Closing the password window is no longer a wrong password.** Cancelling the
  Ryoku password prompt three times used to lock the account as if the password
  had been wrong three times, and the right password was then refused for ten
  minutes. A cancelled prompt now leaves its authentication helper to its own
  five-minute timeout instead of shutting it off in the middle of a sentence,
  and pkexec reports the request as dismissed rather than failed.
- **Two programs can ask for your password at the same time.** The second request
  used to replace the first one's window, so the first program waited for an
  answer that could never come. The second window now opens when the first one
  has ended.
- **The password window takes a third try after two wrong passwords.** After the
  second wrong password its field and button stayed off and only Cancel worked,
  so even the right password could not be typed. The field now comes back each
  time the password is asked for.
- **Login no longer waits for the sound system (#1310).** The desktop asked for
  the volume up to five times, two seconds each, before it started the shell, and
  a login restart did so twice. It reads the volume in the background now,
  asks again until the sound system answers, and that first answer shows no
  volume pop-up.
- **Workspace tooltips no longer linger on the Orpheus bar (#1318).** With
  auto-hide on, a workspace tooltip and the slot's hover mark could stay on
  screen after the pointer left the bar. The invisible strip that keeps the bar
  open while you hover it lay over the bar and swallowed the hover ends of the
  items under it; it now reads from the bar's own layer instead. Hovering keeps
  the bar in view, the top edge still reveals it, and tooltips, clicks and the
  recording bubble work as before.
- **Peek on hover works on the Orpheus bar while auto-hide is on.** The setting
  did nothing then: the same strip kept the pointer from the middle island, so
  its page never opened.
- **Lock-key pop-ups work when the compositor does not report lock state.**
  The shell reads the keyboard LEDs without binding the keys, and only shows
  a pop-up when a known LED changes.
- **No duplicate notification pop-ups when the active bar style draws its own.**
  If a bar style or subshell owns `notifications` (such as Minflair) and
  `designs.notification` also points to a store card, Ryoku's built-in
  notification column now stays hidden so only the active style's pop-up is
  shown.
- **Parallax float no longer redraws the whole shell.** Each small step of the
  float idle motion made every shell window draw again, bars included, which cost
  GPU time. The float alone no longer redraws the rest of the shell, and it looks
  as before.
- **Sun mode turns light again after a night asleep (#1291).** A computer that
  slept past sunset and woke in daylight could stay dark, because the colours
  were picked from yesterday's sunrise and sunset. The theme and the window
  borders now move those times forward to today, as the sunrise timer already did.
- **A click on another display closes an open panel and gives the keyboard back.**
  On Hyprland a panel only noticed clicks on its own display, so a window on
  another one took the click while the typing still went to the panel. The
  Orpheus and Kairos cards, launchers and settings, the clipboard, Quick
  Settings, Kit, Ask, the power menu, plugin pop-outs and the `main` and
  `okshell` launchers now close on that click. Compositors without focus grabs
  behave as before. A panel also closes when the only keyboard goes away
  while it is open, since Hyprland gives the next one to the window behind.
  Ask closes too when the lock screen or a password prompt takes the keyboard,
  and keeps what you typed.
- **Intel GPUs show their real load and their power draw (#1249).** An Arc card
  read a constant 100% and 0 W, and a card on the xe driver showed no load. The
  load now comes from the engine time of each program using the GPU, and the
  watts from the card's energy counter. An integrated GPU has no such counter,
  so it shows its load only.
- **Text copied from kitty and Chromium stays after the app closes (#1280).** Those
  apps offer private formats beside the text, and the clipboard keeper left the
  whole copy alone when it saw one. It now keeps the text and still never keeps a
  copy a password manager marked as secret.
- **Notification pop-ups can stay on one display.** `notifications.screen` in
  `shell.json` takes `all` (the default), `focused`, or a display name such as
  `DP-1`. With `focused` each notification shows on the display you are working
  on when it arrives and stays there, so a later one follows you. A display that
  is not connected shows them on all displays. The notification list, the
  volume and brightness pop-ups and sounds are unchanged, and a bar style that
  draws its own notifications, such as Kairos, still draws them its own way.
- **The Orpheus active workspace mark keeps the same width as the other marks.**
  After a switch the orange mark could stay wider on the right, because the blob
  shader skipped the last size steps of the stretch. Those steps now add up
  until the painted mark matches the slot again.
- **Lithic looks the same everywhere.** Panels and cards have a fine line round
  their cuts, the open view stands on a quiet raised tone, and the accent fills
  only the one main action. The app launcher, the clipboard, the widget panel
  and the desktop editor used to fill what you chose with white or the accent.
- **The welcome tour shows both desktops moving.** Orpheus and Kairos each play a
  short silent recording, side by side, and a click puts that one on, its app
  launcher included; the tour used to leave the other one's launcher behind. A
  page of six wallpapers takes the place of the page that explained words, and
  the whole desktop takes the colours of the one you click. The tour shows once
  more after this update.
- **Quick Settings' Material sliders keep their number clear of the handle.** At
  a low volume or brightness the handle was drawn through the percentage. The
  number now steps past it until the filled part is long enough to hold it.
- **The starting wallpaper has its own name in the wallpaper list.** New accounts
  have the Farnese Atlas there as `farnese-atlas`. An older account finds it first
  in the welcome tour, and picking it adds it to the list. The tour fills the page
  with your own pictures when the shipped ones are gone.
- **Orpheus's bar answers while a card is open.** A click on another bar item
  only closed the open card, so the next one took a second click.
- **A new starting desktop.** New accounts begin with Orpheus over the Farnese
  Atlas, printed as Lithic's dots under a vermilion sun, a clock, the weather
  and a calendar on the desktop, and a dock with the terminal, browser, files,
  Settings and Store. It keeps its shape on any screen
  size. An account that already has a desktop keeps its own; apply **Default**
  in the rice picker to try it.
- **Colours follow the wallpaper from the start.** Ryoku's own colours were the
  default, so a new desktop ignored its wallpaper until you found the choice in
  Settings. A desktop that already wears Ryoku's colours keeps them.
- **The welcome tour's colour choice lasts.** The next wallpaper put it back.
- **The dock's first apps include a file manager.** It looked for an app name
  that does not exist, so a new dock had only a terminal and a browser.
- **The visualizer no longer makes the whole screen redraw.** It was painted
  inside the desktop's full-screen window, so each of its frames redrew the
  monitor and re-blurred every glass window on it. It now has a small window over
  just its own strip, attached to the desktop so it stays behind your apps and
  above the wallpaper, and it looks the same. It goes back to the desktop while a
  widget or an icon sits over it, while you edit the desktop, while niri's or
  Umbriel's overview is open, and while windows use cached blur (xray, or
  translucent tiles with blur on).
- **The all-in-one widget no longer makes the whole screen redraw while music
  plays.** Its bars glide at the monitor's refresh rate inside the desktop's
  full-screen window, so every step redrew the monitor and re-blurred the glass
  over it. The widget now shows in a small window of its own, like the visualizer.
  It looks and moves the same, and comes back to the desktop while you drag or
  resize it, edit the desktop, put something over it or open niri's or Umbriel's
  overview, and while windows use cached blur. The Music widget still draws on
  the desktop.
- **The calendar widget's month no longer runs under its arrows.**
- **The media keys, the bar and the headset follow one player.** A `media` IPC
  target runs play, pause, next and previous on the player the bar shows. A
  player that restarts while paused gets its place back, Ryotunes comes before a
  paused browser tab until something plays, a player on this machine comes
  before the same kind on a phone over KDE Connect, and a player picked in
  Orpheus's media card stays picked.
- **The browser shortcut follows changes to the system browser.** It opens
  the registered app with its own launch options. A browser command you set
  explicitly still takes precedence for that shortcut.
- **An app keeps its icon in Orpheus's launcher after you open it (#1237).**
  The icon fades as the launcher closes and never came back on the next open.
- **A message its app closes stays in the notification history (#1236).**
  Browsers and chat apps close their own notifications within seconds, which
  also cleared the bell and the unread dot. The message now stays until you
  dismiss it.
- **Orpheus speaks your language (#1197).** Its cards, launcher, voice window and
  settings kept much of their text in English in every language. Weekday names
  and the weather now follow the desktop's language too.
- **Changing a 3D wallpaper under the pointer should no longer take the shell
  down (#1224).** Qt 6.12 sends a hover event to the 3D scene after it has left
  its window; the scene no longer takes part in hover at all.
- **Wallpapers with odd signs in the name work again.** A file named with `#`,
  `%`, `?`, a quote, a brace and a few others could leave the background empty.
  The desktop and the overview backdrop now show it, and the desktop's own
  player opens clips with such names.
- **The keyring asks for its password under every bar style (#1203).** Styles
  without frame menus, such as Orpheus and Kairos, had nowhere to show the
  prompt, so the app that asked hung. A card of its own now opens there.
- **The weather finds a place typed in your own language (#1229).** The place
  search asks in the desktop's language first, then in English.
- **A sidebar card keeps every setting it saves (#1230).** A save made while
  another was still being written was dropped.
- **The Sound panel keeps one mute toggle per volume row and clears the
  scrollbar.** The right-side mute button is gone, the left speaker or
  microphone icon toggles mute, and the content leaves a 12 px gutter only
  while the card scrolls.
- **Long-lived shell helpers run in their own user scopes.** The audio event
  watcher, night light backend and KDE Connect daemon no longer inherit
  `ryoku-shell.service`, so their memory is not charged to the shell. The
  audio watcher still stops when the shell daemon quits.
- **Orpheus can show your pinned apps on the bar.** A new Apps module, off by
  default, puts the dock's pins on the bar so the dock can stay hidden. Click an
  app to open it or bring its window forward, middle-click for a new window,
  right-click for the dock's app menu, and drag an icon to reorder. A mark under the icon shows the app has a
  window on that screen's workspace, and each screen's bar marks its own. The
  Modules page pins and unpins apps, and its search finds any installed app, and the pins are the dock's own, so the
  Stage Editor and `ryoku-shell dock pin` change the same list.
- **Computer use shows what it is about to touch.** The screen's edges light up
  while an agent works, a frame closes in on the control it goes for, and a
  step that sends, buys or deletes waits on a card with Yes and No. Stop stays
  in one place for the whole task, and after a stop the pill says you have the
  controls.
- Palette changes update window borders and tabs live when the compositor supports it.
- **Dock icons for apps whose desktop id ends in `.desktop` launch and group
  again.** The dock stripped `.desktop` from every id before asking the desktop
  database, so an id like `ai.opencode.desktop` (from
  `ai.opencode.desktop.desktop`) resolved to nothing and its pinned icon did
  nothing when no window was open. The dock now tries the id as given first.
- **Wallpaper Engine web wallpapers render live.** Web projects such as Matrix
  Rain, Colorful Fluid and Black Hole Simulation now appear in the Workshop tab
  and play on every output through one shared WebKitGTK host. Sound-reactive
  pages receive a live stereo spectrum, properties apply live, canvases use the
  real output scale, each project loads from an item-scoped origin without
  file-origin or network access, its audio follows the mute and volume controls,
  the still stays visible while a view loads or recovers, and a dead web view
  recovers without restarting the other outputs.
- Orpheus settings, quick controls, the calendar and the session menu now use the desktop language, with Spanish translations for the missing labels (#1187).
- About counts physical CPU cores separately from hardware threads (#1186).
- **Recovery no longer stops on Umbriel packages on a niri Void install**
  (#1181). The deploy asked xbps to install umbriel and its portal even when
  UniversalRepository was not configured, and the failed install stopped
  recovery before it could rebuild the shell. Those packages are now skipped
  with a "continuing without" note unless the repository is configured.
- **The Kairos glance weather line speaks your language** (#1170). The condition
  word and the "%1 in %2" sentence stayed English in every non-English UI. The
  shared weather service now translates the condition for every surface, and
  the sentence and the missing weather words are in all catalogs.
- **Joining a 5 GHz network from the Wi-Fi list no longer locks it to 2.4 GHz.**
  Under the iwd backend NetworkManager lists networks you are not on with a
  made-up 2.4 GHz entry, and the shell saved that band into the profile. It now
  skips the band lock when the entry is not real.
- **The shell no longer calls the removed Voxtype setup at login.** The systemd
  unit, the niri autostart and the Void service still ran `ryoku-hub voxtype`,
  which no longer exists and only failed quietly.
- **"Show the bar on" works on Orpheus and Kairos.** Turning a display off in
  Ryoku Settings > Bar did nothing there; their bar now leaves that display
  and comes back when it is turned on again. Store bar styles still need to
  follow the setting themselves.
- **Add app in the desktop right-click menu opens its picker again** (#1164).
  The menu closed before the picker opened and the picker never appeared.
- **Creating or deleting a desktop folder no longer hides the dock** (#1164).
  The folder's rename dialog lifts the whole desktop surface above windows and
  back down; dropping back re-stacked the desktop's wallpaper over the dock, so
  the dock vanished even though it was enabled. The dock now lifts with the
  desktop and settles back above it.
- **Tray icons sent as pixels update again** (#1165). Discord's mute and call
  icons stayed on the first one until `ryoku reload`: the cached PNG kept one
  name, so the model saw no change and QML kept its cached image. The file is
  now named after its contents and the old one is removed.
- **A pop-out plugin opens under any bar style** (#1162). Orpheus, Kairos and
  most Store styles mount no frame menus, so the Emoji picker and other
  pop-out plugins had no way to open. `ryoku-shell plugin <id>` now opens one
  in the middle of the focused screen there; bind it to a key, and press it
  again, Escape or click outside to close it.
- **The AI usage pill refreshes again** (#1150). Its collectors for Claude,
  Codex, OpenCode and Grok left with Rashin, so the pill showed old numbers
  for good. They ship with the shell now and run only while a usage pill is
  shown or after you ask it to refresh. Without them the pill says no
  collector is installed.
- **Umbriel 1.1: agents and shortcuts work as on the other compositors.**
  Full screen works again (it failed on every call), agents can float, tile
  and quietly move a window, push-to-talk shortcuts that run on release are
  offered, and the launcher's frosted card and the Stage Editor's keyboard
  grab are on. Kit's command list no longer marks shared commands as "Only on
  Hyprland, Niri".
- **Umbriel with two displays: agents act on the window they name.** Full
  screen no longer hits the window on the other display, and "this window"
  or a quiet move no longer reaches a window on a workspace you left.
- **Umbriel runs the login helpers.** The keyring default, night light
  restore, snapshot restore offer, welcome tour and the other per-login
  helpers now start there too, and stay when you add your own autostart
  entries.
- **A terminal opened from a keybind finds Ryoku's libei server** on a
  compositor that drops `LIBEI_SOCKET` from what it starts, so OMP's
  `/computer` has input there.
- **On Void with Umbriel, apps opened from the shell find Ryoku's libei
  server.** The runit session start runs from the compositor's autostart and
  now puts `LIBEI_SOCKET` back before it publishes the session environment.
- **On Umbriel, your own shortcuts, autostart entries and Super+Alt+E find
  Ryoku's libei server.** Every command Umbriel starts for Ryoku puts
  `LIBEI_SOCKET` back, autostart entries too, though they start before the
  shell has made its socket.
- **Fedora takes Umbriel 1.1 from Terra's stable packages.** Terra's nightly
  Umbriel stopped before 1.1; the next update swaps it and its portal for the
  stable pair on its own.
- **The Game Bar's tasks card protects Umbriel and the window manager
  providers** from being ended.
- **Workspace numbers sit centred on their mark.** Native rasterisation snaps
  every glyph onto a whole device pixel, and the marks sit at fractional
  positions on the strip, so each number landed a different fraction off its
  own centre. The label is placed on its advance and drawn so the rasteriser
  keeps that fractional position, which gives every digit one centre and one
  rhythm, and keeps a two-digit number inside its mark.
- **Orpheus shows each GPU in the system card.** Integrated and discrete GPUs
  have separate temperatures and usage graphs. The card can use the full
  height below the bar before it scrolls.
- **Orpheus can keep the system tray in a card.** Turn on Collapse tray and a
  tray button on the bar opens every icon, chosen apps can be pinned to the
  bar, and right-clicking a tray icon offers Pin to bar and Open menu. It is
  off by default, so the inline icons stay as they were, now with a
  visible-items limit from zero.
- **Orpheus power card has the keep-running switch for a closed lid.** It
  shares the saved policy through the shell daemon and says when Settings
  also allows it on battery. The default still suspends on battery.
- **A plain `ryoku update` on a source checkout leaves the base system alone.**
  Its Ryotunes step upgraded every system package. It now updates Ryotunes only.
- **Edit desktop** puts wallpaper effects below the preview and the current
  effect's settings on the right. Check model sizes, download and generate in
  one click, or test motion on a live scene. ISNet Anime is an optional cut-out
  model for illustrations.
- **Dock** keeps Apps, Pinned, Design and Settings within reach below the
  preview. Updated end-4-PC docks share their actual placement and pins with
  the editor.
- **Kit's Bots tab works like a part of Ryoni.** Each bot has its portrait, its
  state and what it is doing now. Approvals, failed runs and finished work come
  first, with the buttons to answer them, and the rail counts them. A bot's page
  holds its tasks, next run and last result, with a quick new task. Chat shows
  the reply as it is written, with Stop, formatted answers and a queue for
  messages you send meanwhile. Kit's search finds bots, tasks and coding chats.
- **ZapFast follows the wallpaper palette, light and dark.** Pick the **Ryoku**
  theme in ZapFast under Settings > Appearance > Theme. Matugen rewrites it on
  every palette change and ZapFast reloads it (`matugen/templates/zapfast.json`).
  The toggle is under Ryoku Settings > Appearance > Matugen.
- **Send your rice to the Store from Ryogami.** Open your rice and press
  Submit to the Store. It takes a picture of an empty workspace, lets you add two
  more, and opens the pull request page with the form filled in.
- **Ryostore has rices again.** Installing one adds it to Ryogami and leaves your
  own rices alone. On the unstable channel, Ryostore also shows new work before
  everyone else gets it.
- Key sounds and notification sounds no longer mute a wallpaper's own sound when
  **mute on other audio** is on.
- The laptop screen can turn off when its brightness reaches zero
  (`display.offAtZero`, off by default). Any input brings it back at its lowest
  lit step. It stays on while another display is connected.
- Orpheus lets you choose what a click on the logo opens, in its settings under
  Modules > Shortcuts (`logoAction`).
- The Orpheus logo and shortcuts module can open quick settings, in its settings
  under Modules > Shortcuts (`quicksettings`).
- Bluetooth devices in the sidebar, the bar menu, Kairos and Orpheus say
  Connecting or Disconnecting while the link changes, whichever surface
  started it (#173).
- The clipboard panel has a **Clear** button, also under Ctrl+K. Starred items stay, and Undo brings the rest back for five seconds or until you close the panel.
- **The desktop wears each style for real.** In Material, Adwaita and Fluent
  the sidebar, launcher, dock, pop-ups, notifications, power menu, game bar,
  clipboard, Ryoshot and the Stage Editor use that style's own shapes, sizes
  and motion, without Lithic's rulers, numbers and marks. Orpheus's settings
  do too. Lithic keeps its look.
- Words no longer run over each other or out of their buttons in the Stage
  Editor and bar settings, and a chosen row in Kairos's settings can be read.
- **A shell reload shows a pending update question again.** If the shell
  stays down, the question declines after 30 seconds. Stopping the daemon
  declines it immediately.
- The Orpheus launcher shows up to four lines of an app description, so longer
  ones are no longer cut off after two.
- A failed Ryotunes upgrade leaves the previous launcher available.
- App names in the dock hover label are no longer cut off when the dock is on
  the left or right edge. Very long names end in an ellipsis.
- The wallpaper ripple follows the expanding wave shown in the preview.
- **Ryogami adds five Studio and nine Sand transitions.** Preview the actual
  effect, choose a Ryoku reveal by name or animate only the primary display.
  The filter bar can appear on hover, and search can open with the picker.
- Orpheus cards open under the button you clicked instead of sliding in from
  where the last card was.
- Bluetooth headsets follow the volume step and playback state. Scans keep the
  selected device in view, and a reconnect keeps mouse button mappings.
- External displays remember brightness, and night light retries a slow login.
- Shell tools take separate locks for each user. The lock screen runs in its
  own session scope when available.
- Kit scores typing by word and restarts a timed test with Enter. Screenshot
  text recognition follows the session language.
- **Saved screenshots have actions on the notification.** Open the picture,
  show it in its folder or copy the path without expanding the notification.
  Actions are visible in all four desktop styles.
- **Orpheus keeps workspace numbers centred as they grow.** In Modules you can
  limit the strip width and keep its first and last workspaces in view.
  Clearing a large notification history also updates the list in one batch.
- **The desktop shows lock key changes** when the keyboard reports them and
  names enabled plugins that need rebuilding after a compositor update.
- **Choose which visualizers sit in front of the wallpaper subject.** Lift
  each one independently, try Helix, Sparks and Petals, or turn off Idle
  wave to let Aura disappear on silence. Each frame reads the bands once.
- **Automatic weather follows your network** after travel or resume. Your
  manually selected city stays put.
- **Tray icons recover cleanly after a restart.** The first launcher search
  also finishes when applications are still updating.
- **The Game Bar steps aside for Discord approval.** Its resource cards use
  the active display GPU and avoid waking a sleeping card for a reading.
- The launcher shares the Keep Awake switch with Controls. Stage accepts
  motion settings over IPC, and bar plugins can set their hover band size.
- **Widget sliders stay put as you drag.** Size previews smoothly and saves
  once when you release the slider, including in the Stage Editor.
- **Widget settings follow your desktop style.** The floating panel and the
  Stage Editor now switch live between Lithic, Material, Adwaita and Fluent.
- **Chat with your Ryoni bots in Kit.** Super+K → Bots shows their tasks and
  next routines. Open Chat to send a message or attach a file, or open the
  same conversation in Ryoni.
- **Review local edits before updating.** The desktop asks before moving
  a checkout with changes and names the files that overlap with the update.
  Press Escape to stay on the current commit.
- **Oni no longer runs inside the desktop shell.** Ryoni's independent
  runtime owns its approvals, helper and bot wakeups. The shell's search,
  downloads, screenshot tools and browser palette remain available without it.
- **The Oni app is now Ryoni.** The launcher shows Ryoni, one window with a
  rail of Chat, Inbox, Work, Bots and Oni, and Settings at the foot.
  `ryoni app <page>` still opens a page, and the deploy builds the app beside
  `onid` and `ryoni` (`deploy.sh`).
- **The shell wakes Oni for your bots, and only then.** `onid` tells the shell
  the next moment a bot needs it and the shell keeps one timer for it, armed
  again when the clock jumps. A bot's event schedule is watched only while one
  is on: the webhook port opens on loopback only, battery, network and lock
  changes come from topics the shell already keeps, and USB changes are read
  only while a USB schedule is on. Turning Oni off disarms all of it, and no
  systemd or runit unit is written (`ipc/oni_wake.go`, `ipc/oni_triggers.go`).
- **Oni helps with text, images and the screen through your own harness.**
  Ask about the machine from Alt+Space and review commands before they run.
  The shell starts `onid` only when Oni is on and something needs it, holds
  the Gate's port while `onid` sleeps, and undoes the Gate settings in
  harness configs (`onid retire`) when Oni or the Gate is turned off
  (`ipc/oni.go`, `ipc/oni_gate_ports.go`).
- **Oni's approvals pop up on the desktop.** Each shows what is asked, who
  asked and the exact command, with once, this session, always and deny. Only
  the shell's own card can answer, so a program cannot approve itself
  (`modules/oni/approval/`, `ipc/oni_approval.go`).
- **Oni's pop-up knows what it is asked.** A harness's permission, a plan of
  steps (numbered, with the apps it touches, read to its last step before it
  can be allowed), a shortcut only you may allow (once or deny, nothing else)
  and a website Oni's browser wants to use each have their own shape in all
  four designs. They all used to read as a plain tool command
  (`modules/oni/approval/`, `ipc/oni_approval.go`).
- **Ryogami opens and closes like liquid.** The bar drips out of the top edge
  and drains back into it, the cards bloom in and out, and drawers and search
  unfold from their buttons with their words uncovered at full contrast.
- **Ryogami's bar and settings are smaller.** The UI scale defaults to 1.0 and a
  1.2 carried over from older configs resets once; Picker › UI scale still sets it.
- **Applying a wallpaper from Discover closes Ryogami.**
- **The wallpaper-changed notification is off by default.** Turn it on in
  Ryogami's settings under Startup and notifications.
- **Ryogami's bar sits below the shell bar.** The picker now keeps clear of
  space other bars reserve instead of drawing over them.
- **A wallpaper's name is part of its card.** The name strip and badges lift on
  hover, bloom in and out and roll in with the card, cut to its corners; the
  in-use wallpaper shows an Applied badge instead of a side bar.
- **Workshop scene names sit on their cards.** Scenes without a preview are no
  longer drawn oversized when page wobble is on.
- **One right-click menu for the desktop and its widgets.** Bare wallpaper,
  widgets, visualizers and store widgets open a short Lithic menu at the
  pointer that wears the chosen style and takes the keyboard. The desktop menu
  gains Sort icons, Show desktop icons, Change wallpaper and Display settings;
  power, reload and search moved out. A widget's menu has Settings, Style and
  Size as checked lists, Lock, the depth lift, and Remove
  (`modules/desktop/DesktopPopupMenu.qml`).
- **Editing widgets feels like a desktop.** Frames follow the widget's own
  shape, handles are easier to grab, the dragged corner stays under the
  pointer and stops at the screen edge, size is continuous with a catch at
  100%, the shadow stays on while resizing, one context bar steps aside during
  a drag and a readout shows position or size, the marquee previews as it
  goes, and arrows nudge one pixel with snapping off
  (`modules/stage/StageOutline.qml`, `StageGesture.js`).
- **Desktop icons sit close to the edge.** The edge margin defaults to 8 px
  (0 to 48), is measured to the icon, and dropped icons land on the same grid
  as arranged ones. Keeping clear of panels now uses what the running bar and
  dock actually reserve.
- **Desktop widgets follow the four styles.** Widget plates, built-in fonts
  and colours come from the Lithic library, and Shima faces default to the
  Ryoku look.
- **Broken desktop widgets fixed or retired.** The Stats GPU rows read real
  values, Notes options follow the display being edited, and two Shima faces
  gain their options pages. 13 ii faces that duplicated another, needed a
  personal Google client or khal, or pointed at an AI view that no longer
  exists are gone, with 53 unused vendored files; the rest draw in Ryoku's own
  fonts instead of fonts Ryoku does not ship.
- **Widgets cost less while idle.** ii faces pause while the screen is off,
  ii battery and resource faces read Ryoku's own services instead of polling,
  the music widgets share one gated tick, and a duplicate battery policy that
  could suspend the machine is gone.
- **One colour family drives Ryoku and Ryogami.** The Hub and the picker both
  write `theme.policy`, and `theme.colours` becomes a one-way mirror for file
  readers. Under Ryoku colours, Ryoku UI and window borders wear Ryoku's
  signature while terminals and apps still follow the wallpaper. A fixed palette
  now names a scheme the shell can apply, so all surfaces wear it instead of
  just the bar text. The old `off` value reads as Ryoku, and a one-time
  migration carries the choice already in effect into the policy without
  changing anyone's colours (`ryogami/daemon/theme_policy.go`, `ipc/daemon.go`,
  `ipc/matugen.go`).
- Settings separates Desktop > Subshells from Appearance > Bar, Dock and App
  launcher. A full subshell records its own identity and declared component
  preset; changing one part preserves the rest. Store implementations stay in
  RyoStore, while Kairos remains shipped with Ryoku. The first migration
  candidate is Gokko and requires its owner's test before another is started.
- **Store frame styles keep their dock previews per monitor (#980).** The
  barkit `Bar` names its own output when a style does not pass
  `monitorName`, so the window-preview strip opens only on the monitor whose
  dock was hovered (`modules/bar/Bar.qml`).
- **The battery's time left shows again (#887).** UPower sends the times as
  int64, which the daemon's battery reader dropped, so the bar tooltip, the
  battery popout and Orpheus lost the time to empty or full (`ipc/battery.go`).
- **Rich copy and paste works again in XWayland apps such as WPS Office
  (#968).** The clipboard keeper took over every copy, so an app that serves
  its own formats lost them; it now keeps only text and image copies up to
  8 MiB and leaves a rich copy with the app that made it.
- **A notification with a large picture no longer freezes the desktop.** The
  Lithic card decodes the picture at a fixed size, so a Discord preview no
  longer reloads itself forever as its box grows
  (`notifications/designs/LithicNotification.qml`).
- **Zed's dynamic theme now highlights enums, attributes, labels, and markdown structure (#1063).**
  The matugen template styled 27 tree-sitter captures; it now styles 38,
  adding `attribute`, `constant.builtin`, `embedded`, `enum`, `label`,
  `link_text`, `link_uri`, `preproc`, `title`, `type.builtin`, and `variant`,
  each mapped to the Material role of its nearest sibling so the theme
  generator's hue distribution and contrast floor apply unchanged
  (`matugen/templates/zed.json`).
- **`ryoku update` on niri no longer prints a config reload error (#978).**
  The deploy's power cutover drops the compositor's "does not support
  config.reload" notice, which it already treats as success, and still shows
  the error when a reload really fails (`deploy.sh`).
- **The now-playing widget no longer collapses to the idle note when a browser changes tracks (#1005).** Browsers briefly report `Stopped` or clear metadata between videos. The bar now holds the current player for a short grace while a new player still takes over immediately. Covered by `tests/mpris-drop-grace.sh`.
- **The desktop menu no longer leaves a ghost card while it closes (#1004).**
  The drop shadow was a separate effect on the card's source, so it kept
  drawing a full-size copy as the card scaled and faded; both now share one
  animated layer.
- **Workshop wallpapers switch with the transition you picked (#989).** The
  backdrop reveals the Workshop item's still with the chosen shader and
  duration, then hands the screen to the renderer, as a video switch does.
  Restores and property edits still repaint without a reveal
  (`ryogami/daemon/paper_apply.go`).
- **Enterprise Wi-Fi profiles (#959).** `network.wifiConnect` takes an
  `enterprise` block (username, PEAP or TTLS, phase 2, CA certificate,
  domain) and builds an 802.1X profile over D-Bus; an Enterprise network
  joined without a username says to join it from Settings instead of saving a
  passphrase profile that can never connect.
- **Ryogami wears the desktop's style and colours, and its chrome is one liquid
  body.** The picker draws through Lithic, so Settings › Style reaches it live
  in all four styles, with Ryoku's colours or the wallpaper's, light or dark.
  The masthead becomes three islands welded by Ryoku.Blobs; the filters open as
  a sheet out of the search island and show in the search line as tokens you
  can drop; the tag search grows out of the same island
  (`ryogami/picker/qml/chrome/islands/`, `theme/Theme.qml`).
- **Ryogami settings is a drawer built for finding things.** Quick switches,
  a category rail, sections that count what you changed, a breadcrumb, search
  across every setting (or just start typing), Ctrl 1 to 5 and Alt Up/Down.
  Sections that preview on the cards slim the drawer so the scene stays in view
  (`folio/SettingsDrawer.qml`).
- **Discover replaces the download browser.** Stills and live walls as two
  groups, suggestions to start from, a lock that explains a source that is off
  and opens its setting, LIVE, length, resolution and Saved on every card, and
  more results as you scroll (`browser/`).
- **The theme designer, playlists, schedule and effects editors show Soon.**
  They are being rebuilt for the new picker; their entry points no longer open
  them (`PickerState.qml`).
- **The Orpheus launcher's highlight stays on the row you picked.** Once the
  list scrolled, the selection sat a few rows away from the selected app, over
  rows it did not mean; it now lives in the list's content and follows the
  selected row wherever it scrolls or moves (`subshells/orpheus/qml/launcher/TrackList.qml`,
  `Bead.qml`).
- **The Orpheus launcher opens without a stall.** Its rows, lead and height are
  filled as the open is asked for instead of a third of the way into the pour,
  which held a frame for up to a tenth of a second, and the card stays built
  while the launcher host lives (15 s after a close), so a reopen only pours
  (`launcher/Sheet.qml`, `cards/LauncherCard.qml`, `components/CardHost.qml`).
- **The Orpheus launcher numbers every row, shows open windows' memory and can
  kill a window's program.** Numbers run past nine (Alt+1 to Alt+9 still run
  the first nine); the Windows tab and an app's open windows show what each
  program holds in RAM, read once when the window first shows; Kill (a
  button, a window's action, or Shift+Delete) arms on the first press and stops
  the program on the second. Actions in the Actions tab say in a few words what
  they do, and rows that come into view while you type rise in. The daemon
  answers `windows.memory` and `windows.kill` from the compositor's window list,
  so a caller names a window, never a pid (`ipc/windowprocs.go`,
  `launcher/TrackRow.qml`, `launcher/Lead.qml`, `launcher/KillButton.qml`,
  `modules/launcher/shared/providers/actions/catalog.js`).
- **Ask left the Orpheus launcher.** Its tab, the backslash prefix and its pane
  are gone; Rashin's ask stays in Hero and on Alt+Space
  (`subshells/orpheus/qml/launcher/`).
- **Orpheus is the new default launcher.** The Orpheus subshell provides it
  (`[[provides.launcher]]` id `orpheus`): with Orpheus as the bar, Super+Space
  pours it out of the voice island as one liquid body with the bar, and under
  another bar it hangs from the top edge of the screen. A search line with
  tabs, a numbered track list of your pinned and most used apps, a lead with
  the selected app's actions and open windows, and a lower edge that ripples
  with the music, in the four designs. New installs and the default rice start
  on it, and the built-in shells record lists it before `shells.json` exists;
  Hero, Main, OkShell and Kairos stay selectable
  (`quickshell/shell/subshells/orpheus/item.toml`,
  `quickshell/shell/subshells/orpheus/qml/launcher/`,
  `quickshell/shell/services/Shells.qml`,
  `quickshell/shell/modules/launcher/shared/Singletons/LauncherConfig.qml`,
  `../assets/rices/default/rice.json`).
- **Kit's Downloads filters, clears and repairs.** Chips over the queue show
  All, Active, Waiting, Done or Failed with live counts (Alt+1 to Alt+5), Clear
  finished and Clear failed sit beside them, and Ctrl+K retries every failure.
  A failed, stopped or paused download takes a new link, a finished one can be
  downloaded again, each download takes its own speed limit, and the detail
  pane shows average and peak speed, resumability and a verified checksum. A
  link already in the list says so, dropped links and torrent files are added,
  and Settings gains how long finished downloads stay, sorting by type and
  cover art (`modules/kit/sections/downloads/`).
- **ryoget downloads faster, recovers more and forgets old entries.** The
  first request carries data, connections ramp up and learn each host's limit,
  a slow last piece is raced, free space is checked first, and a resume keeps
  its partial file only for the same file, even under a fresh link. Bandcamp,
  TED, Odysee, Rumble and LinkedIn resolve natively, a page that links to files
  offers them, a bot check or captcha page says it needs a browser and offers
  to open one, `[001-100]` ranges expand, audio keeps its cover, checksums are
  verified, files can sort into folders by type, and finished and failed
  entries leave after a week
  (`ryoget/internal/`). The transfer and file-type strategies are adapted from
  Prism (MIT).
- **The Alt+Space home list shows news, not history.** It lists everything
  moving, then what finished, failed, stopped or paused since you last looked;
  a row it has shown leaves ten minutes later, and one that settled over a day
  ago unseen never shows. ryoget keeps that seen stamp, so it holds across bar
  openings. Delete clears one download at once and Shift+Delete all of them,
  while Kit's Downloads keeps them. Recent asks are the ones with a message in
  the last day, without archived, temporary or empty ones, and Delete removes
  one after a five-second undo, in Quick Ask's list too
  (`modules/ask/lib/root.js`, `modules/ask/RashinSession.qml`).
- **The clipboard finds pictures by the text in them.** Turned on in Settings
  or from Ctrl+K, the daemon reads copied pictures with tesseract, newest first,
  only while the clipboard is open and for two minutes after it closes, each in
  a short-lived idle-priority process of about 100 MB for a second or two, so a
  closed clipboard runs nothing. Screenshots read at full size, photos from
  their thumbnail, QR codes too, and only confident words are kept. Off by
  default; turning it off forgets what was read (`ipc/clipboard_read.go`). The
  palette shows a picture's text in the preview with Copy text, and the foot
  says how many pictures are being read.
- **Clipboard search matches words instead of scattered letters.** Every word
  typed has to be found; title word starts rank first, then words further in,
  then one-letter slips in longer words, and a row whose match is out of sight
  shows the line that matched with the words underlined, in any script
  (`modules/clipboard/lib/clip.js`).
- **Super+V opens a new clipboard palette, beside the Rashin bar.** One field
  with Recent and Starred tabs, the list on the left and the selected item read
  closer on the right: pictures whole, colours as swatches, links with their full
  address, code and commands in mono. It shows when each item was copied, groups
  them by day, underlines what a search matched, and draws natively in all four
  designs. Delete has a five-second undo, Ctrl+1 to Ctrl+9 copy a row, and
  Ctrl+K lists every action (`modules/clipboard/`). The daemon's clipboard frame
  now carries each entry's copy time (`ipc/clipboard.go`).
- **Quick settings is redesigned and opens at the top right, under the bar.**
  It reads connections and switches first, then volume and brightness, power
  mode, system status and the session buttons, and wears each design natively:
  a ruled Lithic sheet, Android's shade in Material, GNOME's quick settings in
  Adwaita, the Windows action centre in Fluent, each with its own tiles,
  sliders, pages and open motion. It stays in the work area so the bar keeps
  working, Escape steps back out of a page before closing, and the quick
  switches moved up beside Wi-Fi and Bluetooth (`modules/sidebar/`).
- **Quick settings follows a placement change made in Ryoku Settings.** Position
  and Edge gap wrote to shell.json but left the running panel where it was;
  only a shell reload showed the new spot. The shell's settings reader stopped
  on an `ask` key left behind when Ask was retired, so it never copied the new
  `controls` values into the live config. The gear picker inside the panel kept
  working because it updates the shell itself. With that key gone, both places
  move the panel at once (`services/Config.qml`).
- **Switching compositors no longer leaves the old provider forced on the new
  session.** The session launchers import the login environment into the user
  manager but do not clear `RYOKU_WM`, so after a switch the previous
  compositor's tag survived and every Ryoku process aimed at a dead provider:
  the Displays and window-manager rows broke and settings saves went nowhere.
  Drop-ins for Umbriel and niri clear that variable before the compositor
  starts, so detection falls back to the live socket.
- **Theia's highlight actions show on Hyprland.** Holding the highlight key
  while selecting text and letting go showed nothing on Hyprland unless the
  mouse moved within a second and a half: Hyprland sends no pointer enter to an
  overlay it opens under a still pointer, so the bubble never learned where to
  appear. The overlay now asks the compositor where the pointer is through the
  new `pointer.locate` action (`pointerPosition` capability, Hyprland only), and
  In place places its toast the same way (`modules/sight/SightSurface.qml`,
  `ryoku/ui/Singletons/Wm.qml`, `ryoku/wm/hyprland/act.go`). niri already sends
  that enter and is unchanged.
- **Alt+Space opens the Rashin bar, a Raycast-style command bar.** One field
  and one ranked list: a calculator answer, `Download <host>` for a pasted link
  or magnet, live and recent downloads, recent asks, and the `Ask Rashin` and
  `Search the web` fallbacks. Enter runs the row, Ctrl+Enter its second action,
  Ctrl+K lists every action, Tab asks Rashin, and Escape steps back one layer at
  a time. The bar draws in the design in use (Lithic, Material, Adwaita, Fluent)
  with one gliding selection plate and the design's own view transitions, and
  holds still under reduced motion (`quickshell/shell/modules/ask/`).
- **Quick Ask stays; the Agent mode is gone from the bar.** Answers stream with
  their actions, Open in Rashin continues them in the app, and Markdown answers
  now leave room between paragraphs, lists and code in the bar, the bubble and
  the launcher's Ask (`modules/ask/views/AskView.qml`, `services/lib/markdown.js`).
- **Web searches in place, through its own search daemon, `ryoseek`.** While you
  type the bar shows suggestions, a Wikipedia row and a definition card for "what
  does X mean"; the full search runs on Enter or after 1.2 s of stillness, so
  typing no longer sends a search at every pause. The Web section merges
  Keenable and DuckDuckGo with Bing as the last resort, and Wikipedia, GitHub,
  Stack Overflow, MDN, npm, crates.io, the Arch Wiki, Flathub, YouTube and Hacker
  News answer by scope, plus Arch packages and the AUR on Arch-based editions.
  DuckDuckGo had started answering every search with a bot check, which left
  Web empty: `ryoseek` keeps one request budget per engine for every bar and
  terminal, pauses an engine that blocks for its Retry-After or 15 minutes
  doubling, remembers that across bar openings, and shows "paused until" instead
  of an error. It starts on demand and exits after five idle minutes
  (`modules/ask/views/WebView.qml`, `modules/ask/SearchClient.qml`,
  `ryoget/cmd/ryoseek/`, `ryoget/internal/search/`).
- **Paste several links at once.** Links in any pasted text (one per line, in a
  sentence, Markdown, magnets) are pulled out and cleaned: tracking tags and
  redirect wrappers removed, `youtu.be`, mobile and mirror addresses made normal,
  duplicates dropped, signed download links left exactly as they are. The bar's
  home list offers "Download N links" and says what it cleaned; Enter adds them
  all, and Ctrl+Enter opens Kit's intake card, where each link fills in as it is
  read, with one format for all or per link, ticks and one folder. `ryoget add -`
  does the same from a terminal (`modules/ask/views/RootView.qml`,
  `modules/kit/sections/downloads/`, `ryoget/internal/links/`).
- **A download manager on a new engine, `ryoget`, in Kit's Downloads.** The
  Rashin bar starts a download from a pasted link and Enter and lists what is
  moving; the manager itself is a Kit section. Files download over several
  connections and resume after a stop or a crash; videos and posts from YouTube,
  X, Instagram, TikTok, Reddit, Bluesky, SoundCloud, Vimeo, Twitch, Streamable,
  Dailymotion, Pinterest, Tumblr, Bilibili, Loom, OK.ru, Rutube, VK and Facebook
  resolve natively, other sites through yt-dlp, and torrents and magnets
  download with file selection and seeding limits. Each row draws its live piece
  map; the selection shows beside the list its pieces, its speed over the last
  minute and its files, and Settings is a page of its own. The daemon starts on
  demand, keeps going after Kit and the bar close, notifies when a download lands
  and exits when idle (`modules/kit/sections/downloads/`, `ryoget/`).
- **Cobalt, its Docker container and the Stash tools are gone.** Compress,
  Install, Installed apps, Recent downloads and the Cobalt switch leave the bar,
  with `stash-cobalt.sh`, `stash-cobalt-server.sh`, `stash-download.sh` and the
  `ryoku-shell compress` and `install` verbs. `ryoku-shell ask web` opens the bar
  on Web and `ryoku-shell ask downloads` opens Kit's Downloads; right-click
  Compress and Install in the file manager keep working (`ipc/daemon.go`,
  `quickshell/shell/ShellBody.qml`, `quickshell/shell/services/ShellState.qml`).
- **Kit is a tabbed manual, and a closed Kit costs nothing.** Super+K starts Kit
  as a small program of its own; closing hides it, a reopen within the minute is
  instant, and a minute after closing it quits, so a closed Kit holds no memory.
  Six tabs run down the left (Downloads, Keys, Commands, Phone, Dev tools, Typing
  test), each with one live figure and lit until opened when something changed
  there, and the open tab is part of the page's outline. One field filters the
  open section, Ctrl+F searches all of Kit, Ctrl+K lists the actions, Ctrl+1 to
  Ctrl+6 and Ctrl+PgDn/PgUp move between sections and pages, Escape steps back
  one layer, and it draws in the four designs. Keys is one scroll, searchable by
  name in your language or by chord, with find-by-pressing-keys and Rebind in
  Settings. Commands copies on Enter after asking for any blank and runs on
  Ctrl+Enter in a terminal that stays open, and its catalogue is translated. Dev
  tools cap how much they process, and the regex tester runs each pattern in a
  short-lived helper stopped after 1.5 s, so a runaway pattern cannot freeze Kit.
  The typing test keeps the keyboard after it ends, and History and Stats have
  graphs. `ryoku-kit [section [page]]` opens Kit on a section, starting it or
  reaching the running one, and an update removes the old
  `~/.config/quickshell/keys` (`quickshell/shell/kit.qml`,
  `quickshell/shell/modules/kit/`, `scripts/ryoku-kit`).
- **Theia checks English without installing another program**
  Automatic uses the built-in checker for English and your model for other
  languages, and spelling fixes use the exact word you selected
  (`quickshell/shell/modules/sight/TheiaIssues.qml`).
- **Sight is now Theia, with a switch for the whole thing.** Every name you read
  says Theia, one Theia switch turns off the gestures and the surface, and the
  settings and shell.json keys keep their `sight` names (`ipc/sight.go`,
  `quickshell/shell/modules/sight/`).
- **Theia's panel has a More tile for what you turn on.** It opens a sheet of
  actions grouped Read, Write and Translate, you can pin two as tabs, and the
  highlight bubble's buttons are the ones you choose, with a More chip
  (`modules/sight/SightPanel.qml`, `TheiaActionSheet.qml`, `TheiaCatalog.qml`, `SightBubble.qml`).
- **Theia can summarize, deep read, solve, quiz you and read answers aloud.**
  Key points, a TL;DR or the main point, seven lenses including a fact check,
  maths in steps or LaTeX, a short quiz, and a voice on this computer that
  stops when you close the panel (`modules/sight/TheiaSummary.qml`, `TheiaLenses.qml`,
  `TheiaSolve.qml`, `TheiaQuiz.qml`, `ipc/sight_speak.go`).
- **Theia fixes and rewrites what you write.** Spelling and grammar fixes you
  accept one by one or all at once, rewrites, tones, fluent English, a
  machine-writing check that says it is a rough guide, inclusive wording, how a
  message reads, three replies and your own voice; Replace shows only for a
  highlight with In place on, and only for results that are text to put back
  (`modules/sight/TheiaIssues.qml`, `TheiaScore.qml`, `TheiaRewrite.qml`).
- **Theia translates in more ways.** Pick natural, literal, formal or casual,
  see it translated back, look a word up in the sense it is used, or have the
  translation drawn over a picture (`modules/sight/SightTranslateRow.qml`,
  `TheiaOverlay.qml`, `TheiaDefine.qml`, `ipc/sight_ocr.go`).
- **Select text in any field, tap Right Ctrl three times, and Theia translates
  or fixes it where it is.** A toast offers Undo, your clipboard is put back,
  and Esc cancels (`ipc/sight_inplace.go`, `ipc/sight_replace.go`, `modules/sight/TheiaToast.qml`).
- **Theia stays out of the apps you pick and has a Not now.** Choose apps where
  no gesture fires, or keep it away until you switch app, for 15 minutes or for
  an hour (`ipc/sight_quiet.go`).
- **Battery health reads on every UPower build.** The daemon's battery scan
  falls back to the pack's Capacity (the wear percentage every UPower carries)
  when HealthPercentage/HealthSupported are absent, so the Orpheus power card
  and the bar popout show a health figure instead of "Unavailable". QML keeps
  reading the battery topic; no new probes
  (`ipc/battery.go`).
- **Orpheus wears the desktop's design language.** The bar body, its cards and
  its settings now follow `theme.design` live, in all four styles: Lithic cuts
  its corners (the blob field itself chamfers, not just the kit chrome) and
  rules them with hairlines and tracked mono labels, Material rounds them into
  tonal pills with no outline, Adwaita softens them into rounded cards, Fluent
  keeps small corners and layered outlines. Colour stays on the shell palette,
  so switching the design never touches it, and there is no per-bar picker. Each
  design carries its own motion personality; micro-animations answer the hand
  whenever motion is allowed, while the passive music wave only runs with
  headroom (Balanced or Performance, never Power Saver). The blob plugin gains a
  `cutCorners` mode so a welded bar can chamfer its corners while keeping the
  liquid smooth-min weld
  (`subshells/orpheus/qml/kit/Look.qml`, `kit/Shape.qml`, `kit/Style.qml`,
  `components/Body.qml`, `settings/SettingsWindow.qml`,
  `plugin/shaders/blob.frag`, `plugin/blobgroup.cpp`).
- **Orpheus cards bud out of the bar and melt back into it.** The card now
  rides the bar's own surface and blob field, so its neck smooth-mins into the
  drop it grows from: opening swells the bar open into the page, closing drains
  the fillet back into the band until the card melts shut, and travelling
  between anchors stretches the page liquidly (content rides the blob's velocity
  deform). The separate card window and its rim-seam overlap are gone; dismissal
  and keyboard focus move into the bar window
  (`subshells/orpheus/qml/components/Body.qml`, `qml/components/CardHost.qml`,
  `qml/Scene.qml`, `qml/Metrics.js`).
- **Tap Right Alt three times to explain, read, translate or ask about part of
  the screen, or hold Left Alt while you highlight text.** A triple tap freezes
  the screen, you drag over anything, and the box stays where it was with
  Rashin's answer beside it, already streaming. Highlighted text gets a small
  Translate, Explain, Ask bubble at the pointer instead, without freezing
  anything. One panel switches between Explain, Text, Translate and Ask and
  takes follow-ups in your own language, with local OCR and QR reading, the
  text's language detected on this machine, the target language remembered,
  Copy, Pin and Keep on screen. It only listens while Rashin is on; the shell
  daemon reads the keyboard without grabbing it, no compositor binds the keys,
  and the surface unloads once closed (`ipc/sight.go`, `ipc/sight_gesture.go`,
  `ipc/sight_capture.go`, `ipc/sight_language.go`, `ipc/sight_ocr.go`,
  `ipc/primary_selection.go`, `quickshell/shell/modules/sight/`).
- **Pinned screenshots float where they were taken and can be traced over.**
  A pin lands on its own spot and monitor above full-screen apps, fades with
  Ctrl+wheel or 0 to 9, goes click-through for tracing with a blink toggle,
  hides with the rest or alone, and drags out into other apps as a file
  (`quickshell/ryopin/`, `scripts/ryoku-cmd-pin`).
- **The key-press overlay finds keyboards when they appear instead of looking
  every two seconds** (`ipc/keyboard_reader.go`, `ipc/keypress.go`).
- **The capture UI takes the shape of the design in Style.** Bar, selection
  and dock follow it, and Beautify gets a button that lifts the shot into a
  card beside its edits (`ryoshot/CaptureBar.qml`, `ryoshot/beautify/`).
- **Orpheus shows a recording in its own bubble on the bar.** It buds off the
  island with the recorded length and the audio sources, opens a recording card,
  and Ryoku's floating pill stays away unless Bar settings hand it back
  (`subshells/orpheus/qml/recording/`, `services/Shells.qml`).
- **The recording status tells the truth from start to saved.** The clock leaves
  pauses out, a stop stays shown until the file is saved and a crashed recorder
  leaves no ghost (`scripts/ryoku-cmd-record`, `services/Recorder.qml`).
- **Notification cards take the shape of the design in Style.** Lithic burns a
  tick fuse, Material drains a wavy ring round the app, Adwaita is GNOME's banner
  and Fluent the Windows toast (`modules/notifications/NotificationLook.qml`).
- **The volume, mic, brightness and keyboard pop-ups take the shape of the design
  in Style.** Lithic hangs a small tab under the bar, Material an edge slider on
  the right, Adwaita and Fluent a pill near the bottom (`modules/osd/OsdLook.qml`).
- **The Game Bar's Discord voice widget can stack people vertically.** The new
  `voiceVertical` setting makes both the open card and the pinned overlay put
  each participant in one column when turned on; rows stay the default. The
  `voiceAlign` setting places a vertical stack at the left or right of both the
  open card and the pinned overlay, with names opposite the aligned avatars,
  and `voiceNameChars` caps the characters shown before an ellipsis. A tall
  vertical stack shows only as many people as fit below the strip, so the card
  never runs off the screen at a large scale
  (`quickshell/shell/modules/gamebar`, `ipc/settings.go`).
- **Orpheus notifications resolve themed icon URLs through the shell's icon
  index (#852).** The notification card and the bar notice passed an
  `image://icon/` app icon straight to Qt's icon provider; they now resolve it
  to a file like the dock, tray and launcher do
  (`subshells/orpheus/qml/cards/NotificationsCard.qml`,
  `subshells/orpheus/qml/voice/VoiceNotice.qml`).
- **An external monitor's brightness slider shows its real level in Orpheus and
  Kairos (#840).** The Orpheus controls card opens its display probes again
  (they stopped starting), reads the level from the monitor and shows it instead
  of 50%, and Kairos prefers the level just read over its older cache
  (`subshells/orpheus/qml/cards/controls/HomePage.qml`,
  `subshells/kairos/qml/quicksettings/pages/HomePage.qml`).
- **The dock's window previews switch ships on (#879).** `dock.windowPreviews`
  is on in the shell's dock defaults and in the dock command's complete write; a
  missing key already read as on (`quickshell/shell/services/Config.qml`,
  `ipc/dock_cli.go`).
- **The Game Bar wears the desktop's design language.** Its strip, cards,
  controls and charts draw with Lithic, take the style and colours chosen in
  Settings > Appearance > Style, and follow a change live; the bar's own corner
  rounding setting is gone (`quickshell/shell/modules/gamebar`, `ipc/settings.go`).
- **The Game Bar Audio card shows every playing app and resizes.** The card
  grows with its list up to 80% of the screen height, then scrolls, and takes
  the bottom-right resize grip (`modules/gamebar/cards/AudioCard.qml`, `GameBar.qml`).
- **The administrator password card shows on every bar style.** Orpheus, Kairos
  and any style that neither owns polkit nor hosts frame menus now get the
  shell's own card, so an admin prompt is no longer waiting on a surface nothing
  draws (`quickshell/shell/modules/polkit/PolkitPrompt.qml`, `ShellBody.qml`,
  `services/ShellState.qml`, `modules/bar/FrameMenuManager.qml`).
- **The Orpheus Wi-Fi list shows each network once, with its bands.** Access
  points of one name and security kind collapse into one row labelled 2.4, 5 or
  6 GHz, saved networks first, and a join picks the strongest radio
- **The Orpheus Wi-Fi list shows one row per network and band.** Access points
  of one name, security kind and band collapse into a row marked 2.4, 5 or
  6 GHz, saved networks first, and the connected row says which band it is on
  (`subshells/orpheus/qml/cards/controls/WifiPage.qml`, `wifinets.js`).
- **The Orpheus Bluetooth list keeps its rows still while a scan runs.**
  Connected and saved devices stay on top, found devices wait for a real name
  and keep their place, so a Connect click lands
  (`subshells/orpheus/qml/cards/controls/BluetoothPage.qml`, `btrows.js`).
- **The desktop visualizer's colour hex fields take typed colours in the Stage
  Editor.** The editor's surface never held the keyboard, so the field showed
  the hex but dropped every key. It now asks for the keyboard the way the
  Style page's name field does, applies a full `#rrggbb` as you type, accepts
  `#rgb` on Enter, restores the last good colour on junk or Escape, and the
  Auto button still hands the colour back to the wallpaper
  (`quickshell/shell/modules/stage/StageVisualizerPage.qml`,
  `quickshell/stage/modules/ii/editMode/EditModeDrawer.qml`,
  `quickshell/shell/modules/visualizer/Singletons/Config.qml`).
- **Radial, orb and spiral visualizers spin both ways, and Flip mirrors the
  look.** A negative Rotation stopped the spin dead because motion only
  integrated speeds above zero; it now turns the other way. Flip on a polar
  look used to just negate that speed (a no-op at 0); it now mirrors the whole
  look, so a clockwise outward spiral becomes anticlockwise. The panel's
  Rotation range matches (-30 to 30)
  (`quickshell/shell/modules/visualizer/Motion.qml`, `VisualizerView.qml`,
  `Singletons/Config.qml`, `ui/SpectrumField.qml`,
  `quickshell/shell/modules/desktop/options/VisualizerOptions.qml`).
- **The bar never goes blank when the store sync fails.** A bar already drawn
  stays while its replacement cannot be prepared; a shell that has none draws
  Orpheus after six seconds, and Orpheus and Kairos stay selectable when
  `shells.json` does not list them (`quickshell/shell/services/Shells.qml`,
  `modules/bar/Frame.qml`).
- **A source checkout deploys its own ryostore.** `deploy.sh` builds and
  installs `apps/ryostore/backend` beside `ryoku-shell`, and the daemon runs
  the ryostore next to itself before the one on PATH, so a packaged ryostore
  older than the checkout can no longer break the shells sync or the doctor
  (`deploy.sh`, `ipc/shells.go`).
- **Plugins installed from a store you added load like any other.**
  `plugins/discover.sh` also reads `ryoku/sources/<store>/plugins` and accepts
  each copy only with a receipt from its own store, so no store's copy can pose
  as another's (`quickshell/plugins/discover.sh`, `discover.test.sh`).
- **The wallpaper-following pointer recolours on niri within a few seconds,
  not ~30 s, its size never changes, and it reaches the apps you launch.** The
  recolor tool's bitmap pass (the set niri and XWayland apps display) rebuilds
  for the newest accent instead of dropping mid-build changes. It rasterises
  only the size the compositor actually renders (cursor size x output scale)
  first, on a lock of its own so it never queues behind the full-ladder build,
  and applies that live at once. The full ladder runs at low CPU priority,
  aborts when a newer accent arrives, and fills the remaining sizes in the
  background. To make niri re-read the recoloured images under an unchanged
  theme name, `cursor.reassert` alternates the config between the real theme and
  a persistent mirror directory holding the same cursors, never the size, which
  at a fractional output scale would visibly grow/shrink the pointer. Both
  directories always fully exist, so niri never falls back to its built-in 64px
  cursor (the size jump a transient symlink alias caused mid-reload). The
  provider also exports the resolved pick as `XCURSOR_THEME`/`XCURSOR_SIZE` in
  the config environment block, so spawned apps wear the recolouring cursor
  instead of the static session-default Bibata set
  (`release/packages/ryoku-cursor-material/ryoku-cursor-material-recolor`,
  `wm/niri/act.go`, `wm/niri/config_input.go`, `wm/niri/config_misc.go`).
- **One design language for the whole desktop.** The shell settings gain
  `theme.design` (Lithic, Material, Adwaita or Fluent; Lithic by default),
  validated by the daemon. Settings and every Lithic surface redraw their
  shapes and colours in it, and `ryoku/ui` Tokens rounds the shell's own
  surfaces with it (`ipc/settings.go`, `ui/Singletons/Tokens.qml`,
  `docs/lithic/library/qml/Lithic`).
- **Ryoku's colours are one choice in every design.** The shell settings gain
  `theme.colours` (Ryoku's or the wallpaper's), `theme.contrast` and
  `theme.tint`, validated by the daemon. The Lithic library reads them with
  the desktop's light or dark, so switching the design keeps the colours, and
  Ryoku's colours follow the desktop to light. A `DesignScope` draws real
  controls in a design not in use (`ipc/settings.go`,
  `docs/lithic/library/qml/Lithic`).
- **Voice typing starts off until you enable it, and its toggle now works in
  both directions without the shortcut or voice card reporting the wrong state**
- **Hyperion updates install the voice engine even when it was missing**
  CPU and Vulkan support arrive together, while models download only from Settings.
- Service startup failures now show their actual cause without cutting off
  the voice card's error text.
- **Type mode now inserts the spoken text after focus changes instead of
  sending the physical keys from a cached layout.**
- **Voice typing now names the selected model and shows the model catalogue
  with Download and Use controls.**
- Voice typing now opens at the top-left with a short fade and lift. Its
  transparent, card-sized window no longer paints a white strip across the
  display. A Lithic engraved waveform replaces the equalizer bars, with real
  decibel readings. The trace calibrates to the microphone baseline, starts
  at rest and gives speech changes a stronger rise and softer release rather
  than holding a high plateau. Lithic's cut plane, state claim and Working
  mark replace the custom rounded chrome.
- Dictation's private speech libraries now resolve their own ggml dependencies
  beside themselves instead of loading an incompatible system copy.
- **Reduce motion and Speed retime the whole shell.** The shell's own
  animations, the launcher, overview, wallpaper, dock and welcome tour read
  Animations' `theme.motion.reduce` and `theme.motion.scale` in `shell.json`;
  `performance.json` `reduceMotion` and `motionSpeed` are retired, and low
  power, Power Saver and Game Mode still stop motion
  (`quickshell/shell/services/Perf.qml`, `quickshell/shell/services/Motion.qml`,
  `quickshell/welcome/Singletons/Motion.qml`).
- **The shell's glass and shadows have their own switches.** Glass and drop
  shadows on panels, the dock and desktop widgets follow `shell.json`
  `theme.effects.glass` and `theme.effects.shadows` (validated, on by default),
  set from Window style's "Glass on panels and the dock" and "Shadows under
  panels and the dock"; Window style's blur and shadows behind windows stay
  the window manager's alone, so window blur off no longer clears the panels'
  glass. Low power, Power Saver and Game Mode still turn both off.
  `performance.json` `disableBlur` and `disableShadows` are retired
  (`quickshell/shell/services/Perf.qml`,
  `quickshell/shell/services/lib/effects.js`, `ipc/settings.go`).
- **The launcher shows the desktop's temperature unit.** Its own
  `launcher.json` `weatherUnit` is retired; Time & language's unit is the only
  one, and the Settings launcher preview follows it
  (`quickshell/shell/modules/launcher/`).
- **The phone's separate display uses the density set in Settings.** It read
  a key nothing stored and always ran at 160 dpi; it now reads
  `phone.scrcpy.appMode.displayDpi`, 240 when unset
  (`quickshell/shell/modules/phone/PhoneScrcpyService.qml`).
- **Unread settings leave the daemon.** `general.temperature_unit`,
  `theme.matugen` (Ryogami owns the palette in `matugen.json`) and
  `phone.microphone.enabled` are no longer modelled (`ipc/settings.go`), and
  the sidebar no longer computes a plugin card tab nothing used
  (`quickshell/shell/modules/sidebar/SidebarPlugins.qml`).
- **Everything that opens Ryoku Settings names the new pages.** The capture
  popout and Ryoshot open Screen capture, the quick settings gear opens Quick
  settings, Displays, Sounds, Wi-Fi & internet, Power & battery and Keyboard
  shortcuts, Orpheus' power and VPN cards open Power & battery and Wi-Fi &
  internet, the earbuds card opens Bluetooth, and the launcher's Ryoku
  Settings action goes through the daemon instead of starting `qs` itself.
  `ryoku-shell hub open <page>[/<row>]` takes a page id or `page/row`; old
  section names still resolve through the Settings alias table, and widgets,
  stage and visualizer still open the Stage Editor (`ipc/control.go`,
  `quickshell/shell/modules/sidebar/ControlsSettingsPopup.qml`,
  `quickshell/shell/modules/launcher/shared/providers/actions/catalog.js`).
- **The Stage Editor's "All bar settings", "All lock screen settings" and
  "Background settings" rows open something.** They closed Edit Mode and then
  did nothing; they now open Bar and Lock screen in Ryoku Settings and
  Ryogami's settings (`quickshell/stage/GlobalStates.qml`).
- **Welcome's bar button works.** It ran `ryoku-shell bar settings`, which no
  longer exists; "Bar settings" now opens Ryoku Settings on Bar
  (`quickshell/welcome/PageDone.qml`).
- **Kit lists one command per Settings page.** The old section entries ("Open
  Hub: Graphics and power", "Open Hub: Input", ...) are replaced by "Open
  Settings: <page>" for every page, and Kit gains Ryogami's collection and
  settings verbs (`quickshell/keys/commands/catalog/ryoku-cli.json`).
- **Ryogami's settings are five tabs, and every place in them has an address.**
  The fourteen tabs regroup into Wallpaper (Library, Sources, Playback and
  displays, Transitions, Automation), Colours (Source, Scheme, Apps and
  outputs, Palette bridge, Desktop accents, Designer), Lighting, Picker (Picker,
  Filter and search, Layout and position, Motion, Picker keys) and System
  (Performance, Integrations). `ryogami wallpaper settings <tab> [section]
  [control]` lands on a section and scrolls to and marks the control, through
  the event and a cold start alike, and the old tab keys (`theme`, `playback`,
  `performance`, `language`...) still open where their settings went.
  `ryogami wallpaper collection <wallpapers|themes|rices|workshop>` opens the
  picker on a collection. The language row moved to Ryoku Settings; the System
  tab links to Time and language (`ryogami/picker/qml/folio/`,
  `ryogami/daemon/verbs.go`, `ryogami/daemon/process.go`).
- **`ryogami settings get|set|reset <key>`, and one writer for matugen.json.**
  The daemon now writes the palette knobs and the app roster in
  `matugen.json` itself instead of through `ryoku-hub desktop matugen set`, and
  owns the theme keys in `theme.json`; the Stage Editor's presets write through
  the new verb (`ryogami/daemon/settings_docs.go`,
  `quickshell/stage/services/MaterialThemeLoader.qml`).
- **Colours gains GTK theme, the system accent and app theming.** The three
  theme choices only the old Settings could change are rows in Colours: Theme
  other apps (Apps and outputs), GTK theme and Match the system accent colour
  (Desktop accents).
- **The colour controls write what the shell reads.** The leading colour
  offers all five dominant colours (it stopped at four), contrast is a -1 to 1
  slider (it took -100 to 100 as text, which the daemon rejected), Light or dark
  drops the duplicate Auto (stored `auto` reads and writes as the same
  wallpaper-brightness rule), Smart leaves Colour character because the palette
  run rejects it, the defaults match what the shell applies, and the Theme
  designer appears once. Labels say what a control does: Matugen's toggle is
  Run custom outputs, and Iris and Paper are gone from the copy.
- **The Stage Editor's Style section hands colours to Ryogami.** Its palette
  card is one row with the current colours and Open colours; style presets stay
  (`quickshell/stage/modules/ii/editMode/EditStylePage.qml`; removed
  `EditColourPage.qml` and the Stage copies of `ColorPreviewGrid.qml` and
  `ColorPreviewButton.qml`).
- **The picker's settings open each section at the top.** A page no longer
  starts at the scroll position of the one before
  (`ryogami/picker/qml/folio/FolioPage.qml`).
- **A link to a picker setting keeps that setting in view.** It stays shown
  and marked while rows above it load, such as the app list
  (`ryogami/picker/qml/folio/FolioPage.qml`).
- **List settings in the picker show their entries again.** Custom outputs,
  saved styles, resolution presets, semantic models and processes all read as
  empty, and adding an entry could replace the whole list
  (`ryogami/picker/qml/folio/{FolioActions.js,ListRow.qml,SettingsFolio.qml,FolioOptions.qml,PresetsRow.qml}`,
  `ryogami/picker/qml/chrome/FilterBar.qml`).
- **The picker's settings copy says what each control does.** Transition
  family and transition help no longer show raw placeholder text, per-display
  placement says "Centre" and drops "Span", which never worked, Fill mode
  explains that it is the default for displays without their own placement,
  and the Motion help no longer points to "Motion settings" from inside Motion
  (`ryogami/picker/qml/folio/tabs/`).
- **Layout and position stays readable over the live scene.** The text keeps
  its plate in light mode, the top bar no longer shows through the title or
  leaves a band above the sheet, and folio sheets no longer cast a shadow
  (`ryogami/picker/qml/folio/SettingsFolio.qml`,
  `ryogami/picker/qml/chrome/FilterBar.qml`, `ryogami/picker/qml/kit/FolioSheet.qml`).
- **Rices and `ryoku-hub matugen set` go through Ryogami.** Applying or
  restoring a rice and `ryoku-hub matugen set` now go through Ryogami, the one
  writer of `matugen.json` and of its keys in `theme.json`, and the hub's own
  `theme.json` fields take the daemon's lock. Custom outputs follow the Light
  or dark setting (`../hub/backend/{rice,matugen,schemes}.go`,
  `ryogami/daemon/{settings_docs,matugen_outputs}.go`).
- **Long graphics card names end at a word.** The system card and Settings
  showed names cut mid-word, such as "GeForce RTX 4060 Max-Q / Mobil"; a name
  over 30 characters now drops its last partial word or model and any separator
  left trailing (`scripts/ryoku-sysinfo`).
- **The window border follows the palette's accent.** With "Follow the
  wallpaper" on, the active border now takes Matugen `primary` instead of
  `color4` (the `secondary` role), so it matches the accent the shell and apps
  use; the inactive border stays on `background`. The live push and the
  config-time `hypr-colors.lua` read the same roles on every compositor, and the
  keyboard lighting accent, which reads that file, follows along
  (`ipc/matugen.go`, `matugen/templates/hypr-colors.lua`).
- **Rashin now sleeps until its bar opens.** Ask and Agent connect directly to
  the Rashin socket only inside the lazy Alt+Space surface, the launcher's
  backslash Ask creates the same client only when used, and pinned answers stay
  readable without a background connection (`quickshell/shell/modules/ask/`,
  `quickshell/shell/modules/launcher/shared/AskPanel.qml`).
- **Notification toasts stop feeding their own layout.** The popup list no longer sizes
  itself from its cards or re-lays out on every resize, and the countdown frame no longer
  repaints a canvas each frame. Image toasts hold their thumbnail's room while it loads.
- **Power Saver now trims laptop display power on battery.** The daemon lowers
  keyboard and screen backlights and asks built-in panels for about 60 Hz, then
  restores values the user did not change. The new `output.refresh` WM action
  changes refresh without disturbing other output settings
  (`ipc/saverextras.go`, `../wm/`).
- **Search and the music clock run natively.** The launcher, the Kairos
  launcher and clipboard search rank through `FuzzyRanker` in the new
  `Ryoku.Text` module, result for result the same as `fuzzy.js` (kept for
  store items). Music's 60 ms JavaScript ticker and lyric scan became
  `PlaybackClock`, which sleeps while nothing shows it and only re-anchors when
  the player drifts, and the Orpheus motion clock's timer sleeps while the
  analyser drives it (`plugin/fuzzyranker.cpp`, `plugin/playbackclock.cpp`).
- **Translations load into a native table.** `I18n.tr()` reads two
  `TextCatalog` objects instead of parsed JavaScript maps, with the same
  fallback order and live reload (`ui/Singletons/I18n.qml`).
- **Resident lists stop rebuilding on unrelated frames.** Network's VPN lists
  rebuild only when VPN data changes, and the Orpheus tray and the ii dock's
  clipboard views use keyed `BusListModel` rows; the public `Network`,
  `Tray.items` and `Clipboard.entries` stay as they were.
- **The overview backdrop holds its wallpaper only while it can be seen.**
  The window stays mapped, but the decoded image loads when the overview opens
  or a workspace switch happens and is dropped 20 s later, about 45 MB back at
  2560x1600. The first switch after an idle spell shows niri's backdrop colour
  in the gap (`quickshell/shell/modules/wallpaper/OverviewBackdrop.qml`).
- **Widget glass reuses the wallpaper already on screen.** The calendar and
  music glass sample the desktop backdrop at quarter size instead of decoding
  the wallpaper file a second time (`modules/desktop/Desktop.qml`).
- **The shell no longer loads NVIDIA's monitoring libraries for nothing.**
  `SystemMonitor` gained a `gpu` switch and `Sysinfo` turns it off, since the
  bars read GPU use from the daemon's stats feed; NVML pulled in `libcuda`, 15
  to 25 MB (`plugin/systemmonitor.cpp`, `services/Sysinfo.qml`).
- **The Stage Editor and the ii dock host compile on first use.** They were
  inline components, so their ~250 files compiled at every start even on a
  desktop that never opens them (`quickshell/shell/ShellBody.qml`).
- **The Bluetooth pairing agent no longer wakes once a second.** It held its
  stdin open with `tail -f /dev/null`, which polls; `sleep infinity` holds it
  the same way without waking (`systemd/user/ryoku-bt-agent.service`, and the
  runit service on Void).
- **The launcher's forced temperature unit is exact again.** The weather frame
  carries the reading in celsius to a tenth (`tempC`), and the launcher
  converts that instead of the other scale's rounded number, which could be a
  degree off.
- **A shell reload or a bar style switch no longer leaves helpers running.**
  Quickshell exits on SIGTERM without stopping the processes its `Process`
  objects started, so every reload left the old shell's watchers and the
  previous item's pollers running beside the new ones. The shell now leads its
  own process group and the daemon ends the whole group whenever the shell
  stops; apps opened from the shell run in their own session and are kept
  (`ipc/shellgroup.go`).
- **The desktop starts about a third faster.** Quickshell never disk-caches
  its root file or what the root reaches by relative import, so most of the
  shell was compiled again on every start; the body now loads as the `shell`
  module and lands in Qt's cache (`shell.qml`, `ShellBody.qml`).
- **Lists update one row at a time.** Workspace pills, the frame bar's
  workspace rail, the overview, the launcher's window rail, the clipboard
  surface, the Wi-Fi page and the Kairos tray read keyed rows from the new
  `Ryoku.Bus` module, so a title change or a new clip no longer rebuilds every
  entry, and the bus connection itself runs off the GUI thread.
- **Hidden OSD and notification windows are not kept.** They are built when
  something shows and released after they slide out; the phone bridge is built
  only once phone support is on.
- The recorder no longer checks its backend once a minute while nothing
  records; an idle desktop starts no processes.
- **Each shell process keeps one connection to the daemon.** The shell,
  ryoshot, ryopin and welcome used up to twenty sockets each (one per topic and
  per service); `Bus` in `Ryoku.Ui` now carries every subscription, call and
  daemon verb over one, parses each frame once, and reconnects and resyncs on
  its own. Settings changes arrive as small patches instead of the whole file,
  and each process reads settings through one `ShellSettings`
  (`ipc/bus.go`, `ryoku/ui/Singletons/Bus.qml`).
- **Keybinds open shell surfaces without a helper per press on niri and
  Wayfire.** The daemon reaches the shell's IPC targets over that connection
  instead of starting a `qs ipc` client, and the shell no longer starts
  `ryoku-shell` to run its own verbs; launcher actions that open a shell
  surface open it in process.
- **Weather, holidays and update checks run only while something shows them.**
  The daemon stops fetching and checking when nothing subscribes, and catches
  up at once when something does. The night light and the sun theme still get
  their sunrise and sunset.
- **The keypress and mouse feeds can no longer stall the daemon.** A slow
  reader loses its oldest events instead of blocking the input readers.
- The Stage depth pick reads the sampled depth again; the daemon's reply was
  being parsed with its status word attached.
- **The daemon stops reconnecting to logind ten times a second.** When no
  graphical session is registered the sleep guard retries quickly for two
  seconds, then backs off to 30 s, keeps one system bus connection, and
  retries at once when logind reports a session or restarts
  (`ipc/sleepwake.go`).
- **Folder icons recolour in process.** A palette change used to start about
  400 helper processes to rebuild the folder icon theme; the build now runs
  inside the daemon, starts at most two tools, and does nothing when the folder
  colour is unchanged. `ryoku-cmd-folders` still works and runs
  `ryoku-shell folders` (`ipc/folders.go`).
- **A palette change reloads the shell's colours once.** The daemon called a
  shell target that did not exist and retried it ten times; the shell now has
  `reloadPalette`, called once without retries.
- **`ryoku-shell ipc call|get` reaches the running shell.** It follows an item
  runtime when one replaces the resident shell, times out after 3 s, and fails
  with a message when the target or function does not exist instead of
  reporting success. Ryoshot, Kit's phone pane, the store, Rashin and the
  Super+Q binds use it, so Super+Q on niri and Wayfire closes the window
  natively when the owning item cannot answer.
- **Bluetooth state needs no helper processes.** The shell reads the adapter
  from Quickshell, the radio blocks from rfkill in sysfs, and BlueZ starting or
  stopping from a new daemon `bluetooth` topic, so `dbus-monitor`,
  `bluetoothctl` and `rfkill` no longer run at rest or on every adapter signal.
- **The launcher shows the shell's weather.** It reads the daemon's weather
  topic instead of fetching the forecast and the location on its own every 15
  minutes.
- **Audio analysis pauses while the screen is locked or off.** Visualizers and
  the Orpheus drops stop reading audio and the music clock stops ticking until
  the desktop is visible again.
- **Ryogami starts `pactl` only for its mute-on-other-audio setting.** With the
  setting off nothing runs; with it on one watcher runs and restarts with a
  growing delay instead of every second when no audio server answers.
- Removed daemon code that no longer did anything: the launcher and overview
  palette parking, the desktop widget gate, the pill socket, and six shell IPC
  functions nothing called. The lock recovery watcher now sleeps unless a lock
  is held.
- **Bar styles and subshells moved to Ryostore and only run while in use.**
  Orpheus and Kairos ship as subshells and Welcome offers those two, everything
  else installs on demand and stays packed until selected. Notifications, the
  OSD, polkit prompts, the dock, desktop widgets and the window close follow
  the active item, and `ryoku-shell bar` is replaced by QS Bar's own `qsbar` IPC
  target while QS Bar is active.
- **The Python bar's agent usage popup keeps its own marks and lists every
  model.** It loaded the agent icons from QS Bar's folder, so they broke when
  that style is absent; it carries its own copies now, lists every model a
  collector reports instead of four, and its refresh spinner only turns while
  the popup is open (`modules/bar/barstyles/python/agents/`).
- **Python's bar can show coding-agent limits.** A new Agent usage module
  shows each agent with usage data (Claude, Codex, OpenCode) as its mark with
  its main percentages, coloured by how close the limit is and dimmed when the
  data is stale. Clicking it opens a panel with a bar per limit window (Codex's
  extra buckets included), when each resets, the pace against the window,
  today's tokens and rate, OpenCode's per-model totals and a Monday-first chart
  of this week; middle-click refreshes. It reads the same `AiUsage` caches as
  the QS Bar, hides itself when no agent has data, and is translated into
  English, Polish, Russian, Ukrainian, German, French, Spanish, Italian,
  Portuguese and Dutch. Add it from the guide's Bar tab.
- **QS Bar workspaces can show an icon each.** The Workspaces widget's Marker
  gains Icons: the numbers cell with a Material Symbol in place of the digit.
  With it chosen, the Workspaces row under QS Bar Settings > Widgets shows
  Icons: pick a workspace, then one of 39 symbols, its number, or any Material
  Symbols name.
  Stored at `qsbar.workspaceIcons` in `shell.json`, one name per workspace in
  order (`terminal,language,sticky_note_2,forum,music_note` by default).
- **QS Bar keeps the Pacman marker when it restores from its cache.** The cache
  reader checked a hand-written list of markers that left Pacman out; it now
  checks the marker options themselves.
- **Ryogami can open the wallpaper library as a Deck.** The picker gains a
  kwepaperpicker style deck with paint chip cards, a spectrum ribbon, matugen
  swatches and the same desktop actions as the card layout. Wallpaper changes
  still go through Ryogami's own setter, and the layout is chosen in Picker
  settings.
- **The Deck's buttons and ribbon wear the desktop style's colours.** They
  took each wallpaper's palette before; the cards keep their paint chips. Card
  shadows and the deck's navigation speed are fixed now instead of two more
  picker settings (`ryogami/picker/qml/deck/`).
- **Orpheus draws the icon of a window whose id is not an icon name.** The
  workspace strip asked the icon theme for a window's app id by name, so a
  startup class (VS Code), a flatpak id (SonoBus), a Steam id such as
  `steam_app_252950`, or a Wine exe class such as `RocketLeague.exe`, drew a
  generic mark. `Icons.appIcon` resolves the id through its desktop entry
  first, then asks the id itself in the shapes a theme names, and the overview
  cell and the rail strip now call it instead of their own copies
  (`quickshell/shell/services/Icons.qml`).
- **The window preview opens on the monitor you hovered.** Each output hosts
  its own preview strip, but the hover state was shared, so every strip opened
  welded to the hovered icon; the hover now belongs to one output.
- **The auto-hiding dock stays out while the pointer is on the preview.** The
  preview is its own surface, so the dock saw the pointer leave the bar and
  retracted underneath it; the strip now reports that it is in use, and the
  now-playing card does the same.
- **Ryoku Settings, Ryostore and Ryovm keep their dock icon in any language
  (#953).** The dock recognised Ryoku's own windows by their translated title,
  so a desktop in another language showed them as unknown clients; each app
  carries a stable Wayland app id now and the dock reads that first.
- **Unplugging or re-plugging a monitor no longer leaves the window list stale.**
  While an output is removed, a toplevel's `screens` list can still hold the
  destroyed screen as `null`, so `Wm.windows` threw `Cannot read property 'name'
  of null` and kept its previous value for the dock, workspace and window-rail
  consumers; the key now reads an empty output for a dead screen
  (`ui/Singletons/Wm.qml`).
- **Stage widgets stay in front after the shell restarts (#969).** Depth and
  Parallax each restore their saved Front list.
- **Leaving Reactor mode no longer logs a QML error (#976).** Switching the
  QS Bar gap animation away from Reactor deferred a call on the stream that
  could already be unloaded; the deferred call is now guarded so only a live
  stream announces.
- **A Night Light schedule meets the window it starts in (#919).** Turning a
  schedule on, changing it or restoring it at login reconciles the running
  light once, so a light left on during daylight turns off at the next tick
  instead of waiting for the next sunrise edge. A boot restore that has not
  started the light yet is stopped in a daylight window too
  (`ipc/nightlight_schedule.go`).
- **Night Light runs outside the shell service's cgroup (#948).** A toggle left
  the gamma backend inside the shell daemon's cgroup, where doctor listed it as
  a shell child and a shell restart could take it down; the daemon now starts it
  in `app.slice` through a transient user scope when a user systemd manager
  answers, and spawns it directly when none is reachable (`ipc/nightlight.go`).
- **Changing the volume key step keeps the other audio settings.** The settings
  daemon rewrote the whole `audio` object of shell.json from its own schema, so
  a key it does not model (such as `audio.boost`) was dropped on the next step
  change. Those keys are kept now and can be written through the daemon
  (`ipc/settings.go`).
- **Volume key steps can be changed across bars, docks and shell controls.** Set
  the shared 1-20% step in Hub > General > Sounds; the default keeps Ryoku's
  existing five-point volume curve (`ipc/control.go`, `quickshell/shell/services/Audio.qml`).
- **The volume and brightness keys step by a setting, not a literal.** The
  `audio` and `brightness` IPC verbs read `audio.volumeStep` and
  `display.brightnessStep` from shell.json (volume 1 to 20 percent, the same key
  and range as #927; brightness 1 to 25 percent; 5 shipped). The `audio` up/down
  verbs now run `ryoku-volume`, the same helper the media keys run, so the bar's
  wheel lands where the key lands instead of stepping the sink itself, and it
  can reach the `qsbar.audioBoost` cap. `ryoku-cmd-brightness` takes `up`/`down`
  beside its `+N` form (`ipc/control.go`, `scripts/ryoku-cmd-brightness`).
- **Notification bodies expand when clicked (#909).** The QS Bar bell panel
  clamped each body to two lines with no way to read the rest, and clicking an
  actionless notification dismissed it instead, so a long alert from pacman or
  cron was gone the moment you tried to read it. Clicking now toggles the full
  body; notifications with actions still invoke their default action.
- **An incoming notification no longer freezes the shell (#985).** On the Orpheus
  bar style, the notification face of the centre voice drop sized its text from
  the room the scene had left for it, which the bar's own overflow set, so the
  two chased each other and the scene never settled, pinning a core and
  freezing every shell surface until a restart. The face now sizes from the
  notification's own text, so a crowded layout clips the text instead of
  hanging the desktop.
- **Shima's weather matches the launcher (#885).** Shima read wttr.in, whose
  reading can be degrees and an hour off; it now asks Open-Meteo like the
  launcher and keeps wttr.in only as the fallback.
- **Game Mode pauses the live wallpaper (#882).** The wallpaper keeps its
  current frame while Game Mode is on and resumes when it ends, for every
  wallpaper engine; "Pause in Game Mode" in Ryogami's Playback settings turns
  it off, and a manual pause or your other pause rules still hold afterwards.
- **Wallpaper colours reach every app when the session keeps its config
  elsewhere (#814).** matugen reads the shipped templates through `~/.config`,
  so a session with its own config directory skipped every template; the paths
  now follow the XDG directories.
- **Picking Matugen in Python's Theme tab brings the wallpaper colours back
  (#827).** A bundled preset's palette stayed stored after switching back, so
  the bar kept the preset's colours; Matugen now clears it.
- **Joining a Wi-Fi network never picks a hotspot profile.** A saved hotspot
  that shares the network's name could be given the password and started in
  place of the client profile; the daemon now skips it (`ipc/network.go`).
- **Forget and auto-reconnect in the bar reach every saved profile of a
  network.** The shell daemon acted on the first profile it found for an SSID,
  so a second one NetworkManager named `<ssid> 1`, or one imported under
  another name, survived Forget and kept rejoining with auto-reconnect off.
  The daemon now matches every profile by the SSID it joins, leaving out a
  hotspot that shares the name, for the bar popout, the sidebar Wi-Fi card and
  orpheus (`ipc/network.go`).
- **A manual IP address, and a tunnel's keys, are checked harder.** A manual
  address or gateway of 0.0.0.0, loopback, multicast or broadcast is refused,
  and a tunnel's .conf is only written under the runtime directory, never
  into /tmp when that is missing.
- **An imported WireGuard tunnel starts switched off.** nmcli saves an
  imported tunnel with auto-connect on and brings it up at once, so a tunnel
  that routes everything took over the machine's traffic the moment it was
  imported; `network.wgImport` now leaves it off with auto-connect off.
- **The shell daemon reads and edits a VPN connection's settings.** New
  `network.vpnGet` (details, and a tunnel's traffic while up),
  `network.vpnSetAutoconnect`, `network.wgEdit` (a tunnel's name and peer),
  `network.wgExport` (the tunnel as a private .conf) and `network.wgReplace`
  (an edited .conf loaded back in its place); the `network` topic's
  WireGuard and VPN entries carry auto-connect (`ipc/network_vpn.go`).
- **The shell daemon reports wired adapters and saved Ethernet profiles.** The
  `network` topic gains `ethernet` (each adapter's state, speed, address and
  profile in use) and `ethernetProfiles`, and new `network.ethernetConnect`,
  `network.ethernetDisconnect` and `network.ethernetSetAutoconnect` act on
  them; a wired call refuses a Wi-Fi or VPN profile and any adapter that is
  not wired (`ipc/network_ethernet.go`).
- **The shell daemon edits a saved connection's IPv4 settings.** New
  `network.ipGet` and `network.ipSet` read and write DHCP or a manual address,
  gateway and DNS; on a live connection the old settings come back after 20
  seconds unless `network.ipConfirm` keeps the new ones (`network.ipRevert`
  undoes at once), so a wrong address that cuts the machine off undoes itself
  (`ipc/network_ip.go`).
- **Update indicators can show system packages, Ryoku updates, or both (#877).**
  Pick the notification source in Hub > Updates; Ryoku only stays the default,
  and the existing check schedule covers every edition without another poll.
- **Music widgets use less memory for artwork and local GIFs (#850).** The
  backdrop decodes images at the widget's own size, releases its artwork while
  the widget is hidden, and no longer keeps a second cached copy of stills.
- **The launcher's date and weather follow the language (#838).** The day and
  month were always English and the condition word was never translated; the
  date now uses your regional formats and the condition goes through the catalog.
- **The Game Bar's Audio card fits its app list and resizes (#839).** The card
  was too short for three app rows, so the last one hung off the bottom, and it
  had no grip. It is taller by default and drags to any size, with the list
  filling the room.
- **An external monitor's brightness slider shows its real level and stops flooding ddcutil (#840).**
  The Orpheus control card pinned the handle at 50% and spawned one `ddcutil`
  per pointer move; writes now go one at a time with the latest value winning,
  and the level is read from the monitor when the card opens.
- **Tray registrations stay with the app that sent them.** Invalid paths and
  attempts to register another app are rejected, and owner changes clear items.
- **Spotify and other AppIndicator apps show in the tray again.** An app that
  registers its tray item by object path only (libayatana-appindicator, e.g. the
  Spotify Flatpak) was announced to tray hosts as that bare path, so a host that
  joined before the app (the Quickshell bar) could not reach it and drew
  nothing until the shell restarted. The watcher now announces the item as
  `busname/path`, the same key it lists and unregisters (`ipc/tray.go`).
- **RyoStore opens rice management directly in the picker (#813).**
  The handoff opens the Rices tab even while the picker is already open or starting.
- **Screen recording works on a display placed above or left of the main one (#871).**
  A region or "Capture this monitor" box with a negative offset was refused as
  an invalid region; it now records, and the recording island and region
  outline show on the right screen.
- **The Alt+Space Ask answer shows Markdown as formatted text (#817).** Bold,
  code and lists showed as raw syntax; the Ask and Agent tabs now render the
  same Markdown, never fetch images a reply points at, and open only web and
  mail links. The recent-asks list no longer logs a ReferenceError on hover.
- **A Bluetooth scan the shell started no longer keeps running after nothing
  wants it (#869).** Quickshell drops a stop that equals the state it last
  heard, so closing a Bluetooth panel before the radio confirmed the scan left
  it scanning until the shell restarted. The shared scan owner now asks again
  once the start lands, the Python bar's network popup uses it too, and the
  adapter probe is paced while a scan runs instead of firing per device found.
  Covered by `tests/bluetooth-discovery-leak.sh`.
- **The dock's window previews can be turned off, and crash less (#879).**
  Hyprland can drop a capture request for a window that just closed, which
  ends the shell with "invalid object". Window previews is a new switch in the
  dock settings, tiles no longer rebuild on every title change, and the tile's
  close button stops capturing before it closes the window.
- **The wallpaper picker's tabs show again after an update (#818).** An older
  Ryoku.Ui left in the home folder hid the one the package ships, so the tabs
  failed with "UiPreferences is not defined"; a packaged picker now reads the
  packaged one first.
- Route remaining dock, launcher, tray and notification theme icons through the
  shared file resolver, avoiding the Qt icon provider during asynchronous image
  loading at startup. Preserve non-theme image providers for app menu images.
- **Dock, launcher, tray and notification icons load from files, not Qt's icon provider.**
  This avoids the startup crash path through Qt's image-reader thread (#852).
- **QS Bar keeps its widgets and readings when the shell starts on a busy box.**
  The shell now runs QML garbage collection to completion, so a collection can no longer
  sweep live properties mid-start. Set `QV4_GC_TIMELIMIT` to a number of ms to keep incremental GC.
- **Wallpaper Engine video wallpapers animate on hover in the picker (#807).**
  Only local videos got the small preview clip, so workshop video cards stayed
  still; they now get one too, built on the thumbnail job limit and skipped
  while video previews are off.
- **Wallpaper Engine scenes follow the cursor (#808).** Scenes with
  camera parallax or mouse effects never moved, because the desktop sits above
  the scene and takes the pointer; the shell now hands the position on through ryogami.
- **The launcher's weather follows the Celsius or Fahrenheit setting (#803).** A
  unit change that arrived while the first forecast was still loading was
  dropped, so the hero kept the locale's unit until the next refresh 15 minutes
  later; the forecast is now fetched again in the new unit.
- **Python's blurred bar background is back (#802).** The Serpantinum 2.3.1
  sync took its new mask default but kept the old checks, so the Blur style
  drew nothing and the bar showed plain transparency; Liquid glass was fine.
- **Lyrics are shown as plain text.** LRCLIB lyrics are written by anyone, and
  the lyric sheet and the tall music widget read markup in them, so a line could
  restyle itself or pull an image from the web; tags now show as typed.
- **The keyboard layout you switched to is still active after you log back in.**
  Every session started on the first configured layout, so a second layout
  picked from the bar was back to the first one after a login (#665).
- **Python's network popup connects Bluetooth devices and follows them again.**
  The Serpantinum 2.3.1 sync renamed the popup but left Ryoku's own lines on the
  old name, so device clicks, connect results and status updates silently failed.
- **Nomarchy's work Wi-Fi join keeps the password out of nmcli's history.** The
  802.1X password went through `nmcli connection edit`, which saves every line
  it reads to `~/.cache/nmcli-history`; it now reaches nmcli on a pipe.
- **The battery list widget's percentages read cleanly at any charge.** Below a
  full charge the dark text meant for the fill was drawn over the whole row, so
  the numbers on the empty part looked smudged; it now stops at the fill edge (#791).
- **Brightness no longer pins the shell daemon at 100% CPU after resume.** A
  driver that re-registers its backlight across suspend (nvidia) left the OSD
  watcher polling the removed sysfs node, which fails every read and wakes
  poll(2) at once, forever. The watcher now reopens the device after it goes
  away, backing off while it is missing (`ipc/osd.go`).
- **Zed and Ryotunes get real dark and light wallpaper themes.** Both looks now
  carry their own colours, and the Ryotunes matugen skin opens in the mode the
  desktop is using.
- **QS Bar's GPU widget stays on NVIDIA cards that report a decimal
  temperature.** Newer drivers print readings like `42.67`, which the telemetry
  check refused, so the widget vanished; decimals are accepted now (#769).
- **A plain `sudo pacman -Syu` no longer stops on the keyring files.** A deploy
  on a box with the Ryoku package left the D-Bus drop-in and Secret Service
  override unowned, so the next upgrade refused them; deploy now leaves both to
  the package and clears the copies an earlier deploy left.
- **Agent chats are named after your question, and you can rename them.** Rashin
  marks its first-turn note so Hermes no longer titles every chat "Needle
  assistant"; the pencil on a history row renames that chat in place.
- **A wallpaper that fails to load once is tried again.** A still that could not
  be read on the first attempt left that screen on the plain background until a
  reload; the desktop now loads it again a few times before giving up.
- **Plugin settings changed from a desktop tile's menu are saved.** Chips,
  sliders and switches in the right-click menu now reach the plugin, number
  settings get a stepper there, and clicking blank space in a menu keeps it open.
- **Library desktop widgets keep the size you give them.** The resource cards,
  clocks and the rest of the added widget library no longer snap back to 100%
  after a corner drag or a change in the Size control.
- **Album art no longer risks crashing the shell.** Covers in the bar, popouts,
  sidebar, launcher, dock and desktop music widget now come from the cover the
  shell daemon saves to disk, never from a web address loaded inside the shell.
- **Python's media and visualizer modules can hide while nothing plays.** Both
  cards in the Python guide gain a "Hide when nothing is playing" switch, and
  "Fit to the track" shrinks the media title area to the song, up to its width.
- **Ryogami hover previews no longer stick on other monitors.** With Apply only
  on the picker monitor on, the preview stays on the picker's monitor, and a pick
  there puts each other monitor's own wallpaper back.
- **Random auto-rotate gives every monitor its own pick.** Once a monitor has
  its own wallpaper, rotation changes each monitor separately instead of
  putting one wallpaper everywhere and forgetting the per-monitor choices.
- **`ryogami wallpaper set` without `--screen` follows the picker monitor setting.**
  With it on it sets the focused monitor only; `--screen '*'` sets every monitor.
- **Desktops without a built-in screen no longer show a Built-in display slider.**
  With no backlight to find, brightness control fell back to whatever device it
  found first, often a keyboard LED, and offered it as a display. Controls and the
  bar brightness widgets now show only real backlights and external monitors.
- **Opening Controls no longer makes the whole screen hitch.** With an external
  monitor on DDC/CI, the panel read its brightness the moment it opened, and that
  read stalled every display for a fraction of a second. It now reads a quarter
  second after the panel appears, so the external brightness slider fills in a moment later.
- **Clicking an expanded Controls drawer no longer closes the panel.** Opening the
  Brightness or Volume drawer grew the panel, but clicks on the newly grown part
  still counted as clicks outside it. The whole drawer now takes clicks, and the
  settings popup stays inside the panel when it is centred.
- **The Nomarchy monitor panel drives only a real backlight too.** Its brightness
  slider no longer reads or writes a keyboard LED on a desktop, and on a laptop it
  sets the same panel backlight the brightness keys do.
- **Notification toasts stop feeding their own layout.** The popup list no longer sizes
  itself from its cards or re-lays out on every resize, and the countdown frame no longer
  repaints a canvas each frame. Image toasts hold their thumbnail's room while it loads.
- **Orpheus workspace marks keep one slot each.** The active pill now fits inside
  its own slot and stays a whole capsule while the strip grows, and the strip's
  rows no longer carry a field that list models mistake for the row position.
- **A fresh desktop no longer says its Stage config file is broken.** The first
  start wrote a valid `stage-editor.json` but then read an empty copy of it,
  showed the warning, saved a backup and stopped saving settings.
- **QS Bar's Wi-Fi panel makes Forget easy to reach.** A network's drawer, where
  Forget lives, opened only from a small dimmed › at the row's edge. The toggle
  now has full contrast and a hover well, right-clicking a row opens the drawer,
  and the password prompt of a saved network has its own Forget.
- **QS Bar's Wi-Fi panel asks again when a saved password fails.** A saved
  network whose secret was wrong failed silently on every tap. It now reopens
  the password prompt ("Wrong password, or a different network with the same
  name?"), a new passphrase replaces the stale profile, and a failed or timed-out
  attempt empties the field (`barstyles/qsbar/panels/`).
- **The bar's Wi-Fi list puts saved networks first.** Saved networks in range
  sit under a Saved heading above Other networks. A network being joined for
  the first time stays in its place until the join settles, even though
  NetworkManager saves its profile as the attempt starts.
- **Saved Wi-Fi networks can be forgotten from the bar.** A saved row has a ⋯
  button that opens Forget network, and the connected network's card has one
  too, armed by a first press because forgetting it also disconnects. Before,
  the only way to drop a saved network was `nmcli connection delete`.
- **A saved Wi-Fi network asks for its password again when it stops working.**
  The bar only showed a password field for unsaved networks, so a saved one
  whose password changed, or another network with the same name, failed on
  every tap with no way to type a new password. A failed join of a saved
  secured network now reopens the field with "Wrong password, or a different
  network with the same name?", and the new password replaces the stored one.
- **The bar's Wi-Fi rows keep their password field through network updates.**
  The list is rebuilt on every network frame, which threw away a row's field,
  its pending join and its error; a retry after a wrong password could also
  type onto the rejected text. Row state now lives in the popout, keyed by
  network and band, and the field empties after every attempt
  (`quickshell/shell/modules/bar/popouts/NetworkPopout.qml`).
- **A wrong password no longer saves the Wi-Fi network.** NetworkManager keeps
  the profile a first join creates even when the passphrase is rejected, so the
  network read as saved and every later tap retried the bad secret without
  asking again. A first join that fails now deletes that profile; a timeout
  keeps it, since that join may still be coming up (`ipc/network.go`).
- **A wrong Wi-Fi password fails in seconds, not 30.** The shell daemon waited
  on the activation's State, but NetworkManager removes a failed activation
  from the bus at once, so the read failed and the join sat out its whole
  30-second timeout. A vanished activation now counts as failed
  (`ipc/network.go`).
- **Windows reach the Shima dock again.** Under the Shima bar style the frame and
  the dock both reserved the dock's band, which left a dock-tall gap between
  windows and the dock. The frame's reservation is now the only one there.
- **The Python dock stays put while app entries rescan.** It updates its pins in
  place instead of emptying and refilling them, so the dock and its reserved
  space no longer vanish for a moment and windows stop jumping into the dock area.
- **Ryogami auto-rotate keeps rotating after a restart.** The filter bar button
  and Ctrl+R now flip the saved Rotate automatically switch, so rotation comes
  back after a reboot, and "Favourites only" with no favourites rotates through
  the whole library instead of reporting active while nothing changes.
- **The quick settings gear opens and closes its settings every time.** The
  popup stays above the bar instead of covering the gear on shorter screens,
  and a second click on the gear closes it rather than reopening it.
- **Quick settings and the Super+K sheets can show in your language.**
  Hold hints are whole sentences, and Kit's tabs, its typing test and Shima's
  shortcut sheet now read from the shared catalogue.
- **Shima's upstream runtime keeps Ryoku Settings, Ryogami and Ryoshot.** Super+comma,
  the wallpaper picker and screenshots open Ryoku's tools instead of the runtime's own.
- **Super+Space, Super+V and Super+comma stay Ryoku's under every bar style.**
  A style listening for them no longer opens its own launcher, clipboard or
  settings panel next to Ryoku's on niri, matching Hyprland.
- **Visualizers follow newly connected audio outputs.** Bar and desktop
  visualizers retarget when the default output changes without a shell reload.
- **A crashed lock screen comes back after display-link churn.** Once qylock has
  confirmed a secure lock, the shell retries its launcher across a 42-second
  window if that client disappears, and stops immediately after confirmation or
  an authenticated unlock (`ipc/lockrecovery.go`, `ipc/sleepwake.go`).
- **Notification popups keep their full cards and saved screen margin.** Wrapped
  text, images and store designs now grow the popup to their real height.
- **QS Bar's now-playing title can use more room.** The widget settings now
  offer an 88 to 400 px title width, and the marquee stays still when the title
  fits.
- **Missing default-app commands now show a notification.** A broken saved
  browser, terminal, editor or file-manager command no longer fails silently.
- **The wallpaper picker remembers its view and opens where it matters.** Layout,
  sort and filter choices survive restarts, and the current wallpaper is brought
  into view with the newest matching item as the fallback (`ryogami/`).
- **Terminal syntax follows light and dark wallpaper palettes.** Matugen now
  renders Fish, Bash and Zsh colours beside the terminal theme so typed input,
  commands and suggestions keep their contrast.
- **Notifications follow the shell shape and palette.** Their cards use the
  configured corner radius, and the countdown border uses the active accent.
- **Shima and Ryoku Settings share one battery charge-limit writer.** Shima now
  reads and updates the host power capability instead of carrying a second
  privileged sysfs implementation.
- **Desktop shortcuts stay with Ryoku under every bar style.** Super+comma
  opens Ryoku Settings, Super+V opens Ryoku's clipboard, Super+Escape opens
  quick settings and Super+Space opens the launcher selected in Ryoku Settings
  (`quickshell/shell/{shell.qml,services/,modules/bar/barstyles/}`, `ipc/`).
- **USB tethering no longer leaves the bar offline.** Every bar style now reads
  the primary NetworkManager connection from the shell service, including phone
  links exposed as wired, modem or USB-backed devices.
- **The ii dock can stay above app windows.** Dock design & settings >
  Behaviour > Stay above windows keeps a pinned dock over windows while you
  switch workspaces. It is off by default. Contributed by wolf1999h.
- **Obsidian follows the Matugen accent again.** Derive HSL components from the
  primary color's hex value so app rendering works with Ryoku's palette carrier
  (`matugen/templates/obsidian.css`).
- **Orpheus settings open through an IPC target.**
  `qs -c shell ipc call orpheus settings [page|close]` opens the settings on a
  page, or closes them, on the focused output, so a keybind, script or Ryoku
  Hub can reach them without the logo
  (`quickshell/shell/modules/bar/barstyles/orpheus/{Scene.qml,settings/Prefs.qml}`).
- **Orpheus AI usage shows whether you are ahead of pace.** The module adds an
  always-on trend arrow and lists the points ahead or behind and the projected
  fill time in its tooltip. The Modules page keeps one alert-level control
  instead of separate switches for each part of the same reading
  (`quickshell/shell/modules/bar/barstyles/orpheus/{modules/Ai.qml,settings/}`,
  `quickshell/shell/services/AiUsage.qml`).
- **Shima carries Ryoku's shortcuts and floating tools.** Its routed launcher,
  clipboard, settings and shortcuts keys now open Shima surfaces, while
  `ryoku-shell tools` opens the notes, image, crosshair, resources, mixer,
  gaming, Discord and notification tray (`quickshell/{inir,shell/modules/bar/barstyles/iris}/`,
  `ipc/`).
- **Shima themes reach the dock users actually see.** Theme presets now send
  notch, material, icon-size and magnification choices through the universal
  dock owner instead of writing retired Shima-only settings
  (`quickshell/inir/modules/iris/settings/IrisThemes.qml`).
- **Shima's dock previews match the live dock.** Settings previews now read the
  universal dock's active design, visibility, edge, material and icon settings
  instead of stale Shima-only values
  (`quickshell/inir/modules/iris/preview/IrisGroupPreview.qml`).
- **Python catches up with Serpantinum 2.3.1.** The resync brings the redesigned
  searchable settings, launcher search and converters, clipboard and policy
  prompt presentation, clock and media fixes, notes, wellbeing limits and
  widget history while preserving Ryoku's compositor, wallpaper, capture,
  lock, dock and desktop seams
  (`quickshell/shell/modules/bar/barstyles/python/`).
- **Caelestia keeps its desktop-wide surfaces alive from the primary output.**
  The store style is treated as a frame family, so its launcher, panels and
  notifications remain hosted when the bar is hidden on that display
  (`quickshell/shell/services/BarProducts.qml`).
- **A ported bar style answers its own keys.** Super+Space, Super+V, Super+comma
  and Super+K open the active style's launcher, clipboard, settings and
  cheatsheet when it has them, and Ryoku's own surfaces otherwise; Shima's
  island feedback replaces the shell's OSD while it is the bar
  (`quickshell/shell/{shell.qml,services/Config.qml}`, `ipc/daemon.go`,
  `wm/{niri,wayfire}/config_binds.go`, `hyprland/modules/binds.lua`).
- **A failed graphics process cannot leave the login cover on screen forever.**
  The cover launcher now removes a wedged surface after one minute even when
  its own animation timer cannot run (`scripts/ryoku-reload-cover`).
- **The auto-hidden Ryoku dock reveals at the screen edge over open windows.**
  With auto-hide on it sits above maximized, tiled, and floating apps, so the
  pointer reaches its edge; a dock without auto-hide stays below them
  (`quickshell/shell/modules/dock/DockSurface.qml`).
- **Wallpaper previews recolour desktop widgets reliably.** Preview palettes now
  replace their runtime file in one step, so the shell never catches an empty
  file while a downloaded wallpaper is hovered (`ryogami/daemon/preview.go`).
- **Shima keeps dock edge spacing after sign-in.** Negative edge gaps now pass
  through the shell's settings writer instead of living only in the current
  session (`ipc/{settings.go,settings_test.go}`).
- **Dock designs can sit closer to the screen edge.** The Stage Editor's edge
  gap now accepts negative values while every design keeps its hover and reserved
  regions inside the screen (`quickshell/{stage,shell/modules/dock,inir/modules/iris/dock}/`).
- **Wallpaper Engine scenes show their real preview and name in Workshop.**
  Animated previews reduce to a still, unsupported project textures fall back
  to a bundled image, and scenes without artwork keep a labelled colour card
  (`ryogami/{daemon,picker}/`).
- **QS Bar keeps its saved widgets on a cold login.** Blocking file reads now
  wait until Quickshell's reader is ready, retry brief startup races, and apply
  the stored layout when the widget catalogue arrives
  (`quickshell/shell/modules/bar/barstyles/qsbar/`, `../ui/DeferredFileView.qml`).
- **Ryoshot opens image searches directly in Google Lens again.** Captures now
  use a private local form, honour the chosen browser before system fallbacks,
  and clean up after the browser has read it. Contributed by Ronin-CK
  (`quickshell/ryoshot/shell.qml`, `scripts/ryoku-cmd-google-lens`).
- **The launcher radio explains when its player is absent.** The `@` provider
  offers an Install mpv row instead of starting a silent, doomed broadcast
  (`quickshell/shell/modules/launcher/shared/{Singletons,providers}/`,
  `scripts/ryoku-cmd-radio`).
- **Bluetooth controls follow the active radio when it appears or is replaced.**
  The shared radio state now follows adapter-model and BlueZ lifecycle events,
  so a controller that registers after shell startup or a service restart no
  longer stays marked missing (`quickshell/shell/{services,modules/sidebar}/`).
- **The desktop visualizer stays behind apps and the dock after Super+M.** Its
  ordinary on/off toggle no longer creates the separate Above windows surface
  while the desktop renderer catches up (`quickshell/shell/shell.qml`).
- **Opening an Orpheus card leaves the bar steady.** Cards now open on their own
  dismiss surface instead of resizing and briefly invalidating the bar surface
  (`quickshell/shell/modules/bar/barstyles/orpheus/Scene.qml`).
- **Long Orpheus tray menus can be scrolled to their last row.** Tray cards now
  stay within the display and scroll only when their contents exceed that space
  (`quickshell/shell/modules/bar/barstyles/orpheus/{kit/Sheet,cards/TrayCard}.qml`).
- **Orpheus workspace marks stay in workspace order.** The strip now follows
  each output's numeric workspace positions when providers report them out of
  sequence (`quickshell/shell/modules/bar/barstyles/orpheus/modules/Workspaces.qml`).
- **Shima and Python dock icons stay visible and clickable with the Shima bar.**
  Their icon surfaces now stay above Shima's full-output chassis, and Python
  reads each pinned app's bound entry before launching through the shared service
  (`quickshell/{inir/modules/iris/dock,shell/modules/bar/barstyles/python/dock}/`).
- **The system monitor stops warning every second on machines without a fan
  sensor or GPU power reading.** It opened the missing sensor paths anyway on
  each slow sample (`plugin/systemmonitor.cpp`). Contributed by SourceAura.
- **Voice typing no longer leaves status followers inside the shell daemon.**
  Ending dictation now kills and reaps its Voxtype status stream, consecutive
  sessions cannot overlap, and holding the niri shortcut does not repeat the
  toggle (`ipc/{daemon,voicewatch}.go`, `wm/niri/config_binds.go`).
- **The wallpaper picker no longer misses Super+W behind a busy event queue.**
  Picker controls displace an older progress event when a slow subscriber has
  filled its buffer (`ryogami/daemon/topics.go`, `daemon.go`).
- **Login opens straight into a ready desktop.** The boot cover now maps closed
  behind the greeter curtain instead of replaying a shell-reload close over the
  wallpaper while the shell starts (`quickshell/reload-cover/shell.qml`).
- **Super+Escape controls reopen without rebuilding the whole sidebar.** The
  hidden panel stays warm between ordinary toggles while its probes and surfaces
  remain inactive (`quickshell/shell/shell.qml`).
- **The ii dock paints immediately and auto-hide works above open windows.**
  Island backgrounds no longer wait for an app-list refresh after shell startup,
  and the edge reveal strip stays reachable over tiled, floating and maximised
  windows (`quickshell/shell/modules/dock/ii/`).
- **The launcher's Audio Visualizer stays behind apps and the dock.** The Media
  action now uses the ordinary desktop mode; the separately named overlay
  shortcut still raises it over windows on demand
  (`quickshell/shell/modules/launcher/shared/providers/actions/catalog.js`).
- **Music visualizers follow routed playback and react at normal volume.** The
  shared feeds now capture the routed sink's monitor, adapt to quiet playback,
  and apply gain consistently to every look (`plugin/cavafeed.cpp`,
  `quickshell/shell/{services/AudioBars.qml,modules/visualizer/}`).
- **Added visualizers keep their own look and selection.** Every instance now
  has a stable saved identity, so adding or removing another no longer reuses
  its number, retargets the editor, or hides it behind the wrong view
  (`quickshell/shell/modules/{desktop,stage,visualizer}/`).
- **Ryoshot sends annotated captures to a chosen KDE Connect device.** The
  transfer uses private temporary files, reports failures, and cleans each file
  after KDE Connect has accepted it. Contributed by Ronin-CK
  (`quickshell/ryoshot/`).
- **Updates no longer make open Ryoku surfaces reload a half-laid QML tree.**
  Packaged shell tools stay on their loaded generation until their normal restart,
  while checkout configs still hot-reload source edits (`quickshell/*/shell.qml`).
- **Desktop application shortcuts can be added from the right-click menu.**
  The existing installed-app picker places them on the clicked display, icon
  settings choose single- or double-click opening, and Stage menus follow the
  shared Ryoku language (`quickshell/{shell/modules/desktop,stage/}`).
- **Creating desktop folders and application shortcuts returns input to the
  desktop.** A selected icon now holds keyboard focus only while the pointer
  remains over a shortcut and releases it before another app is clicked; folder
  naming keeps its field focused, and the application search releases focus
  when its picker closes
  (`quickshell/{shell/modules/desktop,stage/modules/ii/background/shortcuts/}`).
- **Japanese glosses can be hidden across the desktop.** The shared setting now
  updates shell cards, menus, bar and launcher marks, wallpaper typography and
  Ryogami live, while the default remains the existing Japanese treatment
  (`quickshell/`, `ryogami/picker/qml/`, `../ui/`).
- **Python bar notification and visualizer controls now share Ryoku settings.**
  Do Not Disturb and notification sounds follow the shell, including custom
  clips, volume and critical cues; visualizers follow the active colour and gain
  (`quickshell/shell/modules/bar/barstyles/python/`).
- **Bluetooth toggles can recover a radio that an older build left soft-blocked,**
  even while BlueZ reports no adapter.
- **Desktop widgets can be added on a second display from the Stage Editor.**
  Switching displays keeps the editor connected to that display's widgets,
  without changing the first display (`quickshell/stage/GlobalStates.qml`,
  `quickshell/shell/modules/stage/StageEditorHost.qml`).
- **Dock window and music previews stay open while the pointer crosses from the
  dock into their controls.** The first trip gets a longer grace period; after
  the card is reached, leaving still closes it promptly
  (`quickshell/shell/modules/bar/popouts/`).
- **Desktop session confirmation matches Ryoku's paper-and-ink menu.** Power off,
  restart and log out now show a theme-aware action card with keyboard cancellation
  and confirmation on every bar style (`quickshell/shell/modules/confirm/RyokuConfirmationDialog.qml`).
- **Desktop frost blurs the wallpaper and widgets with a visualizer on.**
  The plain visualizer stays sharp above the glass in the same desktop surface
  (`quickshell/shell/modules/desktop/Desktop.qml`).
- **The Orpheus AI usage module can leave out coding agents.** Modules > AI usage
  picks which of Claude, Codex and OpenCode the module counts (`aiTools`), as QS
  Bar's AI widget already does; none selected hides the module
  (`quickshell/shell/modules/bar/barstyles/orpheus/{modules/Ai.qml,settings/}`).
- **The Orpheus workspace strip can drop its spare empty workspace.** With Show
  empty on, Modules > Workspaces has a new "Spare workspace at the end" switch
  (`workspaceSpare`, default on, so nothing changes): off ends the strip at the last
  workspace that exists instead of adding one more
  (`quickshell/shell/modules/bar/barstyles/orpheus/{modules/Workspaces.qml,settings/}`).
- **The window title no longer keeps showing a window from the workspace you left.**
  After a switch to an empty workspace nothing is activated, and the
  last-focused fallback in `Wm.focusedWindow` returned the previous workspace's
  window; it now only accepts a window on the workspace its output is showing
  (`ui/Singletons/Wm.qml`).
- **The sidebar shows your profile picture.** The round avatar in the Controls
  header draws the AccountsService icon (or `~/.face`) instead of the first
  letter of your user name, and keeps the letter when there is none
  (`quickshell/shell/modules/sidebar/{ControlsHero,AvatarImage}.qml`).
- **Game Mode reports a failed compositor strip instead of showing On.** It
  persists the request before the strip, and a failed restore no longer skips
  the power, tune or Wi-Fi cleanup (`scripts/ryoku-cmd-game-mode`).
- **The Ryoku dock can stay visible on empty workspaces.** Set this in Stage
  Editor to keep an auto-hiding dock up on its own empty workspace, even when
  another display has a focused window (`quickshell/shell/modules/dock/DockSurface.qml`,
  `quickshell/stage/modules/ii/editMode/EditDockAppearancePage.qml`).
- **The bar shows ethernet on machines with two network ports.** The daemon
  read only the first device of each type, so an unplugged port listed ahead
  of the connected one reported the link as down; a second Wi-Fi adapter had
  the same problem. It now reports the connected device, and with nothing up
  reaches a usable adapter first (`ipc/network.go`).
- **Microphone level popups no longer follow app gain changes.** Shell controls
  and explicit requests still show them; microphone mute and speaker keys and
  knobs still show (`quickshell/shell/services/OsdFeed.qml`,
  `quickshell/{shell/modules,inir/}`).
- **Controls can scroll to the bottom on shorter displays.** The overview stays
  inside its panel while the header remains in place (`quickshell/shell/modules/sidebar/ControlsBoard.qml`).
- **Desktop visualizers reappear when added after removal.** The plain look
  paints with the wallpaper instead of relying on a separate layer, while
  the audio feed survives its surface being rebuilt
  (`quickshell/shell/{shell.qml,modules/desktop/Desktop.qml,modules/visualizer/}`).
- **Shima's desktop visualizer stays inside its card.** Its bars now follow
  either the Shima plate or the Ryoku host's curved edges, even at small sizes
  and loud playback (`quickshell/inir/modules/background/widgets/visualizer/VisualizerWidget.qml`,
  `quickshell/shell/modules/desktop/iris/IrisCanvasProvider.qml`).
- **Pinned dock apps open again and the dock sits behind normal windows.** Running
  marks update as soon as a window opens, and Stage still shows the dock while editing
  (`quickshell/shell/modules/dock/`, `quickshell/shell/services/{AppLaunch,Dock}.qml`).
- **Music-reactive bars and visualizers hear music played through Easy Effects.** They
  listen to the output the music actually plays into instead of only the default one
  (`quickshell/shell/services/Audio.qml`).
- **Music-reactive bars and visualizers always run in Performance mode.** They no
  longer pause when Ryoku misses the playing app's audio stream
  (`quickshell/shell/services/Perf.qml`).
- **Settings save again when notifications sit bottom right.** That position was
  refused, which blocked every other change; notifications now follow the chosen
  position (`ipc/settings.go`, `modules/notifications/NotificationPopups.qml`).
- **The Hero launcher loads and opens again.** The full-screen click-away surface
  now follows every lifecycle phase, and result drawer teardown no longer drives
  a nested animation directly
  (`quickshell/shell/modules/launcher/variants/hero/`).

### Added
- **Profile accounts keep their launcher scope and session resources current.**
  User units rescope app entries after package changes, disconnect account-owned
  VPNs on logout, and run only when a profile receipt exists.
- **Profile login opens its guide once and reports failed health checks.** The
  session intro runs the profile first-use action, while the session launcher
  records a quick `ryoku profile check` without blocking login.
- Clipboard history and Starred can be navigated and acted on from the keyboard. Tab switches panes; arrows, Page Up/Down, Home/End and Ctrl+J/K or Ctrl+N/P move the selection; Enter copies, Ctrl/Alt+S toggles a star, and Delete removes an item.

### Fixed
- **Hand edits to the dock settings survive the shell's next save (#956).**
  The dock wrote its whole cached settings block back on every change, so an
  edit made to shell.json while the shell ran (window previews, pins) was
  reverted; dock changes from the shell and `ryoku-shell dock` now write only
  the key they change.
- **A brand-new account's first login no longer breaks Stage Editor config.**
  The first seed text is staged before readback, so Settings no longer reports
  "Config file is broken" or blocks saves (`quickshell/stage/modules/common/Config.qml`).
- **Image notifications keep their full body, actions and bottom edge visible.**
  A thumbnail that finishes loading can no longer leave the popup surface at
  the card's shorter pre-image height
  (`quickshell/shell/modules/notifications/{NotificationCard,NotificationPopups}.qml`).
- **Every spectrum visualizer reacts at ordinary playback levels.** The shared
  native feed's silence state now wakes desktop looks instead of an unreachable
  average-energy threshold (`quickshell/shell/modules/visualizer/{Motion,AuraMotion}.qml`).
- **Switching to or from a live wallpaper no longer stutters.** Previews keep the
  running player, and new clips start at once while a background encode prepares
  a lighter copy for later (`ryogami/daemon/`).
- **Desktop power actions are one right-click away.** The desktop menu now keeps
  Log out, Restart and Power off together in a compact trailing group, with the
  shell's usual confirmation before an action runs
  (`quickshell/shell/modules/desktop/DesktopContextMenu.qml`).
- **Single Vitals choices stay visible in Controls.** Identity now keeps its
  system details live when selected alone, and the panel no longer reserves an
  empty readings block (`quickshell/shell/modules/sidebar/ControlsHero.qml`).
- **Controls settings stay on-screen and add Top center.** The gear popup now
  fits and scrolls within its window at every position, edge gap and display
  scale, and the new upper-centred placement is saved and honoured by the shell
  and Ryoku Settings (`quickshell/shell/modules/sidebar/{ControlsBar.qml,ControlsSettingsPopup.qml,Sidebar.qml}`,
  `quickshell/shell/services/SidebarState.qml`, `ipc/{settings.go,settings_test.go}`,
  `../hub/quickshell/schema/ControlsPage.js`).
- **Shima widget face controls keep responding.** The menu and
  Customize sheet now read the selected display's saved choices, so sizes,
  styles, variants, designs and other face settings can change repeatedly and
  survive shell reloads
  (`quickshell/shell/modules/desktop/{WidgetMenu.qml,WidgetInspector.qml}`).
- **The Python dock and launcher share the active palette.** Both surfaces now
  follow the bar by default, with accent and custom-colour choices in the
  Python dock settings and contrast-safe text
  (`quickshell/shell/modules/bar/barstyles/python/{dock,guide,singletons/theme}/`,
  `quickshell/shell/modules/launcher/variants/python/LauncherSurface.qml`).
- **Stage Editor wallpaper cards load from Ryogami's library again.**
  Home-relative image and thumbnail paths are resolved before the gallery opens,
  including custom wallpaper folders (`quickshell/stage/services/Wallpapers.qml`).
- **Clipboard history no longer keeps every payload in daemon memory.** Entries
  retain metadata only, stream their backing files when copied or restored, and
  bound starred storage without silently deleting payloads
  (`ipc/clipboard.go`, `ipc/clipboard_restore.go`, `ipc/clipboard_test.go`,
  `ipc/clipboard_restore_test.go`).
- **Closing the launcher gives its working memory back.** Providers withdraw
  their dispatcher references as the surface unloads, then one deferred
  collection reclaims the released QML objects while compiled components stay
  warm for the next open. Hero also leaves its answer, help and result drawer
  unbuilt in the rest view
  (`quickshell/shell/modules/launcher/{shared/Singletons/Dispatcher.qml,shared/providers/Provider.qml,variants/hero/Launcher.qml}`,
  `quickshell/shell/shell.qml`).
- **Switching between empty and busy workspaces no longer rebuilds the desktop
  frost.** The frost's blur layer stays once it has shown and only its strength
  changes (`quickshell/shell/modules/desktop/Desktop.qml`).
- **The frame overlay unmaps when it has nothing to show.** Outside Sumi it maps
  only while a menu, popout, dock preview or music card is on screen, which
  frees a full-output buffer the rest of the time
  (`quickshell/shell/modules/bar/Frame.qml`,
  `quickshell/shell/modules/bar/FrameMenuManager.qml`,
  `../hyprland/modules/decoration.lua`).
- **A window retitling in the background no longer wakes the shell.** The
  focused window keeps its object until one of its own fields changes, screen
  time banks only when the focused app changes, the Sumi rails load only under
  Sumi, and workspace pills keep their icons when the app set is unchanged
  (`../ui/Singletons/Wm.qml`, `quickshell/shell/services/ScreenTime.qml`,
  `quickshell/shell/modules/bar/Frame.qml`,
  `quickshell/shell/modules/bar/framebars/widgets/RailWorkspaces.qml`).
- **Bar network speed comes from the shared system sampler.** The bar no
  longer parses `/proc/net/dev` in QML every two seconds, and sampling stops
  while the session is locked or the displays are off
  (`quickshell/shell/services/Network.qml`).
- **Ryogami settings cap decoded preview images.** One-off display and transition
  previews decode at their displayed size instead of retaining source-resolution
  images (`ryogami/picker/qml/folio/{DisplayRow,PreviewRow}.qml`).
- **Shima now follows Ryoku's interface language.** Menus, settings, dock
  controls, pieces and notifications use the shared catalog and update with
  the selected language (`quickshell/inir/`, `../i18n/{tools,catalog}/`).
- **Source updates on Fedora build the Qt plugins.** `ryoku track` installed
  only part of the Qt toolchain, so the first `ryoku update` from source
  stopped at `Failed to find required Qt component "Multimedia"`. It now
  installs every development package the plugin, the Ryogami picker and the
  Rashin window configure against, matching the RPM specs
  (`../../bin/ryoku-track`).
- **A shell restart no longer undoes an active idle dim.** The brightness
  watcher still publishes the temporary level to the OSD, but does not persist
  it or restore an older user level while `ryoku-idle` owns the panel. The
  exact pre-idle level remains the reboot and resume value (`ipc/osd.go`,
  `ipc/osd_test.go`, `quickshell/keys/commands/catalog/ryoku-tools.json`).
- **Compositor login uses one guarded startup path.** Wayfire now enters the
  same neutral session owner as Hyprland and niri. The owner still imports the
  graphical environment and maps the boot cover before services start, but no
  longer asks the user manager to reload twice: the power cutover reloads it
  synchronously before starting `ryoku-session.target`
  (`../cli/internal/host/session.go`, `../wayfire/wayfire.ini`,
  `../../system/hardware/power/ryoku-power-cutover`).
- **Shima's notification panels list what they count, newest first.** The
  notification bridge now offers the per-app groups the Today panel and the
  quick panel were written for, so the bell no longer opens an empty list. It
  keeps notifications in arrival order, so each app's newest message stays on
  top after its popup closes, and stamps them in milliseconds, so a popup reads
  its real age instead of hundreds of thousands of hours. Cards, buttons and
  fields drawn on the highest surface tier are no longer ink on ink when
  effects are off (`quickshell/inir/services/Notifications.qml`,
  `quickshell/inir/modules/iris/style/IrisStyle.qml`).
- **Large Ryogami libraries scroll without losing their cards.** Geometric
  columns that first enter at zero scale now animate into view, newly visible
  thumbnails are not rejected against the previous frame, and the bounded
  thumbnail atlas is sized for up to 768 wallpapers when the picker opens
  (`ryogami/picker/src/{layouts/hexlayout.cpp,render/,scene/cardfield.cpp}`).
- **Picking a Depth mode no longer starts the models.** Choosing Plain, Depth,
  Parallax or Spatial only records the mode; nothing is cut, filled or built
  until Generate is pressed, and a wallpaper change, a settings change or a
  failed run never starts or retries work on its own (`ipc/stage.go`,
  `ipc/stage_job.go`).
- **Parallax no longer stalls at 80%.** The backdrop fill runs at a working size
  of at most 1280 px, so an 8K wallpaper fills in seconds instead of minutes,
  and the old two-minute kill that restarted it forever is gone. Pixels away
  from the subject keep the same look (`scripts/ryostage`).
- **Stage buttons act on the wallpaper the editor shows.** With a different
  wallpaper on each display, Depth changes, cuts and layers now apply to the
  editor's own screen instead of the main wallpaper
  (`ipc/daemon.go`, `quickshell/shell/modules/stage/Singletons/StageBackend.qml`).
- **Cutting a layer from another picture works in the Stage Editor.** The
  picture is picked in Ryoku's own picker inside the page rather than a separate
  dialog window, shown with a thumbnail, and cut as a tracked job
  (`quickshell/shell/modules/stage/StageLayersTab.qml`).
- **The file picker's buttons wrap on narrow surfaces** instead of running off
  the edge (`../ui/PickFile.qml`).
- **Ryogami opens on the display you are using.** The picker reads the live
  focused output on every open instead of a focus flag frozen at the last
  monitor change, so it no longer sticks to one screen
  (`ryogami/daemon/rpc.go`).
- **Bar controls start with a complete compositor capability set.** Every
  capability is now false until the provider's first frame arrives, so QS Bar
  and the other styles hide unavailable controls cleanly instead of binding an
  undefined value during first paint (`../ui/Singletons/Wm.qml`).
- **Python media widgets load album covers again.** The artwork helper now
  loads the cache initializer from the port's scripts directory and stops if
  initialization cannot be loaded, instead of attempting to write under `/covers`.
- **Python's Pacman workspaces respect Hide empty workspaces.** Empty inactive
  slots collapse and Pacman stays aligned with the active workspace in either
  orientation. The workspace filter retains all slots through the active
  workspace, plus any occupied workspaces after it.
- **Python's equalizer initializes its runtime state in the correct directory.**
  The helper loads the port's cache initializer beside the media directory and
  exits if it cannot be loaded, instead of writing state at the filesystem root.
- **Shima's universal dock keeps its notch, launches every pinned app and
  stays mapped after Stage Editor closes.** Its separately hosted surface now
  feeds the dock body into Shima's chassis, uses the universal desktop-entry
  resolver and launch helper, and republishes the body throughout the Stage
  frame transition without an old asynchronous surface clearing its replacement
  (`quickshell/inir/modules/iris/`).
- **The Ryoku dock stays visible and live in the Stage Editor.** Dock writes
  now advance an explicit revision so added apps and settings repaint at once,
  and its layer remains stable while the editor opens and closes instead of
  leaving only the reserved strip behind
  (`quickshell/shell/{services/Dock.qml,modules/dock/DockSurface.qml}`).
- **A pinned Ryoku dock stays visible after fullscreen and display changes.**
  Fullscreen state now suppresses only an auto-hiding dock, so stale
  compositor state cannot slide a pinned dock off-screen while leaving its
  window reservation behind (`quickshell/shell/modules/dock/DockSurface.qml`).
- **Shima keeps custom dock styling from before the universal dock.** Doctor
  moves non-default Shima shape, material, sizing and visibility values from
  the retired Stage store into the universal dock store without replacing
  newer Stage Editor choices (`../cli/internal/doctor/`).
- **Docks can leave extra room at the screen edge.** Stage Editor now has one
  shared Edge gap control for the Ryoku, ii and Shima designs, moving the dock,
  its window reservation and the editor inset together without changing the
  existing spacing at zero (`ipc/`, `quickshell/{shell,inir,stage}/`).
- **Stage saves leave newer and retired settings intact for doctor.** The
  Stage Editor now overlays its declared values onto the raw settings file
  instead of serializing only the QML schema, so an update cannot erase keys
  before doctor migrates or retires them. Unknown paths are logged once per
  distinct set instead of raising a desktop warning
  (`quickshell/stage/modules/common/Config.qml`).
- **Missing notification icons use a built-in mark.** The standard and
  Nomarchy cards, plus Shima's shared notification icon, resolve icon-theme
  hints without routing a missing name to Qt's checkerboard placeholder, then
  draw their own glyph when no image resolves
  (`quickshell/{shell/modules/notifications,inir/modules/common/widgets,shell/modules/bar/barstyles/nomarchy/plugins/notifications}/`).
- **QS Bar's identity island stays rounded while the bar is edited.** Its
  drag-target outline now follows the bar shell's corner radius instead of
  replacing the chosen curve with a fixed pill radius
  (`quickshell/shell/modules/bar/barstyles/qsbar/BarSlot.qml`).
- **Depth cuts the wallpaper's subject out again, and the 3D scene is its own
  Spatial mode.** 1.0 turned Depth into the Depth Anything 3D scene and dropped
  the still cut-out that let widgets sit behind the wallpaper's subject. The
  Stage Editor's Depth page now has four modes: Plain, Depth (the subject cut
  out over the still wallpaper), Parallax (cut-out layers that drift) and
  Spatial (the 3D scene). Each mode has its own settings tabs and a Model tab,
  with the cut-out models for Depth and Parallax and Depth Anything V2 for
  Spatial. Settings move over on their own: walls that only had a cut go back
  to Depth, walls with a depth map become Spatial, and each mode keeps the
  model, look and motion it had (`ipc/stage.go`,
  `quickshell/shell/modules/stage/`, `quickshell/shell/modules/desktop/`).
- **The quick-launch defaults name Default Apps roles, not fixed programs.**
  The Files, Terminal, Browser and Code slots carried over from the iNiR port
  now run `ryoku-app files|terminal|browser|editor`, so anything that reads
  them opens what the user picked in Default Apps. With no browser picked,
  `ryoku-app` tries Firefox, Chromium, then Zen; 1.0 moved Firefox ahead of
  Zen, so pick Zen in Default Apps to keep it (`quickshell/inir/modules/common/IrisDefaults.js`,
  `../assets/rices/`).
- **The 3D wallpaper no longer flips vertically behind a window.** The
  desktop frost captures the workspace into a layer, and an inline `View3D`
  inside it rendered upside down, so the depth wallpaper turned over while
  the cut-out stayed upright. The mesh now renders offscreen whenever that
  layer is up and keeps the inline path on a bare desktop
  (`quickshell/shell/modules/stage/StageSpatialScene.qml`,
  `quickshell/shell/modules/desktop/Desktop.qml`,
  `quickshell/shell/modules/stage/StageBackdrop.qml`).
- **Bluetooth connections stop showing as pending after they finish.** Link
  commands now return when BlueZ reports the connection instead of waiting out
  bluetoothctl's command timeout. Pairing keeps a separate safety bound for a
  device that stops responding. Covered by `tests/bluetooth-link.sh`.
- **Folder icons follow the palette on every system.** The folder colour now
  tracks the Material primary of the wallpaper or fixed theme and updates
  straight after the shell writes its palette, even with app theming off;
  systems with dconf but no GSettings schemas (minimal Wayland, NixOS) are
  covered too. The rebuild runs beside the app theme fan-out instead of
  delaying it (`ipc/matugen.go`, `scripts/ryoku-cmd-folders`,
  `matugen/config.toml`).
- **The Stash names an older install after the entry that launches it.** When
  a second desktop entry only checked for the same app, the Stash list could
  show that entry's name instead, depending on how the system sorts file
  names (`scripts/stash-install.sh`).
- **Cursor effects stay out of screenshots.** Ryoshot and every shipped
  `grim` capture hide the pointer through the window-manager seam while they
  freeze the frame, then restore it even when capture fails. This keeps a
  software-rendered animated pointer out of the image without changing its
  size or turning the effect off (`scripts/ryoku-cmd-{ryoshot,grim}`,
  `quickshell/ryoshot/`).
- **Stage upgrades keep every saved setting and file.** The corrective fold
  retries malformed or unwritable settings without marking them complete,
  preserves current and future keys, and leaves conflicting Parallax artifacts
  at their original paths. Depth model cards now report the models' actual
  licences: Apache-2.0 for Small and non-commercial CC-BY-NC-4.0 for Base and
  Large (`ipc/stage.go`, `scripts/ryostage`,
  `quickshell/shell/modules/stage/StageDepthOptions.qml`).
- **Depth and matte stay registered with stretched wallpapers.** Fill now
  stretches the texture, depth, matte, and depth picker alike; the 3D mesh
  builds off the UI thread with shared indexed vertices and a hard detail cap,
  and no longer allocates a full-screen MSAA render target
  (`plugin/depthmeshgeometry.*`, `quickshell/shell/modules/stage/StageSpatialScene.qml`).
- **CachyOS is reported as CachyOS.** `ryoku-base-os` now returns the
  distribution from `/etc/os-release`, so Fastfetch says "a hand-built CachyOS
  desktop" instead of treating every pacman host as Arch
  (`scripts/ryoku-base-os`).
- **Desktop widget depth is independent on each display.** Stage depth now
  follows the output-keyed widget placement, while existing saved depth values
  remain the fallback until that display is edited
  (`quickshell/shell/modules/{desktop,stage}/`).

### Added
- **The wallpaper picker previews the hovered still on the desktop.** With
  Live preview on, dwelling on a card paints the still itself on the desktop
  while its palette previews in the picker chrome, in both picker faces, and
  moving off the card or closing the picker restores the committed wallpaper.
  The daemon gained a `wall.preview` / `wall.preview.clear` pair behind it,
  addressed by path or by catalog key: a preview is an unrecorded paint whose
  frame entries are flagged as previews, so the palette bridge never mistakes
  one for an apply, and a committed apply supersedes a live preview outright
  (`ryogami/daemon/{preview.go,rpc.go,verbs.go,surface.go}`,
  `ryogami/picker/qml/PickerState.qml`,
  `quickshell/inir/services/Wallpapers.qml`,
  `quickshell/shell/modules/wallpaper/WallpaperFrame.qml`).
- **Depth processing runs on request, with Cancel and Force stop.** The Depth
  page's This wallpaper card lists each step the mode needs (cut, fill, depth
  map), the model behind it and whether it is ready, missing, out of date or
  made with other settings, and offers Generate, Update, Redo per step, Cancel
  and Force stop. A run shows its step and elapsed time; stopping or a failure
  keeps the previous result, and a failure says why. A model that is not
  downloaded is offered for download first, and downloads can be cancelled
  (`ipc/stage_job.go`, `quickshell/shell/modules/stage/StageSceneCard.qml`).
- **Cut something from the wallpaper by drawing a box.** Layers has Cut from
  this wallpaper: draw a box around one thing and it becomes its own layer, at
  its place in the picture (`quickshell/shell/modules/stage/StageRegionPicker.qml`,
  `scripts/ryostage`).
- **Controls can open at the top left, top right, or centre of a display.**
  Its gear popup now saves the panel position and its gap from the screen edge
  in `shell.json`, while store designs that declare their own placement keep
  control of placement. The click-away area follows the panel in every position
  (`ipc/settings.go`, `quickshell/shell/{modules/sidebar,services/}`).
- **Super+Shift+D opens the Stage Editor on the focused screen.** The shortcut
  joins the shared, rebindable key catalogue and opens the Widgets catalogue, so
  it appears in Kit and works through every window-manager provider. The same
  route is discoverable in Kit's command catalogue
  (`../wm/binds.go`, `../wm/*/config_binds.go`,
  `../hyprland/modules/binds.lua`, `quickshell/keys/commands/catalog/ryoku-cli.json`).
- **The desktop stage is one feature now: Plain, Depth or Parallax, with a
  3D depth mesh.** Depth renders the wallpaper as a depth-displaced mesh
  that follows the pointer and needs no cut; Parallax keeps the drifting
  cut stack and puts the mesh underneath when the wall has a depth map.
  Desktop widgets can ride the depth at their own depth-map value,
  projected through the stage camera with contact shadows onto the
  cut-outs, and a picker samples the map to place them. The v1 settings
  fold keeps the mouse/sensitivity/range tuning, and the flat backdrop
  drift default returns to half
  (`plugin/depthmeshgeometry.*`, `ipc/stage.go`,
  `quickshell/shell/modules/stage/`, `quickshell/shell/modules/desktop/`).
- **Shima has an equalizer.** A ten-band panel with presets, bypass and a live
  spectrum opens from the Island's player page, the volume control, media cards
  and an Equalizer bubble, or `iris equalizer toggle`. It drives Ryoku's own
  equalizer, so nothing extra needs installing
  (`quickshell/inir/modules/iris/equalizer/`).
- **Shima's Dock keeps an order.** Apps sit in pinned order or opening order,
  icons slide while you drag one, and an app bubble can be dropped onto the
  Dock (`quickshell/inir/modules/iris/dock/IrisDockOrder.qml`).
- **The launcher can hide apps.** `launcher.json` gains `hiddenApps`, a list of
  desktop entry ids, and the Hero and Main launchers skip those entries. It
  also carries the keys a store launcher reads for its own overlay, grid,
  sections and favorites (`quickshell/shell/modules/launcher/shared/Singletons/LauncherConfig.qml`,
  `quickshell/shell/modules/launcher/shared/providers/apps/Apps.qml`,
  `quickshell/shell/modules/launcher/catalog.json`).
- **Gokko can host its Dock and widgets from RyoStore.** The
  existing primary frame-family loader keeps the Store scene resident
  when the bar is hidden. Gokko widgets share the wallpaper surface,
  while Ryoku yields its Dock, banners and notification sound. A missing
  or failed Gokko Store view restores those native surfaces instead of
  leaving the desktop empty
  (`quickshell/shell/{services/{BarProducts,Config}.qml,shell.qml,modules/desktop/Desktop.qml}`).
- **System readouts pause while nobody can see them.** A `presence` topic
  tells the shell when the session is locked or the idle policy has turned the
  displays off, and the shared system monitor stops sampling until the desktop
  can be seen again. A fault reads as visible, so a readout can only keep
  running (`ipc/presence.go`, `quickshell/shell/services/{Presence,Sysinfo}.qml`).
- **Visualizer colours can be entered as hex values.** The desktop editor now
  has a live-swatch field for a static colour and one for each gradient stop.
  It accepts `rrggbb` or `#rrggbb`, marks invalid input without saving it, and
  stores accepted colours as lowercase (`quickshell/shell/modules/{desktop,visualizer}/`).
- **`deckFrostEnabled` turns the deck frost off.** A validated shell.json bool,
  default true, that the desktop haze and the bar's matching translucency both
  obey, so the strength survives switching it off and back on
  (`ipc/settings.go`, `quickshell/shell/services/Config.qml`,
  `quickshell/shell/modules/desktop/Desktop.qml`).
- **The dock can be one installed from RyoStore.** `UniversalDockHost` runs a
  store dock's `Dock.qml` from its installed view as the design of that id,
  with the same screen, visibility and Stage Editor inputs the shipped designs
  get; it waits for the Store's `docks.json` so a saved store dock never flashes
  the Ryoku design first, swaps an update in without a restart, and draws the
  Ryoku design (and logs why) when a store dock fails to load. Store docks
  share the Ryoku design's right-click menu. Edit desktop -> Dock lists them
  beside the shipped designs with an Update button and a Browse RyoStore row,
  and the daemon drops a Store removal's dock marker on any dock edit so
  recovery never brings back a removed design. The Store index reader is one
  `StoreIndex` type shared with the launcher's
  (`quickshell/shell/modules/dock/UniversalDockHost.qml`,
  `quickshell/shell/services/DockProducts.qml`,
  `quickshell/shell/services/StoreIndex.qml`,
  `quickshell/stage/modules/ii/editMode/EditDockDesignPicker.qml`,
  `ipc/settings.go`).
- **Super+Space opens launchers installed from RyoStore.** The launcher host
  adds the Store's `launchers.json` rows to its catalog as entries that load
  from their installed view (a shipped id always wins), waits for that index
  before resolving the saved choice so a store launcher opens on the first press
  after login, and swaps an updated launcher in without a restart
  (`quickshell/shell/modules/launcher/Launcher.qml`,
  `quickshell/shell/modules/launcher/shared/Singletons/LauncherProducts.qml`,
  `quickshell/shell/modules/launcher/shared/lib/catalog.js`).
- **OSDs, notification cards and the Super+Escape panel can wear RyoStore
  designs.** Their saved choices are `shell.json` `designs.osd`,
  `designs.notification`, and `designs.sidebar`, each defaulting to the shipped
  `ryoku` design. The shell still owns every window, timer, value and input while
  an installed design only draws; a design that fails to load falls back to
  Ryoku's own. Python, Nomarchy, Tansu and Nacre keep the banners or OSD they own.
  The Hub's new Settings -> Overlays page selects each installed design and has
  Try actions, including an `osd preview` IPC call that flashes the volume OSD
  (`quickshell/shell/services/{Config,Designs}.qml`,
  `quickshell/shell/modules/{osd,notifications,sidebar}/`).
- **Orpheus can watch and switch VPNs.** A VPN module, offered in the Layout
  editor and kept out of the default layout, shows a lock and the live tunnel's
  name; its card switches Tailscale (picking or clearing its exit node, LAN
  access through it, offering this machine as one, peers and the operator
  authorisation it needs) and every NetworkManager VPN and WireGuard profile,
  and shows the public IP (checkip.amazonaws.com, read only while it is open).
  The daemon's `network` topic now lists saved VPN profiles under `vpn` and
  takes `network.vpnActivate` / `network.vpnDeactivate`, which refuse anything
  that is not a VPN or WireGuard profile (`ipc/network.go`,
  `quickshell/shell/services/{Network,Tailscale}.qml`,
  `quickshell/shell/modules/bar/barstyles/orpheus/`).
- **Orpheus can show coding-agent limits and a paired phone.** Its Layout editor
  now offers an AI usage module backed by the same watched caches as QS Bar, and
  a phone module with connection, battery, and unread state that opens Kit's
  Phone tab. Neither changes the default layout
  (`quickshell/shell/services/AiUsage.qml`,
  `quickshell/shell/modules/bar/barstyles/{orpheus,qsbar}/`).
- **Desktop sounds can be tuned, swapped and switched off.** The daemon's cues
  now read a `sounds` key in `shell.json`: one switch and one volume for all of
  them, and per cue an on/off switch and an optional file of your own (a missing
  file falls back to the built-in clip). New cues join the old ones: a chime for
  new and urgent notifications (quiet under Do Not Disturb or when the sender
  asks for silence), battery full, and USB device connected and removed (off
  until you turn them on). The Hub auditions a cue through `sounds.preview`
  (`ipc/sounds.go`, `ipc/powersounds.go`, `ipc/devicesounds.go`,
  `quickshell/shell/services/Notifs.qml`).
- **Default and NOC ship as rices with their wallpapers.** A fresh login
  applies Default and keeps its wallpaper instead of picking a random one.
  Each carries the desktop widgets it was made with (Default none, NOC five),
  and both readouts name the distribution they run on, so Void says "a
  hand-built Void desktop" (`../assets/rices/`, `scripts/ryoku-session-intro`).
- **The first login opens Rashin's Hermes setup.** When the installer left
  Rashin on, the first login with an internet connection opens the setup
  terminal once (`scripts/ryoku-session-intro`).

### Fixed
- **A big copied image pastes whole.** Copies over 10 MiB were cut at 10 MiB,
  so a large screenshot from ryoshot or a capture went onto the clipboard as a
  broken PNG, and a large image picked from the history pasted broken too. The
  selection now always carries the complete file; history skips what exceeds
  its cap instead of storing a partial copy, and drops the truncated images an
  older build stored (`ipc/clipboard.go`).
- **Copies made in quick succession all reach the history.** The daemon now
  watches the clipboard itself over the compositor's data-control protocol
  (`ext-data-control-v1`, `wlr-data-control` as the fallback) and reads each
  selection from the offer that announced it. The old `wl-paste --watch`
  helper re-read whatever was current, so a copy replaced within a few
  milliseconds was lost or recorded as the next one, and every copy was read
  two or three times (`ipc/clipwatch.go`).
- **The dock's clipboard tile and the iRiS palette show the real clipboard.**
  Both read a separate cliphist database nothing fed any more, so they listed
  months-old items and picking one copied stale content. They now list the
  daemon's history (text previews, image thumbnails, stars as pins), copy,
  delete and clear through it, and picking a dock entry closes its panel so the
  next Ctrl+V reaches your app instead of the panel
  (`quickshell/shell/modules/dock/ii/utilities/`,
  `quickshell/inir/services/deferred/Cliphist.qml`,
  `quickshell/inir/modules/iris/palette/IrisPalette.qml`).
- **Ryoshot and quick captures report a copy that failed.** They used to show
  "copied" and close without waiting for the result. They now wait for
  `ryoku-shell clip-copy`; on failure they say why, and ryoshot stays open so
  Ctrl+C or Ctrl+S can retry (`quickshell/ryoshot/shell.qml`,
  `quickshell/shell/services/Capture.qml`).
- **Ryogami survives an account rename.** The daemon resolves the picker from
  the active user's XDG data home, stores home-owned catalogue and wallpaper
  paths as `~/...`, and Doctor rewrites old-home paths in existing config,
  output state, thumbnail indexes, trash manifests, service overrides and
  compatibility symlinks (`ryogami/daemon/`, `../cli/internal/doctor/`).
- **Python loads instead of falling back to Sumi.** Its Bluetooth service import
  is qualified so it no longer shadows the notification namespace that builds
  Python's popup host
  (`quickshell/shell/modules/bar/barstyles/python/Main.qml`).
- **qsbar stays solid with windows open.** It faded with every open window
  until it vanished, because it reused the desktop's deck frost strength for
  its own fill. qsbar now keeps its own opacity and the frost stays on the
  desktop (`quickshell/shell/modules/bar/barstyles/qsbar/BarSlot.qml`).
- **Shima's Dock takes pointer input again.** Its full-output layer mapped the
  small Dock input mask through the Stage frame and collapsed it to the
  screen's top-left corner, so the visible icons ignored clicks and drags.
  The mask now follows the Dock's actual scene rectangle both on the desktop
  and inside the Stage Editor card
  (`quickshell/inir/modules/iris/dock/IrisDockSurface.qml`).
- **`deploy.sh` seeds the decor art into the localized Pictures folder.** The
  dev deploy copied the shipped decor art into a hardcoded `~/Pictures/ryodecors`;
  it now uses `XDG_PICTURES_DIR` when the session exports a usable Pictures
  folder (`deploy.sh`).
- **Shima caught up with its upstream fixes.** Spotlight no longer reshuffles
  while you type and keeps a query passed over IPC, wallpaper shuffle and fill
  mode follow Ryogami, the music bubble and battery glyph match upstream, and
  the Island collapses cleanly when a page asks it to.
- **Shima works the same on Hyprland.** The active window title and the Dock's
  window list now come from the compositor's own window list, so they no longer
  go blank when a window has no foreign-toplevel handle.
- **Shima shows one notification, not two.** The generic banner stays out of
  the way while Shima draws its own, and Shima's banner duration setting is
  honoured.
- **Shima's frame, OSD and widgets look right.** The frame is dark instead of
  grey, `osd volume|brightness|mic|keyboard|media` reach the Island, the
  desktop clock and calendar pick legible ink, notification tiles are filled,
  and fresh Shima setups get the Shima Dock.
- **Orpheus cards close cleanly.** Clicking a bar module to close its card no
  longer leaves that module's hover hint hanging from the bar
  (`quickshell/shell/modules/bar/barstyles/orpheus/kit/Hint.qml`).
- **Hyprland window geometry is polled only while a window floats.** The
  provider re-read every window's geometry from Hyprland four times a second
  for the whole session. Tiled geometry now refreshes on the events that move
  windows, through the control socket, and the 250 ms poll runs only while a
  floating window is on a visible workspace, since Hyprland reports no event
  for dragging one (`wm/hyprland/watch.go`).
- **Ryogami waits on events instead of polling.** Its settings file is
  watched with inotify (rename-safe, with a short debounce) instead of a stat
  every two seconds, the Steam workshop tree is watched per item directory and
  rescanned once a download settles instead of signed every three seconds, the
  process pause rule waits for its setting while disabled, and battery and
  adapter changes come from kernel uevents instead of a 10 second sysfs read.
  Each falls back to a slow poll only when its event source cannot be set up
  (`ryogami/daemon/`).
- **A Wi-Fi signal change no longer re-reads all of NetworkManager.** The
  connected access point's strength moves every few seconds, and each change
  re-read every access point, device, active connection and saved
  connection's settings over D-Bus, about 100 round trips and 2,000 system
  calls. A strength-only change now patches the last frame in place; anything
  structural still takes the full read (`ipc/network.go`).
- **The shell daemon waits on events instead of polling at idle.** shell.json
  is watched with inotify (rename-safe, following a config tree that appears
  later) instead of a stat every 500 ms. The memory guard samples every 1 to 15
  seconds by headroom and growth instead of every second. Night light waits on
  its state files and the backend's pidfd instead of scanning `/proc` twice
  every 30 seconds while off, the qylock unlock guard holds a pidfd on the lock
  client instead of rescanning the process table, power cues and the automatic
  power profile rely on UPower and USB events with a watchdog only while a
  source is lost, and Matugen's sun mode sleeps until the next sunrise or
  sunset and re-checks on resume (`ipc/`).
- **Sumi's edge reservations exist only while Sumi is active.** The frame's
  four reservation windows reserve space for Sumi alone, yet every other style
  kept all four mapped, each with its own render thread, GL context and
  swapchain (`quickshell/shell/modules/bar/{Frame,FrameEdge}.qml`).
- **Hidden shell surfaces no longer redraw every second.** The compositor
  gives a covered surface one frame callback a second, and Qt's 100 ms callback
  timeout turned each into an unexpose and re-expose that rebuilt the surface's
  swapchain and drew the same picture again. The overview backdrop did this all
  the time, and the bar, desktop and frame did it under a fullscreen window or a
  locked screen. The daemon now starts every shell process with that timeout
  off, so a hidden surface with nothing new to show stays still
  (`ipc/daemon.go`).
- **Orpheus's system readouts hold a steady width.** Each reading now keeps
  the width of its widest usual value, right-aligned, so a number gaining a
  digit no longer resizes its drop. Every resize sprang the whole liquid body
  for about a second, and background traffic moved the network rate across a
  digit every few seconds, which kept the idle bar recomputing its shapes about
  250 times a second (`quickshell/shell/modules/bar/barstyles/orpheus/modules/Sysmon.qml`).
- **A still wallpaper no longer loads the video stack.** The desktop backdrop
  created its MediaPlayer for every wallpaper, and creating one loads FFmpeg
  and probes the hardware decoders (CUDA, NVDEC, VA-API): about 60 MB of the
  shell's memory on this NVIDIA laptop, measured 655 MB against 593 MB after.
  The player, its audio output and the video surface now exist only while an
  in-shell clip is set (`quickshell/shell/modules/wallpaper/Backdrop.qml`).
- **Orpheus's spinning cover no longer redraws the bar at the panel's rate.**
  The cover turned on an animation that ran the bar at 165 frames a second for
  the whole song, and the media card's seek squiggle did the same. Both now
  step on one 30 Hz clock that rides the analyser's own updates, which redraw
  the bar anyway (`barstyles/orpheus/kit/MotionClock.qml`, `CoverArt.qml`,
  `Squiggle.qml`).
- **iNiR and iRiS visualizer widgets paint natively.** The bars and wave of
  every iNiR spectrum (the iRiS desktop visualizer, media overlays) were a
  JavaScript Canvas that cost the desktop two to three full-window frames per
  analyser update. `CavaSpectrumPainter`, a C++ QPainter port of the same
  drawing, repaints once per change; measured on a 165 Hz panel the desktop
  layer went from about 93 to 65 frames a second while music played, with no
  JavaScript drawing left (`plugin/cavaspectrum.cpp`,
  `quickshell/inir/modules/common/widgets/CavaSpectrum.qml`).
- **The ii dock's Pin button survives the editor and a shell reload.** It now
  writes the shared `dock.autohide` setting instead of changing a session-only
  reveal flag, so the dock and Stage Editor show the same pinned state
  (`quickshell/shell/modules/dock/ii/Dock.qml`).
- **A copy survives a shell restart.** The selection keeper dies with the
  daemon, so an update, a deploy or a crash emptied the clipboard and the next
  Ctrl+V pasted nothing, though the history still held the copy. Within the
  same compositor session the restarted daemon now offers the newest entry
  again when nothing owns the selection; a new login or compositor still starts
  empty, and the history does not grow (`ipc/clipboard_restore.go`).
- **The line visualizer rests flat after a shell reload.** Reloaded in
  silence, the scope never ticked and drew its empty levels as a full-height
  zig-zag until music played. Its resting trace is now the centre line from
  the start, after a bar-count change and on a hard freeze
  (`quickshell/shell/modules/visualizer/Motion.qml`).
- **QS Bar's silent drift draws half the frames.** On Performance the idle
  stream advanced 20 times a second; it now steps at 10, which the slow drift
  does not show, and music keeps its 30 or 60 fps
  (`barstyles/qsbar/modules/StreamShader.qml`).
- **Python material clocks without seconds tick once a minute.** The analog
  face woke every second and Lumen every second (25 times a second with
  seconds shown); with the seconds hand off both now wake at the next minute,
  and Lumen's seconds sweep runs at 10 ticks a second
  (`barstyles/python/widgets/faces/clock/ClockFaceMaterialAnalog.qml`,
  `ClockFaceMaterialLumen.qml`).
- **The Python battery face's wave settles.** Its liquid wave ran for as long
  as the battery was neither empty nor full, which is almost always. It now
  stirs for one wave period when the charge or the charging state changes and
  then holds still (`barstyles/python/widgets/faces/battery/BatteryFace.qml`).
- **Python usage faces stop animating for noise.** The CPU, RAM and
  temperature faces (and their circle variants) restarted an 800 ms ease on
  every sample, so sub-percent jitter kept the bar or desktop drawing at the
  display rate. Readings are rounded to the shown precision first, and the ease
  only runs when the number on screen changes
  (`barstyles/python/widgets/faces/usage/`).
- **iRiS media faces read the playback position in-process.** The iNiR MPRIS
  controller forked `busctl` every 3 s while anything played, twenty launches a
  minute during music, to read a position Quickshell already fetches over
  D-Bus. It asks the player to refresh `Position` instead and keeps the same
  stale-publisher handling (`quickshell/inir/services/MprisController.qml`).
- **Phone discovery stops retrying every 15 s without Avahi.** With no
  avahi-daemon running, the wireless-ADB browse exited at once and was
  relaunched every 15 s through bash and setpriv, twelve launches a minute for
  good. The retry now doubles up to ten minutes and resets once a browse stays
  up (`quickshell/shell/modules/phone/KdeConnectService.qml`).
- **The shell daemon sleeps when nothing happens.** The qylock release check
  ran `pgrep` plus `ryoku-host` (and its `systemctl`) every 5 s for the whole
  session, 36 launches a minute; it now scans `/proc` in-process, asks the
  systemd user manager over D-Bus (runit boxes keep the `ryoku-host`
  transient check), and is woken by lock, unlock, sleep and resume with a 30 s
  safety pass. The power profile, power sounds, night light, palette idle,
  widget gate and matugen watchers stopped ticking every 0.5 to 10 s and wait
  on UPower, power-profiles-daemon, netlink, inotify, pidfd and exact
  deadlines instead, each with a slow reconciliation pass. The memory
  backstop still samples once a second, reading only `VmRSS` and `VmSwap`
  (`ipc/sleepwake.go`, `ipc/processscan.go`, `ipc/autoprofile.go`,
  `ipc/powersounds.go`, `ipc/devicesounds.go`, `ipc/nightlight*.go`,
  `ipc/idlewatch.go`, `ipc/widgetwatch.go`, `ipc/matugen.go`, `ipc/memwatch.go`).
- **Phone support and closed features cost nothing at idle.** With a phone
  paired, the shell ran an adb pipeline every 30 s, checked scrcpy with
  `pgrep` every 10 s and kept the Android icon extractor resident. ADB state
  now refreshes on KDE Connect and network events, scrcpy is watched only
  while mirroring, the icon extractor starts on demand and exits after 15 s
  idle, and the alarm sync keeps its configured cadence. The Ask bubble, the
  Stage Editor host, the ii dock host, the keep-awake inhibitor and the
  keyboard bounce window are built only while their feature is on
  (`quickshell/shell/shell.qml`, `quickshell/shell/modules/phone/`).
- **Docks rest when nothing changes.** The dock service canonicalised every
  window on every compositor update, titles included; it now caches desktop
  ids and skips title-only updates, and its icon warm-up runs only while icons
  are unresolved. The Python dock unmaps its big window after the hide
  animation and reveals from a thin edge strip, with its visuals off while
  hidden; the ii dock runs magnification only while revealed and moving,
  captures live previews at 1x and drops them on hide, loads weather, sports,
  media and preview widgets only while the dock shows, and decodes every image
  at its display size. The music popout's bars follow the shared feed without
  their own timer or per-bar animations
  (`quickshell/shell/services/Dock.qml`, `quickshell/shell/modules/dock/ii/`,
  `quickshell/shell/modules/bar/barstyles/python/dock/Dock.qml`,
  `quickshell/shell/modules/bar/MusicBars.qml`).
- **The desktop stops redrawing every second.** The desktop is one full-screen
  surface, and the shared clock ticked every second for faces that show only
  minutes, so the whole wallpaper and every widget re-rendered once a second.
  `Now` now runs a minute clock and starts a seconds clock only while a face
  that shows seconds is loaded; the flip clock's colon pulses on the minute.
  A static wallpaper paints directly with no resident transition capture, the
  glass mirror exists only for a visible glass widget and decodes at a
  quarter of the resolution, the overview backdrop blurs a quarter-resolution
  copy of its one sharp image and frees it when the blur eases out, and the
  shared battery percentage moves in whole percents
  (`quickshell/shell/modules/desktop/`, `quickshell/shell/modules/wallpaper/`,
  `quickshell/stage/services/Battery.qml`).
- **Kairos draws its music art at the size it shows.** Cover and backdrop
  decode at their largest display size instead of the file's, and the
  backdrop's masked layer and blur exist only while the full panel is open.
  Progress reads the shared music clock instead of poking MPRIS every 500 ms,
  the low-battery ring pulses briefly every few seconds (still in reduced
  motion), the date wheel formats its labels once per anchor, and quick
  settings owns its device probes so page changes no longer start them twice
  (`quickshell/shell/modules/bar/barstyles/kairos/`).
- **Orpheus is bar-sized until it needs the screen.** Its window was a full
  2560x1600 transparent surface at all times, so every frame of the drops
  re-rendered and recomposited the whole screen, 172 times a second on a 165 Hz
  panel while music played. At rest it is now as tall as the bar, its deepest
  drop and its bubbles (84 logical px on the reference box); it grows to full
  height before a card, settings, hover-open or a span morph needs the room,
  starts that animation once the room is there, and shrinks after the close
  melt. The drops integrate real time but ask for at most 60 frames a second,
  coalesce the three waves into one group update per audio frame and stop
  once settled. Workspace rows rebuild only when workspaces change (not on a
  window title), the voice island drops its 250 ms expiry poll for exact
  deadlines, battery fill moves in whole percents, and the spectrum bars follow
  the feed without per-bar animations
  (`quickshell/shell/modules/bar/barstyles/orpheus/`, `plugin/blob*`).
- **Music no longer costs most of a CPU core.** Playing a song ran three cava
  processes (the bar feed, the visualizer and an iNiR copy for iRiS widgets and
  the ii dock) plus a Python capture for the line visualizer, and QML split
  and parsed every text frame. The new C++ `CavaFeed` reads cava's binary
  output straight into a fixed buffer and does the all-sound peak follower,
  noise floor and stale flattening natively; `AudioBars`, `VoiceBars` and the
  visualizer's `Spectrum` run on it with the same API and feel, and the iNiR
  `CavaService` is now a view of `AudioBars`, so one analyser serves the bar,
  the dock and the desktop. `WaveCapture` replaces `wavecap.py`: it runs
  `pw-record` itself and decimates in C++. The visualizer stops ticking once
  silence settles (the idle wave stays drawn, still), its window covers only
  what it draws outside the editor, and audio-reactive desktop faces follow
  the 30 fps feed instead of animating at the display's refresh rate
  (`plugin/cavafeed.*`, `plugin/wavecapture.*`,
  `quickshell/shell/services/{AudioBars,VoiceBars}.qml`,
  `quickshell/shell/modules/visualizer/`,
  `quickshell/inir/services/deferred/CavaService.qml`).
- **System stats come from the native monitor and launch nothing.** `Sysinfo`
  and `StatsFeed` were QML readers of `/proc` and sysfs that also forked
  `nvidia-smi` every 5 s, `df` every 30 s and a discovery shell at start. They
  are now thin views over one shared C++ `SystemMonitor` on a worker thread,
  with the same properties and 1.5 s cadence while a widget is shown and no
  work without one; NVML is still never asked while the dGPU sleeps. The
  recorder trusts its status file (a 60 s watchdog at idle instead of a shell
  every 5 s), screen time accrues on focus changes instead of sampling, the
  media picker reacts to MPRIS signals instead of re-picking every second,
  `Music` holds one shared position clock for every progress bar, and
  `ryoku-rashin chat --follow` runs only while an Agent surface wants it
  (`plugin/systemmonitor.*`, `quickshell/shell/services/{Sysinfo,StatsFeed,Recorder,ScreenTime,Media,Music,Needle}.qml`).
- **Ryogami follows the compositor through one watcher.** The daemon ran two
  `ryoku-wm-<provider> watch` processes, one for outputs and one for windows,
  workspaces, focus and overview; it now runs one with the union of both and
  hands each frame to the same consumers in order. Playback and workspace
  reactions still wait for startup to finish, as before
  (`ryogami/daemon/restore_watch.go`, `ryogami/daemon/pause_rules.go`).
- **Stage stops announcing old settings after every update.** Two banner
  switches now have explicit defaults, so the schema checker recognises them,
  and Doctor removes fourteen widget settings retired by the latest editor
  controls. The warning now names `stage-editor.json`, the file it actually
  checks (`quickshell/stage/modules/common/Config.qml`,
  `../cli/internal/doctor/doctor.go`).
- **Palette Bridge follows the current Matugen pipeline without freezing its app roster.**
  The shell renders the bridge's opt-in supplemental template file after its
  shipped app templates, so Vesktop and Zen keep repainting while new Ryoku app
  templates continue reaching existing users (`ipc/matugen.go`).
- **Bluetooth stays off after reboot and login.** The shell's Bluetooth and
  airplane-mode controls now use the shared power helper instead of changing
  only BlueZ's temporary `Powered` property, so the saved radio choice also
  survives the login-time A2DP service reset
  (`quickshell/{shell,inir,stage}/`, `nomarchy/bin/omarchy-bluetooth-power`).
- **The first thing you install from RyoStore shows up without a restart.** On
  a box that had never installed from the store, the shell started before the
  store's index folder existed, and a file watch cannot see files appear in a
  folder that is not there, so a first OSD, notification, sidebar, dock or
  launcher design kept drawing Ryoku's own until the shell restarted. The
  daemon now makes that folder before it starts the shell (`ipc/daemon.go`).
- **Tansu shows each notification once, and Nomarchy and Tansu keep their
  sound.** Tansu's phone alerts now replace the shell's banners instead of
  doubling them. Owning the banners also used to silence the arrival cue, but
  only the Python style plays a sound of its own, so the shell's cue now stands
  down only there (`quickshell/shell/services/{Config,Notifs}.qml`).
- **The keyboard-layout OSD appears when the layout changes.** It listened for
  a signal `KeyboardLayout` never had, so changing layouts could not raise the
  popup; it now follows the layout property that actually changes
  (`quickshell/shell/modules/osd/OsdSource.qml`).
- **Every Store design resolves through the same checked view path.** The shared
  validator now resolves dock, OSD, notification and sidebar views alike, so
  each host rejects an invalid entry and can draw its shipped design instead
  (`quickshell/shell/services/lib/storeview.js`,
  `quickshell/shell/services/DockProducts.qml`,
  `quickshell/shell/services/Designs.qml`).
- **Ryogami deletes the wallpaper its card identifies.** Delete now keeps the
  catalogue row when removing the source fails, reports that failure in the
  picker, and is not offered for Wallpaper Engine scenes managed by Steam
  Workshop. Subfolder wallpapers use their catalogue key for delete and
  favourites (`ryogami/{daemon,picker}/`).
- **Folder accents and KDE app palettes now update completely.** The generated
  `ryoku-folders` theme carries Papirus's plain-directory aliases so Dolphin no
  longer falls back to blue folders, and running KDE apps receive the palette
  change after `kdeglobals` is merged without a dangling named colour scheme
  (`scripts/ryoku-cmd-folders`, `ipc/matugen.go`).
- **Notifications stay in the panel, and the bars move for quiet sounds too.**
  A notification used to leave the history as soon as its sender's timeout ran
  out, and one that never expires was never listed, so the Orpheus card often
  read empty. The timeout now only times the popup; the panel keeps the newest
  100 until they are dismissed. The shared spectrum feed was tuned on loud
  music, so videos, games and anything at lower volume barely moved the drops;
  a slow peak follower now lifts quiet sources while loud ones keep their real
  dynamics (`quickshell/shell/services/{Notifs,AudioBars}.qml`).
- **Nomarchy's package probes and power commands work on Void.**
  `omarchy-pkg-present` and `omarchy-pkg-missing` asked pacman on every edition
  but Fedora, so on Void every package read as missing; they now ask
  `ryoku-host pkg installed` wherever pacman is not the package manager.
  `omarchy-system-reboot` and `omarchy-system-shutdown` go through
  `ryoku-host power` instead of `systemctl`, which Void does not have
  (`nomarchy/bin/`, `tests/nomarchy-host-seam.sh`).
- **Orpheus cards scroll with the wheel over their rows.** Every list row
  swallowed the wheel, so a long card such as VPN or Notifications only
  scrolled from the gaps between rows. Only the bar pieces that step something
  on the wheel (volume, workspaces, the voice pages) take it now
  (`quickshell/shell/modules/bar/barstyles/orpheus/kit/Press.qml`).
- **Store plugins added to the desktop show up.** A plugin that offers both a
  bar glyph and a desktop tile stayed on the bar after Add widget, so only its
  position was saved and no tile appeared. Adding it now moves it to the
  desktop, as adding it in QS Bar moves it to the bar
  (`quickshell/shell/modules/stage/StageWidgetProvider.qml`). Found and fixed
  by Josevi Canet.
- **Switching sounds off in the Hub silences notifications.** The Stage
  service behind the ii dock and the desktop widgets runs its own notification
  server, which hears every notification the shell's server hears, and it
  played a chime of its own beside the shell's: two per notification, still
  there with Hub > General > Sounds off or under Do Not Disturb. The shell's
  server is now the only one that chimes on arrival. Stage's own notifications
  (reminders, tasks due) play the Hub's notification cue once Stage's switches
  let them through (`quickshell/stage/services/Notifications.qml`,
  `quickshell/stage/services/SoundService.qml`, `ipc/sounds_test.go`,
  `tests/notification-sounds.sh`).
- **Ryogami keeps the current wallpaper when it optimises the file.** Outputs,
  workspace wallpapers, library entries, playlists and the recorded wallpaper
  move to the WebP copy, so restores and rice saves no longer point at the
  trashed original. The picker's rice list also refreshes when a saved rice
  changes (`ryogami/daemon/optimize_repoint.go`,
  `ryogami/picker/src/core/catalogs.cpp`).
- **LiveDraw's zoom no longer crashes the shell on niri.** The zoom takes a
  still of the screen, and on niri that capture binds a second `wl_output` Qt
  later reads after it is gone (quickshell#1094). The zoom now follows the same
  `persistentScreenCapture` gate as the launcher frost: the tray and the shortcut
  list hide it, Ctrl+F does nothing, and a zoom kept across a reload neither
  captures nor covers the screen. `docs/compositors.md` and the capability's
  comments in `ryoku/wm` named the wrong cause and now give this one
  (`modules/dock/ii/services/LiveDraw.qml`, `modules/dock/ii/draw/`).
- **Orpheus clears its Voice notification dot on every monitor at once.**
  Opening the notifications card on any output, clearing the list, or enabling
  Do Not Disturb advances one shared in-memory read state; arrivals while the
  card is open or Do Not Disturb is active stay read
  (`quickshell/shell/{services/Notifs.qml,modules/bar/barstyles/orpheus/}`).
- **Ryogami's wallpaper apply key follows its configured shortcut.** Fresh
  pickers select the first card in every layout, Enter applies it by default,
  and Space works when assigned in the picker controls. Keyboard apply now goes
  through the shared keymap without changing card clicks
  (`ryogami/picker/{qml/KeyChord.js,src/scene/cardfield.cpp}`).
- **The ii dock no longer sits over fullscreen video while pinned.** Its Not
  over fullscreen switch now moves the dock off that monitor and gives the edge
  back; editing and preset changes still keep it in view. Niri fills the missing
  per-monitor fullscreen state from the compositor's foreign-toplevel signal
  (`quickshell/shell/modules/dock/ii/Dock.qml`, `../ui/Singletons/Wm.qml`).
- **Workshop downloads no longer stay stuck at Preparing.** Ryogami stops a
  silent Steam helper, gives large scenes a generous overall limit, and always
  reports a finished or actionable failed state. SteamCMD ownership and login
  failures now explain that Wallpaper Engine must be owned and show the one-time
  login command. Downloads still run in the daemon and an Apply request survives
  hiding the picker (`ryogami/daemon/workshop_{library,steamcmd,steamworks}.go`,
  `ryogami/picker/qml/browser/BrowserPanel.qml`).
- **The shell daemon stops forking two processes ten times a second on an idle
  session.** The watcher that clears qylock's fallback sleep guard ran `pgrep`
  and `ryoku-host` every 100 ms from login to logout. It now backs off to five
  seconds while nothing happens and wakes at once when the lock screen, an
  unlock or a guard appears (`ipc/sleepwake.go`, `ipc/daemon.go`).
- **Python's recording pill shows while you record.** It watched Serpantinum's
  own recorder cache, which Ryoku never writes, so it never appeared. It now
  follows Ryoku's recorder and shows the capture's real elapsed time, with a
  steady dot while paused, for a capture started from the capture card,
  ryoshot or the CLI (`barstyles/python/bar/faces/info/InfoFace.qml`).
- **Python's timer, stopwatch and draw icons draw again.** They named Font
  Awesome 6, which no edition installs, and the bar's numbers named a plain
  JetBrains Mono that fell back to another face. Both now use the Nerd Font the
  style already draws with, and the unused 39 MB font folder bundled with the
  style is gone (`barstyles/python/`).

### Changed
- **The wallpaper picker frees its memory a minute after closing.** "Keep
  loaded after closing" in the picker's Performance tab now defaults to 1
  minute (a new first choice after Always), and the daemon does the parking:
  it waits until the picker reports itself hidden and idle, with no settings
  write, rice capture, export, import or workshop discovery in flight, stops it
  gracefully, and cold-starts the next open straight onto the requested view.
  A press during the stop waits for it and starts exactly one picker. Always
  keeps it resident as before (`ryogami/daemon/process.go`,
  `ryogami/picker/qml/`, `ryogami/picker/src/core/settings.{cpp,h}`).
- **Docks stay on screen unless auto-hide is turned on.** `dock.autohide`
  defaulted to true, so the Stage Editor showed the dock while editing and
  Done handed it back to auto-hide: on any workspace with windows it slid away
  and read as lost. A missing setting now means visible in every design (Ryoku,
  Python, Shima, ii), the daemon and the editor pages; a saved auto-hide choice
  is kept as it is (`quickshell/shell/services/Config.qml`, `ipc/bar.go`,
  `quickshell/shell/modules/dock/`).
- **Fresh Ryogami profiles start with a new picker setup.** Slices open wider
  with the Ash flip and wobble, the picker uses 1.2x scale and faster
  filtering, overview blur starts at 45 px, new images are optimised with the
  quality preset, and wallpaper transitions run for 900 ms. Small screens get a
  scaled version of the slice sizes
  (`ryogami/daemon/settings_schema_table.go`).
- **Python follows Serpantinum's newer liquid-glass work.** Hover, lift and
  ripple lenses on inputs, the tray, notifications and the dock, glass corner
  fillets where the bar meets the screen, glass power and media buttons, white
  text on liquid glass, and a blur that samples padded wallpaper so its edges
  stop smearing. Glass reaches the Python desktop faces too, and the visualizer
  face can span the full screen width from its Customize tab
  (`barstyles/python/`, `modules/desktop/options/PythonVisualizerOptions.qml`).
- **Python catches up with Serpantinum 2.2.12.** The bar moves to upstream's
  module registry, so top and side bars share one set of modules, and gains
  bar thickness and edge-centred layouts, liquid-glass surfaces drawn over the
  current wallpaper, shader-drawn waves, visualizers, seek bars and gauges, a
  searchable guide, a Notes quick action, music balance controls and a dock
  app menu. The desktop face picker adds the circular battery, CPU, RAM, disk
  and temperature faces and a simple lyrics face. The Wellbeing tab now shows
  real usage from Ryoku's screen-time record instead of staying empty, icons
  stay icons when the global font is not a Nerd Font, and the pill and pacman
  workspace marks show their empty slots again. Ryoku still owns the launcher,
  clipboard, wallpaper, lock, capture, notifications, idle service, updates,
  desktop widgets and compositor integration
  (`quickshell/shell/modules/bar/barstyles/python/`, `services/ScreenTime.qml`).
- **Audio downloads keep the stream they came with.** The stash helper no
  longer transcodes every audio download to mp3: yt-dlp takes the best audio
  stream as it is and cobalt is asked for `best`, so nothing is re-encoded on
  the way in (`scripts/stash-cobalt.sh`, `tests/stash-probe.sh`).
- **A download notification says which video it was.** Finished and failed
  downloads carry the title: the probed one when the link was read first,
  otherwise the name the file landed under (`scripts/stash-cobalt.sh`,
  `quickshell/shell/services/Stash.qml`).
- **Ask and Agent point at the Hub when Rashin is off.** A read-only ask or an
  Agent message on a box without `ryoku-rashin` says to switch Rashin on in
  Ryoku Hub instead of naming a package to install by hand.
- **The painted frame band drops four fallbacks it could never reach.** `FrameChrome`
  is only visible while the sumi frame is active, so its per-edge reserves no
  longer carry a border-width arm for a state in which nothing is drawn. The
  exclusive-zone reserves above keep theirs, since a zone is claimed whether or
  not a band is painted (`modules/bar/Frame.qml`).
- **Every file dialog opens somewhere sensible.** "+ Browse" on a desktop
  widget, the Stage layer pickers, the wallpaper card and the profile picture
  used to open in the shell's working directory; the image choosers now start
  in the picture directory and the rest at home.

- **Shima tracks iNiR 2.33.0's surface work.** Afterglow and Light leak can
  texture Shima's frame, islands, panels and widget faces without taking over
  Ryogami's wallpaper or Ryoku's palette. Six matching looks join the theme
  gallery, updated custom Shima faces reload without restarting the shell, and
  toolbar labels stay centred inside their controls. Shima Settings can stay
  over the desktop or open as a normal window. The window is found and focused
  through Ryoku's compositor-neutral workspace service, so the choice works
  under Hyprland, niri and Wayfire (`quickshell/inir/`).

### Added
- **Ryogami has a Duel picker style.** One row of slanted cards: the chosen
  wallpaper stands tall and wide in the middle, its neighbours narrow and
  shorten the further out they sit, and the whole row glides as you step, with
  a video playing on the chosen card. Pick it under Settings, Layout & presets,
  Display mode; card height and width, slant, narrowing, corner radius, glide
  time, shadows and the row's position are its own settings. The design follows
  the wallpaper picker in Serpantinum by ilyamiro
  (`ryogami/picker/src/layouts/duellayout.cpp`,
  `ryogami/daemon/settings_schema_table.go`).
- **A surface request can name the trigger it was opened from.**
  `ShellState.requestSurfaceActive` now forwards its context the way
  `requestSurface` already does, and a caller passing `{ ownerRect: <global
  rect> }` gets the surface welded to that rect instead of its config anchor.
  A bar style can open a shell-owned menu under its own widget without
  rebuilding the menu, which is what kept the frame menus landing in a screen
  corner when anything but the frame rail asked for them
  (`services/ShellState.qml`, `modules/bar/Frame.qml`).
- **Apps installed through Stash can be removed again.** The ask bar's Tools
  list shows managed AppImages and extracted apps with a confirmed Uninstall
  action; the CLI also provides `stash-install.sh list` and `uninstall <id>`.
  Removal clears the payload, every launcher that points to it, and its icon
  while leaving the app's own data in place (`scripts/stash-install.sh`,
  `quickshell/shell/services/Stash.qml`,
  `quickshell/shell/modules/ask/AskTools.qml`, `tests/stash-install.sh`).
- **The ask box shows what a link can be fetched as before it downloads.**
  Paste a link and press Enter (or pick "Download URL"): the box reads the
  formats once and lists one row per tier under the file's own title, with a
  resolution or bitrate, an estimated size and its own Download button. The
  mode chips answer from that one probe, a link asked about before answers
  from a day-long cache, and a link that cannot be read shows the helper's
  reason and offers "Download best". The field's border turns green once the
  text is a link and never red, since the field also takes commands
  (`quickshell/shell/modules/ask/AskTools.qml`,
  `quickshell/shell/modules/ask/AskField.qml`,
  `quickshell/shell/services/Stash.qml`).
- **A download in flight can be stopped.** A running queue row carries the
  same cross the finished rows use; pressing it stops the job, cleans its
  partial files, and leaves the row reading "cancelled" with retry and dismiss
  (`quickshell/shell/modules/ask/AskTools.qml`,
  `quickshell/shell/services/Stash.qml`).
- **`stash-cobalt.sh probe <url>` answers with the tiers.** One `TIERS` line
  lists three heights for video and mute and the 320/128/64k rungs for audio,
  each with an estimated size and the selector that lands on it; `download`
  takes that selector, so the tier picked is the tier that downloads
  (`scripts/stash-cobalt.sh`, `tests/stash-probe.sh`).
- **Notification images are opt-in.** The reference text-only card remains the
  default and the server no longer advertises image support in that state.
  Turning images on adds a rounded thumbnail for the sent image, or the resolved
  app icon when there is no image (`quickshell/shell/modules/notifications/`,
  `quickshell/shell/services/{Config,Notifs}.qml`, `ipc/settings.go`,
  `../assets/rices/default/rice.json`).
- **Ask and Agent are separate modes in the Rashin bar.** Ask keeps its own
  read-only history and route picker; Agent keeps the persistent machine
  conversation, session history, and harness models. Continue with the agent
  adds a From Ask card for the next message, while Move to the agent runs the
  original question immediately (`quickshell/shell/modules/ask/`,
  `quickshell/shell/services/AskSession.qml`,
  `quickshell/shell/services/Needle.qml`).
- **The Rashin bar responds to every action.** Buttons press, controls give
  tactile feedback, mode changes crossfade, transcript items enter in order,
  the live marker and orb move smoothly, and the pinned Agent bubble stays
  clear of the bar (`quickshell/shell/modules/ask/`, `plugin/thinkingorb.cpp`).
- **Hidden Agent work reports back.** When a turn ends or needs approval while
  no Rashin surface is visible, a desktop notification opens the bar in Agent
  mode (`quickshell/shell/services/Needle.qml`).
- **Right-click an ii desktop widget for its quick settings.** The menu lists
  up to three of the widget's most used settings (time format, date, album
  colours, forecast, contour lines and the like) and flips them in place.
  Customize > Look picks one of twelve colour schemes for every ii widget, a
  see-through background and its opacity, and an optional plate behind the
  widget (`quickshell/shell/modules/desktop/ii/IiQuickControls.js`).
- **Super+K opens Kit.** The keybind cheatsheet becomes Kit, one card with
  five tabs under one search box: Keys (the shortcuts, as before), Commands,
  Phone, Dev tools and Typing test. Typing anywhere searches the open tab and
  jumps to the tab that matches; Kit remembers the last tab, and
  `ryoku-kit <tab> [<section>]` opens it on a given tab (`quickshell/keys/`,
  `scripts/ryoku-kit`).
- **Kit > Commands lists every Ryoku command.** Every command of every Ryoku
  tool, grouped by task, sits apart from a Linux library of the commands a
  beginner to intermediate user needs, filtered to the running edition. Commands
  can be copied, starred, run in a terminal when they need no input, or saved as
  your own (`quickshell/keys/commands/`).
- **Kit > Dev tools keeps the useful eleven.** Passwords and UUIDs (drawn from
  `/dev/urandom`), JSON, Base64, URL encoding, JWTs, Unix time, colours, regex,
  text diff and chmod (`quickshell/keys/devtools/`).
- **Your phone in Kit.** Kit > Phone walks through setup (install, the KDE
  Connect app, pairing, then USB debugging for the screen) and then carries the
  phone: ring, files, clipboard, links, typing, notifications with reply,
  contacts, Android apps, calls, and the phone's screen, camera and microphone.
  The KDE Connect and scrcpy services live in the shell, so a mirror, webcam or
  microphone keeps running after Kit closes; Kit reads their state and calls them
  over IPC. The services start only while Phone is turned on in the Hub
  (`quickshell/shell/modules/phone/`, `quickshell/keys/phone/`).
- **Phone notifications can stay off the desktop.** When "Show phone
  notifications" is off, KDE Connect's copies of phone notifications skip the
  popups while file-transfer results still arrive
  (`quickshell/shell/services/Notifs.qml`).
- **The ii dock design.** The dock ported from P3DROVFX's ii-p3drovfx joins the
  shared dock store as a fourth design: pick "ii" in the Stage Editor's dock
  page and the shell mounts the ported tray, its magnification, app groups,
  widget tiles (media, weather, tasks, sports, live preview, phone), the
  live-draw overlay, the alarm clock app and the design's own settings page,
  on Hyprland and niri alike. Its options live beside the other designs' in
  shell.json's one `dock` object, so the Hub, `ryoku-shell dock` and the stage
  edit pages keep working unchanged (`quickshell/shell/modules/dock/ii/`,
  `quickshell/shell/modules/dock/IiDockHost.qml`,
  `quickshell/shell/components/WorkspaceSlide.qml`).
- **Orpheus is Ryoku's default bar.** `Ryoku.Blobs` drops hang from the top
  edge with a voice in the middle that shows the time, the track, a fresh
  notification, or a recording, budding small bubbles beside it when it is
  busy. Every drop moves with the music. The lower edge rises on the beat and
  settles on the chosen feel, traced in ink where it lifts, and stays flat in
  silence. The Sound page's gain slider sets how much it reacts. The liquid form
  melts every drop into the edge; the square form keeps crisp corners and hangs a
  row of level blocks under the voice. Islands tuck the side drops into the
  screen corners, fused joins them, and full runs edge to edge, morphing between
  them; pages grow out of the drop they belong to, melt into a screen edge they
  reach, and close on a click anywhere else. Pages and the settings window use
  Ryoku's own controls on the frame's paper, and the settings window arranges
  modules by drag and drop. Every choice is confirmed by the shell daemon and
  retried until it lands, and the settings rail says when one could not be saved.
  New installs select Orpheus, and `ryoku doctor` moves stores with no
  `barStyle` or a retired style to it while keeping explicit choices
  (`quickshell/shell/modules/bar/barstyles/orpheus/`,
  `quickshell/shell/services/Config.qml`, `plugin/blobgroup.cpp`,
  `plugin/blobwave.cpp`, `plugin/shaders/blob.frag`,
  `../assets/rices/default/rice.json`, `../cli/internal/doctor/doctor.go`).
- **Kairos quick settings can forget a paired Bluetooth device.** The Bluetooth
  page offered only Connect and Disconnect, so a device paired from there could
  not be dropped without `bluetoothctl`; Forget now sits beside Connect on any
  device the adapter has saved, which is what a device that has gone stale on
  the other end needs before it will pair again
  (`modules/bar/barstyles/kairos/quicksettings/pages/BluetoothPage.qml`).
- **A shortcut can be removed instead of only moved.** Ryoku Settings > Keybinds
  gains a control per row that leaves an action with no chord at all, and a
  second press gives it one back. Until now an empty value meant "back to the
  shipped default", so a shortcut you did not want had to be parked on some
  other key. Switched-off binds are not registered by any supported compositor,
  are left out of the Super+K cheatsheet, and stay listed in Settings so the
  action remains findable (`desktop.keybindDisabled`).
- **`ryoku update` shows one bar per compilation on source boxes, with how long
  each piece usually takes.** The terminal and Hub share the per-piece view and
  first-build explanation.
- **Ryogami's settings gain a Lighting tab.** Settings > Lighting in the
  wallpaper picker detects RGB keyboards, mice, headsets, RAM, motherboards and
  laptop keyboards through OpenRGB, `asusd` and `qmk_hid`, and **Follow
  wallpaper & theme** puts a device on the live Matugen accent, so every new
  wallpaper or fixed theme recolours it. Every per-device control of the old
  Hub page is back: device modes and Ryoku-painted effects, fixed and per-zone
  colours, brightness, speed, direction, Save to device and hand-back. The
  daemon serves it through `lighting.*` calls that never block the picker and
  run `ryoku-hub lighting` underneath (`ryogami/daemon/lighting.go`,
  `ryogami/picker/qml/folio/Lighting*.qml`).
- **Download browser results carry Apply.** Every card and the preview pane
  offer Apply beside Save, for still and live wallpapers, YouTube clips and
  Workshop scenes. Enter applies the focused card, and results saved in an
  earlier session apply from their library copy. The per-source "Show Apply
  button" setting only ever controlled manual filter search and now says so
  (`ryogami/picker/qml/browser/`).
- **Package actions use DNF on Fedora.** Package search, install, remove,
  updates, stash dependencies, and the Nomarchy compatibility commands now go
  through the host seam instead of assuming pacman. Unsupported AUR-only
  actions stay unavailable rather than running a dead command.
- **The session starts the same way on systemd and on Void's runit.** Both
  compositors now call `ryoku-host session start` at login. On systemd it runs
  the exact chain the configs ran before; on Void it publishes the session
  environment to Turnstile and D-Bus activation and brings the Ryoku services
  up under runit, so nothing has to wrap the compositor in `dbus-run-session`.
  Reboot and power off go through login1 directly, so they work under elogind
  too, and Keep Awake, the lid policy, the Hub's timezone picker and the
  system keymap all have a runit path.
- **Bar power, service and time-zone actions now use `ryoku-host`.** The same
  controls work on systemd and Void's runit.
- Missing-dependency hints and the stash installer follow the system package manager on Void.
- Shell clocks, notification timestamps, weather and launcher clocks follow one global 12/24-hour preference; Super+Esc defaults to 12-hour time.
- Warning and critical battery alerts can each be enabled independently in
  Graphics & Power → Battery, including warning-only or critical-only modes.
- **Native battery alerts.** Every bar style warns once per discharge session at
  configurable warning and critical levels (25% and 10% by default). Configure
  or test them in Ryoku Settings → Graphics & Power → Battery. Alerts respect
  Do Not Disturb and retry notification delivery failures.
- **One dock for every bar style, in any design.** The dock is no longer tied
  to a bar style: pick the Ryoku, Python or Shima dock (or none) and it runs
  the same under QS Bar, Kairos, Shima, Python, Sumi and Nomarchy, on both
  compositors, with never two docks at once. Every dock setting now lives in
  the Stage Editor's Dock section: the design cards, placement, autohide,
  size, magnify, each design's own options, and one pinned-app list that all
  three designs and Sumi's rail share. QS Bar Settings, the Python guide,
  Shima's settings and Bar Studio link there, and `ryoku doctor` moves old
  per-style pins and dock options into the shared store in order
  (`quickshell/shell/modules/dock/UniversalDockHost.qml`,
  `quickshell/shell/services/Dock.qml`, `../cli/internal/doctor/doctor.go`).
- **Nomarchy: Omarchy's shell as a Ryoku bar style.** Pick Nomarchy in Bar
  Studio or the welcome tour and the Omarchy (quattro) bar runs on Ryoku, on
  both Hyprland and niri: its panels, menu, emoji picker, reminders, Agents
  usage, notifications and OSD. Ryoku keeps its own launcher, wallpaper,
  clipboard, lock, idle, night light, polkit, capture, updates, Super+Esc and
  every keybind. Omarchy plugins install as published, with
  `omarchy plugin add <repo> --enable` into `~/.config/omarchy/plugins`; the
  `omarchy` commands are linked only while Nomarchy is the active style, and a
  plugin that needs Hyprland is refused on niri with the reason. Colours follow
  the wallpaper or any of Omarchy's 22 themes
  (`quickshell/shell/modules/bar/barstyles/nomarchy/`, `nomarchy/`,
  `ipc/nomarchy.go`).
- **Choose what Super+Esc shows.** Ryoku Hub > Controls draws a miniature of
  the panel: drag its blocks into the order you want, hide whole blocks, and
  pick the parts inside them (the live graph, each vital, each connection tile,
  the sliders, session actions, plugin cards, and a new Now playing block). The
  layout is shared by every bar style and both compositors, applies live on
  every display, and anything hidden is never created, so a hidden graph or
  brightness probe costs nothing. If the shell cannot save the change, the page
  says so and offers Retry (`quickshell/shell/modules/sidebar/ControlsBoard.qml`,
  `ipc/settings.go`, `../hub/quickshell/pages/ControlsPage.qml`).
- **The mouse remapper knows more mice and plays macros.** A built-in catalogue
  names popular Logitech, Razer, SteelSeries, Corsair, Glorious and Zowie mice
  and labels their buttons; any other mouse still works with generic labels.
  MMO side grids (Razer Naga, Corsair Scimitar) and keys a mouse sends through
  its second, keyboard-class interface now show up as that mouse's buttons, and
  the full button range is bindable. A button can run a timed sequence of key
  taps, holds and delays with repeat and cancel-on-release, recorded or built in
  Hub > Input > Mouse (`ipc/mousemap.go`, `ipc/mousemacro.go`,
  `ipc/mousecatalog.json`).
- **Depth and Parallax offer five cut-out models.** Besides U2Net Portable and
  BiRefNet General Lite, the Stage Editor's model picker lists Silueta (small
  and fast), BiRefNet General (best edges and hair) and BiRefNet Portrait
  (people). Each quality tier keeps its own model choice in `stage.json`, the
  picker shows size, licence and download state, and changing a tier's model
  recuts the wallpaper with it (`scripts/ryostage`, `ipc/stage.go`,
  `quickshell/shell/modules/stage/StageDepthOptions.qml`).
- **Each workspace can keep its own wallpaper.** The picker's target choice
  now offers All, This monitor and This workspace, and the Stage Editor's
  wallpaper page has Use for this workspace and Clear workspace wallpaper.
  Ryogami resolves workspace, then monitor, then the shared wallpaper on every
  workspace switch, on both Hyprland and niri: a settled switch reveals with
  the usual transition, fast cycling cuts straight to the wallpaper you land
  on, video wallpapers paint their poster first, and the choice survives a
  restart. A Ryogami restart no longer leaves the desktop deaf to later
  wallpaper changes (`ryogami/daemon/workspaces.go`,
  `quickshell/shell/modules/wallpaper/Wallpaper.qml`).
- **First run is a live tour instead of a static slideshow.** Welcome now opens
  with the compact Ryoku artwork, lets a new user try all five shipped bar
  styles immediately, introduces wallpaper and Ryostore, and turns the
  essential shortcuts into useful actions. It follows the wallpaper palette,
  respects reduced motion and low-power mode, and fits smaller screens
  (`quickshell/welcome/`).
- **New installs land on Ryoku's default rice.** On the first login after a
  fresh install, the session intro applies the packaged default look (Orpheus
  with the shipped settings, matched on both compositors), picks a random
  wallpaper from the seeded set, and only then opens the welcome. A failed
  apply keeps the installer's marker and retries on the next login; existing
  accounts never carry the marker and are untouched
  (`scripts/ryoku-session-intro`).
- **Clipboard history supports keyboard selection.** The up and down arrows
  move through the entries and Enter copies the selected one and closes the
  panel, so the history is usable without reaching for the mouse
  (`quickshell/shell/modules/clipboard/`).

- **The Ask bar names its Agent mode.** The strip reads Ask / Agent / Tools /
  Web. Ask is the separate read-only question flow, Agent is the persistent
  machine conversation, and Chat remains the console's plain harness lane
  (`quickshell/shell/modules/ask/`).
- **The Ask bar is sealed.** Its header carries the Rashin mark from the icon
  theme (`rashin-app`), so the bar, the window and the console share one
  identity (`quickshell/shell/modules/ask/AskSurface.qml`). `deploy.sh` now
  also takes an app's `logo.svg` beside its `.desktop`, as the package does.
- **Login plays the cover animation into the desktop.** The reload cover now
  also runs at boot: each compositor's autostart raises it the moment the
  greeter hands over, and the freshly loaded shell releases it once wallpaper
  and desktop report ready on every screen, so the desktop never appears grey
  or flickers while the shell's surfaces cold-load. In boot mode the cover
  reads LOADING DESKTOP and holds up to 45 s before giving up
  (`scripts/ryoku-reload-cover`, `quickshell/reload-cover/`).
- **The wordmark sweeps while the cover waits.** The bundled brand mark
  regained its loading light sweep, so a held cover reads as working rather
  than frozen (`quickshell/reload-cover/ReloadMedia.qml`).
- **The Ask bar keeps mode-specific history and model drawers.** Ask history
  lists `rashin-asks.jsonl` and its route drawer lists Agent model before Prowl
  routes. Agent history lists persistent sessions and its model drawer shows
  the harness-wide saved pick, including Saved model unavailable when needed.
  Ctrl+Shift+H and Ctrl+Shift+M toggle the drawers
  (`quickshell/shell/modules/ask/AskSurface.qml`,
  `AskDrawer.qml`, `quickshell/shell/services/Needle.qml`).
- **Open Rashin and the Agent hand-off join Ask answers.** Continue with the
  agent carries a finished question and answer into a From Ask card; Move to
  the agent cancels unfinished read-only work and runs the question as an Agent
  turn. Open Rashin raises the companion window
  (`quickshell/shell/modules/ask/AskAnswer.qml`, `AskSurface.qml`).
- **Controls sets the power profile.** The Super+Escape panel gains a Power
  Saver / Balanced / Performance switch for the system power profile. It
  offers only what power-profiles-daemon reports, follows a change made
  anywhere else, and says so when the daemon is missing. The panel's
  Quick / Standard / Calm choice, which never visibly did anything, now sets
  the panel's open, close and reveal speed and is labelled Motion.
  (`quickshell/shell/modules/sidebar/PowerProfileControl.qml`,
  `quickshell/shell/services/SidebarState.qml`)
- **Controls is a live system and session panel.** Super+Escape opens the
  top-left panel with a native mini system monitor, richer connections, fine
  volume and brightness controls, inline per-application audio and per-display
  brightness drawers, hold-to-activate session actions, quick toggles, and a
  small settings popup. Heavy work runs only while the panel is active and
  motion respects the reduced-motion settings.
  (`quickshell/shell/modules/sidebar/`, `plugin/systemmonitor.cpp`,
  `plugin/systemgraph.cpp`)
- **The system monitor reads continuously.** Vitals sample four times a second
  with loads and transfer rates measured over a sliding one-second window, the
  graph keeps a minute and a second at that density and eases every new point,
  rate axis change, and meter over one sample period, so readings glide instead
  of stepping once a second. The oldest sample always lies beyond the graph's
  left edge and the crossing step is clipped there, so a full minute runs off
  the edge instead of ending on a point that snaps each sample. Expensive
  sensors (temperatures, battery, disk usage) still refresh once a second.
  (`plugin/systemmonitor.cpp`, `plugin/systemgraph.cpp`,
  `quickshell/shell/modules/sidebar/ControlsHero.qml`)
- **ryoshot is the one capture UI.** Super+Shift+S opens its floating Shot,
  Edit, OCR, Search, and Record bar. The bar gains a delay timer that captures
  the live region after the wait, the screenshots folder, and, with Record
  selected, microphone, key-press overlay, and webcam overlay toggles beside
  the desktop-audio one; the settings popover links to Hub > Recording
  (`quickshell/ryoshot/`).
- **Ask brings Rashin into a compact global bar.** Alt+Space opens separate
  read-only Ask and persistent Agent modes beside Tools and Web. A monochrome
  dotted orb narrates active work and a light beam rides the field while a
  request runs. The Agent can be pinned to a draggable, edge-snapped desktop
  bubble whose position persists (`quickshell/shell/modules/ask/`,
  `quickshell/shell/services/AskSession.qml`, `plugin/thinkingorb.cpp`,
  `plugin/borderbeam.cpp`).
- **A fifth bar style: Python.** The serpantinum shell (by ilyamiro, AGPL-3.0)
  is ported into the style folder as `python`: a top or edge bar of pill
  widgets that open into one morphing stage, with the ported network, sound,
  calendar, media, system panel, notification centre, dock, floating
  quick-actions rail, song pill, OSD pills and the style's own settings guide.
  The QML is serpantinum's; its data plane is Ryoku's. Workspaces, windows,
  the keyboard layout and monitor power ride the window-manager seam, so the
  bar behaves the same on Hyprland and niri; settings live in the `python` key
  of `shell.json` and apply live through the daemon; the palette follows the
  wallpaper (a guide preset can override it), the font picker writes Ryoku's
  single global font, and the blue-light rows drive the daemon's night light.
  Ryoku keeps what it owns: the launcher, the clipboard, ryogami, the lock
  screen, capture, updates and the desktop widgets, and the bar's buttons for
  those hand over to Ryoku's surfaces. While Python is the bar, the shell's own
  notification banners and OSD pills stand down so the ported ones draw alone;
  `python.general.notifications` / `python.general.osd` flip them back. Pick it
  with `ryoku-shell barstyle python` or Bar Studio.
  (`barstyles/python/`, `services/BarProducts.qml`, `services/Config.qml`)
- **Python's desktop widgets join the global roster.** Serpantinum's widget
  face library (clock, music, weather, visualizer, image, user, cpu, ram, temp,
  disk, battery, github, with their variant ladders) is ported into the style
  folder and hosted by Ryoku's desktop widgets, the same way the Shima faces
  are: the slot owns placement, size, lock and backing, the face only paints.
  Each widget's right-click menu and the Customize panel carry a
  Serpantinum/Ryoku style switch, so a face can keep its own plate or wear the
  shared paper-and-ink chrome, and the panel gains the faces' own options:
  clock seconds, music layout toggles, the image path and the GitHub account.
  The style's guide also regains its Welcome and Launcher tabs, and the bar's
  calendar, media and notification surfaces run error-free.
  (`barstyles/python/widgets/`, `modules/desktop/python/`)
- **Ryogami's bar is now a masthead.** The two rows of slanted skwd chips are
  gone. The picker opens under one quiet slab: the Ryoku mark settles in, the four
  libraries sit as words with their Japanese names (壁紙 Wallpapers, 配色 Themes,
  装い Rices, 工房 Workshop), and a bone plate slides to the open one, turning
  the letters dark as it passes over them. A search line, a Fraunces count and
  the light/dark and settings buttons finish the top row. Under a hairline, a
  second row holds only what the open library needs: Stills, Video and Scenes
  with a sliding rule, folder and order menus that unfold with a turning
  chevron, the hue chips, favourites, shape, size and auto-rotate for
  wallpapers; Design a theme for themes; Save look and Import for rices. The
  seven sort buttons are one Order menu. It sits at the top in every picker
  style, and the wall and sandy styles lay their cards out below it. The
  Visual style, Orientation and filter bar offset settings are removed, and
  `ryoku doctor` clears them from `ryogami.json`
  (`ryogami/picker/qml/chrome/FilterBar.qml`, `chrome/filterbar/`,
  `cli/internal/doctor/reconcile_retired_filterbar_keys.go`).
- **Ryogami speaks Ryoku everywhere, not just in the bar.** Settings, the
  download browser, the rice dialogs, the theme strip and the card badges drop
  skwd's slanted pink buttons and condensed type: real switches, bone plates for
  what is chosen, sliding rules, Fraunces numerals, no poster watermark. Cards
  bloom in from the one you are on when the picker opens and lift under the
  pointer. A new masthead button turns wallpaper colours on or off (matugen
  follows each wallpaper you apply; theme tiles now pick a fixed palette through
  the same setting). Search is rebuilt: it drops from the search line, types
  straight away, shows live match counts, and tags include or exclude with a
  click. Describe search says plainly when it needs a vision model and opens the
  import for it. MotionBGs, the live-wallpaper source iNiR's iris picker uses,
  now previews its clips, lets you pick Best (4K) or Light (HD), falls back to HD
  when a wallpaper has no 4K file, and saves downloads as videos
  (`ryogami/picker/qml/`, `ryogami/daemon/source_ryowalls.go`, `lens_*.go`).
- **Rices save, export and import from Ryogami.** The Rices tab's second row
  holds Save look and Import, and an empty tab offers both instead of
  sending you to Ryoku Hub. A rice's card keeps Apply, Fork, Restore and Delete
  and adds a Share row: Save look names a capture of this desktop and lists what
  it carries (it warns before replacing a rice with the same name), Export opens
  a folder browser with Home, Rices, Downloads and Documents one click away, and
  Import shows every folder holding a rice as a tile with its preview. Each
  command reports what really happened, a refused folder keeps the dialog open,
  and a new rice slides under the cursor once it lands. Wallpaper filters (type,
  colour, folder, favourites, shape, size) no longer empty the Rices and Themes
  tabs when left on
  (`ryogami/picker/qml/chrome/RiceShare.qml`, `RiceFolderBrowser.qml`,
  `RiceWorkshop.qml`, `ryogami/picker/src/core/libraryview.cpp`).
- **Night light AT THE CLOCK.** The Displays card's schedule was sun-only, so
  a fixed bedtime had to borrow the weather's sunset. A new switch warms the
  screen between the hours you choose: START AT and OFF AT rows each carry a
  12-hour time you can step by the hour, flip AM/PM, or type ("9:30 pm"), and
  the window wraps midnight like the sun one. It is exclusive with FOLLOW THE
  SUN, persists across restarts, and applies at once when armed.
  (`ipc/nightlight_schedule.go`, `../hub/quickshell/pages/DisplaysPage.qml`).
- **iRiS is now Shima, synced with iNiR 2.32.** iNiR's license terms keep
  the names iNiR and iRiS, their logo and the Kira mascot for snowarch, so the
  frame bar style is renamed Shima everywhere you see it, draws its own island
  mark, and drops the mascot. Internal ids and settings keys are unchanged, so
  nothing you set moves. The About page credits "Based on iNiR by snowarch"
  and gains a second tab for the Ryoku maintainer. The same pass brings
  iNiR 2.32 across: light, ink and dark schemes with per-scheme tone, colour
  and frost; widget stacks with dots and controls; a visualizer bubble and
  visualizer designs; an app-icon tile pack for plates; settings rows that say
  why they are locked; and upstream's repaint and wallpaper-decode fixes.
  Orbit, which is built on niri alone, and upstream's IrisGate are left out.
  Ryoku Hub's Bar Studio says Shima too, and Ryostore rebuilds a saved
  catalogue whose built-in bar styles carry old names, so the rename shows
  after an update without pressing refresh
  (`quickshell/inir/`, `inir/NOTICE`, `apps/ryostore/backend/`).
- **Shima follows iNiR's October work.** The frame gains Appearance › Edges:
  one edge for every surface, chosen once as a line or a lit glass edge, and
  Appearance › Button rows, which sets the Island's page buttons, the player's
  transport and the Control Center's header tools on one plate with the buttons
  inside it concentric. The desktop page's wallpaper header can be tuned (fade,
  veil, blur), the Island's page buttons fit while you record, and a full side
  moves the centre instead of squeezing the bar. Widgets keep their family's
  look, the shuffle reads files only so a folder is never a wallpaper, every
  installed font can dress the shell (with Montserrat bundled), hidden faces
  stop following live readings, and the Cookie clock's second hand keeps its
  own seconds so the shell no longer ticks per second for nobody. Orbit,
  upstream's on-screen keyboard and lock-screen work, and its niri-only pages
  stay out (`quickshell/inir/`).
- **Shima takes iNiR 2.33's independent work.** A curated sync of upstream's
  2.33 line, keeping every change that stands on its own and leaving the parts
  Ryoku cannot ship: an empty player now offers to open the music app you use
  most (ranked by listening time and Screen Time), the battery bubble draws a
  real battery with its charge, widget faces rest while nothing moves so idle
  desktops stop redrawing, settings sliders preview live and write once on
  release, glass dithers instead of banding, tiles light their top edge and
  chips fit large text, the Discord-overlay row only shows where it is
  installed, a notification action sent without a label reads Open, the update
  check keeps its last count when a check fails, Spotlight keeps up while you
  type, day and month names follow the shell's language, widgets keep their
  places across a scale change, blur keeps up with an opening body, the power
  menu blurs the whole wallpaper, and a busy I2C bus at login no longer loses
  the monitor. The package-manager probes now also read XBPS, and battery,
  network and Bluetooth gained simulate verbs for testing. What stays out is
  upstream's washi palette solver and wallpaper-grade texture effects, since
  Ryoku's matugen daemon and Ryogami own those jobs, plus the iRiS login screen,
  Void distro setup, Orbit, and the lock and niri-only pages
  (`quickshell/inir/`).
- **Per-widget Depth: in front or behind.** Right-clicking a desktop widget or
  a store tile, and the visualiser's own editor, now offer a Depth control
  that lifts just that widget above the subject cut-out or drops it behind
  every cut-out. The control shows only while the wallpaper has a subject,
  the choice persists in `stage.json`, and it lands live beside the Stage
  tab's own layer rows
  (`modules/desktop/WidgetMenu.qml`, `modules/desktop/PluginWidgetMenu.qml`,
  `modules/visualizer/EditBar.qml`, `modules/stage/Singletons/Config.qml`).
- **Ryogami has a new picker.** The wallpaper picker is rebuilt on skwd-wall v2:
  a C++ card scene drawn in one GPU pass, with the seven skwd styles (slices,
  depth, geometric, wall, sandy, card hand, collection), springs for every
  motion, and nothing running while it sits idle. It stays resident, so Super+W
  opens it within a frame or two, and Themes, Rices and Workshop switch in place
  instead of reloading. The settings folio carries every skwd setting plus
  Ryogami's own, with search, per-mode shape presets that preview live behind
  the page, and an index you can open straight to with `ryogami wallpaper
  settings <tab>` or the launcher's Wallpaper Settings action. A Download button
  on the bar opens the online browser: Wallhaven, the Steam Workshop (searchable
  without a key), Unsplash, Pexels, YouTube, Bing, MoeWalls, MotionBGs, Ryostore
  and repos, each with its own filters, previews and one-click save or apply.
  The bar also shows running downloads, scans and index builds with a Stop
  control, and a mute toggle and audio mixer whenever a video or scene plays.
  Wallpaper Engine scenes from the Workshop play through skwd-paper, with their
  user properties editable per scene. Playlists, a rule-based schedule (time,
  sun, weather, power), per-display placement, locks and audio, a theme designer
  and a theme audition come across too. Settings move to
  `~/.config/ryoku/ryogami.json`, owned by the daemon; the old picker's config
  is folded in once on first start (`ryogami/picker/`, `ryogami/daemon/`).
- **iRiS has a Ryoku look.** A toggle at the foot of the iRiS Settings rail
  (also in Studio and in Ryoku Hub's Bar Studio) switches the whole frame
  between the Ryoku look, paper and ink with kanji-sealed navigation,
  hairlines and inverted selection, and the iNiR look, kept exactly as
  upstream draws it. The Ryoku look is the default; only the material, glass
  and wallpaper-tint knobs -- fixed tokens under paper and ink -- hide while it
  is on.
- **The rest of iRiS came over.** Its desktop widgets (drawn above Ryoku's
  wallpaper), the wallpaper gallery (library, Wallhaven and live scenery,
  applied through ryogami), a PolicyKit prompt that presents Ryoku's own
  agent, and an optional ask-before-closing sheet.
- **ryoshot gains the region-selector front.** The screenshot tool now opens an
  iNiR-style floating bar -- Shot, Edit, OCR, Search, Record and a colour
  picker -- with crosshair guides that follow the cursor and rectangle, window
  or whole-monitor selection. Shot opens ryoshot's markup bar as before (its
  logo still opens Beautify, Enter still copies and saves); Edit goes straight
  to Beautify; OCR and Search reuse
  the shell's tools; the colour pick samples the frozen capture so it works on
  Hyprland and niri alike; Record hands the region to the shell recorder.
  Super+Shift+S, Print, `ryoku-shell screenshot`, and the iRiS region IPC open
  it on every bar style. The duplicate iRiS region selector was removed
  (`ryoku/shell/quickshell/ryoshot/`, `inir/modules/regionSelector/`).
- **The desktop widget editor is the iRiS one, in Ryoku's look.** Edit widgets
  opens a floating bar -- grid snap, grid step, Reset/Done, and a Widgets button
  that grows an attached panel: the whole roster as toggle rows (glyph, name,
  hint and a switch), grouped by source, searchable and keyboard-navigable --
  drawn in paper and ink and riding every bar style, replacing the old Add
  drop-down toolbar. Two iRiS widgets join the roster, rendered in the Ryoku look
  and stored in `widgets.json` beside the built-ins: **Day Progress** (a ring of
  the day elapsed) and **Shape** (a decorative mark). Every widget takes the same
  base -- placement, size, lock, backing and the Auto / Fixed / Gradient colour
  modes -- from `WidgetSlot`, plus its own options, and `ryoku-shell desktop
  editWidgets` opens the editor from a keybind on niri too
  (`modules/desktop/WidgetEditBar.qml`, `modules/desktop/WidgetPicker.qml`,
  `modules/desktop/dayprogress/`,
  `modules/desktop/shape/`, `shell.qml`).
- **The whole iRiS face roster is addable, and skinnable per widget.** Every
  vendored iRiS face -- clock, weather, now playing, controls, calendar, up
  next, tasks, notes, timers, screen time, vitals, batteries, world clock,
  date, profile, uptime and news -- now joins the roster through one adapter
  that hosts the upstream face inside `WidgetSlot`, so placement, size, lock and
  persistence come from Ryoku while the face itself is never reimplemented. Each
  carries a per-widget Style: iNiR draws it exactly as upstream (the default),
  and Ryoku is an added paper-and-ink skin -- chosen in the right-click menu and
  the Hub, never by the global frontend. Alongside the shared base and the Auto
  / Fixed / Gradient colour, each face gains its own geometry: corner radius,
  padding, hairline width and opacity, and backing opacity, all starting at
  today's look. `ryoku-shell desktop menu <widget>` opens a face's menu from a
  keybind too (`modules/desktop/iris/`, `modules/desktop/WidgetMenu.qml`,
  `modules/desktop/WidgetSlot.qml`).
- **The face-less iRiS widgets came over too.** The canvas widgets that have no
  face -- custom image, editorial, image converter, Japanese typography and the
  iRiS visualizer -- host the whole upstream widget at the slot's origin,
  unmodified in iNiR style; the Ryoku style wraps them in the slot's backing and
  geometry (their own colours stay, and the menu says so). The mascot is left
  out: its animation assets are not shipped in this tree, so it would only draw a
  broken frame (`modules/desktop/iris/IrisCanvasProvider.qml`). Hosting a
  list-based face no longer trips `StyledListView` on a cold iRiS config
  (`inir/modules/common/widgets/StyledListView.qml`).
- **The face-less iRiS widgets are fully tunable from their right-click menu.**
  Custom image, editorial, image converter and Japanese typography each grow a
  full options panel in their desktop menu, in paper and ink: the Japanese
  poster exposes its editorial text (title, secondary copy, seal, footer, date),
  layout/palette/font presets, the visible-element toggles, mirror and rotate,
  every size, weight, column, gap and letter-spacing, the manual palette roles
  and legibility, and content width and height; custom image its source, folder
  rotation, shape, fit, size and transition; editorial its copy, composition and
  size; the converter its output format. Every control writes the widget's own
  vendored config through the daemon's single settings writer, so the widget
  re-renders live and the presets apply through the upstream preset logic. The
  menu resolves each panel by widget key, so a new one is a new file plus a line
  in a catalog, never an edit to the menu itself. Two shared menu controls fill
  the gaps this needed -- a keyboard text field and a role-swatch colour picker
  (`modules/desktop/options/`, `modules/desktop/MenuTextField.qml`,
  `modules/desktop/MenuInkPicker.qml`, `modules/desktop/WidgetMenu.qml`).
- **The screen recorder is iNiR's, in the Ryoku look (clean cutover).** The old
  gpu-screen-recorder/wf-recorder backend and its frame-docked record HUD are
  gone; recording now runs iNiR's wf-recorder pipeline -- hardware encode
  dispatched to the strongest GPU (NVENC on NVIDIA, VAAPI on a discrete AMD/Intel
  render node, libx264 fallback), compositor-neutral wlr-screencopy capture -- and
  is driven through one command API, `ryoku-shell record start|stop|status`,
  handled by the daemon. The floating record island -- a draggable pill with a
  live clock, the audio state and a stop button -- replaces the old HUD as the one
  recording surface on every bar style, placed on the output being recorded and
  clamped inside its work area. A default (Quick) capture saves and notifies; the
  capture card keeps its opt-in post-actions -- Studio (records with a cursor
  sidecar and opens the clip in Ryoku Motion), Edit-when-done, and a Discord-sized
  copy (`scripts/ryoku-cmd-record`, `scripts/ryoku-cmd-recording-saved`,
  `scripts/ryoku-cmd-studiorecord`, `scripts/ryoku-cmd-edit-recording`,
  `scripts/ryoku-cmd-discord-compress`, `ipc/record.go`, `services/Recorder.qml`,
  `modules/bar/RecordIsland.qml`, `modules/bar/popouts/CapturePopout.qml`).
- **iRiS catches up with iNiR's latest wave.** The vendored frame family now
  carries upstream's newest desktop widget editor (quick controls, identity
  marks, design presets), Island and Dock refinements, the reworked settings
  pages and themes, wallpaper-luma legibility and the new fonts, adapted to
  Ryoku's seams (`../inir/`).

### Changed
- **The spectrum feed stays quiet in silence.** A band at the noise floor now
  reads as silent, a silent frame that follows another no longer rewrites the
  levels, and the settle-to-flat timer writes once instead of every 120 ms, so
  music surfaces rest in a quiet room
  (`quickshell/shell/services/AudioBars.qml`).
- **Python catches up with serpantinum's fixes.** A curated sync of the
  upstream shell's bug fixes and small features that stand on their own,
  leaving its rearchitecture out: the clock stops re-evaluating its date string
  every tick and the keyboard-lock watcher keeps its LED files open, so the
  style idles cooler; the weather and calendar pills read Offline instead of
  showing a stale forecast when updates keep failing; a hidden image box stops
  decoding its GIF; the lyrics search matches better and fixes word spacing for
  non-Latin scripts; battery notifications deduplicate and wait for the
  language files; the draw action exports and copies again; song art caches one
  thumbnail per player instead of mixing them up; the equalizer runs; an input
  that loses focus no longer strands the arrow keys; the popup stage hides only
  after its close animation; and the guide can search the OSD and notification
  rows. With no language chosen the style now follows the system locale, and
  its buttons draw their glyphs from Ryoku's own icon face. What stays out is
  upstream's bar-module and widget-face registry, its canvas-to-shader rewrite
  and the features hung on that structure, the emoji picker, and the lock,
  clipboard and launcher work Ryoku owns (`barstyles/python/`).
- **Picker style lives in QS Bar Settings.** Tanzaku, Hearthstone or Carousel
  for the theme, wallpaper and media pickers is chosen on the Bar route of QS
  Bar Settings, next to the rest of how the bar looks, and switches the pickers
  live (`quickshell/shell/modules/bar/barstyles/qsbar/controlcenter/routes/BarsRoute.qml`).
- **The picker's Download browser is a store.** Providers sit in a rail on the
  left with the selected provider's filters under them; the results fill the
  whole height in a grid that sizes its columns to the width, with a real
  scrollbar and a page strip (page N of M, Previous, Next, Load more) instead
  of invisible auto-paging. Loading more no longer jumps the grid back to the
  top. Opening a result slides in a side pane sized to the picture, with the
  live clip for video sources, the metadata, and Save, Apply and Copy id
  right under it; the grid reflows beside it. Hover actions are a bar on the
  card (`ryogami/picker/qml/browser/`, `ryogami/picker/src/layouts/walllayout.cpp`,
  `ryogami/picker/src/scene/cardfield.cpp`).
- **The Ask bar lists Agent model before Prowl routes.** Its Ask route drawer
  offers the harness model, then Prowl's active set, capability axes, and named
  sets. This choice is separate from the Agent model drawer
  (`quickshell/shell/modules/ask/AskSurface.qml`,
  `quickshell/shell/services/Needle.qml`).
- **The visualiser's deep settings moved onto the desktop editor.** The
  placement bar grew a gear that opens a square drawer of everything it has no
  room for: playback (enabled, idle wave, frame rate, adaptive quality), shape
  (corner style, segments, bar width, grow direction, spin, reflection, bloom)
  and the edge field's whole vocabulary, scrollable, dimming what the current
  look ignores. `S` opens it too. The frame rate row shows a muted "capped 30"
  or "capped 24" while adaptive quality is shedding frames, so the governor is
  visible instead of silent. The visualiser no longer drops to 30 fps after a
  reboot or a power-profile flip (the resume spike tripped the governor, and
  the Hub could rewrite the file before it had loaded), and the shipped
  defaults are now 60 fps and the wave look
  (`modules/visualizer/SettingsPopup.qml`, `EditBar.qml`, `Placer.qml`,
  `Singletons/Config.qml`, `Motion.qml`, `AuraMotion.qml`,
  `VisualizerView.qml`).

- **The screen recorder is GPU Screen Recorder.** The wf-recorder pipeline is
  gone: capture and encode now run entirely on the GPU through
  `gpu-screen-recorder` (the Arch package, not the flatpak), which handles the
  hybrid-GPU dispatch, the desktop+microphone mix, and the CPU fallback
  itself. Control runs over GSR's IPC socket, so stop always finalizes the
  file cleanly, and the record island gains a pause/resume button. The
  capture card's record zone now carries the recorder's own settings as
  tap-to-cycle chips (codec, quality, framerate, container) plus a
  Record-cursor switch and a link to Hub > Recording, which grew the full GSR
  surface (bitrate mode, container, audio codec, color range, keyframe
  interval, output resolution). Studio and Edit-in-Ryoku-Motion are gone with
  the Ryoku Motion removal; the Discord-sized copy stays. Region geometry is
  sent in physical pixels so a crop lands exactly where it was drawn on a
  scaled display, on Hyprland and niri alike
  (`scripts/ryoku-cmd-record`, `ipc/record.go`, `services/Recorder.qml`,
  `services/Capture.qml`, `modules/bar/popouts/CapturePopout.qml`,
  `modules/bar/RecordIsland.qml`, `../inir/services/RecorderStatus.qml`).
- **Optimising images keeps the originals.** As in skwd, each image the optimiser
  re-encodes leaves its original in Ryogami's trash
  (`~/.local/share/ryogami/trash`), which the Library tab's retention settings
  empty; before, the originals were deleted outright. Deleting a wallpaper
  from its card still removes it for good, and now removes the file itself for
  animated images too, not only their cached clip (`ryogami/daemon/`).
- **A widget's Customize sheet replaces its screen-tall menu.** A desktop
  widget's right-click menu is short again -- Style, Size, Lock, a primary
  Customize row, Hide, and Settings/Reload -- and Customize opens a paper-and-ink
  inspector docked beside the widget (on the side with more room, never over it)
  on its own Overlay surface that stays open while the widget retunes live. Its
  tabs -- Look, Placement, then one per group of the widget's own options panel,
  derived from that panel's section headers without rewriting the panel -- gather
  every setting the strip used to stack, and `ryoku-shell desktop customize
  <widget>` plus a Customize affordance on the Edit-widgets picker open it too
  (`modules/desktop/WidgetMenu.qml`, `modules/desktop/WidgetInspector.qml`,
  `modules/desktop/Desktop.qml`, `modules/desktop/WidgetPicker.qml`, `shell.qml`).
- **Ryoku's desktop is the one place widgets are drawn.** The vendored iRiS
  background widget canvas no longer mounts under the iRiS bar style, and no iRiS
  surface sits over the wallpaper, so a face is painted once, on Ryoku's
  desktop, rather than twice. The Ryoku-versus-iNiR widget look is keyed per
  widget now, not by `iris.appearance.frontend`, so flipping the frame's
  frontend leaves the desktop faces alone
  (`inir/modules/iris/ShellIrisPanelsImpl.qml`,
  `inir/modules/iris/critical/ShellIrisCriticalPanels.qml`,
  `inir/modules/background/widgets/AbstractBackgroundWidget.qml`,
  `inir/modules/background/widgets/WidgetSurface.qml`).
- **`ryoku-shell hub open widgets` opens the desktop widget editor.** The Hub's
  Widgets page is gone, so the deep link -- an old keybind or script -- now
  enters the on-desktop widget editor rather than a page that no longer exists
  (`ipc/control.go`).
- **The Ryoku look keeps its Colour tab.** Accent and highlight follow the
  wallpaper -- Ryoku's native matugen primary, from `~/.cache/ryoku/colors.json`
  -- or a chosen hue, badges pick their source, and the light an open body
  carries is honoured. Ink stays the monochrome default, so the paper-and-ink
  base is unchanged until you ask for colour. The look toggle at the foot of the
  Settings rail now sits flush with the rail's rows instead of cramped against
  the mark (`inir/modules/iris/style/IrisStyle.qml`,
  `inir/modules/iris/settings/IrisOptions.qml`, `IrisSetting.qml`,
  `IrisSettings.qml`).

- **Desktop widget cards are paper, and moving them is smooth.** A backed
  widget's plate is now pure-black paper with a palette-following bone hairline
  instead of a fixed dark glass card. Dragging a widget follows the pointer
  freely and snaps to the grid once, on release, with an animated settle -- no
  per-frame writes, so it no longer feels laggy -- honouring the editor's snap
  toggle and step. The edit bar's roster rail scrolls with the wheel, touchpad or
  a flick and fades at its edges, with no arrow buttons to click
  (`modules/desktop/WidgetSlot.qml`, `modules/desktop/WidgetEditBar.qml`,
  `modules/stage/Singletons/Config.qml`).

- **One right-click menu, everywhere.** The desktop right-click menu is now the
  same surface on every bar style: the iRiS menu's structure -- a calm grid of
  quick-action tiles (wallpaper, widgets, visualiser, search), each sized to its
  name so nothing clips, over the
  desktop's own actions -- drawn in Ryoku's paper and ink, with the card growing
  out of the click point. The dock's app menu and the in-shell tray menu wear the
  same rows and inks, so a context menu reads as one family instead of three
  (`modules/desktop/DesktopContextMenu.qml`, `MenuQuick.qml`, `MenuRow.qml`,
  `modules/dock/DockMenu.qml`, `modules/bar/TrayMenu.qml`).

- **Agent is the desktop's persistent live Rashin conversation.** The bar and
  bubble render the daemon stream as it arrives: thinking folds, replies stay
  ordered around tool calls, tool rows show input, status, output or diff, and
  approvals sit inline. The searchable model picker shows the harness-wide
  saved choice. An explicit From Ask card is the only way a read-only Ask
  enters this transcript (`modules/ask/AskChat.qml`,
  `modules/ask/AskHandoffCard.qml`, `services/Needle.qml`,
  `services/lib/chatstate.js`, `modules/launcher/shared/AskPanel.qml`).

- **iRiS cards and the Control Center grow out of the frame.** The default
  iRiS theme now melts an opened body into the bubble or edge it came from, so
  it reads as one silhouette with the frame instead of a panel floating beside
  it. The sharp themes keep their crisp joins, and the Fusion slider still
  sets it. Edge bubbles also sit a little off the band so their ring never
  grazes the frame.
### Fixed
- **Orpheus keeps every saved module choice.** System readings, shortcuts and
  status items loaded through `shell.json` no longer fall back to their default
  lists after a save or shell restart
  (`quickshell/shell/modules/bar/barstyles/orpheus/settings/Prefs.qml`).
- **Unreadable mouse devices no longer make the shell daemon spin.** The mouse
  remapper keeps failed nodes on a capped exponential retry, resets that delay
  on hotplug, and logs one useful error per failure streak instead of rescanning
  continuously. It also leaves input nodes closed until a binding or button
  capture needs them (`ipc/mousemap.go`, `ipc/mousemap_test.go`).
- **The Main launcher keeps every app tile inside the palette.** The all-apps
  grid now sizes its columns from its actual inner width and adapts the arrow-key
  stride with it, so the last column stays visible at whole and fractional
  display scales (`quickshell/shell/modules/launcher/variants/main/ResultGrid.qml`,
  `Launcher.qml`).
- **Each ii dock keeps running apps on its own monitor, and an empty pin list
  stays empty.** Isolate monitors now scopes every app's windows to the dock's
  output while retaining pinned apps and windows whose output is not known yet.
  Turning isolation off keeps the shared list, and removing the final pin records
  that the empty list was chosen instead of restoring starter apps after reload
  (`quickshell/shell/modules/dock/ii/DockContent.qml`,
  `quickshell/shell/services/Dock.qml`).
- **The dock's sports scoreboard no longer eats all memory and the network.**
  On a fractional display scale, a team logo still loading dropped out of its
  layout slot, so its width became its own decoded width; `StyledImage` asked
  for a decode at that width times the scale, the logo came back bigger, and it
  loaded again. Each round re-downloaded the logo, and the shell reached 40 GB
  within a minute whenever a match was on the dock, starving the machine until
  connections dropped. `StyledImage` now keeps its last decode size while the
  image sizes itself, sets both sides in one step, and caps the request at the
  window (`ui/widgets/StyledImage.qml` in the ii dock and
  `stage/modules/common/widgets/StyledImage.qml`).
- **A runaway surface can no longer take the machine down with it.** The
  daemon samples each supervised `qs` once a second and kills one whose
  resident plus swapped memory passes a quarter of RAM (never under 3 GiB),
  then respawns it with a growing delay and logs why, instead of waiting for
  the kernel to act once swap is full (`ipc/memwatch.go`).
- **Every ii dock widget works on Hyprland and niri.** A panel or menu now
  opens one at a time, switches straight to another tile's panel, takes typing
  in its fields, and closes on Escape, a click on the desktop or an app, or a
  second click on its tile. The Clipboard panel lists its history again
  (it failed to load and collapsed to a thin bar) and says when it is still
  loading. AI usage shows the provider that has data instead of "?", explains a
  signed-out or stale provider, and offers sign-in only where it applies. Water
  keeps its week, Tasks opens a panel to add and finish tasks, Weather opens its
  forecast, Media opens its controls above the widget, Phone and Send reach the
  paired phone, the Clock opens one window, and "Widget settings" lands on that
  widget's row in the Stage Editor. Live preview says it is unavailable where
  the compositor cannot capture windows (`quickshell/shell/modules/dock/ii/`,
  `quickshell/shell/modules/dock/IiDockHost.qml`).
- **Customize on an ii desktop widget opens beside it with its own settings.**
  The inspector docked to the middle of the screen and every widget's page
  said it was disabled with its text cut off at both edges. It now opens next
  to the widget, shows the widget's real settings, and those settings reach the
  widget, its shadow included. All 87 ii widgets load: the services they share
  with the dock (tasks, notes, timers, water, calendar, weather, LocalSend) run
  once instead of twice, and the missing ones (at a glance, translator, earbuds,
  email, lyrics, the audio spectrum) are in place (`quickshell/stage/services/`,
  `quickshell/stage/modules/ii/background/widgets/`,
  `quickshell/shell/modules/desktop/`).
- **ii desktop widgets are solid again.** Their cards, digits and text were
  painted with the desktop's see-through ink tints, so on a bright wallpaper a
  clock's card faded to a ghost and the Nagasaki text clock all but vanished.
  They now take the wallpaper palette's own surfaces and accents, as the
  original library draws them; Customize > Look > See-through background makes
  them translucent on purpose. Unselected choices on their settings pages are
  readable too (`quickshell/stage/services/WidgetColorScheme.qml`).
- **Customize shows the widget you opened it on.** Opening Customize on one ii
  widget after another kept the first widget's page, so the Nothing wheel clock
  showed PC Battery Bars' "widget disabled". The page now follows the widget,
  and the first time it opens on that widget's own settings
  (`quickshell/shell/modules/desktop/WidgetInspector.qml`).
- **Every ii widget's settings do what they say.** Each widget's page was
  checked against the original: switches that changed nothing now work or are
  gone, settings the widget reads but nobody could reach got a control (the
  Nothing wheel clock's time format and date header, weather details, the
  calendar's week start and event count, photo crop or fit, battery
  percentages and more), and the widgets that had settings but no page got
  one. The landscape EasyEffects preset now lies on its side instead of
  standing (`quickshell/stage/modules/settings/configs/widgets/`).
- **The Notes, Android search bar and EasyEffects preset widgets show up.**
  They failed to load without a word (a drawing helper, an effects table and
  its style were never brought over, and the search glyph set a read-only
  size), so placing one left an empty spot. A widget that cannot load now says
  why in the shell log. The square and plain photo widgets with no photo picked
  show the current wallpaper, a live wallpaper's still frame included, instead
  of an old one (`quickshell/stage/modules/ii/`,
  `quickshell/shell/modules/desktop/ii/`).
- **Picking a file no longer crashes the shell once its window has been
  rebuilt.** Quickshell deletes the window behind a hidden layer-shell or popup
  surface, and Qt's non-native `FileDialog` kept a bare pointer to the
  implementation it had parented to that window, so the next "+ Browse" on a
  desktop widget, Stage layer pick, profile-picture or subtitle chooser, VPN
  import or dock-folder pick dereferenced freed memory (a segfault on Qt 6.12,
  the dialog silently doing nothing before). Every site now goes through
  `Ryoku.Ui.FileDialogHost`, which builds the dialog for the window it opens in
  and drops it when that window goes away (#405).
- **The dedicated microphone-mute key works again.** `XF86AudioMicMute` now
  toggles the default PipeWire source on every supported compositor (#394).
- **Super+T is labelled “Group windows (tabbed)”.** The clearer name distinguishes
  the window-group toggle from the terminal shortcut older releases used (#378).
- **Staggered launcher results no longer create binding loops.** An Entrance
  that fills its parent no longer derives its implicit size from children that
  fill it in turn, stopping repeated geometry warnings and memory growth (#383).
- **A proportional system font no longer reaches the terminal.** The font
  pipeline applies the UI and terminal families independently, defaulting kitty
  and the desktop monospace setting to JetBrainsMono Nerd Font while the shell
  and apps keep Space Grotesk.
- **Monitor reconnects now trigger the shell's screen-settle handler.** The
  `screensChanged` callback restarts its Timer by QML id instead of reading a
  nonexistent property from `root`; without the timer, the per-monitor surface
  model could stay stale after an output reappeared (#312).
- **A source checkout builds the Ryogami picker without guessing at Vulkan.**
  `ryoku track unstable && ryoku update` stopped half a minute into the picker
  with `fatal error: vulkan/vulkan.h: No such file or directory` on a machine
  without the Vulkan headers: the packaged builds declare them, the source build
  never did. The build now asks for the header while configuring and names the
  package when it is missing, and the Fedora RPM declares it like the PKGBUILD
  and the Void template already do. `ryoku track` installs the headers with the
  rest of the build toolchain on all three distributions, so the first source
  build after switching channels goes through.
- **Ask and the AI pill behave on a box without Rashin.** A quick ask
  (Alt+Space, or the launcher's `\`) used to sit on "waking the needle"
  forever when `ryoku-rashin` was missing, and a chat message vanished into a
  queue that never drained. Both now answer "Not installed · install
  ryoku-rashin", the wording the Hub's Rashin page already uses. The qsbar AI
  pill stays hidden when the usage collectors are not installed, instead of
  showing an empty "0%" chip whenever a coding agent is running
  (`services/AskSession.qml`, `services/Needle.qml`,
  `qsbar/modules/ClaudeWidget.qml`).
- **Ryogami's Workshop tab finds your Wallpaper Engine scenes.** On the first
  run after an install the tab said "No Wallpaper Engine scenes yet" until
  ryogami restarted, because the picker never refreshed it after the first scan.
  Wallpaper Engine installed on a second Steam library or under Flatpak Steam is
  now found through `libraryfolders.vdf`, and scenes render with that install's
  assets, which also makes the WE assets directory setting do something
  (`ryogami/daemon/steam_libraries.go`, `ryogami/picker/src/core/library.cpp`).
- **Wayfire keeps the desktop visible and wallpaper transitions render on its
  GLES path.** Deck frost now counts only real application toplevels, so
  layer-shell residue cannot turn the haze into an opaque cover over the
  wallpaper and desktop widgets. The Edge transition no longer passes local
  arrays between shader functions, which the GLSL ES 100 backend rejected, and
  any unsupported catalogue shader falls back to the portable fade instead of
  leaving the desktop transparent (`quickshell/inir/services/CompositorService.qml`,
  `quickshell/shell/modules/wallpaper/Backdrop.qml`,
  `quickshell/shell/modules/wallpaper/skwd/edge-transition.frag`).
- **Wallpaper frost no longer blinks when a window changes its title.** Window
  presence now follows the compositor's application-window row while its
  foreign-toplevel metadata catches up, so the shared desktop treatment stays
  steady across Wayfire, Hyprland and niri.
- **Fullscreen shell reactions now follow the neutral window-manager state.**
  Fullscreen windows hide the dock and widget canvas, silence banners, apply
  game mode and OSD rules, and enable auto-DND under every supported compositor.
- **Bluetooth devices stay connected after pairing.** Ryoku now stops discovery
  before it pairs or connects, trusts a new bond before connecting, and retries
  the first post-pair connection once. The shell, every bar style, Nomarchy and
  the Hub use the same sequence (#373).
- **Shima and Stage clocks now follow the global 12/24-hour setting.**
  Weather forecasts and sun times, calendar events, Pixel clocks, previews and
  scheduled-anime times no longer keep their own fixed hour cycle.
- **Battery warnings fire once under every bar style.** Shima and Nomarchy no
  longer send their own low-battery notification beside the shell-wide alert.
  Shima keeps its warning sounds and automatic suspend, while its retired
  per-style warning thresholds are removed.
- **Deck frost stays light while the desktop moves.** The haze is a fragment
  shader now, so moving or focusing a window updates uniforms instead of
  rebuilding and uploading a full-screen Canvas texture. Video wallpapers and
  inline visualizers keep the haze but skip the full-output blur pass, and the
  focus ring subtracts the output origin before drawing on a second monitor.
  Windows without trustworthy positions use a whole-surface haze. The
  `deckFrost` setting is validated from 0 to 1, and zero fully disables the
  effect even with a deep window stack
  (`quickshell/shell/modules/desktop/DeckFrost.qml`,
  `quickshell/shell/modules/desktop/deck-frost.frag`, `ipc/settings.go`).
- **Provider searches no longer freeze the wallpaper picker.** The daemon served
  each picker's requests one at a time and ran network searches inline with a
  90 second timeout, so a slow Wallhaven or YouTube search held every other
  click: a 2.4 s YouTube search delayed the status, settings and library calls
  queued behind it by 2.4 s; they now answer in under 2 ms. Searches, Workshop
  searches, semantic queries and colour previews run on bounded workers, a newer
  search cancels the older one from the same picker, searches give up after
  20 s, stale thumbnail jobs are dropped and download progress is rate-limited
  (`ryogami/daemon/daemon.go`, `source_*.go`, `workshop_*.go`).
- **Browsing download sources is smoother.** A focused live wallpaper card no
  longer streams and software-decodes the full remote clip (the preview pane
  plays it), filter bursts send one search, a thumbnail arriving updates only
  its card, the status line floats over the grid instead of pushing it down,
  loading the next page keeps the scroll position and drops results the source
  repeats, and the click-away layer that logged an anchoring warning on every
  open is fixed (`ryogami/picker/qml/browser/`, `src/core/remoteresults.cpp`).
- **Typing in the wallpaper search filters once per pause, not once per key.**
  The library refilters 140 ms after typing stops, keeps a running filter
  animation instead of restarting it, updates the card list incrementally, and
  a late semantic reply can no longer replace a newer query's results
  (`chrome/SearchPanel.qml`, `src/core/libraryview.cpp`, `src/scene/`).
- **Ryogami works with Fedora's ffmpeg.** `ffmpeg-free` has no x264 or x265,
  so live wallpaper transcodes, animated previews and upscaled videos failed.
  They fall back to OpenH264, VA-API drivers are found in lib64, an HEVC source
  the system cannot decode fails with a clear message, the video optimiser says
  why it is off, and the picker's QML module resolves from `/usr/lib64/qt6/qml`
  (`ryogami/daemon/codecs.go`, `transcode.go`, `process.go`).
- **An untouched wallpaper picker stops drawing.** Every stationary pointer
  event over the picker scheduled a full repaint, so an open picker rendered
  frames continuously while nothing moved; it now sits idle until something
  changes. Inline video previews start only for the settled visible card and
  release their player when a sheet or the search panel covers them
  (`src/scene/cardfield.cpp`, `src/layouts/handlayout.cpp`,
  `src/render/previewvideo.cpp`).
- **The first Super + W after the daemon starts opens the picker.** The daemon
  launches a hidden picker at start and treated it as ready before it had
  subscribed, so an open request in that window went to nobody and the user
  had to press the key twice. Requests now wait for the picker's subscription
  (`ryogami/daemon/process.go`, `daemon.go`, `qml/RyogamiShell.qml`).
- **Lists in daemon replies reach the picker as real arrays.** Replies went
  through QVariant, so nested lists failed `Array.isArray` and code that
  checked for an array treated them as empty (`src/core/daemon.cpp`).
- **Wallpaper GPU names an NVIDIA card waiting for a restart.** After an NVIDIA
  driver update the old kernel module stays loaded until a reboot and Vulkan
  cannot open the card, so the picked card showed as "Unavailable GPU". The list
  now reads the card from the kernel driver and says "restart to use it"
  (`src/core/gpudevices.cpp`, `qml/folio/FolioOptions.qml`).
- **Screen recording works on machines without a hardware video encoder.**
  The codec check refused every GPU that could not encode H.264, AV1, VP9 or
  VP8, and any machine where GPU Screen Recorder's probe failed, so Intel
  boxes without VA-API, nouveau, virtual machines and broken-driver sessions
  never started a capture. It now tries another hardware codec, then H.264 on
  the CPU, and only refuses when nothing can encode. A capture that dies says
  why: a pending restart after an NVIDIA driver update, a session without a
  GPU driver, or GPU Screen Recorder's own error, also written to the journal
  (`ryoku-cmd-record`) and to `~/.local/state/ryoku/recorder.log`. Region
  captures pass the box straight to `-w`, since GSR 6 deprecated `-region`.
- **Bar Studio no longer revives the retired frame-local dock store.** New
  frame-bar writes keep the schema version but leave dock settings in the
  universal top-level store; legacy nested pins remain readable until doctor
  migrates them.
- **Running apps with reverse-DNS desktop IDs show their real dock icon.**
  Window app IDs such as `xwaylandvideobridge` now resolve hidden
  `NoDisplay` entries such as `org.kde.xwaylandvideobridge.desktop` through
  the shell's shared desktop-entry matcher. Apps with no matching entry draw
  Ryoku's app-grid glyph instead of Qt's missing-image checkerboard.
- **Power profiles work with either system provider.** Nomarchy, game mode and
  `ryoku-power` now read and switch profiles through ryoku-shell's PowerProfiles
  D-Bus client instead of requiring a provider-specific command.
  The same controls work with tuned-ppd and power-profiles-daemon.
- **The AI usage pill sees OpenCode 2.x sessions.** The collector only knew
  the pre-2.x message store, so every 2.x install read as stale with zero
  tokens and the OpenCode card stayed empty (#365). It now reads the
  `session_message` table, detecting the blob, role and time columns from the
  live schema so a future rename degrades to the old layouts instead of going
  silent again (`bin/opencode-usage`).
- **The dock stays in view while the Stage Editor edits it.** Opening the Dock
  catalogue hid the dock itself, so every setting was applied blind. The dock
  now holds visible and clickable on the edited screen for all three designs,
  and the mode's viewport shrinks around the edge it occupies
  (`quickshell/shell/modules/dock/`, `barstyles/python/dock/`,
  `inir/modules/iris/dock/`).
- **The chosen dock design card is readable on every palette.** Its plate is
  the inverted one, but the labels and the miniature kept the paper ink, which
  vanished against it on a light theme; they now follow the plate
  (`quickshell/stage/modules/ii/editMode/EditDockDesignPicker.qml`).
- **A fast boot still gets the polkit prompt.** The shell registered its
  authentication agent once at login and gave up if logind had not yet marked
  the session the display one; polkitd then rejected it ("the session and the
  caller differ") and the whole session ran with no agent, so `pkexec` failed
  with no dialog until a manual shell restart (#336). The registration now
  retries that transient rejection off the startup path, and still stops on a
  real second agent holding the slot.
- **Turning a monitor off and on no longer crashes the shell.** The volume
  panel, the popout, the framebar menus and the sidebar mixer listed the
  settled audio devices straight to a Repeater. When PipeWire destroyed a
  monitor's audio sink on unplug, that dead entry could still sit in the list
  while the bar rebuilt for the new screen, and Quickshell segfaulted
  initialising its delegate (#345). Every one of these views now drops a
  device whose node is gone before it reaches the model.
- **Void relogins restart the desktop cleanly.** The Turnstile services now bind
  to each graphical login and stop with it, so the shell, bar, and video
  wallpaper return after logout even when another user session keeps runit up.
- **Recording stays quiet when `gsr-cli` is missing.** The status checks stop
  instead of filling the shell log every few seconds (`services/Recorder.qml`).
- **The plugin widget menu loads again.** Its opacity signal shared a name
  with the built-in `opacityChanged`, which current Qt rejects, so the menu
  never appeared (`modules/desktop/PluginWidgetMenu.qml`).
- **Void installs have sound.** Nothing started PipeWire on a runit system, so
  the session had no audio at all. PipeWire, WirePlumber and pipewire-pulse now
  run as login services under Turnstile (`../../void/init/user/`), and a
  service that waits for the session bus no longer mistakes the system bus
  service of the same name for it; a wait that gives up now says so in the
  system log (`../../void/init/lib/wait-for`).
- **The terminal readout draws the Ryoku emblem on source installs.** Only the
  `ryoku-desktop` package laid `fastfetch-emblem.png`, so a source deploy
  (Void, Debian) fell back to the wide distro ASCII logo and every long row
  wrapped into it.
- **A source deploy onto a brand-new account no longer stops at the fish
  config.** The deploy copied `config.fish` before creating `~/.config/fish`,
  so it only worked for accounts that already had the directory.
- Nomarchy bar documentation links resolve to the shipped Ryoku guide and default configuration.
- **Spotlight opens under every bar style.** The launcher only flipped a
  search flag that Shima's frame listens for, so with any other bar style
  Super+Space did nothing. Without the frame it now mounts the same palette
  on its own layer, on the focused screen, on Hyprland and niri alike
  (`quickshell/shell/modules/launcher/variants/spotlight/`,
  `quickshell/inir/modules/iris/palette/IrisPalette.qml`).
- **The Stage Editor has a Dock button.** The dock's design, placement,
  behaviour and pinned apps were built into the editor's drawer with nothing
  in the toolbar to open them. Dock sits after Style now, and its reset is one
  undoable step (`quickshell/stage/modules/ii/editMode/`).
- **Live wallpaper previews no longer shred the picker on NVIDIA.** Selecting
  a MotionBGs, MoeWalls or YouTube result plays its clip in the card, and
  turning each decoded frame into an image went through Qt's GPU converter,
  which brought a second OpenGL context of its own into the picker's render
  thread. On the NVIDIA driver that left the wrong context current under the
  scene graph, and the whole picker tore into giant triangles and scrambled
  text while you browsed. Frames are now converted on the CPU on a worker of
  their own, the preview texture is allocated once instead of per clip, and
  previews decode in software like the shell's own clips
  (`ryogami/picker/src/render/previewvideo.cpp`,
  `ryogami/picker/src/render/previewyuv.cpp`,
  `ryogami/picker/src/render/cardrendernode.cpp`, `ryogami/daemon/process.go`).
- **Switching workspaces no longer replays the wallpaper transition.** Since
  per-workspace wallpapers, every switch (a three-finger swipe included)
  repainted the output with a reveal even when both workspaces show the same
  wallpaper. Ryogami now remembers what each output shows and only animates
  when the workspace's wallpaper is actually different
  (`ryogami/daemon/workspaces.go`, `ryogami/daemon/apply.go`).
- **Nomarchy's battery panel shows three power profiles, not eleven.** The
  profile list also picked up power-profiles-daemon's detail lines
  (`CpuDriver:`, `PlatformDriver:`, `Degraded:`) as profiles, so the row filled
  with overlapping buttons. Only the profile names are listed now
  (`nomarchy/bin/omarchy-powerprofiles-list`).
- **The wallpaper picker stops scrambling its text and drawing shards.** On
  NVIDIA, the picker reloaded compiled GPU programs from the shader cache that
  every Quickshell window shares, and those drew wrong: provider names and
  icons in the Download menu turned into stray letters, and the browser could
  break into shards while you hovered or switched providers. Ryogami now starts
  the picker without Qt's disk shader cache, so it compiles its own once per
  start (`ryogami/daemon/process.go`).
- **The wallpaper picker draws all of itself again on Qt 6.12.** Its card
  renderer only issues commands through Qt's own graphics layer but never said
  so, so Qt fenced it off as raw OpenGL on every frame. On Qt 6.12 with OpenGL
  that fencing wiped the rest of the picker: the header, tabs, panels and text
  disappeared, and download results were drawn over the main card when you
  switched providers. The renderer now declares it renders through Qt's
  graphics layer only (`ryogami/picker/src/render/cardrendernode.cpp`).
- **Multi-monitor desktops stay smooth.** Moving the pointer from one monitor
  to another made the shell fetch and re-parse every output, workspace and
  window on each crossing; it now gets a 44-byte focus note, and Hyprland no
  longer refreshes its whole state for it. All bars share one network-speed
  reader instead of starting a process per monitor every two seconds, the dial
  clock only ticks each second when it draws a second hand, and the
  visualiser leaves every monitor 30 seconds after the sound stops, which is
  what Performance > "Unload the visualiser" always promised; it comes back the
  moment audio plays. The idle wave still moves during that grace
  (`ipc/wmclient.go`, `../ui/Singletons/Wm.qml`, `quickshell/shell/services/`,
  `quickshell/shell/shell.qml`, `../wm/hyprland/watch.go`).
- **Nomarchy draws again on Qt 6.12.** Qt 6.12 added its own `Color` type to
  QtQuick, and it hides the bar style's theme colours, so the bar, menus and
  panels came up blank. Nomarchy's files now import QtQuick 6.11, which keeps
  the new name out of reach (`quickshell/shell/Commons/`, `quickshell/shell/Ui/`,
  `quickshell/shell/modules/bar/barstyles/nomarchy/`).
- **Omarchy plugins draw their colours on Qt 6.12 too.** A third-party
  plugin's QML imports plain QtQuick, which now hides the shell's `Color`, so
  its panels came up without theme colours. Nomarchy loads each plugin from a
  cached copy whose QML carries the same QtQuick 6.11 pin as its own files;
  everything else in the copy links back to the plugin folder, which is never
  changed, and editing or removing a plugin refreshes or clears its copy
  (`quickshell/shell/modules/bar/barstyles/nomarchy/services/PluginRegistry.qml`).
- **New cut-out models install on machines upgraded from the old depth
  tool.** Ryostage adopts the earlier `depth` environment by moving it, which
  left its `pip` pointing at the old folder, so every model download failed
  with "bad interpreter" while models already on disk kept working. It now
  runs pip through the environment's own Python (`scripts/ryostage`).
- **The wallpaper picker's download browser no longer tears into shards.**
  Switching between Wallhaven, MoeWalls, MotionBGs and YouTube while results
  loaded could draw the new card count from the previous frame's buffer; on
  GPUs that do not clear fresh memory (most NVIDIA cards) that came out as
  giant textured triangles and a shredded header. The card renderer now draws
  only what it uploaded that frame, clears every offscreen target before it is
  sampled, drops the old provider's transitions on a reset, keys thumbnails by
  provider, and clamps layout values. `RYOGAMI_POISON_GPU=1` fills new GPU
  memory with garbage so this class of bug shows on any GPU
  (`ryogami/picker/src/render/cardrendernode.cpp`, `src/scene/cardfield.cpp`).
- **The Stage Editor's toolbar and catalogue answer clicks on Hyprland.** While
  the editor was open the desktop held the keyboard exclusively, and Hyprland
  hands a surface holding that grab every click too, so only the desktop's own
  widgets moved: the catalogue rows, the tabs and Done did nothing. The seam
  now says whether a compositor keeps the pointer apart from a keyboard grab
  (`keyboardGrabSharesPointer`, claimed by niri), and where it does not, the
  desktop asks for the keyboard on demand, taking it as the pointer crosses the
  desktop (`quickshell/shell/modules/desktop/Desktop.qml`, `../wm/caps.go`).
- **A shell reload no longer brings back an old live wallpaper.** The Stage
  Editor kept its own copy of the wallpaper and, at every shell start, replayed
  it through ryogami whenever that copy was a video. The copy only changes when
  a wallpaper is picked inside the editor, so after a switch through Super+W,
  random or a rice, `ryoku reload` put the replaced clip back. Ryogami already
  restores what it last applied, so the editor no longer replays anything on
  start or when its video backend option changes
  (`quickshell/stage/services/Wallpapers.qml`).
- **Region recordings no longer come out tiled.** The screenshot tool's Record
  action (including Capture this monitor) and the capture card's Window and
  Region targets scaled the box to physical pixels before handing it to GPU
  Screen Recorder, which reads `-region` in layout coordinates and scales it
  again. On a scaled display the recorder grabbed an area the scale too big, so
  the clip repeated the screen in tiles (a 1.33-scaled 2560x1600 panel recorded
  at 3414x2134). The box now travels in layout coordinates, and the delayed
  screenshot crop, which grim reads the same way, lands where it was drawn
  (`quickshell/ryoshot/shell.qml`, `quickshell/shell/services/Capture.qml`).

- **The lid can no longer deny its own suspend.** The sleep transaction
  closed its hard block and asked login1 to suspend on the same connection
  immediately; login1 watches the block fd on its own schedule, so a Suspend
  that overtook the close was denied by the daemon's own inhibitor and the lid
  retried every two seconds, sometimes for minutes. The transaction now waits
  until login1's inhibitor list stops naming this process before it calls
  Suspend, and restores the guard if that confirmation never lands
  (`ipc/sleepwake.go`).

- **Stage Depth says why it cannot cut.** Turning Depth on with the tier's
  model missing (or any other blocked pipeline) recorded the effect, ran
  nothing, and went silent: the tile read On forever with no subject. The
  engine's availability probe now asks about the model the configured quality
  tier actually uses (a fine-tier box no longer reads as missing because the
  draft weights are absent), a blocked or failed cut publishes the engine's
  one-line reason on the `stage` frame, and the Stage Editor's Depth page and
  desktop menu show it instead of a dead toggle. A wall left on whose cut-outs
  vanished is re-cut by the next wake, and Clear now takes the wall back to
  Plain so it stops asking for a cut it deleted (`ipc/stage.go`,
  `scripts/ryostage`,
  `quickshell/shell/modules/stage/Singletons/StageBackend.qml`,
  `quickshell/shell/modules/stage/StageDepthPage.qml`,
  `quickshell/shell/modules/desktop/DesktopContextMenu.qml`).

- **A reload always plays its cover.** Several teardowns restarted the shell
  without ever raising the cover, and some raised one the new shell could not
  release: the daemon's three-second deadline killed a cover one poll from
  ready; a still-running old shell re-read the freshly written token and
  finished the cover before the teardown, so the animation opened over the
  live desktop instead of the grey gap; and `finish` raced the cover's own
  IPC load and stranded it on the watchdog. The deadline now outlasts the
  launcher's map poll, the shell reads the reload token exactly once at load,
  and `finish` retries briefly. The packaged `ryoku update`, the daemon
  reload, the deploy, and a doctor repair all raise the cover before they
  stop the shell now (`ipc/daemon.go`, `scripts/ryoku-reload-cover`,
  `quickshell/shell/shell.qml`, `quickshell/reload-cover/`).
- **Shima loads on every box, not only on ones with KDE apps.** Its app icons
  were drawn with KDE's Kirigami, which no Ryoku package depends on, so a box
  without some unrelated KDE app installed could not load the style at all:
  picking Shima left no island, dock or frame. The icons now use Quickshell's
  own icon provider, and the delivery gate fails any shipped QML import that
  no Ryoku package provides.
  (`quickshell/inir/modules/common/widgets/SmartAppIcon.qml`,
  `../../bin/ryoku-dev-verify-delivery`)
- **The bar's update button no longer opens a terminal.** Clicking it starts
  the update in the background and opens Ryoku Settings on its Updates page,
  where the run shows, asks for the password, and can be stopped
  (`quickshell/shell/modules/bar/barstyles/qsbar/modules/UpdateWidget.qml`).
- **A recovery on niri lands on a working Ryoku desktop.** `ryoku recovery`
  clears the generated `settings.kdl` and `rebinds.kdl` with the Hub store,
  and the deploy only regenerated them for the compositor that was not
  running, so the next niri login hit a missing include and fell back to
  niri's own default config. The deploy now writes the running compositor's
  generated config from the store too. It also rebuilds `Ryoku.Blobs` on
  every deploy instead of only on a Qt update, so a module built from an older
  checkout can no longer sit under newer QML that names its types and take
  the whole shell down. (`deploy.sh`)
- **A dev deploy no longer edits the shipped user units.** It points the
  shell, idle, clamshell, AI-usage and ryogami units at `~/.local/bin` with a
  `ryoku-dev-bin.conf` drop-in. An edited copy read as a hand edit to
  `ryoku materialize`, which forked it into `user_edits`, and that fork kept
  the shell running from a home build that was gone once the box was back on
  packages. (`deploy.sh`, `systemd/user/`)
- **Hold to Lock and Hold to Sleep in Controls do what they say.** The two
  holds were sent to the daemon as session calls it never registered, so
  completing either did nothing. Lock now runs `ryoku-shell lock`, the very
  command Super+L runs on every compositor, and Sleep runs `ryoku-shell
  suspend`, the fail-closed lock-then-suspend the lid uses.
  (`quickshell/shell/services/SessionActions.qml`)
- **Closing the lid sleeps the laptop even while Keep awake is on.** Keep
  awake held a logind `sleep` block as well as its idle block, and because
  the request persists across logins a laptop that had it switched on once
  answered every lid close and Sleep with "Operation denied due to active
  block inhibitor", retrying every two seconds with the lid shut. Keep awake
  now inhibits idle only, logind's own lid rule: the machine never sleeps on
  its own while it is on, and a deliberate sleep still goes through. A box
  carrying the old block swaps it on the next shell start.
  (`scripts/ryoku-cmd-caffeine`)
- **The record island shows up the moment a capture starts, with the right
  clock.** A capture started from ryoshot (or the CLI) reached the island only
  through a five-second idle poll, and the clock then counted from when the
  shell noticed. The backend's status file now carries the launch time, and
  the shell and Shima watch that file instead of waiting on the poll: the
  island appears within a frame of the launch, counts from the real start, and
  leaves the moment the backend removes the file. GSR's IPC stays as the
  backstop for a stale file. (`scripts/ryoku-cmd-record`,
  `quickshell/shell/services/Recorder.qml`,
  `quickshell/inir/services/RecorderStatus.qml`)
- **Shima's Music on the edges moves the frame as soon as it is switched on.**
  The switch used to default to driving the Organic Edge wave, a desktop widget
  Ryoku never hosts, so flipping it did nothing until a second choice buried
  under it picked the frame. The port can only move the frame, so that is what
  the switch does: the dead choice is gone, the response and finish rows follow
  the switch, the preview shows the swell, and the palette's Frame Music action
  turns the frame on with it. `ryoku doctor` strips the retired stored choice.
  (`quickshell/inir/modules/iris/frame/IrisFrame.qml`,
  `quickshell/inir/modules/iris/settings/IrisOptions.qml`,
  `quickshell/inir/services/GlobalActions.qml`)
- **The shell reloads again after the Bluetooth pairing agent shipped.** The
  agent's command lives in a QML template string, and a shell comment inside it
  wrapped the command name in backticks: the first one closed the template, so
  BtLink.qml stopped parsing and every `ryoku reload` died with
  "shell did not stay up: Expected token `;'". The comment no longer carries
  backticks, and a file that cannot parse now fails CI: the QML lint job runs
  on unstable-dev pushes and treats qmllint syntax findings as fatal (import
  warnings stay advisory), and the local ryoku-dev-lint-qml gate learned the
  same rule.

- **No more color flicker while browsing live wallpapers and Workshop.** The
  picker's card atlas uploaded only the image's own pixels and left the rest of
  each tile slot to whatever the driver had there; machines that read that
  memory back as garbage flashed arbitrary colors through the field while
  scrolling. Tiles now fill their whole slot, a texture, render target, or
  pipeline that fails to allocate is dropped and retried instead of drawn
  through, and a card still animating out of a filter change re-resolves its
  atlas slot instead of sampling a layer another wallpaper has taken. On the
  daemon side, two wallpaper switches racing each other could stack two live
  players on one screen, a transcode that finished after the user moved past
  its clip could paint that clip's surface over the new wallpaper, and a
  Workshop scene could start while a live clip still owned the desktop; the
  switch generation is now serialized under one lock, a moved-past switch is
  abandoned before it lands, and applying a scene or any still wallpaper stops
  the players first. The desktop also no longer yields to a video surface
  before that surface has committed a frame.
  (`ryogami/picker/src/`, `ryogami/daemon/`).
- **Ryogami's picker stops losing cards and stuttering.** A picker opened while
  the daemon was still scanning kept only the wallpapers it had seen so far until
  a relaunch; it now takes the full list when the scan ends. A texture array
  that failed to grow no longer leaves cards blank, and a filter change that
  never settles snaps its cards to rest. Hearting a wallpaper updates straight
  away. Crossing the top bar no longer recolours the desktop through hover
  previews. Live-wallpaper previews wait for the cards to settle instead of
  decoding mid-navigation. Settings and the download browser open without the
  hitch, the browser grid fits its pane, and tag and describe search work
  (`ryogami/picker/src/`, `ryogami/daemon/rpc.go`).
- **Docking no longer freezes the night light.** A connector change (dock,
  undock, lid, resume) can take the warm gamma away from the running backend
  without telling it, so the bar kept reading on over a cold screen. While the
  light is on, the daemon now watches the output set and re-claims the gamma
  once it settles, keeping the chosen temperature; a light left off is never
  turned on by a hotplug (`ipc/nightlight.go`, `ipc/wmclient.go`).
- **The Sun theme mode is back.** The new picker's Variant dropdown and the
  settings schema dropped the sunrise/sunset-following mode the old picker
  offered, so it could no longer be selected (#299). The dropdown lists it
  again and the daemon accepts it (`folio/tabs/ThemeTab.qml`,
  `ryogami/daemon/settings_schema_table.go`).
- **Wallpaper slices dissolve at the screen edge.** In the picker's slices
  mode the edge fade was calibrated to the strip, not the screen, so on
  wide displays the outermost cards were cut off at the panel edge at
  partial opacity instead of fading out (#301). Each card's fade now
  completes before its outer edge reaches the viewport
  (`ryogami/picker/src/layouts/geometry.cpp`).
- **iRiS and store bar styles no longer fall back to Sumi.** Syntax damage and
  lost registrations in the iRiS tree (settings options, theme presets, the
  Island and Dock resize handles under Qt 6.11, the region-capture router, the
  tray's status shim) made its scene fail to load, and a style that errored
  while the shell was mid-update got marked failed for the whole session. A
  builtin style that keeps failing now degrades to the Sumi rail instead of an
  empty frame, and hiding a monitor's bar no longer blanks iRiS
  (`modules/bar/Frame.qml`, `services/BarProducts.qml`).
- **iRiS settings stick.** Every change after the first was queued on a closed
  daemon connection and lost on reload; the writer now reopens it
  (`../inir/modules/common/Config.qml`). `iris settings <section>` opens that
  page again (and `iris settings about` the About page), the desktop menu's
  screenshot, record, colour picker, terminal, settings and restart actions
  use Ryoku's own tools, and the tray lists its icons. Night Light's switch,
  warmth and schedule now drive Ryoku's night light (sunset to sunrise) instead
  of a frame-only key. Rows nothing in Ryoku reads are gone: compositor blur,
  Niri animations, the shell-family switch, app colours, blur and parallax
  behind windows, banner timeouts, quiet hours and sound, and the capture and
  recording page, whose real settings live in ryoshot and Hub > Recording.
- **iRiS says who made what.** About credits the design to iNiR with the
  upstream version it follows (`../inir/VERSION`), credits this build to Ryoku
  with its own version and issue tracker, and names the running window
  manager from the seam; iRiS runs on every compositor Ryoku supports.
- **Chrome keeps its size when the display scale grows.** The launcher, the
  needle panel and popouts, the overview and the clipboard sized themselves
  by the monitor's logical height, so raising the display scale shrank them
  while every app grew, and the launcher read as tiny next to the desktop
  (#293). The shared factor now uses the physical height, with the
  compositor's own scale read from the daemon's output state; the iRiS pill
  bar's thickness follows the same rule (`services/lib/screens.js`,
  `modules/launcher/`, `modules/bar/Frame.qml`,
  `modules/overview/OverviewSurface.qml`,
  `modules/clipboard/ClipboardSurface.qml`,
  `../inir/services/ShellLayoutController.qml`).
- **A moved wallpaper folder keeps working.** Ryogami kept the path it first saw
  for each wallpaper, so moving the folder or the home directory left the
  catalogue pointing at the old place and applies failed until the files
  themselves changed; a rescan now follows each file to where it is
  (`ryogami/daemon/scan.go`).
- **The QS Bar Quotes stream rotates through its bundled quotes again.** The
  mode only read `~/.config/quickshell/bar/quotes.txt`, which nothing ships,
  so every install showed the one inline fallback quote forever. It now falls
  back to the `quotes.txt` bundled beside the bar and cycles through it on the
  existing 16s timer. A custom list at `~/.config/quickshell/bar/quotes.txt`
  still wins; keep it in `~/.config/ryoku/user_edits/quickshell/bar/quotes.txt`
  so `ryoku update` lays it back instead of pruning it with the quickshell tree.
- **`deploy.sh` lays the default-app map in the site layer.** The package
  moved its mimeapps map to `/usr/local/share/applications/mimeapps.list` so
  it stops colliding with a distro package that owns the `/usr/share` one
  (#295); the dev path follows, and retires an unowned copy of the old file
  (`deploy.sh`).
- **A failed `deploy.sh` cutover no longer strands the sleep guard.** The
  deploy path takes the same durable inhibitor the package hooks do, and a
  later failure (session-bind, a config reload) exited through errexit with
  the block live, denying every suspend until a reboot (#282). An EXIT trap
  now stops the guard on every failure path; the success-path stop is
  idempotent (`deploy.sh`).
- **The bar's update button opens its log where it stays visible.** The
  launch names the `dev.ryoku.update` window class so the desktop floats and
  centres the terminal, instead of tiling it under a full-page window like
  Ryoku Settings (#288) (`modules/bar/barstyles/qsbar/modules/UpdateWidget.qml`).
- **The iRiS dock hides over windows and shows on an empty workspace on niri.**
  niri names a workspace apart from its id, and the frame matched windows to
  workspaces by name, so it read an occupied workspace as empty and the other
  way round; workspaces now carry the compositor's id (`ryoku/ui/Singletons/Wm.qml`,
  `inir/services/CompositorService.qml`).
- **The desktop menu and widget dragging work under the iRiS bar style.** An
  always-on iRiS surface sat over Ryoku's desktop on the iris bar style and
  swallowed every click, so right-clicking bare wallpaper opened the old iNiR
  menu, widgets could not be dragged, and its Widgets tile opened the retired
  canvas editor with nothing behind it. That surface is gone, so the bare desktop
  is Ryoku's again on every bar style: right-click opens Ryoku's context menu and
  widgets take a left-drag. On the iris style the menu also carries Studio and
  Edit iRiS, and the iRiS widget gallery's Arrange button now opens Ryoku's editor
  (`inir/modules/iris/critical/ShellIrisCriticalPanels.qml`,
  `modules/desktop/DesktopContextMenu.qml`,
  `inir/modules/iris/widgets/IrisWidgetGallery.qml`).
- **iRiS no longer rewrites the terminal cava theme.** Its cover-art hook ran
  iNiR's colour pipeline, which is not shipped here and fought Ryoku's
  matugen theming; the in-shell visualizers still take their colours from
  the cover art directly.
- **Clicking an app in the iRiS dock takes you to it.** The frame's toplevel
  list was the compositor's plain window records, which carry no `activate`,
  so every click died on a TypeError; it now hands the dock real toplevels
  whose activate and close go through the window-manager seam, on Hyprland and
  niri alike.
- **The Island's weather shows the temperature.** The frame's defaults never
  carried the `bar` block the weather service reads, so it stayed disabled and
  the Island showed a bare icon. Every option path the frame reads now has the
  reference's fresh-install default.
- **The iRiS frame's spotlight searches again.** The port pruned the reference's
  global-actions daemon but left the search pipeline calling it, so every typed
  query died on a TypeError and the palette showed nothing. A trimmed action
  registry now ships in its place, wired to the services the frame actually has
  (network, bluetooth, night light, theme, audio, brightness, recorder, studio,
  overview), and the emoji catalogue behind the `:` search mode was restored
  from the reference too.
- **Pinning a dock app from its menu sticks.** The pin wrote through
  `setNestedValue(["dock", "pinnedApps"], ...)`, and the array path stringified
  into one dead key, so the pin never reached the config; the dock's taskbar
  model also listened for per-key change signals a plain JSON mirror never
  emits. Array paths now join correctly and the model rebuilds on the mirror's
  own change signal.
- **The iRiS frame renders with its real fonts.** The frame hardcodes Rubik for
  every numeral and Readex Pro for its titles, and neither shipped, so boxes
  fell back to Noto Sans with different metrics and tight card rows clipped
  their unit glyphs (the Vitals card's `%` ran off the edge). Both faces now
  ship from [ryoku] (see the release changelog) and pacstrap on install.
- **The iRiS frame starts with the reference's own defaults.** The port pruned
  the reference shell without carrying its config defaults, so game mode
  silently disabled animations, effects and the visualizer, sound events
  defaulted on, and the keyboard-indicator, resource-monitor and capture keys
  ran on inline fallbacks that had drifted from upstream values. The surviving
  blocks are backfilled with the reference defaults, so a fresh box behaves
  like the shell it was ported from and every Studio row resets to the right
  value.
- **The Control Center's Capture tile captures.** It drove the reference's own
  region selector, which the port pruned, so the tile did nothing; it now
  opens Ryoku's capture tool. The palette's clipboard action likewise opens
  the shell's clipboard overlay instead of a flag no surface reads, and the
  frame's action registry registers its IPC target at boot the way the
  reference does, so keybinds and scripts can run actions before the palette
  first opens.
- **The edge field's top and bottom edges light up again.** The EDGES chips in
  the visualizer's editing bar passed their lit state to `armed`, which `Btn`
  treats as enabled, so an unlit edge could never be tapped: with the default
  left+right rails on, T and B sat inert and the look appeared locked to the
  vertical edges. Lit edges now wear the filled plate and every chip stays
  clickable. The same pass made the look honest where it deviated from the
  others: a single pinned colour now tints the field (it used to demand a
  complete triad and silently ignore one), the placement guide and the
  drag/scroll box gestures stand down for it (it owns the whole screen and
  never reads a box, so they only rang the display with a dead rectangle), and
  the bar's hint names only the keys that actually edit it.
- **The launcher no longer takes the shell down on niri.** The blurred frost
  behind the hero and palette cards is a still of the desktop, so it needs a
  capture surface that lives as long as the launcher does. niri recreates its
  outputs under a surface like that, and the Qt client segfaulted resolving a
  screen that had already gone, killing quickshell the moment the launcher
  opened. The frost is now gated on a new `persistentScreenCapture` capability
  that only Hyprland claims, so on niri the card opens over a solid drawer
  through the path a failed capture already used, and the launcher is safe on
  both compositors.
- **The picker's Matugen App Templates toggles respond again.** The row wrote
  through `ryoku-hub hypr matugen set`, a command path that no longer exists:
  the hub printed its usage and exited 0, and because the write was
  `execDetached` the failure was invisible, so every toggle in the section
  looked dead while the state file never changed. The row now uses the same
  merge writer as the rest of the picker and the Hub
  (`ryoku-hub desktop matugen set`), so the FileView reload flips the switch
  the click moved (issue #276).

### Removed
- **The unread nested frame switch is gone.** The shell keeps the live
  top-level `frameEnabled` control as its one frame switch and no longer ships
  a second setting that no surface reads (`ipc/settings.go`,
  `../assets/rices/default/rice.json`).
- **The old split panel routes are gone.** Controls, Capture, and Ask replace
  the separate frame menu and utility surfaces, with one shortcut and one clear
  home for each task.
- **The old wall-ui picker.** Replaced by the new picker; its day/night
  rotation lives on as two schedule rules, migrated automatically
  (`ryogami/wall-ui/`).
- **The QS Bar settings rail ends at its routes.** The footer block under the
  Community route (the Search hint, the QS BAR / QUICK SETTINGS switch, the
  OPEN THE HUB link and the RYOKU barcode) is gone. Ctrl+K still opens search,
  and the brand logo keeps opening QS Bar Settings
  (`quickshell/shell/modules/bar/barstyles/qsbar/controlcenter/CcRail.qml`).

### Added
- **The iRiS frame's Spotlight is now a launcher style.** Settings -> App
  Launcher -> Spotlight makes `Super + Space` open the frame's morphing-glass
  search (apps, actions, commands, math and web in one row), and the dock's
  nine-dot opens whichever launcher style is active, so the frame and the
  shell's launcher agree on one palette. Under another bar style the variant
  hosts the frame's palette surface itself (`launcher/variants/spotlight/`).
- **The visualizer grew an `aura` look: a living current of light along the
  screen's edges.** Twelve eased spectrum sectors flow over whichever edges you
  light - left and right rails, a bottom horizon, or all four as one joined
  frame - as a single organic field rather than a row of bars, in four
  materials (silk, aurora, contour, liquid), four movements and seven effects,
  painted wallpaper-lit or by a pinned triad. It is a twelfth look: the gallery,
  the desktop editing bar (EDGES, MATERIAL, REACH) and the Hub's Visualizer tab
  (a new EDGE FIELD section, every knob gated to the look) all carry it, and
  box-only knobs stay hidden while it is chosen (`modules/visualizer/`,
  `ryoku/ui/AuraField.qml`, `shaders/aura.frag`, `lib/aura.js`). Ported from
  the iNiR shell's spectrum wings and rebuilt on Ryoku's own renderer rules.
- **The warm screen and the palette can follow the real sun.** The night
  light grew a "Follow the sun" switch and an edge margin: it warms the screen
  from sunset+margin until sunrise-margin using the sunrise/sunset the weather
  poll already computes for your location, and a manual toggle is honoured
  until the next edge instead of being fought every tick (`ipc/nightlight.go`,
  `ipc/nightlight_schedule.go`, `ipc/sun.go`). The theme Mode grew a "Sun"
  choice beside Dark/Light/Smart: light between sunrise and sunset, dark
  outside, independent of what the wallpaper depicts -- a daytime video that
  samples dark no longer forces a dark desktop at noon (issues #262, #263).

- **Palette Bridge rides the wallpaper palette to your apps.** A small local
  event server publishes the current matugen palette over HTTP so Spicetify,
  Vesktop and Zen recolour with the wallpaper. The wallpaper settings' Matugen
  tab grew a Palette Bridge page to build it, run it as a user service, and
  install or remove each integration; the ryoku-palette-bridge package ships
  the source tree and the unit
  (`ryoku/palette-bridge/`, `ryoku/hub/backend/palettebridge.go`,
  `settings/PaletteBridgeSettings.qml`).

- **The Super+K cheatsheet reads the shared legend.** Short labels with the
  hint on hover or while searching, a "not here" tag on a shortcut the running
  compositor cannot do (the reason on hover), caps wide enough for "Num 1" and
  "Page Up", and rail counts that only count usable shortcuts
  (`quickshell/keys/BindRow.qml`, `Cheatsheet.qml`, `KeyCap.qml`).
- **Night light on every compositor, from the Hub.** The warm screen was a
  Hyprland leaf: the script shipped only with that variant and drove a CTM
  client niri cannot serve. The backend is the window-manager provider's now
  (`nightlight.on` / `nightlight.off` actions, a `nightLight` capability, the
  backend's process name in caps): hyprsunset on Hyprland, gammastep over gamma
  control on niri. The script rides the shell to every box, the daemon tracks
  whichever backend the provider names, and the quick tile and launcher action
  hide where there is none (`scripts/ryoku-cmd-nightlight`, `ipc/nightlight.go`).
- **The leaf scripts ship with the shell.** `ryoku-app`, the `ryoku-cmd-*`
  tools, the recorder helpers, folder tinting and the sysinfo readouts are
  called by bare name on every compositor but shipped only inside the Hyprland
  variant, so a packaged niri box had none of them while a dev checkout laid
  every provider's scripts. They live in `scripts/` now and ship from
  `ryoku-shell` by one glob; `deploy.sh` lays only the live provider's own
  leaf scripts, so a checkout finally looks like a package.
- **Summon, game mode, studio recording and the touchpad keys go through the
  seam.** `window.summon`, `decoration.gameMode`, `input.touchpad`,
  `output.cycle` and `output.enable` are provider actions; the cursor tracker
  studio recording uses stays Hyprland payload, reached by capability
  (`scripts/ryoku-summon`, `scripts/ryoku-cmd-game-mode`,
  `scripts/ryoku-cmd-studiorecord`).
- **The wallpaper crossfade transition, and one pool of every transition.**
  skwd-wall v2 ships a plain crossfade its earlier catalogue lacked: a clean
  dissolve between the two frames on a smoothed progress. It rides the shell as a
  real shader (`modules/wallpaper/skwd/crossfade.frag`, the daemon catalogue in
  `ryogami/daemon/transitions.go`), so "random" rotates it and the picker pins it
  like any other. The transition picker no longer reads as a flat list: it groups
  the 39 skwd shaders under the Fade, Wipe, Warp and Break up families v2 carries,
  each placed by what its math does, and folds Ryogami's original 22 reveal presets
  into the same list under a Reveal family. Both engines are now one selectable
  pool and "random" rotates across all 61, where the reveal presets had been
  stranded on a second, shadowed control the picker never read
  (`ryogami/wall-ui/qml/wallpaper/ShaderPicker.qml`, `settings/PaperSettings.qml`,
  `settings/ThemeSettings.qml`, `ryogami/daemon/transitions.go`).

- **Three more wallpaper picker modes from skwd-wall v2: Hand, Sandy, Grid.**
  The picker could fan cards (Slices), tile them (Wall, Hex, Mosaic); v2 carries
  three layouts Ryogami lacked. Hand is a fanned deck of cards you scroll through,
  Sandy a twisting strand carousel, and Grid six packing arrangements (uniform,
  brick, masonry, justified, editorial and a curved cylinder). Each is a standalone
  leaf view sharing the picker's one selection cursor, every geometry knob is a
  live slider, and the whole set persists per-mode like the others
  (`ryogami/wall-ui/qml/wallpaper/HandView.qml`, `SandyView.qml`,
  `GridLayoutsView.qml`, `settings/SelectorSettings.qml`, `components/RowSlider.qml`).

- **Upscaling runs in its own worker process and reports its progress.** The
  waifu2x/ffmpeg enhance ran inside the daemon: a panicking job took the whole
  daemon (and the picker with it) down, a crash mid-run wedged the job lock so
  every later upscale answered "already running", and nothing showed a user
  where their job had gone. The pipeline now lives in a child (`ryogami
  upscale-worker`) the daemon supervises over its stdout: the child carries
  its own process group, so a cancel or the failsafe ceiling kills waifu2x and
  ffmpeg with it; a worker crash is just a failed verdict; and if the daemon
  dies first the worker notices its stdin closing and tears the job down
  instead of orphaning the GPU. The same phase/progress events reach the
  picker's edit panel as before, and a terminal view lands beside them:
  `ryogami upscale start <file> [scale]`, `ryogami upscale status`,
  `ryogami upscale cancel` (`ryogami/daemon/upscale_worker.go`, `daemon/main.go`).

- **Kairos, a third built-in bar style: one dynamic island carrying the clock.**
  A single near-black pill floats at the top centre showing the time, and opens
  on hover into that clock over a rolling date wheel: the centred day is the
  selected one and the days either side turn away in perspective, scrollable by
  drag, wheel and the arrow keys. Each morph is one animated progress value, the
  clock's size steps to whole pixels (measured at a fixed size, so the resting
  width can never fight the growth) and the wheel's visuals are interpolated from
  each day's distance to the centre, so nothing switches at a threshold. The
  island owns its surface (near-black over the wallpaper, with a cached drop
  shadow) and reserves the resting band, so tiled windows clear it; the strip
  around it stays click-through. Pick it with `ryoku-shell barstyle kairos` or
  from Ryoku Settings' Bar Studio
  (`modules/bar/barstyles/kairos`, `services/BarProducts.qml`).

- **Kairos grows a music pill when a track plays.** A cover bubble appears just
  left of the clock -- a track only ever brings up the bubble, never a panel of
  its own. Hovering it peeks the island open far enough for the transport, and a
  click opens the full now-playing panel, which closes again as soon as the
  pointer leaves it -- no click needed. The panel's backdrop is the cover blurred
  into an even ambient wash,
  inset so the pill's near-black reads as a bezel around it, behind a low tint of
  the shell's accent, so it recolours with the wallpaper palette (matugen) and
  with a named scheme; over it sit the title, artist, album, player, a progress
  bar with elapsed and total time, and prev/play/next wired to the player. The
  clock stays the centre island: it rests on the screen's centre line and expands
  there, symmetric, drawing over the music bubble, while the music grows leftward
  from just beside it. Each island keeps its own hover target and hover-intent
  timer, the shadows sit a little deeper under both, and each pill carries a
  hairline rim so its rounded frame reads on a dark wallpaper where the
  pure-black fill would otherwise vanish into the desktop
  (`barstyles/kairos/components/{Island,MusicSurface}.qml`).

- **Kairos also ships an app launcher, and Super+Space grows the island into it.**
  The pill morphs from the RESTING island -- never from its hover size -- into the
  clock, the app search and the app list, and its window is mapped at full size so
  the surface never resizes mid-morph; the morph is armed only once that surface is
  on screen, so the growth is always visible. While it is open the bar island rests
  underneath it, and the input mask is the pill rather than the window, so the
  desktop around the island stays usable. Select it as **Kairos** in Ryoku
  Settings' App Launcher (`modules/launcher/variants/kairos`, `catalog.json`).

- **Kairos has its own island settings, opened from the gear in the clock pill.**
  The top-right gear on the expanded clock island opens a surface that belongs to
  the style alone -- a near-black plate styled like the island, with three routes:
  Island (size, top offset), Clock (12-hour, seconds, date wheel) and Music (the
  now-playing bubble and its hover peek). Every control writes the `kairos` key in
  `shell.json` through the shell daemon and applies live; Ryoku Settings is
  untouched (`barstyles/kairos/settings/`, `services/Config.qml`).

- **Kairos quick settings grow out of the island itself.** A tune icon beside the
  gear extends the expanded clock island into the style's own quick settings; one
  surface, one pill, one `Motion.morph`, so open and close read as the island
  stretching rather than another window appearing. It carries Wi-Fi and Bluetooth
  tiles, a weather card (the music card's place), Display and Sound fader rows and
  the notification list; each tile opens a page in place -- Wi-Fi networks with a
  password prompt, Bluetooth connected/saved/nearby pairing, Sound output/input
  volume and devices, and Display brightness, scale, resolution and Night Light.
  Pages push in from the side rather than cutting. Dismiss by clicking outside,
  moving the pointer away, Escape, or the tune icon; Ryoku Settings is untouched
  (`barstyles/kairos/quicksettings/`, `components/Island.qml`).

- **Kairos carries a system tray in the clock pill.** A caret in the sliver
  under the date wheel opens the tray's icon row inside the same pill; the row
  scrolls when more apps than fit show up, and right-clicking an icon swaps the
  row for that app's own menu, rendered live off the tray daemon. Nothing
  appears until a tray app is actually running, and the island's surface is
  sized once for the tallest the tray can get, so opening it never resizes the
  bar mid-morph. Toggle it from the island's Clock settings
  (`barstyles/kairos/components/TrayFlyout.qml`, `components/Island.qml`,
  `settings/IslandSettings.qml`).

- **Rashin's Agent can run more than Hermes.** Available backends are Hermes,
  Codex through `codex-acp`, Claude Code through either ACP adapter, omp,
  opencode, and Gemini CLI. The Hub and console list detected harnesses and
  their vault pointers and skills; Hermes remains recommended
  (`rashin/backend/chatbackend.go`, `rashin/backend/harnesses.go`).
- **The Agent and its model are separate choices.** Choosing a harness changes
  the backend on the next message. Choosing a model saves one pick for that
  harness and applies it to every Rashin session. Prowl is an optional external
  plug-in and never replaces that pick on its own
  (`rashin/backend/chatbackend.go`, `rashin/backend/modelpick.go`).
- **Ask can answer without Hermes.** Its route drawer offers Agent model and
  available Prowl routes. Prowl provider and route setup lives in the Rashin
  console, separate from the harness model (`services/Needle.qml`,
  `modules/ask/AskSurface.qml`).

- **The qsbar music widget opens a now-playing card, with a 10-band equalizer.**
  Clicking the widget (its title, its spectrum glyph, or anywhere on it in the
  `full` style) opens the record and the track: artwork with the playback spectrum
  ringing it, title/artist/album, the output device and the source player, a
  seekable progress bar, and the transport. The old compact card is what grew into
  it, so it keeps the same anchor, reveal and dismissal, and it now draws the
  spectrum from the shell's one `AudioBars` analyser instead of spawning a private
  cava that ignored the Power Saver policy.

  Under the track is the equalizer: ISO octave bands from 31 Hz to 16 kHz, +/-12 dB
  each, the eight presets (Flat, Bass, Treble, Vocal, Pop, Rock, Jazz, Classic),
  and an ON/OFF bypass. `scripts/ryoku-eq` renders ten `bq_peaking` biquads into a
  `libpipewire-module-filter-chain` graph and runs it as a WirePlumber **smart
  filter**, which is spliced between every playback stream and the real device: no
  second output device to pick, already-playing streams included, and players that
  name the default sink themselves (mpv, so also Ryotunes) caught too. Bands are
  live node params, so a slider changes the sound mid-note; `Flat` or OFF releases
  the filter entirely, so a desktop that never opens the card carries no extra
  node. Releasing it is done the way WirePlumber intends, and not by killing the
  process: a player that loses its sink mid-track does not wait for it to come
  back (mpv, so also Ryotunes, treats it as the end of the file and skips on), so
  the filter is marked disabled, which relinks every stream straight to the
  device, and the process is stopped only once the graph says nothing is feeding
  it. The filter runs in the `ryoku-eq.service` user unit, state lives in
  `~/.config/ryoku/equalizer.json` and is watched, so a curve set from a shell or
  a second monitor's card shows up in the one in front of you. The `Equalizer`
  service is what the card binds to, and `Audio.qml` hides the filter pair from
  the mixer's device and app lists
  (`services/Equalizer.qml`, `panels/MprisPanel.qml`, `docs/bar.md`).

- **`deploy.sh` lays the `ryoku-gpu-trim` initramfs hook.** The shipped HOOKS
  drop-in names it, and mkinitcpio aborts on a hook it cannot find, so a dev
  checkout needs the file before `ryoku-boot-apply` rebuilds the images. It also
  keeps the denylisted nouveau driver, and the ~107 MiB of GSP firmware it
  pulls, out of every kernel image. `--overwrite` in the `ryotunes` step grew
  the matching `/usr/lib/initcpio/install/ryoku-*` glob.

- **Depth and Parallax are one feature now: Stage.** The old Depth (a still
  subject cut in front of the widgets) and the unreleased Parallax (the subject
  and extra layers drifting with the cursor over a recoloured backdrop) are the
  two effects of one **Stage** tab, backed by one engine (`scripts/ryostage`),
  one settings file (`~/.config/ryoku/stage.json`), one per-wallpaper registry
  (`stage-walls.json`) and one artifact folder (`~/Pictures/Stage/<stem>/`). The
  doctor migrates every old settings file, state cache and quick-settings rail in
  place (`ipc/stage.go`, `modules/stage/`, `docs/stage.md`).

### Removed
- **The Spotify Canvas relay is gone.** The music daemon no longer runs a
  loopback HTTP listener for the retired spicetify extension. The per-song
  backdrop still plays a clip you keep in `~/.config/ryoku/canvas/<id>.<ext>`
  (`ipc/music.go`).

- **Ryogami's dead `awww` settings are gone.** `paper.engine` and the thirteen
  `paper.awww.*` transition keys (type, duration, fps, step, angle, wave size,
  position, bezier, invertY, filter, fill colour) were read into `Config.qml`
  properties nothing had bound since the cutover: transitions come from
  `transition.shader` and the built-in engine. Nothing wrote the keys, so no
  config migrates (`ryogami/wall-ui/qml/Config.qml`).

- **A Super tap no longer opens the niri overview.** Tapping Super by itself
  used to toggle niri's overview through the keypress daemon; Super+Tab already
  does that, so the tap binding, the daemon claim behind it and the reader it
  kept alive with the visualiser off are gone (`shell.qml`,
  `services/Keypresses.qml`, `ipc/keypress.go`).

### Fixed
- **Suspend is fail-closed without deadlocking fast user switching.** Each
  login1 `user`/`user-early` Wayland or X11 session holds the final delay
  inhibitor so a global sleep waits for every qylock surface; greeter and lock
  sessions can never become sleep owners. Only login1's active user session
  holds the long-lived hard `sleep` block or accepts `ryoku-shell suspend`.
  When a session becomes inactive, it retains or reacquires temporary hard
  protection until its own qylock is compositor-secure; an inactive startup
  follows the same rule. Lid, idle, and qylock power actions all use that
  transaction. Marker presence alone is not accepted: the UID-scoped qylock
  client must still be live, so another user's locker or a stale file can
  neither suppress this session's lock nor bless it. Unlock first asks the
  daemon to acquire hard protection, confirm the session is active and prove
  login1 is not preparing to sleep; if that daemon is restarting, a stable
  helper substitutes a durable login1 block until the replacement publishes
  equivalent protection. Only then does qylock remove its marker and request
  login1 unlock. A rejected suspend retries any failed block restoration.
  On a lost D-Bus signal stream the daemon withdraws readiness, reconnects
  in-process and overlaps valid old protection with its replacement; a login1
  restart invalidates and reacquires both inhibitor types without consuming the
  shell's service restart budget. Resume starts output and lighting recovery
  immediately while bounded calls restore protection in order, and output-on is
  reasserted across the GPU link's retrain window
  (`ipc/sleepwake.go`, `ipc/daemon.go`).
- **The bar's power profile is one owner's, not two.** The qsbar widget and
  panel polled and wrote power-profiles-daemon with raw `powerprofilesctl`,
  beside the daemon that banks the user's pick; a switch the daemon
  re-asserted looked like a dead button. They now read the daemon's
  powerprofiles stream and set through its socket, the path the sidebar and
  the Hub use (`barstyles/qsbar/`).

- **The picker toolbar stays on screen in every display mode.** The new
  Hand/Sandy/Grid modes shipped with two layout faults a scaled or smaller
  display hits hard: the Slices carousel lost the top margin that keeps it
  below the toolbar strip, so the two overlapped at every size preset, and the
  Hand stage was sized without any cap against the screen, so on a logical
  800px-tall display the card (with the toolbar inside it) pushed the strip
  204px above the top edge. The slice margin is restored, the fan now scales
  its card size down to fit short screens instead of overflowing them (full
  size on tall ones), and the card height is clamped to the panel for every
  mode, since the toolbar lives inside the card's top
  (`ryogami/wall-ui/qml/wallpaper/WallpaperSelector.qml`).
- **The slice picker no longer collapses or stalls on extreme sizes.** The
  slice-width, gap, skew and visible-count controls were free ranges that the
  layout math could not survive: a gap more negative than the slice width made
  the row's pitch go negative so every delegate stacked on one point and the
  images and videos vanished; a skew wider than the slice collapsed the
  parallelogram mask to nothing and the slice disappeared too; and the offscreen
  cache was sized in raw pixels (up to 1800), which at a small slice width pulled
  hundreds of full-height image and shader-effect delegates into memory at once
  and lagged the shell toward a crash. The effective gap is now floored at a
  one-pixel pitch, the skew is capped at the narrower slice edge, and the cache
  is a bounded band of five pitches on each side, materialising about ten
  delegates whatever the configured widths are
  (`ryogami/wall-ui/qml/wallpaper/WallpaperSelector.qml`, `SliceDelegate.qml`).
- **The autohiding dock stays up in Power Saver when you move onto an app.**
  The edge hover strip was 3 px and the revealed dock sits 8 px in, so the
  pointer fell through. The strip is now 8 px (`modules/dock/DockSurface.qml`).
- **Closing the launcher no longer risks crashing the shell on niri.** Where the
  compositor has no focus-grab protocol the launcher tore its screen capture
  down on every close and unmapped its dismiss scrim from inside the press that
  closed it, the lifecycle quickshell segfaults on under niri. The capture
  object now lives as long as the surface and the scrim unmaps one turn later;
  the daemon logs the exit status and stderr tail when the shell dies
  (`modules/launcher/variants/hero/LauncherSurface.qml`, `LocalFrost.qml`,
  `ipc/daemon.go`).
- **Bluetooth devices no longer show as MAC addresses when BlueZ has no name
  for them.** BlueZ leaves a device's alias equal to its own address (dashed,
  such as `73-EC-EF-CD-48-8C`) until it learns a name, and Quickshell exposes
  that alias as `name` while the device-reported name is `deviceName`. Every
  surface read the name from the alias alone, so an unnamed device printed its
  MAC even when `deviceName` held the real name. One shared resolver now skips
  an address-shaped alias, prefers the device's own reported name, and falls
  back to the address only when a device truly has no name: it covers the
  Kairos and QS Bar Bluetooth panels, the Sumi Bluetooth menu, the launcher's
  connection tiles, and the Hub's Connections page
  (`ryoku/ui/lib/bluetooth.js`, `services/BtLink.qml`,
  `barstyles/kairos/quicksettings/pages/{BluetoothPage,HomePage}.qml`,
  `barstyles/qsbar/panels/BluetoothPanel.qml`,
  `framebars/menus/MenuBluetooth.qml`,
  `launcher/variants/main/BtConnections.qml`,
  `ryoku/hub/quickshell/pages/ConnectionsPage.qml`).
- **Turning on the Cobalt download engine no longer adds you to the `docker`
  group.** Docker group membership is passwordless root for every process in
  your session, so a GUI toggle should never grant it. The engine already does
  all its container work as root through a tightly-scoped polkit helper, so the
  membership was pure convenience and is gone: enabling Cobalt now grants your
  session no docker access of its own. If you want plain `docker` on the command
  line you can still add yourself by hand. Fresh installs were never in the
  group; this only affects boxes that had switched Cobalt on.
- **The bar AI usage pill works with OpenCode again, and refreshes faster.** The
  `opencode-usage` collector read a long-gone `opencode.db`; current OpenCode
  keeps per-message JSON under `storage/message/<session>/*.json`. It now walks
  that (and the legacy `session/message` path), falling back to the old sqlite
  only if present, so the OpenCode chip fills from real sessions. The collector
  timer also runs 45s after boot and every 5 min instead of 2 min/10 min, so the
  pill is fresher (`bin/opencode-usage`, `systemd/user/ryoku-ai-usage.timer`).
- **A dev/checkout build now installs the translation catalog, so the Hub's
  language and regional-format pickers list every shipped language instead of
  just Auto and the two English locales.** `deploy.sh` and `dev-run.sh` copied
  the UI module but never the i18n catalog, so on a source build `I18n` found no
  `langs.json` and fell back to an empty language table. Both now run
  `ryoku/i18n/tools/install.sh`, landing `langs.json` and the catalogs at
  `~/.local/share/ryoku/i18n` (a packaged system already ships them to
  `/usr/share/ryoku/i18n`).
- **The now-playing spectrum follows the wallpaper.** With Follow System on, the
  bar retinted on a wallpaper change but the qsbar spectrum kept its old
  gradient: `cavaPalette` was an imperative snapshot taken when the panel
  loaded, and its canvas only repainted when that snapshot changed. It is a
  binding on the live wallpaper slots now, with a named theme's own `cava_theme`
  gradient still winning when one is set
  (`quickshell/shell/modules/bar/barstyles/qsbar/panels/MprisPanel.qml`).
- **A retint no longer wipes your ghostty config.** `matugen/apps.toml` rendered
  the palette straight onto `~/.config/ghostty/config`, ghostty's own config
  file, so every wallpaper change, theme switch and update overwrote whatever
  the user had put there (and overwrote a `user_edits/ghostty/config` fork right
  after materialize laid it down, which is why the documented workaround did not
  work either). matugen now writes only the palette, to
  `~/.config/ghostty/ryoku-colors`, and the shipped `config` pulls it in with
  `config-file = ryoku-colors` plus an optional `user.conf` for overrides: the
  same split kitty has always used (`matugen/apps.toml`,
  `matugen/templates/ghostty.conf`, `apps/ghostty/`, `deploy.sh`).
- **The power profile you pick is remembered again.** Two defects sent every
  session back to performance. Game mode's own `powerprofilesctl set
  performance` looked exactly like a user pick, so it was written to
  `power-profile.json`, and a game-mode session ended by a relogin never wrote
  the old profile back, leaving the store corrupted for good. And restore read
  ppd's active profile once at daemon start: when ppd published its platform
  default a beat later, the desktop landed on that default and banked it. The
  daemon now ignores profile changes while game mode holds the profile,
  re-asserts the saved pick over a late ppd default for the first seconds of a
  session, and banks a pick made through the shell's own call the moment it
  succeeds, so the menu, the bar widget and the battery popout all persist
  (`ipc/powerprofiles.go`, `ipc/autoprofile.go`).
- **The reload cover renders a `~`-based custom asset (#146).** The reload
  cover built its media URL as a bare `"file://" + path`, so a `reloadCover`
  path carrying a leading `~` (a hand-edited or ported `brand.json`) became
  `file://~/...`, which never resolves, and the reload silently showed the
  default wordmark instead of the chosen asset. The renderer now expands a
  leading `~` to `$HOME` before building the URL, the way the shell already
  resolves the brand mark, for both the image and the video path
  (`quickshell/reload-cover/ReloadMedia.qml`).
- **Agent can approve a tool in the bar or bubble.** A permission frame carries
  the harness's options to every Agent surface, so a paused edit or command no
  longer needs the console to continue. Ask has no approvals and remains
  strictly read-only (`services/Needle.qml`, `modules/ask/AskChat.qml`,
  `rashin/backend/chatcli.go`).
- **In-shell video wallpapers can play sound again (#139).** The in-shell
  engine's QtMultimedia player was hardwired to `AudioOutput { muted: true }`,
  so a live wallpaper stayed silent even with audio turned on in the picker.
  The daemon now carries the picker's mute and volume on the `wallpaper` frame
  (new `mute`/`volume` keys, taken from the per-output apply maps or the
  wall-ui `wallpaperMute`/`wallpaperVolume` defaults), persists both in
  `outputs.json`, and republishes the live frame on `wall.set_audio` so a
  running clip changes at once; the backdrop binds them to its player. The
  in-shell transcode cache keeps its audio track now (the `-an` that stripped
  it is gone, and the cache key changed so stale silent re-encodes are
  ignored). The ryogami C player stays intentionally silent
  (`ryogami/daemon/`, `modules/wallpaper/`).
- **A silent bar sits still again, and the GPU drift is paced (#60, third
  round).** The GPU gap animation (`StreamShader.qml`) drove its shader clock
  with a `FrameAnimation`, which makes Quickshell render and commit a frame
  every vsync whether or not the picture changed, on the full-screen bar
  layer, on every profile. The shader itself costs nothing; the frames do:
  each one is a compositor frame, and on a 165 Hz hybrid laptop rendering on
  the discrete GPU (reverse PRIME, ~7 ms a frame) that held Hyprland at
  ~38% of a core and the shell at ~26%, silent, all day. The clock is now a
  Timer at the paces the Canvas stream already used: 30 fps (60 for the fast
  modes 5 and 6) while audio drives it, 20 fps for the silent drift, and the
  silent drift only on Performance (`Perf.ambientMotion`), so Balanced and
  Saver idle still like caelestia and end-4. The battery's charging shimmer
  follows the same rule: it was an infinite sweep at vsync whenever the
  laptop was plugged in below full, now Performance-only and one sweep every
  few seconds; the indigo body, wash and bolt still say "charging". Measured
  on the dev box, silent: shell 26% -> 5% (Balanced) / 11% (Performance),
  the shell's share of Hyprland ~56% -> ~17% / ~39%
  (`modules/bar/barstyles/qsbar/modules/StreamShader.qml`,
  `BatteryWidget.qml`, `ReactorLayer.qml`).
- **Quickshell's runtime logs can no longer eat the RAM.** Quickshell keeps
  a per-instance directory under `$XDG_RUNTIME_DIR` (a tmpfs, so memory) with
  two unbounded logs and never removes it; one warning storm wrote 4.3 GB
  there and a hundred dead instances kept their logs after it, which reads as
  "the shell uses gigabytes" and starves every socket in the runtime dir. The
  daemon now prunes dead instance directories at start and every five
  minutes and truncates a live log past 32 MB (`ipc/qsruntime.go`).
- **The wallpaper picker no longer holds 400 MB while hidden.** Its QML tree
  (thumbnails, browsers, previews) was built at daemon boot and kept for the
  session. It is now built on the first Super+W and torn down a second after
  the picker closes; the process stays warm, so a reopen is instant (36 ms
  measured) and an idle picker sits at about 160 MB instead of 410
  (`ryogami/wall-ui/shell.qml`).
- **The desktop lands on a wallpaper when none was ever recorded (#149).**
  Ryogami painted nothing on startup when no choice was stored, so a fresh
  install -- or a box cut over from awww without ever setting one through
  Ryoku -- sat on the empty grey frame, and went black the moment the doctor
  retired a hand-started awww-daemon. The startup restore now paints the first
  static image in the wallpaper directory when nothing is recorded and persists
  it, so the next login restores that choice; a clip is never picked, so the
  fallback stays off the live player on every GPU (`ryogami/daemon/apply.go`,
  `ryogami/daemon/daemon.go`).

### Changed
- **The Ryogami picker closes once something is applied.** Wallpaper, video,
  Wallpaper Engine scene, theme or rice: the picker leaves as soon as the
  apply lands. "Close on apply" in the picker's settings turns it back into
  a stay-open browser (`ryogami/wall-ui/`).

### Fixed
- **The wallpaper reappears after a reboot even when its file or the monitors
  arrive late.** The daemon restored the saved wallpaper (static or live) in a
  single pass at startup and silently gave up if the file the choice named was
  not yet readable or the compositor's outputs were not yet enumerable -- a
  login-time race that left the desktop on the grey Hyprland default until the
  next manual set. The startup restore now retries briefly while the desktop is
  bare, and a Hyprland event-socket watcher re-spans a live wall onto an output
  that comes up after the first pass (a login race, a hotplug, a panel that
  enumerates late). A box upgraded across the Ryogami split also carries its
  pre-split wallpaper choice into the daemon's store on first start, so the
  wallpaper survives the update instead of coming up grey (`ryogami/daemon/apply.go`,
  `ryogami/daemon/restore_watch.go`, `ryogami/daemon/daemon.go`).
- **The launcher returns to its exact idle size after a query is cleared.** On a
  monitor with a non-default interface scale (`displays.ui_scale`), the hero
  launcher opened at one height but settled a few pixels shorter once you typed
  and erased back to empty, so the idle card visibly jumped. The initial open
  path sized the card without the per-monitor UI scale the surface actually
  renders at; it now folds in the same `uiScaleFor` factor, so a fresh open and a
  cleared query land at the identical height
  (`modules/launcher/variants/hero/Main.qml`).
- **The Bluetooth widget no longer leaks `bluetoothctl` processes.** On a box
  with no adapter the widget polled `bluetoothctl show` on a timer even while
  the widget was disabled; without BlueZ the call never returned, so each tick
  orphaned the previous one and dead processes piled into the hundreds, leaking
  RAM. The widget now reads state straight off `Quickshell.Bluetooth` (BlueZ over
  D-Bus) with no polling and no process at all, so an adapterless machine spawns
  nothing (`modules/bar/barstyles/qsbar/modules/BluetoothWidget.qml`).
- **Bluetooth device names load, and pairing a fresh device works.** The qsbar
  panel parsed `bluetoothctl devices` output, which left names blank, and its
  pair step ran `trust`/`pair`/`connect` with no pairing agent, so a new mouse
  never bonded. The panel now lists devices from `Quickshell.Bluetooth` so names
  come from BlueZ, and pairing shells one `bluetoothctl` that brings its own
  `NoInputNoOutput` agent, then trusts, connects and reports the failure text to
  the panel instead of failing silently. The frame-bar popout pairs through the
  same path (`modules/bar/barstyles/qsbar/panels/BluetoothPanel.qml`,
  `modules/bar/popouts/BluetoothPopout.qml`, `services/BtLink.qml`).
- **A pinned dock icon no longer resets to a generic gear.** The dock resolved
  each icon once through a plain function call, so a pin whose icon was not yet
  findable at first paint -- a fresh boot before the icon-theme cache warms, or
  right after an app (e.g. Zen Browser) updates its `.desktop`/icon -- stuck on the
  generic `application-x-executable` fallback until a shell reload. Icon
  resolution now re-runs reactively: on any desktop-database change and via a
  bounded warm-up poll after load, so a pin recovers its real icon on its own. Both
  the first-class dock and the qsbar rail dock go through the one resolver
  (`services/Dock.qml`, `modules/bar/framebars/widgets/RailDock.qml`).
- **The overview stops trying to decode a live wallpaper as an image.** Each
  workspace cell drew the current wallpaper as a still `Image` backdrop, but a
  live (video) wallpaper -- `.mp4`/`.webm`/`.mkv`/`.mov` -- has no still frame, so
  every cell logged "Unsupported image format" and drew nothing. A video
  wallpaper is now treated as no backdrop (the cell keeps its flat fill), matching
  the `Session.wallIsVideo` check (`modules/overview/Singletons/Config.qml`).
- **The bar no longer spawns `makoctl` forever on a box without mako.** The qsbar
  do-not-disturb probe shelled out to `makoctl mode` on every status refresh;
  Ryoku runs its own notification server and never ships mako, so the process
  failed to start on repeat, spamming the log. The probe is now gated on a
  one-shot `makoctl` PATH check, so it runs only where mako is actually installed
  (`modules/bar/barstyles/qsbar/Theme.qml`).
- **A dismissed notification no longer throws while its card animates out.**
  `Notifs.timeLabel()` dereferenced the notification (`n.id`) without a null
  guard, and the card passes `card.notif`, which is null once the service has
  dropped a toast still easing off screen; it now returns "" for a null
  notification (`services/Notifs.qml`).
- **A dev deploy no longer resets the fastfetch emblem (or the kitty
  palette).** `deploy.sh` re-copied `fastfetch/config.jsonc` and
  `kitty/current-theme.conf` on every run, so each `ryoku update` on a
  checkout box put the readout back on the shipped emblem and dropped an
  imported logo or a decor picked in the Hub. Both are now seeded once and
  never re-laid, the same generatedSeed set `ryoku materialize` honours on a
  packaged box (`deploy.sh`).
- **KDE apps can follow the wallpaper palette through kdeglobals.** Dolphin,
  Ark, Gwenview and Kate resolve their colours through KColorScheme and
  `~/.config/kdeglobals`, which the qt6ct palette never reached, so under the
  KDE platform theme they painted at Qt's defaults: white file names on a white
  view in icon and compact mode, and rows striping light and dark in details.
  The palette now renders KDE's colour groups and the daemon merges them into
  kdeglobals, claiming only the colour groups so the fonts, icon theme and
  widget style a user set there survive. Ryoku keeps `qt6ct` as the platform
  theme, so a user gets these colours by installing `plasma-integration` and
  setting `QT_QPA_PLATFORMTHEME=kde`. The qt5ct and Kvantum outputs nothing
  consumed are gone (`matugen/templates/kdeglobals`, `ipc/matugen.go`).

### Added
- **The update island and the Hub's Updates page name the release line.**
  The Hub shows "Ryoku Onogoro" over the version pair, and both say
  "Onogoro v0.56.x -> Amaterasu v1.0.0" when the channel serves the next line
  (`services/Updates.qml`, `hub/quickshell/Singletons/Updates.qml`,
  `hub/quickshell/pages/UpdatesPage.qml`, `UpdateWidget.qml`).
- **The shell daemon records a good boot for the boot guard.** Once the shell
  surface has stayed up 45 s (past the supervisor's crash window) the daemon
  writes the boot id to `/var/lib/ryoku/boot/ok-<uid>`; `ryoku boot-guard`
  reads it on the next boot to tell an update that came back from one that
  did not. Best effort: a box whose `ryoku` package predates the directory
  simply records nothing (`ipc/bootok.go`).
- **A dev checkout takes its packaged externals from the `[ryoku]` channel its
  branch publishes to.** `deploy.sh` trusts the release key from the checkout,
  adds or repoints the `[ryoku]` stanza (`unstable-dev` -> testing, `main` ->
  stable, a foreign server left alone) and installs `ryotunes` with
  `pacman -Syu --needed`, retiring the locally built copy, so a dev box runs
  the same signed package a user gets instead of a minutes-long local build
  that could differ from it (`deploy.sh`).

- **QS Bar Settings has an Identity tab again.** The launcher mark (wordmark or
  glyph, with the full word and glyph grids drawn as the bar draws them) and
  the workspaces (count, marker style, live preview) were folded into two rows
  of the Widgets list, which only had room for a handful of the options. They
  are the bar's identity, so they sit in one route between Bar and Layout, and
  the old `logo` / `spaces` route ids land there. The Launcher and Workspaces
  rows in Widgets now point at it instead of carrying a cut-down copy
  (`qsbar/controlcenter/routes/IdentityRoute.qml`, `kit/Routes.js`,
  `core/widgets.json`).

### Fixed
- **The audio graph no longer touches Quickshell's Pipewire structures mid-teardown.**
  The shell already fed every audio Repeater from a debounced snapshot so a view
  never rebuilds inside a node-removal dispatch, but the singleton's
  `PwObjectTracker` still bound its object set to the live lists, so a mass audio
  reset (a device flap, "Device or resource busy") that destroys every node rewrote
  the tracked set on every single removal, inside the same dispatch. That is a
  reported Quickshell segfault: a binding write into the Pipewire object tracker
  while a node is being freed. The tracker now follows the settled snapshots (the
  two default devices stay live so the bar volume reads instantly), so it never
  re-tracks across a dying node and costs no immediacy, since no view shows a node
  before it reaches the settled list (`services/Audio.qml`).
- **The Rashin chat's skill list now shows the `ryoku` skill.** The sidebar
  listed slash-able skills by walking `~/.hermes/skills`, which does not follow
  the symlink `wire` lays for the shipped skill, so Hermes had the skill but the
  chat never offered it. The walk reads through symlinked skill dirs and their
  bundles; `ryoku update` also re-runs `ryoku-rashin wire` after every reindex,
  so an existing box picks up Prowl's skills for Hermes (`rashin/backend/chatcli.go`,
  `cli/internal/updater/update.go`).

### Added
- **A bar plugin can open a panel under its glyph.** A plugin that ships
  `entryPoints.panel` (a `content/Panel.qml`) opens it in a shared
  `PluginPanel` window on the same connected surface the built-in panels use:
  one panel at a time, Escape or a click outside closes it, and opening
  Network or Battery closes it the way they close each other. `pluginApi` gains
  `stateDir` (`$XDG_STATE_HOME/ryoku/plugins/<id>`, created on load),
  `saveSetting(key, value)` (through `ryoku-plugins-place`, so `plugins.json`
  keeps its one writer), and on the bar `panelOpen`, `openPanel()`,
  `closePanel()`, `togglePanel()`. A bar row now rebuilds only when its widget
  order really changed, so a settings write no longer restarts every plugin on
  the bar (`qsbar/panels/PluginPanel.qml`, `BarSlot.qml`, `Theme.qml`).

### Fixed
- **QS Bar Settings: the head no longer overlaps, the last row is no longer
  buried, Depth lifts the bar, and every switch is its own size.** The route
  name was baseline-anchored inside a Row and rode up into the QS BAR //
  SETTINGS eyebrow on every page; the bottom fade covered the last 24px of
  every page whether or not it scrolled (Depth, Storage and the RIGHT lane sat
  under it) and now only shows while there is more below, with a tail so the
  last row scrolls clear; the Depth switch only shadowed the popouts, so it now
  deepens the bar shell's own shadow too; a switch, segment or stepper inside a
  widget's expansion was stretched to the column by its Loader. Gap animation
  moved from the last card to the second, the Layout route is three lanes side
  by side (a list per lane, each row with its own switch, a fixed strip beneath
  to move the pick up, down or across), and every summary and description is
  a few words so nothing truncates (`qsbar/controlcenter/`, `Theme.qml`,
  `BarSlot.qml`).

### Added
- **QS Bar Settings > Community warns, and runs the plugin CLI in place.** The
  route opens with the community warning (Ryoku does not review or maintain
  these; they run in your shell with your permissions), every community row
  carries EXPORT, SHARE TO RYOSTORE and REMOVE, and the ADD field takes a git URL
  or a local folder. Each action runs `ryoku plugin ...` here and prints its
  result in a console strip (with OPEN FOLDER / OPEN PULL REQUEST when there is
  one), so a bad URL or a missing preview is never silent. A plugin's `int`
  setting now shows its number beside the stepper
  (`controlcenter/routes/CommunityRoute.qml`, `kit/CcWidgetList.qml`).

- **A Community section in QS Bar Settings' rail.** Every installed bar plugin
  that is not Ryoku's own (a manifest without `"official": true`) lists there
  instead of among the shipped widgets, with the same switch, density, colour
  and settings rows, plus its author, version and a REMOVE action; the route
  also takes a git URL (`ryoku plugin add <url> --bar --yes`) or opens
  Ryostore's plugin shelf. `ryoku-shell bar catalog --json` now carries
  `official`, `author` and `version` (`controlcenter/routes/CommunityRoute.qml`,
  `kit/CcWidgetList.qml`, `ipc/bar.go`).

- **Rashin's vault now routes an agent to the `ryoku` skill and the plugin
  path.** Asked for a new bar widget, Hermes read the shell's QML source (on a
  dev box, the checkout) because nothing in the vault said the skill existed or
  that a widget is a plugin. `desktop.md` now opens with "Acting on this
  desktop" (commands, never shipped-file edits; the skill's three files and
  their resolved path) and its bar section ends with "Adding a widget"
  (`plugins.md`, `ryoku plugin validate`, `ryoku plugin add <dir|url> --bar
  --yes`, where it lands); a fresh vault's `AGENTS.md` says the same in two
  lines (`ryoku/rashin/backend/index.go`, `vault.go`).


### Added
- **Rashin gives every harness the desktop map through a shipped `ryoku`
  skill and source mirror.** `ryoku-rashin wire` links the skill into detected
  harness skill directories, `unwire` removes only those links, and status
  reports each result. Reindex mirrors the live shell and Ryoku configuration
  into a read-only source tree and asks the external `prowl` tool to index it,
  so code lookup works on a packaged box without a checkout
  (`rashin/backend/agents.go`, `index.go`, `vault.go`, `prowl.go`,
  `sourcemirror.go`, `skills/ryoku/`).
- **Prowl ships beside Rashin as its own tool.** It provides the optional model
  gateway, code index, and portable skills. Rashin hosts its lifecycle and
  console controls, but connecting a harness does not make Prowl auto the
  default unless the user enables that separate switch
  (`rashin/backend/harnesses.go`, `rashin/backend/sourcemirror.go`).
- **A wallpaper video engine toggle (`wallpaper.video_engine`).** Video
  wallpapers now play through one of two engines: `ryogami` (the default, the
  lightweight C player that decodes a cached transcode into `wl_shm` on its own
  background layer while the shell yields to it) or `in_shell` (the shell's own
  QtMultimedia player, which decodes the clip inside the wallpaper surface).
  The switch is in the wall-ui picker's Live wallpapers card and in shell.json.
  Behind the `in_shell` engine there are two resource knobs: `video_enabled`
  (off keeps only the still, the cheapest option) and `video_transcode` with
  its `video_transcode_fps`/`video_transcode_width` caps, which re-encodes the
  clip once to a bite-sized cached mp4 instead of decoding the full-res source.
  Animated image formats (gif, animated webp/apng/avif) are transcoded to mp4
  at scan time so the in-shell player advances their frames
  (`modules/wallpaper/`, `ryogami/daemon/`, `ryogami/wall-ui/`,
  `ipc/settings.go`).
- **A bar and dock CLI on the daemon (`ryoku-shell bar ...` and
  `ryoku-shell dock ...`).** The bar layout is now data a script or an agent can
  read and change without touching JSON. `bar list [--json]` reports every
  widget with its section, index and shown flag; `bar catalog [--json]` merges
  the built-in widget catalogue with installed bar-capable plugins and their
  settings schema; `bar move <id> --section <s> [--index N|--before <id>|--after
  <id>]`, `bar show|hide <id>`, `bar set <id> <key> <value>`, `bar position
  top|bottom`, `bar form full|fit|dock|notch|islands`, `bar defaults` and `bar
  settings [route]` mutate placement, visibility and presentation. `dock
  show|hide`, `dock edge`, `dock autohide on|off`, `dock pin|unpin <app>` and
  `dock list [--json]` drive the dock. Every mutation is validated against the
  catalogue (unknown id, unknown key, option out of list are errors, never a
  silent write) and written through the settings store, the sole writer of
  shell.json; a plugin's visibility and settings go through `ryoku-plugins-place`
  (`ipc/bar.go`, `ipc/daemon.go`, `ipc/main.go`).

### Changed
- **The QS Bar's widget order is data in shell.json, and store plugins ride the
  bar as first-class widgets.** The order and membership of the three lanes now
  lives in `shell.json` under `qsbar.layout` (`{version, left, center, right}` of
  widget ids), replacing the opaque `~/.cache/quickshell_barorder_v2` cache,
  which is migrated once on first load (its `B:/E:` gid string is converted to
  ids through the shipped widget catalogue, then the cache is deleted); a fresh
  box gets the shipped default. A new `qsbar/core/widgets.json` catalogue names
  every built-in widget once (id, gid, label, visibility key, its own settings)
  and is the single source the shell, the daemon CLI and Rashin read. An
  installed plugin enabled with host `topbarGlyph` is now a layout entry rendered
  through the same drag-reorderable slot as a built-in (the fixed plugin glyph
  strip is gone), so it moves, hides and takes width budget like any widget.
  Visibility stays separate from placement: a hidden built-in keeps its place,
  and every write goes through the daemon's settings store, the sole writer of
  shell.json (`modules/bar/barstyles/qsbar/core/`, `.../BarSlot.qml`,
  `.../BarPlugins.qml`, `.../Theme.qml`, `.../VariantRoot.qml`).
- **The QS Bar's in-shell panel is rebuilt as QS Bar Settings: four routes about
  the bar, not nine about the whole shell.** The panel the bar's 力 logo opens is
  now Bar (帯: position, form, surface, gaps, scale, accent, gap animation,
  auto-hide), Layout (配置: three lanes of widget chips you move, hide, add and
  reset, with an add-widget picker of hidden built-ins and installed plugins and
  a way into Ryostore), Widgets (部品: every catalogue widget as a row you show,
  size for density, colour, and tune through its own settings) and Dock (台). The
  Layout route reads and writes the new `qsbar.layout` through the root's
  barLayout API, so a drag in the panel and a `ryoku-shell bar move` change the
  same document. The routes it used to carry left for the homes they already had:
  the launcher mark and the workspaces count/marker are folded into Widgets as
  those two widgets' settings; picker style and desktop widgets moved to the
  Hub's Desktop and Widgets pages; the mid-work switches and the session live in
  the Super+Escape quick settings. The name "Shell Studio" is retired
  (`modules/bar/barstyles/qsbar/controlcenter/`).
- **ryogami: the light/dark toggle now retints the whole desktop, and the
  ollama AI tagging subsystem is gone.** The picker's light/dark (and
  scheme/source-colour) controls called a `wall.retheme` RPC the ryogami
  daemon never implemented and which never ran matugen, so the choice never
  left the picker; they now hand the knobs to the shell's one matugen store
  (`ryoku-hub hypr matugen set`, the same merge-write the Hub uses), which
  ryoku-shell watches and retints from, so mode/scheme/index apply
  system-wide. Separately, the ollama vision auto-tagger and everything that
  only served it are removed for a clean cutover: the ollama settings page,
  status indicator, retag button, scan controls, the tag cloud and tag
  filter/sort, and the weather filter, plus the daemon's analyze plumbing and
  the `Tags`/`Colours`/`Weather`/`AnalyzedBy` catalog fields. The
  hue/saturation colour sort (magick-derived) stays
  (`ryogami/wall-ui/`, `ryogami/daemon/`, `services/DaemonClient.qml`).

### Fixed
- **The visualiser's edit bar fits scaled displays.** Its controls sit in one
  row of about 1900 logical px and were only centred, so on a display scaled
  past 1x (1600 logical px at 1.6x on a 2560 panel) the row ran off both edges
  and the right-hand controls were unreachable. The bar and the look tray now
  scale down to the surface width, anchored to the edge they hang from
  (`modules/visualizer/EditBar.qml`).
- **The visualiser stays inside the screen.** Its box is a fraction of the
  screen, but the placer let a drag or wheel resize leave up to a quarter of it
  past an edge, where the spectrum is simply cut off, and that box was saved
  and restored on every login. Every write now clamps size to the screen and
  position to what the size leaves, and a box stored off-screen is folded back
  once on load (`modules/visualizer/Singletons/Config.qml`).
- **Login always brings the shell up.** The user manager can outlive a session
  (linger, a relogin after a compositor crash) and still hold a `ryoku-shell`
  bound to the dead compositor; `systemctl --user start` then reported it
  active and the login landed on bare Hyprland with no shell. The autostart
  now reloads units, clears a start limit, and `restart`s the shell and
  wallpaper daemons every session (`hyprland/modules/autostart.lua`).
- **Placing the audio visualiser keeps it visible on Power Saver.** Super+Alt+M
  forced the visualiser on, but the spectrum stayed frozen under Power Saver,
  low-power mode, Game Mode or silence, so it was an invisible flat line you
  could not aim. Placement now holds the spectrum live for as long as it is
  being positioned (`modules/visualizer/`).
- **Super+W opens the wallpaper picker on a fresh install.** The picker only
  builds once its config loads, but nothing created `~/.config/ryogami-wall` on
  first run, so `configLoaded` never turned true: Super+W did nothing and the
  daemon had no stored wallpaper. The picker now seeds the config from the
  shipped example on first run, and re-seeds if `config.json` is deleted
  (`ryogami/wall-ui/qml/services/BootstrapService.qml`).
- **The chosen power profile survives reboots and AC changes.** An automatic
  switch (ppd's boot default, or a firmware/platform switch to performance on
  AC) was saved as the user's pick, so the choice drifted to performance.
  Automatic switches near boot or an AC plug/unplug are no longer persisted,
  and the saved profile is re-asserted on the AC-plug edge (`ipc/powerprofiles.go`,
  `ipc/autoprofile.go`).
- **Live video wallpapers decode on the GPU when it can.** The ryogami C player
  opened a CPU-only decoder, so a clip cost about 15% of a core per monitor. It
  now tries VA-API, NVDEC, then VDPAU first and only falls back to software,
  mapping just the decode driver and never a GL context, so the light-RSS
  behaviour holds where no accelerator is present (`livewall/livewall.c`,
  `livewall/build.sh`).
- **A live video wallpaper no longer stays black after a fullscreen app
  closes.** The player free-ran on its own timer with no frame callback, so once
  its background surface was occluded the loop kept decoding into an unseen
  surface and could leave a stale or black frame on reveal. It now gates each
  frame on a `wl_surface.frame` callback: it idles while hidden and repaints the
  moment the wallpaper is visible again (`livewall/livewall.c`).
- **Launcher actions now invoke live shell routes and shipped helpers.** The
  consolidated shell removed the old `toolkit`, `sysinfo`, and `clipboard`
  daemon verbs, but the action catalog still launched them and silently
  discarded their failures. Control Deck and System Info now open Quick
  Settings, Clipboard History opens its supported deep route, and
  `ryoku-cmd-*` helpers resolve through the package-managed `PATH` rather than
  a stale `~/.config/hypr/scripts` copy (`modules/launcher/shared/providers/
  actions/`).

### Added
- **QS Bar size is independently adjustable.** A 100–200% Size control in
  Bar Studio and Shell Studio scales the bar's height live without changing
  monitor display scaling (`quickshell/shell/modules/bar/barstyles/qsbar/
  {Theme.qml,BarSlot.qml,controlcenter/routes/BarsRoute.qml}`,
  `hub/quickshell/pages/BarStudioPage.qml`).

- **The wallpaper's subject can be cut out and drawn in front of the desktop
  widgets, composed from the Super+Esc Desktop route.** A DEPTH card turns the
  effect on, picks the model, and enters a COMPOSE mode where the clock is
  dragged into the subject's negative space while feather, foreground strength,
  and clock-in-front are tuned live. The daemon generates the cutout off the
  wallpaper hot path and carries it on the wallpaper topic; the opt-in engine
  installs on first enable, so nothing ML ships in the base image
  (`modules/depth/`, `ipc/depth.go`, `scripts/ryoku-depth`,
  `controlcenter/routes/DesktopRoute.qml`, `docs/depth.md`).

- **Depth generation stays in the shell daemon and now drives ryogami's
  wallpaper frames.** With the wallpaper surface moved to ryogami, the Go depth
  worker (per-wall registry, engine runs, `depth refresh|status|set-enabled|clear`)
  mirrors ryogami's `wallpaper` topic to see what is on screen and hands finished
  cutouts back over `depth set` / `depth clear` on ryogami.sock; ryogami folds
  them into the published frame and drops a cutout whose wallpaper already left
  the slot (`ipc/ryogami.go`, `ipc/depth.go`, `ryogami/src/server/routing.rs`).

- **The skwd transition catalog, the wallpaper palette, live-wall detection,
  and picker scrolling are all in.** Every switch now animates through the 38
  GLSL transitions ported verbatim from skwd-paper (crosswarp, voronoi-shatter,
  heat-melt, perlin and the rest), driven by the picker's own
  `transition.enabled/shader/durationMs` keys with skwd's random default and
  600 ms duration; the shell's 22 reveal presets stay reachable through
  `transition.shader: "ryoku"`. The dynamic matugen pipeline is rewired: the
  shell's ryogami bridge schedules the palette pass on every switch, so
  colors.json and the app templates render through the shell's enriched
  context again (the daemon no longer execs matugen with a context the
  templates cannot resolve). Videos are catalogued from ~/Pictures/livewalls
  by default, and the picker belt caches its thumbnails instead of re-decoding
  them on every drag. Video hover/selection previews decode a small scan-time
  clip (640w/24fps, built beside the thumbnails, VAAPI when available) instead
  of the full source: a 4K60 HEVC-10 decode per hovered card is what froze the
  selector. The picker itself now runs resident like the shell's overview: one
  quickshell instance preloads hidden at daemon boot and Super+W flips its
  surface over the event hub (~190 ms, livewall playing or not), where it used
  to cold-boot and kill a whole process per press, so rapid presses raced the
  spawn cycle and broke the selection. The Instant playback toggle is no
  longer disabled while previews are off, which silently swallowed the click
  that tried to turn it off (`modules/wallpaper/skwd/`, `ryogami/daemon/`,
  `ipc/ryogami.go`, `ipc/theming.go`, `wall-ui/`).

- **`ryoku update` on a checkout now restarts the ryogami daemon, so its
  fixes actually take effect.** deploy.sh rebuilt and installed the ryogami
  binary but only restarted ryoku-shell, never ryogami.service; systemd kept
  the old daemon running, so every ryogami change (the folder watcher, the
  video player, the picker) sat on disk unused until the next logout, and
  `ryoku update` looked like it did nothing. deploy.sh now `try-restart`s
  ryogami.service after installing the binary and pointing the unit at it
  (`shell/deploy.sh`).
- **Ryogami now notices wallpapers and videos dropped into the folders while
  it runs.** The Go rewrite kept a config-file poller but no library watcher,
  so a file added by hand to ~/Pictures/Wallpapers (or the livewalls dir)
  never entered the catalog until a daemon restart, and the resident picker
  showed a stale grid (the vendored QML inotify watcher was never instantiated,
  needed an uninstalled `inotifywait`, and its handler was a stub). A stdlib
  poll-watcher fingerprints the media dirs (path, mtime, size) every few
  seconds and reuses the mtime-gated rescan on any add, remove or replace; its
  `cache ready` broadcast reloads the open picker, so new art appears within
  seconds with no restart (`ryogami/daemon/watch.go`).
- **Video wallpapers play through ryogami-live (the restored in-repo C player,
  renamed from ryoku-livewall), not mpvpaper.** The software-decode daemon
  (`livewall/livewall.c`) paints wl_shm frames on its own background surface:
  ~85 MB RSS and a quarter core, where mpvpaper's GL pipeline held ~1 GB,
  pinned the CPU on hybrid GPU machines and flickered the screen. Definition
  is fixed at the root: clips are transcoded once to the widest monitor's
  PHYSICAL pixel width (the old logical-width cache came out soft on any
  fractional-scale panel: 1920 @ 1.25 encoded at 1536 and stretched back up),
  bounded by resource tier (low 1920, medium 2560, high 3840), on the AMD
  video engine when present (~2 s for a 4K clip, libx264 crf 18 bicubic
  otherwise). The source frame rate is kept and only capped by tier (24/30/60):
  a 24fps clip is never padded to 30, which duplicated frames into judder. An
  already-fitting H.264 clip plays untouched. The shell paints the clip's own
  still under the player and yields only on the player's READY handshake, so
  the reveal, the depth cutout and the palette work from a real frame, the
  screen never blanks through the first transcode, and the still returns the
  instant every player dies (`livewall/`, `ryogami/daemon/video.go`,
  `ryogami/daemon/livewall.go`, `release/packages/ryogami/PKGBUILD`).

- **The full skwd wallpaper stack now runs in the Go daemon: transitions,
  effects, pipelines, and a video engine.** Every static switch reveals through
  the 22-preset shader engine, rendered in-shell by the restored reveal
  backdrop (`modules/wallpaper/Backdrop.qml`, `reveal.frag`), with the preset
  attached to each published frame and `wallpaper.transition_preset` in
  shell.json pinning one (default rotates with no repeats). The picker's
  effects panel is served natively (theme palettes, invert, flip, mirror,
  grayscale, brightness, contrast, saturation, gamma, pixelate, border,
  round), image optimize and video convert run their preset pipelines with
  progress events, and videos and live walls play through mpvpaper on the
  background layer while the shell painter yields (frame `live` flag). The
  engine settings page now shows the one real engine instead of the skwd
  lineage's external painters (`ryogami/daemon/`, `wall-ui/qml/wallpaper/
  settings/PaperSettings.qml`).
- **The ryogami daemon is now Go, not Rust.** A drop-in rewrite at
  `ryogami/daemon/` keeps the whole wire contract (ryogami.sock verbs, JSON-RPC
  with result payloads, `subscribe` event streaming, the wallpaper topic, the
  depth surface, the wall-ui spawn) and the cache layout, so the picker, the
  shell QML, the keybinds, and the depth bridge run unchanged while applies go
  straight to the in-shell surface. The catalog persists as a JSON index that
  reuses already-generated thumbnails; effects, optimize, convert, steam and
  analysis answer unknown-method until ported (the default feature set never
  calls them). Builds with the desktop's Go toolchain: no cargo, no Rust
  dependency chain (`ryogami/daemon/`, `release/packages/ryogami/PKGBUILD`,
  `deploy.sh`).

- **Super+W opens the ryogami wallpaper picker, the vendored skwd-wall
  full-screen browser.** The picker QML (by liixini, MIT) is vendored under
  `ryogami/wall-ui/`, renamed to speak ryogami.sock (`ryogami.wall.*` events,
  `RYOGAMI_*` env, `~/.config/ryogami-wall/`), and shipped by the ryogami
  package to `/usr/share/ryogami` (dev deploys stage it under XDG data and point
  the unit at it). The daemon now serves its wire contract: connections stay
  open across requests, JSON requests get full result payloads, a JSON
  `subscribe` streams `ryogami.*` events on the same socket, and the new
  `ryogami wallpaper ui` verb toggles the picker for the keybind. The
  frame-blob wallpaper menu stays reachable from the bar logo
  (`ryogami/wall-ui/`, `ryogami/src/server/{connection,routing}.rs`,
  `hyprland/modules/binds.lua`).

- **Hard reload accepts still, animated, and muted video media while retaining the bundled wordmark fallback and unchanged iris/readiness lifecycle.** Reload covers read the selected media descriptor from `brand.json`; a persisted custom-media On/Off gate releases all custom decoders when Off and restores the saved asset when On (`quickshell/reload-cover/`).

- **Hard reload accepts still, animated, and muted video media while retaining the bundled wordmark fallback and unchanged iris/readiness lifecycle.** Reload covers read the selected media descriptor from `brand.json`; a persisted custom-media On/Off gate releases all custom decoders when Off and restores the saved asset when On (`quickshell/reload-cover/`).
- **The desktop visualizer can stack several looks, use exact gradients, and wrap
  the display in a reactive frame.** The placement bar switches, adds and removes
  up to four visualizers, shows a light RAM estimate for each full-screen pass,
  and opens a two-stop colour picker with draggable selectors and hex entry. A
  shared spectrum feed drives every instance, while the new Frame look fills the
  display edge with dense inward-growing bars (`modules/visualizer/`,
  `ui/SpectrumField.qml`, `ui/shaders/spectrum.frag`).

- **The bar's brand logo can open the quick settings instead of the Shell Studio.**
  A STUDIO / QUICK SETTINGS segmented switch in both the Studio foot and the
  Super+Esc quick-settings sidebar sets which surface the logo click opens; the
  choice persists in `shell.json` (`launcherTarget`) and the lit segment shows the
  current target. The Studio foot drops its dead Super+Esc caption for the switch
  (`services/Config.qml`, `controlcenter/CcRail.qml`, `modules/LauncherWidget.qml`,
  `framebars/menus/quicksettings/QuickSettingsHome.qml`).
- **The Session route gains Log out, and the studio shows its Super+Esc key.**
  Session now offers Log out (arm-to-confirm, `hyprctl dispatch exit`) beside
  lock, sleep, restart and power off, and the rail foot carries a SUPER ESC
  keycap beside the search's CTRL K, so the shortcut that toggles the panel is
  learnable from the panel itself (`controlcenter/routes/SessionRoute.qml`,
  `controlcenter/CcRail.qml`).
- **The control center names itself the Shell Studio and points to the Hub.** It
  reads SHELL STUDIO in the rail masthead and carries a persistent "OPEN THE HUB"
  link in the rail foot, so it is clear this is the quick studio and the full
  settings live in the Hub; the search now reads "Search the studio" instead of
  the generic "settings, options, or routes" (`controlcenter/CcRail.qml`,
  `controlcenter/ControlCenter.qml`, `controlcenter/CcSearch.qml`).
- **Recording can target a monitor or a window, not only the whole screen or a
  drawn box.** The capture card's record row now offers Screen, Monitor, Window
  and Region, the same four targets the screenshot row has, raised through the
  same selection overlay. A picked monitor becomes gpu-screen-recorder's own
  `-w <output>` on the KMS backend and degrades to that monitor's rect on the
  portal backend, so it works on the hybrid machines that cannot enumerate a
  monitor at all. On Wayland a window is captured by the area it covers, and the
  control says so rather than implying it follows the window.
- **A delay before recording, not only before a screenshot.** The capture card's
  delay (0, 1, 3, 5 or 10 seconds) now arms recording too: the record island
  counts the seconds down in place of its clock, and its stop control cancels.
  With no delay set nothing changes.
- **A recording announces itself properly when it is finished.** Stopping used
  to fire "Saving recording to Videos/Recordings" before the file existed, with
  no name, no length and nothing to click. gpu-screen-recorder's own completion
  hook now runs `ryoku-cmd-recording-saved` once the file is really written, and
  the notification carries the clip's length and size with Open, Show in folder
  and Copy path on it. Ryoku's screenshots have said "saved to <path>" for a
  long time; recordings now match.
- **Controls answer under the finger.** The design system has always defined a
  pressed ink level (`Tokens.tint16`) and documented it as such, but only three
  surfaces used it: every button, chip, segment, tab, tile and switch in the
  shared kit, the studio's own kit and the popout cards hovered and then went
  dead on press. They now step to the pressed level and settle back on release,
  colour only, so nothing moves and no layout reflows.
- **Font changes now reach the terminal and carry a size, not just GTK.** The
  system font gained a monospace face and a base point size: the daemon writes
  `font-name`, `document-font-name` and `monospace-font-name` (with the size) to
  gsettings, rewrites the qt6ct general font, and lands the terminal font in a
  kitty include it reloads over SIGUSR1, so the terminal retypes live alongside
  GTK apps. The kit monospace (`Tokens.mono`) follows the choice; the Fraunces
  and Space Grotesk brand faces stay fixed (`ipc/matugen.go`,
  `services/Config.qml`, `ui/Singletons/Tokens.qml`, `apps/kitty/kitty.conf`).
- **Admin (polkit) prompts can answer to a fingerprint, like macOS sudo.** When
  the polkit stack races the reader (enabled from Hub > Sign-in & Fingerprint >
  Admin prompts), the shell's admin island shows a live scan the moment PAM asks
  for a touch, and authorizes on a match or the typed password. The daemon
  derives the state from pam_fprintd's own PAM narration and publishes it; a
  shared `FingerprintScan` component (Ryoku.Ui) draws the ridges filling and the
  ring completing, reused unchanged by the lock screen and the Hub
  (`ipc/polkit.go`, `services/Polkit.qml`, `modules/bar/PolkitSurface.qml`,
  `ryoku/ui/FingerprintScan.qml`).
- **The dock has five looks, picked from the Shell Studio.** The app dock keeps
  its Islands baseline (split pills) and gains four more: Rail (one continuous
  plate), Ledger (numbered cells), Tanzaku (hanging strips) and Seal (colour
  means running). The Shell Studio's Dock route grows a Style row and its live
  preview redraws to match, so the choice reads before you commit it. The look
  persists in `shell.json` as `dock.style` (default `islands`, so an existing
  desktop is unchanged) and applies with no reload
  (`controlcenter/routes/DockRoute.qml`, `services/Dock.qml`, `modules/dock/`).
- **The launcher's solar line follows the palette, or a colour you choose.** The
  warm line under the clock, in both the Hero and Main variants, was a hardcoded
  gold; it now tracks the wallpaper's primary by day and the secondary accent by
  night when Match wallpaper is on (Match off keeps today's fixed gold and cool
  blue). Two `launcher.json` keys drive it: `horizonMode` (`auto`, the default, so
  nothing changes; `fixed`; or `off`) and `horizonColor`. Fixed pins the line and
  its sun/moon marker to one colour, keeping the elapsed and remaining segments
  distinct; off hides the line and marker with no gap left behind.
- **Print filters: the compositor can resolve the whole screen to the desktop's
  ink.** Five shaders ship in `ryoku/hyprland/shaders/` and apply to everything
  Hyprland composites, apps included: **Bone** (tone kept, hue dropped, remapped
  to bone rather than white), **Halftone** (newsprint dots, area-proportional and
  resolution-independent), **1-bit** (the shell's own image dither, screen-wide),
  **Vignette** (a page lit from the middle, the one filter that leaves colour
  alone) and **Grain** (film tooth). Pick one on the Shell Studio's Desktop
  route; the choice persists in `shell.json` (`screenShader`) so it survives a
  reload, and low power forces it off because it is a full-screen fragment pass.
- **The palette cross-fades with the wallpaper instead of snapping ahead of it.**
  A new wallpaper's colours used to land in a single frame while the picture it
  was derived from was still wiping in. Every Material role now walks from the
  outgoing palette to the incoming one over the same beat (`Tokens.blend`), so the
  desktop's ink migrates with the reveal. Reduce-motion still lands instantly.
- **You can choose the wallpaper reveal, not just get a random one.** The shell
  ships 22 named reveals (silk fade, iris open, page turn, and the rest) plus a
  `random` sentinel that plays a fresh no-repeat one per switch; until now every
  Super+W / Super+Shift+W switch was random with no way to pin one. A new
  `wallpaper.transition_preset` key (default `random`, so nothing changes for an
  existing desktop) is honoured on every user-driven switch: a named preset
  reveals the same way each time, an unknown or absent value falls back to random,
  and the two re-apply paths (login, live-reload) still never animate. The Shell
  Studio's Pickers route grows a REVEAL card to set it (`ipc/transitions.go`,
  `ipc/settings.go`, `controlcenter/routes/PickersRoute.qml`).
- **The Shell Studio and the launcher results stagger in.** A studio route's cards
  and the launcher's ranked results used to appear all at once; each now rises and
  fades one after the next through the shared `Entrance` wrapper (`ui/Entrance.qml`),
  a short ripple that reads as the surface settling rather than snapping. The delay
  is bounded so even a long route lands promptly, and reduce-motion draws everything
  at once with no motion.
- **The qsbar logo opens a Shell Studio, not a control panel.** The old panel was
  a QUICK deck plus a CONFIGURE landing page with its own bespoke widget
  vocabulary; it is now one plate with a rail of nine routes (Bar, Widgets, Logo,
  Spaces, Pickers, Dock, Desktop, System, Session), each a page of the house form
  kit. Latin names the route, kanji seals it, the active route is the only bone
  plate, and `Ctrl+K` searches every control by name, keyword and route. The dock,
  the desktop widgets, the shell switches and the session actions are reachable
  from it for the first time; nothing that was reachable before was dropped.
- **A live dock preview.** Changing the dock's edge used to change something you
  could not see, because the plate covers the dock (and on the left edge it sits
  directly underneath the panel). The Dock route now carries a schematic of the
  screen with the bar and the dock on it, and the island travels to the edge you
  pick.
- **The bar accent can follow the wallpaper.** `Follow wallpaper` stores the real
  `accent` value rather than pinning a palette slot that pretends to track the
  image, and switching it off puts back the slot you had. The cold-start cache
  used to flatten `accent` to `color01`; it no longer does.
- **Two desktop widgets join the set: weather and notes.** Both ported from
  end-4's ii widget canvas, both in Ryoku's own language (vector glyphs, ink
  picked against the wallpaper tone under the slot, every dimension multiplied by
  the widget's scale so nothing is a stretched texture). **Weather**
  (`modules/desktop/weather/`) reads the shell's existing forecast daemon and has
  two looks: `compact` is a glance (condition glyph, temperature, city) and
  `full` adds the condition, a humidity / wind / feels row and a three-day strip;
  with no reading yet it says so honestly and a tap re-kicks the poll. **Notes**
  (`modules/desktop/notes/`) is a scratch pad: its text is content, not
  configuration, so it lives in `~/.local/state/ryoku/desktop-notes.txt` (atomic,
  debounced, so a burst of typing writes the file a few times and never once per
  keystroke), and it holds the layer's keyboard only while it actually has focus
  -- Escape or a click anywhere else hands it straight back.
- **The dock is its own shell surface, and it finally behaves like a dock.** It
  left the qsbar bar style (`barstyles/qsbar/DockSlot.qml` and `DockRow.qml` are
  gone) and lives at `modules/dock/`, one `PanelWindow` per monitor on the edge
  opposite the bar, so every bar style gets the same dock. What it gained, ported
  from end-4's ii dock: **auto-hide** with a 3 px peek strip (it reveals on
  pointer proximity, when nothing holds focus, and while a pin is being dragged,
  and gets out of the way of a fullscreen window), **drag-to-reorder** pinned
  apps with a ghost that follows the cursor and a live swap as it passes a
  neighbour, a **hover label** with the app's real name, **middle click** to
  launch a fresh instance, and a **launch bounce** on the click that starts an
  app. What it fixes: a pinned app that started running used to jump across the
  separator into the running group -- the order is now pinned-in-user-order
  first, always. Magnify, the frosted islands, the running-window dots and the
  live window-preview strip carry over. Nine keys in a new top-level `dock`
  object in shell.json drive it (`enabled`, `edge`, `autohide`, `pinned`,
  `magnify`, `frost`, `shadow`, `labels`, `media`), written through the daemon's
  settings store like every other shell-owned key; `ryoku doctor` migrates the
  retired `qsbar.dock*` keys into it. Sumi's in-rail `RailDock` widget stays as
  the in-band alternative.
- **Nine expressive wallpaper transitions.** `reveal.frag` grows past masks into
  coordinate-warping effects, ported from end-4's ii transition shaders:
  `pixelate` (a mosaic that swells and resolves), `dissolve` (noise burning
  through behind a warm edge), `ripple`, `shatter` (the old frame diced into
  spinning shards), `glitch` (scanline tears plus RGB split), `crt` (the frame
  collapsing into a bright line and reopening), `stripes`, `melt` (Doom's screen
  melt) and `peel`. The preset table goes from 13 to 22, and a fresh per-switch
  `seed` uniform means the noise-driven ones never replay the same pattern.
- **Desktop widgets can place themselves on the wallpaper's calm regions.** A
  widget's anchor gains `auto` beside the nine compass zones: it lands where the
  picture is quietest and most even in tone, and glides to a new spot when the
  wallpaper changes. The daemon now publishes a per-cell **detail** map (the
  local contrast of each cell of the 8x8 wallpaper tone grid, from the same
  single ffmpeg decode) and `Ink.calmSpot()` picks the position that minimises
  busyness and tonal drift together. This is end-4's least-busy-region placement
  without its python/opencv sidecar.
- **Real drag feedback for desktop widgets.** Dragging a widget now shows the
  snap grid and a pair of centre guides that light up as the widget's centre
  meets the screen's, and releasing flashes the lines it landed on
  (`modules/desktop/DesktopGuides.qml`, which replaces the Canvas-drawn
  `WidgetGrid.qml`). Ported from end-4's widget canvas.
- **The music widget's spectrum can draw as a smoothed wave.** A new `musicViz`
  key picks `bars` (unchanged, the default) or `wave`: the 40-band cava feed,
  moving-averaged and resampled onto a continuous mirrored band with a glow
  behind it, tinted from the album art rather than the scheme accent.
- **Per-monitor interface scale.** Each display can shrink or enlarge the whole
  Ryoku shell chrome -- frame bar, launcher, OSDs, notifications, capture
  overlays -- independently of the Hyprland monitor scale that apps render at, so
  a low-DPI external no longer forces the UI oversized while apps stay crisp.
  Surfaces multiply their own logical sizes by `Tokens.uiScaleFor(output)`, read
  live from shell.json `displays.ui_scale`; set it per monitor in Settings ->
  Displays -> Interface scale. Ported from caelestia (per-monitor token
  multipliers) and omarchy (a shell-wide size scale).

### Changed
- **Control center routes slide instead of cross-fading.** Switching a route in
  the studio now slides the outgoing page off to the left and brings the incoming
  one in from the right on the house spatial curve, swapping off the plate so the
  change reads as one continuous lateral move with no fade or seam
  (`controlcenter/PageMotionStage.qml`).
- **The control center wears a frame.** The studio plate gains HUD corner ticks,
  the same L-bracket vocabulary the poster art and reference sheet use, so it
  reads as a registered instrument surface rather than a bare card. The ticks
  are anchored to the plate, so the frame reframes as the
  plate resizes on a route change, on the same spatial curve as the page slide
  (`controlcenter/ControlCenter.qml`).
- **Notification popups are flicked away, not faded out.** Dismissing a toast
  (its close mark, its timeout, or the app retracting it) now slides it off the
  edge it lives on while it shrinks and fades in one parallel move, so it reads
  as thrown aside rather than dissolving in place; the cards below hold their
  slot until it has cleared, then rise to close the gap instead of teleporting.
  Arriving is the mirror and deliberately slower: the card comes in from the same
  edge with a small scale settle so it lands rather than appears. The surface
  keeps its full height for the whole dismiss, so a dismissed popup can never
  leave a jump or a ghost row in the stack. Ported from Ambxst's notification
  dismiss (slide-out overshoot plus shrink and fade). Reduce-motion still cuts
  every step to an instant add and remove with no leftover transform.

### Fixed
- **Shell Studio's Session logout and lock work now.** The Session route fired
  `hyprctl dispatch exit` for Log out and launched `hyprlock` for Lock, but the
  desktop's Lua-configured Hyprland fork makes the first a no-op (`exit` is not a
  Lua dispatcher; the working form is `hl.dsp.exit()`) and never ships hyprlock.
  Both now use the shell's own wiring, the same `Hyprland.dispatch("hl.dsp.exit()")`
  and `ryoku-shell lock` every other surface uses (`controlcenter/routes/SessionRoute.qml`).
- **Recording the screen records the screen you are on.** Fullscreen capture
  passed gpu-screen-recorder `-w screen`, which its manual defines as the first
  monitor it enumerates, not the focused one, while the wf-recorder path had
  always honoured the focused output. On a two-monitor desk the two backends
  therefore recorded different screens. Both now record the output you are
  looking at.
- **The microphone is no longer on by default.** A first recording captured the
  user's voice and not the application being demonstrated, which is both the
  wrong way round and a privacy surprise. Desktop audio now defaults on and the
  microphone off, matching what a purpose-built recorder does. An existing
  `record.json` keeps whatever you chose.
- **A remembered region is dropped when the desktop layout changes.** The last
  picked box was reused with no record of the monitor arrangement it was drawn
  in, so after a hotplug or a resolution change it could sit off-screen and the
  recorder would crop to nothing. The region now carries a layout signature and
  is discarded when that no longer matches.
- **The audio visualiser and pill bars no longer freeze while sound is
  playing.** The analysers drop cava when nothing plays, but idle was keyed off
  the MPRIS media player (`Media.playing`), so audio with no MPRIS interface --
  games, browser tabs, system sounds -- read as silence and froze the feed
  mid-sound; a player under-reporting between tracks did the same. Idle now keys
  off real audio: an active PipeWire playback stream (`Audio.streams`), with
  MPRIS kept only as an instant fast-path. The idle gate is also genuinely
  debounced now (the old `audioIdle: !Media.playing` was a live binding that
  defeated its own 4s grace -- the same binding-vs-imperative trap as the
  analysers' `running`), so a stream blip between tracks no longer cuts cava
  (#61) (`services/Perf.qml`). An earlier `stdbuf -oL` attempt is reverted: cava
  writes its raw output unbuffered, so it did nothing.
- **The sign-out button works again.** Ryoku's SDDM session runs `Exec=Hyprland`
  directly, so the old logout command (`systemctl --user exit`) stopped the user
  manager without ever ending the compositor -- the button did nothing. Logout
  now runs `hyprctl dispatch exit`, which exits Hyprland and returns SDDM to the
  greeter (#62) (`ipc/session.go`,
  `modules/bar/framebars/menus/MenuQuickActions.qml`).
- **A dismissed toast stops throwing on its way out.** The delegate outlives its
  model entry, so a card animating away read `appName` and `body` off a null and
  logged a TypeError per frame. Reads go through one guarded accessor now. The
  hazard predates the flick-out dismiss; the longer exit is what made it visible.
- **The dock comes back down when the pointer leaves it.** An icon grown by the
  cursor-tracked magnify stayed grown after the pointer left the band: the tracker
  only ever takes a position from a point inside the band, so on exit it kept the
  last one and the icon under it went on reading a full-scale falloff. The scale
  now consults the band's hover state as well as the position, so leaving the dock
  releases it. Measured on a 46px island: 55px at rest, 77px hovered, and 77px
  again long after the pointer had gone; now back to 55px.
- **The studio's plate corners read as rounded.** A 900px plate carried a control's
  radius, which at that size reads sharp, and the bottom fade squared the corner
  outright because `clip` is rectangular and ignores `radius`: the fade now carries
  the corner itself and the plate's own radius is scaled to its size.
- **The dock's pinned-app rows no longer collide with their own hairline.** The
  rows sat flush against the card border with an icon taller than the gap to the
  divider, so each icon was crossed by a line. They are inset to the card's text
  column and tall enough to clear it.
- **Each widget card shows the mark its widget actually draws in the bar.** The
  inventory was a list of names; the ones whose bar mark is a single glyph now
  carry it (volume's `graphic_eq`, the CPU sparkline, the wifi bars, the media
  note). The ones that draw a ring, a number or a per-state logo stay glyph-less
  rather than showing an invented icon.
- **A click off the studio dismisses it.** The panel ate every click inside the
  plate and ignored the rest of the screen, so the only way out was Escape or the
  close mark, unlike every other popout on the bar.
- **The studio no longer slices a row at its bottom edge.** The plate takes its
  height from the page, but a page longer than the cap was cut mid-row against the
  border, which reads as a broken layout rather than "there is more below": the
  cut now dissolves into the paper, the rail's printed foot is counted in the
  rail's own height instead of overflowing it, and the cap grew so the long pages
  fit.
- **The studio rail's barcode no longer prints across the divider.** Its module
  width was a constant, so the Code 39 plate came out wider than the rail and its
  bars ran over the hairline into the page column. The width is solved from the
  rail's own inner width now, because a clipped barcode loses its stop bars and
  quietly stops being a barcode.
- **The studio's plate no longer snaps between routes.** Routes have different
  natural heights, and the resize was instant while the page faded, so a switch
  read as two unrelated events. The plate now resizes on the house spatial curve
  and the incoming page rises into it as one gesture.
- **A disabled setting row now looks disabled.** `SettingRow` stopped accepting
  input when gated by a master switch but kept full ink, so an inert control lied
  about its state -- in the Hub as well as the studio.
- **A background gpu-screen-recorder no longer strands the record toolbar.** The
  recorder keyed "we are recording" off any gpu-screen-recorder process, so a
  manually-started replay buffer flipped the floating toolbar on and left it stuck
  until the process was killed. The shell now tells a replay buffer (gsr's `-r`
  flag) from a recording and scopes its stop/pause to real recordings, so a
  background buffer is left untouched.
- **Live wallpapers switch with a transition, like every other wallpaper.** A clip
  used to arrive as a hard cut: its still frame was published with no preset and
  the video surface covered the backdrop immediately, so the whole transition set
  only ever applied to stills. The reveal now runs on the clip's own first frame
  and the player is held back until it finishes, so the frame the video starts on
  is the frame the reveal landed on and the handoff is invisible. The hold is
  shared by every launch path, so the fullscreen gate's resume cannot cut in
  mid-reveal either.
- **A live wallpaper no longer freezes on its first frame after a shell reload.**
  The video player and the shell's backdrop share the Wayland background layer,
  where the newest surface draws on top -- so a reloaded shell covered a
  still-running clip with its frozen still, and only the next wallpaper switch
  (or a manual `wallpaper live-reload`) brought the motion back. The daemon now
  publishes who owns the pixels (`live` on the wallpaper topic) and the backdrop
  stands down while the player paints, so stacking order stops mattering.
- **A live wallpaper's reveal is framed like the video that replaces it.** The
  still was painted with the user's image content-fit while livewall maps the clip
  with the ryowalls live fit, so a letterboxed clip visibly jumped scale the
  moment it took over. The still now carries the video's geometry.
- **The dock's active-app tint works, and its auto-hide can tell whether anything
  is focused.** `Hyprland.activeToplevel` never populates on Ryoku's Hyprland
  fork (the same ipc parse gap `Fullscreen.qml` documents), so the dock service
  read focus from a property that was always null. It now reads the focused
  window out of the toplevel list itself (hyprctl marks it `focusHistoryID 0`),
  refreshed on the focus events.
- **The desktop visualiser no longer freezes on a stale frame during playback
  (#61).** Two regressions from the idle-freeze work: the visualiser's cava never
  came back after exiting on its own (a pipewire hiccup) -- its `running` binding
  ignored the restart `backoff` the pill's analyser already honoured, so it stuck
  on the last frame until the next track -- and the shared idle gate dropped cava
  on the brief not-playing a player reports between tracks, blipping the feed
  every song. The binding now matches the pill, and the idle gate holds a few
  seconds before freezing so track gaps ride through.
- **The bar gap animation runs on the GPU, so a default desktop no longer burns
  45-60% GPU (and ~25% of a CPU core) drawing it (#60).** All six drift modes
  (stream, surge, bolt, spark gap, transfer, collider) were rasterised by a
  threaded Canvas -- dozens of fills every frame, running even at a silent idle.
  They are now one fragment shader (`stream.frag`) evaluated per pixel over just
  the bar gaps: the same motion at ~0 GPU and roughly a third of the CPU (bolt:
  25.7% -> 9.0% of a core on the dev box). Because they are cheap now they animate
  on Balanced as well as Performance; reduce-motion / Power Saver still unload
  them. The two stateful modes -- reactor and quotes -- keep their Canvas.
- **A checkout deploy fails with a clear message when the Go toolchain is
  missing.** `deploy.sh` builds the Go programs from source, so a packaged box
  switched to a checkout update channel without `go` died mid-build with a bare
  "go: command not found". It now checks for the toolchain up front and says how
  to fix it (install go, or that a packaged install updates through pacman).
- **The bar's system monitor reads GPU load and temperature on AMD and Intel
  GPUs.** `StatsFeed`'s GPU telemetry came only from `nvidia-smi`, so a non-NVIDIA
  GPU reported nothing. It now falls back to the amdgpu sysfs nodes (utilisation,
  edge temperature, power) when there is no NVIDIA reading.
- **Light themes are legible again.** Muted and faint text used the Material
  `outline`/`outlineVariant` roles (light greys that wash out on a light surface),
  so a white wallpaper left the launcher, Hub and terminal barely readable. The
  ink ramp now derives muted and faint from on-surface-variant at reduced opacity
  so text holds contrast in both modes; fish's comment and autosuggestion colours
  move off outline too. Confirmed against caelestia and dusky (never outline for text).
- **The hero launcher reads in a light palette.** The hero search overlay was
  authored light-on-dark: its "TYPE TO SEARCH" placeholder and idle underline
  were hard white, and the header emboss and edge vignette were hard black, so a
  light wallpaper left the search prompt invisible and the art muddy. A new
  `Tokens.light` flag (surface luma) flips the emboss and vignette to a light
  scrim, and the placeholder/underline move to the on-surface faint token, so the
  hero separates cleanly in either mode. The mode chips (ALL/IMG/FILE/REC) shared
  the same fault: an idle chip fill hard-coded to black with dark on-surface text
  rendered dark-on-dark on a light wallpaper. Their idle fill, hover and border
  now flip with `Tokens.light`, so the chips read in either mode.
- **GTK 4 and libadwaita accents follow the palette instead of stock blue.** The
  palette only ever shipped `@define-color` names, but libadwaita 1.6+ recolours
  its own widgets from CSS custom properties and no longer reads named colours for
  them, so every accent stayed Adwaita blue while the surfaces went warm with the
  wallpaper. The GTK 4 stylesheet now leads with the `:root { --accent-bg-color, ... }`
  custom properties libadwaita actually honours and keeps the `@define-color` set
  below it for libadwaita before 1.6 and for GTK 4 apps that are not libadwaita,
  while GTK 3, which cannot parse custom properties, keeps the named-colour form it
  can read. The single `matugen/templates/gtk-colors.css` splits into
  `gtk4-colors.css` and `gtk3-colors.css` to carry the two shapes.
- **A light scheme no longer leaves GTK apps on the dark theme.** The curated
  light and dark schemes are painted by the Hub, which idles the daemon's paint
  worker, so the mode flip set the colour-scheme preference but nothing ever
  resolved the matching GTK theme name: picking Light kept every GTK 3 app on
  `adw-gtk3-dark` over a light stylesheet. The daemon gains a `gtk apply
  <light|dark>` verb and the Hub calls it instead of writing the preference
  itself, so one place still owns `gtk-theme`, `color-scheme` and `accent-color`
  and the two can no longer disagree.
- **Theme apps off stays off.** The master switch is written by the Hub, which
  blanks the GTK stylesheets, but the daemon gated its own render on the
  appearance page's per-group roster alone. Nothing re-rendered right after the
  toggle, so the blank used to survive by luck; once the toggle asks for a
  repaint the daemon rebuilt the stylesheets and silently undid it. Both
  switches are now read where the rendering happens.
- **Where the palette lands, stated honestly.** An already-open GTK app keeps
  the colours it started with. Measured on this session: a running GTK 3 or
  GTK 4 app picks up neither a rewritten `~/.config/gtk-*/gtk.css` nor a changed
  `gtk-theme`, so the long-standing comment claiming the theme-name flip forces
  a re-read was wrong. Every app opened after a wallpaper change is correct, and
  the code now says so rather than promising a repaint it cannot deliver.

### Added
- **A browser palette host lands the wallpaper scheme in Firefox and Chromium.**
  `ryoku-shell browser-host` is a WebExtension native-messaging host that streams
  the live palette (colors.json) to the Ryoku Theme extension, so a browser
  retints on every scheme change. `ryoku doctor` installs the per-user host
  manifests for each detected browser; the extension ships in `ryoku-desktop`.
  Mapping and native-messaging model ported from caelestia-dots.
- **Shell animations gain a Material 3 motion vocabulary, a global speed, and
  reduce-motion.** The ui token sheet grew a full Material Motion set (the
  Standard and Emphasized durations plus the expressive spatial and effects
  curves as `easing.bezierCurve` control points), an `Anim` component that
  carries a role's duration and curve, and a `Tokens.dur(ms)` scaler. Every
  duration run through `dur()` (so all `Tokens.snap/move/swap/flap`, and any raw
  literal migrated to `dur(N)`) now tracks a global speed and a reduce-motion
  switch read live from `shell.json` `theme.motion` (`scale` 0.25 to 3, `reduce`).
  Ported from caelestia-dots/shell (`plugin/.../Config/tokens.hpp`, `Anim.qml`).
- **The recolor engine themes five more apps: Obsidian, Kvantum, Zathura,
  Alacritty, and tmux.** New matugen templates fan the wallpaper palette into
  each (ported from dusklinux/dusky and mapped onto Ryoku's Material 3 roles),
  gated by the existing per-app roster and the Theme apps toggle. Obsidian is
  wired live by a `ryoku doctor` reconciler that links the generated snippet into
  every vault and enables it; Kvantum installs a dedicated `ryoku` theme so Qt
  apps follow too.
- **Game Mode keeps a fullscreen game rendering off-screen.** Switching away from
  a game's workspace used to stop it dead: still loading and it never finished,
  mid-match and it locked up, audio still playing, input ignored, multiplayer
  timing out. Not a crash and not the game's fault. A Wayland client draws in
  response to `wl_surface.frame` callbacks and an invisible surface receives none,
  so a render loop waiting on them is never scheduled again; the netcode is
  usually pumped from that same loop, which is why the connection goes with it.
  Game Mode now adds Hyprland's `render_unfocused` rule.
  Scoped to fullscreen, deliberately twice over. Fullscreen rather than a class
  list so it covers any launcher (Steam, Lutris, Heroic, a bare binary) instead of
  only the ones we thought to name; and fullscreen rather than every window so the
  desktop behind the game is not also rendered off-screen, which would spend the
  GPU the game needs. Only while the toggle is on, because rendering a window
  nobody is looking at costs real power and heat.
  Verified that Ryoku's Lua window-rule API accepts the field, against a control:
  an unknown field errors, `render_unfocused` does not.
- **Game Mode is reachable.** The whole chain already existed and nothing called
  it: `Flags.gameMode` persisted the state, `shell.qml` drove
  `ryoku-cmd-game-mode` on change, and DND pulled on, but no tile, pill or
  keybind ever invoked `Toggles.toggleGame()`. Quick settings now carries a
  `Gaming` tile next to Keep awake and Do not disturb.
  It is AC-only, because every lever it pulls trades power and heat for latency
  and on battery that is a bad deal the user cannot see. Rather than let the tap
  fail into a notification, the tile reads `Needs AC` and goes inert while
  discharging, so the constraint is visible before the click. A machine with no
  battery is always eligible.
- `Perf`: Game Mode is a fourth input to the performance policy, and the only
  tier that overrides the user's own toggles. The compositor is already stripped
  and the CPU already pinned to performance by then, so leaving the shell's own
  eye-candy running would spend the headroom that was just bought. Motion, blur
  and shadows go off, MSAA drops to its floor, background polling backs off
  further than on battery (each poll is a process spawn competing with the game
  for the same cores), and the audio analyser is dropped outright rather than
  merely frozen when idle: `ParticleStream` releases its cava claim, so the
  process exits instead of sampling for a visualiser nobody is looking at.
  Nothing is persisted, so every switch returns to the user's settings on exit.
- `QsTile`: an `available` property for a tile whose action cannot be taken right
  now. It stays visible and keeps explaining itself through its sub-label, but
  reads inert and swallows the tap. Defaults available, so the six existing tiles
  are unchanged.
- **The Cobalt engine switch sets itself up.** Turning it on used to require the
  user to already have Docker installed, its service running, and their account
  in the `docker` group. When any of that was missing the switch said so and did
  nothing about it: "Start docker.service or add yourself to the docker group",
  which names two chores and performs neither. It now opens a modal wizard that
  performs them, one step at a time, each reporting for itself: runtime present,
  start the service, grant container access, pull the image (the step that
  explains the one-time wait), start cobalt. It ends by flipping the switch.

  There is no reboot step, because the privileged work goes through
  `ryoku-docker` over polkit rather than through this session's groups, so the
  engine works in the session the user is already in. The access step says plainly
  that plain `docker` on the command line arrives at the next login, so the
  difference between "the feature works now" and "the CLI works later" is stated
  instead of discovered.

  A failure names the step that failed and carries the helper's own message, with
  a Retry that re-runs the flow; every step converges, so a retry over finished
  work is a no-op. The modal cannot be dismissed while a privileged step is in
  flight, which would otherwise leave a half-provisioned host with nothing
  watching it. The Tools service owns the state, so the flow is testable
  without a window: `tests/ui/cobalt-wizard-probe.sh` drives it through idle,
  in-flight, failure, reset and done and asserts what the view actually renders
  (`modules/bar/panel/CobaltSetupWizard.qml`).
- **The daemon re-applies your CPU profile definition after ppd switches.** The
  goroutine already listening to power-profiles-daemon's `PropertiesChanged` now
  schedules a debounced `ryoku-power apply-profile` for whatever profile is active
  once the dust settles, so the definitions edited on the Hub's Machine page win
  over ppd's own governor/EPP/platform_profile writes. No new daemon and no
  polling: it hangs off a signal subscription that already existed.

  The profile is resolved when the timer fires rather than when it is scheduled,
  because at signal time ppd may not have published the new `ActiveProfile` yet
  and reading it early applies the outgoing profile over the incoming one. The
  exec runs on the timer goroutine, never the signal goroutine, so a slow helper
  cannot stall signal handling. If `power.json` has no `profiles` block, or none
  for the active profile, nothing is executed at all -- a user who never defined a
  profile never triggers the helper and never sees an authentication prompt
  (`ipc/powerprofiles.go`).
- **Animated key presses for screen recordings.** Recording settings now include
  a built-in keycap overlay with fixed dark and light palettes, an optional
  shortcuts-only privacy mode, a draggable pre-recording sample, repeat counts,
  and a smooth horizontal history of the latest three chords. Modifier chords use
  Ryoku's Super-first order, shifted keys show their symbols, and each entry fades
  cleanly in and out. Input is read from ordered evdev events only while preview
  or recording is active. The overlay becomes click-through once recording starts
  and disables itself when recording or the shell ends
  (`modules/capture/KeypressOverlay.qml`, `services/Keypresses.qml`,
  `ipc/keypress.go`, `../hub/quickshell/pages/RecordingPage.qml`).
- **A plugin popout can sit in the middle of the screen.** `framePopout` accepts
  `edge: "center"`: the body floats at the exact centre of its monitor with all
  four corners rounded, no edge weld, and no hover band, so it opens only from
  `ryoku-shell plugin <id>`, a keybind or a pin, which is what a modal plugin
  view wants. The frame carries a centred body's rect in its own input mask (it
  has no edge anchor to ride), so it catches clicks in every bar style
  (`modules/bar/popouts/Popout.qml`, `modules/bar/PluginPopouts.qml`,
  `modules/bar/FrameMenuManager.qml`, `modules/bar/Frame.qml`).
- **The bar's weather glyph shows your city, not your IP's.** The qsbar weather
  widget curled `wttr.in` with no location, so it read the IP geolocation of the
  exit node while the dashboard it opens (and every other readout) showed the
  configured `weatherLocation`: two different cities, side by side. It now binds
  the shared daemon-fed `Weather` singleton like the dashboard does, so it follows
  the set location and unit, updates the moment either changes, and makes no HTTP
  call of its own. The bar's own imperial toggle no longer double-converts a shell
  already set to Fahrenheit, and the WMO-code to Nerd Font map lives beside the
  other glyph maps in `services/lib/weather.js` (`nerdFor`, unit-tested)
  (`modules/bar/barstyles/qsbar/modules/WeatherWidget.qml`).
- **Apple Music is a first-class music source.** The now-playing daemon detects
  Sidra and Cider (and any `music.apple.com` web player) as `applemusic` rather
  than lumping them in with "other"; their synced lyrics and cover art already
  flow through the same LRCLIB and iTunes path as every other player, so an Apple
  Music client now works end to end (`ipc/music.go`).
- **Fiction and gaming launcher logos.** 36 more picker marks from the shipped
  Nerd Font: Star Wars factions (Empire, Jedi, Sith, Mandalorian, First Order,
  Death Star), consoles (PlayStation, Xbox, Switch, Minecraft), arcade (Space
  Invaders, ghost, Pokeball), and tabletop or fantasy marks (d20, dungeon,
  wizard, sword, shield, crown, skull, ninja, robot, alien, chess knight), plus
  film and theatre-mask marks. All real font glyphs, none hand-drawn; a Berserk
  or specific anime mark is not in any shipped font, so it is intentionally not
  included (`modules/bar/barstyles/qsbar/Theme.qml`).
- **A big launcher-logo collection.** The bar's logo picker gains 66 brand, OS
  and dev marks (Ubuntu, Debian, Fedora, Gentoo, Void, NixOS, Tux, Apple,
  Android, GNOME, Plasma, Python, Rust, Go, Docker, GitHub, Firefox, Neovim,
  Spotify, Discord, and more) plus ten wordmarks. They are real SpaceMono Nerd
  Font glyphs (font-logos, devicons, font-awesome), so none is hand-drawn and
  each is guaranteed to render; the glyph map is now a lookup keyed by option id.
  The `nix` mark, which pointed at the FreeBSD glyph, now shows the real NixOS
  snowflake (`modules/bar/barstyles/qsbar/Theme.qml`).
- **Auto-hide for the qsbar.** A new toggle (the Bars center menu and Bar
  Studio) slides the bar off its edge and reserves no space, so windows reclaim
  the strip; a slow, smooth hover anywhere along the edge reveals it (over the
  gaps between islands too, where no pill sits) and it slides back out on leave.
  Works across all five forms (islands, full, fit, dock, notch) and with the gap
  animation on or off (`modules/bar/barstyles/qsbar/BarSlot.qml`, `Theme.qml`,
  `modules/bar/barstyles/qsbar/controlcenter/routes/BarsRoute.qml`).
- **A unified time + weather dashboard.** Clicking the bar's clock/weather/date
  group opens one connected panel: a bento of frosted islands with a month
  calendar, a live clock, current conditions, a wind/humidity/rain/feels island,
  and a temperature area-graph for the coming hours. A weather-condition
  animation plays behind the clock (rain/snow fall, storm lightning, clouds
  drift, sun rays by day, stars twinkle by night, haze for fog); tiles lift on
  hover and the graph draws in on open, all off under reduce-motion. Binds to the
  daemon-fed `Weather` singleton and replaces the standalone clock, weather and
  calendar popups (`modules/bar/barstyles/qsbar/panels/DashboardPopup.qml`,
  `modules/bar/barstyles/qsbar/modules/WeatherFX.qml`).

- **A qsbar-style dock on the opposite edge.** An app dock on the screen edge
  opposite the bar (so the two never overlap), rendered as the same frosted
  islands the bar uses with the reactor wave flowing in the gaps between them.
  Apps group into pinned launchers and running apps (the ones with window
  previews), split by a separator; magnify tracks the cursor across the whole
  band and honours reduce-motion. The dock updates live -- an app that opens or
  closes appears or leaves without a shell reload -- and islands animate: a new
  app pops in and the rest slide to their new spot (both off under reduce-motion).
  Hovering an icon grows a window-preview strip that shows EVERY open window of
  that app across all workspaces, stays open while you move onto it, and gives
  each tile an X to close that window; it works in every bar style and clears the
  dock instead of overlapping it. Enable the dock plus Frost/Depth/Magnify from
  the Control Center Bars route; pins persist in `shell.json .qsbar`. The dock
  model is shared with the framebars dock via `services/Dock.qml` and the tested
  `services/lib/dock.js` (`modules/bar/barstyles/qsbar/DockSlot.qml`,
  `modules/bar/barstyles/qsbar/modules/DockRow.qml`,
  `modules/bar/popouts/DockPreviewPopout.qml`, `modules/bar/Frame.qml`).

### Changed
- **The LED worker now only writes to adopted devices, and stops when lighting
  is off.** `ipc/wallpaper.go`'s LED worker calls `ryoku-hub lighting accent`
  instead of `ryoku-leds apply`, so a palette change only reaches the devices the
  user handed to Ryoku and does nothing at all while lighting is off.
- **A redeploy no longer resets your default apps.** `deploy.sh` copied Ryoku's
  map over `~/.config/mimeapps.list` on every run, wiping the picks a dev box had
  made; it installs the map to `/usr/share/applications/mimeapps.list` now (the
  same place the package puts it, skipped cleanly without sudo) and leaves the
  user's file alone.

### Fixed
- **Setting a live wallpaper no longer shows another clip first, or paints the
  desktop white.** Every clip's sampled still was written to one shared file,
  `ryoku-live-frame.png`, by three different callers: the backdrop's still, the
  palette pass, and ryowalls' preview of whatever tile the pointer was on. So the
  frame the desktop showed and the frame matugen read could belong to a clip the
  user did not pick. Caught on this box: the stored still measured 0.612 luma
  while the clip it claimed to represent measures 0.080 across its whole run, and
  0.612 is what flipped smart mode to light. That is the white launcher, the white
  terminal and the grey fonts, over a dark wallpaper.
  Stills are cached per clip, source mtime and frame offset now
  (`ryoku-live-frames/<clip>-<mtime>-<offset>.png`), written to a temp file and
  renamed in, so no caller can hand another its frame and no reader sees a
  half-written PNG. Repeated sets and previews of one clip reuse the still instead
  of re-running ffmpeg, the cache is capped at 24 stills, and the old shared file
  is removed when found.
  Smart light/dark for a clip now reads the whole clip (a frame a second over its
  first minute) instead of the one frame the palette was sampled at, so a dark
  wallpaper with a bright second in it stays dark. `ffmpeg -update 1` for the
  still extraction, which ffmpeg 8 warns about and a later release will refuse.
- **Super+Escape no longer stalls the machine while it opens.** The sidebar's
  brightness fader asks `ddcutil detect` for the external monitor list, and that
  walks every i2c bus on the box: 28 of them on a hybrid laptop, 11.5s on a cold
  ddcutil cache, all of it i2c traffic on the display controller, which reads as
  the cursor stuttering and the whole session freezing. The startup prewarm was
  meant to keep it off the open path, but `detect()` restarted a walk that was
  already running, closing the sidebar killed the walk, and the "already
  enumerated" flag was only set when the output stream ended. So an open during
  the prewarm restarted the whole walk mid-animation, and one close left the
  answer unknown for every open after it.
  A DRM connector read gates the walk now: `status` per connector is a file read,
  so a machine with nothing but its own panel plugged in never touches i2c (0
  ddcutil spawns at login and across four open/close cycles, measured). A box with
  an external display walks the bus once per connector set, never restarted and
  never killed, and the cached set follows Hyprland's monitor events so a display
  plugged in after login gets its fader without a restart.
  The parse was wrong too: `ddcutil detect` lists non-DDC displays in a preamble
  before its first `Display N` marker, and that block counted, so the internal
  panel came back as a second fader writing to a bus nothing answers.
- **Opening an app from the desktop no longer draws a second desktop.** Starting
  ryowalls or ryoport from the launcher brought up a whole second shell over the
  first: two bars, two docks, two wallpapers, and one GPU paying for both.
  Quickshell's crash handler leaves `__QUICKSHELL_CRASH_INFO_FD` in the
  environment of an instance that has crashed once, naming an inherited memfd
  (dup'd without CLOEXEC upstream) that records the config it came back from, and
  `checkCrashRelaunch` reads that variable before it parses a single argument. So
  `qs -c ryowalls` launched from the desktop ignored `-c ryowalls` and relaunched
  `shell/shell.qml`: `qs list --all` showed the process started as `qs -c
  ryowalls` running `Config path: .../shell/shell.qml`, while the same command
  from a clean environment loaded ryowalls correctly.
  Every launch that can end up running Quickshell now goes through the new `Spawn`
  singleton, which unsets the handle for the child, and `ryoku-shell` clears it
  from its own environment at startup so the `qs` calls it makes (the Hub, the
  surfaces, the ipc clients) are clean without any call site remembering.
  `services/AppLaunch.qml` stops using `DesktopEntry.execute()` for this reason:
  it hands the child the desktop's whole environment and takes no argument that
  could trim it.
- **The shell stops analysing silence.** Idle, with nothing playing, the shell sat
  at 16.2% of a core and Hyprland at 6.8%, with two cava processes seven and four
  hours old. A surface that is never done being damaged keeps the compositor awake
  with it, and at 240 Hz the entire frame budget is 4.1 ms, so dragging a window
  is what visibly loses: a 240 Hz panel that felt like 30-50 Hz. Three separate
  faults, each sufficient alone:
  - **Bindings destroyed by assignment.** `cavaProc.running = true` from a restart
    timer (once in `AudioBars`, four times in `Spectrum`) replaces the declarative
    binding to the gate. From the first restart onward `running` followed nothing:
    not playback, not the pill policy, not Power Saver, not Game Mode. Restarts
    are a backoff window now, so the binding is never taken away.
  - **"WhenIdle" that never meant it.** `freezeVisualizerWhenIdle` and
    `freezePillWhenIdle` were folded in as plain always-off switches, so the only
    choices were analyse silence forever (the default, and what shipped) or never
    analyse at all. Silence is the gate now, unconditionally; the hard tiers
    (Saver, lowPowerMode, Game Mode) still win mid-track.
  - **A second analyser with no policy.** `Spectrum` drove its own cava off
    surface visibility alone, ignoring the visualiser freeze switch, Saver,
    lowPowerMode and Game Mode, and ran beside the pill's whenever the surface
    existed. It mirrors `AudioBars` now, including flattening levels when analysis
    stops: the settle timer only runs while analysing, so stale peaks kept
    `Motion` reporting "sounding" and the picture animating after the music ended.
  Measured from a fresh session with nothing playing: shell 16.2% to 1.0%,
  Hyprland 6.8% to 5.4%, cava 2 to 0. Verified against a real MPRIS source that
  both analysers still spawn, the spectrum flows, and both exit when it stops.
- **The ambient particle stream is the power profile's call again.** It was ambient
  decor by design, and the design predates anyone measuring what continuous canvas
  repaint costs the compositor. Freezing it on any silence stopped it on
  Performance and Balanced too, which read as the bar being broken. Silence now
  freezes it only where the profile says so: Saver, lowPowerMode and Game Mode
  refuse it, Balanced and Performance let it drift, and the module's own pacing
  decides how fast. The analyser is a separate question with a separate answer:
  there is nothing to spectrum-analyse in silence, so cava stops on every profile.
  A coarse floor on the idle repaint was tried in between and reverted. About 7fps
  reads as steppy rather than as ambient drift, which is a worse failure than the
  cost it was meant to save, and it bought no saving that survived measurement.
  Numbers here are deliberately loose, because the obvious method does not measure
  well: comparing by switching power profiles has a noise floor around 5 points on
  this hardware, since the switch itself churns blur, shadows and a Hyprland
  reload. Performance and Balanced take the identical path and still read 8.9%
  against 14.3%. What holds across every run is the direction and rough size,
  silent desktop: drift refused 1-3%, drift allowed 8-14%. A single repaint costs
  ~11 ms by itself, a full canvas clear plus a full-width texture upload, so the
  fix that would actually pay is making the frame cheap rather than rare.
- **The system-stats panel stops waking a sleeping discrete GPU.** Its 1.5s poll
  ran `nvidia-smi` unconditionally, and that drags a runtime-suspended card back
  out of D3 (about 10 W on a hybrid laptop), so an open panel pinned the dGPU
  awake and quietly cancelled the saving. It now reads the driver's
  `power/runtime_status` first and reports no GPU while the card sleeps, landing on
  the same rest-at-zero path as a machine with no NVIDIA card. The bar's GPU
  telemetry already did this; `StatsFeed` was missing it
  (`services/StatsFeed.qml`).
- **The bar-gap animation stops burning a CPU core when nothing is moving.** Only
  mode 7 (reactor) self-paced; every other `barAnim` mode drove its `Canvas` at a
  fixed 30fps (modes 1-4) or 60fps (modes 5-6) forever, even while its picture sat
  nearly still. The per-frame full-width `clearRect` plus canvas texture upload
  dominate the cost, so an idle field cost as much as an active one - mode 3 (Bolt)
  alone ran ~40% of a qs core (~half a core with the compositor) and lifted
  package temperature ~17 C. The pacing mode 7 already used is now shared by every
  mode through one `canvas.paintTick` the paint sets from what the frame actually
  drew: full rate while something moves fast, a slow ambient rate while only a
  faint crawl, swell or fade remains, and a coarse watch rate while a gap is dark -
  re-armed to full a lead ahead of the next burst so no onset is clipped. Bolt,
  whose charged field only drifts and fades (no positional motion), drops from
  ~40% to ~9.5% qs CPU; Surge halves (~18% to ~8%); off, reactor and quotes are
  unchanged, and the always-moving Stream marquee only sheds frames when the bar
  has no gaps (`modules/bar/barstyles/qsbar/modules/ParticleStream.qml`).
- **Power Saver now actually silences the pill's spectrum analyser.** `Perf`
  exported a `pillFrozen` policy (set by `lowPowerMode` or the Power Saver
  profile) and its header claimed the shell obeyed it, but nothing read the
  switch: `AudioBars` gated the cava analyser on the owner refcount alone, so any
  visible music widget or card held a 40-band/30fps cava process open and burning
  ~1.5% CPU even in Power Saver. The analyser now runs only while a surface claims
  it and the policy permits a live feed; when frozen it drops cava and its restart
  and settle timers, and the bars fall to their rest slivers through the same
  reset the refcount path uses, rather than freezing on the last peak
  (`services/AudioBars.qml`).
- **The bar stopped making Hyprland look like it had a broken config.** qsbar
  worked out whether the live Hyprland config is Lua or classic hyprlang by
  dispatching a deliberately malformed token (`hl.dsp`) and reading the error
  back. Hyprland files that Lua error in the very buffer `hyprctl configerrors`
  reports, so every bar start left the session looking like it was rejecting its
  config until the next reload, and `ryoku doctor` dutifully warned about it. The
  probe now sends the Lua form it actually wants to use, focusing the workspace
  already focused (`hl.dsp.focus({ workspace = "e+0" })`, so nothing moves): Lua
  answers ok and files nothing, classic rejects an unknown dispatcher and the bar
  falls back to `workspace N` as before
  (`modules/bar/barstyles/qsbar/Theme.qml`).
- **A surface whose output was rebuilt no longer comes back inert.** Per-monitor
  state was looked up by ShellScreen object identity while the sibling lookup used
  the output name, and an output that is disabled and re-enabled (a lid close with
  an external attached, a modeset) returns as a new object under the same name. The
  identity lookup then resolved to nothing exactly while a surface was being rebuilt
  for it, and every binding reading that slice kept its stale value. Both lookups go
  through one name-keyed rule now (`services/lib/screens.js`, `services/ShellState.qml`).
- **The bar stops giving up on its own window.** A closed layer window was retried
  three times and then abandoned, leaving the bar dead for the rest of the session
  with only a hand-typed `ryoku reload` to bring it back; the same path also bailed
  outright when the screen had no geometry yet. It now waits for the screen and
  keeps retrying on a backoff that caps, so a window needing a moment returns on its
  own (`modules/bar/barstyles/qsbar/VariantRoot.qml`).
- **The wallpaper switcher stops throwing while its output goes away.** `isFocused`
  read `screen.name` unguarded on a screen that is null mid-teardown, and it feeds
  the surface's keyboard focus, so the failed binding left the previous value
  standing on an overlay that spans the display
  (`modules/wallpaper/switcher/Switcher.qml`).
- **The low-battery chime no longer fires while the battery is fine.** `watchPowerSounds`
  scanned every `/sys/class/power_supply` entry and let any `type=Battery` device
  overwrite the reading, so a depleted, discharging peripheral (a `scope=Device`
  mouse, keyboard or headset) stood in for the laptop's own percent and the critical
  chime played on a loop while the real battery sat at ~70%. The reader skips
  `scope=Device` supplies now and keys off the system battery alone; the threshold
  and its repeat are untouched (`ipc/powersounds.go`).
- **Terminal apps start from the launcher again.** Quickshell parses `Terminal=true`
  into `runInTerminal` but spawns no terminal for it, and every launch path called
  `execute()` regardless, so a TUI got no controlling tty and exited on the spot
  with no window and no error: btop, yazi, nvim, vim and micro all ship in the base
  set and none of them could be started. A new `services/AppLaunch.qml` is the one
  place an XDG entry is launched, handing the argv to `ryoku-app terminal --` when
  the entry asks for a terminal, and the launcher, its desktop actions, the dock
  and the okshell variant all go through it
  (`modules/launcher/shared/providers/apps/Apps.qml`, `services/Dock.qml`,
  `modules/launcher/variants/okshell/Main.qml`).
- **Ryoku Settings stops opening for the rest of the session.** The Hub is spawned
  under `flock /tmp/ryoku-hub.lock`, but without `-o` the Hub inherited the locked
  descriptor and passed it to everything it spawned, so one detached grandchild
  (Ryostore from Browse rices, a kitty, an `xdg-open`) held the lock after the Hub
  itself was gone. Every later open then failed the lock and threw the failure
  away, which is why no keybind, menu entry or gear button did anything until a
  reboot. `flock -n -o` keeps the lock with flock, where it dies with the Hub
  (`ipc/control.go`).
- **`deploy.sh` no longer restarts into a black screen.** A renderer that cannot
  load (an AUR quickshell built against another Qt) turned a deploy into a dead
  desktop with no way back, which is what a plugin developer hit. Deploy runs
  `qs --version` first: if the renderer will not start it prints the loader error
  and the command that fixes it, and leaves the running desktop alone.
- **A surface that dies on start says why.** The supervised Quickshell's stderr
  went nowhere, so a failure to load was invisible and `ryoku reload` answered ok
  while the surface died on the same error a moment later. Its stderr is kept at
  `~/.local/state/ryoku/surfaces/<name>.log`, a death within three seconds is
  logged with its last line, and `reload` waits for the surface to come back and
  reports that line instead of ok (`ipc/daemon.go`).
- **`Ryoku.Blobs` is rebuilt when Qt changes.** The QML module was built once and
  left, so a Qt update turned it into a module that cannot load, taking the
  surface down with it. `deploy.sh` stamps it with the Qt it built against and
  rebuilds when that changes, the way the Hyprland plugins are stamped against
  the compositor.
- **The now-playing sheet no longer strobes between lyrics and the visualizer.**
  Two causes: the player pick had no stickiness, so a second player (a browser
  tab, a game bleep) could steal it and reload the track mid-song, and the side
  area flipped to the visualizer on any transient gap while lyrics were still
  loading. The pick is now sticky (it keeps the sounding player), and the
  lyrics/visualizer switch has hysteresis, so the visualizer only takes over once
  a track has settled with no lyrics (`services/Media.qml`,
  `modules/desktop/music/MusicWidget.qml`).
- **The desktop no longer ends up drawn twice.** A shell surface left over from a
  daemon that was killed rather than asked to quit kept rendering, and the
  replacement daemon drew a whole second desktop on top of it: two bars, two
  wallpapers, double the memory, for the rest of the session. Quickshell allows
  two instances of one config, so nothing else refused it, and the old reap could
  not clear it: it matched only the argv form the running daemon happened to use
  (a packaged `-c shell` never recognised a checkout's `-p .../quickshell/shell`),
  it signalled without waiting, and it ran once per daemon rather than before
  each start, so a leftover that ignored SIGTERM (a wedged Qt process, which is
  what a busy machine launching an app produces) survived forever. The reap now
  matches either selector form and either binary name, waits for the process to
  actually go and SIGKILLs what will not, and runs before every surface start;
  `shutdown` waits for its children instead of signalling and exiting, so a
  restart cannot hand a live surface to the next daemon; and the daemon holds an
  exclusive lock beside its socket, so a cleaned runtime dir can no longer let two
  daemons supervise two desktops (`ipc/daemon.go`).
- **The QS Bar gap animation no longer strands a frozen frame in Power Saver.**
  Reduce-motion (Power Saver) froze the reactor/stream canvas to its last frame;
  a shell reload in that state re-created the canvas, painted one transitional
  frame, then froze it, stranding a half-drawn wave over the bar. The gap
  animation now turns off entirely under reduce-motion, so there is no frozen
  frame to strand, and it turns back on when Balanced or Performance is active
  (`modules/bar/barstyles/qsbar/modules/ReactorLayer.qml`).
- **The QS Bar pacman workspaces no longer smear in Power Saver.** The pacman
  `travel` animation (the runner that chomps between cells) ran on every
  workspace switch regardless of the reduce-motion policy Power Saver sets,
  unlike every other shell animation. With the compositor throttled under Saver,
  a switch could strand the runner and its eat state until an unrelated relayout
  (toggling the power profile cleared it by hand). It now snaps instantly under
  reduce-motion and resets any in-flight travel the moment Saver engages, so the
  runner can never be stranded
  (`modules/bar/barstyles/qsbar/modules/WorkspaceWidget.qml`).

### Added
- **ryoshot pins a shot to the desktop.** Ctrl+P (or the toolbar pin) renders the
  capture, drops it in `$XDG_RUNTIME_DIR/ryoku/pins/` and hands it to `ryopin`, a
  new on-demand Quickshell surface that shows it as a floating always-on-top card
  on every workspace. ryoshot then exits, so the pin outlives it. Drag the card to
  move it, scroll to resize it within a third of the screen width and half its
  height, and hover it for edit (reopens the PNG in ryoshot), copy, copy path and
  close. One host process holds every pin: a later pin wakes the running host
  through a poke file rather than starting a second one, and the host quits when
  its last pin closes, so pins cost nothing while none exist
  (`quickshell/ryopin/`, `quickshell/ryoshot/shell.qml`).
- **ryoshot redacts instead of pixelating.** The pixelate tool became **Redact**
  (`d`). A downscale keeps the source's spatial structure and can be read back;
  the mosaic now samples the region's six dominant colours and paints fixed
  blocks in a seeded pseudo-random order, so the output carries no information
  about what was under it. Press `d` again for a solid block instead. The blocks
  stay solid until the palette is sampled, so the source is never briefly legible
  (`quickshell/ryoshot/EffectLayer.qml`, `lib/redact.js`).
- **ryoshot gains a spotlight, an OCR grab and shift constraints.** Spotlight
  (`s`) dims the rest of the shot and magnifies its lens, cycling ellipse,
  rectangle and rounded rectangle on repeat presses; the wheel zooms a selected
  lens between 1x and 4x. Copy text (`g`) drags a region and runs it through
  `ryoku-cmd-ocr`, the same OCR path as Super+D, so a blur or redaction placed
  over text is honoured and the text under it cannot be recovered. Holding Shift
  while drawing makes rectangles, ellipses and spotlights square and snaps lines
  and arrows to 45 degrees (`lib/constrain.js`).
- **The captured region can be recropped after the fact.** Eight grips (four
  corners, four edges) sit on the region through the whole editing phase, each
  with the matching resize cursor, anchoring the opposite side and refusing to
  invert. On a selection spanning two monitors each edge grip is drawn once, by
  the head that actually contains it (`quickshell/ryoshot/ResizeHandles.qml`,
  `lib/hittest.js`).
- **Every ryoshot tool has a key, and remembers how it was left.** One tool list
  now drives the toolbar, the tooltips and the key handler, so they cannot drift:
  `v r o l a p h n t b d s z g`. Colour, width and fill are stored per tool in
  `~/.config/ryoku/ryoshot.json` and restored on the next launch, the wheel
  resizes the live stroke or text while drawing, `[` and `]` step the width,
  `1` to `8` pick a swatch, `f` toggles fill, and `?` opens a card listing the
  lot. A colour popover adds an HSV square, a hex field and an eyedropper that
  samples the shot itself; Ctrl+P pins, Enter copies and saves
  (`quickshell/ryoshot/`).
- **ryoshot settings persist.** Blur radius, mosaic block, zoom factor, copy on
  save and a save folder join the existing key rebind in the settings panel, all
  written to `~/.config/ryoku/ryoshot.json` (`quickshell/ryoshot/SettingsPanel.qml`,
  `Singletons/Config.qml`).
- **The volume panel can boost past 100% for quiet hardware.** The bar's audio
  controls capped at 100% (0 dB), so a machine that is simply quiet at unity had
  no way to get louder from the shell. A **BOOST ABOVE 100%** toggle in the
  volume panel lifts the ceiling to 150% (about +10.5 dB); off by default, so
  nothing over-drives unless asked. The pill wheel and the Volume-Up key both
  honour it (`Config.qsbar.audioBoost` in `shell.json`), so raising volume by
  key also boosts when it is on and stays capped at 100% when it is off
  (`modules/bar/barstyles/qsbar/panels/VolumePanel.qml`,
  `modules/bar/barstyles/qsbar/modules/AudioWidget.qml`,
  `hyprland/modules/binds.lua`).
- **qsbar's two bar variants merge into one.** The V1 (split-pill) and V2
  (continuous-surface) bars were separate engines swapped at runtime by a
  variant host, so the shell carried both trees plus a state file recording the
  live choice. They are now a single bar: `variants/V2/` was promoted up, the
  runtime variant switch (`core/VariantHost.qml` and `core/StateService.qml`)
  and the active-variant state file were removed, and there is one
  `VariantRoot`, one `Theme`, and one `BarSlot`. The bar form is now a single
  `barShellStyle` setting: `"islands"` (the split-pill form that replaced the
  V1 engine), `"full"`, `"fit"`, `"dock"`, or `"notch"`, set on the qsbar
  `Theme` and persisted to `shell.json`; the IPC `variant` (activate) and
  `lifecycle.version` targets are gone (`lifecycle.ready()` stays)
  (`modules/bar/barstyles/qsbar/`).
- **The Tools download section gets a cobalt engine switch.** Download silently
  probed a non-existent cobalt at `localhost:9000` and fell back to yt-dlp,
  whose TikTok extractor is broken upstream, so TikTok links failed. A new
  "Cobalt engine (Docker)" switch runs a local cobalt container
  (`ghcr.io/imputnet/cobalt:11`, loopback-only) on demand: off = yt-dlp only,
  on = downloads route through cobalt with yt-dlp still catching whatever it
  declines. Docker is detected rather than force-installed, so the switch is
  disabled with an install hint when it is missing and shows a
  starting/resource loader on first launch. State reconciles to the real
  container state on shell start, and the supported-services bubble reflects
  the active engine.
- **The bar clock stops waking the CPU every second.** `ClockWidget` (both bar
  variants) shows only `HH:mm` but drove a 1s `Timer`, waking the CPU 60x a minute
  on an always-visible surface and blocking deep CPU sleep states. It now reads
  Quickshell's `SystemClock` at minute precision (like `RailClock` already does),
  so it ticks once a minute. Identical display, far fewer idle wakeups (a battery
  win). The desktop analog face keeps its per-second tick for the sweeping second
  hand (`qsbar/modules/ClockWidget.qml` and its V2 variant).
- **Power Saver drops the desktop glass blur.** The frosted-glass backdrop behind
  desktop widgets ran a `blurMax: 64` `MultiEffect` pass unconditionally, unlike the
  launcher and visualiser blurs that already gate on the derived switches. The
  desktop `Performance` forwarder now exposes `blurDisabled`, and `WidgetGlass`
  gates its blur on it, so Power Saver (or lowPowerMode) drops the pass and its blur
  buffers, leaving a flat dimmed plate. Completes the saver blur policy across the
  compositor, launcher, visualiser, and desktop layers
  (`modules/desktop/{WidgetGlass,Singletons/Performance}.qml`).
- **Power Saver reclaims resident-surface RAM.** The daemon's idle-unload workers
  (the launcher/overview palettes, the audio visualiser, and the covered-desktop
  widget layer) now unload under the Power Saver profile even when the user turned
  the per-surface `unload*` toggles off, matching how the QML side already forces
  its idle freezes under Saver. Someone who keeps surfaces warm for speed still
  gets a one-switch RAM reclaim by choosing Saver, and Balanced/Performance leave
  the toggles untouched (`ipc/{audiowatch,idlewatch,widgetwatch}.go` via the shared
  `saverActive`).
- **Resident panels drop their off-screen list delegates.** The Arch updater and
  notification panels are always-resident `PanelWindow`s whose lists are fed by
  background polls (the update badge, the notification badge), so their `Repeater`s
  held a QML delegate for every package and notification even while the panel was
  closed. Each list's model now yields its rows only while the panel is open
  (gated on `panel.visible`, which spans the close animation, so the badges and the
  close transition are unaffected), freeing the row delegates the rest of the time
  (`qsbar/panels/{ArchUpdaterPanel,NotificationPanel}.qml` and their V2 variants).
- **Power Saver freezes the bar stream animation.** The bar-gap particle stream
  (`barAnim` 1-6, and 1/stream is the default) drove a threaded `Canvas` at
  30-60fps whenever the gap was on screen, with a continuous cava (PipeWire FFT)
  claim, and never backed off, its own code noting the tick machinery costs
  ~23% CPU. It now reads `Perf`: reduce-motion (its toggle, lowPowerMode, or the
  Power Saver profile) freezes the canvas to its last frame and releases cava, and
  on battery the repaint rate halves via `Perf.pollFactor`. The default look on AC
  is unchanged (`modules/bar/barstyles/qsbar/modules/ParticleStream.qml`).
- The V2 bar's AI-usage poll now backs off on battery and Power Saver like V1: its
  interval reads `Perf.pollFactor`, so the 30s subprocess sampler (claude/codex/
  opencode usage) halves while discharging. Completes poll-backoff parity across
  both bar variants (`variants/V2/Theme.qml`).
- **Power Saver pauses the video wallpaper.** The live-wallpaper gate stops the
  video decode while the Power Saver profile is active (with Follow the power
  profile on), not just under a fullscreen window. The still frame stays on
  screen, so the desktop looks the same while the decode drain is gone; the
  fullscreen/saver decision is a pure, unit-tested `liveShouldStop`
  (`ipc/livewatch.go` + test).
- **Auto power saver on battery.** A new opt-in (Hub -> System -> Performance)
  has the ryoku-shell daemon switch to the Power Saver profile when you unplug and
  restore your profile when you plug back in, through power-profiles-daemon. It
  acts once per battery episode, so a manual profile change while unplugged is left
  alone, and a machine with no power-profiles-daemon or no battery is unaffected.
  The switch rides the normal PowerProfiles stream, so Follow the power profile
  then lightens the shell too. The AC/battery transition logic is a pure,
  unit-tested step (`ipc/autoprofile.go` + test, `ipc/daemon.go`,
  `ipc/powerprofiles.go`, Hub `pages/PerformancePage.qml`).
- **Power Saver reduces motion in the launcher, overview and wallpaper too.**
  Their `Motion` singletons take `reduce` from `shell.services.Perf` now (like the
  shell's shared Motion), so the power profile collapses their transitions to an
  instant cut and each drops its own performance.json watcher
  (`modules/{launcher/shared,overview,wallpaper}/Singletons/Motion.qml`).
- **Power Saver strips compositor blur and shadow too.** The power-profile policy
  now reaches the heaviest present-time GPU cost. When Power Saver is active (and
  "Follow the power profile" is on) the shell writes a flag to ~/.cache/ryoku and
  reloads Hyprland, and a new `hyprland/modules/perf_saver.lua`, loaded after the
  Hub's settings.lua so the profile wins over its decoration tweaks (and before
  user.lua so a hand-written file still wins), drops `decoration.blur` and
  `decoration.shadow`. Balanced and Performance restore them
  (`shell/quickshell/shell/shell.qml`, `hyprland/modules/perf_saver.lua`,
  `hyprland/hyprland.lua`).
- **Power profiles drive the shell, and it eases off on battery.** A new
  `shell.services.Perf` singleton is the one reader of `performance.json`; it
  folds the file with the active power profile and the battery state, so every
  surface reads one set of effective switches instead of watching the file itself.
  With the new **Follow the power profile** switch (Hub -> System -> Performance,
  on by default) Power Saver reduces motion, drops blur and shadows and halves
  vector-layer antialiasing (`layer.samples` 8 -> 2), the same trade the Low power
  mode master makes; Balanced and Performance leave your explicit switches
  untouched, so the default profile never overrides a choice. Independently, while
  the laptop is discharging every background stat poller (CPU, memory, GPU,
  thermals, storage, AI usage, voice, the 45 ms mic meter) samples at half rate,
  and the qsbar GPU poll now reads the NVIDIA dGPU `runtime_status` first and skips
  `nvidia-smi` entirely while the card is runtime-suspended, so a bar GPU widget no
  longer wakes the discrete GPU and burns ~10 W at idle. `Motion` and the desktop,
  launcher and visualiser `Performance` singletons now forward to `Perf`
  (`services/Perf.qml`, `services/Motion.qml`, `services/qmldir`,
  `modules/{desktop,launcher,visualizer}/Singletons/Performance.qml`,
  `modules/bar/barstyles/qsbar/{Theme,panels/CpuPanel}.qml` and its
  `variants/V2/{Theme,panels/VolumePanel,modules/AiBarInset,modules/AiPanelSurface,modules/WorkspaceWidget}.qml`,
  Hub `pages/PerformancePage.qml`).
- **A system font you can change without a logout.** The interface font is a
  live setting now (Hub -> Global -> System font). The shell reads it through
  `Theme.fontPrimary`, and the daemon mirrors it to the toolkits: GTK via
  `gsettings font-name` (running apps re-read at once) and Qt via the qt6ct
  general font (picked up on next launch), applied on the change and again on
  startup. Empty keeps the shipped Space Grotesk; the old hardcoded autostart
  font line is gone, so the daemon owns it (`services/Config.qml`,
  `services/Theme.qml`, `ipc/matugen.go`, `ipc/settings.go`,
  `hyprland/modules/autostart.lua`).
- **Regional formats, separate from the UI language.** A new Region control in
  the Hub (Global) sets a formats locale that the shell uses for
  dates, weekday/month names and the calendar, while the interface language is
  left untouched -- so a Brazilian (or any) desktop can run an English UI and
  still read `dom. 9`, `dd/mm/yyyy` and localized month names. It is a plain
  `formatLocale` passthrough key in `shell.json`; empty follows the system
  locale. The bar clock and its date, the desktop clock faces, the calendar, and
  the quick-settings clock all honour it live (they previously hardcoded English
  names / US date order). Shared date formatting moved into a locale-aware
  `dateParts(date, loc)` with a unit test (`services/Config.qml`,
  `modules/desktop/clock/lib/clock.js` + `clock.test.mjs`,
  `modules/desktop/clock/Date*.qml`, `modules/desktop/calendar/Calendar*.qml`,
  `modules/bar/barstyles/qsbar/**/{BarSlot,modules/ClockWidget}.qml`,
  `modules/bar/framebars/menus/MenuClockCard.qml`; Hub `Hub.qml` +
  `schema/DesktopPage.js`).
- **Agent holds a multi-turn Rashin conversation.** Replies stream as
  selectable Markdown with copyable code, images can be attached or produced,
  and the composer grows with its text. `ryoku-rashin chat` bridges the
  persistent Agent session over a line protocol, so follow-ups keep context,
  New Chat starts another session, and closing or reloading the shell does not
  lose the in-flight turn (`services/Needle.qml`,
  `rashin/backend/chatcli.go`).
- **Browse and resume Agent conversations from the bar.** Its history drawer
  lists every stored Agent session, newest first, plus New Chat. Picking one
  loads it into the same transcript shown by the console Agent sheet
  (`rashin/backend/chatcli.go`, `rashin/backend/acp.go`,
  `services/Needle.qml`, `modules/ask/AskSurface.qml`).
- **Agent answers as the Needle, not a generic harness.** The daemon adds the
  machine identity to the first turn of the persistent Agent session. Chat
  stays plain, and read-only Ask gets its own private preamble
  (`rashin/backend/ws.go`, `rashin/backend/lane.go`).
- **The chat shows the agent working.** While the needle answers, a live
  activity log streams above the text: every tool the agent runs (read, search,
  edit, run a command, ...) as an icon and title with a status that flips to a
  check when it finishes, and the agent's reasoning as it thinks. Each finished
  answer also carries a RETRY (re-ask in place) and COPY row
  (`rashin/backend/chatcli.go`, `services/Needle.qml`,
  `modules/bar/panel/PanelChat.qml`).
- **A slash-command and skills palette in the chat.** Type `/` and the
  session's commands float above the input (`/tools`, `/context`, `/compress`,
  `/steer`, `/model`, `/reset`, ...); type more and every installed hermes
  skill (`/humanizer`, `/architecture-diagram`, `/systematic-debugging`, ...)
  joins the list, each invokable as a slash command. Arrows move (the list
  scrolls), Tab or Enter
  completes, Esc dismisses, and Enter runs it in the session. New
  `ryoku-rashin chat --commands` and `--skills` fetch the lists
  (`rashin/backend/chatcli.go`, `modules/bar/panel/PanelChat.qml`).
- **The Agent can query Prowl's code index.** When the external Prowl tool and
  an indexed checkout are available, its MCP service gives the harness cited
  answers for definitions, callers, and blast radius. Without Prowl the
  session opens unchanged (`rashin/backend/acp.go`,
  `rashin/backend/prowl.go`).
- **Pick one model per harness from any Rashin surface.** The daemon saves the
  explicit pick and reapplies it to Agent, Chat, new and loaded sessions,
  respawns, and private Ask sessions. Every surface shows the same choice;
  when unavailable it stays saved while the live session uses its current
  model (`rashin/backend/modelpick.go`, `rashin/backend/acp.go`,
  `services/Needle.qml`).

### Fixed
- **The all-in-one desktop widget follows the theme and trims its wide divider.**
  The tall AIO face drew its day number, month, clock, weekday, spectrum and
  stars in fixed blue-greys, so it never tracked the active scheme or the
  wallpaper. Its colours now resolve through the desktop palette
  (`Theme.accentOn` for the day number and spectrum, `Theme.inkOn` and
  `inkDimOn` for the text), so the face retints live with the wallpaper and with
  every named scheme. The wide face's diagonal divider ran from y20 down to y330
  and cut through the big weekday; it now ends at the weekday's top edge
  (`modules/desktop/aio/AioWidget.qml`).
- **A ryoshot launch that cannot draw no longer eats the screenshot key.** If the
  compositor or driver refuses a graphics context for the layer surface, Qt logs
  it but QML never hears, so the process sat in its event loop forever holding
  `/tmp/ryoshot.lock` and every later Print press was a silent no-op. A frame
  watchdog now quits the launch when nothing has painted 15s in, releasing the
  lock, and says so in a notification. `ryopin` carries the same watchdog
  (`quickshell/ryoshot/shell.qml`, `quickshell/ryopin/shell.qml`).
- **A monitor that never yields a screencopy frame falls back to grim.** The
  frozen-frame poll gave up in silence after three seconds and left a surface
  that was alive but blank. It now captures that output with `grim` and carries
  on with the rest of the flow. `RYOSHOT_FORCE_FALLBACK=1` exercises the path
  (`quickshell/ryoshot/Overlay.qml`).
- **Blur, pixelate and zoom no longer freeze on the pixels they were drawn over.**
  Their samplers grab once, and moving or resizing the annotation never asked for
  a fresh grab, so the effect kept showing the region it was first placed on. The
  sampled rect now reschedules its grab when it moves
  (`quickshell/ryoshot/EffectLayer.qml`).
- **ryoshot follows the desktop palette.** Every colour, font and duration in the
  surface, the annotation chrome and the Beautify editor came from literals, so
  the one surface on the desktop that did not retint with the wallpaper was the
  one users look at most closely. They all resolve from
  `Ryoku.Ui.Singletons.Tokens` now through a local `Theme` singleton; the only
  literals left are the fixed annotation inks, which must stay recognisable
  whatever the palette is, and the solid redaction block, which must not shift
  after the user has checked it (`quickshell/ryoshot/Singletons/Theme.qml`).
- **The islands bar honours the corner and gap-animation settings.** Merging the
  two variants left the split-pill `"islands"` form reading a fixed
  `islandRadius`, so the control center and Bar Studio "Corners" control (which
  writes `barCornerRadius`) never reshaped the pills, and the reactor gap-stream
  measured its channels from the widget-row edges instead of the pills, so the
  stream drew over each pill's rounded corners. The island pill radius now
  follows `barCornerRadius` (square, soft or round, applied live from both
  surfaces), and the reactor insets its gap channels by the pill padding so the
  stream stays strictly in the desktop gaps between pills for every animation
  mode (`modules/bar/barstyles/qsbar/BarSlot.qml`, `Theme.qml`,
  `modules/bar/barstyles/qsbar/modules/ReactorLayer.qml`).
- **The sidebar chat no longer goes dark when KSyntaxHighlighting is absent.**
  The code-block highlighter imported `org.kde.syntaxhighlighting` at the top
  of the chat panel, so a machine without the `syntax-highlighting` module
  failed the whole panel and the chat showed nothing. The highlighter now
  loads through a `Loader` (`components/CodeHighlight.qml`); a missing module
  degrades to plain, readable code blocks instead of a dead chat. The fix
  reaches existing installs the moment `materialize` lays the updated QML, with
  no package dependency required (`modules/bar/panel/PanelChat.qml`).
- **Chat answers keep their line breaks.** Markdown collapses single newlines,
  so a line-structured reply (a `/tools` list, terse notes) rendered as one
  run-on paragraph. Both chat surfaces now preserve non-blank newlines as hard
  breaks, so structured output reads line by line; blank-line paragraphs and
  fenced code are untouched, and vault docs stay soft-wrapped
  (`modules/bar/panel/PanelChat.qml`, `rashin/backend/web/js/markdown.js`,
  `rashin/backend/web/js/chat.js`).
- **Tools downloads that share a title no longer vanish after "done".** With no
  cobalt instance reachable, the yt-dlp fallback wrote directly under the title;
  distinct videos with the same generated title collided, so yt-dlp skipped
  every one after the first as "already downloaded" and exited successfully.
  The fallback now downloads into a private temporary directory and moves each
  result through the same destination disambiguator as cobalt, so a collision
  lands as "name (1)" instead of being dropped. Its stdin is tied to `/dev/null`
  so an ffmpeg merge cannot stall on an inherited pipe.
- **The Tools download queue detects a no-op and offers a retry.** A row only
  reads "done" when the worker actually emits a saved file; a run that exits
  cleanly without saving anything (a skipped duplicate, a picker that fetched
  nothing) now shows a red failure with the reason instead of a false success.
  Finished rows carry a dismiss (x); failed rows also carry a retry that re-runs
  the same link in place, and the progress bar hides once a row settles.
- **The dashboard chat recovers from a dead session instead of locking up.**
  If the hermes session dies, the composer stays usable and the banner reads
  "offline, send to reconnect"; the next message respawns the session. The
  daemon now waits for a respawned session to finish initializing before it
  sends the prompt, so the first message after a respawn is not lost (a lost
  prompt failed on the empty session and killed it, dead-ending the chat)
  (`rashin/backend/acp.go`, `rashin/backend/web/js/chat.js`).
- **Chat image upload no longer fails on all but the tiniest images.** The chat
  WebSocket kept coder/websocket's 32 KiB default read limit, so a base64 image
  overran it and the send was dropped. The daemon now raises the limit, and the
  `chat` client downscales through ImageMagick before sending
  (`rashin/backend/server.go`, `rashin/backend/chatcli.go`).
- **A corrupt shell.json no longer wipes qsbar and the other look knobs.** The
  daemon reduced an existing-but-unparseable shell.json to defaults with no
  passthrough keys, then persisted that over the file on the next patch, so a
  transient or torn read (e.g. around an update) could permanently drop the bar
  style the user had. It now retries the read and backs the file up to
  `shell.json.corrupt` before falling back to defaults (`ipc/settings.go`).
- **qsbar Bar Studio settings survive a shell reload.** A control-center change
  wrote the local widget cache, but `applyStudioSettings` re-applies `Config.qsbar`
  over the live state on every reload and every qsbar change, while the persist
  step mirrored only `widgets` back to shell.json. So any other studio setting
  (bar accent, position, workspace and picker mode, launcher logo, AI tool, shell
  style, borders, gap animation) reset to its stale stored value on the next
  refresh. The persist now writes every key `applyStudioSettings` applies, from
  the live properties, so shell.json always matches the live bar and re-applying
  it is a no-op (`modules/bar/barstyles/qsbar/**/Theme.qml`).
- **The music widget shows the Spotify Canvas by default.** The desktop music
  widget's backdrop now defaults to the track's Spotify Canvas (was off), so the
  looping art plays automatically when Spotify is up and a Canvas exists and falls
  back to the album cover otherwise (`modules/desktop/Singletons/Config.qml`,
  `modules/desktop/music/MusicWidget.qml`).
- **The Bluetooth panel shows device details.** A connected device now has an
  info toggle that expands its battery, type, and address, read live from
  `Quickshell.Bluetooth` (`modules/bar/barstyles/qsbar/**/BluetoothPanel.qml`).
- **Changing the DNS provider works from a dev checkout.** The daemon prefers the
  installed `/usr/bin/ryoku-dns`, the polkit rule matches any `ryoku-dns` path,
  and `deploy.sh` installs the helper + rule so escalation works without a
  package build (`ipc/network.go`, `deploy.sh`).
- **The volume panel can select an input (microphone) device.** The qsbar volume
  panel listed output devices but the input section was a mute toggle only, so a
  mic or capture device could not be picked; it now shows an input-device switcher
  off the native `Audio.inputs`, mirroring the output one
  (`modules/bar/barstyles/qsbar/panels/VolumePanel.qml` and the V2 counterpart).
- **The "Open audio" button says when pavucontrol is missing.** It launched
  `pavucontrol` blind, so on a box without it the button did nothing; it now
  notifies instead (`.../qsbar/panels/VolumePanel.qml` and the V2 counterpart).
- **The Control Center's Quick page no longer leaves a tall empty area.** The card
  was locked to the taller Configure page's height; it now fits the active page's
  content (`.../qsbar/controlcenter/ControlCenter.qml`,
  `.../controlcenter/routes/QuickPage.qml`).
- **The system tray no longer shows closed or mislabelled apps.** The qsbar tray
  strip, panel and context menu read Quickshell's own StatusNotifier host, which
  kept dead items and wrong titles on this machine; they now read the ryoku-shell
  daemon's `Tray` service (the documented single host, already used by the frame
  bar), so closed apps drop promptly and icons and titles are correct. The
  context menu renders the daemon's dbusmenu tree in-shell with qsbar theming
  (`modules/bar/barstyles/qsbar/{modules/TrayWidget,panels/TrayPanel,panels/TrayMenu}.qml`,
  `.../qsbar/Theme.qml`, and the V2 counterparts).
- **The bar accent follows the wallpaper without a reload.** `colors.json` is
  rewritten on every palette change, but the qsbar palette was only re-read on a
  theme-name change or an explicit reload, so a follow-wallpaper swap left the
  accent stale until the whole shell reloaded. A watch on `colors.json` retints
  live (`modules/bar/barstyles/qsbar/Theme.qml` and the V2 counterpart).
- **Frame menus open against a bottom bar instead of clipping into it.** The
  shared frame menu host (Super+Escape quick settings and the rest) always
  dropped from the top edge, so on a bottom qsbar the menu ran down into the bar.
  It now folds to the bar's actual edge (`modules/bar/Frame.qml`,
  `modules/bar/FrameMenuManager.qml`).
- **The launcher pill's hover wave no longer hard-clips.** The wave was stroked
  edge to edge inside a rectangular clip, leaving a hard vertical seam; it now
  fades at both ends (`modules/bar/barstyles/qsbar/modules/LauncherWidget.qml`
  and the V2 counterpart).
- **The bar's audio controls are one native PipeWire path, not three racing
  tools.** The volume pill's mute and wheel, and the whole volume panel (output
  device switch, per-app mixer, microphone), now write straight to PipeWire
  through the shell's `Audio` singleton (`Quickshell.Services.Pipewire`) instead
  of a mix of `wpctl`, `pactl` and `pamixer`. The old split read the volume
  natively but wrote through those tools, and switched the default sink with a
  `wpctl set-default` plus `pactl set-default-sink` plus a manual `move-sink-input`
  loop that fought WirePlumber, so the readout and the hardware could disagree and
  switching outputs was flaky. One event-driven source of truth now
  (`modules/bar/barstyles/qsbar/modules/AudioWidget.qml`,
  `.../qsbar/panels/VolumePanel.qml`, and the V2 counterparts, on the shipped
  `services/Audio.qml`).
- **The volume panel's "Open audio" button works.** It launches `pavucontrol`,
  which Ryoku never shipped, so it silently did nothing; `pavucontrol` is a hard
  dependency now (see the release changelog).
- **The follow-the-wallpaper default now reaches every surface, not just the
  frame and bar.** The shipped colour default is the wallpaper, but five
  per-surface colour singletons still defaulted to the static brand palette when
  `theme.json` was absent, so a fresh box's desktop widgets, plugin tiles, audio
  visualiser and wallpaper switcher stayed monochrome while the frame and bar
  retinted. They now default on when the key is absent, matching
  `services/Config.qml` and the daemon, so an uncustomised box follows the
  wallpaper everywhere while an explicit Mono/Light/Dark pick still locks it off
  (`ui/Singletons/Tokens.qml`, `modules/desktop/Singletons/Scheme.qml`,
  `plugins/kit/Singletons/Scheme.qml`,
  `modules/visualizer/Singletons/Scheme.qml`, and
  `modules/wallpaper/switcher/Singletons/Config.qml`).
- **Bluetooth is reachable from the default bar.** The Bluetooth pill defaulted
  hidden (`modBluetooth: false`) and only ever rendered when that toggle was on,
  so a fresh install -- or any user whose widget cache had persisted it off -- had
  no entry point to the Bluetooth panel from the default (V1) bar and couldn't
  turn Bluetooth on, scan, or connect. The pill now auto-shows whenever a
  controller is present (mirroring how the network pill stays up on Wi-Fi),
  detected by extending the widget's `bluetoothctl show` poll to report adapter
  presence (NONE/OFF/ON); machines with no adapter keep a clean bar, and the
  poller keeps running while hidden so a dongle added later still surfaces the
  pill. The panel it opens (power toggle, timed scan, connect/disconnect) already
  works and is identical across V1/V2
  (`modules/bar/barstyles/qsbar/modules/BluetoothWidget.qml` and the V2
  counterpart under `.../qsbar/variants/V2/`).
- **Power-mode switching offers only the profiles the hardware supports.** The
  qsbar power panels hardcoded `power-saver`/`balanced`/`performance` and ran
  `powerprofilesctl set` blindly, so on hardware missing a profile the button did
  nothing and the widget snapped back to the active one (users saw "Balanced works,
  the others don't"). Both Theme roots now parse `powerprofilesctl list` into
  `powerProfileAvailable`; the panel renders, and the widget's right-click cycle
  steps through, only that set -- falling back to the standard three if the list
  can't be read, so nothing regresses (`modules/bar/barstyles/qsbar/Theme.qml`,
  `.../qsbar/panels/PowerProfilePanel.qml`,
  `.../qsbar/modules/PowerProfileWidget.qml`, and the V2 counterparts under
  `.../qsbar/variants/V2/`).

### Changed
- **Colours follow the wallpaper by default.** The shipped default colour source
  is the wallpaper now, not the static Mono palette: `services/Config.qml`
  (`followWallpaper`) and the daemon's `matchWallpaperOn` (`ipc/matugen.go`)
  default on when no `theme.json` is present, so a fresh install and any user who
  never locked a scheme get wallpaper-driven colours (Mono, Light and Dark stay a
  one-click pick). This matches Ryoku's wallpaper-driven identity.
- **The first-run welcome sets you up in a few taps.** The tour's "make it
  yours" step now wires the essentials it used to only point at: an interface
  scale slider (the fix for a first login that reads oversized), a bar picker
  (QS Bar or the Sumi rail), and per-widget toggles for the desktop clock,
  calendar, and music player, each writing the same `shell.json`/`widgets.json`
  the shell already reads live. The keybind cheat-sheet is corrected to the
  current chords, and the tour shows once more for anyone updating into beta 18
  (`quickshell/welcome/StepCustomize.qml`, `StepBasics.qml`, `Welcome.qml`, and
  the version gate in `hyprland/modules/autostart.lua`).
- **QS Bar gains a full Control Center.** The bar's compact 240px control card is
  replaced by a route-based Control Center, opened from the 力/RYOKU launcher: a
  QUICK page (bar variant/form cards, reload, and session actions) and a
  CONFIGURE page whose bezier connection-graph landing opens live editors for
  Bars (position, form Full/Fit/Dock/Notch, surface, accent, edit/restore
  layout), Appearance (per-widget visibility, colour, density), Logo,
  Workspaces, and Pickers, with CTRL-K predictive search and staged page motion.
  The V2 shell now runs the reactor/gap event layer that used to be V1-only, and
  every control mirrors into the Hub's Bar Studio through the `qsbar` shell.json
  map. Ported from Shibumi-Shell's control-center and interaction model; it wears
  QS Bar's own dark theme, not the paper-ink shell tokens
  (`modules/bar/barstyles/qsbar/controlcenter/`,
  `.../qsbar/variants/V2/modules/ReactorLayer.qml`,
  `hub/quickshell/pages/BarStudioPage.qml`).
- **Compress video and Install app open an in-shell file picker.** Picking files
  for Ask > Tools no longer spawns an external dialog that closes the shell
  surface. A paper-and-ink file browser opens inside Ask: navigate folders,
  select one or more files, and run. `ryoku-shell compress` and
  `ryoku-shell install` deep-link straight to the matching picker, which hands
  the chosen paths to the ffmpeg compressor or package installer. The external
  picker dependency and scripts' old pick mode are retired.
- **The desktop shell now runs as a single Quickshell instance.** The frame bar
  and its menus, the launcher, overview, board, wallpaper, visualiser, on-screen
  displays, notifications, capture, and the desktop widgets were seven separate
  `qs -c <config>` processes, each spawned on its keybind (~130 ms to launch and
  a +130-470 MB spike per open, climbing toward 1-2 GB as surfaces piled up).
  They now live in one `qs -c shell` instance under `quickshell/shell/`
  (`modules/` one directory per surface, `services/` the shared singletons,
  `components/` the shared primitives), driven by the `ryoku-shell` daemon
  through in-process Hyprland global shortcuts. Opening a surface is now a
  property flip (~2 ms, no spawn) and resident RAM holds a flat ~705 MB ceiling
  instead of a 614 MB rest that spiked toward 1-2 GB. The old per-surface
  configs (`pill` and the standalone surface trees) are retired.
- **Barstyle products load through a stable SDK API.** The consolidation retired
  the `pill.*` module namespace that third-party bar styles imported, so nacre
  and obi failed to load and fell back to the built-in sumi. Products now import
  `shell.services` (the shell's live singletons -- one shared notification
  server, never a second) and `shell.barkit` (the non-singleton primitives: icon
  and brand types, MusicBars, TrayMenu, NotificationCard, the Popout bases, and
  the audio and notification menus), both resolved through the Quickshell import
  path. See `docs/barstyles.md`; the ryoku-extras catalogue is migrated to it.

### Fixed
- **The bar no longer resets to the sumi rail after an update.** `Frame` loads
  the active bar style through a `Loader`, and a single `Loader.Error` called
  `BarProducts.fail(id)`, which recorded the style as failed for the rest of the
  session -- so any transient load hiccup on a fresh post-update start (a plugin
  `.so` swap, a cold-start import race) permanently dropped the configured qsbar
  style to the built-in sumi rail until a full clean restart. A built-in style
  ships with the shell and cannot be legitimately broken, so `fail()` now ignores
  built-ins and `Frame` retries the loader (up to ~8s) before degrading; a
  genuinely broken store-installed style still falls back as before
  (`quickshell/shell/services/BarProducts.qml`, `quickshell/shell/modules/bar/Frame.qml`).
- **The updates widget detects updates again.** The ported qsbar updater shelled
  out to upstream quickshell-dots scripts (`~/.local/bin/qs-arch-{update-check,
  security-gate,apply-update}.sh`) plus bare `checkupdates`, none of which Ryoku
  ships -- so it always read zero. Rewired the bar's `ArchUpdaterWidget` and the
  `UpdateWidget` dot to Ryoku's own seam, `ryoku status --json` (the same source
  the Hub and update island use: channel commits behind plus, when
  `checkupdates` is present, pending pacman packages). The per-package security
  gate (an upstream concept Ryoku has no script for) is retired -- applying is
  owned by the panel's Ryoku-updater backend (`ryoku update`), which the panel
  already prefers -- so the advisory gate is held benignly clean instead of
  erroring on a missing script
  (`quickshell/shell/modules/bar/barstyles/qsbar/modules/{ArchUpdaterWidget,UpdateWidget}.qml`,
  the V2 copies, and the `archGate` in both `Theme.qml`).
- **The updater panel's "Open Ryoku update" button works.** Two faults left it
  inert: the panel only appended the `update` subcommand for the `cli` backend
  mode, so the Ryoku-updater (`update` mode) launched the bare `ryoku` binary
  (usage, no-op); and the panel's terminal adapter (`qs-system-update.sh`)
  `%q`-joined the command into a single string, so kitty tried to exec a program
  literally named `ryoku update` and failed. The panel now appends `update` for
  either Ryoku-updater mode, and the adapter passes the command as separate args
  with `--hold`, so the button opens a terminal running `ryoku update`
  (`quickshell/shell/modules/bar/barstyles/qsbar/panels/ArchUpdaterPanel.qml` +
  the V2 copy, `.../qsbar/core/qs-system-update.sh`).
- **The AI-usage pill can show data again.** The pill reads
  `~/.cache/{claude,codex,opencode}-usage.json`, but the collectors that write
  them were never ported, so the caches never existed and the pill (which hides
  without a signal) stayed invisible. Ported the three collectors to
  `ryoku/shell/bin/` and added a `ryoku-ai-usage` systemd user timer (10-minute
  cadence) that refreshes the caches; each collector no-ops cleanly when its
  tool is absent. Shipped by both the dev deploy and the `ryoku-desktop` package
  (`ryoku/shell/bin/{claude,codex,opencode}-usage`,
  `ryoku/shell/systemd/user/ryoku-ai-usage.{service,timer}`). The pill itself
  stays off by default; enable it in Appearance / Bar Studio.
- **QS Bar settings no longer leak across variants.** The Control Center's Bars
  route and the Hub's Bar Studio showed V2-only controls (bar form
  full/fit/dock/notch, the separate bar and panel/tooltip borders) while V1 was
  active and never surfaced V1's own island style (border, frost, shadow), and
  the workspace-marker picker offered only V1's three styles under both. Each
  surface now gates on the active variant: V1 shows its STYLE section and the
  full gap-animation set (including the `·2` presets), V2 shows the shell forms
  and two-border surface, and the marker picker is driven by a per-variant
  `workspaceStyleOptions` list (V2 adds Kanji, Frame, Aurora). Bar Studio hides
  the V2-only rows and matches the marker set under V1
  (`quickshell/shell/modules/bar/barstyles/qsbar/controlcenter/routes/BarsRoute.qml`,
  `.../routes/WorkspacesRoute.qml`, `.../qsbar/Theme.qml`,
  `.../qsbar/variants/V2/Theme.qml`, `hub/quickshell/pages/BarStudioPage.qml`).
- **The AI-usage tool is now a first-class setting.** Choosing which coding-agent
  meter the bar pill shows (Claude, Codex, or OpenCode) was only reachable from
  inside the AI-usage popout, so the option never appeared in either settings
  surface. The Control Center's Appearance route grows an AI USAGE selector
  (shown while the widget is enabled) and the Hub's Bar Studio grows an AI tool
  row; both drive `aiTool` on either variant, and the Bar Studio bridge
  (`applyStudioSettings`) now applies the `qsbar.aiTool` key it writes
  (`quickshell/shell/modules/bar/barstyles/qsbar/controlcenter/routes/AppearanceRoute.qml`,
  `.../qsbar/Theme.qml`, `.../qsbar/variants/V2/Theme.qml`,
  `hub/quickshell/pages/BarStudioPage.qml`).
- **V2's GPU, CPU-temperature and storage widgets are now configurable.** These
  three continuous-bar telemetry widgets (and the temperature widget's sensor
  source) existed on the bar but appeared in no settings surface -- neither the
  Control Center's Appearance list nor the Hub's Bar Studio widget list, and the
  Bar Studio bridge dropped them on the floor. The Appearance route gains GPU,
  CPU Temp and Storage rows (visibility, accent, icon-only density) plus a
  TEMPERATURE selector, Bar Studio gains the three widget toggles and a
  temperature-source row (all gated to V2, which alone has these widgets), and
  `applyStudioSettings` now applies `qsbar.barTemperatureSource` and the three
  `qsbar.widgets` keys
  (`quickshell/shell/modules/bar/barstyles/qsbar/controlcenter/routes/AppearanceRoute.qml`,
  `.../qsbar/variants/V2/Theme.qml`, `hub/quickshell/pages/BarStudioPage.qml`).
- **The desktop no longer boots into a keyboard-grabbed, greyed-out state.** The
  photo-viewer overlay's `shown` guard tested `src !== ""`, but `src` is a `url`
  property and strict inequality against a string is always true for an empty
  url, so the viewer counted as open from the first frame: it dimmed the desktop
  with its scrim and bumped `kbWanted`, handing the wallpaper layer an exclusive
  keyboard grab that left every window unfocusable (no typing, no clicks, only
  spawn and global-shortcut keybinds firing). It now tests the url's length,
  matching `open()`, so an empty source reads as closed
  (`quickshell/shell/modules/desktop/Desktop.qml`).
- **Desktop-widget plugins render again.** The desktop host exposed each
  plugin's service as `pluginApi.mainInstance = svc.item`, but the service
  loader carried no `id: svc`, so that reference was undefined and every desktop
  widget saw a null service. Photo Frame fell back to its defaults (a
  transparent "rounded" mat and no image) and drew as a blank grey box; other
  widgets lost their settings the same way. The loader now carries `id: svc`,
  matching the popout host, so the service reaches the content and each widget
  paints from its own settings
  (`quickshell/shell/modules/desktop/Desktop.qml`).
- **The Mono colour scheme no longer follows the wallpaper.** Picking Mono
  (`theme.theme` "Default", the shipped default) wrote `followWallpaper: true`
  into `theme.json`: the shadow key tracked "no fixed palette selected" and so
  lumped Default in with the live Wallpaper variant. Mono then rendered the
  wallpaper's colours, indistinguishable from Wallpaper, so selecting it in
  Appearance did nothing visible. Only the Wallpaper variant follows now;
  Default (and every named theme) turns the key off, so Mono renders the shell's
  compiled monochrome base. Existing installs self-heal on the next daemon
  restart (`ipc/matugen.go`).
- **The quick-settings sidebar no longer ghosts when a page opens.** The device
  pages (clipboard, Wi-Fi, Bluetooth, ...) slid in over the module band with no
  opaque backing, so the modules behind bled through and looked like they cut
  the page off; opening a page directly (Super+V for the clipboard) also
  animated the bands from the home layout, flashing the home dashboard. The page
  band now carries the same surface backing the home and media modules have, and
  the slide only animates once the user navigates in-panel, so a direct open
  snaps straight to its page (`quickshell/shell/modules/bar/framebars/menus/MenuQuickSettings.qml`).
- **Stray clipboard watchers no longer accumulate across logins.** wl-paste's
  Pdeathsig ties a watcher to the daemon that started it, but a force-killed
  daemon or a logout could strand watchers that reparented to init and held a
  data-control slot for the rest of the session; they built up run over run
  (seen: ten watchers plus ten ingest helpers, ~157 MB). The daemon now reaps
  any stray watcher carrying its own `__clip-ingest` marker on start before
  attaching a fresh one, and each ingest helper caps its own lifetime
  (`ipc/clipboard.go`).
- **Ryoport and Ryowalls now have distinct application icons.** Ryoport uses a
  compass for navigating local and remote machines, while Ryowalls uses its
  torii mark and fixed red sun. Both remain legible in launcher and dock tiles
  instead of falling back to the generic Ryoku seal.
- **A grayscale or monochrome wallpaper no longer paints the desktop blue.**
  matugen has no source hue to extract from a colourless picture, so it fell
  back to its built-in blue seed (`#4285f4`) and derived a blue / purple / pink
  palette from a black-and-white wall -- the visualiser bars, desktop widgets,
  and every `colors.json` reader then showed colours the wallpaper never had.
  The daemon now measures the wallpaper's chroma (the sampled still for a live
  wall) and, when it is essentially colourless, neutralizes the generated
  palette and tonal ramps to grays of the same luminance, so the surfaces track
  the picture instead of an invented hue (`ipc/matugen.go`).
- **The visualiser and desktop widgets no longer sweep colours the wallpaper
  never had.** Both floating surfaces built their spectrum from the full Material
  accent set -- `primary`, `tertiary`, and `error` -- so a single-hue wallpaper
  (a blue seascape, say) still drew a band of `tertiary` (a +60 hue rotation)
  and a band of `error` (Material's fixed red), painting pink and red bars over
  a picture that contains neither. They now sweep only the source-hue roles
  (`primary`/`secondary`, both derived from the wallpaper's own colour), so the
  spectrum reads as the wallpaper's hue for any wallpaper, while the chrome keeps
  the full palette for real error states
  (`quickshell/visualizer/Singletons/Scheme.qml`,
  `quickshell/widgets/Singletons/Scheme.qml`).
- **Hero App Launcher no longer has a diffuse rounded halo.** Its floating card
  keeps the crisp offset contact shadow and hairline frame while removing the
  broad soft falloff that made the launcher look like a larger rounded blur.
- **Quick settings now grows directly out of the Ryoku frame without freezing.**
  Its retained full-height body stays at fixed geometry while the frame chrome
  widens around it, then the content crossfades into the opened panel. Opening
  uses the 400 ms sidebar settle and closing uses the 200 ms acceleration, so
  interrupted toggles reverse cleanly without rebuilding a full-height blob.
  Long device and history lists are virtualized, media artwork is bounded and
  lazy, and monitor probes stop when the last sidebar closes. Cross-edge menu
  switches retract before transferring the frame, and Do Not Disturb uses the
  standard minus-circle glyph.
- **Dev deploys now receive and activate the Bluetooth audio policy.** The
  checkout deploy path previously omitted `apps/wireplumber`, so it diverged
  from packaged systems. It now lays the fragment under the user config and
  restarts WirePlumber only when the effective file changed (`deploy.sh`).
- **Nacre media now follows player presence without getting stuck hidden.**
  Pausing keeps the transport available, while a playerless widget collapses
  without disabling its host, so later MPRIS and tray changes reappear live.
  The elapsed timeline accepts click and drag seeking, and its popup closes
  when the last titled player disappears.
- **Clicking outside a pinned Nacre popup now closes it.** The first outside
  press is consumed by a temporary backdrop, while popup controls, bar widgets,
  and hover-only popouts retain their existing input behavior.
- **Nacre popouts now melt cleanly back into their island.** Closing content
  fades while the blob narrows toward its trigger, avoiding clipped text and
  full-width edge snaps. Closing also releases keyboard focus instead of
  blocking other windows. Bar Studio exposes frame size, frame roundness, and
  edge melt, and the media face disappears completely while idle.
- **Fresh installs no longer land on a black desktop.** Hyprland's autostart
  spawned the session env import and `systemctl --user start ryoku-shell` as
  separate fire-and-forget commands, so on a cold first boot the shell start
  could run before `WAYLAND_DISPLAY` reached the systemd user manager; the
  unit's ConditionEnvironment then skipped it silently, leaving keybinds alive
  but no bar, no wallpaper, no shell. The import, session target and shell
  start are now one chained command (`hyprland/modules/autostart.lua`), and
  doctor pushes the session env into the user manager before restarting the
  unit so it can heal a bitten session too.
- **The dock no longer disappears on fresh boots or short rails.** A dock with
  nothing pinned and nothing running rendered zero items, so on a freshly booted
  desktop it read as "the dock is gone" even with the widget enabled in Bar
  Studio; it now falls back to the stock role apps (terminal, browser, files)
  that resolve to an installed desktop entry, shown as launchers until real pins
  or clients replace them. On screens too short for the left rail's three zones,
  the dock was painted underneath the status/tray group; the centre zone now
  sits above its neighbours and the dock shrinks its tiles (macOS style, down
  to a floor) to fit the space the other zones leave it
  (`quickshell/pill/RailZone.qml`, `quickshell/pill/FrameRail.qml`,
  `quickshell/pill/BarWidgetHost.qml`, `framebars/widgets/RailDock.qml`).

### Added
- **A now-playing music sheet joins the wallpaper widgets.** Enable it in Ryoku
  Settings -> Desktop Widgets (or the desktop right-click): the sleeve leads, the
  song's synced lyrics run beside it under the line being sung, and the title, a
  wavy seek rail and prev/play-pause/next close it out. The card wears the
  album's own colour, not the theme's -- the accent, the lit lyric, the seek fill
  and the play tile all retune per song from a `ColorQuantizer` of the cover --
  with a now-playing equaliser on the sleeve and a soft accent glow on the play
  tile while a track moves. It follows any MPRIS player (`services/Media`), so
  Spotify, a browser tab or ryotunes all drive it. A corner button opens your
  music app (ryotunes by default; pick any installed app in the Hub, the same
  way the Keybinds page binds one), then minimises and restores it on later taps
  -- a scratchpad hide/show, since the compositor has no real minimise. Whenever
  no lyric sheet is up (lyrics off, or none found) a live cava spectrum in the
  sleeve's colour takes the space instead of a dead panel. A `cover` and a
  frosted `glass` style, an optional lyric sheet, drag/resize/anchor placement,
  and a live preview + controls in the Hub's Desktop Widgets page. The daemon
  (`ipc/music.go`) owns the enrichment off the QML thread: the full-size cover
  from the player, else Deezer then iTunes, and synced (or plain) lyrics from
  LRCLIB, cached under `~/.cache/ryoku/music`; the `Music` service holds the
  interpolated 60fps playback clock every lyric surface follows
  (`quickshell/shell/modules/desktop/music/` (incl. `MusicViz`, `MusicPulse`),
  `services/{Media,Music,AudioBars}.qml`, `utils/artcolor.js`,
  `modules/desktop/{Desktop,WidgetMenu,WidgetGlass}.qml`, `ipc/music.go`, `hyprland/scripts/ryoku-music-toggle`,
  `hub/quickshell/{MusicPreview,AppPicker,SettingsSheet}.qml`,
  `hub/quickshell/schema/WidgetsPage.js`).
- **The music sheet can go 9:16 with a living video backdrop.** A new Canvas
  toggle on the widget's right-click menu flips the sheet between the
  wide card and a portrait 9:16 "canvas" that full-bleeds a looping backdrop with
  the sung line and transport floating over it. The backdrop, in both shapes, is
  either a custom video or GIF you pick (a themed in-shell chooser with a live
  preview, not the system file dialog), or the track's **Spotify Canvas** pulled
  automatically: a bundled spicetify extension (`apps/spicetify/ryoku-canvas.js`)
  reads the Canvas from Spotify's own session and relays it to the daemon's
  loopback endpoint (Spotify's token is bot-gated, so the daemon cannot fetch it
  directly), which also matches a local clip in `~/.config/ryoku/canvas/<id>.<ext>`.
  Video software-decodes so it composites on hybrid GPUs. `Super+J` toggles the
  music app's scratchpad, the same dropdown idiom as `Super+H`
  (`modules/desktop/music/{MusicBackdrop,MusicTall}.qml`,
  `modules/desktop/MusicVideoPicker.qml`, `apps/spicetify/ryoku-canvas.js`,
  `ipc/music.go`, `hyprland/modules/binds.lua`, `systemd/user/ryoku-shell.service`).
- **QSBar's network popup can switch DNS providers in one click.** A four-way
  DHCP / Cloudflare / Google / Custom row mirrors Omarchy Quattro's compact
  provider control, with inline custom IPv4/IPv6 entry, pending state, and
  surfaced errors. The shared network topic reports NetworkManager's live global
  DNS choice, while `network.dnsSet` validates requests and delegates the
  privileged change to `ryoku-dns`; both QSBar variants use the same component
  (`quickshell/shell/modules/bar/barstyles/qsbar/components/DnsProviderSection.qml`,
  `quickshell/shell/services/Network.qml`, `ipc/network.go`).
- **Downloaded colour schemes appear in the Color-scheme picker.** RyoStore's
  Themes category installs a scheme into `~/.local/share/ryoku/themes/<id>` as a
  Noctalia-format `scheme.json`; the daemon converts its dark/light block into the
  34-role catalog palette and merges it into the theme world, so `ryoku-shell
  theme catalog` lists it (provider-tagged) beside the built-ins, `ryoku-shell
  theme <id>` applies it live through the existing static-theme render, and the
  settings seam validates the id. Installing never activates
  (`ipc/usertheme.go`, `ipc/{themecatalog,matugen,settings}.go`).
- **The desktop now has a location-aware calendar widget.** Wallpaper Glass and
  Ryoku Paper styles share a configurable four-to-eight-week grid with ISO week
  numbers, cached country and subdivision holidays, and indicators for personal
  events. It follows the wallpaper palette, supports hover and bounded passive
  motion, and uses the clock's drag, scale, lock, opacity and placement controls.
- **App Launcher now offers Main, Hero, and OkShell styles in Ryoku Settings.**
  Hero is restored as the default, and the selected style persists across shell
  restarts.
- **Nacre workspaces can be dots, numbers, or Obi's Japanese numerals.**
  Bar Studio switches the face live while preserving occupied-only filtering.
  Its island editor now marks the exact insertion point, labels empty drop
  targets, and makes the unused palette's removal state explicit.
- **Nacre is a configurable folder bar style.** Its three frosted top islands
  keep the hollow workspace rings and icon-led resource readout. Populated
  islands retain a visible capsule under width pressure. Bar Studio can drag
  widgets within and between auto-growing lanes or back to the unused palette
  without corrupting layout positions, and edits height, opacity, padding,
  spacing, gap, frame size and roundness, edge melt, island/OSD scale, workspace
  filter and the unified desktop frame live. Nacre owns the popup contents; Obi
  reuses them.
- **The bar is a pluggable style you pick, and a first alternate ships: Obi.**
  The four-rail frame bar is now one of several drop-in bar styles. A `barStyle`
  key in shell.json selects the active one; each style is a self-contained folder
  under `quickshell/pill/barstyles/<id>` holding its own Scene, widgets, popouts
  and settings, listed in `barstyles/registry.js`. shell.qml draws the built-in
  frame scene for "sumi" (the default, now the left rail only: top, bottom and
  right are retired) and loads any other style's Scene per monitor. **Sumi** is
  that left rail; **Obi** is a new floating top bar mirroring the iNiR shell:
  kanji workspaces centred, CPU/RAM rings, a media chip with a live cava music
  visualizer, a clock, audio output and input controls (scroll to set, click to
  mute, a full mixer on hover), a battery, a Wi-Fi and Bluetooth connections chip
  (network list and device list on hover), a tray and weather, each with its own
  hover popout. Bar Studio becomes a style picker; for Sumi it edits the left
  rail, and for Obi it shows a per-widget show/hide panel, stored per style in an
  `obi` map in shell.json so a folder style owns its own settings. The shell's
  global surfaces continue to work under every style: Wallpaper, Controls, and
  Capture keep their own placement and routing rather than being implemented by
  the active bar. `ryoku doctor` retires top/bottom/right on existing installs.
  A guide to building a style around the shell IPC, cava, MPRIS, and shared
  services is `docs/barstyles.md`
  (`quickshell/pill/barstyles/`, `quickshell/pill/shell.qml`, `FrameMenuManager.qml`,
  `FrameMenu.qml`, `FrameSurface.qml`, `Singletons/Config.qml`,
  `hub/quickshell/pages/BarStudioPage.qml`, `hub/quickshell/Hub.qml`,
  `cli/internal/doctor/doctor.go`, `docs/barstyles.md`).
- **A video wallpaper stops while a window is fullscreen.** The player kept
  decoding behind a window covering every pixel of it, holding its buffers and
  burning CPU for nothing. The new Performance switch stops it on fullscreen and
  restarts it on the way out; the backdrop keeps painting the clip's still frame
  underneath, so nothing changes on screen. Fullscreen, not the widget layer's
  "covered", which reports covered when a workspace merely holds a window
  (`ipc/livewatch.go`, `hub/quickshell/pages/PerformancePage.qml`).

- **Keep Awake and Do Not Disturb live in quick settings.** Both toggles existed
  only on the retired deck, so Super+Esc had no way to hold the machine awake or
  silence toasts. Keep Awake also shows how long it has been on ("On for 3d"):
  a forgotten inhibitor blocks every suspend, and the age is the tell
  (`quickshell/pill/framebars/menus/MenuQuickSettings.qml`).

### Fixed
- **A shell reload no longer kills the apps you launched, or your clipboard.**
  The daemon's unit tore down its whole control group on stop, so every reload
  took down apps started from the shell (Discord and the like) and the wl-copy
  holding the last copy, leaving Discord gone and a just-copied screenshot
  un-pasteable. The unit kills only the daemon now (KillMode=process); it already
  reaps its own surfaces, so launched apps and the live selection survive. The
  start-rate keys also move to [Unit], where systemd actually reads them
  (`systemd/user/ryoku-shell.service`).
- **Recordings capture a live (video) wallpaper again.** gpu-screen-recorder's
  KMS capture drops ryoku-livewall's background layer, so a live wall recorded as
  a frozen still. A full-screen capture over a live wallpaper now goes through the
  ScreenCast portal (Ryoku's own in-frame picker, kept by a restore token), which
  records the full composite. Where the portal yields no stream (a hybrid-GPU
  DMA-BUF quirk in xdg-desktop-portal-hyprland) it falls back to wf-recorder and
  remembers that per GPU topology, so the dead-end picker is skipped next time.
  Region captures stay on the KMS path (`hyprland/scripts/ryoku-cmd-screenrecord`).
- **The recording island is clickable again under a folder bar style.** With a
  non-sumi style active (e.g. Obi) the frame overlay's input region collapsed to
  click-through whenever no menu was open, so the floating island rendered but ate
  no clicks mid-capture: pause, stop, the mutes and dragging all fell through, and
  opening Capture revived it. The overlay now exposes the island's own rect
  while a capture runs or its chooser is open, whatever the bar style
  (`quickshell/pill/shell.qml`).
- **Capture can arm the webcam mirror before recording.** The mirror
  (webcam self-view) toggled only from the record island's pre-record chooser,
  which is gone once a capture runs. Capture's Record row now carries a webcam
  toggle beside the audio options, so the bubble can be activated and placed
  before recording starts.
- **The overview's workspace and desktop switches no longer bounce you straight
  back.** Clicking a workspace cell, the "+", or a window dispatched the Hyprland
  focus and then closed the expo in the same breath; releasing the overlay's
  exclusive keyboard grab made Hyprland refocus the previously active window, so
  the switch was immediately undone and you landed back on the workspace you
  started from. Switches now defer their dispatch until after the expo has closed
  and released the grab, so they stick. Alongside it: the "+" add-workspace tile
  is a full-size target instead of a thin slat that was easy to miss; the "add
  desktop" card creates and moves you to a brand-new desktop instead of only
  previewing an empty one; and the grid and strip no longer render empty
  workspace slats or blank desktop cards, so nothing shows a slot that holds
  nothing (`quickshell/overview/Overview.qml`,
  `quickshell/overview/DesktopStrip.qml`).

### Changed
- **The notification toasts slide in from their edge.** A toast used to open by
  the surface growing from nothing underneath it, which wiped the card into view
  top-down instead of animating it, and the compositor animated the layer on top
  of that so the column flickered on a workspace switch. Each card now slides in
  from the edge it is anchored to and fades with it, the surface only eases its
  height once cards are already up, and the layer is marked no_anim like the
  launcher (`quickshell/pill/NotificationPopups.qml`,
  `hyprland/modules/decoration.lua`).
- **The notification toasts grow from the corner, expand, and open.** The popups
  faded straight in, flat-spaced and flush to the corner; they now float 16 px off
  it, sit 14 px apart, and each card grows out of the anchored top corner on
  arrival and recedes into it on close (Motion.notifIn / notifOut, scaled about
  that corner so the grow never clips). Each toast is compact: the body clamps to
  two lines and the actions tuck away behind an expand chevron that slides the
  card open to the full body and its buttons; an open button fires the
  notification's default action, the click-to-open a toast could not reach
  before. The history panel is unchanged bar the open button appearing when an
  app sent a default action (`quickshell/pill/NotificationPopups.qml`,
  `quickshell/pill/NotificationCard.qml`, `Singletons/Motion.qml`).
- **The volume, mic and brightness OSDs read out their percentage.** The
  bottom-centre OSD showed only an icon and a value bar; it now carries the exact
  value beside the bar as a right-aligned mono percentage, reusing the same
  clamped 0..1 the bar fills to so the number and the bar never disagree. Output
  volume is capped at 100% upstream by `wpctl -l 1`, so the readout tops out with
  the bar (`quickshell/pill/Osd.qml`).
- **The wallpaper menu opens with its images already in hand, and stays light on
  memory.** Super+W re-ran `index.sh` (a ~0.4s thumbnail and dominant-hue pass) on
  every open, so the colour-scheme cards painted a beat before the wallpaper tiles
  and the belt glitched as thumbnails popped in; it also built a tile for every
  wallpaper in the folder though only a handful are ever on screen. A resident
  `WallIndex` singleton now owns the index pass (prewarmed once at pill start,
  refreshed only in the background on open, and a no-op when the set is unchanged
  so a re-open never churns the belts), and each belt builds only the on-screen
  tiles plus a one-cell buffer, incubated off the main thread and decoded just
  before they drift into view. Opening no longer freezes, and the selector holds
  ~a dozen thumbnails at a time instead of the whole folder
  (`quickshell/pill/Singletons/WallIndex.qml`, `Singletons/qmldir`,
  `framebars/menus/MenuWallpaper.qml`, `framebars/menus/WallBelt.qml`,
  `quickshell/pill/shell.qml`).
- **The wallpaper menu filters by images or live.** A type row (All / Images /
  Live) sits above the colour swatches, shown when the folder holds any live
  wallpapers; picking a type resets the colour pick and re-reads the swatch strip
  for that set (`framebars/menus/MenuWallpaper.qml`).
- **The quick-settings sidebar opens without a hitch.** Super+Esc built its whole
  control-centre body (connectivity toggles, sliders, month calendar, system
  gauges, power profiles) synchronously on the first frame of the reveal, stalling
  the slide. A band-filling menu is fixed-size, so its body now incubates off the
  main thread and the reveal stays smooth (`quickshell/pill/FrameMenu.qml`).
- **The wallpaper menu's grid became a scrolling belt.** Super+W's frame menu now
  shows its wallpapers as two endless belts that drift in opposite directions (the
  top rightwards, the bottom leftwards) and speed up on a scroll, with a colour
  filter above. The belt reads cached image and live-video thumbnails from the
  shared `index.sh` (the standalone switcher's engine), so a click applies live
  through the daemon and never dismisses the menu; the menu is anchored
  bottom-centre at 1400 wide (`quickshell/pill/framebars/menus/MenuWallpaper.qml`,
  `WallBelt.qml`, `WallTile.qml`, `WallVideo.qml`, `WallColors.js`,
  `framebars/MenuCatalog.js`, `framebars/FrameBars.js`).
- **The bar's status widgets open popout cards.** Clicking the network,
  Bluetooth, battery, audio, or system-monitor widget grows a frame-edge card
  out of the rail at the point you clicked and melts it back on close, all from a
  shared card kit (`quickshell/pill/popouts/PopoutCard.qml` and its siblings) so
  every card opens and dismisses the same way. The cards carry the controls, not
  just read-outs: audio is a full mixer (output, input, per-app volume, and the
  Bluetooth codec and profile), Bluetooth pairs and connects devices and shows
  their battery and codec, battery carries the gauge, the power profiles, and a
  detail panel, network runs Wi-Fi, and system monitor charts CPU, memory, and
  temperature. The speaker opens the mixer instead of muting, the mic still mutes
  on click, and both keep the scroll wheel for quick volume
  (`quickshell/pill/popouts/*`, `quickshell/pill/SysMonitor.qml`,
  `quickshell/pill/framebars/widgets/RailStatus.qml`, `Singletons/BtLink.qml`,
  `Singletons/Sysinfo.qml`, `Singletons/Audio.qml`).
- **Super+W is the unified wallpaper and colour-scheme switcher now.** The basic
  bottom-left wallpaper menu is replaced on Super+W by the animated switcher
  (formerly Super+C, now freed), reskinned into the shell's Material style and
  anchored bottom-centre: two belts of cached image and live-video tiles drift in
  opposite directions with a colour filter, and a Color-scheme mode flows the 57
  themes through the same belts, with a Follow-wallpaper toggle and a Default
  button in the corner. The theme catalog is served by the daemon
  (`ryoku-shell theme catalog`, derived from `themePalettes`) and applied through
  a new `ryoku-shell theme <scheme>` verb; the old brutalist chrome (chamfers,
  vermillion, Fraunces) gives way to the shell's rounded Material tokens
  (`quickshell/wallpaper/*`, `ipc/themecatalog.go`, `ipc/daemon.go`,
  `ipc/main.go`, `ipc/settings.go`, `dev-binds.sh`).
- **The recording island matches the frame now.** The floating record island was
  rebuilt from the retired liquid blob into a crisp card (the frame surface, a 2px
  outline and rounded corners, like `FrameChrome` and the frame-edge cards): it
  slides in from its docked edge and melts back on stop, still draggable, still
  docking to the nearest edge, flipping vertical on a side edge, and tucking to a
  pulsing nub when hidden. The old drop-merge physics and blob body are gone, and
  it clears any bar on the edge it lands on (`quickshell/pill/RecordHud.qml`,
  `quickshell/pill/shell.qml`).
- **The screenshot menu became the capture card (clean cutover).** The in-band
  `screenshot_menu` and its `Screenshots` / `ScreenRecording` menu-widgets are
  retired for the surface card; `MenuCapture.qml` is deleted, a doctor reconciler
  strips a lingering `menus.screenshot_menu` from a saved store, and
  `FrameMenuManager` ignores any leftover so `menu screenshot` always answers the
  card (`ipc/settings.go`, `quickshell/pill/MenuWidgetHost.qml`,
  `framebars/MenuCatalog.js`, `framebars/FrameBars.js`,
  `cli/internal/doctor/reconcile_screenshot_menu.go`).
- **Bar Studio no longer offers eight widgets that do not belong on a rail.**
  App Launcher, Clipboard, Layout Switcher, Color Picker, Power Profile, Reboot,
  Screenshot and Wallpaper leave the frame-bar catalogue, so the add-to-rail
  drawer only lists the seventeen widgets that render as a rail button;
  `normalize` strips any of the eight from a saved rail and the default left
  stack drops its `reboot`. Their menu versions are untouched (they are still
  frame-menu content). The two now-orphaned rail components (`RailPowerProfile`,
  `RailLayoutSwitcher`) are deleted and `RailAction` narrows to lock, log out and
  shut down (`framebars/BarCatalog.js`, `framebars/FrameBars.js`,
  `quickshell/pill/BarWidgetHost.qml`,
  `quickshell/pill/framebars/widgets/RailAction.qml`).

### Added
- **The dock previews an app's windows on hover.** Hovering a dock icon that has
  open windows grows a strip off the rail, welded to the icon, with a live
  thumbnail of each window (a `ScreencopyView` of the toplevel), its title, and a
  close cross; a click focuses that window, the cross closes it. The strip glides
  along the rail as you move between icons and melts shut when you leave it. It
  rides the shared frame-bar popout blob and a small hover-latched singleton, so
  it never enters the menu state and its tiles stay clickable over the desktop
  (`quickshell/pill/popouts/DockPreviewPopout.qml`,
  `quickshell/pill/Singletons/DockPreview.qml`,
  `quickshell/pill/framebars/widgets/RailDock.qml`, `quickshell/pill/FrameMenuManager.qml`).
- **A music widget on the rail opens a now-playing card.** A vertical spectrum
  strip, fed by a shared cava playback feed, rides a rail zone and self-hides
  until a player reports a track; a left click grows a now-playing card off the
  frame edge, and the close melt retracts it fully into that edge. The card
  carries the sleeve (its dominant tone lifted to a vivid accent that tints the
  transport, the progress line and the card's wide spectrum sweep), the title,
  the artist and previous/play/next. The spectrum spreads its bars evenly across
  whatever width or height it is given, and cava is claimed only while a music
  surface is shown, so a playerless desktop never runs the analyser
  (`quickshell/pill/framebars/widgets/RailMusic.qml`,
  `quickshell/pill/popouts/MusicPopout.qml`, `quickshell/pill/MusicBars.qml`,
  `quickshell/pill/Singletons/AudioBars.qml`).

### Fixed
- **Bar menus and popout cards now open on the bar you clicked.** A rail widget
  welded its card to whichever screen edge the click landed nearest, and the side
  edges were tested first, so any widget on the top or bottom bar sitting within a
  side rail's depth opened its card on the left instead. Horizontal rails own the
  shared corners, so the edge test follows that order now and every popout (audio,
  battery, Bluetooth, network, system monitor, music, quick settings) grows out of
  its own bar (`quickshell/pill/FrameMenuManager.qml`).
- **Quick settings keeps its whole panel on the top, bottom, and right bars.** A
  band-filling menu reported its own height back as its content height, so the
  height it settled on depended on which binding resolved first: the same menu drew
  full height on one edge and a stunted panel on another, with the calendar and
  system sections scrolled out of reach. A menu whose sole widget fills the band
  takes the band height outright on every anchor now, and a top or bottom menu
  opens over the widget that summoned it instead of jumping to screen centre
  (`quickshell/pill/FrameMenu.qml`).
- **Closing a menu no longer strands an empty panel on the frame.** On close the
  menu snapped back to its configured anchor, which moved its resting rect and
  drove the reveal open again on that edge, leaving a blank sidebar behind. The
  anchor is held through the close now (`quickshell/pill/FrameMenuManager.qml`).
- **Bar icons hold one size across bars of different thickness.** Icons scaled with
  the band, so a 32px bar drew them at two thirds the size of a 48px one. The
  button still fits its band, but the glyph, its label, the sysmon gauge, the
  notification badge, and the dock icons only shrink once the band is too thin to
  hold them (`quickshell/pill/framebars/widgets/*`).
- **The app launcher follows a fixed named theme, not just the wallpaper.** The
  launcher read only `~/.cache/ryoku/colors.json` (the live wallpaper palette),
  so selecting a coded preset -- whose palette the daemon publishes as
  `shell.json`'s `themePalette`, not into `colors.json` -- left the launcher on
  the last wallpaper's colours. It now resolves colour through the same
  three-layer chain the pill uses (named preset -> wallpaper -> compiled default),
  so both a preset and a wallpaper retint it live (`quickshell/launcher/shell.qml`).
  The daemon also authors `colors.json` on a static-theme apply now, so every
  reader of that file tracks a preset, not only the wallpaper path
  (`ipc/matugen.go`).
- **yazi's file list carries the palette, not just its chrome.** The theme tinted
  tabs, mode and borders but had no `[filetype]` block, so the list itself --
  directories and file kinds -- fell back to yazi's built-in flavour and never
  tracked the wallpaper. A `[filetype]` block now colours directories,
  executables, media, archives and orphans from the base16 ramp (`url`-matched,
  yazi 26's key), so the list matches kitty's ANSI colours
  (`matugen/templates/yazi.toml`).
- **Rail widgets share the whole bar instead of clamping into thirds.** Each
  rail's three zones now pack across its full length -- start from the leading
  edge, centre on the midpoint, end from the trailing edge -- so a heavy zone
  (the default left rail's status stack) uses the whole bar and never clips off
  the far end, and each widget carries a band-scaled gap so buttons read as
  separate instead of butting together. The hidden orientation no longer
  instantiates the centre zone's widgets a second time
  (`quickshell/pill/FrameRail.qml`).
- **A rail widget's popup opens on that rail's edge.** A menu or card opened from
  a bar widget now grows out of the edge its trigger sits on rather than the
  record's configured edge, so a widget on the top rail drops its popup straight
  down from the top instead of stranding it on the left; a command or IPC open
  with no widget rect still uses the configured anchor
  (`quickshell/pill/FrameMenuManager.qml`).
- **Adjacent rails no longer overlap at the corners.** A top or bottom rail spans
  the full width and a side rail the full height, so their corner widgets landed
  on top of each other -- the top rail's first icon sat over the left rail's
  brand seal. Horizontal rails now own the corners and each side rail insets
  between the top and bottom bands, fitting between them instead of colliding
  (`quickshell/pill/FrameRail.qml`, `quickshell/pill/Bar.qml`).
- **The active workspace pill sizes to its own apps, not a fixed three-slot
  width.** It reserved room for three icons even while showing one, so it read as
  a wide near-empty oval beside the compact inactive pills; it now sizes to its
  icons like they do, set apart by its highlight
  (`quickshell/pill/framebars/widgets/RailWorkspaces.qml`).
- **The active workspace pill no longer bulges over its neighbours on a top
  rail.** Its highlight anchored to both the top (as the pill's outer edge) and
  the bottom (as any horizontal rail), so on a top rail the two anchors stretched
  the thin line into a tall bright capsule that overran the pill and reached into
  the pills beside it. The bottom-edge anchor now belongs to the bottom rail
  alone, so the highlight stays the thin edge line it is meant to be on all four
  edges (`quickshell/pill/framebars/widgets/RailWorkspaces.qml`).
- **A notification fired twice no longer stacks two identical popups.** With one
  server and id-based dedup, a duplicate could only come from an app posting the
  same alert twice (or two apps posting the same one), each a distinct id; a new
  popup whose app, summary and body match a live one now replaces it with a fresh
  timer instead of adding a twin (`quickshell/pill/Singletons/Notifs.qml`).
- **A notification popup shows its time left as a draining frame, and no longer
  flashes as it leaves.** Each popup traces a warm accent border that starts
  around the whole card and recedes from the top as its display timer runs down
  (the frame is off for the persistent popups and the history panel). The popup
  surface now resizes with the card slide instead of snapping, so a leaving card
  is not clipped as the surface shrinks under it (`quickshell/pill/NotificationCard.qml`,
  `quickshell/pill/NotificationPopups.qml`).
- **Shell text uses its own sans face instead of a monospace fallback.**
  `Theme.fontPrimary` was empty, so every pill surface (the bar, menus, OSD and
  notifications) fell back to the platform default, which renders monospace here;
  it is now Space Grotesk, the shell's design UI font that the Hub already uses
  (`quickshell/pill/Singletons/Theme.qml`).
- **Notification cards drop the empty action button and lead with the message.**
  A bare freedesktop "default" action (invoked by clicking the notification, not
  a button) drew an empty pill; the card now shows a button only for an action
  with a label, and the app name is a quiet label so the summary reads first
  (`quickshell/pill/NotificationCard.qml`).
- **Turning a rail off reclaims its edge on the running desktop at once, and a
  rail's reveal state applies live.** `edgeReserve` now collapses a disabled rail
  to the frame lip instead of holding its full band, so switching a rail off in
  Bar Studio frees its edge immediately instead of leaving an empty margin until
  the next restart. The per-edge reveal baseline (`edgeRevealed`) also re-derives
  from the live config when a rail's `reveal` changes, not only at startup, while
  a CLI or hover reveal on an untouched edge is preserved
  (`quickshell/pill/shell.qml`).
- **The frame's band thickness and corner radius are adjustable again.** The old
  `frameBorder`/`frameRadius` keys had no runtime consumer (the shell drew from
  compiled tokens); the shell now reads `frameThickness` (the band width, and the
  edge reserve) and `frameCorner` (the desktop hole radius) live, so Bar Studio's
  frame controls change the running frame (`quickshell/pill/shell.qml`,
  `quickshell/pill/Singletons/Config.qml`).
- **A rail thinner than its widgets no longer overflows.** A bar widget kept its
  48px parity size whatever the rail's thickness, so shrinking a rail left the
  buttons and their hover highlight spilling past the band; each widget now scales
  to the rail's thickness, so a small bar stays clean (`quickshell/pill/Bar.qml`).
- **Recordings land in one directory, and the deck lists the one they land in.**
  The recorder resolved the directory properly (env override, then the Videos
  dir), the deck's list hardcoded `$HOME/Videos/Recordings`, and the Hub's page
  claimed a third answer in prose. On a box with a custom `XDG_VIDEOS_DIR` the
  writer and the list parted company and the list showed nothing. All three now
  resolve `Ryoku.Ui.Singletons.Paths.recordingsDir`, which reads the Hub's new
  `directory` setting and falls back the way the recorder always did. The list
  also stops filtering for our own filename shape, so a clip Ryoku Motion
  recorded shows up beside the rest instead of being invisible
  (`ui/Singletons/Paths.qml`, `quickshell/pill/DeckRecord.qml`,
  `hyprland/scripts/ryoku-cmd-screenrecord`).
- **Picking the live scheme turns wallpaper-following back on.** The colour master
  was split in two: the Appearance page and the sidebar write `theme.theme`
  (shell.json), while the dynamic pipeline is gated on `followWallpaper`
  (theme.json) -- and nothing wrote that key except the rice system, which turns it
  off. So once anything had turned it off, selecting the live scheme selected a
  scheme that never regenerated. `theme.theme` is the master now and
  `followWallpaper` is its shadow, synced wherever the theme selection is resolved
  (`ipc/settings.go`, `ipc/matugen.go`).
- **The wallpaper scheme-type knob is gone.** It could be set to
  `scheme-monochrome` or `scheme-neutral`, which drain the colour out of any
  wallpaper; that reads as broken colour generation rather than as a choice. The
  pipeline always generates with `scheme-tonal-spot`, and a `schemeType` left in
  matugen.json is inert and dropped on the next write (`ipc/matugen.go`).
- **Desktop widget and visualiser colour is no longer stuck on black.** The
  per-shell colour singleton was briefly named `Palette`, which collides with
  QtQuick's own `Palette` value type; the module type wins over the directory
  import, so every `Palette.<role>` read in eight configs resolved to `undefined`
  and each ink and accent fell back to opaque black. That is why the clock read
  as flat black text and the spectrum drew black bars whatever the wallpaper.
  The singleton is `Scheme` now, a name QtQuick does not own
  (`quickshell/*/Singletons/`, `hub/quickshell/Singletons/`).

### Added
- **The bar has a music spectrum, and it opens a music card.** A new `music`
  rail widget draws a mini vertical spectrum fed by a shared cava playback feed
  (`AudioBars`, owner-refcounted so the analyser runs only while a music surface
  is showing); it appears once a player reports a track, dances while playing
  and falls to dim slivers on pause. Clicking it grows the `music` card out of
  the frame edge: the sleeve art with a soft black plate-shadow and hairline
  rim, title and artist, a wide spectrum strip, a progress hairline with mono
  timestamps, and a previous / play-pause / next transport. The card is
  pointer-only like the voice toast (no keyboard grab) and dismisses on an
  outside click (`quickshell/pill/Singletons/AudioBars.qml`,
  `quickshell/pill/MusicBars.qml`,
  `quickshell/pill/framebars/widgets/RailMusic.qml`,
  `quickshell/pill/popouts/MusicPopout.qml`,
  `quickshell/pill/FrameSurface.qml`,
  `quickshell/pill/FrameMenuManager.qml`, `framebars/BarCatalog.js`).
- **fish, fzf and yazi follow the palette.** Three surfaces that stayed stock
  while everything around them retinted: the shell you type in, the finder behind
  Ctrl-R and Ctrl-T, and the file manager. fish needs no include line -- the
  palette lands in `conf.d`, which fish sources itself -- and fzf rides the same
  file, appending to `FZF_DEFAULT_OPTS` rather than replacing it. yazi gets a
  `theme.toml`, a file Ryoku otherwise does not ship, so nothing of yours is
  overwritten. A roster group ABSENT from a saved matugen.json now defaults ON;
  absent-means-off would have kept every app added from here on stock for anyone
  who had opened the appearance page once (`matugen/templates/colors.fish`,
  `matugen/templates/yazi.toml`, `matugen/apps.toml`, `ipc/matugen.go`).
- **Surfaces that float on the wallpaper pick their colour against the
  wallpaper.** A Material role is a tone chosen to read on a *panel*; the
  visualiser and a bare desktop widget have none, so consuming roles verbatim
  put near-black accents on a light scheme. matugen already computes the tonal
  ramps behind those roles and the daemon discarded them, so it now publishes
  them to `~/.cache/ryoku/tones.json` alongside a coarse CIE L* map of the
  wallpaper (`wallpaper-tone.json`, written on every wallpaper change whichever
  engine owns the palette). The new `Ryoku.Ui` `Ink` singleton samples the map
  under a surface's own rect and picks a ramp tone far enough from it to read:
  spectrum bands light against the picture behind them, and clock ink that goes
  white over a dark corner and black over a bright one. Accents are held to the
  tones where the ramps still carry chroma, and the light/dark direction is
  fixed once per field so neighbouring bars cannot flip (`ipc/walltone.go`,
  `ipc/matugen.go`, `ui/Singletons/Ink.qml`, `quickshell/visualizer/`,
  `quickshell/widgets/`).

### Changed
- **The launcher is an OkShell-style app launcher for now.** The Raycast-class
  card grew into something that did not fit the shell: a 1109x630 slab leading
  with a clock, weather and a photograph, and rendering its top hit twice. It is
  replaced by a stand-in modelled on OkShell's app launcher, dressed as the
  quick-settings sidebar -- radiusWidget corners, a 1px outline, a sumi edge, the
  active-tile plate for the selection -- and it slides in from the top edge on the
  sidebar's own push (420ms OutQuint), surface and all, so nothing is left behind
  to frost. The selected row slides its content right by 30px, OkShell's cue. The
  eye reveals the entries marked NoDisplay. It searches applications ONLY: the
  dispatcher, the twelve providers, the action panel and the AI ask are still in
  the directory, unwired, and the launcher doc says so
  (`quickshell/launcher/shell.qml`, `hyprland/modules/decoration.lua`).

- **The live palette moved to `~/.cache/ryoku/colors.json`, and the per-shell
  palette singleton is now `Scheme`.** The daemon authored the wallpaper palette
  (and `hypr-colors.lua`) under the retired wallust engine's cache dir; it now
  writes both under `~/.cache/ryoku/`, and every thin reader (pill, widgets,
  visualiser, plugin kit, launcher, overview, wallpaper, and `Ryoku.Ui`'s Tokens)
  plus `decoration.lua`'s border source follow the new path. The `Wallust`
  singleton is renamed `Scheme` (file and qmldir) across every shell, the
  daemon's dead engine knob is dropped, and the ryowalls tune state file is
  `ryoku-ryowalls.json` (`ipc/matugen.go`, `ipc/wallpaper.go`,
  `quickshell/*/Singletons/`, `ui/Singletons/Tokens.qml`, `matugen/config.toml`,
  `hyprland/modules/decoration.lua`).
- **Every desktop surface follows the daemon palette, and the window border
  follows named themes too.** The audio visualiser, the desktop widgets and
  their right-click menu, the plugin kit, and the `Ryoku.Ui` Tokens the Hub and
  apps draw from each carried their own colour singletons that re-derived tints
  from the raw terminal palette (vivid/shade/tone) or pinned a fixed vermillion
  accent, so they drifted from the theme and, under a fixed named scheme, showed
  a stale wallpaper palette (the desktop widgets reading orange instead of the
  system colours, the Hub never retinting at all). They are now thin readers
  that consume the daemon palette verbatim, resolved the pill's way (a named
  scheme's themePalette wins, then the live wallpaper colors.json, then the
  compiled default), so every surface retints on any scheme change, a named
  theme or a wallpaper switch, and the widget menu paints its accent from the
  palette. The compositor border follows the palette in both modes now:
  `genConfig` omits the fixed `col.active_border` whenever a named theme is
  active, not only when following the wallpaper, so `decoration.lua`'s
  hypr-colors.lua border wins (`quickshell/visualizer/Singletons/`,
  `quickshell/widgets/Singletons/`, `quickshell/plugins/kit/Singletons/`,
  `ui/Singletons/Tokens.qml`, `hub/backend/hypr.go`).
- **Follow-the-wallpaper theming runs matugen natively in the daemon.** Match
  wallpaper on + the dynamic Wallpaper scheme -> setting a wallpaper (or a
  scheme knob patch) generates the Material 3 scheme with matugen using the
  configured mode/scheme type/contrast/preference; the daemon writes the shell
  colors.json (base16 + 30 Material roles) and fans it into GTK 3/4 and the
  app suite via the matugen templates, and sets the desktop color-scheme. A
  fixed named theme or Match wallpaper off leaves it idle (`ipc/matugen.go`,
  `ipc/wallpaper.go`, `ipc/settings.go`, `matugen/templates/`).
- **The shell now uses configurable frame bars instead of an Atoll bar.**
  Each monitor owns one shared frame scene with independent top, bottom, left,
  and right rails. The stock profile keeps a compact clock at the top and the
  familiar quick settings, workspace, dock, tray, network, and clock flow on
  the left; the other rails are ready to enable in Bar Studio, a section of
  Ryoku Hub (Super+comma), where bounded widgets, menus, and the
  preserved custom surfaces can be arranged and saved through the
  normal configuration pipeline. `ok-frame` and `ryoku-frame` share this
  topology while changing only chrome and metrics. All frame menus, power,
  voice, keyring, and plugin surfaces use one monitor-local manager, which
  handles replacement, input masks, Escape, backdrop, focus-loss, and
  fullscreen closure safely. The retired Atoll renderer and configuration
  migrate to this contract through `ryoku doctor`
  (`quickshell/pill/framebars/`, `hub/quickshell/barstudio/`, `ipc/`,
  `cli/internal/doctor/`).
- **The notification, clipboard, and media panels moved into the quick settings
  sidebar as slide-in pages.** Their standalone frame menus were mostly empty
  surfaces; now the bar's bell and clipboard buttons open the sidebar straight
  onto that page, media rides a Shelf row beside them, and each page loads on
  first visit and stays cached so the first open stays light. The retired menu
  records leave the catalog, the way the clock menu did
  (`quickshell/pill/framebars/menus/`, `quickshell/pill/framebars/widgets/`,
  `framebars/FrameBars.js`, `framebars/MenuCatalog.js`).
- **Sidebar motion speaks one language.** A `push` token (420 ms on an OutQuint
  settle) drives every page transition, and a global `speed` multiplier read
  from performance.json scales the shell's animation in one place; the hover
  bubbles and press dips draw from the same vocabulary
  (`quickshell/pill/Singletons/Motion.qml`).
- **Sidebar cards carry a sumi edge.** A single 1 px light line along the top of
  the tiles, the media and calendar cards, and the docked footer band, like the
  lit edge of layered paper (`quickshell/pill/SumiEdge.qml`).
- **The current calendar cell wears the 力 seal.** The brand mark sits faint behind
  the day number, inside the primary-tinted ring
  (`quickshell/pill/Calendar.qml`).

### Fixed
- **The voice surface no longer records when dictation is off.** The Super+grave
  tap with Voxtype absent opened a wave-mode surface that ran cava on the mic
  and never closed, because the off flag set on the record never reached the
  surface delegate, which read the static config record rather than the live
  one. The live record's open-time fields now reach the delegate, so the surface
  shows a quiet "Dictation off" note, spawns no capture, and auto-dismisses
  (`quickshell/pill/FrameMenuManager.qml`, `quickshell/pill/FrameSurface.qml`,
  `quickshell/pill/VoiceSurface.qml`).
- **Frame surfaces open again, and stay open.** On a real session every menu,
  the power card and both sidebars vanished a few milliseconds after opening.
  A modal surface takes the overlay's exclusive keyboard focus, and the shell
  also ran a `HyprlandFocusGrab` over the same window; Hyprland cleared the
  grab the instant focus moved to the grabbing layer and the clear handler shut
  everything. The grab is gone: the full-screen mask, the backdrop press, and
  Escape already covered dismissal (`quickshell/pill/shell.qml`).
- **The bar accepts clicks.** The overlay declared a `frameBars` property and
  gave the rail host the id `frameBars`; the id shadowed the property, so every
  rail rectangle resolved to zero, the input mask claimed no bar strip, and no
  widget ever saw a pointer. The host is now `frameRails` and the geometry
  reads through `overlay.` (`quickshell/pill/shell.qml`).
- **Rail zones sit where their names say.** Every zone left-aligned its group,
  so a centred clock drifted a third of the screen off-centre and an end group
  never reached the far edge. Zones now hold start, centre, and end, centre
  their widgets on the rail's short axis, and space them evenly
  (`quickshell/pill/RailZone.qml`, `quickshell/pill/FrameRail.qml`).
- **A surface clears its own rail.** Every body was inset by the *top* rail's
  thickness whatever edge it grew from, so left and right surfaces slid under
  the side rails and lost their first characters. The manager now takes a
  clearance per edge and menus draw above the rails, with the body padded off
  its own border (`quickshell/pill/FrameMenuManager.qml`,
  `quickshell/pill/framebars/menus/MenuColumn.qml`).
- **The dock shows applications, not initials.** It rendered the first letter
  of each window class. It now resolves the desktop entry's icon, falls back to
  the window class, and keeps the initial only when neither resolves; a dock
  click no longer fires a menu request for a menu that never existed
  (`quickshell/pill/framebars/widgets/RailDock.qml`).
- **Asking twice closes.** Only power and plugins toggled; every other surface
  re-opened on a second press. A rail button and its `ryoku-shell bar <id>`
  command now read as one toggle, while the daemon-owned keyring and voice
  surfaces still replace their record (`quickshell/pill/FrameMenuManager.qml`).
- **`ryoku doctor` sheds the whole Atoll-era config, not four keys of it.**
  A migrated `shell.json` kept `barStyle`, the bar layout/toggle lists, the
  island knobs, the dyad and washi variants and the sidebar openers: twenty-two
  settings no shipped surface reads. They are all retired now, and the settings
  the shell still reads are left alone (`cli/internal/doctor/doctor.go`).
- **Workspaces, Super+Esc power, and every shell surface work again after a
  Hyprland restart mid-session.** `ipc/daemon.go` read `HYPRLAND_INSTANCE_SIGNATURE`
  once at launch and never refreshed it, and the daemon can outlive its compositor
  (a checkout `deploy.sh` starts it detached with `setsid`; a relogin or crash
  brings up a new Hyprland under a new signature). The stale daemon kept the dead
  instance's signature and the new login's daemon exited on "a daemon is already
  running", so the incumbent stayed in charge and supervised every Quickshell
  child (`qsEnv` inherits its env) against the dead Hyprland IPC socket: the
  workspace indicator froze (no events; its `hyprctl activeworkspace` fallback hit
  the dead socket too) and every monitor-aware command (power, launcher, mixer,
  ...) resolved no active monitor. The daemon now reports its launch-time instance
  over a `signature` command, and a starting daemon takes over an incumbent bound
  to a different instance -- quit it, wait for the socket to free, rebind -- so the
  login-time daemon always wins and reconnects the shell to the live compositor. A
  same-session double-start still refuses (`shouldTakeOver`, `daemonSignature`,
  `quitStaleDaemon`; covered by `TestShouldTakeOver`, `TestSignatureCommand`).
- **The screen recorder captures the microphone out of the box.**
  `pill/RecordHud.qml` defaulted `optMic` to false, so a Quick capture recorded no
  voice; it now defaults on (desktop audio stays opt-in) and the pre-record chooser
  still offers a one-tap disable. The backend already selects the default PipeWire
  source.
- **Matugen theme failures are no longer silent.** `ipc/wallpaper.go`
  (`renderApps`) swallowed matugen's exit with `_ = …Run()`, so a failed GTK/Qt
  fan-out (missing palette cache, unreadable template) produced nothing with no
  indication -- the "matugen was enabled but generated no themes, and I couldn't
  tell why" report. It now logs matugen's output on failure and logs a missing
  palette cache, and pre-creates the output dirs to keep matugen's own
  "folder doesn't exist" warnings out of the log. Generation itself is intact:
  matugen 4.x creates missing dirs and the shipped templates render GTK+Qt
  correctly (verified live).
- **Weather location now reaches the launcher and desktop widget.** Changing the
  location in Settings updated the pill, but the launcher's and widget's Weather
  singletons never read the explicit `weatherLocation`: they read the shared
  `~/.local/state/ryoku/weather-loc.json` once at startup (no file watch), and
  their IP-locate wrote a query-less entry that clobbered the pill's query-keyed
  cache, so the launcher kept showing the previously-located city even after a
  restart. Both are now live consumers of the pill's authoritative cache: they
  `watchChanges` and re-read on every update, and no longer write it (the pill is
  the sole resolver/writer), so a location change reaches all three surfaces at
  once (`launcher/Singletons/Weather.qml`, `widgets/Singletons/WeatherData.qml`).

### Added
- **Folder icons follow the wallpaper.** Every palette change now retints the
  file-manager folders to the same accent the shell and GTK use. A helper
  (`hyprland/scripts/ryoku-cmd-folders`) maps the accent to the nearest Papirus
  folder colour and builds a ~300K icon theme under `~/.local/share/icons` that
  inherits Papirus-Dark and overrides only the folder icons with Papirus's
  matching colour set, so it needs no root and never `.pacnew`s the packaged
  theme. A matugen `post_hook` (`shell/matugen/config.toml`) reruns it on every
  palette change, so both follow-wallpaper and fixed-scheme paths retint folders
  with no daemon wiring. Each run writes a freshly-named copy and selects it, so
  running GTK apps (Nautilus, Thunar) load the new colours in one step and
  recolor live -- no reopen, no wrong-colour flash, no stale icon cache.

- **The recorder sidebar gains a Discord toggle: a Quick capture auto-shrinks to
  fit a chat.** With it on, a finished Quick recording is re-encoded to a
  best-effort 10MB or under by a two-pass x264 pass that keeps the native
  resolution and the audio, so the clip drops straight into Discord. It only
  touches Quick captures (Studio stays full quality for the editor), leaves a
  clip already under the limit untouched, retries with a smaller budget if a
  pass overshoots, and replaces the file in place once the smaller result is
  verified. The toggle lives in the sidebar Recording deck with a one-line
  summary; the bitrate split (video budget from duration and target size, audio
  scaled down only when the budget is tight) follows iNiR's compress-discord
  approach (`hyprland/scripts/ryoku-cmd-discord-compress`, `pill/DeckRecord.qml`,
  `pill/Singletons/Recorder.qml`, `pill/RecordHud.qml`, `pill/GlyphIcon.qml`).

- **A dual-edge floating-island bar (`dyad`), ported from Jules3182's dotfiles.**
  Islands ride the top AND bottom screen edges at once: the top carries the 力
  logo (opens the app launcher), the focused window title, a centred day / time
  / date, and
  calendar / clipboard / weather / network / bluetooth / volume / power; the
  bottom carries live CPU / RAM / GPU / net throughput, the occupied-workspace
  grid, and now-playing. Two surfaces via `dyadVariant`: `faithful` (dark
  translucent capsules, the reference) and `ryoku` (grainy paper-black square
  chips, bone ink, Space Grotesk). The frame stays a thin hairline on both edges
  (frame on or off) and both strips reserve their band, so windows tuck under the
  islands instead of behind them; every module taps our own popouts (grown from
  the module's own edge) and reads our own singletons, with SysStats gaining
  kernel-native GPU-busy and network-throughput readings. Selectable from
  Settings' bar-style gallery with its own look toggle (`pill/DyadBar.qml`,
  `pill/shell.qml`, `pill/Singletons/Config.qml`, `pill/Singletons/SysStats.qml`).
- **The Super+Tab overview reads the scrolling layout and takes a right-click to
  enter a workspace.** Each workspace cell now maps its windows against their
  bounding box unioned with the monitor viewport, not the viewport alone: a normal
  (dwindle/master) desktop is unchanged, but a scrolling-layout workspace -- an
  infinite horizontal tape whose off-screen columns sit far past the monitor edge
  -- is shown whole, uniformly scaled into a letterboxed band with the on-screen
  slice framed and a scroll marker, instead of every off-view window crushed onto
  the edge. Right-clicking anywhere on a cell (a window, a gap, or the "+") now
  enters that workspace, so a packed cell is still one click to switch to, while
  left-click keeps focusing the exact window it hits
  (`quickshell/overview/WorkspaceCell.qml`, `quickshell/overview/Overview.qml`).
- **Every bar skin caps the now-playing width, aurora goes niri-clean, and the
  band faces are rebalanced around a real music section.** The music module could grow its title until it
  crossed the centred clock or a neighbouring cluster on the flat (inir / aurora /
  angel), triptych, atoll and delos skins; each now caps its `maxW` to the room
  beside its neighbours (the band skins and washi already did), so a long track
  name elides instead of overlapping. `aurora` drops its layered translucent-glass
  gradient and cream sheen for one flat niri-style tone with a crisp hairline and
  flat borderless modules -- no more weird glassy layering. The reference / native
  band faces (noctalia, caelestia, aegis, stele, triptych) were rebalanced so the
  right cluster no longer overloads and hides the centred clock: the now-playing
  chip and the CPU / RAM / temp stats move to the left beside the workspaces (a
  real music section, matching the flat and nacre skins), the window title elides
  to the room left before the clock, and the right keeps status / weather /
  toggles / tray / power. The delos island re-centres on its docked edge instead
  of cramming into the corner (`pill/Bar.qml`, `pill/BarModule.qml`,
  `pill/AtollBar.qml`, `pill/DelosIsland.qml`, `docs/bar.md`).
- **A power/session popup that warps out of the top-right frame corner.** Super+
  Escape and every bar power button now open one shared card (`qs -c power`)
  instead of a per-skin popout. It is a resident surface, kept warm and hidden,
  so it opens instantly -- like a sidebar -- rather than cold-starting a process
  on every press. It shows the current wallpaper as a live hero (the clip plays
  when the desktop wears one), the logged-in user with uptime, and the session
  actions: Lock and Sleep tap, Logout / Restart / Shutdown are hold-to-confirm, a
  bone plate ramping up under the glyph so one stray click never reboots the box.
  Beta-18 paper and ink with a 力 seal, Space Mono vitals and a scannable
  barcode; the only colour is the wallpaper itself. It scales up from the
  top-right corner its button lives in and collapses back into it. The card and
  its video decoder build only while open, and the still poster shows instantly
  while the clip fades in behind it, so a hidden popup holds no decoder
  (`quickshell/power/`, `ipc/daemon.go` keeps it warm and routes to it,
  `quickshell/pill/shell.qml` points every skin's power trigger at it).

### Changed
- **The GTK / GUI-app palette fan-out is now a toggle, and reaches GTK 3 too.**
  matugen's app templates split into `matugen/config.toml` (the always-on core:
  kitty, Hyprland borders, btop, Qt) and `matugen/apps.toml` (GTK 3 / GTK 4),
  the latter rendered only when "Theme apps" is on (theme.json `themeApps`,
  default on so existing installs keep themed apps); off, the daemon blanks the
  generated `gtk.css` so GTK / libadwaita apps revert to stock Adwaita. The
  shared GTK template now carries the classic GTK 3 `@theme_*` names beside the
  libadwaita ones, so GTK 3 apps follow the palette and not just GTK 4
  (`matugen/config.toml`, `matugen/apps.toml`,
  `matugen/templates/gtk-colors.css`, `ipc/wallpaper.go`).
- **The shell ships cheap on RAM by default: idle surfaces free their whole
  process.** The launcher, workspace overview and the RyoLayer widget board are
  on-demand now (they start on their keybind, not at login), and they unload
  after an idle grace like the visualiser (when silent) and the desktop widgets
  (when covered); all these unloads now default ON. A desktop at rest holds only
  the bar and the daemon, about 330 MB instead of ~900 MB across six resident
  processes. Turn an unload off per surface in Ryoku Settings > Performance to
  keep it warm. RyoLayer with a pinned widget still starts at login to show it
  (`ipc/daemon.go`, `ipc/idlewatch.go`, `ipc/audiowatch.go`, `ipc/widgetwatch.go`).
- **RyoLayer builds its editing slots only while the board is open.** A ryolayer
  kept resident for a pinned widget no longer holds a hidden slot per widget;
  slots read their geometry live off `ryolayer.json`, so a reopen rebuilds them
  in place (`quickshell/ryolayer/Board.qml`, `quickshell/ryolayer/shell.qml`).

### Fixed
- **Screenshots work across two monitors again.** ryoshot stitched a spanning
  capture from per-monitor grabs taken at each monitor's device pixels, so on a
  mixed-scale multi-head setup the HiDPI slice came out oversized and the seam
  landed wrong. Each slice is now grabbed at its logical size onto one logical
  canvas (`lib/coords.js` `stitchPlan`, unit-tested in `lib/coords.test.mjs`),
  and the grab waits for each overlay's screencopy to freeze and retries a
  transient miss instead of aborting the whole shot -- a second monitor that
  froze a few frames late no longer breaks the capture (`ryoshot/shell.qml`,
  `ryoshot/Overlay.qml`).
- **The atoll Thickness control resizes the islands across its whole range, not
  just the top third.** atoll floored its band at the islands' minimum height, so
  the lower half of the Thickness slider (18 to ~34) all mapped to that one floor:
  lowering did nothing, and raising did nothing until the value crossed it. The
  band now maps linearly from the control's minimum, so every step from 18 to 48
  visibly resizes the islands (`pill/Singletons/Config.qml` adds `barBandBase`;
  `pill/shell.qml` uses it for the drawn band and the window reserve).

- **Frame-off bar popouts melt shut cleanly instead of leaving a shrinking bump,
  and open from their module without clipping off the screen.** On a frame-off skin
  (atoll, and the flat iNiR skins) a popout is a standalone floating blob with no
  frame band to melt into. On close it shrank to an opaque nub above the bar -- a
  bump -- because a blob in the shared field cannot fade. The welded skins already
  avoid this with a burial that retracts the blob's inner face one smoothing-depth
  in, so the shape hits zero size before it can strand a metaball fillet; frame-off
  popouts now reuse that same burial (the weld neck stays off, so no bridge across
  the empty band), so they melt shut with no nub while staying a blob.
  Separately, a popout opening from an edge module (battery or network on the
  right) fused flush to the screen edge like a framed skin and clipped its own
  controls off; with no frame wall to fuse into it now stays inset and fully
  on-screen (`quickshell/pill/popouts/Popout.qml`).

- **Wi-Fi login works from the bar on every skin, not just from Ryoku Settings.**
  The bar's network popout was never in the keyboard-focus list, so its inline
  password field could not receive typing -- only washi (Wi-Fi via the link
  surface) and the Hub worked. `network` now takes keyboard focus like the other
  input popouts, so a secured network's password can be typed and the connect
  (`nmcli --ask`, the same backend everywhere) goes through
  (`quickshell/pill/shell.qml`).

- **The atoll volume popout shows how to switch audio devices.** Output and input
  rows already promoted to default on tap, but only a hover cursor hinted it;
  non-default rows now show a bone-outline USE chip on hover (mirroring the
  DEFAULT chip on the active device), so changing the output or the microphone is
  discoverable (`quickshell/pill/popouts/AtollVolumePopout.qml`).

- **Frame-off is flat now: the frame corners square off.** With the frame
  disabled the border already collapsed flush, but the inverted frame rect kept
  its `frameRadius`, leaving four curved frame-surface cut-outs at the screen
  corners. The radius drops to 0 when the frame is off. (Window corners round via
  Hyprland `decoration:rounding`, a separate knob on the Hub's Look page; set it
  to 0 for fully square windows to match.)

- **atoll gained input-device switching, a bar power icon, and a look that
  saves.** The atoll volume popout listed only outputs; it now has an Input
  section (tap a microphone to make it default, its fader sets the level),
  mirroring Output. The atoll bar's left island gained a power icon that opens
  the session popout (lock / sleep / restart / power), which atoll previously
  reached only through the battery popout. And the atoll look picker
  (`atollVariant`) now persists: it was in the Settings schema but missing from
  the Hub's store, so the choice was dropped on save.

- **Edge-panel hover corners are reachable on a multi-monitor shared edge.** A
  panel arms only when the pointer reaches the corner where it
  clamps, but on a shared edge between two screens the pointer crosses to the
  neighbour before it can clamp, so that corner never armed. Each overlay now
  detects a flush-adjacent screen and, on that shared axis only, opens the arming
  reach to the whole corner while any axis that still clamps keeps its tight 6px
  reach; the 150ms dwell is unchanged, so a corner is never armed before it is
  reached. Single-monitor behaviour is identical.

- `ryolayer/Singletons/Eq.qml`: toggling the equalizer switch now takes effect.
  `setEnabled` wrote `eq.json` and immediately ran `ryoku-eq apply`, but the
  FileView write was async, so `apply` re-read the file before the new flag
  landed and started/stopped the wrong way; the switch appeared to do nothing.
  The eq.json FileView now sets `blockWrites: true`, so the write completes
  before `apply` runs.
- **Bars no longer show a wrong workspace number (usually "9") on a fresh shell.**
  This Hyprland fork answers the workspace resync socket in a shape quickshell
  0.3.0 cannot parse (see `Singletons/Fullscreen.qml`), so
  `Hyprland.focusedWorkspace` is null on a fresh instance until the first live
  focus event. The delos island fed that null straight to the workspace strip as
  `-1`, and the strip's desktop-group math (`base = floor((id-1)/10)*10`)
  rendered `-1` as "9" (and `0` as "10"), so a bar shown before you first switched
  workspaces displayed a bogus active number until the next switch. The bar skins
  hid it behind their own `hyprctl activeworkspace` seed; the island had none. The
  current workspace id now comes from one `Workspaces` singleton that seeds the
  truth from `hyprctl`, re-seeds while the live focus is still missing, and prefers
  `focusedWorkspace` once it exists, so the seed no longer lives in two places and
  every skin reads the same id. Verified live: on a fresh restart parked on ws 3
  the island and the stele strip both show 3, and both track switches
  (`quickshell/pill/Singletons/Workspaces.qml`, `quickshell/pill/Bar.qml`,
  `quickshell/pill/DelosIsland.qml`).
- **The App Launcher's backdrop blur no longer flashes a frame of frost on open
  at the lowest setting.** With blur set to 0, opening the palette still flashed
  frost for ~one frame: the launcher's layer is frosted by a compositor layer
  rule the instant it maps (using the global blur), and the launcher only forced
  that off a beat later (an async probe, then an eval), so the desktop behind the
  palette blurred briefly before clearing. At 0 the launcher now takes a
  `launcher-noblur` layer namespace the blur rule does not match, so its backdrop
  is never frosted (nothing to flash) and the global blur is left untouched (the
  workspace overview still needs it); blur > 0 keeps the `launcher` namespace and
  the forced strength. The blur layer rule is scoped to the exact `launcher`
  namespace and a separate no-anim rule covers both. Also reset the global blur
  that the old force/restore had drifted to disabled, which had quietly dropped
  the overview's frost. Verified live by burst-capturing the open at blur 0 with
  global blur forced on: the first frame is sharp, where it was fully blurred
  before (`quickshell/launcher/shell.qml`, `hyprland/modules/decoration.lua`).
- **The App Launcher's backdrop blur no longer flickers on close.** The
  write-ordering fix stopped the blur stranding on, but the restore still fired
  the instant the palette began closing, while its window stays mapped and fading
  over the desktop for the whole close morph (Motion.window): the global blur was
  torn down at the first frame of the close, snapping the wallpaper sharp behind
  the still-visible palette. The restore now waits out the morph, so the frost
  holds for the palette's entire exit and drops only once it has unmapped; a
  re-open cancels the pending restore, so a rapid toggle keeps the frost without a
  blink. Verified live by tracing `decoration:blur` against the launcher layer's
  mapped state across a close (`quickshell/launcher/shell.qml`).
- **The first-run welcome fits a 720p screen.** The window rule floats it at
  1180x760 with a 980x640 minimum pinned in QML, so a small (or scaled-down
  low-res) screen cut off the tour's controls. Like the Settings window, it now
  clamps its maximum size to the screen it is on and lets Hyprland centre the
  clamped result in the usable area; roomy screens are unchanged
  (`quickshell/welcome/shell.qml`).

### Added
- **A brightness control in the System (right) sidebar, multi-monitor aware.**
  Below the volume fader, a brightness fader drives the internal backlight
  (`brightnessctl`) plus one fader per external DDC monitor (`ddcutil detect`), so
  a laptop shows one clean fader and a multi-head rig gets a labelled fader each
  (`BrightnessControl.qml`). `Singletons/Devices.qml` now owns the internal
  backlight alongside the external monitors it already tracked, and runs `ddcutil
  detect` when the sidebar opens (nothing called it before, so external brightness
  never populated). Writes debounce so a drag never floods i2c or brightnessctl.

- **A new `washi` bar skin: a floating warping pill, ported from Ricelin.**
  Ryoku forked from Gakuseei's Ricelin long ago, then diverged to the bar + frame
  + delos model; `washi` brings back Ricelin's signature. A small pill rides
  top-centre and warps in place into full surfaces (media, calendar, clipboard,
  mixer, network + bluetooth, power, resources, notifications, workspaces, and a
  wallpaper strip on Ryoku's own switcher), each surface growing out of the body
  on the liquid morph curve as its content cross-fades in, the Ame flame docking
  to each. At rest it shows a glyph, the clock and a breathing flame bead; hover
  expands to workspaces, date and quick-surface icons. It reuses Ryoku's existing
  PillSurfaces, Ame flame and Motion/Theme tokens, routes the existing surface
  keybinds and the `pill` IPC to warp instead of opening an edge popout, and
  reserves a top strip so windows tuck below it. `washiVariant` picks the look:
  `ryoku` (the 力 mark, Space Grotesk, paper-ink) or `ricelin` (faithful: the 時
  kanji and JetBrains Mono). Both selectable in Settings -> Shell -> Bar
  (`quickshell/pill/WashiPill.qml` + the `*Surface.qml` wrappers,
  `Singletons/Config.qml`, `quickshell/pill/shell.qml`).
- **A new `atoll` bar skin: a floating multi-island bar with ilyamiro's popouts,
  ported from ilyamiro's nixos-configuration.** Frame-off, a row of dark rounded
  islands rides the wallpaper and cascades up on startup: search + settings,
  numbered workspace pills with a bone chip sliding behind the active one, a
  now-playing media island, the clock + typewriter date + weather centred, and
  bright status chips (wifi / bluetooth / volume / battery) that invert to bone
  plates when on, plus the tray. Its popouts are faithful ports of ilyamiro's own,
  re-homed on Ryoku's frame-blob surfaces and Motion/Theme tokens: a radial
  network/bluetooth orbit with a wifi|bt toggle, a month grid with an hourly
  weather sun-arc and condition rings, a 10-band EQ music player (wired to
  `ryoku-eq`) with a spinning vinyl and presets, liquid-fill CPU/RAM/temp/disk/net
  cards, a battery ring with brightness/volume faders and session controls, and a
  hero volume orb. Each popout is a transparent content Item swapped in per skin
  by a Loader in the shared popout hosts, so the existing hover/click triggers,
  keybinds and `pill` IPC open them unchanged; settings route to the Hub.
  Selectable in Settings -> Shell -> Bar -> Style, with Ricelin (Gakuseei) and
  ilyamiro credited on the Hub credits page. Verified live: the bar and its
  popouts render on the running compositor (`quickshell/pill/AtollBar.qml`,
  `quickshell/pill/AtollWorkspaces.qml`, `quickshell/pill/AtollStatus.qml`,
  `quickshell/pill/popouts/Atoll*Popout.qml`, `Singletons/Config.qml`,
  `Singletons/Silhouette.qml`, `quickshell/pill/shell.qml`, `quickshell/pill/Bar.qml`,
  `../hub/quickshell/schema/ShellSettingsPage.js`, `../hub/quickshell/pages/CreditsPage.qml`).
- **The band skins get a reorderable modular layout (iNiR's modular bar,
  ported).** On noctalia / caelestia / aegis / stele the left, centre and right
  clusters are data-driven from `barLayoutLeft` / `barLayoutCentre` /
  `barLayoutRight` (ordered module-id lists), edited from Settings -> Shell ->
  Bar -> Layout, so a module reorders, drops, or moves between clusters. It is
  opt-in and zero-regression: an empty zone keeps the classic hardcoded
  arrangement untouched; customise a zone and `BarModularFace` renders that
  skin's own module treatment from the data. The bespoke skins (triptych, nacre,
  the flat iNiR set, delos) keep their designed layouts. Verified live reordering
  on stele and caelestia and confirming the empty default is byte-identical to
  before (`quickshell/pill/BarModularFace.qml`, `quickshell/pill/Bar.qml`,
  `quickshell/pill/Singletons/Config.qml`, `../hub/quickshell/schema/ShellSettingsPage.js`).
- **The bar carries weather, quick-toggles and a special-workspace cue, and the
  user adds or removes what it shows.** A weather module (`BarWeather`, condition
  glyph + temperature off the `Weather` singleton) opens a compact `WeatherPopout`
  (current reading, hourly strip, daily forecast) from the bar edge, with a
  `weather` IPC for keybinds. A placeable quick-toggle module (`BarToggle` /
  `BarToggles`) carries wifi / bluetooth / mic / do-not-disturb / caffeine /
  night-light switches, accent-lit while on; their state and actions live in a new
  shared `Toggles` singleton that also backs the System deck's control tiles, so
  the wifi/mic/night probes and toggle logic exist once, not twice (`DeckControls`
  was refactored onto it). A special-workspace cue (`BarSpecialWs`) names an active
  Hyprland scratchpad and clears when it closes, tracking the `activespecial`
  event. All three, plus the existing title/media/status modules, toggle from
  Ryoku Settings -> Shell -> Bar -> Content (`barShowWeather`, `barShowSpecialWs`,
  a `barToggles` multi-select). Present on every skin, verified live
  (`quickshell/pill/Bar*.qml`, `quickshell/pill/Singletons/Toggles.qml`,
  `quickshell/pill/popouts/WeatherPopout.qml`, `../hub/quickshell/schema/ShellSettingsPage.js`).
- **The flat iNiR skins carry iNiR's per-module character, recoloured to
  bone-and-ink.** `angel` finally has its signature: modules are raised keys with
  a hard accent offset shadow (the iNiR "escalonado" -- no blur, deepening on
  hover) the shell's `shadowHard`/`shadowOffset` tokens described but the bar never
  used; `inir` is a clean flush TUI status-line, `aurora` refined glass. The
  treatments live on `BarModule` so no skin re-rolls them (`quickshell/pill/BarModule.qml`).
- **The delos island is a contextual dynamic island (ActivSpot port).** Its face
  follows the live context -- now-playing (art + title + transport), a
  screen-recording tally (pulsing dot + timer), or a Discord voice call (glyph +
  timer) -- and spring-morphs to fit, falling back to the clock/modules when idle.
  A second active context rides beside it as a minibubble (a satellite blob melding
  into the same field), and a timer rotates which holds the island's face. Verified
  live morphing music <-> idle and the music+recording dual-bubble
  (`quickshell/pill/DelosIsland.qml`).
- **matugen fans the palette across the whole app suite.** A scheme apply (or a
  wallpaper change in follow mode) now renders GTK (libadwaita), Qt (qt6ct), and
  btop from the same colours as kitty and the Hyprland borders, through matugen
  as the shared templating engine. The control plane authors `colors.json` for
  the fixed schemes and wallust still extracts it when following the wallpaper;
  matugen then templates every external app from that one palette, so the
  grainy-mono default and any rice reach past the shell into the apps. GTK apps
  get a colour-scheme nudge to re-read. New `matugen/config.toml` and
  `matugen/templates/` (kitty, hypr, GTK, Qt, btop), shipped as a hard `matugen`
  depend beside wallust; btop gains a shipped `apps/btop/btop.conf` and
  `qt6ct.conf` points at the generated scheme (`ipc/wallpaper.go`,
  `../hub/backend/schemes.go`).
- **Launcher: an "@" prefix tunes a live lofi radio.** `@` lists the stations
  -- Lofi Girl and Chillhop Radio (YouTube 24/7 streams), SomaFM Groove Salad
  and Fluid (plain Icecast) -- `@lofi` puts Lofi Girl on air, `@stop` (or the
  row's Stop) tunes out. The engine (`ryoku-cmd-radio`) resolves a channel's
  /live page with yt-dlp at play time -- pinned video ids rot whenever the
  stream restarts -- pulling the stream's own thumbnail in the same call, so
  the card wears the broadcast's real artwork (direct stations carry their
  published covers; no iTunes guessing for a radio). When YouTube or yt-dlp is
  having a day, each YouTube station falls back to its paired Icecast one,
  saying so in the row and on the card.
  A detached supervisor re-resolves and reconnects when the stream drops (the
  resolved URLs expire after a few hours), so the radio survives everything
  except an explicit stop. On air, the now-playing surfaces wear a broadcast
  coat instead of the track dress: a pulsing ON AIR tally and station plate on
  the launcher card, "● LIVE / 24/7" where elapsed/total would be, and no
  seekbar anywhere -- a broadcast has no position, so the pill popout and
  sidebar retire their scrubbers too (the cava wave carries the motion). When
  other music starts, the radio doesn't fight it: a collision watcher sets it
  aside (live wallpapers, which are mpv on the players bus too, never count as
  music) and a slim parked-radio chip keeps it one tap from returning --
  RESUME restarts the stream, × lets it go. Playback is mpv + mpv-mpris (new
  `ryoku-desktop` deps with yt-dlp), so the radio is an ordinary MPRIS player
  everywhere else. New `lib/radio.js` (+ tests), `Singletons/Radio.qml`,
  `providers/radio/RadioTuner.qml`, `RadioAside.qml`; engine contract pinned
  by `tests/radio-engine.sh`.
- **Low Power mode: one Ryoku Settings toggle strips every heavy effect so a weak
  GPU runs the shell without lag.** New Performance page switches, all off by
  default and written to `~/.config/ryoku/performance.json`: **Low power mode**
  (the master -- implies all four below), **Reduce motion** (collapses every
  `Motion` duration to 0 so transitions cut instantly and stop forcing per-frame
  repaints), **Disable blur**, and **Disable shadows**. The blur/shadow switches
  cut both the shell's own passes AND the compositor's: `hyprland/modules/
  decoration.lua` now reads the same flags and gates `blur`/`shadow` (plus the
  launcher/overview backdrop-blur layer rules), and the toggle fires `hyprctl
  reload` so it applies at once; on login the Lua reads it on first parse. The
  master and each switch are OR'd in a derived `Performance` singleton, so
  consumers read `blurDisabled` / `shadowsDisabled` / `motionReduced` /
  `pillFrozen`, never the raw flag. Wired through: pill bead
  (`pill/Ame.qml`, `pill/Singletons/Performance.qml` + `Motion.qml`), the
  now-playing art blur (`launcher/NowPlaying.qml` + new
  `launcher/Singletons/Performance.qml`, `launcher/Singletons/Motion.qml`), the
  visualiser bloom + freeze (`visualizer/Visualizer.qml`,
  `visualizer/Singletons/Performance.qml`), the desktop-widget drop shadows (new
  `widgets/Singletons/Performance.qml`, `widgets/WidgetSlot.qml`,
  `widgets/WidgetMenu.qml`), the overview motion (`overview/Singletons/Motion.qml`),
  the compositor (`hyprland/modules/decoration.lua`), and the Hub Performance page
  (`hub/quickshell/PerformancePage.qml`).
- **Optional shell components can be turned off entirely.** A `"disabledComponents"`
  array in `~/.config/ryoku/performance.json` (any of `launcher`, `visualizer`,
  `widgets`, `overview`; `pill` is always on) stops the daemon from ever starting
  those processes, at boot or on a keybind -- the Ryoku answer to "disable what
  you don't use" for someone who never opens a surface, so it costs zero rather
  than parking and respawning. A missing key disables nothing (`ipc/daemon.go`
  `componentDisabled`/`parseDisabledComponents`).
- **The launcher and workspace overview can free their memory when idle, opt-in.**
  Both stay resident-and-hidden for an instant open -- a full Qt/jemalloc process
  (~300 MB RSS, ~110-160 MB PSS) each, drawing nothing. New Performance toggles
  let the daemon SIGTERM a palette after 60 s hidden and respawn it on the next
  open; the palettes report their open state over a new `state` IPC and the
  existing `ipcCall` retry covers the cold start, so the open still lands. Off by
  default, mirroring the visualiser and widget unload gates (`ipc/idlewatch.go`,
  `ipc/daemon.go`, `quickshell/launcher/shell.qml`, `quickshell/overview/shell.qml`,
  Hub `PerformancePage.qml`; keys `unloadLauncherWhenIdle`, `unloadOverviewWhenIdle`).
- **Supervised Quickshell processes launch with jemalloc tuned to hoard less idle
  memory.** Quickshell links jemalloc, whose default `narenas` is 4x the CPU count
  (64 on a 16-thread box) and which only returns freed pages to the OS on later
  allocation activity, so an idle shell keeps every dirty page mapped. The daemon
  now hands each `qs` it starts
  `MALLOC_CONF=narenas:2,background_thread:true,dirty_decay_ms:5000,muzzy_decay_ms:5000`
  (a user-set `MALLOC_CONF` still wins), capping arenas and running a background
  thread that purges freed pages on a short decay even while idle. Bounds RSS
  growth over a long session more than it cuts the fresh-idle figure
  (`ipc/daemon.go` `qsEnv`/`jemallocConf`).
- **Three flat frame-off bar styles ported from snowarch's iNiR: `inir`,
  `aurora`, `angel`.** Each is a flush, full-width bar at the screen edge with
  borderless modules (seal, workspaces, stats and now-playing left; the clock
  centred; status and tray right), painting its own surface instead of riding
  the frame band, and no lobes. `inir` is a solid TUI panel with hairline cell
  separators; `aurora` is translucent glass the wallpaper shows through with a
  soft top sheen (translucency, not a gaussian frost: a Wayland layer cannot
  blur its live backdrop); `angel` is an opaque brutalist panel with a heavy
  base border and a bright inset top edge. Meant for the frame off; pick them in
  Ryoku Settings, Shell (`Bar.qml`, `shell.qml`, `Singletons/Config.qml`,
  `popouts/Popout.qml`, and the Hub `ShellSettingsPage.qml`).
- **The desktop mark and name are now user-overridable across the shell.** Every
  力 seal in the chrome (the bar, launcher, overview, the pill deck and popouts,
  desktop widgets and the calendar, the wallpaper switcher, ryoshot's watermark,
  and the welcome tour) renders through a shared `BrandMark` that reads a new
  `~/.config/ryoku/brand.json`: a short text/glyph mark (default 力), or a custom
  SVG/PNG logo (tinted to the accent via `ColorOverlay`, or shown as-is), plus the
  desktop name ("Ryoku" by default) in the welcome copy. Ryoku's own apps (the
  Hub, ryo* apps) keep their brand and ignore it. Edit it in Ryoku Settings,
  Shell, Global (`BrandMark.qml` per app, each `Singletons/Config.qml` and
  `Theme.qml`, and the rewired seals across
  pill/launcher/overview/widgets/wallpaper/welcome/ryoshot).
- **The recorder island is now the single entry point for capture.** The 力
  deck's Record button no longer drops a mode menu; it opens the floating
  island in a pre-record chooser. The capture toggles (screen or region,
  desktop audio, microphone) moved into that chooser, next to three actions.
  **Quick** and **Studio** both capture with gpu-screen-recorder (clean on
  Wayland, no screen-cast portal double-prompt); **Edit** opens **ryomotion**
  (the OpenScreen-based editor, its own package) to import a clip. Quick morphs
  the island into the live control bar and saves a plain recording; Studio also
  samples the cursor, writes ryomotion's `<clip>.cursor.json` sidecar, and opens
  the clip in the editor on stop, so its automatic cursor-follow zoom still works
  (`RecordHud.qml`, `DeckRecord.qml`, `Singletons/Recorder.qml`,
  `ryoku-cmd-screenrecord`, `ryoku-cmd-studiorecord`, `shell.qml`).
- **Region recording shows a live boundary and works for Studio too.** Picking a
  region now dims everything outside it while you record -- a click-through
  overlay (`RegionOverlay.qml`) that stays up for the whole capture, so you can
  keep moving windows around the box while only the region records. Both Quick
  and Studio honour it (Studio used to always catch the full screen), and Studio
  re-bases its cursor sidecar to the region so auto-zoom maps inside it. The box
  the picker drew lives on `Recorder.regionGeom`, shared by the overlay and the
  recorder, and gsr crops to exactly that box (`RegionOverlay.qml`,
  `Singletons/Recorder.qml`, `RecordHud.qml`, `shell.qml`, `ryoku-cmd-studiorecord`).
- **`ryoku-shell system` toggles the right (System) sidebar**, so it can be
  bound like the left `toolkit`/`sidebarLeft`. `Super+Alt+D` uses it; the daemon
  maps the verb to the pill's existing `sidebarRight` handler (`ipc/daemon.go`).
- **The desktop visualiser gains four new looks: a stiff line, LED segments, a
  radial ring and a morphing circle, plus peak caps and a frame budget you
  control.** Beside bars, dots and the filled wave the spectrum now draws as a
  **line** (a stiff angular readout with its own glow that snaps where the wave
  flows), **segments** (a lit LED stack per band), a **radial** ring of bars
  around a pulsing centre, and a **circle** (a closed blob whose radius breathes
  with the music). New per-look controls: render **fps** (30 by default, up to
  60, with cava sampled at the same rate so nothing is computed twice),
  **smoothing** and **sensitivity**, falling **peak caps**, and the **segments**
  count, all live from `visualizer.json` (`Visualizer.qml`,
  `Singletons/Config.qml`, `Singletons/Spectrum.qml`, `shell.qml`).
- **An adaptive governor keeps the visualiser cheap under load.** When the render
  timer slips behind for a sustained stretch (a busy machine or a heavy pick),
  the engine steps down in tiers: it lowers the frame rate, drops the bloom
  buffer and reflection, sheds the peak cache, and folds segments back to bars,
  then climbs back when headroom returns. It throttles the cost, never the
  spectrum, so the desktop keeps drawing (`Visualizer.qml`).
- **Ryoshot gains a Beautify editor (the 力 button), sharing-first.** After a
  capture, the toolbar's 力 button opens a full editor with a frosted, textured
  chrome (the launcher's grainy look): a live canvas beside a grouped panel that
  uses the right control for each job. Background is a thumbnail grid of gradient
  presets plus Solid / custom Gradient (two colours + angle) / Image / None
  (transparent); Frame has padding, roundness and a coloured border; Shadow has
  strength, blur, distance and a direction dial; plus Adjust (brightness /
  contrast / saturation) and a Ratio row with social formats (X, Instagram,
  Story, LinkedIn, YouTube, Pinterest) and an optional 力 + `user@RyokuArch`
  watermark. Copy or Save
  through the same path as a plain shot, so it matches the desktop and needs no
  new dependency (`Beautify.qml`, `Slider.qml`, `Dial.qml`, `Toolbar.qml`,
  `shell.qml`).
- **Beautify presets with a savable default.** A PRESETS row offers one-tap
  looks (Ember, Ocean, Sunset, Mono, Paper, Bare). *★ Set as default* writes the
  current look to `~/.config/ryoku/ryoshot-beautify.json`, so every later capture
  opens already styled without re-tuning; with a default set, the annotate toolbar's
  Copy and Save bake it in and export directly, no editor needed. *Reset* strips to a
  plain image, and the shadow casts the way the dial points (`Beautify.qml`, `shell.qml`).
- **Ryoshot annotation gains a magnifier, counters, pixelate redaction and a
  hand-drawn style.** The toolbar adds a **magnifier** loupe (drag a circle that
  zooms the shot beneath it, ringed), a numbered **counter** stamp (click to drop
  1, 2, 3… badges that scale with the pen width), a **pixelate** region for
  redaction (a mosaic over the frozen shot, beside the existing blur), and a
  **sketch** toggle that renders rectangles, ellipses, lines and arrows with a
  smooth hand-drawn stroke (`Toolbar.qml`, `Icon.qml`, `AnnLayer.qml`,
  `Overlay.qml`, `shell.qml`).
- **Beautify HD ×2 export (opt-in AI upscale).** A SHARE toggle runs the export
  through the GPU (`waifu2x`, no denoise so text stays crisp) to double the
  resolution before Copy/Save. Off by default and saved with your default, so it
  can bake in automatically; it skips already-large shots and falls back to the
  plain grab when the tool is absent (`Beautify.qml`).

### Fixed
- **The App Launcher's backdrop blur no longer strands the compositor blur
  forced-on after the palette closes, and stops flickering on the way out.** The
  launcher drives the global Hyprland blur (a single knob, no per-layer size) to
  the App Launcher page's strength while open and restores the prior blur on
  hide. The force (open) and the restore (close) were two independent
  fire-and-forget `hyprctl eval` calls with no ordering guarantee, so on a slower
  or loaded compositor the restore could reach it before the force and leave blur
  stranded on after close (the reorder itself reads as a flicker); a fast desktop
  always applied them in order, which hid it here. The async baseline probe could
  also read a mid-transition value and make a wrong blur sticky. Every write now
  serializes through one channel, newest request winning in issue order, so a
  rapid open/close settles to its final state cleanly; the baseline is read only
  from a drained compositor and only when well-formed, so a mid-flight or failed
  read can never become the restored value (`quickshell/launcher/shell.qml`).
- **Upgrading with a live wallpaper active no longer strands the old video
  player over every static set.** Releases through beta 16 played live
  wallpapers with mpvpaper (phonto in the interim GPU-picked era), spawned
  detached so it survives its daemon; the livewall-era `stopLive` only pkills
  `ryoku-livewall`, so an update left the old player's background surface
  stacked above awww's forever: every static apply succeeded in awww but
  painted invisibly under the looping clip ("the wallpaper won't change",
  Super+W included), while live picks kept working because livewall's newer
  surface maps above. The daemon now reaps the legacy backends by name where
  it takes ownership of the wallpaper stack -- once at bootstrap, before the
  init apply whose early returns would otherwise skip every kill path -- and
  `ryoku update`'s quiesce does the same. Deliberately NOT on every wallpaper
  change: livewall is single-output today, so a user may run mpvpaper on a
  second monitor on purpose (`ipc/wallpaper.go`, `ipc/daemon.go`, covered by
  `TestWallInitReapsLegacyBackends`).
- **Live wallpapers crossfade in and out like the rest of the wallpaper
  stack.** The `wallpaper-crossfade` layer rule never matched livewall's
  namespace, so a live wallpaper scale-popped in (the global `popin` layers
  animation) instead of fading over the still
  (`hyprland/modules/decoration.lua`).
- **`ryoku-shell lock` blocks until the compositor confirms the lock, so the
  lockscreen can no longer race suspend.** `lockSession` fire-and-forgot
  `lock.sh` and returned in milliseconds: Quickshell was still loading QML when
  the machine suspended, and opening the lid showed the desktop for a beat
  before the lock painted. The daemon now waits for the
  `$XDG_RUNTIME_DIR/qylock.locked` marker qylock touches once
  `WlSessionLock.secure` flips true, clearing a stale marker from a killed
  locker first, bounded by the live logind deadline it holds, and a wait that
  runs out reports a failed lock rather than a false one; a qylock predating the
  marker just rides out the wait, so suspend is delayed, never blocked
  (`ipc/actions.go`, covered by `TestLockSessionWaitsForMarker` and
  `TestLockSessionClearsStaleMarker`).
- `ipc/actions.go`: the lock no longer leaks one zombie per lock/unlock cycle.
  `lockSession` released the `lock.sh` process handle instead of reaping it, so
  every unlock left a defunct entry in the daemon's process table for the rest
  of the session.
- `ipc/wallpaper.go`: two rapid sets of the same clip no longer corrupt its
  transcode cache. Both encodes shared one `<out>.tmp.mp4` (the generation
  guard drops the livewall launch, not the encode), interleaving two ffmpeg
  writers into a garbage file that then got renamed into the cache and played
  black. The tmp name is now pid+time unique.
- **The now-playing elapsed line no longer pixelates near the end of a track.**
  The wavy seekbar sampled the filled portion with a fixed 48-point budget while
  the number of waves grew with the fill, so past the midpoint each crest got
  fewer than ~5 points and near the end only ~3: the sine aliased into a jagged,
  pixelated polyline (~113 degrees between samples). Resolution now scales with
  the wave count (~16 points per crest, a constant ~22.5 degrees per step at any
  fill), so the line stays smooth from 0 to 100% (`launcher/NowPlaying.qml`).
- **The frame and bar now retract over a fullscreen window on every monitor, not
  just the focused one.** quickshell 0.3.0 learns a workspace went fullscreen two
  ways: the raw `fullscreen` event, which only marks the focused workspace, and a
  `j/workspaces` resync fired right after to catch the rest (a second monitor, a
  fullscreen window dragged between workspaces). Ryoku's Hyprland fork answers that
  request socket in a shape quickshell cannot parse, so the resync did nothing and
  only the focused monitor's shell ever hid. A single panel never noticed (focused
  and active workspace coincide); on a second monitor the frame and top bar stayed
  drawn over the fullscreen content. A new `Singletons/Fullscreen.qml` probes
  `hyprctl -j workspaces` itself on the fullscreen and workspace events and keys
  the result by workspace id; the pill and the OSD read their monitor's active
  workspace from it instead of the resync-derived property (`shell.qml`,
  `OsdWindow.qml`, `Singletons/Fullscreen.qml`, `Singletons/qmldir`).
- **Live (video) wallpapers now play through `ryoku-livewall`, a tiny
  software-decode daemon that holds around 40 MB on any GPU instead of the old
  300-700 MB.** The previous backends were client GL pipelines (`mpvpaper` on
  NVIDIA, `phonto` on AMD/Intel) that cost 300-700 MB RSS; mpvpaper leaked per
  loop (needing a restart watcher), and neither could reach the hard <100 MB
  target on NVIDIA, where the CUDA/GL userspace floor alone exceeds it. Both are
  gone. `ryoku-livewall` (a small C daemon) maps no GPU or EGL driver: it
  software-decodes a downscaled clip on the CPU into `wl_shm` buffers on a
  `wlr-layer-shell` background surface and lets `wp_viewport` upscale to the
  output. Its PSS tracks the panel (~40 MB at 720p, ~57 MB at 2048, ~78 MB at
  2560px) and stays flat across loops with no leak, at ~8% of one core. The
  shell transcodes each clip once to a cached H.264 at the monitor's logical
  width (physical / fractional scale, capped at 2560 for RAM) so the moving
  video renders near 1:1 with the panel instead of upscaled from a fixed 1280
  to a blur, then launches livewall; `awww` (the
  image daemon, unchanged) paints the clip's still frame during that one-time
  transcode and stays under the video. Both wallpaper classes are now under the
  100 MB requirement (static via awww ~31 MB, live via livewall ~40-78 MB by
  panel size). Hardware
  video decode was investigated and rejected: it cannot beat 100 MB on NVIDIA.
  The ryowalls Fit knob now drives the mapping: fill crops the clip to the output
  aspect through the `wp_viewport` source rect (cover), fit letterboxes it whole
  against the shm's opaque-black fill, so a clip never stretches to the panel
  aspect. Single-output for now (multi-monitor is the remaining follow-up)
  (`ipc/wallpaper.go`, `ipc/daemon.go`, `livewall/livewall.c`,
  `livewall/build.sh`, `deploy.sh`).
- **Live (video) wallpapers stop eating RAM and no longer bleed through onto the
  image beneath, with a GPU-picked hardware decoder.** The old path ran a full
  mpv (mpvpaper) that mapped its surface *over* the still `awww` image without
  stopping it, so any letterbox, gap, or launch delay showed the old image
  through, and its documented per-loop leak grew to hundreds of MB. Now `awww`
  paints the clip's own first frame and stays under the video, so the desktop
  always shows the clip's content (the opaque video covers it; anything it does
  not is the clip's own still, never a stale image), and a later switch to an
  image transitions from that real frame, not the pre-video image awww's cache
  would otherwise restore. The decoder is GPU-picked: `phonto` (lean
  GStreamer/VAAPI) on AMD/Intel, `mpvpaper` (mpv `hwdec`=NVDEC) on NVIDIA, where
  VAAPI is unavailable and phonto would fall back to a heavy software decode. mpv
  runs `no-config load-scripts=no` (no mpris hijack), and a watcher relaunches it
  if its RSS crosses a ceiling, to bound the leak. The fit knob maps to `phonto
  --scale` / mpv `panscan`; a missing backend degrades to a still frame through
  `awww` (`ipc/wallpaper.go`).
- **Switching between an image and a live wallpaper now crossfades instead of
  flashing.** The wallpaper rides Hyprland's background layer, where the image
  (`awww`) and video (`mpvpaper`/`phonto`) daemons each map a surface, so a switch
  maps one over the other. The global `layers` animation is `popin 90%`, which
  scale-pops a fullscreen wallpaper surface in and reads as a flicker on every
  image<->live change; a per-namespace `fade` layer rule crossfades the wallpaper
  surfaces instead (the video fades in over the image, and out to reveal it).
  `awww` also fades onto the clip's first frame rather than hard-cutting to it, so
  image->live is one crossfade into the video, matching the Super+C switcher's own
  fade (`hyprland/modules/decoration.lua`, `ipc/wallpaper.go`).
- **The wallpaper switcher no longer sits resident, and a live preview replaces
  the thumbnail instead of playing on top of it.** The Super+C picker was a
  supervised Quickshell surface kept running hidden (~100 MB of scene graph and GL
  context for a picker opened occasionally); it is a one-shot modal like ryoshot
  now, spawned on demand under `flock` and quitting on close, so it holds no
  memory while idle. In the grid, a picked live tile fades its still thumbnail out
  once the clip is actually presenting, so the preview no longer reads as a video
  pasted over a photo (`ipc/daemon.go`, `quickshell/wallpaper/shell.qml`,
  `WallCell.qml`, `VideoPreview.qml`).
- **Setting a wallpaper with no wallpaper daemon installed says so instead of
  hanging and going silent.** With neither `awww` nor `swww` on the box (an
  AUR build that never landed), every image apply ground through ~15s of
  retrying a daemon that does not exist and then returned as if it had worked.
  The daemon start now fails fast when the binary is absent and the apply
  returns a real error naming the fix (`install awww`, or `ryoku doctor` heals
  it), which the shell surfaces like any other wallpaper failure
  (`ipc/wallpaper.go`).
- **The old edge panels close as fast as they open.** A keybind or click dismiss
  no longer waits through the hover-intent grace before melting. The grace now
  applies only to hover-leave, where it debounces a graze across the blob rim;
  deliberate close is immediate (`quickshell/pill/popouts/Popout.qml`).
- **Live (video) wallpapers stop freezing and play smooth and native.** Three
  bugs made a live wallpaper set, then freeze on the first frame, then stutter
  when it did move. (1) The daemon paused mpvpaper whenever the active workspace
  held any window (`pauseWhenCovered` plus the `desktopVisible` "a window covers
  it" heuristic borrowed from the widget layer), so on a single-monitor desktop
  opening one window froze the wallpaper even though it shows through gaps and
  around windows. A live wallpaper is meant to move, so it plays continuously
  now: the covered-pause path (`livePauseReconcile`, the `pause-sync` mode, the
  hyprwatch hook, and the ryowalls "Pause when covered" toggle) is gone. (2)
  Playback ran with `video-sync=display-resample`, which needs the panel refresh
  to pace frames, but mpvpaper's libmpv render path never reports one, so the
  resampler ran blind and juddered; it paces to the clip's own rate now. (3) 4K
  clips dropped frames downscaling with the default scalers, so `profile=fast`
  uses cheap scalers (invisible on a background) while hwdec keeps decode on the
  GPU, so playback stays native and smooth (`ipc/wallpaper.go`,
  `ipc/hyprwatch.go`, ryowalls `SettingsPanel.qml`, `Singletons/Wallhaven.qml`).
- **Styles with a fixed baseline no longer freeze on screen when the music
  stops.** With the idle wave off, the circle and the radial centre ring kept a
  constant radius that never shrank to nothing, so the render ticker halted and
  left a static ring behind (bars, which collapse, cleared fine). The whole
  field now fades out with the "playing" signal, its floor meeting the ticker's
  stop threshold, so every style vanishes on silence (`Visualizer.qml`).
- **The visualiser's analyser no longer runs faster than it draws.** cava was
  pinned at 60fps while the render capped near 30, sampling twice for every frame
  shown; it now follows the configured frame rate (default 30), roughly halving
  its steady-state cost (`Singletons/Spectrum.qml`).
- **`ryoku deploy` preserves every user file now, matching a packaged update.**
  The dev deploy rebuilt `~/.config/hypr` from the repo and carried across only
  seven named files, so any other user-owned file (an extra `.lua`, a custom
  `modules/*.lua`) was silently dropped, while a packaged `ryoku materialize`
  keeps every file the release does not ship. `deploy.sh` now mirrors it: it
  carries across anything the freshly-staged repo tree does not contain
  (`user.lua`, `monitors_user.lua`, `settings.lua`, `theme.lua`, and anything
  else the user added) and keeps the live copy of the per-machine seeds
  (`monitors.lua`, `gpu.lua`, `keyboard.lua`) over the shipped default, so a dev
  box and an installed box preserve the same set.

### Changed
- **The desktop calendar grew up: edit, time ranges, and navigation that comes
  home.** Clicking an event now reopens it in the add field for editing (Enter
  replaces it, Esc cancels), a leading `9:30-10:30` range is parsed into start
  and end times and shown on the row (the pill's calendar displays it too), and
  every face navigates: month and heat page by month, week by week, agenda by
  seven-day page, each with an accent TODAY chip that appears once you leave
  today and snaps the view (and selection) back. The viewed month derives from
  today plus an offset, so the old one-way navigation that froze the widget in a
  past month is gone and the view self-heals at rollover. Week pre-selects today
  and no longer deselects on a re-click; empty days say "Nothing on this day"
  over the add field; the delete tick arms on the first tap and removes on a
  second within two seconds, on a 24px hit area (chevrons grew to 26px). Under
  the hood: heat cells count events without sorting, the today marks derive from
  a once-a-day key instead of the 1s tick, the calendar slot releases its
  keyboard grab on teardown, and the right-click menu gained an Accent row.

### Removed
- **RyoTunes / YouTube Music is gone from the launcher.** The `@` YouTube Music
  search provider, the mpv radio engine (`Singletons/Radio.qml`), saved playlists
  (`Singletons/Playlists.qml` + the `SavedPlaylists` strip), the pasted
  YouTube-link "play" row, and the MPRIS "YT Radio" seed verb are all removed. The
  now-playing card and the other-sources strip stay, now driven by a slim
  `Players` singleton (the proxy-drop/dedupe helper extracted from the old
  engine), so controlling Spotify, a browser tab or any MPRIS player still works.
  Drops the `mpv-mpris` package, which existed only to expose the YT Music stream.

### Added
- **A first-run welcome walkthrough greets new users once.** On the first login,
  a floating `welcome` surface (`quickshell/welcome`, run as `qs -c welcome`) opens
  over fal.ai-generated Greek-noir threshold art: a five-step guided tour that
  introduces the essential keybinds, names each desktop surface and how to summon
  it, and offers a few genuinely-wired quick settings: shuffle the wallpaper via
  `ryoku-shell`; set the bar position, the bar skin, and the shell-frame corner,
  merged into `shell.json` with a key-preserving write so the running shell retunes
  with no reload; and the window-corner rounding, round-tripped through the Hub's
  own `ryoku-hub hypr` appearance path. The Hyprland
  autostart launches it once, guarded by an flock and a
  `~/.local/state/ryoku/welcome-seen` flag written after the window closes, so the
  tour shows exactly once; a `float-ryoku-welcome` window rule floats and centres
  it. The backdrop is generated at dev time and committed
  (`welcome/art/welcome-bg.png`), so the running target keeps no generation
  dependency.
- **Live wallpapers take motion settings and play smoother.** When it launches
  mpvpaper, the wallpaper daemon reads a max-fps cap and a fill/fit choice from
  `ryowalls.json`, and a new `wallpaper live-reload` mode relaunches the current
  clip with fresh options when ryowalls changes them (no state write, no
  retheme). mpvpaper now also runs with `video-sync=display-resample`, so frames
  are paced to the panel refresh instead of juddering; a sub-60 fps target caps
  decode and paint for battery while 60 (the default) plays the clip at its own
  native rate (`ipc/wallpaper.go`).
- Active quick-toggle icons stay legible on a light wallpaper accent: the icon on
  a lit tile flips to dark ink on the accent fill instead of washing out in
  warm-white.
- **Weather takes a set location and unit.** Beyond auto-locating by IP, the
  shell reads a `weatherLocation` (a city name, geocoded via Open-Meteo; blank
  keeps the IP auto-locate) and a `weatherUnit` ("auto" follows the locale, else
  celsius / fahrenheit), both set from Ryoku Settings' Global tab. A unit change
  re-fetches, so the reading, not just the degree symbol, is right.
- **A global `roundness` knob and a Global settings tab.** One shell-wide inner
  corner radius (Ryoku Settings' new **Global** tab, alongside the frame melt,
  surface, shadow, and typography controls moved there) rounds every tile, card,
  row and chip so the shell shares one shape with the rounded frame. 0 restores
  the old brutalist sharp corners.
- **A single floating-island bar, `delos`.** `barStyle` takes `delos`: the whole
  bar becomes one draggable island in the frame's blob field, the recorder
  island generalised. Grab its 6-dot grip and it pulls off the edge (the rest
  of the island stays interactive, so the modules keep their taps and wheels);
  near another edge it and a frame bump reach for each other and merge like two
  drops; let go and it drifts to the nearest edge; on a side edge it turns
  vertical (its modules restacking into a narrow strip); tap the grip to
  tuck it to a nub a hover pops back. It carries the modules you pick
  (`islandModules`: workspaces, clock, date, now-playing, and optionally the
  window title, status glyphs, tray), opens the frame-aware popouts from its
  docked edge, and remembers where it sits across a restart. The window reserve
  follows it live: dock it to any edge and tiles tuck against it there, hide it
  and the reserve shrinks to the nub. Power is not a module here; Super+Esc
  opens it as a vertical strip in the top-right corner.
- **Two Ryoku-native bar skins beside the two carried ones.** `barStyle` takes
  `aegis` and `stele` alongside `noctalia` and `caelestia`. Aegis drops the
  module pills for flat modules on the band, a mono editorial clock led by an
  accent tick, an accent underline beneath the active workspace and the
  interactive modules, and tabular mono status: the instrument-panel read.
  Stele engraves every module as a sharp bracket-cornered cell, frames the
  active workspace in accent, and splits the clock with a hairline divider.
  Both ride the same swollen frame edge and grow the same bar-edge popouts as
  the reference skins.
- **A third native skin, triptych.** `barStyle` also takes `triptych`, in the
  Brain_Shell mould: the top edge stays a hairline and the frame grows three
  lobes fused under the module clusters (left: seal, workspaces, title; centre:
  clock, plus now-playing while it sounds; right: status, tray, power), so the
  bar dips between the three instead of swelling into one straight band. The
  lobes are `BlobRect`s in the frame's own field. A popout on triptych is
  frame-aware: its own section swells to a full band to host it while the other
  clusters keep their dips, and on close it narrows back toward the module it
  grew from and melts into that lobe, so the dips return around it rather than a
  wide band deflating in place and snapping shut. The other skins keep their
  straight band.

### Changed
- **The workspace overview and wallpaper switcher open instantly.** Both were
  cold-spawned as a fresh `qs -c` process on every keypress, so Super+Tab paid a
  whole Quickshell start (Qt, Wayland, scene graph, first frame) and the overview
  then polled Hyprland every 140 ms for its still-empty window model before it
  could draw. They now run resident under the shell daemon and toggle over IPC,
  the way the launcher and pill already do: Super+Tab and Super+C flip a hidden
  surface visible against warm compositor models instead of launching a process.
  The overview's live `ScreencopyView` captures are gated on open, and both use
  the render-on-demand loop, so a hidden resident instance draws nothing and
  costs about its memory. The daemon also staggers the persistent components'
  startup so a handful of them no longer cold-start in the same login frame.
- **The orphaned standalone Alt-Tab switcher config is gone.** `quickshell/switcher`
  was a `qs -c switcher` overlay no keybind launched; the workspace overview
  covers window switching, so the dead surface was removed.
- **Bar-island content eases in and out instead of snapping.** The now-playing
  module grows along the band and fades when it appears and shrinks back when it
  leaves (music starting or stopping), instead of popping into place, and the
  island, and its triptych lobe, resizes with it. The focused-window title
  cross-fades old to new on a focus change and eases its width to the new
  length. Both ride the shared motion curves; `BarReveal` and `BarTitle` carry
  it, so every skin gets it.

### Fixed
- **`pip.conf`, the default-app map, and the nvim editor handler now reach every
  install.** `pip.conf` was shipped by no package, installer, or deploy path, so
  `pip install --user` hit the PEP 668 wall everywhere; `mimeapps.list` and the
  nvim `.desktop` were seeded once at install and never updated after. The
  package now ships all three, so `ryoku update` materializes them with the rest
  of the config, and `ryoku/shell/deploy.sh` lays them on a dev box too.
- **Tray menus open under their icon.** A right-click on a system-tray icon
  anchored the menu at the icon's local x inside the tray row, not its position
  in the window, so the menu appeared at the bar's left edge instead of under
  the icon. It maps to the icon's window position now, on every bar skin.
- **A runtime frame-border change repaints.** `BlobInvertedRect`'s border
  setters marked the blob group dirty but never scheduled the item's own
  repaint, so a border-thickness change at runtime, switching bar skins or
  moving the bar between edges, left the old band on screen until the next
  geometry change happened to nudge it. The setters now schedule the repaint.
- **The stele clock divider is visible again.** Its hairline used `Theme.line`,
  a token the bar theme does not define, so it resolved to transparent; it now
  uses `Theme.hair` like the other bar hairlines.
- **A popout close is one monotonic melt again.** The visible dip-then-pop
  was the border sink: the melt buries the body rect fully inside the frame
  band, which is exactly the state that makes the inverted border's inner
  wall recede to pocket a rect, so every close dug a body-wide notch past the
  flush line and released it in one frame at the zero-size drop-out. Blob
  shapes now carry a `sinks` flag and the popout body opts out, so it slides
  in flush while a docked recorder island still gets its pocket. Three
  supporting causes went with it: content teardown at half melt shrank
  `openW`/`openH` through the overshooting spatial Behavior mid-retract (the
  size is now latched at close start, the way `heldAlong` latches the
  centre; Caelestia freezes its launcher height on close with the same
  trick); the input-mask regions re-read the animated body rect and
  recommitted the wayland input region every melt tick (they now bind the
  resting open geometry and drop to zero when the close starts, so a
  dismissed body stops eating clicks; hover bands keep tracking live content
  size so a never-opened popout stays hoverable).
- **The blob deform spring survives hitchy frames and coordinate jumps.** The
  integrator now runs in 8 ms substeps, stable at any configured stiffness
  through a 100 ms frame (at stiffness 800 and up one such frame used to flip
  it divergent, which is what the giant-blob guard was catching), and a
  centre jump past 8000 px/s is treated as a coordinate change rather than
  motion, so a terminal melt collapse or a group rejoin cannot yank a squash
  into the whole field and ring for half a second.
- **Popouts now melt fully flush instead of stalling and snapping shut.** The
  blob body kept its full neck buried in the frame band until the very last
  frame of a close, and the smooth-min fillet held the fused edge a couple of
  pixels proud of the band; when the shape hit zero size it was deleted in one
  frame, ledge, wings and outline all vanishing at once. The body now retracts
  its inner face one smoothing-depth into the border as the close progresses,
  so the silhouette is already flush when the shape drops out. The mirrored
  pop-in on the first open frame is gone too.
- **A closing popout no longer teleports along the bar.** Opening popout B
  while A was up wrote the new icon centre while A was still pinned, so A
  jumped under B's icon (or to bar centre on a keybind) and melted there. The
  toggle now unpins the old popout before moving the anchor, so it melts where
  it opened.
- **Click-opened popouts close the moment you ask.** The body-hover latch that
  keeps the media hover panel alive while the pointer crosses onto it also
  applied to pinned popouts, so a close button, Escape or a keybind re-toggle
  appeared dead until the pointer left the panel. The latch is now scoped to
  hover-driven popouts.
- **Dragging the recording island no longer snaps it home mid-drag.** The
  overlay's input region only covered the island's current rectangle, and the
  island clamps at the frame lips, so a drag toward an edge let the pointer
  slide off the rect: the compositor dropped the grab and the return-to-frame
  spring yanked the island back while the button was still held. The mask now
  widens to the whole surface for the duration of the drag.
- **Wallpaper matching keeps the shell readable on loud wallpapers.** A
  saturated red wallpaper made wallust emit a bright crimson background, and
  the shell painted the frame, bar, popouts, launcher and widgets with it raw:
  red icons on red surface at 1.2:1. The Wallust singletons now tone-map the
  background into the shell's dark band (hue kept, value and saturation
  clamped) and walk accents toward white until they clear 3:1 against the
  surface. Dark palettes pass through byte-identical, so nothing changes on a
  well-behaved wallpaper. The media popout's time labels also move from the
  decorative `faint` token to `dim` so position and duration stay legible.
- **A home-deployed Ryoku.Blobs plugin can no longer shadow the packaged one.**
  The daemon prepended `~/.local/lib/qt6/qml` to the QML import path
  unconditionally, so one old deploy or recovery run pinned the compiled blob
  plugin at that vintage forever, ignoring every later `ryoku-blobs` update.
  Now only a home-deployed daemon (a dev checkout or recovery) prefers the
  home modules; a packaged `/usr/bin/ryoku-shell` loads the packaged plugin.
- **The blob deform spring can never draw diverged geometry.** If the
  integration state ever goes non-finite or lands a whole unit off identity
  (the target stretch caps at 1.35), the plugin snaps that shape to rest
  instead of rendering the garbage on every following frame.

### Changed
- **Voice dictation now runs on Voxtype, not Handy.** Super+` drives Voxtype
  (from `voxtype-bin`) with `voxtype record start`/`stop` on the tap, and its
  engine and model are chosen in Ryoku Settings' Dictation page. The pill's mic
  wave is unchanged; only the transcription engine behind it moved.

### Fixed
- **Live wallpapers no longer hijack the media controls.** mpvpaper is an mpv
  instance, and with `mpv-mpris` installed it registered the wallpaper clip as an
  MPRIS player: the launcher's NowPlaying listed the silent wallpaper as video,
  pausing your music handed the now-playing slot to it, and the MPRIS play/pause
  crosstalk froze the clip when music resumed. The wallpaper mpv now launches with
  `no-config load-scripts=no`, so the plugin never attaches.
- **Live wallpapers set without mpvpaper now, instead of erroring.** Setting a
  video called `mpvpaper` unguarded, so on a box without that optional AUR daemon
  ryowalls reported "Could not set wallpaper" even though the clip downloaded. The
  shell now falls back to a still frame of the clip (one ffmpeg grab shown through
  the image daemon) when mpvpaper is absent, so the pick applies and themes: with
  mpvpaper the wallpaper moves, without it it is the frame. mpvpaper stays a true
  optional enhancement.
- **Wallpapers set again on machines that predate the `swww` -> `awww` rename.**
  The shell drove the wallpaper daemon by the hard-coded name `awww`; upstream
  renamed `swww` to `awww`, and a `ryoku update` never pulls the AUR rename, so a
  box still carrying `swww` silently no-op'd every wallpaper set (static images,
  and with the daemon absent the palette retheme too). The shell now resolves
  whichever of `awww`/`swww` is actually installed (awww preferred, identical
  CLI), so ryowalls and Super+W work on either.
- **The voice dictation wave tracks the mic instead of stalling.** The mic
  spectrum used cava's PipeWire input, the same backend that quits within
  seconds here, so the wave came up late and dropped out mid-sentence while the
  mic itself was fine. It now reads the mic through cava's Pulse backend and
  execs cava so the analyser is reaped cleanly, matching the desktop visualiser.
- **Super+` voice dictation opens centred, and Handy stops flickering.** The
  keybind's socket fast path set the popout without clearing the previous
  icon's centre, so the mic wave grew from wherever the last popout had opened;
  it now recentres like every other keybind popout. The tap also toggled Handy
  via `handy --toggle-transcription`, which launches a second instance to relay
  the flag; on Wayland, where Handy cannot claim a global shortcut of its own,
  that popped the app in and out, so the shell now signals the running instance
  with SIGUSR2.
- **The desktop and launcher spectrum visualisers work again.** cava's PipeWire
  input backend quits within seconds on current PipeWire, so the bars blanked
  and restarted until the surface showed nothing at all. Both visualisers now
  read the sink monitor through cava's Pulse backend (pipewire-pulse), which is
  stable here, and exec cava from the launch shell so the surface's exit reaps
  the analyser instead of leaking a client every time it unloads.

### Added
- **A recording control that lives in the frame's blob field.** While a screen
  recording runs, a small island melts out of the nearest frame edge: a 6-dot
  drag handle, the elapsed time beside a pulsing dot, pause/stop, and mic +
  desktop-audio mutes. Grab it anywhere on the body to pull it off into a
  floating island; as it nears any edge the frame and the island reach for each
  other and merge (both surfaces bulge, like two drops). Let go anywhere, even
  at a corner, and it settles back onto the nearest edge. On a side edge it
  turns vertical while you hold it. A hide button tucks it to a nub with a
  record dot still pulsing on it, so you can see it is hidden, not gone;
  hovering that edge pops it back out. It melts into the frame when recording
  ends, leaving no mark.
- **The app launcher reads its look from a config the Hub edits.** A new
  `~/.config/ryoku/launcher.json` (watched live) sets the palette's corner
  roundness, the home card's weather units (Auto follows the locale, or force
  C/F), the backdrop image with its strength and focal spot, and whether the
  greeting and weather glance show. Changing the unit refetches, so the reading
  is always in the unit on screen, never a value wearing the other's symbol.
- **The now-playing module opens a transport on hover.** Hovering the bar's
  media module grows a compact popout from the frame edge at the module: an
  elapsed / total line you can drag to seek, over a prev / play-pause / next
  cluster. It melts open through the shared blob field like every other popout
  and stays open while the pointer is on the module or the panel.
- **The bar shows only the workspaces you're using.** The strip lists the
  workspaces that own a window plus the active one, so empty numbers vanish
  and it stays as short as your session; occupancy comes straight from hyprctl
  so it's right the moment the shell starts. A toggle in Ryoku Settings' Shell
  section brings back the classic 1..5 run with empties dimmed.

### Changed
- **Notification toasts grow from the bell.** A toast now melts out of the bar
  edge at the notifications bell like the inbox does, and dismisses on its own
  timer, instead of appearing in a separate top-right window. Clicking it still
  opens the full inbox.
- **A popout in a corner fuses into the wall.** A popout clamped against a
  screen edge (the power menu, a toast) now reaches that wall and melts into the
  frame border through the shared blob field, squaring off the corner, instead
  of floating a bar's-width inset off it and leaving a gap.
- **Ryoku Settings' Shell section matches the bar-and-popouts shell.** The
  Island tab is gone with the island; the live knobs it still drove (the
  volume/brightness OSD and notification toasts) moved to a Notifications
  group under Frame, the bar position is top or bottom, and the now-playing
  cover no longer crowds its title.
- **The wallpaper picker is a full-screen switcher now.** Super+C opens a
  Super+Tab-style overlay instead of the pill filmstrip: images and live video
  wallpapers ride two endless belts, the top drifting right and the bottom
  drifting left, sorted into colour groups. The belts idle-drift on their own,
  settle to a stop while the pointer is over them, and a scroll (or the arrows)
  pushes them faster before they ease back; a
  swatch strip filters by colour and an All/Images/Live row by kind. Tiles are
  cut-cornered with a colour chip, a LIVE tag on video and a dot on the
  wallpaper already set; hover or the centre pick lights one, a click or Enter
  sets it, Esc closes. Live tiles preview muted on the pick. The pill's
  wallpaper surface and the old thumbnail script are gone; the switcher keeps
  its own thumbnail and dominant-colour index under `~/.cache/ryoku-wp-thumbs`.
- **The floating pill and centre island are gone.** Everything the pill used to
  host now opens as a bar-edge popout that grows from the frame at its trigger
  with the bar painted on top (caelestia's model), so a panel never hides the
  bar and the bar stays clickable while one is open. `Super+V` clipboard,
  `Super+D` control deck, `Super+Tab` workspaces, the wifi/bluetooth link
  surface, the keyring prompt, voice dictation and the notification inbox all
  moved off the pill; keyboard panels hold the keyboard while open and release
  it on close. The volume/brightness OSD became a small edge window that floats
  above the bar.
  Left/right bar positions and the sysinfo panel were dropped. `Pill.qml`, the
  island blob fields and the island-reserve machinery are deleted.
- **The bar skins are the references now, not our riff on them.** After fair
  pushback that the plate slabs looked bad on round shells, the two bar
  styles are carried one-to-one from the credited shells: `noctalia` (fully
  rounded capsule modules on the band, dot workspaces whose active pill
  widens into an accent lozenge with its number, the stacked clock that
  folds to one line on thin bands) and `caelestia` (the numbered workspace
  cell strip inside one container pill with the sliding indicator and its
  stretchy leading/trailing edges, the calendar-glyph clock, the column
  layout on side bars). Iconography moved to Material Symbols Rounded
  (`ttf-material-symbols-variable`, now in the base set) with the caelestia
  hover/press feel on every module: an 8% overlay and a soft ripple from the
  press point, and the Material 3 expressive curve family drives the module,
  island and reveal motion. Content centres across the full band, so modules
  no longer crowded the bar's bottom edge.
- The battery readout works on AC again everywhere (the bar and the battery
  popout): UPower's synthetic display device drops off some
  versions once the cell sits full, so the Battery singleton now reads the
  physical battery. Wifi signal in the bar's status cluster reads the active
  connection's strength instead of an in-use marker nmcli omits without a
  rescan.

### Added
- Four wallpaper switch transitions ported from **caelestia shell v2**'s
  Material 3 Expressive motion (the animation curves in its
  `plugin/src/Caelestia/Config/tokens.hpp`) join the Super+W rotation.
  `celeste_veil` reproduces caelestia's own wallpaper crossfade (the
  `expressiveSlowEffects` curve) exactly; `comet_streak` (emphasized-decelerate
  wipe), `aurora_ripple` (expressive-fast wave) and `starfall_bloom` (standard
  iris from the top) carry its other signature curves onto our geometric
  sweeps. All ride the shared transition speed. caelestia's springy spatial
  curves overshoot and its emphasized curve is a two-segment spline, so they
  fall outside awww's single monotonic bezier and are left out.
- Status-cluster click popouts, matching the reference catalog. Clicking a
  status icon on the bar reveals its own compact control panel growing from the
  bar edge at that icon (and melting back into it), on a top or bottom bar
  alike. A volume icon opens the mixer (moved off the now-playing module); the
  wifi icon a network panel (enable toggle, rescan, signal-sorted list, inline
  password connect); a bluetooth icon a device panel (adapter toggle, scan,
  pair/connect); the battery icon a readout (charge, state, time, draw,
  capacity, health); and the clock opens the month calendar. The network and
  bluetooth panels reuse the Link surface's own wifi/bluetooth engines, so
  connect and pair behave identically.
- **The bar moves and wears two skins.** `barPosition` places the band on the
  top or bottom frame edge. The chosen edge swells and claims its own strip.
  `barStyle` picks the skin: `plates` keeps the sharp washi slabs, `capsule`
  renders every module as a fully rounded tonal pill (the caelestia idiom) for
  shells riced round, and the workspace block, media art and hover fills all
  follow the choice. With a bar present the resting clock island is gone -- the
  bar carries the clock, workspaces, media and status, and summoned panels grow
  from the bar edge instead of a floating centre pill.
- **The top bar is a real bar now, and the default face.** The band used to be
  naked text floating on the frame's thickened edge; it is now composed of
  module plates: sharp slabs with a faint warm fill and a hairline edge that
  lift on hover, so every module reads as touchable (`pill/BarPlate.qml`).
  What the plates carry:
  - the 力 seal opens the launcher;
  - a workspace strip (`pill/BarWorkspaces.qml`) with mono numerals and an
    accent block that slides behind the active one, leading edge fast and
    trailing edge slow, so a switch stretches across and contracts (the
    caelestia trail); occupied numerals read brighter, click jumps, wheel
    walks neighbours, and cells past five only appear once used;
  - the clock plate (the anchor the calendar drops from) with the vermilion
    colon and a tracked mono date;
  - now-playing (`pill/BarMedia.qml`): art thumb, ping-pong title, play
    wedge; click toggles, wheel nudges the sink volume, and the live
    wallpaper's mpv is filtered out so scenery never poses as music;
  - a status cluster (`pill/BarStatus.qml`): wifi arcs or an ethernet tick
    (fed by the new gentle `Network` singleton, nmcli without rescans),
    battery cell + percentage, the inbox bell with an ember dot while
    something waits, and the DND mark; each glyph routes to its surface
    (link, battery, inbox);
  - the tray on a quiet plate with per-icon hover lift, and the power glyph.
  A wheel over bare band nudges the volume, narrated by the OSD. New shells
  start with the bar on (`barEnabled` default true).

### Fixed
- `ipc/wallpaper.go`: setting a live (video) wallpaper could silently do
  nothing. Every `wallpaper set` was gated behind `ensureWallDaemon()` (the
  awww image daemon), yet a video plays through mpvpaper and never needs awww;
  awww is not autostarted either, so a session that boots on a live wallpaper
  never starts it. If awww then failed to come up, the set returned success
  with nothing painted (ryowalls reported "Wallpaper set" while the wallpaper
  stayed put). The daemon now chooses the backend by file type: a video goes
  straight to mpvpaper with no awww dependency, only image sets ensure awww,
  and a failed mpvpaper launch surfaces as a real error instead of a no-op.
- Blob motion matches the reference shell now. The blobs already render
  identically, but five things made the melt feel less smooth: the deform
  spring used explicit Euler (the energy-injecting form our own ported comment
  warns against) -> switched to the semi-implicit closed form so it settles
  instead of wobbling on frame hitches; the render loop was basic (on-demand,
  GUI-thread) -> threaded (vsync-locked) so the per-frame spring gets regular
  deltas; popouts opened on a no-overshoot curve -> the spatial spring (500ms);
  deformScale was ~40x too large so any motion slammed the stretch cap -> cut
  to the reference's subtle value; and popout content was rigid over a
  deforming blob -> it now transforms by the blob's deform matrix and fades on
  the effects curve, so content and blob move as one body.
- Bar mode no longer swallows notifications and the volume OSD. The island
  logic only summoned the drop panel for open surfaces, so a toast or a
  volume change rendered nothing while the bar was on; both now melt out of
  the band like any summoned surface, and the input mask follows the panel
  so toast actions stay clickable.
- The resting island shows a small ember tick while notifications wait (and
  DND is off), so a quiet desktop still answers "did anything ping me".
- Mixer and power popouts fuse with a side bar as one body. On a left or
  right bar they now grow from the bar's inner edge (power right at its
  button, the mixer from the bare-band centre) and melt back into the band
  on close. Before, they grew from a fixed frame inset that landed inside
  the swelled band, so opening lumped the popout and band into one stuck
  slab, and the power menu even opened on the edge opposite its button.
- Hovering the clock (or anything) on a side bar no longer opens the power
  menu. The power popout carried a tall invisible hover band that, sitting
  by the power button at the bottom, overlapped the clock and status
  modules above it. The side-bar power menu is now click-only (open it by
  tapping the power button, like the reference), with no edge band behind
  its neighbours; the island/top-bar power keeps its edge hover.
- Side-bar popouts open from their own module, not an invisible edge band, so
  hovering one module can never open another's popout (the reference's
  per-module ownership). The now-playing module owns the mixer (hover opens it
  there; a tap still plays/pauses, the wheel still nudges volume); the power
  button owns the power menu (click). This removes the last stray edge band
  from a side bar; top/bottom/island popouts keep their thin-lip band.

### Security
- `ipc`: the `ryoku-shell` control socket is now created owner-only (0700). It
  drives session-scoped actions (surface toggles, wallpaper, dictation), and
  `net.Listen` left it at the ambient umask (0755 at the usual 022), so the
  socket node was world-traversable; when `XDG_RUNTIME_DIR` was unset it fell
  back to `/tmp`, where another local user could reach it. Forcing the umask
  around `Listen` makes it 0700 atomically, with no world-visible window.

### Added
- Ryoku now ships the reference desktop feel as the default look. Shell
  (`quickshell/*/Singletons/Config.qml` + the hub's reset baseline): a thinner,
  softer frame (radius 9, border 59, smoothing 8, shadow 0.63/12), a **floating**
  island that reveals on hover, and JetBrains Mono Nerd Font at 1.3x. Windows
  (`hyprland/modules/decoration.lua` + `hub` `defaultOverrides`): near-square
  rounding 2, gaps 12/18, border 2, blur 4/1, opacity 1/0.94. Seeded on first
  run, so fresh installs get it; existing configs are untouched, and Reset to
  defaults adopts it. Hardware and private bits (monitors, cursor, widgets,
  wallpapers, input) stay at the shipped baseline.
- `plugin/` (`Ryoku.Blobs`) and `quickshell/pill`: the frame, pill and popouts
  gain a 1-2px outline along their shared silhouette, in the wallust hue Hyprland
  uses for window borders (raw `color4`, exposed as `Wallust.border`). `BlobGroup`
  gained `borderColor`/`borderWidth`; the SDF shader paints a band just inside the
  rim, so the melted shapes read as one lined body, not per-shape strokes.
- `quickshell/launcher` **Bluetooth bubbles**: connected devices float as their
  own compact square-cornered cards under the palette window, one per device,
  the Android quick-pair tile in Ryoku grammar -- name up top, a big
  Material-style class pictogram on the left (BlueZ classifies the device as
  audio-headset, input-mouse, phone, ...; the glyphs come from the Material
  Design Icons set already embedded in the shipped Nerd Font), and the battery
  reading large in the corner when the device reports one ("connected" when it
  doesn't). Live off Quickshell.Bluetooth: cards appear on connect, drop on
  disconnect, battery updates in place. Nothing connected renders nothing at
  all. The launcher socket's `state` dump gains `btConnected`
  (`BtConnections.qml`, instantiated in `shell.qml` under the Launcher card).
- `quickshell/launcher` RyoTunes gains **shuffle** and **gapless prefetch**. A
  shuffle toggle in the now-playing transport (lit when on) reorders the queue via
  mpv's own `playlist-shuffle`/`playlist-unshuffle` (history and prev/next stay
  intact); the engine re-syncs its queue from mpv's new order by videoId so the
  card's cover/title stay correct. mpv now runs with `--prefetch-playlist=yes`, so
  it opens the next queue entry only as the current one nears its end (initial
  connect + `yt-dlp` resolve, not an early full download) - the next track starts
  gaplessly without stealing bandwidth mid-song, safe on slow connections.
- `quickshell/launcher` RyoTunes plays **pasted YouTube / YouTube Music links**,
  including playlists and mixes. Pasting a link (with or without the `@` prefix)
  offers a one-tap "Play": a bare track link seeds its radio, a playlist or mix
  link (`?list=...`) queues the whole playlist through the same InnerTube `/next`
  path. Played playlists are **cached** (`Singletons/Playlists.qml`, an LRU under
  the cache dir) and shown as a **力 SAVED PLAYLISTS** chip row under the
  now-playing stack (`SavedPlaylists.qml`), so the full playlist replays instantly
  with one tap and no network round-trip. Link parsing and the playlist-aware
  radio body are in `providers/media/ytmusic/ytmusic.js` (node-tested); the
  provider surfaces unprefixed links via a `urlFallback` gate
  (`lib/dispatch.js` `looksYtUrl`). Documented in `docs/ryotunes.md`.
- `quickshell/launcher` **RyoTunes**, YouTube Music as the built-in free-music
  source. The `@` provider now searches YouTube Music's keyless InnerTube API
  (`curl`) instead of `yt-dlp`, returning proper songs with clean title/artist/
  album and **square album art inline** (shown in the row and on the now-playing
  card, no second cover lookup), markedly faster than the old search; a prefix
  cache makes refining a query feel instant, and `yt-dlp` flat search stays as a
  fallback when InnerTube is unreachable. Playing a track no longer stops at its
  end: a new engine (`Singletons/Radio.qml`) streams it with a persistent `mpv`
  driven over its JSON IPC socket (Quickshell native `Socket`, no `socat`) and
  auto-extends an **endless YouTube Music radio** (the `/next` continuation),
  which `mpv-mpris` exposes so the card's Next/Prev, the media keys, an up-next
  peek, and **scrub-to-seek** (drag the wavy bar) drive the queue. Playing a track **takes over**: other players (a
  browser tab, Spotify) pause so audio never stacks, and the now-playing card
  **extends into a slim strip per other player** (`MediaSources.qml`) so both
  sources stay visible and one tap switches between them. The card is sticky
  (pausing it never makes it jump to another source) and shows a **buffering**
  state with a frozen seekbar so a slow load never ticks in silence. The MPRIS
  now-playing row gains a **YT Radio** verb that seeds an endless station from
  whatever is already playing; our stream yields to other audio by fading out and
  pausing (not a hard kill). Search + radio parsing live in one node-tested file
  (`providers/media/ytmusic/ytmusic.js`, so QML resolves the shared helpers with
  no `require`); the iTunes cover fallback (`albumart.js`) strips video noise
  (`(Official Video)`, `[HD]`, `feat.`) for a better match. Documented in
  `docs/ryotunes.md`. No new packages.
- `quickshell/launcher` removed the built-in Spotify catalog provider (`s:`) and
  its `ryoku-shell spotify` Web API backend (never released). Spotify stays a
  fully detected MPRIS player: the now-playing card controls it and the YT Radio
  verb can seed free music from it.
- `quickshell/launcher` a standalone command palette (`Super + Space`), a full
  rebuild of the old pill app-list, dropped from the pill so it has room for a
  Raycast/Alfred-class feature set. A daemon-supervised, kept-warm Quickshell
  component (`ryoku-shell launcher`) with provider folders under `providers/`:
  apps, calculator (qalc), system actions (`/`), clipboard (`;`), windows, web
  (`?` + bangs), files (fd), snippets + quicklinks, packages (GPK), MPRIS
  now-playing, YouTube Music (`@`), and a rofi-script/dmenu protocol provider for
  third-party scripts. Two-tier UX (root search + `Ctrl+K` action panel), an
  all-apps grid (`Ctrl+A`), and a now-playing detail with the wavy seekbar.
  Ranking and protocol logic are `lib/*.js` with `node` tests. Documented in
  `docs/launcher.md`. Blur via the `launcher` layer rule in
  `hyprland/modules/decoration.lua`; the `launcher` verb moves from the pill to
  the standalone component in `ipc/daemon.go`. Adds `ryoku-cmd-songrec`.
- `quickshell/launcher` web provider: a `?` query now shows an inline DuckDuckGo
  instant answer above the search row (heading, wrapped abstract, source), so
  `?what is nmap` answers in place instead of only offering a Google search. The
  answer is fetched keyless and async (`providers/web/ddg.js`, node-tested;
  rendered by `AnswerPanel.qml`); a `!bang` skips the fetch and goes straight to
  the chosen site, and the search row stays as the always-present fallback.
- `quickshell/launcher` now-playing: when the media player exposes no cover art
  (an mpv or yt-dlp stream, some browsers), the card fetches one from the keyless
  iTunes Search API by artist and title, once per track
  (`providers/media/albumart.js`, node-tested), so the music-note placeholder is
  a last resort rather than the norm.
- `quickshell/launcher` now-playing: a live cava spectrum wave now sweeps behind
  the card, the same filled smoothed curve the desktop visualiser draws, tinted
  vermilion and eased per frame so it flows with the music. A launcher-local
  `Singletons/Spectrum.qml` reads the PipeWire monitor, gated in `shell.qml` to
  run only while the launcher is open and a player is actually playing (never on
  a hidden or silent palette); the path geometry is `lib/spectrum.js`, node-tested.
- `deploy.sh` installs the Ryoku VM launcher icon (the brand mark) into the user
  icon theme, so the **Ryoku VM** app entry shows the logo instead of a blank tile.
- `quickshell/pill` Control Deck: a **Game Mode** control in the deck, a session
  tile that flips `Flags.gameMode` (the one-click
  competitive toggle). The shell bridges the flag to `ryoku-cmd-game-mode` the way
  Keep-Awake bridges the caffeine helper, and pulls Do-Not-Disturb on while it is
  active (`Flags` saves and restores the prior DND so it never clobbers a user who
  keeps DND on independently). Covered by
  `tests/game-mode.sh`.
- A desktop plugin's right-click menu renders the plugin's own settings inline from
  its `metadata.settings` schema - choice chips, a toggle, a slider, and an image
  thumbnail strip scanned from `~/Pictures` - so a widget (e.g. the photo frame) is
  restyled and its picture changed in place, no Settings trip. Mouse-only (the
  wallpaper layer has no keyboard, so text fields stay hub-side); changes persist
  through `ryoku-plugins-place settings`.
- `quickshell/plugins/ryoku-plugins-place` gains `seed`, `settings`, and `forget`
  verbs: `seed` injects a plugin's manifest preset block (default host + default
  settings) into `plugins.json`, filling only what is missing so user edits
  survive; `settings <json>` merges an edit; `forget` drops the entry. Enabling a
  plugin now also seeds, so its settings exist in the right place the moment it
  goes live.
- **Tools can install a dropped file and create its launcher entry.** Beyond
  AppImages and self-contained tarballs, the installer now handles native and
  portable package formats so they open afterwards:
  - Arch packages (`.pkg.tar.zst`, or any tar carrying a `.PKGINFO`) install with
    `pacman -U` through pkexec (the polkit agent prompts); the package's own
    desktop entry is read natively. Previously these were misread as plain
    tarballs and extracted into `~/.local`, producing a broken entry (the binary
    lives under `/opt`), which is why a Warp terminal install never opened.
  - Flatpak bundles (`.flatpak`) install into the user installation with
    `flatpak install --user` (the flathub remote is ensured first so the runtime
    resolves), and flatpak exports the desktop entry. Adds `flatpak` to the base set.
  - `.deb` and `.rpm` payloads are extracted with bsdtar and run through the same
    app-discovery as tarballs (best-effort; an app that hardcodes system paths is
    better served by its native package or flatpak).
  The installer offers exactly these formats; self-extracting `.bin` and `.run`
  files stay out because running an arbitrary installer blind is unsafe.
- **Tools removes the source after a successful install.** An installed app is
  not left duplicated as a download; failure always preserves the source.
- `quickshell/widgets`: desktop widgets on the wallpaper. A new `WlrLayer.Bottom`
  host (per monitor, below windows, namespace
  `ryoku-widgets`), supervised like the pill/visualiser via a `{"widgets", true}`
  entry in `ipc/daemon.go`, carries a clock and a weather widget. The clock ships
  five faces (digital, minimal, analog, flip-card, and a wallust ring clock) with
  12/24h and an optional seconds cluster, plus three toggleable date designs
  (inline, badge, stacked); its accent follows wallust, the brand, or stays mono.
  The weather widget ships three designs (card, minimal, strip) over a live
  animated sky (sun/moon-and-stars, drifting clouds, rain, snow, lightning storm,
  fog) chosen by the WMO condition, with a C/F unit toggle and a today/week scope.
  Every widget is fully customisable, design, size, background (none/card/glass)
  and radius, placement (nine snap zones or a free dragged position), and
  opacity. On the desktop the widgets are interactive: left-drag moves a widget
  (snapping to a grid that fades in, with a press bump and an open/closed-hand
  cursor), the bottom-right bracket resizes it (scrubbing the scale, with a live
  readout), and right-click opens a menu in the carbon-dossier idiom (a 力
  masthead, corner registration ticks, hairline rules, mono spec rows with a
  vermilion hover tick). Right-clicking the bare desktop opens the desktop menu
  (show or hide each widget, settings, reload); right-clicking a widget opens its
  own (cycle the design, toggle date/motion/units, lock against accidental drags,
  snap to a zone, hide it), both ending in the global settings and reload-shell
  actions. The layer is interactive across the wallpaper so the right-click lands
  anywhere, but it sits below windows and a left click on bare wallpaper falls
  through to nothing. State lives in
  `~/.config/ryoku/widgets.json` (a watched `Config` singleton, defaults seeded on
  first run), so a save in Ryoku Settings, a drag, or a menu action retunes the
  running widgets with no reload. Weather comes from Open-Meteo (no key), reusing the pill's cached
  location at `~/.local/state/ryoku/weather-loc.json`; its WMO-to-animation mapping
  and parsing live in `weather/lib/weather.js`, unit-tested by
  `weather/lib/weather.test.mjs`. A `Wallust` singleton watches
  `~/.cache/wallust/colors.json` so tinted widgets retune to the wallpaper.
- **Tools gains a cobalt download view.** Paste a link, choose auto, audio, or
  mute, and watch a sequential queue with per-item progress. Remux rebuilds a
  media file's container losslessly, and a drop zone accepts local files. The
  cobalt API defaults to loopback and falls back to yt-dlp when unavailable, so
  downloads still work on a fresh install.
- **Tools can receive through LocalSend and send a note.** Receive runs a local
  LocalSend v2 server and shows a live tally as files arrive. Text writes a
  typed or pasted note to a temporary file and sends it to the selected device.
- `quickshell/pill`: weather now comes from Open-Meteo (no API key) instead of the
  rate-limited wttr.in scrape, with the resolved location cached at
  `~/.local/state/ryoku/weather-loc.json` so a restart skips the lookup. The
  temperature unit follows the locale (Fahrenheit for US/LR/MM, Celsius
  elsewhere). The pill and calendar readout (`temp`, `condition`, `glyph`) is
  unchanged; `hourly`, `daily`, `humidity` and `city` are now exposed for a future
  hourly/5-day pane. The WMO-code mapping, unit logic and parsing live in
  `lib/weather.js`, unit-tested by `lib/weather.test.mjs` against a captured
  response.
- `quickshell/pill`: the Calendar surface gains local events. A new `Events`
  singleton persists a JSON array at `~/.local/state/ryoku/events.json` (its date
  logic lives in `lib/events.js`, unit-tested by `lib/events.test.mjs`: coverage,
  multi-day spans, time ordering, and the `HH:MM` entry parser). Days with events
  show a dot, clicking a day selects it, and a compact editor under the grid lists
  that day's events (delete on hover) with a single add field that reads an
  optional leading `HH:MM` start time. The surface grows downward only, so the
  pill geometry stays unchanged.
- `quickshell/pill/lib` + `tests/`: unit-test coverage for the launcher fuzzy
  ranker (`fuzzy.test.mjs`, 15 assertions over prefix, substring, and subsequence
  ranking, the usage tiebreak, and `noDisplay` exclusion), plus a
  `tests/shell-unit-tests.sh` runner and a `Shell unit tests` CI workflow that run
  every `ryoku/shell/**/*.test.mjs` (the ranker and the ryoshot
  coords/keymap/annotation libs) on each change. These pure-JS helpers have no
  Quickshell or display dependency, so unlike the advisory qmllint job this is a
  real gate.
- `ipc/ryoku-shell` + `quickshell/pill`: the GNOME keyring password prompt is now
  a pill island instead of gcr's centred GTK dialog. The daemon registers as the
  keyring system prompter (`org.gnome.keyring.SystemPrompter`, interface
  `org.gnome.keyring.internal.Prompter`) on the session bus and reimplements the
  `sx-aes-1` secret exchange (Diffie-Hellman over the 1536-bit IKE group,
  HKDF-SHA256, AES-128-CBC) so gnome-keyring is unaware of the swap. The typed
  secret returns to the daemon over the control socket on its own line, never as
  a process argument (which would leak through world-readable /proc cmdline). A
  new `KeyringSurface` grows the prompt out of the pill centre (the unlock ask,
  the choose-a-new-password ask with a confirm field, and plain confirms), takes
  exclusive keyboard focus, and treats Escape, the backdrop, and Cancel as a
  cancellation. `ipc/prompter.go` and `ipc/secretexchange.go` hold the daemon
  side; `quickshell/pill/Singletons/Keyring.qml` holds the live state. The daemon
  owns the name from startup, so gcr's own prompter stays as the fallback when the
  shell is not running.
- `quickshell/pill`: island appearance styles. The top island now has three
  looks, read from `shell.json` (`islandStyle`) and chosen in Ryoku Settings'
  Shell section: `island` (the classic pill melted into the top frame, the default
  and unchanged), `floating` (a detached pill that hangs just under the frame and
  floats over the content), and `none` (no resting island). An `islandAutohide`
  flag hides the island at rest and reveals it on a hover of the top centre, for
  the `island` and `floating` styles. In every style but the always-shown classic
  island, the reserved top strip collapses so tiled windows rise to the same gap
  as the other three frame edges. A hidden island stays out of the way: only an
  open surface (a keybind), a peek, or (auto-hidden) a top-centre hover summons it,
  so keybinds stay fully functional while a passing toast or OSD never pops it. The
  frame is identical across styles.
- `ipc/wallpaper`: a `refresh` mode (`ryoku-shell wallpaper refresh`) repaints the
  current wallpaper on every output with no transition, so a monitor connected
  mid-session shows the same image without re-animating the displays that already
  have it. The Hyprland hotplug handler calls it after autoscale.
- `quickshell/pill`: the shell's look is now config-driven and live-editable. A
  new `Config` singleton reads `~/.config/ryoku/shell.json` (watched, atomic
  writes, defaults seeded on first run), and the frame and island read every
  appearance value from it: the screen border's corner radius, thickness, surface
  colour, opacity, edge-melt smoothing, and contact shadow (strength and size),
  and the top island's width, height, rest/open corner radius, top gap, bud-melt
  smoothing, and opacity. The mixer/power popouts follow the frame's radius and
  smoothing. Ryoku Hub's Shell Settings edits this file, so a save retunes the
  running shell with no reload; the hand-tuned defaults preserve the shipped look.
- `quickshell/visualizer`: a desktop audio visualiser. A full-width cava spectrum
  rises from the bottom of the wallpaper on a click-through `WlrLayer.Bottom`
  surface, behind every window and per monitor, with vertical-beam bars, a soft
  bloom, and a fading reflection. It blooms while audio plays and settles to a
  calm breathing line when the system is silent. On by default and supervised like
  the pill; `ryoku-shell visualizer` (`Super+M`) toggles it, `ryoku-shell
  visualizer-overlay` (`Super+Shift+M`) raises it over the windows on demand, and
  cava only runs while it is on. Adds the `Spectrum` (64-band cava on the PipeWire playback
  monitor) and `Wallust` singletons under `quickshell/visualizer/Singletons`, and
  the `visualizer` route plus persistent component in `ipc/daemon.go`.
- `quickshell/visualizer`: the visualiser is now config-driven and live-editable. A
  new `Config` singleton reads `~/.config/ryoku/visualizer.json` (watched, atomic,
  defaults seeded), and the spectrum reads its look from it: on/off (also `Super+M`,
  which now persists), style (bars, a filled wave, or floating dots), position
  (bottom, top, or centre), bar/dot shape (rounded or flat), left-right mirroring,
  band count, bar height and width, bloom, reflection, and the idle breathing wave.
  Changing the band count restarts cava with the new bars. Ryoku Hub's Shell
  Settings has a Visualizer tab, with a live preview, that edits this file.
- `quickshell/visualizer`: every style now animates off one per-frame `FrameAnimation`
  ticker locked to the display refresh, easing each band toward its target (fast
  attack, slow decay) so motion is smooth at 60fps+ rather than stepping between
  cava frames. A smoothed `activity` signal (fast rise, ~1s release) crossfades
  between the live spectrum and the idle wave, so a quiet gap fades down and back
  up gracefully instead of snapping off. With the idle wave disabled the spectrum
  fades to nothing on silence (the minimum sliver and the wave canvas clear fully)
  rather than leaving a thin line.
- `wallust`: a new `shell` template writes the live palette to
  `~/.cache/wallust/colors.json` on every wallpaper change. The visualiser's
  `Wallust` singleton watches it, so the spectrum's colours retune to the
  wallpaper. This is the first QML surface to follow wallust at runtime; the Theme
  palette stays static.

### Changed
- `quickshell/launcher`: the rest card's clock/date strip is reworked from a flat
  slab into a solar-arc scene. The clock and greeting read over a filled wave
  horizon that traces the real day: the stretch behind the marker glows the phase
  colour (how far through this phase we are), the stretch ahead stays faint (what
  is left of it), and a sun by day or a carved crescent moon by night rides the
  ridge at its true position. Day runs from the IP-located sunrise to sunset, night
  wraps midnight to the next sunrise, both fetched through the same Open-Meteo call
  as the weather (`daily=sunrise,sunset`, parsed by `sunFrac`); until that resolves
  the marker falls back to a plain clock. It is the same fill-is-elapsed grammar as
  the NowPlaying seekbar below it, so the resting card and the playing card read as
  one family. The sky colours are fixed (golden day, cool night) and deliberately
  independent of the wallust accent, so the sun stays a sun on any wallpaper. The
  old 力 seal is dropped, a recessed `cardBot` surface with a top sheen replaces the
  lighter floating fill, the colon breathes in the phase colour like the other clock
  faces, and the wave drifts only while the palette is shown so an idle launcher
  costs nothing.
- `ipc/`: the daemon is the single owner of `wallust`. A palette-only `wallpaper
  repaint` re-derives colours with no image transition, and the hub calls it
  instead of running wallust itself. Shell chrome (pill, island, widgets,
  plugins, switcher) reads the one colour master, `theme.json` `followWallpaper`,
  instead of `shell.json` `matchWallpaper`, so borders and chrome follow the
  wallpaper together.
- `quickshell/pill`: the `力 CONTROL DECK` is restructured into a tighter control
  centre (~40% smaller footprint) so it reads less like a generic settings list.
  The right column's six stacked sections collapse to three whitespace-grouped
  zones: **Tools** (the capture-launcher strip, now spread edge-to-edge), a new
  **Controls** zone, and **Record**. Controls unifies what were three separate
  sections: Keep-Awake and Game-Mode become two wide session stat-tiles (glyph,
  label, live value; the whole tile taps to toggle and tints when on) over the
  wifi/bluetooth/mic/DND/night quick-toggle row. Record folds the recordings list
  in under one eyebrow with the count. Section eyebrows drop from eight to four,
  the interior hairline rules give way to spacing, the decorative Tools WaveMeter
  is gone, the masthead is slimmer, and the surface narrows from 660 to 590
  scale-units. This also removes the void left by the old file column. No
  functionality is dropped.
- `quickshell/pill`: the mixer popout is reworked from a row of vertical faders
  into an audio control center, while keeping the frame-edge melt and the
  `ryoku-shell mixer` pin. OUTPUT and INPUT each show the active device with an
  inline selector that detects and switches the PipeWire default sink/source
  (`preferredDefaultAudioSink`/`Source`), a horizontal ink fader with a live peak
  meter, and mute. A Bluetooth output adds a chip with battery (native BlueZ
  device), codec, and an A2DP/Headset profile toggle, read from the bluez card via
  `pactl`. An APPS section gives each playback stream its own volume, mute, and
  meter with app icon and name. DISPLAY keeps per-monitor brightness (ddcutil) and
  vibrance (nvibrant), restyled to match. The popout melts to fit and grows as the
  picker expands. New `Singletons/Audio.qml` owns the graph; new `HFader`,
  `MixerDeviceRow`, `MixerAppRow`, and `MixerDisplay` components; `VFader` retired.
- `quickshell/widgets`: a desktop widget's right-click image picker gains a
  **Browse** tile that opens the system file chooser (portal), and its thumbnail
  scan recurses one level into `~/Pictures` (so Wallpapers / Screenshots appear),
  not just the top level.
- `quickshell/widgets`: a desktop-widget tile now honours its plugin's manifest
  default card style (`defaults.desktopWidget.bg`) when the placement pins none,
  so a plugin like photo-frame can opt out of the host card (`bg: "none"`) and
  draw its own frame.
- `quickshell/pill`: the battery surface shows real Health now, read from the
  physical battery device (the synthetic UPower display device reports no
  capacity), and Rate/Time read `0 W`/`Full` on AC instead of bare dashes. The
  soul bead no longer docks on the percentage digits.
- `quickshell/pill`: the island is reworked into the Ryoku carbon-dossier
  language (matching the hub Profile). A 力 foundry stamp leads, the clock is
  tabular over a mono date/weather line, corner registration ticks frame the
  readout, and hairline rules separate a running-app dock from the status cluster
  on flat carbon. Wi-Fi is dropped from the island (it lives in the hub
  Connections section now); battery and notifications stay. New `AppDock` and
  `BatteryGlyph` components. The battery surface is redesigned: a hero percentage,
  the Ryoku wave as the charge gauge, and a rate/time/capacity/health stat grid.
  The pill calendar's today cell is a warm brand marker (vermilion fill, ring,
  flame lap) instead of the cool frame.
- `quickshell/pill`: the island's rest state (idle, collapsed) drops the 力 stamp
  for a cleaner read. A tabular `HH:MM` clock with a vermilion colon leads a
  stacked mono weekday/date, above the workspace wave; the Ame bead's rest anchor
  moves from the stamp to the clock.
- `quickshell/pill`: the now-playing card is reworked into the carbon-dossier
  idiom. A 力 MEDIA eyebrow leads the title and artist, the source/time line is
  mono uppercase, the play seal is flat vermilion (no gloss), and corner
  registration ticks frame it. The album art and the Ryoku wave seek line stay.
- `quickshell/pill` update island: surfaces the git update channel it was built
  for. Its count and target version read the commits the checkout is behind
  `origin/main` (from `ryoku status --json`) rather than pacman package counts.
- `ipc/wallpaper.go`: a wallpaper change keeps the palette of a fixed Ryoku
  Settings theme instead of re-deriving colours from the image (the theme lock at
  `~/.config/ryoku/theme.json`). Wallpaper-driven themes are unaffected.

### Fixed
- `ipc/wallpaper.go`: a live wallpaper could vanish a while after being set and
  revert to the previous one. `stopLive` fired an async `pkill` and relaunched at
  once, and `mpvpaper -f` forks, so a just-launched instance was invisible to the
  next kill: instances leaked, and a leftover one still playing an earlier
  wallpaper reclaimed the background layer. `stopLive` now waits for every
  mpvpaper to actually exit (escalating to SIGKILL), and a launch waits until the
  new instance is really up (its ipc socket appears) before returning, so exactly
  one ever plays and a stale one cannot win. Setting an image over a video clears
  the video reliably now, too.
- `ipc/wallpaper.go`: the "pause live wallpaper when covered" toggle only paused
  for a fullscreen window, so a wallpaper hidden behind ordinary tiled windows
  kept playing at full tilt. It now pauses whenever the desktop is covered on
  every monitor, reusing the same `desktopVisible` coverage test the widget layer
  parks itself on, and reconciles on the window and workspace events that change
  coverage (`affectsCoverage`, shared with the widget gate) rather than only on
  fullscreen toggles.
- `quickshell/launcher` RyoTunes: a batch of fixes so the built-in music finally
  feels native and fast, all in the engine (`Singletons/Radio.qml`) and its `@`
  provider (`providers/media/ytmusic/YtMusic.qml`).
  - **Playback no longer stops a few seconds in.** The "graceful yield" paused our
    own stream whenever *any* other MPRIS player was playing, so a background
    browser tab silenced the music ~4s after it started. The yield is now
    audio-focus: it fires only when another player *transitions* into playing while
    ours is (a deliberate hand-off), never for audio already playing when the engine
    came up (a primed baseline). A player we take over on an explicit play stays a
    baseline, so it never bounces the music straight back.
  - **Play is near-instant, not a ~2s stall.** mpv resolved each track with yt-dlp
    (~1.9s) before the first sound. The provider now pre-resolves the top hit's
    direct audio URL in the background (`prewarm`) as results land, and `play()`
    hands mpv that URL, so the resolve overlaps read time (first sound ~0.16s warm
    vs ~2.1s cold). The videoId rides a `#ryt=` URL fragment (never sent to the
    server) so shuffle and reload-adoption still recover it from the opaque stream
    URL. Raw InnerTube `/player` is not a faster path: YouTube gates playback behind
    PoToken/attestation, which yt-dlp maintains.
  - **Adopted and radio covers are square, not a cropped 16:9 thumbnail.** A
    reloaded stream was adopted as skeletons carrying only a 16:9 `ytimg` frame, and
    radio `/next` dedup'd away the square version of an already-queued track. The
    extend handler now upgrades a skeleton in place with the square cover and clean
    title, and adoption enriches from the current track so the cover lifts within ~1s.
- `quickshell/pill` link: the Bluetooth row and drill-in no longer present a
  dead toggle when bluetoothd is gone. The toggle hides without an adapter, the
  device list line becomes "Service off -- tap to start" (`pkexec systemctl
  enable --now bluetooth.service`, with a transient failure line), the row
  subtext says "Service off" instead of the stray German "Aus", and enabling
  from an rfkill-blocked state unblocks first (`rfkill unblock bluetooth`,
  seat-writable via systemd uaccess), powering the adapter when the unblock
  lands (`setAdapterEnabled` in `LinkBt.qml`, reused by the Link row toggle).
- Wallpaper colours no longer inherit a previous image's tune. `ipc/wallpaper.go`
  `tuneArgs` applies the ryowalls palette tune only when it is keyed to the
  current wallpaper (an `image` match), so a Super+W cycle or a different image
  falls back to default extraction. A green wallpaper is no longer themed with a
  stale complementary (magenta) palette left from an earlier tuning session.
- `quickshell/launcher`: three launcher features shipped wired to tools that no
  package set installed, so they silently did nothing on a real machine.
  `system/packages/base.packages` now ships them and `tests/shell-tool-availability.sh`
  gates all three so the gap cannot reopen.
  - Calculator: `libqalculate` was never packaged, so `ryoku-cmd-calc` fell back
    to a Python evaluator that only did `+ - * / // % **`. `2^10`, `sqrt(16)`,
    `sin(0)`, `15% of 200`, `pi`, `4+3x43`, and units/currency returned nothing.
    Ships `libqalculate` (qalc is the primary path, now gated on its exit code so
    input it cannot parse falls through instead of printing a garbage unit
    string) and hardens the AST-safe fallback to also handle `^` as power,
    `X%`/`X% of Y`/`A +/- B%` percentages, the constants `pi`/`e`/`tau`, and an
    allowlist of `math` functions, so the calculator works even without qalc. The
    script also normalizes hand-typed multiply and divide (`x`/`X` between
    operands, `×`, `÷`, ` of `) so `4+3x43` reads as `4+3*43`. `lib/dispatch.js
    looksNumeric` now routes an unprefixed `sqrt(16)`, `(1+2)*3`, `.5`, or `-3` to
    the calculator (it stays false for app names like `route66`).
    `providers/calc/Calc.qml` no longer starves its own debounce when another
    provider re-runs the results binding. Covered by `tests/calc-eval.sh` (which
    stubs qalc to force the fallback path) and expanded `dispatch.test.mjs` cases.
  - Music: `mpv-mpris` was never packaged, so the YouTube Music mpv stream never
    appeared as an MPRIS player and neither the now-playing card nor the transport
    verbs could see or control it. Ships `mpv-mpris` (autoloaded from
    `/etc/mpv/scripts`). `providers/media/mpris/Mpris.qml matches()` no longer
    leaks the now-playing row into unrelated searches (a substring test against the
    joined keyword list matched any query containing a common letter). `YtMusic.qml`
    stops racing the previous mpv when starting a new stream, and `NowPlaying.qml`
    gains working prev/play-pause/next transport controls. Ships `songrec` for the
    Recognize Music action. `docs/launcher.md` drops the stale socat claim.
  - Rest card: the clock and weather glance rendered weather as text with no icon
    and an unbalanced right column. `RestDashboard.qml` is redesigned with a vector
    weather glyph (new `WeatherGlyph.qml`, sharing the pill's glyph paths), the
    temperature, condition and city, and today hi/lo, balanced against the clock,
    with a clean date-only fallback while weather is still fetching.
- `quickshell/launcher` now-playing: the YouTube Music stream now yields when
  another player starts. `YtMusic.qml` watches MPRIS while its mpv is streaming
  and stops the moment a different player (identity not `mpv`, so Spotify, a
  browser tab, any app) begins playing, so two streams never overlap and the
  card follows whatever is actually playing. The watcher runs only during
  playback, so it costs nothing at rest.
- `quickshell/launcher` now-playing: the cava wave backdrop no longer flickers
  or leaves the analyser running when nothing plays. Its visibility follows the
  fade rather than the per-frame path (an empty path just draws nothing), each
  band keeps a small floor so the curve does not collapse between beats, and the
  seekbar now advances: MPRIS never pushes `position`, so `NowPlaying.qml` polls
  it every 500ms while playing, with elapsed and total time labels flanking the
  transport and the fill gliding between polls.
- `quickshell/launcher` Audio Visualizer action: fired the plain `visualizer`
  verb, which only flips the desktop visualiser's enabled flag while it sits on
  the bottom layer behind every window, so a maximised window hid any change. It
  now fires `visualizer-overlay`, which raises the visualiser over the windows
  (and enables it), so the action actually shows it.
- `quickshell/ryoshot`: the screenshot key (`Super + S`) silently stopped working
  after a **Save** from the toolbar. Save grabbed the shot to the auto-path, then
  ran `kdialog` to pick a destination - but `kdialog` is a KDE tool that Ryoku
  (Hyprland) does not ship, so the `Process` failed to *start*, and a process that
  never starts never fires `onExited`. `dialogMode` stayed `true` forever; the
  per-monitor overlays are `visible: !dialogMode`, so the surface went invisible
  while the instance stayed alive holding `/tmp/ryoshot.lock`. The keybind's
  `flock -n` then turned every later `Super + S` into a silent no-op. The save
  picker now runs through `sh -c "zenity ... || kdialog ..."` (zenity is already a
  dep; kdialog kept as fallback), matching `ryovm`'s `ImportDialog`. Because the
  `sh` wrapper always starts, `onExited` always fires, so a missing or cancelled
  picker drops `dialogMode` and returns to the editor instead of wedging.
- `quickshell/pill`: an app launched from the pill launcher (notably
  Discord/Electron and Vivaldi/Chromium) sometimes came up un-typeable until you
  moved it to another monitor or reopened it. The pill is a full-screen
  `WlrLayer.Overlay` that is always mapped, and its idle keyboard focus was
  `OnDemand`, so when a typing surface closed `Exclusive` -> `OnDemand` the pill
  held the keyboard instead of releasing it to the new window. It now uses
  `keyboardFocus: None` whenever no typing surface is open (the voice surface
  included), `Exclusive` only while a search field is up. Same fix as the
  desktop-widgets layer below.
- `deploy.sh` now carries `keyboard.lua` across a redeploy (added to the preserve
  list beside `user.lua`, `settings.lua`, and the generated drop-ins), matching
  `ryoku materialize`'s seed handling. A `ryoku deploy` was overwriting a
  hand-edited keyboard layout back to the `us` default, the same regression
  `materialize` had.
- `quickshell/plugins`: a desktop plugin's `plugins.json` could be blanked to an
  empty file when two writers landed at once (a drag committing while Settings
  toggled), because every write shared one `$f.tmp`. Each write now uses a unique
  temp and an atomic rename, and both `ryoku-plugins-place` and `discover.sh`
  treat a missing, empty, or corrupt file as `{}` and self-heal it - so one bad
  write no longer blanks the installed list and breaks the plugin store.
- **The package-file installer resolves absolute desktop commands correctly.**
  A `.deb` or `.rpm` desktop entry whose `Exec` uses an absolute path now maps
  onto that exact path in the extracted tree. Searching the payload by basename
  could choose an unrelated script first, so an installed app appeared in the
  launcher but opened the wrong executable.
- `shell/deploy.sh`: the Hyprland config swap is now near-atomic, so a reload can
  never catch `hyprland.lua` missing. It built `~/.config/hypr` with `rm -rf` then
  `cp -a`, leaving a long window with no `hyprland.lua`; a manual reload or a fresh
  login in that window (both bypass the autoreload pause) tripped emergency mode
  and a stale "cannot open hyprland.lua". It now stages the config in a sibling
  dir, carries the preserved user files and generated drop-ins across, then renames
  staging into place; it also touches the entry, since `cp -a` carried the repo's
  older mtimes and an mtime-watching autoreload could otherwise miss the swap.
- `quickshell/widgets`: opening an app on an empty workspace now focuses it. The
  desktop-widgets layer (full-screen `WlrLayer.Bottom`) requested
  `keyboardFocus: OnDemand`, so on a workspace with no window above it that layer
  held the keyboard and a freshly launched window (terminal keybind or app
  launcher) stayed unfocused until you moved the mouse or hit a focus bind. It now
  uses `keyboardFocus: None`; pointer input (widget drag, right-click desktop
  menu) is unaffected, since layer-shell gates clicks by the input region, not
  keyboard interactivity.
- `quickshell/pill` LocalSend receive: incoming transfers now require consent.
  The receiver auto-accepted any device's `prepare-upload` and dropped the bytes
  straight into the download folder. It now holds each offer at `prepare-upload`, shows
  "‹device› wants to send ‹N› file(s)" with Accept/Decline in the receive sheet,
  and issues an upload token only once you Accept (Decline or 60s of silence
  returns 403, so declined bytes never cross the wire). The shell answers over
  the receiver's stdin; the Python program now loads from fd 3 to leave stdin
  free for that channel. Covered by `tests/localsend-receive.sh`.
- **Tools steps aside for the sudo prompt during package installation.**
  The polkit window used to land behind the overlay and could not take the
  password while the shell held an exclusive keyboard grab. The installer now
  marks the privileged step, dismisses the shell surface, and a window rule
  floats and centres the prompt.
- `quickshell/visualizer` no longer pins a CPU core and overheats the machine on a
  high-refresh panel. It ran a `FrameAnimation` once per vsync (re-rendering 96
  bands plus the bloom at 165Hz though cava only feeds 60fps), and the `wave` style
  rasterised a full-width filled curve on a software `Canvas` on the main thread.
  Now a Timer caps updates to ~60fps while sound plays and ~30fps for the idle wave
  (and stops entirely when silent), the wave renders as a GPU `Shape` instead of a
  `Canvas`, and the bloom skips its pass when the spectrum is flat. Wave-style CPU
  fell from ~85% of a core to ~10% and the package temperature from ~95°C to ~67°C
  on a 165Hz panel.
- `deploy.sh` no longer trips a live Hyprland session into emergency mode when run
  from outside the session (ssh, an agent, or the curl recovery, which also calls
  it). The config swap pauses Hyprland autoreload first, but that pause was gated
  on hyprctl being reachable, which it is not when `HYPRLAND_INSTANCE_SIGNATURE` is
  absent from the environment, so the brief `rm`+`cp` window where `hyprland.lua`
  is missing got caught by autoreload. deploy now recovers the running instance
  signature from the runtime dir, so the pause happens whenever a session is up.
- `quickshell/pill`: an auto-hidden island no longer collapses while the cursor
  travels onto its buds (the music/update island and the activity strip). The
  reveal expands the pill, and a bud's x tracks the pill width, so hovering a bud
  collapsed the pill (the music island actively suppresses the pill hover), which
  slid the bud out from under the cursor and hid the island before it could be
  used. A hovered bud (`satelliteHover`) now freezes the pill's expand state, so
  it neither collapses nor slides the bud away and the reveal stays put.
- `quickshell/pill` bar: the bar-mode surface now closes by fading its content
  out against the still-opaque panel, then fading the empty panel, so the busy
  desktop behind never shows through a half-faded surface as a doubled overlay.
  The open and resting looks stay the fused melt; only the bar close changed.
- `quickshell/pill`: hover works again across the whole island. The neck/reveal
  hover zone sitting in front of the pill (added so crossing the tray icons would
  not collapse the island) was a covering sibling holding a `HoverHandler`, which
  swallowed hover from every surface beneath it, so file tiles, action buttons,
  device rows and other controls never lit or revealed their hover actions. Island hover
  is now read by a `HoverHandler` on the pill itself (an ancestor of the surfaces,
  so it never blocks their own hover) OR'd with a neck-only zone that no longer
  overlaps the body.
- `deploy.sh` preserves the user's own and per-machine generated Hyprland files
  across a redeploy. The config swap still replaces the shipped base, but now
  restores `user.lua`, `monitors_user.lua`, `settings.lua`, `theme.lua`,
  `monitors.lua`, and `gpu.lua` from the backup afterwards, so a dev redeploy (or
  `ryoku update` on a checkout) never resets your settings, theme, display layout,
  or GPU pin, matching `ryoku materialize` on a packaged install.
- `quickshell/pill` update island: re-check `ryoku status` on a steady cadence
  (every 5 min) instead of only once at startup, so the island reliably surfaces
  updates that appear during a session and recovers if the first check came back
  empty.
- `deploy.sh` now also installs `ryoku-monitor` alongside the other hardware
  helpers, so the dev loop gets the current version (with the `list`/`apply`/
  profile commands the Displays settings need) instead of a stale package copy.
- `deploy.sh` now builds and installs the real Go `ryoku` CLI (`ryoku/cli`) as the
  `ryoku` command, replacing the old `ryoku/shell/ryoku` dev script (removed). The
  dev mirror now runs the production update CLI (`ryoku status`/`update`), so the
  Hub and island read real data; the dev redeploy is now `ryoku deploy` (the old
  `ryoku update` meant "deploy the mirror"; `ryoku update` is now the real pacman
  system update).
- `deploy.sh` clears any orphaned shell surfaces (`qs -c pill`/`sidebar`/
  `visualizer`) before it restarts the daemon. A crashed or quit daemon left them
  running holding their single-instance lock, so the freshly restarted pill could
  not start and the new daemon died with it, leaving a dead shell after a
  `ryoku update` or `ryoku deploy`. The restart now always comes up clean.

### Added
- `plugin/` (`Ryoku.Blobs`) and `quickshell/pill`: the frame border casts a soft
  contact shadow inward for depth. `BlobGroup` gained `shadowStrength`/`shadowSize`;
  the SDF shader draws a falloff just inside the border (0.5 / 26px), gated to the
  border so the pill and popouts, being the frame swelling open rather than panels
  on top, cast no shadow of their own.
- `quickshell/pill`: a workspace switcher overview grown from the pill centre
  (`Super + Tab`, `ryoku-shell workspaces`). A filmstrip of this monitor's
  workspaces, each a scaled mini-map that draws its windows where they actually
  sit as icon cards (off-workspace windows are unmapped in Hyprland and cannot be
  live thumbnails, so a faithful card layout stands in). Click a window to focus
  it, click a tile to switch workspaces, drag a window onto another tile to move
  it there, or drop it on the trailing `+` tile to send it to a fresh workspace;
  the active workspace and the current drop target carry the brand accent. Window
  icon resolution moved to a shared `Singletons/Apps`, so the minimized tray and
  the switcher resolve icons through one place instead of two copies.
- `quickshell/pill`: an update island on the top-right of the frame. When a newer
  build is available it shows a compact chip (a brand download glyph, the target
  version, and the count of pending commits) that opens the Hub's Updates section.
  While an update runs it mirrors the Hub's progress as a Ryoku wave, and on
  success becomes a Refresh shell button (`ryoku-shell reload`) so the update can
  be applied from here too. The run state is read from a small runtime file the
  Hub publishes; availability is still mock in `Singletons/Updates.qml`.
- `quickshell/pill`: a voice dictation surface, toggled with ``Super+` `` (tap to
  start, tap to stop). `ryoku-shell voice` flips Handy's transcription and
  grows a centre-island Ryoku wave driven by the live microphone (`VoiceBars`
  runs cava on the default input): flat while silent, swelling into highs and
  lows as you speak. The surface is non-focus-grabbing, so Handy types the
  transcription into the focused app rather than the pill. The pill's tray hides
  Passive StatusNotifier items (per spec), so Handy, run `--no-tray`, stays out of
  the island instead of churning the hover row and flickering it.
- `quickshell/pill`: a dedicated 力 INBOX surface for notifications, opened by the
  pill's bell icon. Notifications group per app with expandable stacks, critical
  entries flagged, an empty IDLE state, and clear-all. The bell used to open the
  LINK surface with the notification inbox buried under the connectivity rows.
- The Ryoku desktop shell, imported and reorganized into this tree: the Quickshell
  UI (`pill` bar, `sidebar`, `ryoshot`), the Hyprland
  config in Lua, wallust palette generation, and the per-app configs.
- `plugin/` and the pill-shell frame: the screen frame, brought from the legacy
  shell and reorganized. `plugin/` is `Ryoku.Blobs`, a C++/QML SDF metaball
  module: a rounded border (`BlobInvertedRect`) and bodies (`BlobRect`) that melt
  into one shared smooth-min field, with a velocity spring that squashes them as
  they move. The pill shell hosts the field per monitor: a click-through rounded
  border in Hyprland's outer gap (retracting to nothing on fullscreen), the pill
  itself as a top blob necked into the border (the island reads as the frame
  swelling open at top-centre), and edge popouts under `pill/popouts/` (the mixer
  left, power right) that grow out of the centre-left/right border on hover and
  melt back into it; the music and activity islands stay on a separate field. See
  docs/frame.md. `deploy.sh` builds the module (cmake + ninja + qt6-shadertools)
  onto `~/.local/lib/qt6/qml` when that toolchain is present (skipping cleanly
  otherwise), and `ryoku-shell` points the quickshell processes'
  `QML2_IMPORT_PATH` there. The module ships prebuilt, like the Go binaries.
- `ipc/`: `ryoku-shell`, a single Go program that is the shell's control plane.
  `ryoku-shell daemon` supervises the Quickshell components (restarting them if
  they exit), brings up the clipboard-history watchers and the wallpaper, and
  serves one Unix socket. `ryoku-shell <command>` is the client the Hyprland
  keybinds call. It resolves the active monitor itself and fans out to the
  Quickshell IPC, the wallpaper daemon and wallust, and qylock for the lock.
- `dev-run.sh`, `dev-stop.sh`, `dev-binds.sh`: run the shell from this checkout on
  a live Hyprland session via `RYOKU_SHELL_DIR` (`qs -p`), with quickshell
  hot-reload, so it can be developed without installing anything.
- `README.md`: documented the shell's runtime dependencies and how to run it live.
- `deploy.sh`: installs this tree into `~/.config` (one way; the repo is the
  source) and `ryoku-shell` onto `PATH`. Pauses Hyprland auto-reload across the
  `~/.config/hypr` swap so the missing-file window cannot trip emergency mode;
  `--no-reload` stages the files for the next login.
- Hyprland autostart now launches `ryoku-idle start`; that helper starts
  `hypridle` on laptops only.
- The Super+D screen toolkit gained a Caffeine tile: a coffee-glyph toggle that
  holds `Flags.keepAwake` (and thus the pill and sidebar `IdleInhibitor`) on until
  it is turned back off, so the screen never dims or locks. Unlike the launcher
  tiles it flips in place and stays lit warm while active.
- Keep-Awake now survives a shell reload/restart. The durable idle inhibitor runs
  as an external `systemd-inhibit --what=idle:sleep` process outside the shell's
  process tree (`hyprland/scripts/ryoku-cmd-caffeine`, launched via `systemd-run
  --user` with a `setsid` fallback), so respawning the pill no longer drops it and
  the screen can't sleep during the swap. The in-shell Wayland `IdleInhibitor`
  still provides immediate effect; the pill bridges any `Flags.keepAwake` change to
  the helper (`start`/`stop`) and reconciles on startup. The helper persists the
  request to `~/.local/state/ryoku/caffeine.enabled` and exposes
  `start/stop/restore/hold/release/toggle/status`.
- `quickshell/pill`: a Utilities surface grown from the pill centre (Super+U), the
  legacy bottom-right panel reworked as a centre island. Keep-Awake with a live
  elapsed counter (shared `Flags.keepAwakeSince`), a Screen Recorder card with a
  record-mode dropdown (display / region / +sound) and running controls
  (pause/stop, elapsed, REC pulse), quick toggles (wifi / bluetooth / mic / DND /
  night light via hyprsunset),
  and a recordings list (with file sizes) and play / open-folder / trash. Recording is driven by
  the `Recorder` singleton (`ryoku-cmd-screenrecord`: gpu-screen-recorder with a
  wf-recorder fallback).
- `ipc/wallpaper.go`: after wallust regenerates the palette, call `ryoku-leds`
  so OpenRGB-compatible keyboards and lighting devices follow wallpaper changes.
- `ryoku`: lightweight live-mirror CLI. `ryoku update` refuses dirty repo state,
  pulls with `--ff-only`, deploys the shell and Hyprland config, reloads Hyprland,
  and restarts `ryoku-shell`.
- `quickshell/pill`: ported ActivSpot's live-activity functions as Ryoku-native
  islands. A left strip of automatic status chips (screen recording, Discord
  voice call, WireGuard tunnel) folds open beside the pill while each state is
  live, and a separated album-art/CAVA music island sits to the right that
  expands its own transport controls on hover without resizing the main pill.
- `quickshell/pill`: the REC activity chip stops the recording on click. Its dot
  squares into a stop icon on hover, so the chip reads as a control rather than a
  readout, and the recording can be ended without opening the Utilities surface.
- `quickshell/pill`: a TOOLKIT centre island (Super+D) of screen tools that grow
  from the pill and run self-contained `hypr/scripts` helpers: Google Lens (upload
  a region and open the search), a color picker (hyprpicker to the clipboard), OCR
  (tesseract on a region to the clipboard), a webcam Mirror (a flipped mpv
  picture-in-picture, floated and toggled), and a QR scanner (zbar on a region,
  copying the result and opening URLs).

### Changed
- `quickshell/pill`: the media player's seek line is the Ryoku wave now, a uniform
  sine ripple with a dim track and a bright played crest, matching the WaveMeter
  signature instead of the damped brush stroke it used to draw.
- `quickshell/pill`: the mixer is audio and display faders only. The DND and
  Keep-Awake chips moved out (they already live on the Utilities centre island),
  and each fader now shows its level at rest instead of only on hover.
- `quickshell/pill`: the LINK surface is connectivity only (Network, Bluetooth).
  Its notification inbox moved to the new INBOX surface: the bell icon opens that,
  the wifi icon opens LINK.
- `quickshell`: Keep-Awake shows one icon everywhere (the coffee glyph). The
  Utilities toggle and the sidebar quick toggle dropped their eye and clock glyphs
  to match the Toolkit Caffeine tile.
- `ryoku-cmd-screenrecord`: starting a recording no longer raises a "recording
  started" toast. The REC chip on the pill's activity strip is the live indicator,
  so the toast was redundant noise; the stop and failure notifications stay.
- `quickshell/pill`: the old file tiles show a file-type glyph (archive, image,
  film, music, code, document) instead of a large extension label, and the empty
  state is a faint 力 watermark over a minimal prompt.
- Relocated from the top-level `shell/` to `ryoku/shell/` as part of folding the
  whole desktop into one `ryoku/` tree. The Hyprland config moved to
  `ryoku/hyprland` (the single Hyprland config); the duplicate `fish` was dropped
  for the base `ryoku/apps/fish`.
- Replaced the per-component daemon and toggle shell scripts with the Go IPC: the
  `*-daemon.sh` watchdogs, `cliphist-watch.sh`, and the `launcher`/`sidebar`/
  `clipboard`/`link`/`lock`/`wallpaper`/`wallpaper-picker` scripts are gone. The
  keybinds (`binds.lua`), autostart (`autostart.lua`), and the QML that ran those
  scripts (the power menus, the wallpaper picker) now call `ryoku-shell`. Only the
  two leaf thumbnailers the UI invokes directly remain under `hypr/scripts/`.
- De-branded the import: no upstream name, attribution, or credits; `torii` ->
  `ryoku`, `rishot` -> `ryoshot`, and the matching file and directory renames.
  Removed the em-dashes from the QML display strings (the regex keeps splitting on
  one via an escape).
- Dropped the shell's own lock component; qylock (shipped by `ryoku/`) stays the
  lock, and `ryoku-shell lock` launches it.
- Standardized the terminal and file manager on `kitty` and `nautilus` (what
  `ryoku/` ships): `binds.lua`, the `window_rules.lua` float rule, the wallust
  template (a `kitty` palette now), and the README; removed the `ghostty` config.
- Replaced the import's machine-specific values with portable, hardware-managed
  ones: dropped the hardcoded dual-monitor layout, the German keyboard, and the
  `DP-1`/`HDMI-A-1` -> workspace mapping in the pill and topbar `Workspaces.qml`
  (a monitor-agnostic fixed range now). `hyprland.lua` requires the managed
  `gpu`/`keyboard`/`monitors` and runs `ryoku-gpu`/`ryoku-monitor` from autostart,
  as `ryoku/` does. Fixed the leftover `/home/erik/...` paths, and made `fish`
  match the base (greeting off, `~/.local/bin` on `PATH`).
- Reworked the keybinds: `SUPER+Q` closes, `W` cycles the wallpaper, `B` opens
  chromium, `A`/`SHIFT+A` float (compact) / tile (restore) the window, and `S`
  takes a ryoshot screenshot; dropped the SUPER-tap launcher and `SUPER+T` float.
  `SUPER+[1..0]` focus workspaces, `SUPER+SHIFT+[1..0]` move the window there.
  `SUPER+N` opens Neovim, `SUPER+ALT+E` opens yazi; `EDITOR`/`VISUAL` are nvim.
- `input.lua`: matched the upstream Ryoku input, `sensitivity` 0, no explicit
  `accel_profile` (libinput's adaptive default), `touchpad.natural_scroll` false,
  and hardware cursors. The shell's reversed scroll and a positive sensitivity
  were what felt non-native.
- `monitors.lua` seed uses `highrr`, so a panel comes up at its top refresh
  (165Hz here) instead of the EDID-preferred 60Hz.
- Kept `ryoku/`'s branded `ryoku-fastfetch` as the terminal readout: dropped the
  shell's wallust fastfetch template and `fastfetch/` dir, so wallust no longer
  overwrites `~/.config/fastfetch/config.jsonc`. wallust themes the kitty palette
  and Hyprland colors only.
- The shell reads wallpapers from `~/Pictures/Wallpapers` (the XDG Pictures home,
  was `~/Ryoku/wallpapers`); the random picker, the picker strip, and the
  thumbnailer accept `.webp` alongside `.jpg`/`.jpeg`/`.png`.
- Removed the orphaned `brave-theme/`: the shipped browser is chromium (`Super+B`)
  and the theme was deployed by neither the dev nor the install path.
- `ipc/wallpaper.go`: Super+W now cycles nine hand-tuned awww transitions
  (`fade`, `wipe`, `wave`, and the `grow`/`center`/`outer`/`any` circle reveals)
  picked at random and never repeated back-to-back, instead of the one fixed wave.
  All share one slow, smooth speed (a single `--transition-duration`/`--transition-fps`
  appended to every preset), so only the shape varies. Border colors follow the
  wallpaper via `hyprctl reload config-only` (Hyprland's new parser rejects runtime
  `keyword`, and `config-only` leaves the monitors untouched).
- `quickshell/pill`: the STASH signs itself with a `WaveMeter` house mark under
  the header that fills on open, dropping the Ame bead that used to dock in its
  centre; the surface is wider and taller so the rail and a two-row grid have room.

### Fixed
- `quickshell/pill`: the workspace wave under the clock no longer leaks memory. It
  animated a software `Canvas` at 30fps forever, even while the pill was auto-hidden
  (the pill hides by opacity, not visibility, so the wave stayed "visible" and kept
  ticking), accruing the same idle-`Canvas` leak already fixed in `WaveMeter` and the
  visualiser (~1.2 MB/min here, GBs over a day's uptime). The wave is now a static
  Canvas: it repaints only on a workspace/focus/size change and only while the pill
  is shown. The focus crest still glides on switch, it just no longer shimmers at rest.
- `quickshell/pill`: the island stays open while hovering the tray/minimized-app
  icons. The hover zone that drives `pill.hovered` sat behind the pill, so the
  icons' own `hoverEnabled` MouseAreas swallowed the hover and the island
  collapsed the moment the pointer reached one; the zone now sits in front of the
  pill. It is handler-only (a passive `HoverHandler`), so it reports the hover
  without blocking the icons' clicks or their own hover highlight.
- `quickshell/pill`: surface content rides the blob morph instead of fading on its
  own. `PillSurface` faded content over a separate, shorter timeline than the
  pill's size morph, so on close the content ghosted out while the shape closed;
  its opacity now animates on the morph's exact duration and curve, growing and
  shrinking with the island.
- `quickshell/pill`: the shell fully hides while a window is fullscreen. The
  frame, pill, music island, and edge popouts stayed drawn over fullscreen
  content; the whole shell layer now gates on the active workspace's fullscreen
  state (read from the typed `HyprlandWorkspace.hasFullscreen` rather than the
  workspace's last IPC object, which the monitor refresh could clobber).
- `quickshell/pill`: the music island's spectrum bars no longer animate without
  audio behind them. When cava sends no frames they settle to a flat resting line
  instead of a synthetic wave, so the bars read as real playback levels or rest
  flat, the way VoiceBars already treats the mic.
- `quickshell/pill`: the media player surface is reachable from the UI. Tapping
  the now-playing music island opens it; the tap was wired to the old file board,
  so the media surface had no entry point other than the IPC command.
- `quickshell/pill`: Keep-Awake now holds across a shell reload. The in-process
  Wayland `IdleInhibitor` dies with the pill on every respawn, so a durable
  `ryoku-cmd-caffeine` systemd-inhibit (launched outside the shell) bridges the
  swap; toggling any surface still just flips `Flags.keepAwake`.
- `quickshell/pill`: the Recorder detects gpu-screen-recorder by full command line.
  Linux truncates the process comm name to 15 chars, so `pgrep -x
  gpu-screen-recorder` never matched and a live recording read as stopped.
- `quickshell/pill`: the Recorder runs `ryoku-cmd-screenrecord` by its full path.
  `~/.config/hypr/scripts` is not on the shell's PATH, so the bare name never
  resolved and the Record button silently did nothing.
- `quickshell/pill`: the mixer and power edge popouts close on hover-leave. The
  close spring was underdamped enough to spring the body back open past flush,
  re-triggering the hover and sticking the popout (power especially) open; the
  close now eases out with no overshoot.
- `quickshell/pill`: the activity-strip chips now receive hover and clicks. The
  strip rides left of the pill, outside the pill's input mask, so
  its region was never grabbed and clicks fell through to the window behind; the
  mask now covers the strip's bounds, like the music island and edge popouts.
- `ipc/wallpaper.go`: resolve a symlinked wallpaper directory (`EvalSymlinks`)
  before scanning, so `wallpaper next` and the picker work when
  `~/Pictures/Wallpapers` links to a collection elsewhere.
- `quickshell/ryoshot`: create `~/Pictures/Screenshots` on launch; it did not
  exist, so the screenshot grab failed and copy/save silently did nothing.
- `quickshell/ryoshot`: de-branded the selection label (dropped the leftover
  torii glyph; it now reads `ryoshot · WxH`).
- `quickshell/pill`: music track changes no longer open the main pill as a media
  OSD; main and music islands use their own rounded-shape hover masks, so workspace
  dots stay reachable and the separated music island owns its compact controls.
- `quickshell/pill`: the separated music island's close animation no longer pops.
  `scale` was derived from the animated `reveal` but carried its own `Behavior`
  (a ~220ms lag), and opacity was a constant, so the bubble vanished mid-shrink;
  it now fades with `reveal` and scales directly, retracting cleanly behind the pill.
- `ipc/wallpaper.go`: Super+W no longer lags. The retheme (wallust palette, the
  Hyprland reload, and the OpenRGB LED pass) ran synchronously under the wallpaper
  lock, so every press blocked on the multi-second `ryoku-leds`/OpenRGB device scan
  and presses serialized behind it. The keybind now only fires the transition and
  returns (~150ms); the palette+border reload and the slow LED pass run on
  coalescing background workers, so rapid presses stay smooth and the settled
  wallpaper still themes once.
- `quickshell/pill`: removed the island's on-hover wave animations. Both the
  per-icon hover underline (a crossfading trail of orange marks across the status
  row) and the island-open wake-wave streak read as a glitchy wave line on hover;
  both are gone (WakeWave.qml and its latch deleted), and the icons just brighten
  on hover. The hover content clips to the pill and fades in as the island opens,
  so it loads immediately instead of staying blank until the morph settles.

### Not included
- The GRUB theme (the system boots with Limine) and the SDDM theme (a 38 MB
  third-party video, and the login screen is qylock). Bring either in later if
  wanted.
