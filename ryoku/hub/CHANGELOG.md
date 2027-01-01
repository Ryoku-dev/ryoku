# Changelog: ryoku/hub/

## Unreleased
- **Connections > VPN has a Tailscale row.** Install opens a terminal that installs
  Tailscale, starts its service, lets your account control it and shows the link
  to sign in. After that the row has an on/off switch, and Sign out under its
  Settings.
- A terminal opened from Settings says so when wrong passwords locked your account,
  instead of only refusing the right one.
- A terminal Settings opens in WezTerm has its own window name, so the window rules
  that float it over Settings apply there too.
- Settings lets you turn on sound for a reload video and set its volume.
- The one line Settings shows for a subshell or a launcher design reads in your
  language, and so does what Niri says it cannot do for one app.
- Card Studio: a deleted design goes to the Trash, also from another disk, and can
  be restored from there.
- Card Studio: Designs shows your own designs first, each with its own picture, and
  a new one gets a name of its own. A design whose project file is damaged is
  listed too, and says where the rest of it is.
- Fixed: Card Studio opens what is left of a design that lost a picture, as a copy.
- Fixed: Undo on a new Card Studio design no longer takes the design itself apart.
- Fixed: Card Studio takes BMP and AVIF pictures, links to a picture, and names with
  a % in them. Adding a picture is several times faster and says that it is on its
  way.
- Fixed: a picture that cannot be read no longer leaves an empty design behind, and
  the start page of Card Studio keeps the reason.
- Fixed: playing a friend's card keeps its window open on systems with Weston 16.
- Fixed: the page of a friend's playable card says how to know its window on desktops
  that draw no title bar.
- Card Studio's Electron window lists the installed fonts and names the one a
  design uses.
- **About > Credits says who makes Ryoku, at the top.** neur0map is the creator,
  owner and lead developer, aethctl and feelyourwarmth maintain the NixOS port,
  and dodo986 is the top contributor to the Ryostore. The Keepsake page says
  the same of aethctl and feelyourwarmth.
- About > Credits names Omarchy for the base of the boot splash and for the
  Nomarchy style, no longer for the alpha versions.
- **A phone's Home page is told when a task failed**, so it need not show it as
  paused.
- **Undoing a Ryoni turn from a phone says which files it changes.** With a
  current Ryoni, files changed again since the turn stay as they are, and the
  phone is told how many.
- **A phone can answer the approvals of an Oh My Pi thread.** They only said to
  continue on the computer. A request too long to show in full still does.
- **Ryoni on a paired phone goes on while this computer is locked.** Super+K >
  Phone > Access has a switch for each phone, Ryoni while locked. It is on for
  phones paired from now on and off for the ones paired before.
- **A phone can start a Ryoni thread with its own model, thinking level and
  access.** It can also try a turn again, shorten, snooze, delete or restore a
  thread, and see which ones still work.
- **A message sent to Ryoni over a bad connection arrives once.** The phone gives
  each action an id, and a repeat gets the first answer instead of a second run.
- **A paired phone is told what really happened in Ryoni.** A step you refused no
  longer counts as done, a stopped answer and a turn that broke are marked, a run
  that could not start is not put as a question, and a title with a word such as
  /events keeps its name. The words of a turn that still runs are on its page.
- **A phone can see what a Ryoni thread changed, and commit, push, undo or redo
  it.** Files that look like keys or passwords keep their contents on the
  computer. A locked screen or a phone you removed stops the action.
- **Keeping a subshell's own look is a tile beside the four styles.** On the
  Style page, Subshell design used to be a small switch further down. Turn the
  tile on and every bar, dock, launcher and subshell keeps the shapes and fonts
  it was made with, while your apps keep the style you picked.
- **Updates asks before backing up files in a checkout's way.** The prompt now
  shows every colliding untracked path in a list before the choices to back up
  and move or stay. An older Hub gets the paths in the prompt text instead.
- **The Oni Helper page offers no Ryoni where there is none.** On Fedora and Void
  Linux its button opened Ryoku apps, which does not list Ryoni there. The page
  now says that Ryoni is not available for the system yet. A Ryoni from its own
  installer opens as before.
- **Undo in Settings leaves alone what another program changed since.** It reads
  the setting again first. A value it did not write stays, and Settings says so.
  The same goes for one line of a list, one part of the system card, several
  Undos in a row and Card Studio.
  Undo still writes over another program's value, without a word, on or with:
  - pages that follow their own file: the screenshot tool, keypresses, the
    launcher, do not disturb, performance, bar and dock items, the reload cover
    and add-ons;
  - pages that do not read again: accounts, colours, fonts and icons, graphics,
    installed apps, launcher entries and shortcuts, the lock screen design,
    mouse, night light, phone, power, quick settings, sign-in and the time zone;
  - the Undo of a whole page's reset. The system card's reset is protected;
  - shell settings stored as one block, such as the notification sounds;
  - the hotspot's password;
  - a setting that could not be read just then;
  - a value written in the same moment as the Undo's own save;
  - a change that takes more than two seconds to save, as behind an open password
    prompt.
  Undo lasts only while the window is open; after closing it there is nothing to
  undo, and nothing says so. Copying the keyboard layout to the sign-in screen
  cannot be undone at all.
- **Updates shows why an update stopped, even when it stopped at once.** A run that
  ended within its first moment was called "no longer running", and its own reason
  was lost from the page and from the file it stood in.
- **Unlock with your face shows on the Lock screen page even where it cannot run (#1271).**
  Search found the row but the page hid it. It now shows switched off and says it
  needs Howdy or FaceLock set up with an infrared camera.
- **Choosing a lock screen design works while a subshell's lock screen is on (#1273).**
  Settings no longer marks a built-in design as in use then, and Use switches the
  lock screen to that design.
- **A browser picked in Settings opens your links too (#1258).** Choosing one under
  Defaults now also makes it the app for web links and pages, in place of an
  older default set by another program. System browser leaves that alone.
- **Choose which display notifications show on.** Notifications & pop-ups has a
  new **Show notifications on** choice: all displays, the display that is active
  as each one arrives, or one display by name. A saved display that is unplugged stays listed. Saving or
  applying a rice leaves your choice alone.
- **Lithic has clearer colours in Settings.** The page and its cards have a fine
  line that lights up near the pointer, and the open page stands on a quiet
  raised tone with its icon in the accent. The layout is the same.
- **The browser shortcut has a System browser option.** Select it in Settings
  > Apps > Defaults to follow the system again. An existing shortcut choice
  is kept until you change it.
- **Lock screen has a switch to unlock with your face.** It shows under Unlocking
  when Howdy or FaceLock is installed and its camera is infrared, and is off by
  default.
- **Settings is translated into Spanish again (#1198, #1200).** The Updates page,
  the overview and the page summaries were still in English, and the clock in
  the page header now follows your clock format.
- **Voice typing offers GigaAM v4 for Russian (#1218).** A 255 MB model that also
  handles English. It needs the newer transcription engine this release ships.
- **The second GPU is read at startup instead of waiting for About.** The
  `SysInfo` startup probe only read the first graphics card, so `sysGpu2` stayed
  empty until About opened and ran `SysInfo.load()`. It now reads the second GPU
  with the same `clean_gpu` pipeline as `ryoku-sysinfo`, appended at the end so
  existing field indices stay unchanged.
- **Two computers with the same name keep their own Ember key.** The name sent for
  the key was only the hostname, `ryoku` on most installs, and a new key replaces
  the one with the same name. It now carries a short mark for each computer, such
  as `ryoku · 3f2a`, hashed from the machine id. A computer whose old key was
  replaced makes a new one by itself; a key revoked on the website stays revoked
  until you sign out and in again.
- **Signing out also revokes the computer's Ember key on the server**, once the
  account server knows how. Offline, signing out still finishes.
- **Community videos in shared RyoTunes libraries show their cover art.**
  The Hub backend accepts canonical public YouTube and Google CDN artwork URLs
  for community videos and fetches them on demand with size and content checks.
  Private uploads still require RyoTunes' own cache, and cover handles stay
  scoped to the paired phone and are refused when music sharing is off. A
  public cover is fetched once per handle lifetime, and sharing is checked
  again after the fetch before the image is sent.
- **Cards can be shared whole, with their own QML.** Share makes a sealed
  `.ryocard` file and a QR; the file opens only with the QR. The binder checks it,
  shows a red warning with every check, waits five seconds and asks for a hold
  before it adds anything. A received card's code only ever runs in a locked box
  without network or files (`ryoku-hub cardfile`, `docs/card-security.md`).
  `ryoku-shell hub open binder` opens the binder.
- **Paired phones can control playback while the desktop is locked.** Each
  paired phone has an "Allow controls while locked" switch under Phone. When
  enabled, it can play, pause, change tracks, adjust volume, switch wallpaper,
  browse shared RyoTunes music and fetch cover art without unlocking the desktop. The phone
  cannot unlock the computer, turning Desktop controls off clears every locked
  grant, and pairing a phone again starts with the grant off.
- **Cards no longer sync, and the Creator plan, submission and review are gone.**
  `ryoku-hub` stops talking to cards.ryoku.dev: `account link|unlink|submission|review`,
  `badge online|sync|erase`, `cards refresh`, `design fetch|upload-pending|approve|retire`,
  `studio submit` and `studio guide submit`, `studio render --linked` and `profile
  card --linked` are removed, and so are the online switch, server erase, scene
  links and animated published designs. `account status` keeps only sign-in and
  Ember. `badge issue` and `badge revoke` stay for Mika with `--key-file`; Ryoku
  Centre signs owner badges. A friend's badge in the binder now comes from the team
  list and shows only when the card's own device key signed the print; a revoked
  badge shows nothing, and an unreachable list reads `badgeList: "offline"` without
  failing. Cards already in your binder stay as they are.
- **Card Studio opens every section in its one Electron window.** Picture,
  Adjust, Words, Layout and Badge are tabs of Your card, and the separate
  Quickshell "classic" window and its rail button are gone. If Electron cannot
  start or has no WebGL2, the Quickshell Studio opens the same section;
  `RYOKU_CARD_STUDIO=qml` or `ryoku-shell studio use qml` keeps it for good.
- **The Sends line follows the helper's read-aloud voice.** The Oni Helper page
  read the voice-typing engine, so the cloud-voice sentence was wrong in both
  directions. It reads the voice the helper reads aloud with, from the helper's
  own status.

- **A policy Ryoku did not write has no button in the Hub either.** The page
  checked held and installed before foreign, so an admin-written entry equal to
  the packaged URL showed a Take it back button that asks for nothing and
  changes nothing. Foreign is checked first, like Ryoni.

- **A leftover is shown one next step.** The helper ends its browser line with the
  terminal command, and the page put that sentence straight above the control that
  runs it. The shown note drops the command now; the tool's own output keeps it for
  anyone reading it in a terminal.

- **A policy Ryoku did not write is a line, not a button.** The removal dialog built
  its rows from the uninstaller's note and asked for a password for any Ryoku-id
  entry, including one the record has nothing for. The revert leaves such a file byte
  for byte, so the prompt came back for the same entry every time. The dialog reads
  each browser now: an entry of ours gets its control, and a file Ryoku never wrote
  gets one line naming it and saying the administrator has to remove it.

- **A take-back answers the row it belongs to.** The removal dialog wrote each
  answer to the place the row had when its prompt opened, so two browsers started
  together left one stuck on "Taking it back" while the other's answer landed on the
  wrong row. Rows are found by browser id now, and the dialog's danger control runs
  the Oni uninstaller once: after it has run in this dialog, the control finishes the
  Ryoni removal instead of running a removal that already happened.

- **The Oni Helper row names the voice that reads aloud.** It said nothing leaves the
  computer until you press Send, while a cloud read-aloud takes the answer's text to
  its own service every time you pick it. The row now names that service, from the
  voice Settings reads answers with, in the same words the helper's own line uses.

- **A browser Settings could not read offers to read again.** The row still showed
  Install for a browser whose state nobody had seen, while its own note told the person
  to press Disconnect. An unread row now gets one control, Check again, which asks
  Ryoku what the browser holds with a plain user read and gives the row the action its
  real state has.

- **A browser Settings could not read is not called clear.** The Oni Helper row
  took a failed status read as "nothing installed", so a disconnect said the browser
  was done and the confirmation promised only what a home install needs. An unread
  browser keeps its action and says it may still hold the extension.

- **A leftover system policy is named, browser by browser, with a button.** The
  uninstaller exits 0 after printing what it could not take back; the Ryoni removal
  closed the dialog and said nothing. Each browser left with a policy now gets a row
  that runs `ryoku browser remove` and answers from the read after it.

- **The Oni Helper row says how long answers really stay.** It stopped after the
  first sentence: the helper keeps the newest 32 threads and sweeps them only when
  the next ask runs, so an answer can wait in memory until Oni Helper restarts.
  The row now carries the same pair the helper and Ryoni use, word for word.

- **Every escalation names the packaged helper.** The user, profile, app and
  Bluetooth callers passed a bare `ryoku-host` to pkexec, and the phone page ran
  it through a PATH lookup in the backend. Each shipped policy and rule grants
  `/usr/bin/ryoku-host`, so a `~/.local/bin/ryoku-host` could answer a prompt
  meant for the system one.

- **Settings waits for the admin prompt it starts.** A browser install or
  disconnect was killed after 15 seconds, while the password dialog may still be
  open, and the row kept its old words. The privileged verbs get two minutes and
  a failed call re-reads the browser; the disconnect now says it takes the
  system-installed extension back through an administrator's password.

- **A failed Oni removal no longer blocks Ryoni.** Settings showed the
  uninstaller's raw line and stopped. It now says what may still be here and
  offers **Remove Ryoni anyway**; the tool line goes to the log.

- **Oni says when text actually leaves.** The **Show on browser selections** row
  promised nothing goes to the model until you ask. A pill action sends the
  selection on the click, so the row now reads
  **Nothing leaves this computer until you press Send or pick an action**, and it
  says the answers are dropped on the next ask.

- **Oni says what a question carries, in one set of words.** The browser approval
  step and the **Show on browser selections** row now state
  **Sends: your selected text · site name**, the same line the helper composer
  shows before you press Send, and the selections row says answers stay in memory
  for two hours after their last use.
- **Flatpak browsers show up with the reason.** A Zen or Firefox from Flathub was
  left out of Settings › Oni Helper entirely, so turning on browser selections
  looked like it had worked. The row now says its sandbox does not read this
  account's registration.
- **The Shortcuts page names the Oni Helper keys.** The two binds the helper
  installs read **Oni Helper: Ask about selection** and **Oni Helper: Selection
  actions** instead of two identical **Run oni-helper** rows.
- **Remove Oni Helper when you remove Ryoni.** Uncheck the option to keep Oni
  Helper; it will not be able to use Ryoni models after removal.
- **Set up Oni Helper from Settings.** Ryoku apps lists the account install,
  and the Oni Helper page opens its installer in Ryoni.
- **Oni Helper shows when browser selection help is ready.** Firefox and Zen
  get steps for their own add-on, and the model row names Ember and Ryoni Auto.
- **Displays › Colour has Accurate**, the colours the panel reports in its EDID.
  On Hyprland, Wide is BT.2020 and washes out a DCI-P3 panel.
- **Screen capture's folder fields show the default as `~/Pictures/Screenshots`**
  and `~/Videos/Recordings`. The full path ran past the field's edge in the
  wider styles.
- **`ryoku-hub desktop keybind add|remove <keys> <command>`** lets an app's
  installer add one shortcut to your custom shortcuts, so it works on Umbriel,
  niri and Hyprland alike. It refuses a key combination already in use, and
  remove takes back only the exact shortcut it added.
- **On Umbriel, Keyboard shortcuts and the Super+K sheet show your changes.**
  They listed the shipped keys only, without your moved, switched-off or own
  shortcuts.
- **Firefox is the Hub's default browser.** The default-apps page called Zen the
  default whenever it was installed, and Chromium otherwise. It now follows
  `ryoku-app`, which opens the browser: Firefox, then Chromium, then Zen.
- **Get more docks, launchers, lock screens, notifications, pop-ups and quick
  settings** open the subshells in Ryostore, which bring those parts now. The
  greeting styles row is gone: the Store no longer offers them.
- **About › This computer › Secure Boot** shows whether the firmware enforces
  Secure Boot. Turning it on signs the boot files and adds this machine's keys,
  then offers a restart into the firmware settings to switch it on there.
- **The Lid setting can also keep running on battery.** In Power & battery,
  Keep running with the lid closed has an Only when plugged in option under
  More options, shown while the switch is on, with a battery warning. It
  defaults on, so existing machines still sleep on battery.
- **System > System check** shows what `ryoku doctor` found. Repair one thing or all
  of it with the password asked for on the page, ignore what you do not mind, or
  hand it to Ryoni's Doctor.
- **Updates says when something still needs a look** after an update, and **Ask
  Doctor** explains a failed one.
- **Ryoku apps offers Ryofiles (experimental)**, a file manager in your Ryoku style. It is at an early stage, so nothing installs it for you.
- **Card Studio is a canvas.** Start from a ready-made design, drag shapes, icons and
  pictures onto the card, draw with a brush or a pen, and edit words where they
  stand. Choose several layers at once, size and turn them together, line them up,
  and copy and paste between designs. The side panel shows only what fits what you
  chose.
- **Use on my card** puts a design on your card at once, with no limit on size or
  motion, and later edits show on it as you make them.
- A design on your own machine can draw with **your own QML**, as a layer or as the
  whole card. It shows in the pictures and GIFs you share; the file never leaves.
- Card Studio shares a design as a GIF. A friend who adds it to their binder keeps a
  still picture; a card that moves for friends still goes through review.
- Submitting a card for friends needs a Ryoku account with the **Creator plan**, or an Ember plan that includes it. Card Studio says so before you start, and submitting now happens only there. Wearing your own design and sharing it stay free.
- Everything in Card Studio can be done from a terminal: `ryoku-hub studio guide`
  explains it to you or to an agent, with the rules a submission must pass.
  `ryoku-hub profile get` and `set` change the rest of the card.
- A team badge given to this computer now arrives by itself. There is no code to
  paste, and a changed badge replaces the old one.
- Terminal > Greeting picture can use your Ryoku card, once you have saved it as
  a picture from your profile.
- The light that crosses a card is fainter and slower, and comes at uneven
  moments instead of every few seconds.
- Displays > Brightness keys has **Turn the screen off at zero**.
- A large photo for your card or a design is **scaled down instead of refused**, up to 32 MB. Designs with a long moving picture, such as Goodnight Paper, no longer fail with "picture exceeds the size limit".
- A card design with an emblem and no art shows the emblem in its window instead of an empty one, in Card Studio and once it is saved.
- The preview on Style is plainly a picture now. Its switches no longer light up or move under the pointer, and the caption says so.
- **Use a saved setup** says which folder it needs: the one Export your setup made, with a file named rice.json in it. Choosing an ordinary folder such as Downloads now explains that.
- Your own shortcuts can run **when the keys are pressed or when they are released**. The same keys can do one thing on each, which makes push to talk. This needs Hyprland (#59).
- Window behaviour has **Open Settings in a tile**. Settings then sits beside your other windows instead of floating above them (#109).
- Fonts & icons can install the **Microsoft fonts** (Arial, Times New Roman and others) and **Vazirmatn** for Persian. Both come from the AUR, and the rows hide where there is none (#525, #593).
- App launcher has **Your own entries**: give a command, a script or a web address a name and an icon, and every launcher lists it like an app (#801).
- **Reset to defaults** on Subshell settings puts back one subshell's own settings, and Undo brings them back. Other subshells and the desktop keep theirs.
- Keyboard takes up to four layouts: **More layouts** adds a third and a fourth, each with its own style. A longer list written by hand is no longer cut when you change a layout.
- **Snapshots kept** on Updates sets how many snapshots stay before the oldest goes. It asks for your password and leaves snapper's other settings alone.
- Updates has two buttons: **Update Ryoku** and **Update system**. Turn on Update the whole system too for one button that does both (#519).
- **Settings wears each style for real.** Material is now Material 3: pill buttons, grouped rows, tonal surfaces, ripples and spring motion, without Lithic's rulers, numbers and marks. Adwaita and Fluent have their own sizes, sidebars and lists too. Lithic looks as it did.
- The VPN page switches Cloudflare WARP on or off while its client is installed (#65).
- Pressing keys another shortcut uses offers Swap, so the two trade keys in one step.
- **Settings shows only what you have.** Subshells, bars, docks, launchers, notifications, pop-ups, lock screens, widget sets and terminal greetings no longer offer anything to install. Each page has an Open Ryostore button for more. Update and Remove stay.
- Desktop add-ons no longer has a Bundles section, and Account profiles shows only when this computer has one.
- Launchers that come with Ryoku have a picture of their own in App launcher.
- Apps › Ryoku apps lists only optional apps. RyoManager and Ryostore come with the desktop.
- Installed apps and At sign-in open in RyoManager while it is installed. Settings draws them itself without it.
- Opening Settings straight on a page another app draws shows Home behind it instead of an empty window.
- Install Ryoport and Ryotunes directly from Installed apps. After installation, you can show or hide each app in search.
- Show or hide your card on the Hub profile without opening Card Studio.
- Touchpad gestures can change volume or mute audio. The editor checks zoom
  levels and keeps the Hyprdrive swipe on the plugin page.
- Umbriel users can turn title bars on or off in Window Manager.
### Fixed
- **Installing or removing the voice engine from Settings now asks for your
  password.** The terminal runs the package operation with `sudo`, as the
  Sounds page does (`quickshell/components/voice-typing/DictationStore.qml`).
- A rice you export no longer contains your city and coordinates. The Python bar saved them there for its weather.
- **Settings pages scroll with the mouse wheel again.** Wheel and trackpad
  steps move the page at once, and no step is lost while a search result is
  being shown (`quickshell/components/SettingsPage.qml`).
- Your card appears at once on Home. Settings checked its design again from scratch, over the network, every time it opened.
- Home no longer shows an old picture of yours in place of the card design you wear.
- Open Ryostore works again from every page, and pages load their pictures from this computer instead of downloading them each time.
- Lock screens from Ryostore show their picture. Orbital's no longer starts on a black frame.
- Widget sets name their widgets and can be removed again, and searching for them lands on the right section.
- Window Manager offers Install for newly published sessions even when the local package list is old. It asks before updating the system.
- Clicking an open dropdown again closes it. Switching between dropdowns keeps the keyboard on the new menu.
- Card Studio saves changes even when opened directly. Switching sections resets the scroll position and Layout previews Home.
- Card sharing reports clipboard failures and waits for the picture to load. Taking a card offline waits for any upload already in progress.
- Applying a design shows its result and offers a preview. A failed save keeps the current project open.
- Window Manager names the enabled plugins that need rebuilding after a compositor update.
- Ryoku Account checks Ember access separately from Creator and links to the terms needed to share a card.
- **Your card appears in its saved design from the start.** Settings waits for
  the selected design and its image layers instead of flashing the static card first.
- **Your card picture loads again on merged-/usr systems.** Settings can
  inspect and display the saved image without losing its existing card design.

### Removed
- The built-in Oni System page. Ryoni is installed and configured separately.

### Added
- **Credits for what Oni's desktop tools, browser use and local models build
  on.** About > Credits lists Orca, typesafe-computer-use, agent-browser,
  Obscura (the light browser engine that ships with Ryoku), llama.cpp and the
  Julia-1 and Laya models
  (`quickshell/schema/about.js`, `../../NOTICE`).
### Changed
- **Live cards move to cards.ryoku.dev.** Everyone's live cards, the binder's
  checks, Creator designs, submissions and reviews now go to Ryoku's card
  service at cards.ryoku.dev; team.ryoku.dev keeps only badges and team
  designs for org members. Card errors say "Ryoku's card service" and a failed
  request names the hostname that failed (`backend/teamhttp.go`,
  `RYOKU_CARDS_URL` beside `RYOKU_TEAM_URL`).
- **The Style page and the wallpaper picker share one colour choice.** Colours
  now offers Ryoku, Wallpaper or Fixed palette, and either surface moves the
  same setting in Ryogami. Fixed palette picks its scheme from the shell's
  catalog, so the choice actually applies across the desktop
  (`schema/style.js`, `components/style/ColourStore.qml`).
### Removed
- **Hyakki is not a Settings page.** Apps no longer installs, turns on or
  removes it, and a finished update no longer offers to open it.
### Added
- **Oni System is one switch and an Open Ryoni row.** Harnesses, models, the
  Gate, Kura, approvals and the log moved into the Oni area of the Ryoni app,
  and the row opens it with `ryoni app overview` (`schema/oni-system.js`).
- **About credits the work inside Ryoni.** Prowl, Hermes Agent, OpenClaw,
  Hindsight, PicoClaw, Engram, OpenAI Codex, Letta, Paperclip, Superpowers,
  OpenSpec, Spec Kit, the Elephant-Goldfish Model, Harper, SCOWL, foldhash,
  write-good, retext-equality and blocklint, textstat and proselint each have
  a row, and the full notices are in `../../NOTICE` and the app's
  `THIRD-PARTY-NOTICES` (`quickshell/schema/about.js`).
- **Settings moves the new Lithic way.** Dialogs grow out of the button that
  opened them and close back into it, menus unfold from their control, notices
  swell in, and the sidebar's mark glides between pages like liquid.
- **Card Studio brings in designs from outside sites.** A new Resources
  section, after Design (`ryoku-shell studio open resources`), takes what a
  site's Copy to clipboard button copies. Battlefield emblems from
  emblemsbf.com come in as editable layers with the same position, size, turn,
  flip, colour and opacity; Battlefield's own shapes are EA's artwork, so each
  is drawn with the closest Ryoku library item (exact for plain geometry, a
  Ryoku stand-in otherwise), or the emblem's page link brings in its exact
  picture. GTA emblems from gtalogo.com, and Iconify or any SVG code, come in
  as a vector picture. A warning says designs on outside sites are other
  people's work and may hold game or brand artwork, so only use what you're
  allowed to; pasted code is read as data and never run, and anything you
  publish still goes through review. Everything pasted is added as one Undo
  step (`quickshell/studio/panels/ResourcesPanel.qml`, `ryoku-hub studio
  paste`).
- **Card Studio is its own app.** The launcher entry Card Studio, Settings
  Home › Customise and `ryoku-shell studio open
  [design|picture|adjust|words|layout|badge|submit|share]` open it. Design is
  a layer editor: shapes, icons from an open 962-item library (Ryoku shapes,
  Tabler Icons under MIT, game-icons.net under CC BY 3.0), your own pictures
  and GIFs, and text, on the Background, Art 1 to 4, Frame and Emblem planes,
  each moved, scaled, turned, slanted, flipped, mirrored, coloured and
  outlined, with motion presets (spin, sway, pulse, bob, drift, orbit, wobble,
  flicker, blink, shimmer, bounce, float) looped over 1 to 6 seconds,
  ready-made animated icons, and a Motion budget meter (moving planes cost
  pixels per frame and bake at card scale, still ones at double). The card
  editor's tabs Picture, Adjust, Words, Layout, Badge, Submit and Share moved
  out of Settings into it; its Share tab has no Binder button, and the binder
  stays on Settings Home. Anyone can wear their design with **Use on my
  card**, with no badge or plan; the Emblem plane shows in the badge seal,
  which only badge holders' cards draw. Friends see the still picture you
  share, which does not update; with Creator, **Publish** sends the design
  for review, and once approved and published friends see it moving and kept
  up to date. Projects are kept in `~/.local/share/ryoku/card-studio/`
  (`quickshell/studio/`, `backend/studio.go`, `backend/studiobake.go`).
- **Mouse & touchpad binds any touchpad gesture (#979).** Where the window
  manager keeps a gesture list (Hyprland), Gestures lists each finger count
  and direction with its action: switch workspace, special workspace, move,
  resize, close, float, fullscreen, cursor zoom or scroll-drag. It takes the
  place of the swipe switch and its finger count, shows an older swipe as the
  first gesture until the list is edited, and refuses a gesture an earlier one
  already covers (`components/mouse-touchpad/GestureList.qml`, `gestures.js`).
- **Power & battery can keep a laptop running with the lid closed (#907).**
  A Lid section, shown when the machine has one, holds the switch: plugged
  in, a lid close locks and turns the built-in screen off instead of
  sleeping; on battery it still sleeps (`schema/power.js`, `pages/Power.qml`).
- **Sounds and Displays set the volume and brightness key steps (#916,
  #927).** Sounds › Volume keys takes `audio.volumeStep` (1 to 20%) and
  Displays › Brightness keys takes `display.brightnessStep` (1 to 25%), the
  steps the media keys and the Orpheus wheel use (`schema/sounds.js`,
  `schema/displays.js`, `pages/Displays.qml`).
- **Notifications & pop-ups has a Critical alerts break through switch
  (#962).** On by default; off, Do Not Disturb holds back critical
  notifications again. Game Mode holds them back either way
  (`schema/notifications.js`).
- **Enterprise Wi-Fi joins from Settings › Wi-Fi (#959).** A university or
  work network (WPA2-Enterprise, 802.1X, eduroam) asks for a username above
  the password; Advanced holds the sign-in method (PEAP or TTLS), phase 2
  (MSCHAPv2 by default), and an optional CA certificate and server domain
  (`components/wifi/EnterpriseFields.qml`, `ryoku-hub wifi connect --eap`).
- **Mouse & touchpad has a touchpad speed (#945).** It follows the mouse's
  pointer speed until it is moved, so nothing changes on its own, and the two
  scroll rows read "Wheel scroll speed" and "Two-finger scroll speed"
  (`schema/mouse-touchpad.js`; a schema bind can `follow` another until it
  has its own value, `Singletons/Changes.qml`).

- **Credits name Prism, which Downloads' engine adapts (MIT).** The About page
  links Jan Sechovec's download manager, the source of ryoget's split and
  resumed transfers, download folders and checksums
  (`quickshell/schema/about.js`, `../../NOTICE`).
- **Card rarity counts generation-aware hardware and every connected display.**
  Nine tiers, Common to Master, are calibrated around a Steam Hardware Survey
  reference, and the card studio's Share tab lists what each display adds
  (`quickshell/registry/rarity.js`, `quickshell/Singletons/CardCode.qml`,
  `CARD-RARITY.md`).
- **Hub Credits now names oh-my-pi as the source of Rashin's native agent
  engine and self-improvement workflows (MIT).** The About page links to
  the project and names Can Bölük and Mario Zechner
  (`quickshell/schema/about.js`, `../rashin/NOTICE`).
- **Credits name what Kit's Downloads and the Rashin bar's Web stand on.**
  anacrolix/torrent for the BitTorrent engine (MPL-2.0), Motrix and cobalt as
  the references the download manager and its link handling were designed
  from, and Wiktionary for the definitions in web search (CC BY-SA 4.0); the
  yt-dlp row names Downloads' fallback too (`quickshell/schema/about.js`).
- **The Clipboard page can turn on finding pictures by the text in them.** Off
  by default, with what it costs said beside it: the clipboard reads copied
  pictures only while it is open and for two minutes after, about 100 MB for a
  second or two a picture (`quickshell/schema/clipboard.js`).
- **Launchers from subshells and bar styles get their Settings controls.** A
  contributed launcher's `settings.json` beside its entry is read the way a
  RyoStore launcher's is, with the same parser and limits, so the App launcher
  page offers its hidden apps, favourites, sections and other cards. A shipped
  item resolves under the shell root, a store item under its unpacked folder.
  A box that never built the shells index has Settings ask the shell for one,
  so a contributed launcher in use (now the default) is listed and shown as in
  use (`quickshell/components/launcher/LauncherStyles.qml`,
  `quickshell/LauncherSettings.js`, `quickshell/ShellIndex.js`,
  `quickshell/ShellIndexFile.qml`).

### Removed

- **Achievements and the Points Shop leave Settings.** They will move to the
  Ryoku Shop, the online store, as part of the profile section in its layout.
  Their profile decorations go with them: stickers, backgrounds including the
  animated Black Prism, profile fonts, card palettes and the featured badge.
  Saved progress stays in `~/.local/share/ryoku/progression.json` for the move,
  and `1b3834fb0` on origin/hyperion holds the last version with the whole
  feature (`quickshell/registry/progression.js`,
  `quickshell/Singletons/Progression.qml`, `quickshell/pages/Achievements.qml`,
  `quickshell/pages/PointsShop.qml`).

### Changed

- **Orpheus is the default launcher.** A fresh App launcher page starts on
  Orpheus, its summary names Orpheus and Kairos, and searching for orpheus
  finds the Launcher style row; Hero, Main, OkShell and Kairos stay a click
  away (`quickshell/components/launcher/LauncherStore.qml`,
  `quickshell/registry/summaries.js`, `quickshell/schema/launcher.js`).

- **The Clipboard page drops the panel's size and corner settings.** The new
  palette takes them from the design in use; the page gains Open the clipboard
  and keeps the history's size, clearing and weekly clearing
  (`quickshell/schema/clipboard.js`).

- **The Quick settings page follows the new panel.** Its blocks are listed in
  the new order, the switches sit under Connections and switches, the session
  row is Session buttons, and Top right is the default position
  (`quickshell/schema/quick-settings.js`).

- **Long dropdowns scroll and stay inside the window.** A menu holds about ten
  rows with the next one showing, opens below its control or above it when that
  has more room, never covers the control, scrolls with the wheel, touchpad and
  keys, and opens on the current choice; labels that mix writing systems keep
  one baseline (`docs/lithic/library/qml/Lithic/Menu.qml`, `Popover.qml`).
- **Groups and lists use the whole setting row.** Chip groups, ordered picks,
  toggle lists and editors sit under their title at full width instead of
  beside empty space, Writing checks lays its switches out in columns, fields
  and pickers keep comfortable widths, and taller single controls line up with
  their titles (`docs/lithic/library/qml/Lithic/SettingRow.qml`,
  `components/RowControl.qml`).
- **Search, section links and deep links land on the setting you asked for.**
  This includes rows under More options on the Rashin page, which no longer
  shifts as it finishes loading (`components/SettingsPage.qml`).
- **The Rashin settings page opens without holding up the window.** Its sections
  build across frames, unchanged controls stay in place when status arrives, and
  hidden sidebar outlines no longer build copies of the open page's section links.
- **Theia's model picker offers models that can run.** It reads availability
  from Rashin, checks a saved model in the background and uses display names to
  explain missing keys or unavailable models, pointing to Providers or Use light model.
  The provider model menu loads on request with at most 100 searchable matches.
- **In place starts with Fix or translate.** Text already in the target language
  gets spelling, grammar and punctuation fixes without changing its meaning.
- **Fix writing has a built-in English checker and Your words**
  Save spellings you use, choose an English dialect and see the Harper 3.2.0
  Go port, SCOWL-derived dictionary and foldhash word identity hash credited in About
  (`components/rashin/TheiaWords.qml`, `schema/about.js`, `../../NOTICE`).
- **Theia's 21 optional features have switches on the Rashin page**
  Options appear while each feature is on, and Save to Rashin also sets Collections
- **Rashin app features open in Rashin's own Features settings**
  The Hub shows how many of its 20 optional features are on without starting Rashin
- **Credits name the tools behind Theia and Ask**
  The Harper Go port, write-good, weasel-words, too-wordy, proselint,
  retext-equality, blocklint, textstat, eSpeak NG, Piper and yt-dlp
- **Rashin has a Theia section.** Turn triple-tap Right Alt or Left Alt while highlighting on or off, pick what it starts with, the
  language it translates into, and a model (or leave it empty for Rashin's light model). Keep captures on local models only and add
  text recognition languages, installed on demand for Arch, Fedora and Void (`pages/Rashin.qml`,
  `components/rashin/Sight*.qml`, `schema/rashin.js`).
- **Keyboard shortcuts has a key menu for Theia in place.** Pick the key you
  tap three times with text selected, Right Ctrl unless you change it
  (`pages/Shortcuts.qml`, `components/shortcuts/BindRow.qml`).
- **Keyboard shortcuts offers menus for Theia's gesture keys.** Choose one of six modifier keys
  for triple-tap screen boxes and another for highlighted text, with keycaps in Shortcuts and the
  Super+K sheet. Each row says when it needs Rashin on (`pages/Shortcuts.qml`, `components/shortcuts/`).
- **Notifications & pop-ups shows Ryoku's own card and pop-up moving, in the design in use.** The Ryoku
  tiles and an example above each gallery play a real recording, light or dark like the desktop, and hold
  still with reduced motion (`pages/Notifications.qml`, `components/notifications/DesignExample.qml`).
- **Tester certificates name the Ryoku version that tester tested.** A badge code can carry a signed
  program (version 3, `ryoku-hub badge issue --program "Ryoku v2 Hyperion"`); the certificate shows it
  beside Issued by and Issued on, the Badge tab under the issue date, and `badge inspect`, `status` and
  `list` report it. Tester badges from the first round read Ryoku v2 Hyperion; codes without a program are
  unchanged, and Make a code in the owner tools takes an optional program (`backend/badgecodes.go`,
  `components/badge/Certificate.qml`, `components/about/BadgeTab.qml`).
- **Wobbly windows waits on Window animations, like the open and close effect.** Its switch did nothing
  while animations were off; the section now shows with them on, and a search for it lands on Window
  animations otherwise, as the old Hub's greyed switch did (`schema/animations.js`).
- **Voice typing shows a model set outside Settings as Custom, and says so when its file is missing.**
  A configured model that is not one of the listed ones gets its own In use row with the file name and counts
  as ready when the file exists (`backend/dictation.go`, `pages/VoiceTyping.qml`, `components/voice-typing/DictationStore.qml`).
- **Ethernet, VPN and DNS are pages under Connections, and a saved Wi-Fi network has IP settings.**
  A manual address on the connection in use is undone after 20 seconds unless kept; `ryoku-shell hub open ethernet`,
  `vpn` or `dns` opens them (`pages/Ethernet.qml`, `Vpn.qml`, `Dns.qml`, `components/network/`, `Singletons/NetworkLink.qml`).
- **Keyboard has a style for the second layout (#816).** Second layout style
  lists the xkb styles of the second layout, like Persian (Windows), and keeps
  them in the second slot of `kb_variant` (`,winkeys`). Changing the first
  layout's style leaves it alone, and choosing another second layout clears it.
  A first second layout also adds Alt+Shift unless a switch key is already set,
  and Copy sends every layout and style to the sign-in screen
  (`components/keyboard/KeyboardStore.qml`, `keymap.js`).
- **Lock screen has a switch to retry a waiting password prompt (#790).** Under
  Password prompt it writes `~/.config/qylock/auth-retry` (`$XDG_CONFIG_HOME` when
  set), is off by default, and applies from the next lock
  (`schema/lock-screen.js`, `components/lock-screen/LockPromptStore.qml`).
- **Bluetooth has a headset mic switch (#878).** Under Headsets, "Switch headsets
  to call mode for the mic" is on by default, as before; turn it off to keep
  headsets in stereo when an app opens a microphone. It reads and writes
  WirePlumber's saved setting through `ryoku-bt-audio mic`, and is off with a
  reason when WirePlumber or `wpctl` is missing (`pages/Bluetooth.qml`,
  `components/bluetooth/BluetoothStore.qml`).
- **Window behaviour gives each display its own tiling layout (#866).** With two
  displays and a window manager that tiles each workspace by itself
  (`perWorkspaceLayout`), Tiling offers Same layout on every display. Turn it off
  and pick a display to set its layout, which applies live and is kept through
  `ryoku-output-tiling`. The display list follows a display being plugged in or
  out; other window managers keep one shared layout and show neither row
  (`pages/WindowBehaviour.qml`, `components/window-behaviour/OutputTilingStore.qml`).
- **Settings > Updates chooses what the bar's update dot counts (#877).** Under
  Automatic checks, Update notifications picks Ryoku only (the default), System
  only or Both. It does not change what Update now installs
  (`schema/updates.js`, `components/updates/UpdatesStore.qml`).
- **A lock screen design changes only after the admin password is accepted.** Use
  asks for the password first and writes the lock screen's own choice after the
  sign-in screen took it, so Cancel or a refused password leaves both screens on
  the design they had and the page says so (`backend/lock.go`,
  `components/lock-screen/LockDesignStore.qml`, `pages/LockScreen.qml`).
- **Home's search never sits under its buttons.** In a narrow window the search door kept its full width and ran under the expand and Binder buttons; it now takes only the room they leave (`components/Home.qml`, #836).
- **The update log keeps its drag and its tail.** Dragging the log's scroll rail no longer hands the drag to the page, and every scroll rail in a scrolling page keeps its own drag. The log follows the newest lines until you scroll away and again once you are back at the bottom, and a read that comes back empty mid-run no longer blanks it (`components/updates/UpdateLog.qml`, `docs/lithic/library/qml/Lithic/ScrollRail.qml`, #872).
- **Rail icons sit in the middle of their tiles.** Each destination's icon and label were pinned to the top of the tile at any scale; they are now centred (`docs/lithic/library/qml/Lithic/Rail.qml`, #829).
- **A bar style that cannot be switched on says so.** When the shell's
  `shells commit` fails after Use, the Bar page shows why instead of calling the
  style in use, and the bar that was running stays (`Singletons/Changes.qml`,
  `components/bar/BarStyles.qml`, `StyleGallery.qml`).
- **Every badge may have its own card design, and wear it at once.** Testers
  and contributors now get the studio's design section too (it was NixOS, Core
  and Founder only), and any active badge's approved design is drawn
  (`backend/badge.go`, `teamlist.go`, `components/about/BadgeTab.qml`). A
  checked design can be worn on this machine right away with **Wear on this
  machine** (`ryoku-hub design wear|unwear`, `backend/designwear.go`): it is
  copied to `profile/design/`, checked again with a pack's limits on every
  badge status, needs this machine's own active badge, and shows on this
  machine's card only (Home, the studio, the expanded card, and the pictures
  Copy and Save make). It is never published: the card record and friends'
  binders keep the classic card until nero approves the design, which then
  takes its place and drops the private copy. **Stop wearing** removes it.
- **No card style switch in the studio.** The Stand style is its owner's own design, set up for them, so Layout no longer offers a Card style choice; a card already wearing Stand keeps it, and its cutout and Stand's name controls show only there (`components/about/CardEditor.qml`).
- **A blocked team request says so.** When Cloudflare's bot check or an error page answers in front of team.ryoku.dev, card sync, the binder and badges now say the request was held back or the gate could not be reached, instead of "team response exceeds 4096 bytes" (`backend/teamhttp.go`).
- **Card styles are personal.** The Stand style is its owner's own look, no
  longer a switch every badge holder gets: each built-in style belongs to
  GitHub logins (`backend/cardstyles.go`, `stand`: neur0map), the studio's Card
  style row (and the cutout) shows only to a holder whose login owns one and
  lists only those, and choosing or importing a style you don't own is refused.
  A holder who had the Stand style set publishes a classic card with their own
  words, and a friend's binder draws a style only when the vouching badge's
  login owns it. Every other badge holder makes their own look through a team
  design (Badge tab › Save for Mika › `/card submit`).
- **A friend's Stand card has words in its balloon.** A traded card's record carries no motto, so the speech balloon stood empty in the binder; it now speaks Ryoku's motto, 力と美のために included, when the card brings none (`components/about/styles/StandCard.qml`).
- **Badge holders' own words reach friends' binders.** With a badge, a live card
  carries your motto (up to 128 characters) and, on the Stand card, your Stand's
  name (up to 64) in a signed version 4 record; the stock motto is never sent,
  and changing either publishes again. A friend's binder draws them in the
  classic card's flavour box and the Stand card's balloon and 『』 name only when
  the team service vouches for an active badge on that card; otherwise it keeps
  the card's own line, or Ryoku's motto when there is none, so the flavour box
  is never empty (`backend/cardwords.go`, `cardrecord.go`, `cardrecordbinder.go`).
- **Badge holders get ten early binder refreshes a day.** A holder's Refresh
  asks team.ryoku.dev at once, whatever the next check time or a pause says,
  ten times per badge per UTC day as the gate counts them; the binder says how
  many are left and when they come back, then keeps the usual schedule. Opening
  the binder never spends one (`backend/cardpull.go`, `components/about/Binder.qml`).
- **Going back to a Settings section you just left is instant.** A page stays loaded for 20 seconds after you
  leave it (up to five, Home included), so switching back skips the fresh load and shows the page at once. A page
  you return to re-reads its live data in the background (displays, Wi-Fi, accounts and so on), and a page left
  longer reloads. Pages kept out of sight stop polling and spawning work (`Hub.qml`, `components/SettingsPage.qml`, `pages/`).

### Added
- **The Stand card style, neur0map's own.** Card studio > Layout > Card style
  draws your card as a JoJo Stand card on a manga page
  (`components/about/styles/StandCard.qml`): 「NAMEの奇妙な機械」, your picture in
  an inked panel with a speech balloon of your motto, the sound effect and ゴゴゴ,
  and the machine graded A to E on the Stand's six parameters
  (`registry/stand.js`). A cutout of your picture's figure (Picture > Cutout,
  `ryoku-hub profile cutout`) lets it break out over the panel's border. The
  Stand gets its name from your motto, or from Words. Pointed at, THE WORLD
  stops time and the chart draws in; let go, it freezes yellowed under TO BE
  CONTINUED. At rest and with reduced motion it is still. The card code,
  sharing, the seal and moving pictures work as on the classic card. Friends
  see the style through a signed version 3 live record, which only a machine
  whose badge's login owns the style publishes. Everyone else's card is classic.
- **Moving card pictures for badge holders.** With a badge, the card's picture
  can be an animated GIF or WebP or a short video (MP4, WebM or MKV, up to
  10 MB and 60 seconds), and the card studio offers your live wallpaper when it
  is a video that fits. It plays, silent and looping, only while you point at
  the card or Home's plate and Settings is in front with motion allowed; at
  rest it shows its first frame and decodes nothing. Photo, Black & white and
  Dots all work on it. Without a badge a moving GIF or WebP keeps its first
  frame and videos are not offered. Every picture is now checked by its
  content, not its name, by `ryoku-hub profile picture`; a file over the limit
  is refused with its size. Shared card pictures and `.ryoprofile` files stay
  still (`backend/profilepicture.go`, `components/about/CardMotion.qml`).
- **Installed apps (Apps).** Every app you can open from app search, read from
  `gpk apps --json`, with its size, where it came from and its version. Ryoku's
  own apps (from `ryoku apps list --json`) are pinned on top with Update when a
  newer version is ready (the Ryotunes 2 preview on Hyperion), Remove, and Get or
  Open and Sources in RyoStore. The list sorts largest first or A to Z, groups by
  size (over 1 GB, 100 MB to 1 GB, 10 to 100 MB, under 10 MB, unknown), filters
  by system packages, AUR, Flatpak or this account and finds by name. Each app
  can be left out of app search (the launcher's hidden list, with Undo) or
  removed: Settings reads the removal plan first and says which packages need
  it instead of offering a removal the package manager would refuse; the
  confirmation names what goes with it and the space that comes back. System
  packages are removed in place through `pkexec ryoku-host apps --stdin-cancel`,
  Flatpak and your own apps through gpk as you, the AUR in a terminal; progress
  comes from the tools' events, with Cancel and Retry. A space overview draws
  engraved bars by source and by size group. Get more apps opens RyoStore.
  With a gpk older than 0.7.0 the page says that listing apps waits for the
  next update and points at Updates, while Ryoku's own apps still show.
- **Apps renamed.** Default apps is now Defaults, Startup apps At sign-in and
  Add-ons Desktop add-ons; their ids, old names and links still work.
- **Ryoku badges for testers, contributors and the team.** Each machine has a
  request code; Mika answers testers and contributors with a signed badge code,
  and nero signs NixOS, Core and Founder codes. A code only works on the
  machine that asked for it, with a device-key card id and at most eight active
  badges per login. The badge is a seal drawn in the role's ink, with a
  certificate view, and friends' binders show it only after checking the signed
  record at team.ryoku.dev; unchecked records clearly use picture-supplied facts
  without a badge. Team members can preview their own card and badge design
  and send it to Mika; nero's newest approval wins and older approvals cannot
  replace it. Design images have a pack-wide decoded-pixel budget and bounded
  rendering sizes, with animations only while live (`quickshell/components/badge/`,
  `components/about/BadgeTab.qml`, `components/about/design/`,
  `Singletons/Badge.qml`, `backend/badge*.go`, `backend/design*.go`,
  `release/team-badges/`).
- **A display whose tiling layout was never set from Settings shows its live
  layout.** The per-display chips read only the layouts Settings had saved, so
  one set elsewhere showed no chip; they fall back to the compositor's own
  answer for it (`pages/WindowManagerPage.qml`).
- **The key step settings sit with what they step.** Volume key step is on
  General › Sounds and the brightness key step on Displays, both saved as you
  change them, instead of under Desktop › Notifications
  (`pages/SoundsSettings.qml`, `pages/DisplaysPage.qml`).

### Added
- **Enterprise Wi-Fi joins from Connections (#959).** A university or work
  network (WPA2/WPA3-Enterprise, 802.1X, eduroam) asks for a username next to
  the password; Advanced holds the EAP method (PEAP or TTLS), phase 2
  (MSCHAPv2 by default), and an optional CA certificate and server domain
  (`pages/ConnectionsEnterprise.qml`, `ryoku-hub wifi connect --eap`).
- **Input's touchpad card has its own speed and is open on a laptop
  (#945).** Touchpad speed follows Sensitivity until it is moved, the two
  scroll rows read "Wheel scroll speed" and "Two-finger scroll speed", and
  the card starts open when the machine has a touchpad
  (`pages/InputPage.qml`, `schema/InputPage.js`).
- **Touchpad gestures beyond the workspace swipe.** Input > Touchpad lists
  every gesture that is on. Each row picks fingers, a direction, and an action:
  switch workspace, special workspace, move, resize, close, float, fullscreen,
  cursor zoom, or scroll-drag. A store that still has only the old swipe toggle
  keeps that left/right workspace swipe until the list is edited. Up and down
  are not added as a workspace swipe. A later row on the same fingers and axis
  is marked as already used. A 3-finger and a 4-finger row can share a
  direction, and the editor says so. A zoom level the compositor would
  reject stays on the row and is not saved. Editing the list turns the old
  swipe toggle off before the list is written, so removing the last row
  does not bring that swipe back. A compositor that does not model the
  list, such as Wayfire, keeps the swipe toggle and the finger count
  (`pages/GestureEditor.qml`, `pages/gesture/GestureNote.qml`,
  `pages/InputPage.qml`, `schema/InputPage.js`).
- **Keybinds opens a conflict view, and the search reads a chord.** The
  conflict count in the action bar is now the way in: clicking it narrows the
  legend to every shortcut holding a clashing chord, so both sides of a clash
  read together instead of one row saying it conflicts with nothing visible,
  and each row names what it is bound to beside it. The lens shows as a chip in
  the search field, not as a category in the rail, and a search inside it
  stays within the conflicts. The search field also accepts a chord the way
  someone writes one, so "ctrl+l", "CTRL + L" and "Control+l" land on the same
  shortcut, and typing "super" lists the Super family. A chord names exactly the
  chord: "super left" finds Super + Left and not Super + Shift + Left, while free
  text such as "close" or "num 3" still searches labels. A bind another config
  wrote with its own modifier words is found by the Ryoku names too, and the
  mouse keys answer to the button names the legend shows, so "super lmb" and
  "super scroll up" find their rows
  (`quickshell/pages/KeybindsPage.qml`, `quickshell/Combos.js`).
- **Volume key steps are configurable in General > Sounds.** The value saves
  immediately across bars, docks and shell controls, and its revert button
  restores the default 5% step (`pages/SoundsSettings.qml`).
- **Desktop > Notifications steps the volume and brightness keys.** Two
  steppers, Volume step (1 to 20 percent) and Brightness step (1 to 25 percent),
  5 shipped, written as `audio.volumeStep` and `display.brightnessStep`, so the
  keys that raise the pop-ups move by the amount chosen here
  (`schema/DesktopPage.js`, `Hub.qml` in the shipped defaults).
- **A WireGuard tunnel's or VPN profile's settings open under its row in
  Connections > VPN.** Both get auto-connect and what they connect to; a
  tunnel also shows its traffic while up, edits its name, endpoint, allowed
  IPs and keepalive, sets its address and DNS with the IP settings box, and
  opens as a .conf in the text editor to load back with Load changes;
  Remove moved there from the row (`pages/ConnectionsVpnDetails.qml`).
- **Connections has an Ethernet tab.** Each wired adapter gets a card with
  its link (profile, speed and address), Connect or Disconnect, the saved
  profile to use when there are several, Auto-connect, and the same IP
  settings a saved Wi-Fi network has. It goes through the shell daemon, and
  `ryoku-shell hub open ethernet` opens the tab
  (`pages/ConnectionsEthernetTab.qml`).
- **A saved Wi-Fi network's IP settings can be changed in Connections.** IP
  settings, beside Auto-reconnect, switches between DHCP and a manual address
  and gateway and sets the network's DNS servers. A change on the network in
  use reverts after 20 seconds unless it is kept (`pages/ConnectionsIpEditor.qml`).
- **Connections has VPN and DNS tabs.** VPN lists the saved WireGuard
  tunnels, with on/off, import from a .conf and remove, and NetworkManager VPN
  profiles with on/off; DNS picks the system resolver (DHCP, Cloudflare,
  Google or custom servers). Both go through the shell daemon, the same calls
  the bar makes, and `ryoku-shell hub open vpn` or `dns` opens the tab
  (`pages/ConnectionsVpnTab.qml`, `pages/ConnectionsDnsTab.qml`,
  `Singletons/NetworkTopic.qml`).
- **Updates lets you choose Ryoku notifications, system notifications, or both (#877).**
  This does not change which packages Update now installs.
- **Window Manager: a second display can run its own tiling layout.** With the
  display link off, selecting a non-main output shows only its Tiling layout.
  The choice applies live to that output's workspaces and comes back at login.
  Linking again puts that output back on the shared layout. Save is unchanged
  (`pages/WindowManagerPage.qml`).
- **The per-display tiling choice shows only where the compositor supports it.**
  Other compositors keep one shared layout and show no display link
  (`pages/WindowManagerPage.qml`, capability `perWorkspaceLayout`).
- **Connections' Bluetooth tab has a headset mic switch (#878).** "Switch
  headsets to call mode for the mic" is on by default, as before; turn it off to
  keep headsets in stereo when an app opens a microphone. It reads and writes the
  saved WirePlumber setting through `ryoku-bt-audio mic`, and is disabled with a
  reason when WirePlumber or `wpctl` is missing (`quickshell/pages/ConnectionsPage.qml`).
- **Machine offers "Keep running with the lid closed" (#906).** A new LID card
  on the Machine page carries the opt-in that keeps a laptop running on AC when
  the lid shuts, locking the session and blanking the panel instead of
  suspending. It is off by default, never applies on battery, and re-runs the
  lid policy as soon as it is switched, so a lid already shut is handled
  without a logout.

### Fixed
- **Removing a terminal picture no longer waits for a hover.** Its Remove
  button shows on every picture you can remove.
- **Closing a screenshot leaves Settings clickable, and pictures open in
  one dialog.** The enlarged screenshot was a second dialog parented to the
  window's overlay, and a Lithic dialog left its hidden preview plane there;
  the overlay stayed shown and took every click until Settings was restarted.
  The plane now joins its parent only for an embedded preview
  (`docs/lithic/library/qml/Lithic/Dialog.qml`, `Popover.qml`). A design's
  detail now fits the window, at most 860 wide and 90% high, with its body
  scrolling above an action row that stays in sight. Enlarging a picture,
  next and previous swap the details for a viewer in the same dialog: the
  wheel zooms at the pointer from fitted to 400%, a drag pans, a double click
  goes between fitted and actual size, and Escape goes back to the details
  first. Subshells, Bar, Dock and App launcher share it
  (`components/shells/PictureDialog.qml`, `ImageViewer.qml`,
  `ScreenshotGallery.qml`, `ShellDetailDialog.qml`).
- **A display's layout chip shows the layout applied to it (#932).** The
  per-display tiling store read the window manager's workspace list first,
  which a layout change does not refresh, so after the 3 s settle a chip fell
  back to the old layout; the layout `ryoku-output-tiling` saved now comes
  first (`components/window-behaviour/OutputTilingStore.qml`).
- **Typing in the Keybinds search no longer flashes the shortcut cards.**
  The search rebuilds its cards on every keystroke, and the grid placed them
  a frame or two late, so each key showed every card stacked at the top left
  first. Cards now take their places in the frame that shows them, on every
  page laid out in balanced columns (`ryoku/ui/CardColumns.qml`).
- **The per-display tiling chips show the layout you picked.** On a second
  display, a chip kept its old value after a click, because the compositor
  sends no event for a layout change. The chip now shows the layout that was
  applied. A layout set from the bar shows only once the Hub records it, so
  the chip can lag a bar change (`pages/WindowManagerPage.qml`).
- **The conflict view and the search read the user's custom shortcuts as they
  stand, not as they were when the page opened.** The lens and its notes were
  built from the legend the page fetched on open, whose Custom section is the
  saved state, while the count reads the live draft. A custom shortcut added
  this session was counted and then absent: a clash with a shipped shortcut
  showed one side of the pair, and two custom shortcuts on one chord showed
  nothing. The Custom side of the lens is now rebuilt from the store, labelled
  and keycapped the way the saved legend labels it and keeping the provider's
  own "not on" reason for a bind it has seen
  (`quickshell/pages/KeybindsPage.qml`).
- **A compositor's own fixed shortcuts are counted again.** The legend marks
  them with the same kind it marks a user's shortcut -- Wayfire titles its
  exclusives that way -- so the skip that keeps a custom row from shadowing
  itself swallowed them too, and a clash with one went unreported on Wayfire.
  A user's row is now told apart by its category and id, never by its kind
  (`quickshell/Combos.js`).
- **A custom shortcut no longer reports shadowing a Ryoku shortcut it does not
  use.** The legend carries the user's custom rows as well as the shipped ones,
  and the conflict check walked that copy, so every custom row shadowed itself
  and was labelled as a clash with a shipped bind, naming itself in the note.
  The rules now live in one place, with a custom row counted once
  (`quickshell/Combos.js`, `quickshell/pages/KeybindsPage.qml`).
- **A shortcut imported from another config with its own modifier words now
  counts as conflicting when it lands on a Ryoku shortcut.** An imported bind
  keeps the spelling its config wrote ("MOD + Q", "SUPER_L + ALT_L + Left"),
  and only the import engine folded those words, so two binds on the same
  physical keys read as different keys to the page. The search folds the same
  words now, so "super+q" finds a bind stored as "MOD + Q"
  (`quickshell/Combos.js` `normKeys`, `searchTokens`).
- **Animations follow a preset switch, and curves apply in one tap (#1006).**
  Advanced showed the old preset's values after switching until the Hub was
  reopened; it now re-reads the compositor after a preset switch or a save.
  Rows you changed are marked with a Reset, the preset card can reset them
  all, and Motion's Apply to windows puts the chosen curve on every window
  animation.
- **GTK4 and libadwaita apps use Ryoku's icons without a manual pick.**
  Apps such as Files read the icon theme through gsettings, which kept
  whatever another desktop had set when no theme was chosen in Settings.
  `ryoku-hub desktop icon-theme apply`, which `ryoku update` runs, now points
  gsettings at the theme the GTK settings name, without remembering it as a
  pick (`backend/icon_theme.go`, `../cli/internal/updater/materialize.go`).
- **Animations follow a preset switch, and a curve applies to windows in one
  tap (#1006).** Each animation's values were read once when Settings opened,
  so a preset switch left them on the old preset; they are read again after a
  switch or a save. An animation you changed is marked changed whatever its
  values, its reset drops your entry so it follows the preset again, and
  Curves gains Use for windows.
- **Lock themes downloaded from the Store show their preview (#952).** The
  Store keeps a lock theme's preview as catalogue art and never installs it,
  so the Lock screen page drew a blank tile; it now borrows the Store's cached
  catalogue preview.
- **A friend's card keeps its rarity and points.** Settings published the card
  record before the machine's full read-out was in, so a slow machine's record
  said 0 threads, 0 Hz and 0 px wide and friends' binders showed its rarity
  and colours dropping and coming back. The record now waits for the read-out
  and the distro (`quickshell/Singletons/Badge.qml`, `CardCode.qml`).
- **A changed card picture shows at once.** Your own picture, a friend's newer
  card and a friend's newer record all rewrite the same file, and Settings kept
  showing the first picture it loaded until it restarted; the picture's URL now
  carries a revision (`quickshell/components/about/CardFigure.qml`,
  `ui/Singletons/ProfileStore.qml`, `backend/cards.go`, `cardrecordbinder.go`).
- **A badge's seal is no longer clipped into the card's picture.** The still
  a record's picture is cut from leaves the seal off, so friends no longer see
  a sliced copy of it (`quickshell/components/about/TradingCard.qml`,
  `CardShare.qml`).
- **Verified cards stay verified.** When team.ryoku.dev could not hand over a
  fresh record, a friend's card fell back to its picture's facts without its
  badge; the binder now keeps the last record it verified, does not download an
  unchanged picture again, and team.ryoku.dev serves records and pictures fresh
  instead of a minute-old copy whose picture was already gone
  (`backend/cardrecord.go`, `cardrecordbinder.go`, `release/team-badges/`).
- **A refused card upload says why, and a wrong clock no longer blocks it.**
  The Badge tab showed "card upload returned HTTP 400" and kept it after the
  next upload worked. Records are stamped after the last one published, sent
  again in the gate's time when this computer's clock is off, retried once
  when a just-published badge hasn't reached every gate replica, and any other
  refusal names the gate's reason; the message clears once an upload works
  (`backend/cardrecord.go`, `teamhttp.go`, `quickshell/Singletons/Badge.qml`).
- **Cards shared from a 133% display open in every binder.** The share still is
  drawn at twice the display scale, and at 133% the renderer snapped the code's
  2-unit ticks to 5 or 6 pixels, so a wide tick read as the level above and the
  card was refused everywhere. Ticks are now drawn with antialiased edges, and
  the binder also reads each tick against its own width, so cards already
  shared that way open too. A card made by an older or newer Ryoku now says
  which side has to update instead of blaming the picture
  (`backend/cardcode.go`, `quickshell/components/about/TradingCard.qml`,
  `Binder.qml`).
- **Shared cards and profiles cannot load outside pictures or hidden markup.**
  Names stay plain text, picture sizes are bounded, and imported designs cannot
  point outside their store or carry hidden PNG metadata.
- **A card shared through a chat app opens as a card.** Chat apps re-encode
  pictures and drop their hidden data, so the card now carries its design in its
  pixels: the three tick rulers between its parts encode the name, words, figure
  and layout, with error correction, and survive resizing and JPEG or WebP. Your
  own picture comes back from the card's window (`backend/cardcode.go`,
  `backend/reedsolomon.go`, `quickshell/Singletons/CardCode.qml`,
  `quickshell/components/about/TradingCard.qml`, `CardShare.qml`).
- **The system card's text is sharp.** It was drawn for its full size and
  blurred when the card was shown smaller or saved; it now scales cleanly, and
  an expand button on Home shows the card large to read it whole
  (`quickshell/components/about/TradingCard.qml`, `CardViewer.qml`).
- **Home and About no longer fly apart under the pointer.** The spring the
  statue, light and card followed the pointer on diverged and threw them off
  the page; they follow it through a steady chase now
  (`quickshell/components/Chase.qml`).
- **The card's shine is smooth.** The holo foil is a soft colour wash and one
  sheen of light instead of coarse dots (`quickshell/shaders/foil.frag`).
- **Your own card picture is chosen by looking at it.** A picture chooser
  shows thumbnails and a large preview instead of a file list
  (`quickshell/components/ImageChooser.qml`).
- **The system card on About shows again.** It was drawn at no size because it
  was scaled before its plate had a width, and a saved picture of it had no
  paper, so its words vanished on a light viewer (`quickshell/pages/About.qml`,
  `components/Home.qml`).

### Changed
- **The page foot keeps only the motto and the page's code.** The "Saved, live
  on your desktop" line, its state square and the pointer's X/Y readout are
  gone from the colophon; the shared action bar drops the same line, its `///`
  mark and pulsing dot (`quickshell/components/sheet/Colophon.qml`,
  `quickshell/Hub.qml`, `../ui/ActionBar.qml`).
- **Anyone can keep their card up to date for friends.** A switch on the card
  studio's Share and Badge tabs, off until you turn it on (badge holders too),
  with a plain explanation behind its info button, puts your card online
  without a badge: friends who added it see your changes without a new
  picture. Only your computer can change it, a card left
  unchanged for 3 months goes offline, and turning the switch off takes it
  offline; friends keep the copy they have. The binder checks all its cards in
  one request at times the server sets, says when it last checked and when the
  next check is, and says when updates are paused for the day. Badge holders
  check without waiting (`quickshell/components/about/CardOnlineSwitch.qml`,
  `Binder.qml`, `Singletons/Badge.qml`, `backend/cardpull.go`,
  `cardonline.go`, `cardrecord.go`, `release/team-badges/`).
- **Built-in graphics count toward a card's rarity.** Intel and AMD graphics
  in the processor earn 1 point, the strong ones (Radeon 680M to 890M, Arc 130V
  and 140V) 2 and Strix Halo 3, and built-in graphics beside a graphics card
  add 1 point on top of it. They earn no power, which stays for discrete
  cards, and a discrete card wins a tie. Cards now use card code version 4,
  which carries that; an older Ryoku says to update before it can read them
  (`quickshell/registry/rarity.js`, `backend/cardcode.go`,
  `Singletons/CardCode.qml`, `components/about/TradingCard.qml`,
  `BinderCompare.qml`).
- **Every badge reads as issued by neur0map.** The certificate's fine print
  still names the key that signed it, so Mika keeps revoking the tester badges
  it signed (`quickshell/components/badge/Certificate.qml`,
  `components/about/BadgeTab.qml`, `Binder.qml`).
- **The binder shows the rarest cards first.** Cards as rare as each other are
  newest first (`quickshell/components/about/Binder.qml`, `registry/rarity.js`).
- **Removing a card from the binder asks first**
  (`quickshell/components/about/Binder.qml`, `components/Home.qml`).
- **Friends' cards belong in a binder.** Paste or open a shared card picture
  from Home's Binder to collect its live foil card and compare machines. A
  traded card keeps its owner's facts, is stamped TRADED and cannot be shared
  again. Use their picture changes only your figure; your words and machine
  stay yours. The Share tab now opens the binder instead of replacing your
  design with a friend's (`quickshell/components/about/Binder.qml`,
  `BinderCard.qml`, `BinderCompare.qml`, `TradingCard.qml`, `CardFigure.qml`,
  `CardEditor.qml`, `CardShare.qml`, `components/Home.qml`, `Hub.qml`,
  `Singletons/CardCode.qml`, `registry/rarity.js`).
- **Share your card from Home.** A Share button beside Customise copies your
  system card to the clipboard, ready to paste in a chat; anyone with Ryoku
  can open it as a card (`quickshell/components/Home.qml`).
- **The system card has its own studio, and lives on Home.** Customise opens
  the card studio beside a live preview of the card or of Home: choose the
  figure; frame your own picture by dragging and scrolling, with zoom,
  position, fill or whole picture, brightness, contrast and colour, shown as a
  photo, in black and white or in dots; set the words and the layout; and see
  the card's rarity and copy, save, open or paste cards. Home can open on the
  card instead of the plate, and About no longer carries the card
  (`quickshell/components/about/CardEditor.qml`, `CardShare.qml`,
  `CardFigure.qml`, `components/Home.qml`, `pages/About.qml`).
- **The system card is a trading card you can flex.** About shows your
  computer as a collectible card: its power, the figure in a holo window, the
  processor, display and memory as moves, and a rarity your hardware earns,
  from a plain Common to a gold-bordered, sparkling Secret rare. The card
  tilts toward the pointer and its foil slides; a ladder beside it shows the
  points and what the next tier takes, and previews each tier. Copy puts the
  card on the clipboard and Save writes it to Pictures; either picture
  carries the card's design, so Open or Paste turns someone's card into
  yours. Share's .ryoprofile row is gone (`quickshell/components/about/TradingCard.qml`,
  `registry/rarity.js`, `shaders/foil.frag`, `pages/About.qml`,
  `backend/profilecard.go`).
- **Home's card has depth.** The figure turns toward the pointer in
  perspective and catches its light on the edges facing it, the carved word
  drifts behind and the column in front, and a dotted light with drifting
  dust follows the pointer and rests behind the figure's head
  (`quickshell/components/Home.qml`, `shaders/light.frag`, `shaders/rim.frag`).
- **Settings reads as an instrument sheet.** The structure stays; the look
  takes back what people missed from the stable Hub. The sidebar is a
  numbered index (00 Home, 01 Appearance to 09 Updates) in spaced capitals
  with leader lines, and pages lose their icons. Each page is printed on a
  faint registration grid under a masthead with its number, place, the
  window manager, the bar and a ticking clock over a ruler that follows the
  scroll, and a colophon with the save state, the pointer's position and
  the page as a barcode. Pages without a preview carry a dithered classical
  sculpture with its credit, a short page fills its foot with its number,
  sections are numbered, and the room under the tree holds the live figures
  and an activity map of how long the machine was on each day, as a
  contribution graph (`ryoku-hub activity`). The clock, the figures and a slow scan over the plates run only while
  Settings is focused, and never with reduced motion. Japanese runs through
  it all: each line's kanji in the index, the masthead, a vertical gloss by
  each plate, the folio and the motto, under Show Japanese glosses
  (`quickshell/components/sheet/`, `Singletons/Ambient.qml`,
  `components/nav/`, `components/PageHeader.qml`, `shaders/plate.frag`,
  `art/plates/`, `../../NOTICE`).
- **Style holds the colours, and its previews are real.** Under the design
  tiles, a piece of Settings made of real controls shows the design you rest
  on, at its real size, and can be used before you choose it. The Colours
  section sets Ryoku's colours or the wallpaper's, light or dark for the
  whole desktop, contrast and tint, which stay the same whatever the design.
  Each design now lays out its planes its own way. The colour choice under
  Customise on Home is gone (`quickshell/pages/Style.qml`,
  `components/style/`, `Singletons/Tone.qml`).
- **A Style page chooses the desktop's design.** Appearance opens on Style: a
  gallery of Lithic, Material, Adwaita and Fluent, each drawn as a small
  Settings window in that design and in the colours it would wear, and the
  desktop's colour scheme with a hand-off to change it. Settings itself
  switches the moment you choose (`quickshell/pages/Style.qml`,
  `components/style/`, `schema/style.js`).
- **Settings fits its design and loses the grey.** In Lithic the page and its
  groups of rows lie on the paper as cut hairline boxes instead of grey
  fills; the round designs lift them in their palette's surfaces. The sidebar
  opens on a quiet title line with a close-every-folder action, Home is the
  tree's first line, and every row, wash, button and card takes its corners
  from the design (`quickshell/Singletons/Tone.qml`, `components/nav/`).
- **Pages show what their settings do.** Window style draws a window in
  front of another in your corners, frame, see-through, dimming and shadow;
  Window behaviour draws three tiled windows in your gaps; Animations opens
  and closes a window over and over in your effect and speed; Fonts & icons
  shows your faces and size. Each preview stands at the page's head, where the pane
  was empty, and follows a change as you make it
  (`quickshell/components/previews/`, `components/PageHeader.qml`).
- **Settings is browsed as a folder tree.** The rail, the hidden page list
  and the tabs above each page are gone; the sidebar now holds the search and
  every category as a folder with its pages hung on a guide line, like a
  project tree. Folders open with their pages sliding in one by one, one wash
  travels to the open page, the open page's sections hang under it and follow
  the reading, and resting the pointer on a page peeks at what it holds now.
  A page opens straight on its name, with Reset page on the same line; the
  section dropdown, the running head and the ruler are gone, so the first
  setting sits near the top. The page lies on a pane lifted off the sidebar
  and each section's settings stand on a filled card instead of a hairline
  box (`quickshell/Hub.qml`, `components/nav/`, `components/PageHeader.qml`,
  `Singletons/Tone.qml`).
- **Voice typing is one store over the new engine.** `ryoku-hub dictation` owns
  the settings file, the pinned model catalogue with SHA-256 checks and the
  downloads, and the page now offers the model, the computer that runs it
  (Automatic, CPU or GPU), the microphone and how the words arrive. The Voxtype
  store, the Redux build steps and the cloud-key section are gone, and the
  credits name transcribe.cpp and NVIDIA Parakeet.
- **The interface font defaults to Geologica.** The brand UI face the site and
  the shell use, so the Settings default, the bind fallback and the theme token
  all resolve to Geologica; the monospace default is unchanged
  (`quickshell/schema/fonts-icons.js`, `quickshell/Singletons/Theme.qml`).
- **Settings opens on a cover, like ryoku.dev.** Home is the old Hub's
  Profile plate rebuilt in Lithic and composed like the site's cover: the
  Caracalla Farnese marble (a real photograph, credited beside it and in
  About) with RYOKU carved behind it, your name, the motto with its tick
  ruler, one line that says Ryoku is up to date (or the one Needs you slab
  when something waits), and this computer as a datasheet over four live line
  charts. Its parts rise in as it opens, the carved word stamps in and the
  readings count up, once; reduced motion plays none of it. Customise changes
  the figure, the words (the card editor gains a Big words field: the first
  is the word carved on Home) and Settings' own colours: Dark, Light or the
  colours of your wallpaper, with contrast and tint; following the wallpaper
  is your choice. About's system card wears the same statue and motto, and
  the old dithered bust is gone as a stock figure
  (`ryoku/hub/quickshell/components/Home.qml`,
  `components/Reveal.qml`, `components/TickRuler.qml`, `Singletons/Look.qml`,
  `components/about/CardFigure.qml`, `art/caracalla.png`).
- **One sidebar, no repeated list.** The rail holds the nine categories once.
  The pane beside it shows only an open category's pages and the search, is
  narrower, and is gone on Home; a category's tile opens its page at once.
  `/`, Ctrl+K or the search on Home open the search from anywhere, and
  Escape steps back to Home. Narrow windows show the pane or the page, and a
  window without the rail lists the categories on Home
  (`ryoku/hub/quickshell/Hub.qml`).
- **Pages lie on one paper.** Panes and setting groups are drawn by a
  hairline on the black (or warm grey) paper in place of a grey pane with
  lighter grey slabs; fields, hover and menus are the only tones above it,
  and on the black paper each of them is the bone ink mixed into the paper,
  as the site mixes its rules (`docs/lithic/tokens.json`, the Lithic
  libraries).
- **Pages are sheets.** Every settings page has the site's sheet structure: a
  running head (a hairline across the top that ends in the page's place in
  its category, and names the category in a narrow window), the title and its
  lead closed by a tick ruler, and section heads ruled out to the section's
  number. The first sections rise in turn as a page opens. Rows, controls,
  deep links and the keys are as they were
  (`ryoku/hub/quickshell/components/SettingsPage.qml`,
  `components/SheetHead.qml`, `docs/lithic/library/qml/Lithic/Section.qml`).

### Fixed
- **The card editor's switches follow Undo.** After Ctrl+Z, or Undo on the
  notice, "Show" and "Figure on the" kept showing the choice that had just
  been taken back, so the next arrow key started from the wrong place. They,
  and the new colour choices, now move back with the setting
  (`ryoku/hub/quickshell/components/about/CardEditor.qml`).
- **Folder choosers save the folder you are in.** Qt's own folder dialog
  took the first subfolder it listed as soon as the folder loaded, so Open
  saved a subfolder, and in a folder with no subfolders Open was greyed out.
  Phone recordings, Screen capture's recording and screenshot folders, the
  card design share in About and the setup folders in Backup & import now
  use a Lithic chooser: it shows where you are (the folder's name, its path
  with your home as ~), Up, and the subfolders as a list you move through
  with the arrow keys, Home and End and open with Return, Space or a click;
  "Use this folder" takes the folder shown, an empty one too. A folder that
  no longer exists opens at the nearest one above it
  (`ryoku/hub/quickshell/components/FolderChooser.qml`,
  `tests/qml/tst_folderchooser.qml`).
- **Settings search finds words in every language.** Search split text on
  anything outside a to z, so German "Unschärfe" became "unsch" and "rfe"
  and found nothing, and Japanese text made no words at all (16 of 38 page
  titles and 52 of 165 section titles could not be found in Japanese). Words
  are now letters and digits in any script with full case folding; a match
  without accents ("unscharfe", "tastaturkurzel") counts just below the exact
  spelling; and in Japanese, Chinese and Thai a word is found inside a longer
  run ("ショートカット" in "キーボードショートカット"). English results and their
  order are unchanged, held by a test over the real English entries
  (`ryoku/shell/plugin/hubsearch.cpp`,
  `ryoku/shell/plugin/tests/tst_hubsearch.cpp`).
- **Settings titles read as nouns in every language.** Short titles had
  taken the wrong sense: "Displays" was a verb in German, Polish, Arabic and
  Bengali ("Zeigt an", "Wyświetla"), Dutch "Updates" meant medical side
  effects, headings such as Look, Focus and Recording became imperatives or
  "now recording", and Credits, Keyring, Accent, Media, Theme and Terminal
  had picked up money, key fobs, speech, the press, topics and bus stations.
  The human fixes for 33 languages are in `ryoku/i18n/catalog/overrides/`
  and written into the shipped catalogs by the new offline
  `sync.py overrides`; the translation glossary now explains those words and
  tells the engine a heading is a noun, so the next pass keeps them right
  (`ryoku/i18n/tools/sync.py`).
- **Window style switches the panels' glass and shadows on their own.** Its
  Blur section has "Blur behind windows", shown only where the window manager
  blurs, and "Glass on panels and the dock", always shown; Shadows splits the
  same way into "Shadows under windows" and "Shadows under panels and the
  dock". The panel rows set `shell.json` `theme.effects`, so a setup with
  window blur off and glass on the panels can be kept. The Window style and
  Appearance summaries name window blur only where it exists and always say
  whether the panels are frosted (`schema/window-style.js`,
  `registry/summaries.js`).
- **Sound packs you add show up on Hyprland too.** The Sounds page's key
  sound profile listed packs added to your sounds folder only on niri;
  Hyprland showed the eleven shipped profiles alone while promising more.
  Both now list every installed pack through one shared helper
  (`ryoku/wm/keysounds.go`), and the row says the same thing on both.
- **Window manager settings read in plain words.** The rows a window manager
  adds to Settings were checked and reworded for people who never read a
  config file: no raw commands, file paths or config names ("Skip hotkey overlay"
  is now "Skip the shortcut list at sign-in", "Decoration owner" is "Who
  draws title bars"), option names like "slave" or "Nearest" read as "Side
  window" and "Sharp", and plugin descriptions follow suit. Every animation
  Hyprland's config sets has a proper name on the Animations page ("Border
  colour", "Panels and menus open" instead of "layersIn"). The reasons a
  window manager gives for what it cannot do (on Window manager, Keyboard
  shortcuts, App rules and Displays) are full sentences in plain words too
  ("Niri can't dim windows.", not "niri has no window dimming"). Keyboard
  shortcuts names binds the same way: "Full screen" in place of
  "Fullscreen", "Stack windows as tabs" in place of "Group windows
  (tabbed)", and your own shortcuts read alike under every window manager.
  Tests keep dashes, commands, paths, key chords, US spellings, lowercase
  starts and bracketed asides out of that copy and every shipped animation
  named, and the plugin descriptions, animation names and the install
  button now reach translation (`ryoku/wm/*/schema*.json`, `ryoku/wm/binds.go`,
  `ryoku/wm/*_copy_test.go`, `ryoku/i18n/tools/sync.py`).
- **A refused change leaves nothing behind.** When the compositor, the
  wallpaper daemon, a service or a sign-in prompt refuses a save, every file
  the save touched is put back byte for byte, and the apply runs again on what
  was restored. Saving the window manager, rebinding a key, the animation
  preset, icon theme, display profile, Fastfetch, Starship, profile import,
  voice typing, login shell, theme and config import and undo all work this
  way, so a refused value never loads at the next sign-in. A saved setup that
  fails part way (for example with the wallpaper daemon down) now rolls back,
  so Retry keeps your original as the Undo point. Before, Undo could only
  return to the half-applied state (`backend/filetx.go`, `backend/rice.go`,
  `backend/desktop.go`).
- **Rashin, Export your setup, clipboard clearing and Graphics fail cleanly.**
  - Turning Rashin on undoes what it did when a later step fails: it turns
    Rashin off again, removes the package it just installed and its ledger
    line, and redraws the desktop. A refused removal when turning it off turns
    Rashin back on if it was on. Every error says what is left
    (`backend/rashin.go`).
  - Export your setup builds its saved setup in a hidden folder and moves it
    into place only when it is complete, so a failed export lists no half-made
    setup and does not overwrite an earlier one (`backend/rice.go`).
  - Clearing the clipboard history counts as done when only the size report
    after it fails, so the page does not offer to clear it again
    (`backend/clipboard.go`).
  - GPU tuning reset and passthrough removal report each step that failed
    instead of claiming success. The clock-lock record is saved before the
    lock reaches the card and put back if the card refuses it. A failed
    passthrough setup puts back every file and folder it wrote under /etc, and
    a step that fails after the files are written is named
    (`backend/gputune.go`, `backend/gpulock.go`, `backend/gpuapply.go`,
    `backend/gpupreset.go`).
  - Switching the display wiring back to the mode the computer started in no
    longer asks for a restart. Cancel during the switch now closes the
    password prompt too, instead of leaving it open to make the change
    anyway. The same applies to the Looking Glass install. A setting the
    driver stopped offering is named in the page's words, not by its id and
    PCI address (`backend/gpumux.go`, `backend/gputune.go`).
  - Keep the driver loaded can be switched. The backend read the toggle's on
    or off as a number and refused it, and a 1 was clamped to 0, which switched
    it off (`backend/gputune.go`).
- **Backend tests stay off the machine they run on.** The test suite now runs
  with a PATH holding only basic shell utilities, and with a private HOME, XDG
  directories and session bus. A plain `go test` can no longer run the real
  `ryoku-host` (whose snapshot command created real snapper snapshots),
  `pkexec`, `ryogami` or a compositor provider. The login-shell page now finds
  your home from `$HOME` instead of passwd (`backend/main_test.go`,
  `backend/shellpref.go`).
- **The Super+K cheatsheet shows your shortcuts on niri and wayfire.** Their
  providers answered the legend from defaults when asked without a store path,
  which is how the cheatsheet and Keyboard shortcuts ask, so rebinds and
  custom shortcuts made in Settings never appeared; they now read the saved
  store (`ryoku/wm/{niri,wayfire}/config_binds.go`).
- **App rules offers only what the window manager applies.** Each provider
  now lists its window-rule actions from the same table its config writer
  renders, so Hyprland stops offering blur and layer-only actions it never
  wrote for windows and gains Never take focus, Keep focus, Keep its shape and
  its own dim, animation and opaque actions; providers also report which
  per-app look overrides they write, so niri hides Never dim, No animations
  and Always fully opaque, and wayfire keeps Opacity alone
  (`ryoku/wm/*/window_rule_actions.go`, `ryoku/wm/*/caps.go`).
- **Key sound profiles read as switch names** ("Cherry MX Brown", not
  "Cherry-mx-brown"), and niri's own screenshot folder row is titled "Save
  niri's own screenshots to" so it no longer reads as Screen capture's
  folder row (`ryoku/wm/{hyprland,niri}/schema.json`).
- **Rashin has one honest master switch.** Its Settings page reads the new
  daemon status without starting it, shows Ask, Agent and Index readiness, and
  owns package installation and removal; Updates now sends Fix with AI through
  the `rashin` command (`pages/RashinPage.qml`, `backend/rashin.go`).
- **Settings search scores natively.** The Hub's search box ranks through
  `HubSearchIndex` in `Ryoku.Text` with the same scores and the same order as
  the JavaScript it replaced (`Hub.qml`).
- **Opening a Hub page reaches a running Hub with one call.** The Hub keeps
  one bus connection to the daemon, serves its navigation over it, and a cold
  start waits for the Hub to register instead of probing it with a `qs` client
  every 250 ms.
- **Dragging a Hub slider no longer writes the settings file on every step.**
  Writes to the same setting are coalesced for 120 ms (at most 400 ms during a
  long drag), the control moves at once, and pending writes are sent before
  the page changes or the Hub closes (`Singletons/SettingsWrites.js`).
- The Hub reaches the shell through `ryoku-shell ipc call`, so Bar Studio, the
  Overlays preview and the keypress overlay work when an item runtime replaces
  the resident shell.
- **Hub-created users now receive a complete desktop.** Account creation runs
  the shared user-side provisioner, so config, session services, the selected
  rice and first-login state belong to the new user instead of root.
- **Picking a lock screen marks it Active as soon as it is switched (#777).**
  It no longer spins on Applying while the sign-in screen waits for your
  password; a note says what is still pending, and a refused prompt shows why.
- **Graphics offers Performance on laptops with a monitor port on the
  discrete GPU.** The mode row and the Performance confirmation say it applies
  only while a monitor is plugged in there at log in, and that the built-in
  screen can then stay dark after sleep (`quickshell/pages/Graphics.qml`).
- **Re-rendering app themes works when the config directory is not `~/.config`
  (#814).** The matugen templates are now rendered against the XDG directories
  instead of the home directory.
- **Switching Hub sections no longer flashes both pages and snaps.** The
  outgoing page stayed drawn under the incoming one (pages paint no
  background), took the incoming page's frame on framed and full-width
  switches, and the incoming page appeared before its cards were laid out,
  stacked over each other. The outgoing page now hides as the new one
  slides in and keeps its own frame until then, and a new page appears once
  its card grids report `settled` (capped at 250 ms), laid out while it
  waits. Graphics & Power also waits for its first backend reads
  (`Hub.qml`, `pages/GpuPage.qml`, `ryoku/ui/CardColumns.qml`).
- **Going back to a Hub section you just left is instant.** A page stays
  loaded for 20 seconds after you leave it (up to five pages), so switching
  back skips the fresh load; a page left longer reloads, so its data is
  never older than that (`Hub.qml`).
- **The Ethernet tab says when it is waiting for the shell daemon.** It was
  an empty page until the daemon answered.
- **Every Connections tab fills the page width.** Wi-Fi was a 720 px column
  in the middle of the page, Bluetooth was capped at 720 px and pinned left
  with its device list narrower still, and the Hotspot form at 600 px, while
  the other tabs span the page.
- **Saving a rice from the command line no longer silently replaces it (#867).**
  Capture refuses an existing name without `--force`, supports `--help` and `-h`,
  and rejects names beginning with a dash; the picker keeps its replacement warning.
- **Exported rices point to the Ryogami picker's Rices tab (#813).**
  The sharing instructions no longer name a missing Settings page.
- **Input offers a style for the second layout (#816).** Pick Persian (Windows)
  or any other variant for the second layout; choosing a second layout also sets
  Alt+Shift when no switch key is set, so it can be reached.
- **Connections' Bluetooth scan stops itself after 25 seconds (#869).** The
  timer was armed from the adapter state right after the write that started the
  scan, before BlueZ confirmed it, so it never ran; it now starts from the
  confirmed state.
- **Graphics & Power offers Performance on laptops with a monitor port on the
  discrete GPU.** The page says it applies only while a monitor is plugged in
  there at login, and that the built-in screen can then stay dark after sleep.
- **Resetting a password in Users no longer hangs on "Saving" (#798).** The
  password pipe stayed open, so the helper waited for more input forever and
  every later account change, removing a person included, stayed busy too.
  A dismissed authentication prompt now says nothing was changed.
- **Wi-Fi & internet sees every saved profile of a Wi-Fi network.** Saved
  networks were matched by profile name, so a second profile NetworkManager
  named `<ssid> 1`, or one imported under another name, was invisible: Forget
  left it behind and the auto-reconnect toggle missed it. Profiles are now
  matched by the SSID they join, and Forget, auto-reconnect, and a new password
  apply to all of them; a hotspot profile that shares the name is left alone
  (`quickshell/pages/Wifi.qml`, `quickshell/components/wifi/WifiStore.qml`).
- **A wrong Wi-Fi password fails in seconds in Wi-Fi & internet.** The
  password join ran `nmcli --ask`, which NetworkManager asks for a new secret
  after a rejected one, so a wrong password waited out nmcli's 90-second
  timeout. The page now joins through the shell daemon like the bar does
  (`ryoku-hub wifi connect`), so a rejected password fails as soon as
  NetworkManager drops the join; the passphrase still travels on stdin and
  never reaches argv or `~/.cache/nmcli-history`. When the daemon is not
  running or cannot run the join, it falls back to nmcli as before
  (`quickshell/pages/Wifi.qml`).
- **Shift plus a number key records in the shortcut recorder (#788).** The
  number row is read by key position, so Super+Shift+1 records as itself
  instead of being ignored, on any keyboard layout.
- **Identical RAM sticks are separate lighting devices.** SMBus devices report
  no serial, so every matching stick shared one entry and Hand back restored
  only the first. Each stick is now keyed by its adapter and address (the
  `/dev/i2c-N` number is ignored, since it moves between boots), the old shared
  entry is copied to every stick on the next scan, and identical sticks list in
  a stable order (`backend/lighting.go`).
- **A number typed into a stepper keeps the row's real range.** Values such as
  a niri strut of 200 or a workspace shadow drop of -10 were cut to 0..100;
  they now clamp to the limits the stepper buttons already use.
- **Keyboard says what Super+Space costs.** Choosing it to switch layouts now
  notes that it takes over the Space key, so Persian ZWNJ on Shift+Space and
  AltGr+Space stop working, and that Alt+Shift keeps them
  (`quickshell/pages/Keyboard.qml`, #781).
- **Shortcuts names the grow, shrink and pause keys.** Their key caps read "=",
  "-" and "Pause" rather than the raw key names (`quickshell/pages/Shortcuts.qml`).
- **Clicking a saved Wi-Fi network notices when its password is rejected.** A
  stale saved password sometimes failed with nothing shown. A saved network now
  joins like every other join, and a failure reopens the password row
  (`quickshell/pages/Wifi.qml`).
- **Wi-Fi & internet notices networks saved or forgotten elsewhere.** The saved
  list is re-read when the network list changes and after a scan, so a network
  forgotten from the bar no longer shows as saved until the page is reopened
  (`quickshell/components/wifi/WifiStore.qml`).
- **A saved Wi-Fi network asks for its password again when it stops working.**
  Clicking a saved network whose stored password was wrong (changed on the
  router, or another network with the same name) reopens the row with "Wrong
  password, or a different network with the same name?", the new password
  replaces the old profile, and the field empties after a failed attempt
  (`quickshell/pages/Wifi.qml`, #776).
- Shortcut names, hints, categories and "not on" reasons follow the interface
  language in Keybinds and in Kit. The shortcut catalogue now enters the
  translation catalog, and the Keybinds page translates what it shows
  (`pages/KeybindsPage.qml`, `ryoku/i18n/tools/sync.py`).
- Updates acknowledges Fix with AI immediately, prevents duplicate pending launches,
  and displays the terminal launch result or error.
- **Displays reads the saved adaptive-sync choice.** An idle panel no longer
  makes an enabled setting look off, and applying another display change keeps
  the choice intact.
- **Performance is unavailable until a hybrid laptop routes its panel to the
  discrete GPU.** Graphics & Power shows the MUX requirement instead of offering
  a mode that would leave the internal screen black.
- **Battery charge limits appear on every supported laptop.** The Machine page
  now receives standard and vendor battery-care capabilities through the same
  host power seam, including fixed firmware choices.
- Fastfetch renderer and recolor markers survive Settings saves. Renderer based
  styles keep their readout, and wallpaper recoloring keeps its palette roles.
  Rows are locked for styles that provide their own renderer.
- **Fix with AI no longer leaves its terminal inside the desktop service.** The
  repair session launches in its own application scope
  (`quickshell/pages/UpdatesPage.qml`).
- **Window Manager > Display can control automatic HDR.** The new switch starts
  off and saves through the active provider, so fullscreen HDR content cannot
  unexpectedly blank a panel; users whose display handles the switch can opt in
  (`../wm/hyprland/schema.json`, `../wm/hyprland/config_settings.go`).
- **Glass windows is active from login.** The saved plugin settings are
  reconciled once Hyprland finishes loading its startup plugins, so the glass
  effect no longer needs to be switched off and on after each login
  (`../wm/hyprland/config_plugins.go`).
- **Updates does not offer an empty run.** A current box labels the action
  `UP TO DATE` and disables it; selecting `INCLUDE SYSTEM` enables `UPDATE NOW`
  only when system packages are waiting (`quickshell/pages/UpdatesPage.qml`).
- **Plugin failures tell the truth.** A stopped or replaced Hyprland instance is
  shown as offline instead of making every enabled plugin look broken, stale
  session handles are rebound before commands run, and plugin setup errors are
  written to the compositor log (`quickshell/pages/PluginsPage.qml`,
  `../wm/hyprland/`).
- **Bluetooth can recover when rfkill hides the adapter.** Connections shows
  the software-blocked state and keeps its power switch available so the shared
  helper can bring the controller back (`quickshell/pages/ConnectionsPage.qml`).
- **Ryoku Settings stays loadable while an update lays its QML files.** The
  packaged window waits for the updater's clean reopen instead of watching each
  copied file; checkout runs still hot-reload (`quickshell/shell.qml`).
- **Japanese glosses can be switched off.** Global > Japanese glosses hides the
  kana beside labels, the page watermarks and the 力 mark across Settings, and
  Fastfetch drops it from its greeting without rewriting the user's config
  (`quickshell/`, `backend/fastfetch.go`). Started by Harsh Singh in #619.
- **Phone installation shows the package manager's error.** The Phone card
  displays the failure line instead of only reporting that installation failed
  (`quickshell/pages/PhoneConnectionTab.qml`).
- **Updates and Add-ons show actions that work.** Update now remains available when
  no Ryoku update is pending; Add-ons opens RyoStore, offers bundle installation,
  and separates optional parts from required ones
  (`quickshell/pages/UpdatesPage.qml`, `quickshell/pages/AddonsPage.qml`,
  `quickshell/pages/AddonBundleCard.qml`, `quickshell/pages/AddonBundleSheet.qml`).
- **Vial keyboards follow the desktop accent.** Boards identified by their Vial
  serial use the VialRGB raw HID interface, including the board's brightness
  range, instead of sending VIA lighting commands the firmware ignores
  (`backend/qmk.go`, `backend/qmk_test.go`).
- **QS Bar settings stay saved when Ryoku Settings saves another change.**
  Incoming `shell.json` values now refresh untouched drafts instead of being
  replaced by the older values held when Settings opened (`quickshell/Hub.qml`).
- **Dictation releases its local speech model while idle.** New Ryoku-managed
  Voxtype configs load models only for recordings, and existing managed configs
  gain the setting without overriding a manual choice (`backend/voxtype.go`).
- **A disabled Phone integration no longer starts KDE Connect.** Device
  discovery first asks D-Bus whether KDE Connect already owns its name, so
  checking installed phone support cannot activate `kdeconnectd` while Phone
  is off (`backend/phone.go`,
  `../shell/quickshell/shell/modules/phone/KdeConnectService.qml`).
- **The sidebar identifies a CachyOS install as RYOKU CACHYOS.** It reads the
  reported distribution before falling back to the package manager, so
  CachyOS no longer appears as RYOKU ARCH (`quickshell/Hub.qml`).
- **Fastfetch follows the current wallpaper colours.** Wallpaper mode now builds
  its accent and `ryoku:recolor` roles from the shared live palette and refreshes
  its effective config after Matugen renders, rather than keeping the older
  generated accent (`backend/fastfetch.go`, `backend/fastfetch_test.go`,
  `../shell/matugen/config.toml`).

### Changed
- **Settings opens faster and lighter.** Its own QML now loads by file URL
  (`shell.qml` keeps only the pragma and loads `ShellBody.qml`), so Qt's disk
  cache covers it from the second start on. The search index is built when
  search is first used, then rebuilt once per change instead of once for
  every value a settings frame sets. Home reads its facts from one small
  read and the daemon's power-profiles topic, so `ryoku-sysinfo`,
  `ryoku-profile-stats` and `powerprofilesctl` no longer run at every start;
  the full read-out runs when About opens. The window manager's schema loads
  when a page or search first needs it, and the confirmation dialog when
  something first asks. A cold `ryoku-shell hub open <page>` passes the page
  at launch (`RYOKU_HUB_START`), so a deep link no longer builds Home first
  (`quickshell/shell.qml`, `quickshell/ShellBody.qml`, `quickshell/Hub.qml`,
  `quickshell/components/Home.qml`, `quickshell/Singletons/SysInfo.qml`,
  `../shell/ipc/control.go`).

### Added
- **Credits name where Rashin's provider logos come from.** Ryoku Settings >
  System > About > Credits lists lobe-icons by LobeHub (MIT): the provider and
  harness marks in Rashin are its marks, drawn in Rashin's own ink; the marks
  belong to their owners and only name each provider
  (`quickshell/schema/about.js`, `../../NOTICE`).
- **Credits name the free provider lists Rashin draws on.** The base URLs,
  sign-up needs and free allowances in Rashin's provider catalogue, and the
  providers it added, come from awesome-free-llm-apis by open-free-llm-api and
  Free-LLM by nejib1 (MIT); Ryoku Settings > System > About > Credits lists
  both (`quickshell/schema/about.js`, `../rashin/NOTICE`).
- **Credits name the skill sets Rashin ships.** Superpowers by Jesse Vincent,
  OpenSpec by Fission-AI and Spec Kit by GitHub (MIT) and Google's Elephant
  and Goldfish (Apache-2.0) are built in for every Rashin model, and Ryoku
  Settings > System > About > Credits lists them
  (`quickshell/schema/about.js`, `../../NOTICE`).
- **Credits name the projects Rashin's memory and dreams adapt.** Hermes
  Agent, OpenClaw, Hindsight, nanobot, PicoClaw and Engram (MIT) and OpenAI
  Codex, mem0, Letta and Letta Code (Apache-2.0) gave its safety patterns,
  filters, ranking and prompts, and Paperclip (MIT) the brief a dream's
  manager follows; Ryoku Settings > System > About > Credits lists them
  (`quickshell/schema/about.js`, `../../NOTICE`).
- **Credits name Geologica and Martian Mono.** Rashin's app and Lithic set
  their type in Monokrom's Geologica and Evil Martians' Martian Mono, both
  OFL-1.1 (`quickshell/pages/CreditsPage.qml`, `../../NOTICE`).
- **Credits name Material Symbols.** Rashin's app and Lithic's Gio kit draw
  Google's Material Symbols (Apache-2.0) (`quickshell/pages/CreditsPage.qml`,
  `../../NOTICE`).
- **Power Saver has separate laptop dimming controls.** Performance can switch
  keyboard dimming, built-in panel 60 Hz and screen dimming independently
  (`quickshell/pages/PerformancePage.qml`).
- **Subshells and Bar Studio show every shipped, installed and Ryostore item.**
  A pick switches the desktop when you leave the page, the selected item gets its
  own settings button, and a parts card hands its docks, launchers and widget
  sets to the Stage Editor or the App Launcher page.
- **Installed Ryostore profiles appear under Add person.** Global > Users
  reviews tools and system changes, then gives the account tool editing, reset,
  checkpoints and removal while keeping its role standard.
- **Settings has a Game bar page.** Desktop > Game bar holds every setting of
  the overlay its shortcut opens over a game: the switch that turns it on or
  off, background dim, size, corner rounding and fade time, widget snapping
  (distance and fallback grid) and the guide grid (spacing and strength), the
  settle motion's stiffness, damping and weight, and the Discord voice widget
  (people shown, fading quiet people) with its pinned overlay (names, picture
  size, panel opacity, mute and deafen). Each applies at once with Undo, a row
  waits on the switch it depends on, a link opens the game bar's shortcut, and
  the old `gamebar` id still opens the page (`quickshell/pages/GameBar.qml`,
  `quickshell/schema/game-bar.js`, `quickshell/registry/registry.js`).
- **About's credits name the game bar's sources.** The ii-p3drovfx row now
  covers the Discord voice widget it is based on, and end-4's illogical-impulse
  is credited for the overlay layout (`quickshell/schema/about.js`,
  `../../NOTICE`).
- **Wi-Fi & internet can show each network's access points.** A Details switch
- **Lockscreen has a switch to retry a waiting password prompt.** It writes
  `~/.config/qylock/auth-retry` and is off by default; it applies from the next
  lock (`quickshell/pages/LockscreenPage.qml`).
- **Credits names the Game Bar's sources.** The ii-p3drovfx row now covers the
  Discord Voice widget it is based on, and end-4's illogical-impulse is credited
  for the overlay design (`quickshell/pages/CreditsPage.qml`, `../../NOTICE`).
- **Connections can show each Wi-Fi network's access points.** A Details toggle
  next to Scan adds a line under every row with each band's BSSID, marking the
  one you are connected to, so two networks sharing a name can be told apart.
  It is off by default (`quickshell/pages/Wifi.qml`, #776).
- **Wi-Fi & internet lists saved networks first and can forget them.** Saved
  networks in range, the connected one on top, sit above the others, and a
  saved network can be forgotten, which deletes its profile
  (`quickshell/pages/Wifi.qml`, #776).
- **Bar Studio opens Orpheus settings.** With Orpheus as the bar, an ORPHEUS
  card offers OPEN ORPHEUS SETTINGS, as the QS BAR card does for QS Bar
  (`quickshell/pages/BarStudioPage.qml`).
- **Lockscreen > security key gains a Lock screen switch.** It turns the key on
  for the in-session lock without a polkit prompt, says what the key will ask
  for (from the enrolled credentials as well as the PIN switch), and greys out
  with the reason in security key + password mode. The note that lock screen
  unlock was not wired yet is gone (`quickshell/pages/LockscreenPage.qml`).
- **Rashin shows the installed Hermes agent version and its update owner.**
  Existing installs stay untouched, so the page points users to their Hermes
  installer or checkout instead of offering an updater that Ryoku does not own
  (`quickshell/pages/RashinPage.qml`).
- **Choose your profile picture.** Global > Users shows each person's picture
  instead of a letter when they have one, and your own card has a PROFILE PICTURE
  row to choose, change or remove it. The image is cropped to a 512 px square,
  kept in `~/.face`, and set through AccountsService so login managers and other
  settings apps show the same one (`quickshell/pages/users/`).
- **Update now can include the system packages.** Updates has an INCLUDE SYSTEM
  switch, off by default, saved as `update_system` in the Hub config. When it is
  on, Update now runs `ryoku update --gui --system`, so the distribution
  upgrade, kernel included, rides along with the Ryoku packages
  (`backend/config.go`, `quickshell/pages/UpdatesPage.qml`,
  `quickshell/schema/UpdatesPage.js`).
- **The settings search is navigable by keyboard.** Typing in the rail search
  now keeps a cursor over its results: Up and Down walk the hits (wrapping at
  the ends), Enter opens the selected one instead of always the top hit, and
  the header shows `N / TOTAL` so a long list is legible. The cursor resets on
  every edit and on dismissal, so refining a query or reopening the field
  never leaves a stale row selected. Moving the pointer over a row also moves
  the cursor, and the keyboard and pointer highlights share one state, so a
  click after a key press looks like a continuation rather than a jump
  (`quickshell/Hub.ml`).
- **`Ctrl + F` also opens the settings search.** The rail finder answered only
  to `Ctrl + K`; it now accepts `Ctrl + F` as well, the shortcut a user
  instinctively reaches for in a settings app (`quickshell/Hub.ml`).
- **General manages people on this computer.** The Users tab lists local
  accounts, sign-in state, roles, permissions and home storage, and lets an
  administrator add or remove people, reset passwords and set storage limits
  through the host account seam (`quickshell/pages/users/`,
  `quickshell/pages/GlobalPage.qml`, `quickshell/Singletons/Host.qml`).
- **App Launcher hides apps and offers more controls for store launchers.**
  A Hidden apps card lists every installed app with a switch, so the launcher
  stops showing entries you never open without editing any `.desktop` file.
  A store launcher can also ask for an Overlay opacity slider, a Grid card
  (columns and tile width), a Sections card to order or hide its section
  chips, and a Favorites picker that pins apps first. A launcher declares what
  it honours in a `settings.json` beside its `Main.qml`
  (`quickshell/pages/LauncherPage.qml`, `quickshell/AppSetPicker.qml`,
  `quickshell/SectionsEditor.qml`, `quickshell/LauncherSettings.js`,
  `quickshell/schema/LauncherPage.js`).
- **Bar Studio marks the heavier bar styles.** QS Bar, Python, Nomarchy, Shima
  and Sumi now say they may need more CPU, GPU and memory; Orpheus and Kairos,
  the two styles kept light, carry no mark. The tier comes from the RyoStore
  catalogue, so store styles stay unmarked
  (`quickshell/pages/StoreDesignGallery.qml`).
- **Overlays chooses shell surface designs.** The new Desktop > Overlays page
  wears installed RyoStore designs for pop-ups, notification cards and the
  Super+Escape panel, previews each surface, and keeps Bar Studio's style
  gallery on the same shared catalogue component
  (`quickshell/pages/OverlaysPage.qml`,
  `quickshell/pages/StoreDesignGallery.qml`,
  `quickshell/pages/BarStudioPage.qml`, `quickshell/Hub.qml`).
- **Deck frost has an on/off switch.** Desktop > General gains a Deck frost
  switch for the blur and dim behind open windows, on Hyprland and niri alike;
  the strength slider shows only while it is on. The slider now saves too: it
  was missing from the page's defaults, so Save never wrote it
  (`quickshell/schema/DesktopPage.js`, `quickshell/Hub.qml`).
- **Add-ons reads part availability from the actuator.** The bundle card and
  sheet take each part's availability and reason from `ryostore-install
  status` instead of probing every package with `ryoku-host pkg available`,
  so the Hub and the Store agree on what an edition can install, and Bar
  studio and Launcher tag a product an edition cannot have *Not on this
  system* (`quickshell/pages/AddonsPage.qml`).
- **App Launcher shows launchers from RyoStore.** The style switch becomes a
  gallery of every launcher: the shipped six and each RyoStore launcher, tagged
  STORE (selectable once installed, with UPDATE when a newer version is out),
  plus BROWSE RYOSTORE. A store launcher previews with its own `Preview.qml`, or
  its store art when it has none, and picking and saving it works as for a
  shipped one (`quickshell/pages/LauncherPage.qml`).
- **Credits name Ron's Ryoku Discord theme.** The projects list gains
  ryoku-discord by Ron (niqqudim), the default Discord theme, and the root
  NOTICE records its MIT license and midnight lineage
  (`quickshell/pages/CreditsPage.qml`, `../../NOTICE`).
- **Dictation offers Redux Multilingual.** On systemd desktops the Dictation
  page lists Redux, a fast Parakeet model for 25 European languages that runs
  through a resident worker. Picking it builds the speech runtime from pinned
  source on the machine and downloads the checksum-pinned model; the card shows
  each step and one progress bar while the build stays at low priority, and
  every installing model can be cancelled. Switching away keeps Redux for a
  quick return and stops its worker. Contributed by Sipper1236, whose MIT
  adapter ships unmodified and is credited on Credits and in `NOTICE`
  (`backend/voxtype_install.go`, `backend/voxtype_redux.go`,
  `backend/assets/redux/`, `quickshell/pages/DictationPage.qml`,
  `../../docs/dictation.md`).
- **General can choose the icon theme.** The picker lists installed icon themes
  by their own names, leaves cursor-only and hidden themes out, and applies the
  choice together to GNOME settings, GTK 3/4, Qt 6, KDE apps and the Ryoku
  shell (`quickshell/pages/IconThemeSettings.qml`, `backend/icon_theme.go`).
- **General has a Sounds tab.** Turn the desktop's sounds on or off, set
  their volume, and for each one (notifications, charger plugged and
  unplugged, low and full battery, USB devices, screenshots, volume keys) play
  it, choose your own audio file, go back to the built-in sound or switch it
  off. The language, region, location and font rows sit under Region & fonts
  (`quickshell/pages/SoundsSettings.qml`, `quickshell/pages/SoundEventRow.qml`).
- **Window Manager can install optional package-backed features.** Its generic
  install row opens a privileged package install in a terminal, then starts the
  feature without waiting for the next login (`quickshell/SettingsSheet.qml`).
- **Desktop > Notifications can show notification images.** The new switch
  writes the shell's opt-in image setting; off keeps the shipped text-only
  notification look (`quickshell/schema/DesktopPage.js`).
- **Window Manager can size the Settings window.** Each compositor's page
  offers Full page or a centred percentage-based custom size that stays large
  enough for the Settings layout; on niri Full page preserves its existing
  normal column (`../wm/{hyprland,niri,wayfire}/schema.json`).
- **Connections > Phone.** One switch installs or removes everything the phone
  feature needs on Arch, CachyOS, Fedora and Void (KDE Connect, scrcpy, adb,
  v4l2loopback and the helpers). The card says where the phone stands
  ("Connected to Pixel 8 · 72%") and opens Kit's Phone tab, where setup and
  everyday use live; below it sit the notification, mirroring, webcam and
  microphone settings, with everything else in a collapsed Advanced drawer
  (`quickshell/pages/PhoneConnectionTab.qml`, `backend/phone.go`).
- **Credits name the Kit and Phone sources.** ii-p3drovfx now credits Kit and
  Phone as well, and Monkeytype is listed for the typing test's words and sounds
  (`quickshell/pages/CreditsPage.qml`, `../../NOTICE`).
- **The Rashin switch owns the package.** On every edition, switching Rashin
  off on its page now stops the agent and removes `ryoku-rashin` through the
  host seam (the polkit prompt, no terminal), and switching it on installs the
  package when it is absent and starts the agent with the desktop. Both
  directions re-author the compositor config, so the Ask bar and Rashin window
  shortcuts leave and return with the package, and record the choice in the
  provisioning ledger so the doctor never delivers Rashin a second time
  (`ryoku-hub rashin status|on|off`, `quickshell/pages/RashinPage.qml`).
- **Keybinds can be removed and restored.** Each shipped shortcut has a control
  that switches its action off without hiding the row, then restores it in one
  press (`quickshell/pages/KeybindsPage.qml`).
- **`ryoku-hub lighting follow <device>|--all on|off`.** One verb puts a device
  on the palette accent in a mode that can show it (its Static mode, else a
  Direct or Custom per-LED mode), names devices whose modes carry no colour
  instead of adopting them, and hands devices back. Every report marks each
  device `following` (`backend/lighting.go`).
- **The Hub speaks to every edition through `ryoku-host`.** A `Host` singleton
  reads `ryoku-host capabilities` (package manager, init, snapshots, AUR), and
  schema rows can gate on it with `hostCaps` the way they gate on compositor
  capabilities. Snapshots, keymap and initramfs rebuilds, power profiles,
  network helpers, Bluetooth, fingerprint PAM, install dates, Rashin and
  Dictation services, Add-ons repairs and config imports now go through the
  host seam on Arch, CachyOS, Fedora and Void. A control the edition cannot
  back is shown disabled with the reason instead of failing when used.
- **Credits now name QS Bar's source.** Quickshell Rise by HANCORE-linux joins
  the Hub credits and root provenance notice
  (`quickshell/pages/CreditsPage.qml`, `../../NOTICE`).
- **Credits name ii-p3drovfx as the ii dock's source too.** The row that
  already credited the shell for the Stage Editor now names the dock design
  beside it (`quickshell/pages/CreditsPage.qml`, `../../NOTICE`).
- Global > Language & Region offers a 24-hour time switch for all Ryoku clocks; off selects 12-hour time with AM/PM.
- Battery settings include low-battery alerts, independent warning and critical
  switches and percentages, and a test notification. Either reminder can run
  alone. Changes apply immediately and critical always stays
  below warning (`quickshell/pages/BatteryAlertsSettings.qml`).

### Changed
- **Compositor switching recognises complete checkout deployments.** A desktop
  with a working provider, config and greeter session remains switchable when
  its variant package is not published for the host; published targets that are
  not deployed still install through `ryoku wm use`. Session cards now grey out
  commands or environment variables with a reason instead of editing settings
  the running provider cannot apply (`backend/wm.go`,
  `quickshell/Compositor*.qml`, `quickshell/pages/SessionPage.qml`).
- **Fedora settings use the host's real capabilities.** Updates run through
  DNF, package-backed controls use the host seam, AUR actions stay unavailable,
  and the Updates page hides snapshot rollback with the Fedora GRUB reason
  instead of offering a dead action. Power profile controls go through the shell
  daemon, so they work with tuned-ppd or power-profiles-daemon.
- **Updates stays clear when snapshots are unavailable.** The page shows the
  host's short snapshot note near its header and hides snapshot ids, rollback
  copy and the rollback action. GPU changes and config imports keep their file
  backups but skip their best-effort snapper calls on those hosts
  (`quickshell/Singletons/Updates.qml`, `quickshell/pages/UpdatesPage.qml`,
  `quickshell/pages/UpdateRun.qml`, `backend/gpuapply.go`,
  `backend/import_apply.go`).
- **The fastfetch readout's palette is owned by the Hub backend.** `ryoku-hub
  fastfetch effective` copies the user's config verbatim in fixed mode and
  rebuilds it tinted with the live Material palette in wallpaper mode, so the
  terminal readout follows the wallpaper like the other themed surfaces and a
  retint never rewrites the user's layout. A sidecar records which mode produced
  the effective config, so returning to the default rebuilds it (`backend/fastfetch.go`).
- **Add-ons is a library of what you installed, not a wall of toggles.**
  Desktop widgets no longer appear there; they are managed in Desktop. Shell
  add-ons (bar glyphs, popouts, panels) and bundles are cards in a grid with
  their kind, version or component count, state, settings and remove or
  repair, under a header that counts what is installed. Clicking a bundle
  opens a sheet listing every component, installed and missing, with Repair
  and Remove. With Nomarchy as the bar style an Omarchy section lists the
  installed Omarchy plugins with enable, remove and a link to the market
  (`quickshell/pages/AddonsPage.qml`, `quickshell/pages/Addon*.qml`).
- **Rices can ship with Ryoku.** The picker merges packaged looks from
  `/usr/share/ryoku/rices` with the user's library, prefers a user rice when
  slugs match, and copies a packaged rice into the user library before applying
  it. A rice can also carry provider-specific window sections while its shared
  look continues to apply everywhere (`backend/rice.go`).
- **The Rashin page shows Prowl.** Beside the master switch the page reports
  Prowl's gateway (running and its address, or why it is not) instead of
  Hermes's model, and connecting an agent now says it routes that agent's models
  through Prowl (`quickshell/pages/RashinPage.qml`).
### Fixed
- **Profile export, decor guidance and image pickers follow the localized
  Pictures folder.** Exporting the profile card and browsing launcher art used
  a hardcoded `~/Pictures`, while the Fastfetch emblem picker and decor guidance
  still pointed there. A localized desktop could therefore grow a second
  Pictures folder or miss Store-installed art. They now resolve it through
  `Paths.picturesDir` (`XDG_PICTURES_DIR`), as does the shared `Ryodecors`
  singleton that Decor and Placard render from
  (`quickshell/pages/{ProfilePage,FastfetchPage,LauncherPage,HeroEditor}.qml`,
  `ui/Singletons/Paths.qml`, `ui/Singletons/Ryodecors.qml`).
- **Palette Bridge controls only enable for a complete installation.** Status
  now follows the supplemental Matugen template locations and requires both the
  packaged daemon and recipes, instead of showing setup actions that could only
  fail (`backend/palettebridge.go`).
- **Bluetooth stays off after reboot.** Connections now sends adapter power
  changes through `ryoku-bluetooth-power`, so the Hub records the user's choice
  instead of changing only BlueZ's temporary `Powered` property
  (`quickshell/pages/ConnectionsPage.qml`).
- **The blur and dim behind open windows switches off from General.** Its
  switch sat on the Desktop page as *Deck frost*, where nobody looking for it
  would find it. It now lives on General > Appearance as *Blur and dim behind
  windows*, with its strength beside it, and the Hub search reaches it and
  every other General setting (`quickshell/schema/GlobalPage.js`,
  `quickshell/schema/DesktopPage.js`, `quickshell/pages/GlobalPage.qml`,
  `quickshell/Hub.qml`).
- **A rice is an exact copy of the desktop it was saved from.** Saving one
  records the desktop widgets that desktop shows and where, including a
  desktop edited on its own output, so the rice looks the same on a machine
  whose screens have other names. Applying a rice leaves exactly its widgets:
  any desktop or plugin widget it does not have switches off, and a rice with
  none clears the desktop instead of keeping the old ones. Applying a shipped
  rice also brings an untouched earlier copy of it up to the version the
  package ships, so fixes to Default and NOC reach boxes that applied them
  before; a rice you saved over stays yours (`backend/rice.go`).
- **Saving a rice keeps its wallpaper after Ryogami optimises the image.**
  Capture follows Ryogami's current wallpaper when the recorded file was
  replaced by its WebP copy, and says so when it finds none. Applying a rice
  whose wallpaper already sits in the wallpaper folder no longer copies it
  again (`backend/rice.go`).
- **Animation controls keep their names and copy inside each card.** Motion feel
  chips wrap before the starting-point hint, curve notes use the room beside the
  editor, and Advanced rows move their controls below the animation name when a
  narrow column cannot hold both (`quickshell/pages/AnimationsPage.qml`).
- **Global resets stay on the Global page, and Save says when it applies.**
  Reset restores only language, region, location and font choices instead of
  also changing the bar style or other pages. The window settings page now says
  that Save applies its changes immediately.
- **System and terminal fonts are separate choices.** Global keeps the
  proportional UI face independent from a terminal monospace face, defaulting
  the latter to JetBrainsMono Nerd Font.
- **Battery alert controls stay off battery-less machines.** The Machine page
  hides the Battery card on desktops and virtual machines unless the hardware
  exposes a battery or battery tuning controls.
- **Desktop has a Deck frost slider.** Its full 0 to 100 percent range writes
  the validated shell setting, and zero turns the effect off.
- **Lighting writes land on the intended device with OpenRGB 1.0.** The SDK
  client spoke protocol 5 and addressed devices by list position. OpenRGB 1.0
  (Arch, CachyOS, Void) routes protocol-5 writes through controller IDs, so
  after a hotplug or a detection pass the accent painted another device or
  nothing. The client now speaks protocol 6 with controller IDs and write
  acknowledgements, and keeps protocol 5 for Fedora's OpenRGB 1.0~rc2
  (`backend/openrgb.go`).
- **Interface scale is editable in Global.** The whole shell reads the one
  `fontScale` value that scales every surface and popout, but no Hub control
  reached it: a hand-set value silently reverted to the factory 1.3 on a stale
  save, and a 1440p desktop popped its surfaces to 1.73x with nothing to fix it
  from (#333). Global > Font now carries an Interface scale slider, stored
  through the same shell preference the launcher and sidebar read, so a Save
  keeps the user's value and nothing resurrects the factory default.
- **Unavailable desktops no longer start a switch.** The Hub keeps them visible
  and says why they cannot be installed on this system.
- On Void, Dictation and GPU passthrough say why they are unavailable instead of failing when you try them.
- **Hub settings that touch services and packages work on Void.** The
  keyboard layout, GPU mode, lighting, the palette bridge, the shell
  preference and the Window Manager page go through `ryoku-host` instead of
  `systemctl` and `pacman`. Voxtype, which only exists in the AUR, shows as
  unavailable on Void instead of failing (`backend/`). The sidebar header
  reads RYOKU VOID there instead of RYOKU ARCH (`quickshell/Hub.qml`).
- **Mouse macros take a lone Shift, Ctrl, Alt or Super, and the side grid
  stops double-acting.** Holding just a modifier while recording a macro showed
  it but never added the step; it now commits when you let go. The MACRO and
  CLEAR buttons on a side-grid key no longer also open the key-chord prompt,
  clicking outside the prompt to cancel no longer starts a bind on the key
  underneath, and the macro editor names the mouse (Razer · Naga V2 / Pro)
  instead of its device id (`quickshell/pages/InputPage.qml`).
- **The Add-ons page tells the truth.** Removing a bundle or one of its parts
  now refreshes the card from the installer's own status once the terminal
  closes, instead of showing stale counts and dead Remove buttons until you
  pressed refresh. A failed install, removal, placement or settings write, or a
  catalogue that cannot be read, shows a small error with Retry and keeps the
  last good list rather than claiming nothing is installed. The sidebar card
  placement no longer offers a Right side that never applied: Controls has one
  host (`quickshell/pages/AddonsPage.qml`,
  `../shell/quickshell/plugins/ryoku-plugins-place`).
- **The Updates and Session pages open again.** The Updates page named its
  own parts (the run timeline, the log, the password prompt), but Quickshell
  only writes a type list for directories something imports, and nothing
  imported the pages, so the page failed to load and the Hub stayed on the
  previous one. The Hub now imports its pages directory. The Session page had
  dropped out of the page map when Desktop Scene was retired, so its rail
  entry did nothing. `tests/ui/hub-pages-probe.sh` loads every section's page
  (`quickshell/Hub.qml`).

- **Vesktop colours follow the Ryoku theme, not Midnight.** The palette
  bridge's Vesktop integration wrote a competing Midnight theme file and could
  clobber the user's QuickCSS; it now ships a managed palette template beside
  the user's other matugen templates, toggles the bridge through Vesktop's own
  QuickCSS marker, preserves any existing QuickCSS on setup and removal, and
  the Settings integration card reports the template it actually manages
  (`../palette-bridge/`, `backend/palettebridge.go`).

- **The Profile dossier keeps its composure on short windows.** The live
  telemetry column sat on hard-coded pixels while the dossier foot climbed from
  the bottom, so under ~880px the callouts ran through the small print and the
  sub-lines touched the label below. The pins now distribute over the real
  space between the head and the foot, dropping sub-lines and shrinking the
  figures as the page tightens, and the compositor row no longer prints two v's
  before a version that already carries one. (`quickshell/pages/ProfilePage.qml`)
- **The Updates page can always get out of a stuck run.** It believed any
  "running" run-state, so one left with no live update behind it pinned the
  page on "Applying updates" for good. The page now checks the pid the run
  names: a document with no owner is cleared on sight, a run whose process is
  gone is recorded as stopped, a live run that stops reporting or makes no
  progress for three minutes gets a notice naming what it waits on with Keep
  waiting and Stop update, and STOP is always in the action bar
  (`quickshell/pages/UpdatesPage.qml`).
- **App title bars can be turned off on niri from the Look tab.** The niri
  switch that asks apps to drop their own title bars sat under Layout as
  "Server-side window frames", where nobody looked for it. It is now "Hide app
  title bars" on Window Manager > Look, says which apps may keep theirs, and a
  Hub search for "titlebar" lands on it. (`../wm/niri/schema.json`,
  `quickshell/Hub.qml`)
- **General and Desktop settings no longer open blank.** The app picker now
  resolves to Hub's own component and imports its scrolling controls.
  (`quickshell/SchemaPage.qml`, `quickshell/AppPicker.qml`)

### Removed
- **The Settings window size rows and the Advanced switch.** The Window
  Manager page's Full page/Custom size rows and the rail's global Advanced
  switch have no place in the rebuilt Settings; `ryoku-hub config` no longer
  knows the `advanced` key, and `ryoku doctor` drops it from `hub.toml`
  (`backend/config.go`, `../wm/{hyprland,niri,wayfire}/schema.json`).
- **The orphaned Lighting page.** Nothing loaded `pages/LightingTab.qml` since
  the Appearance page left the Hub; its controls now live in the wallpaper
  picker's Settings > Lighting.
- **The Desktop page drops Brand and Pickers.** Renaming the desktop and
  swapping its mark are gone, and the picker style moved to QS Bar Settings,
  the bar it belongs to. General keeps the reload cover
  (`quickshell/pages/DesktopPage.qml`, `quickshell/schema/DesktopPage.js`).
- **Desktop Scene is no longer a Hub page.** Wallpaper depth, visualizers, and
  desktop widgets now open directly in the shell's Stage Editor. Retired links
  skip Hub and open the matching catalogue, while direct navigation to an
  already-open Hub hands off without replacing its current page
  (`quickshell/Hub.qml`, `../shell/ipc/control.go`).
- **Sidebar styles and layout customization.** Controls and Today now have one
  compact layout shared by every bar style. The Sidebars page, Classic/Modern
  selector, geometry, pinning, and content-order controls are gone. Sidebar
  plugins remain available through Add-ons; old sidebar links open Desktop.
  (`quickshell/Hub.qml`)

### Added
- **Dictation has more Whisper models.** The page now lists English Tiny,
  Base and Small, multilingual Base, Medium and Large Turbo, and the OpenAI
  API, each with its language, speed and download size; models over 1 GB ask
  before downloading. The Voxtype setup now runs from the shell service, so it
  happens on niri as well as Hyprland, and it leaves boxes without Voxtype
  untouched (`backend/voxtype.go`, `quickshell/pages/DictationPage.qml`,
  `../shell/systemd/user/ryoku-shell.service`).
- **Import config reads niri.** Point the Import page at a niri config folder
  or a dotfiles checkout and it follows the `include` tree, maps input, layout,
  animations, environment, startup apps, cursor, binds and window rules onto
  Ryoku's settings, lists conflicts with Ryoku's shortcuts, and keeps anything
  it cannot map in a marked `niri/user.kdl` block instead of dropping it. A niri
  config imported while another desktop runs is saved for the switch and
  nothing changes live; Undo restores every touched file
  (`backend/import_provider.go`, `quickshell/pages/ImportPage.qml`).
- **Credits name ii-p3drovfx.** The Stage Editor is ported from the Edit Mode
  of P3DROVFX's ii-p3drovfx shell; the Credits page now lists it beside the
  other shells Ryoku grows from, and NOTICE records where the ported code comes
  from (`quickshell/pages/CreditsPage.qml`, `../../NOTICE`).
- **UPDATE NOW runs the update right in Ryoku Settings.** No terminal window:
  the page asks for your password itself, answers the run's questions, and
  draws the run as a timeline of its steps with how long each took, the line
  the running step last printed, and the run's own read of whether it is
  progressing. DETAILS opens the full raw log beneath it, and the settled run
  stays up until you dismiss it (`quickshell/pages/UpdatesPage.qml`,
  `quickshell/pages/UpdateRun.qml`, `quickshell/pages/UpdateAuth.qml`,
  `quickshell/pages/UpdateLog.qml`).
- **Bar Studio knows Python.** The style shelf lists the ported serpantinum
  style, and while it is active the page carries a Python card that opens the
  style's own settings guide through the shell IPC, like the Shima and QS Bar
  cards route to their surfaces. (`pages/BarStudioPage.qml`)

### Added
- **A rice now saves everything visual.** The capture grew the stores the
  desktop gained since rices were written: the plugin roster (every plugin
  widget's placement and per-widget settings), the widget stage (depth,
  shadow, motion), the matugen palette engine, the Profile plate's decor (a
  custom hero travels as a bundled image), and the picker's whole look
  (transitions, overview backdrop, launch animation, filter style) instead of
  only its matugen scheme. The window look allowlist now spans both
  compositors' keys, so a niri box's frame, border gradient, backdrop and
  overview shadow travel the way Hyprland's rounding and gaps always did.
  Export no longer refuses a destination that does not exist yet, or a path
  typed with a leading `~` (`backend/rice.go`).
- **Recording settings follow GPU Screen Recorder.** The Recording page now
  writes through the shell daemon (`ryoku-shell record settings`) instead of
  owning the file, and carries the recorder's full surface: bitrate mode and
  target, container, audio codec and bitrate, color range, keyframe interval,
  and an output resolution cap. The under-the-hood readout names GPU Screen
  Recorder with its version; the dead pick-each-time switch is gone
  (`quickshell/pages/RecordingPage.qml`, `quickshell/schema/RecordingPage.js`).
- **The Displays page saves resolution presets.** A hand-typed custom
  resolution is typed once: SAVE stores the selected display's mode and
  scale under a name, and the Resolution list offers it as a first-class
  pick alongside the advertised modes. Picking one stages mode and scale
  into the draft; Apply stays the only path that touches the displays
  (`quickshell/pages/DisplaysPage.qml`, `backend/outputs.go`).
- **Bar Studio switches iRiS between its Ryoku and iNiR looks.** The iRiS
  card has a Look control that flips the live frame (`pages/BarStudioPage.qml`).
- **The Visualizer tab edits the new edge field.** The Desktop page's
  Visualizer tab grew an EDGE FIELD section - lit edges, reach, material,
  movement, effect, colour mode, corners and flow up front, the deep drives
  under Advanced - and the live preview renders the same `AuraField` the
  desktop paints with, so the look retunes as you drag. Box-only rows (place,
  angle, leans, gradient, bloom) now hide while `aura` is chosen, so no knob
  that does nothing for the look is on screen
  (`quickshell/schema/DesktopPage.js`, `quickshell/VizPreview.qml`,
  `quickshell/Hub.qml`).
- **The Machine page owns the two switches it used to describe.** The
  hardware display-routing knob (GPU Mode / MUX / Optimus) and the live CPU
  power profile were CLI-only, and both the render card's Hybrid and the
  firmware's Hybrid read as one setting with two names. The render card now
  carries a "Display wired to" segment (a pkexec grant makes the firmware
  write terminal-free; a reboot-pending flag says when it lands) and the CPU
  card a "Live profile" segment that switches through the shell daemon, the
  one owner of the pick. Each row names its layer: a software choice applied
  at next login, versus a hardware switch applied at next reboot
  (`quickshell/pages/GpuPage.qml`, `backend/gpumux.go`, `backend/daemonclient.go`).

- **Keybinds, rebuilt around use.** A search field that fuzzy-matches labels,
  hints, categories and key tokens ("clw" finds Close window, "num 3" the
  number-pad workspaces), a category rail with counts, and one calm column of
  36px rows: a short label, the key caps, a hint only for the row under the
  pointer. A shortcut the running compositor cannot do stays listed, greyed,
  with the reason a hover away. Rebinding clicks the caps and captures the
  chord through a shortcut inhibitor, so the compositor hands the keys to the
  Hub instead of running them, on niri as on Hyprland; the number pad records
  as `Num 1` whatever NumLock says (`pages/KeybindsPage.qml`, `Combos.js`).
- **The legend comes from the provider.** `ryoku-hub keybinds` asks the running
  window-manager provider for the full effective bind list from the neutral
  catalogue, so the page and the cheatsheet show what is actually bound rather
  than a parse of one compositor's config (`backend/keybinds.go`).
- **Night light, on the Displays page.** A switch and a colour temperature that
  read and drive the daemon's `nightlight` topic, shown only where the running
  compositor's provider offers a night light (`pages/DisplaysPage.qml`).
- **Idle timeouts, on the Machine page.** Dim, lock, screen off and suspend, on
  battery and plugged in, plus a master switch and an opt-in for desktops; they
  persist as the idle policy in `power.json` and re-render the idle daemon's
  config on every change (`pages/GpuPage.qml`, `schema/GpuPage.js`,
  `backend/cputune.go`).
- **A touchpad switch, on the Input page.** Reads and flips the pad through the
  `input.touchpad` seam action, shown where the provider reports the
  `touchpadToggle` capability (`pages/InputPage.qml`).
- **The compositor pages follow the running provider.** The Animations page
  renders a provider's own animation rows (niri's per-animation springs and
  curves) beside the shell motion controls and keeps the Hyprland curve editor
  only where that store is live; the Layer Rules page renders a provider's
  layer-rule list through a shared list control built from the row's declared
  fields; the Window Rules action picker takes its vocabulary from the actions
  the provider honours (`pages/AnimationsPage.qml`, `pages/LayerRulesPage.qml`,
  `pages/WindowRulesPage.qml`, `SettingsSheet.qml`, `Singletons/Settings.qml`).

### Removed
- **The Widgets page is gone; desktop widgets are edited on the desktop.** The
  Hub's Desktop Widgets page -- the clock, calendar, music, all-in-one, stats,
  weather, notes, day progress and shape editors, plus the vendored iRiS face
  and canvas cards -- moved onto the wallpaper: right-click the desktop and pick
  Widgets, then arrange and tune each widget in place. The page, its schema and
  test, its preview cards and the rail entry are removed, and a stale
  `ryoku-shell hub open widgets` now opens the desktop widget editor
  (`quickshell/Hub.qml`; removed `pages/WidgetsPage.qml`, `schema/WidgetsPage.js`,
  `schema/WidgetsPage.test.mjs` and the widget preview cards).

### Fixed
- **A band-picked Wi-Fi join roams again.** Picking 5 GHz on a dual-band
  network joined through `nmcli dev wifi connect <BSSID>`, which pins the
  saved profile to that one access point; on a multi-AP network the access
  points steer the client and the pin forces it back, so the connection
  visibly reconnects in a loop (nmtui, which joins by SSID, worked). The join
  now locks the profile to the band (`802-11-wireless.band`) after connecting,
  keeping the 5 GHz choice without freezing the AP; profiles the old picker
  pinned are healed by `ryoku doctor`
  (`quickshell/pages/ConnectionsPage.qml`).
- **The update and rollback log opens where you can see it.** Both launch a
  terminal from inside Ryoku Settings, and a tiled window always sits under a
  float, so the run's output hid behind the settings page until it finished
  (#288). The launches name the `dev.ryoku.update` window class, which the
  desktop's float-and-centre rule matches (`pages/UpdatesPage.qml`).
- **The security-key enrolment terminal opens clean in Ghostty.** It launched
  with `--class ryoku-passkey`; Ghostty wants `--class=NAME` and validates the
  value as a GTK application id (a dot is required), so the old form raised its
  configuration-error dialog on every enrol and the class never landed. The
  launch now uses `--class=dev.ryoku.passkey` (`pages/LockscreenPage.qml`).
- **No Hyprland wording or dead compositor toggles on niri.** The search
  vocabulary derives from the active provider's rows and name, the import
  wizard names the desktop you run and stands down where it cannot read its
  config, and the Performance page hides the blur, shadow and low-power
  switches where nothing reads them (`Hub.qml`, `pages/ImportPage.qml`,
  `pages/PerformancePage.qml`).

### Changed
- **Desktop > Visualizer is gone.** The subtab's last three rows (enable, the
  look gallery, Place on the desktop) only duplicated controls the desktop
  already carries, so the tab is removed. The visualiser is configured in one
  place now: the gear drawer in the desktop's placement bar, where the look is
  visible while you tune it. The Hub no longer reads or writes `visualizer.json`;
  the shell owns that file (`quickshell/schema/DesktopPage.js`,
  `quickshell/Hub.qml`, `quickshell/pages/DesktopPage.qml`; removed
  `quickshell/VizPreview.qml`).
- **Ryoku Settings is a full-page window.** It opens at 99% of the screen (the
  Hyprland rule floats it at the same 99% and centres it; niri sizes the column),
  so the settings get the room the layout is designed for instead of a 1200px
  strip (`quickshell/shell.qml`, `hyprland/modules/window_rules.lua`).
- **One measure, and two columns of cards where they fit.** A framed page reads
  on a centred column capped at `Tokens.pageMax`, and the schema sheet lays its
  groups into two columns of cards when the measure holds them, balanced by how
  tall each group renders. The result is a page that fills its width from the top
  rather than one long column beside an empty half, with a row's control still a
  glance from its label (`quickshell/SettingsSheet.qml`, `SchemaPage.qml`).
- **Less text.** Every page description is one sentence now, and the longest row
  descriptions were cut to a line (`quickshell/pages/*`, `quickshell/schema/*`).
- **The rail breathes.** Taller nav rows, a gap between groups, and `Advanced`
  pinned under a hairline as the only rail-foot control (`quickshell/Hub.qml`).

### Removed
- **The rich decor tier, and its code.** The rail's Calm|Rich switch turned on a
  second skin: a register backdrop, a barcode rail foot with the build edition, a
  film-grain plate, an oversized title, and chapter plates filling dead grid
  cells with art. Calm was the default and the right answer, so the switch, the
  tokens behind it (`decorRich`, `showPosters`, `showGrid`, `showGrain`,
  `monoHeads`), the components (`Decor`, `Placard`, `DitherField`, `DecorStore`)
  and every call site are gone; a page has one voice now (`Ryoku.Ui`,
  `docs/ui-ux.md`, "The retired poster layer").

### Added
- **"Bar drifts when silent" on the Performance page.** Opts the bar's gap
  stream into drifting on Balanced and Saver when nothing plays, not only on the
  Performance profile. Off by default (`quickshell/pages/PerformancePage.qml`).
- **A Plugins page manages every Hyprland compositor plugin.** Settings >
  Plugins (DESKTOP, next to Windows) takes over the Windows page's Plugins tab
  and grows into the one place for compositor plugins: a tab per plugin (title
  bars, glass, image borders, cursor motion, focus flash, the new key sounds,
  and anything the user adds) with a status card above its settings: where the
  copy came from (package, built here with commit and date, hyprpm), whether it
  is running, and the verdict when it is not. A plugin is ABI-locked to the
  exact Hyprland build, and an Arch bump of aquamarine or hyprutils between two
  Ryoku releases left a copy the compositor refused with "version mismatch" on
  every reload while the toggle looked on. Every copy now carries an `.abi`
  receipt, the card says "built for aquamarine 0.14, running 0.15", and
  **Rebuild** builds it here from upstream (its hyprpm.toml pin for the
  installed Hyprland, against the installed headers), with **Rebuild stale**
  for all of them and **Docs** for each plugin's own documentation. Cursor
  motion and focus flash keep their rows on the Cursor and Animations pages and
  are borrowed here, so each row is written once (`pages/PluginsPage.qml`,
  `schema/PluginsPage.js`, `backend/hyprplugins.go`).
- **Add a plugin from any git repository.** "+ Add from git" on the Plugins
  page takes a repository with a `hyprpm.toml`, lists the plugins it declares,
  builds the ones picked on this machine and lays them beside the bundled
  ones; Save loads them. Its settings are detected: the `plugin:<ns>:<key>`
  names read out of the `.so`, typed and defaulted by the compositor once it
  loads, rendered as native controls (switch, stepper, slider, field) and
  stored under `plugins.extra.<id>.config`, so a plugin nobody in Ryoku has
  seen still gets a control for every option. **Remove** drops it again.
  hyprpm-installed plugins show on the same page (`backend/hyprplugins_build.go`).
- **`ryoku-hub hypr plugins list|rebuild|add|remove`.** The backend behind the
  page and the doctor: the roster with source, version, ABI verdict and
  detected settings; the builder (bundled plugins from upstream, keysounds from
  the checkout or the shipped source, any git repository), which writes the
  `.so`, its `.abi` and a build receipt under `~/.local/lib/hyprland/plugins`;
  and removal. `settings.lua` now loads only a copy whose receipt matches the
  running compositor and leaves a stale one out with a comment instead of
  having Hyprland refuse it on every reload, and Save unloads a plugin turned
  off (a reload only unloads what it loaded itself). See `docs/hyprland-plugins.md`.

### Fixed
- **Connections lists Bluetooth devices by name, not MAC address.** The
  Bluetooth tab read a device's name from its BlueZ alias, which BlueZ leaves
  equal to the device's own address until it learns a name, so an unnamed
  device showed a MAC even when the device-reported name was available. It now
  resolves through the shared helper, which skips an address-shaped alias
  (`quickshell/pages/ConnectionsPage.qml`).
- **A rice carries its custom reload cover (#146).** The brand layer bundled
  the mark image but left `reloadCover.path` as the author's absolute path, so
  applying a rice on another box (or after the source asset moved) wrote a path
  to a file that was never there and the shell reload fell back to the default
  cover. Capture now copies the reload-cover asset into the rice and rewrites
  the path to `rice://`, apply lands it under `rice-assets/<slug>/` like the
  mark, and a dangling `rice://` or foreign absolute path is dropped so the
  reload degrades to the default cover cleanly (`backend/rice.go`).
- **Store lock skins show in Settings again, and a read failure says so.**
  Settings > Lockscreen listed skins by walking `~/.local/share/qylock/themes`
  two levels deep for a `Main.qml`, but `os.ReadDir` reports a symlinked theme
  dir with `IsDir()` false, so a skin installed as (or under) a symlink was
  dropped and vanished though its files were on disk. The scan now follows a
  symlinked directory, and `ryoku-hub lock list` unions in a second source: the
  RyoStore receipts under `~/.local/state/ryoku/store/lockscreens/*.json`, so a
  receipt-owned product the folder heuristic misses still lists as long as its
  `Main.qml` is present. A themes dir that exists but cannot be read now returns
  an `error`, and the page tells "Couldn't read the lock skins list" (retry)
  apart from "No lock skins installed yet" (browse the Store), instead of one
  message for both (`backend/lock.go`, `pages/LockscreenPage.qml`).
- **Plugin settings apply on Save, and preview live.** `hl.plugin.load()` only
  declares a path; Hyprland loads the declared set after the config pass and
  reloads once more, and the old `if hl.plugin.<name> ~= nil` guard was only
  ever true for a plugin that registers Lua functions, so every other plugin's
  `hl.config` line never ran: key sounds kept its default profile and volume
  whatever the page said, cursor motion its default mode. The config now runs
  behind a lookup in `hl.get_loaded_plugins()` (true on that second pass),
  Save pushes it once more through `hyprctl eval` after the reload, and the
  live preview pushes it on every edit, so a profile change is heard as it is
  picked (`backend/hypr.go`).
- **Key sounds' Docs and Sounds buttons go somewhere real.** Docs opened a
  README on the GitHub `main` branch that does not carry the plugin yet; it now
  opens the README shipped beside the plugin's source on this box (the
  checkout, or `/usr/share/ryoku/hypr-plugins/keysounds`), and a new Sounds
  button opens the Mechvibes packs the profiles are cut from.

### Added
- **`ryoku-hub gpu vm` builds and runs the passthrough VM.** A new subcommand
  generates a performance-tuned libvirt domain named `ryoku-<name>` from an
  install ISO (host-passthrough CPU with vCPU pinning off the caps engine's
  topology, Hyper-V enlightenments + hidden KVM for Windows, virtio disk, the
  dGPU and its sibling functions as `managed='no'` vfio hostdevs so the existing
  hook binds them, the kvmfr 128 MiB Looking Glass shmem via `qemu:commandline`,
  swtpm, UEFI), then defines/starts/stops/removes it via virsh and launches
  `looking-glass-client` on start. Readiness reuses the caps verdict. Ryoport's
  Looking Glass lane and `ryovm lg` drive it (`backend/gpuvm.go`,
  `backend/gpudomain.go`).
- **Add-ons warns on a community plugin.** A plugin whose manifest is not
  `official: true` opens with the same warning the Store and QS Bar Settings
  print, before its placement controls (`pages/AddonsPage.qml`).

- **Desktop > General gains managed shell-reload media.** Preview an image,
  animation, or muted video; use Default or Add Asset with visible format
  guidance, managed import, a persisted CUSTOM ASSET On/Off switch that retains
  metadata, and the existing Save/Revert flow (`quickshell/ReloadCoverControl.qml`,
  `SchemaPage.qml`, `SettingsSheet.qml`, `schema/DesktopPage.js`).

- **The terminal application and account shell are separate choices.** Keybinds
  > Apps keeps the terminal-emulator picker and adds Fish, Bash and Zsh chips
  beneath it. A validated privileged backend changes the account login shell,
  preserves existing startup files, and refreshes the session environment for
  new terminals (`backend/shellpref.go`, `quickshell/pages/KeybindsPage.qml`).

- **Desktop Visualizer exposes exact colours and two-stop gradients.** The
  Visualizer tab adds the shared colour picker, a Gradient switch and a second
  colour picker, keeps extra visualizer state when saving, includes Frame in the
  look gallery, and paints the chosen gradient in the live preview
  (`quickshell/Hub.qml`, `quickshell/VizPreview.qml`,
  `quickshell/schema/DesktopPage.js`).

- **Advanced settings show a worked example.** Free-text advanced fields now
  carry one: the record editors (Window Rules, Environment, Autostart) show it in
  the placeholder, and schema rows (the image-border fields, the desktop name and
  mark) show a faint "e.g. ..." under the description through a new `SettingRow`
  hint (`ui/SettingRow.qml`, `SettingsSheet.qml`, `schema/*.js`, the record pages).
- **Global gets one "System font" and a font size.** The Font group is a single
  font picker plus a size stepper; both apply live to the shell, GTK/Qt apps and
  the terminal. Pick a monospace like Maple Mono NF for a clean terminal
  (`pages/GlobalPage.qml`, `schema/GlobalPage.js`).
- **Enrolling or verifying a fingerprint plays a live scan.** The Sign-in &
  Fingerprint card shows the shared `FingerprintScan` animation while recording
  (the ridges and ring fill with each enrollment stage) and while verifying, and
  a new "Admin prompts" switch wires fingerprint into the pop-up polkit question
  (`/etc/pam.d/polkit-1`) beside the existing Sudo and Sign-in switches
  (`pages/LockscreenPage.qml`).
- **Appearance groups the GTK app-theming controls into one card.** The Theme
  tab, under the palette scheme, gains an APP THEMING card that surfaces the
  Theme apps toggle beside two new controls: a GTK theme chooser (Adw, the
  libadwaita-consistent GTK3 theme that follows the palette; Adwaita, the stock
  GNOME look; or System, which leaves the choice to the user) writing theme.json
  `gtkTheme` through `ryoku-hub hypr gtk-theme`, and a GNOME accent switch writing
  `gnomeAccent` through `ryoku-hub hypr gnome-accent`, which syncs the desktop's
  accent-colour setting to the nearest named accent so Flatpak and GNOME apps
  that read the system setting follow the palette too. Both keys are additive and
  default on absence (`gtkTheme` to `adw`, `gnomeAccent` to on); the hub only
  persists them and asks the daemon to re-apply, so the daemon stays the single
  writer of gtk-theme and accent-color. A new `ryoku doctor` reconciler converges
  GTK session drift, resetting gsettings gtk-theme to the resolved name for the
  current mode and restoring the settings.ini baselines when they go missing
  (`quickshell/pages/AppearancePage.qml`, `backend/schemes.go`, `backend/hypr.go`,
  `cli/internal/doctor/doctor.go`).
- **Displays lets you type a custom resolution.** The Resolution picker gains a
  "Custom…" entry: a small W × H @ Hz form on the page's own surface. The typed
  mode stages into the draft like any other pick, and on Apply it is forced even
  when the panel does not advertise it -- ryoku-monitor turns a non-advertised
  mode into a CVT modeline. Because a bad custom mode can come up wrong, Apply
  arms a 15-second keep-or-revert banner that re-applies the previous layout
  unless you keep it (`quickshell/pages/DisplaysPage.qml`).
- **Bar Studio picks the dock look.** The DOCK card gains a Style control -- the
  five dock looks (Islands, Rail, Ledger, Tanzaku, Seal) as chips -- reading and
  writing the top-level `dock.style` key on the same live channel its neighbours
  write `edge` on, so the running desktop repaints as you pick
  (`quickshell/pages/BarStudioPage.qml`).
- **The Fastfetch emblem gains a 1-bit dither.** A DITHER switch in the EMBLEM
  group bakes the emblem to bone-on-transparent with an ordered Bayer 4x4 dither
  -- the ryodecor look -- as a sibling PNG (`<source>.1bit.png`), never touching
  the original; off restores it. The bake is pure Go (`image`/`image/png`, no
  Pillow and no shell-out), and the on/off state rides the source name so nothing
  new lands in `config.jsonc` (`backend/fastfetch.go`,
  `quickshell/pages/FastfetchPage.qml`).
- **Fastfetch emblems and installed Store layouts can be removed.** The EMBLEM
  group gains REMOVE IMPORTED EMBLEM, which deletes the `ryoku-logo.*` the Hub
  wrote (and its bake) and repoints the readout at the shipped emblem if it was in
  use; a store-installed emblem carries a remove mark on its own tile; and the
  Store row gains REMOVE INSTALLED STYLE beside APPLY. All three call
  `ryostore remove <category> <id>` and refresh the catalogue and config the way
  the apply path does. A failed removal surfaces its stderr instead of failing
  silently (`quickshell/pages/FastfetchPage.qml`, `backend/fastfetch.go`).
- **The Launcher page can set the solar line.** The Hero card gains a Solar line
  control -- Palette (follow the wallpaper), Fixed, or Off -- and, when Fixed, a
  colour field for the line and its sun/moon marker, writing the launcher.json
  `horizonMode` and `horizonColor` keys (`quickshell/pages/LauncherPage.qml`).
- **The wallpaper reveal is pickable from Appearance.** The Theme tab gains a
  WALLPAPER REVEAL card: a Picker over the 22 named reveals plus `random` (the
  default, a fresh reveal per switch), writing the daemon's
  `wallpaper.transition_preset` key -- the same one the Shell Studio's Pickers
  route sets, so the two stay one truth (`quickshell/pages/AppearancePage.qml`).
- **The form kit gains a stagger-entrance wrapper.** `ui/Entrance.qml` reveals its
  child with a small rise and fade, offset by an `index` so a column of cards
  arrives in sequence instead of all at once. Its rise distance, durations and
  curves come from `Tokens` (the house spatial curve for the rise, the effects
  curve for the fade); the cumulative delay is capped so a long column still lands
  well under a second, and under reduce-motion it renders instantly with no timer
  left running. It is a pure decorator -- the rise is a paint translation and the
  fade is opacity -- so it never changes the child's measured height, and a plate
  sized from that measurement stays exact.
- **Weather and Notes tabs in the Widgets page.** The two new desktop widgets get
  the same treatment as the rest: a live preview card and their own controls
  (weather: enable, layout, size, opacity, placement, lock; notes: enable, pad
  width and height, size, opacity, placement, lock).
- **Bar Studio's dock controls move to their own card, with the new knobs.** The
  dock is no longer a qsbar part, so its card is always visible and writes the
  top-level `dock` store in shell.json: Enabled, Edge (auto / top / bottom / left
  / right), Auto-hide, Frost, Depth, Magnify, Hover labels, Media chip, and the
  pinned-apps manager. A rice can carry the dock look too (`dock` joins the shell
  allowlist).
- **Desktop widgets can be placed automatically.** Each widget's placement gains
  "Auto (calm spot)" beside the nine zones: the shell lands it where the wallpaper
  is quietest and re-places it when the wallpaper changes.
- **The music widget's visualiser has a look picker.** Bars (the default) or a
  smoothed wave, in the Widgets page beside the widget's other options.
- **Displays gains a per-monitor Interface scale.** A stepper on each monitor's
  tuning card (below the compositor scale) sizes the Ryoku shell chrome on that
  display from 50% to 200%, separate from the monitor scale apps render at. It
  writes shell.json `displays.ui_scale.<output>`; the Settings window itself
  honours it too.
- **QMK/VIA keyboards now follow the theme.** A third lighting provider drives a
  VIA-enabled QMK board (Framework Laptop 16, custom mechanical keyboards) through
  `qmk_hid`, alongside OpenRGB and ASUS Aura, so its RGB matrix takes the desktop
  accent as a solid colour. It appears in Appearance > Lighting when `qmk_hid` is
  installed and a board is connected, and stays silent otherwise. No EEPROM write
  per theme change (the colour is re-applied on login and on resume instead).

### Changed
- **Bar Studio drops its QS Bar and Dock sections.** The page keeps the bar-style
  gallery and the built-in style editors (Sumi's frame and rails, Obi, Nacre); QS
  Bar's layout, widgets, form and dock now live in QS Bar Settings, and a QS BAR
  card under the gallery shows the live layout order (watched off shell.json) and
  opens the panel with `ryoku-shell bar settings`
  (`quickshell/pages/BarStudioPage.qml`, `quickshell/schema/BarStudioPage.js`).
- **Picker style moves to the Desktop page.** The theme, wallpaper and media
  picker layout leaves Bar Studio for a PICKERS section on the Desktop page; it
  writes only `qsbar.pickerStyle` through the daemon settings seam, so the bar's
  own layout and widgets under `qsbar` are never overwritten
  (`quickshell/pages/DesktopPage.qml`).

### Fixed
- **The Keybinds page loads again.** Yesterday's Default Apps fix bound
  `onChosen` on the page's `AppPicker`, but the type that name resolves to from
  `pages/` is `Ryoku.Ui.AppPicker`, whose signal is `picked`; Quickshell refused
  the whole file and the page rendered blank. The handler is `onPicked` again
  (`pages/KeybindsPage.qml`), and the publish gate now lints every shipped root
  for this class (`bin/ryoku-dev-lint-qml`).
- **A rice's fastfetch emblem survives updates.** `rice apply` copied the
  emblem over the shipped `fastfetch/fastfetch-emblem.png`, which
  `ryoku materialize` re-lays on every update, so the readout reset to the
  brand mark each time. It now lands on the user-owned `ryoku-logo.<ext>` path
  the Fastfetch page's import uses and repoints `config.jsonc` at it; a new
  `rice emblem` subcommand re-applies the active rice's emblem once a box is on
  the shipped one, and `ryoku doctor` runs it (`backend/rice.go`,
  `backend/fastfetch.go`).
- **The Hub's scheme cards and a rice's colour mode no longer fight the shell's
  theme.** `shell.json` `theme.theme` is the colour master and the daemon shadows
  it into `theme.json` `followWallpaper` on every load, so a MONO/LIGHT/DARK pick
  that only wrote `theme.json` flipped back to the wallpaper palette at the next
  sync, and picking Wallpaper again in the shell was a no-op because
  `theme.theme` already said so: the desktop stuck on the wrong palette. Both
  now select the theme through `ryoku-shell theme` (Wallpaper to follow, Default
  to lock) and write the shadow after (`backend/schemes.go`, `backend/rice.go`).
- **"Unlock with fingerprint" can be switched off on a box with no reader.** The
  switch was gated on a present sensor, so a machine with no fingerprint hardware
  showed it stuck on with no way to turn it off; it is now always operable (a
  stored preference needs no hardware) and reads "no fingerprint sensor is
  connected" when left on without one. Detection is fixed too: `fprintd-list`
  prints "found 0 devices" with no hardware, which used to register as a device,
  and a hung probe now times out instead of sitting on "Checking..." forever
  (`pages/LockscreenPage.qml`).
- **Steam theming no longer breaks Steam's first launch.** Matugen pre-created
  the Steam skin output path under `~/.steam/steam/steamui`, so on a box where
  Steam had never run it created `~/.steam/steam` as a plain directory and stopped
  Steam laying down its own bootstrap there. Steam directory creation and the
  Steam template now wait until `~/.steam/steam/steamui` exists (#64)
  (`backend/matugen.go`, `ipc/matugen.go`).
- **A row gated by a master switch now looks disabled.** `SettingRow` stopped
  taking input when its `enabled` went false but kept full ink, so an inert
  control read as a live one -- the dock's rows under Enabled being the clearest
  case. The row now dims with the state (`ui/SettingRow.qml`), which the shell's
  new studio inherits for free.
- **"Follow focus" on the scrolling layout now scrolls to the window under the
  pointer.** The toggle only flipped the scrolling layout's follow-focus (already
  on by default), so it looked like it did nothing: with the shipped detached
  follow-mouse, hovering a peeked column never scrolled it in until you clicked.
  With Follow focus on, the pointer now drives focus too, so hovering scrolls the
  column into view -- matching how caelestia, dusky and omarchy set up scrolling.
- **GPU temperature and load show on AMD and Intel GPUs, not just NVIDIA.** The
  Machine page's live plate read the GPU only through `nvidia-smi`, so on an AMD
  (or Intel) GPU the temperature stayed blank and the tile fell back to "n/a". It
  now reads utilisation, edge temperature and VRAM from the amdgpu sysfs nodes
  when there is no NVIDIA reading.
- **The graphics-mode switch is hidden on single-GPU machines.** Hybrid /
  Performance / Passthrough only mean something with a second GPU to switch
  between; a machine with one GPU always renders on it, so the switch (which had
  looked "locked to Hybrid" and refused Performance) no longer appears. Nothing
  was throttled -- there was simply nothing to switch.

### Removed
- **Performance > Idle loses "Freeze the bar" and "Freeze the visualiser".** Both
  asked for behaviour that is now unconditional: an audio analyser with no audio
  has nothing to show, so it always stops, and the memory side is already covered
  by "Unload visualiser when silent" and its Go watcher. The only thing the
  switches could still express was "keep analysing silence", which is the waste
  they were meant to prevent, and, left off by default, exactly what shipped: two
  cava processes hours old and a surface repainting hard enough to keep the
  compositor awake.
  No migration needed. This page is `performance.json`'s only writer and
  serialises the whole adapter, so a key it no longer declares is ignored on read
  and pruned on the next save.

### Added
- **Appearance gains a Browsers card.** It explains the Ryoku Theme browser
  extension: Firefox retints live once enabled, Chromium and Brave load it
  unpacked, and web-page recolor toggles in the extension popup.
- **Animations gains a preset gallery: 13 window animation personalities.** On
  top of Ryoku's default, the Animations page now offers Dusky, Bounce, Fade,
  Fast, Mechanical, Minimal, Air, Slow-mo, Exaggerated, Hallucination, Rage and
  Off (ported from dusklinux/dusky). Picking one writes `~/.config/ryoku/anim-preset`,
  which the Hyprland loader reads, and reloads live; the curve editor below still
  fine-tunes the active preset.
- **Animations gains a Shell Motion card: global speed and reduce-motion.** The
  Animations page now carries the shell's own motion controls above the Hyprland
  window editor: a Speed slider (0.25x to 3x) that scales every Ryoku panel,
  menu and transition live, and a Reduce motion switch that snaps them into place
  for comfort. Both write `shell.json` `theme.motion`, which the ui tokens read
  live, so the whole desktop retimes without a restart.
- **Appearance > Colour generation gains a Variant picker.** Follow-wallpaper
  palettes were always built with matugen's tonal-spot; the wallpaper path now
  reads a `schemeType` knob, and Appearance offers all nine matugen variants
  (Tonal Spot, Vibrant, Expressive, Fidelity, Content, Fruit Salad, Rainbow,
  Neutral, Monochrome). Tonal Spot stays the default and the row flags that
  Neutral and Monochrome desaturate toward grey, so the choice is explicit rather
  than hidden. The pick applies live through the same matugen-set seam as Mode
  and Contrast (`matugen.json` schemeType, daemon `matugenArgs`).
- **Washed-out accents no longer light the keyboard near-white.** A bright,
  low-saturation accent (a pale wallpaper palette with all three channels
  bunched near the top) read as plain white on an LED. The lighting backend now
  pulls the non-dominant channels down until the hue shows, keeping the hue and
  the brightness, and leaves already-saturated, grey, and dark accents untouched
  (`backend/lighting.go` `punchColor`). Explicit fixed colours are unchanged.
- **Appearance > Lighting now sees the built-in Aura keyboard on supported ASUS
  laptops instead of only the OpenRGB motherboard alias.** The backend joins
  OpenRGB with `asusd`'s per-controller D-Bus API, prefers that native keyboard
  over OpenRGB's opaque N-KEY laptop controller, and carries old settings onto
  its stable identity. Painted looks move to the closest supported firmware
  effect (Static is the safe fallback), each mode keeps its own firmware values,
  and native-only changes never wake OpenRGB. Failed hand-back writes stay
  managed and retryable rather than silently abandoning the keyboard.

- **The GPU page is now Machine, and you decide what Saver, Balanced and
  Performance actually do.** The page lost its decor -- the 描画 watermark and the
  Ticks-framed read-only specimen, about 210 lines -- and the two-column rail
  collapsed to one full-width column, which is what made room for CPU controls
  without a scroll marathon. A new CPU POWER PROFILES section picks which of ppd's
  three profiles you are *editing* (not switching to, and it says so, naming the
  active one) and exposes governor, EPP, a frequency ceiling and the fan/thermal
  policy for it. That last knob replaces the old standalone "Thermal profile",
  which wrote `platform_profile` live and was silently overwritten by ppd on every
  profile change; as part of a stored definition it now survives. A BATTERY section
  surfaces the charge ceiling and PCIe ASPM policy, which `ryoku-power` has
  implemented since it shipped but had no GUI for. Every row is capability-gated,
  so a machine without a knob simply does not show it, and both sections hide
  cleanly on a backend that has no `cpu` verb.

  A closing note names CPU boost and PPT/TDP as deliberately unexposed and quotes
  the measurements, because telling someone why a knob is missing is part of
  giving them control. `Performance` is renamed **Desktop Effects**, which is all
  that page has ever contained. Nav keys and filenames are unchanged, so deep
  links and the Store's "open in settings" handoff keep working
  (`pages/GpuPage.qml`, `schema/GpuPage.js`, `Hub.qml`, `backend/cputune.go`).
- **The plugin placement stage is a free two-axis drag, and the centre is no
  longer off limits.** Add-ons > a frame popout: drag the popout chip anywhere on
  the screen mock. Land it in the middle and the popout is centred (a modal
  surface, written as `framePopout { edge: "center", align: "center" }`); land it
  near an edge and it docks there, taking `start | center | end` from the thirds
  along that edge. The struck-out "reserved" band is gone, the edge selector
  gained Center, and a centred pick explains itself: it has no hover edge, and it
  shares the middle of the screen with quick settings (Super+Escape) and the
  stash (Super+S), which take turns with it because the shell shows one surface at
  a time (`pages/AddonsPage.qml`).
- **Auto-hide toggle in Bar Studio.** The qsbar bar controls gain an Auto-hide
  switch (`shell.json .qsbar.barAutoHide`): the bar slides off and frees its
  space, revealing on a slow hover along the edge (`pages/BarStudioPage.qml`).
- **World-map time zone picker in Global.** Settings > Global gains a Time zone
  control that opens an Ubuntu-style world map: continents drawn from Natural
  Earth data, a live day/night terminator with the sun's position, a dot per
  zone, click-to-pick the nearest one, a dropped pin, fuzzy search, and the
  selected zone's live local clock. Applying runs `timedatectl set-timezone`
  (no password, via a shipped polkit rule) and restarts the shell so the bar,
  dashboard and lockscreen clocks pick up the new zone live, since a running
  process caches its zone and never re-reads `/etc/localtime`
  (`TimezoneMap.qml`, `world-land.js`, `tzmap.js`, `pages/GlobalPage.qml`,
  `SettingsSheet.qml`, `SchemaPage.qml`).
- **Dock controls in Bar Studio.** The qsbar Dock (the opposite-edge app dock)
  toggles here alongside its Frost, Depth, and Magnify switches, and a "Dock
  apps" manager pins any installed app: an app picker adds them, chips remove
  them, and the list persists in `shell.json .qsbar`
  (`pages/BarStudioPage.qml`, `AppPicker.qml`).
- **Lighting tab in Appearance.** A new Settings > Appearance > Lighting tab
  controls OpenRGB-compatible keyboards and attached lighting devices per device.
  The master switch is off by default; nothing is scanned or written while off.
  Devices are adopted one at a time; an unadopted device is never touched.
  Per-device controls show effect chips in two groups (Ryoku-painted effects and
  the device's own), colour from the wallpaper accent or fixed, per-zone colours,
  brightness, speed, direction, Save to device (where offered), and Hand back
  (which restores the effect the device was on before Ryoku touched it). Settings
  live in `~/.config/ryoku/lighting.json` so an update or a shell restart never
  changes a device (`pages/LightingTab.qml`, `pages/AppearancePage.qml`,
  `schema/AppearancePage.js`).
- **Per-device RGB control over OpenRGB.** The `ryoku-hub lighting` command group
  (state|scan|enable|disable|set|apply|accent|save|release|animate) manages
  devices through the OpenRGB SDK (TCP 127.0.0.1:6742, protocol 5). It starts
  OpenRGB headless as a transient user unit only when asked, bound to loopback,
  and stops it when lighting is switched off; an OpenRGB instance you already run
  is used as-is and never stopped. Ryoku paints seven effects itself through a
  device's per-LED (Direct) mode: Solid, Breathe, Pulse, Spectrum, Rainbow Wave,
  Comet, and Scanner. They exist because many keyboards advertise effects their
  firmware ignores: an ASUS N-KEY laptop board runs Static, Breathing, Flashing
  and Spectrum Cycle and does nothing for Rainbow Wave, Comet or the reactive
  effects, which was confirmed by capturing OpenRGB's own client bytes (identical
  UPDATE_MODE payloads, so it is the firmware, not the protocol). The mode a
  device was on when Ryoku first saw it is recorded and restored on hand-back or
  when lighting is switched off, and the device's own memory is written only by an
  explicit Save to device, never as a side effect (`backend/openrgb.go`,
  `backend/lighting.go`, `backend/lightingfx.go`).

### Changed
- **The theme defaults to following the wallpaper.** `loadThemeState`
  (`backend/schemes.go`) defaults a box with no `theme.json` to follow the
  wallpaper now (was static mono), so the Appearance scheme control and the daemon
  agree with the shell's new default look.
- **The FILES panel points raw Hyprland overrides at the live file.** The "Raw
  overrides" entry now opens `~/.config/hypr/user.lua` (what Hyprland actually
  loads), not the orphaned `user_edits/hypr/user.lua`, and the panel names the
  three real tiers: your GUI config, raw overrides, and the shipped base
  (`quickshell/Hub.qml`).

### Added
- **Import an existing setup (drop-and-go migration).** A new Advanced, Tools
  page, "Import config", brings a config from another Hyprland box or distro onto
  Ryoku: point at a folder, an existing `~/.config`, or a git URL, and it scans
  Hyprland, kitty, fish and fastfetch (plus a generic drop for anything else),
  shows every keybind clash against Ryoku's shipped binds, and resolves each in
  place (keep Ryoku's, use yours with an auto unbind so yours wins, or remap).
  Every touched file is backed up first, so the whole import undoes in one step.
  Hyprland keybinds and window rules become GUI-managed settings; the rest
  (settings via `hl.config`, monitors, env, exec, and non-ingestable binds)
  translate to the `hl` API and layer into `hypr/user.lua`. Engine:
  `ryoku-hub import scan|apply|undo` (`backend/import*.go`, reusing `keybinds.go`
  and `hypr.go`, which gains an `Unbinds` override). UI:
  `quickshell/pages/ImportPage.qml`, sharing the keybind conflict and chord logic
  with the Keybinds page via `quickshell/Combos.js`.
- **The Performance page can follow the power profile.** A new POWER PROFILE
  switch (on by default) lets the active power profile shape the shell: Power
  Saver strips motion, blur and shadows while Balanced and Performance leave the
  page's own switches untouched. It writes the `powerProfileEffects` key the
  shell's `Perf` policy reads (`quickshell/pages/PerformancePage.qml`).
- **A Global page collects the cross-cutting settings.** A new Global section
  (Overview -> Global) is the single home for the interface language, regional
  formats, the machine location and the system font. Language and the system
  font had no editor before (config-only); the location, temperature units and
  regional formats moved here from Desktop, so each setting lives in exactly one
  page -- no duplication. Regional formats stays separate from language, so an
  English UI can pair with Brazilian (or any) date/number formats, and the system
  font is a searchable drawer of the fonts installed on the machine (fc-list)
  (`quickshell/pages/GlobalPage.qml`, `quickshell/schema/GlobalPage.js`,
  `quickshell/Hub.qml`, `quickshell/schema/DesktopPage.js`).
- **Appearance lists downloaded colour schemes.** The Colour scheme picker now
  shows installed RyoStore themes beside the built-in palettes, read live from
  the daemon catalog (`ryoku-shell theme catalog`) and applied through the same
  `theme.theme` seam; the ALL THEMES drawer and the named-palette count include
  them (`quickshell/Singletons/UserSchemes.qml`, `quickshell/pages/AppearancePage.qml`).
- **The desktop visualiser previews live.** The Visualiser subtab now leads with
  a self-contained animated preview that retunes as you change the style
  (bars, dots, line, wave, segments, radial, circle), position, shape, bar
  count, thickness and height, so the look is visible without leaving Settings
  (`quickshell/VizPreview.qml`, `quickshell/pages/DesktopPage.qml`).
- **The Hyprland plugins gather in one place and auto-detect.** The compositor
  plugins (title bars, liquid glass, image borders, plus enables for realistic
  cursor motion and focus animation) were scattered across Look, Cursor and
  Animations; they now gather into a new Windows > Plugins tab that lists only
  the plugins whose .so is actually installed on the box
  (`quickshell/schema/WindowsPage.js`, `quickshell/pages/WindowsPage.qml`).
- **Search understands intent and forgives typos.** A curated synonym map lets a
  typed word reach the vocabulary the index uses ("transparency" finds opacity,
  "hotkey" finds keybinds, "screenshot" finds recording), and a bounded edit
  distance still matches a near-miss like "trasparency". No model, just a
  lexical layer sized to the settings vocabulary (`quickshell/Hub.qml`).
- **Every file and image picker is the same paper-and-ink browser.** The native
  Qt file dialog is gone from the hub: the decor/image chooser, the Fastfetch
  logo and ASCII pickers, the hero-image picker, and profile export/import all
  use the shared `PickFile`, which now carries per-picker filters and a doc tile
  for non-image files (`ui/PickFile.qml`, `ui/Decor.qml`,
  `quickshell/pages/FastfetchPage.qml`, `quickshell/pages/HeroEditor.qml`,
  `quickshell/pages/ProfilePage.qml`, `quickshell/pages/AddonsPage.qml`).
- **Rows no longer collide with their control.** A changed inline row drew its
  struck default and revert glyph in the same corner as the stepper or switch,
  so they overlapped; the value, struck default and revert now sit in one
  cluster to the control's left. Tabs and segmented controls also gained
  breathing room so they read as distinct pills, not one fused strip
  (`ui/SettingRow.qml`, `ui/Tabs.qml`, `ui/Seg.qml`).
- **The hub reads as one instrument, not a wall of cards.** Every setting used
  to be a 104px value-hero card packed into a bento grid, so a page of toggles
  read as scattered tiles shouting ON/OFF. Each setting is now a compact row
  (label and description on the left, the control on the right, or a full-width
  band beneath for a segmented bar, chips, gallery or slider) grouped into
  bordered, collapsible `SettingCard` drawers parted by hairlines. Two shared
  primitives carry it, `SettingRow` and `SettingCard`; the schema pages and
  every settings-grid page were ported to them (Appearance, Animations, Input,
  GPU, Launcher, Displays, Recording, Performance, Bar Studio, Dictation), while
  the bespoke surfaces (Connections lists, Keybinds capture, the displays
  arrange canvas, previews and decor) were kept intact
  (`ui/SettingRow.qml`, `ui/SettingCard.qml`, `quickshell/SettingsSheet.qml`,
  `quickshell/SchemaPage.qml`, `quickshell/pages/*`).
- **Search jumps to the setting.** Typing in the rail search now opens a results
  card under the field, each hit showing its breadcrumb and the matched run
  highlighted, instead of a cramped list crammed into the rail. Choosing a hit
  navigates to its page, switches to the right tab, scrolls the exact control to
  centre and flashes it; Enter takes the top hit and Escape clears. A changed
  row also gains an inline reset on hover (`quickshell/Hub.qml`,
  `quickshell/SettingsSheet.qml`, `ui/SettingRow.qml`).
- **The at-rest write-ledger is gone and the space is reclaimed.** The 360px
  right column drew a decorative torii poster whenever nothing was dirty, which
  is most of the time; it is removed, the page takes the full width, and the
  window narrowed to 1200px to suit. The pending diff moved into a "VIEW DIFF"
  popover the action bar opens on demand, so the write ledger is one click away
  when it matters and out of the way when it does not (`quickshell/Hub.qml`,
  `quickshell/shell.qml`, `ui/ActionBar.qml`).
- **Bar Studio picks the bar style and tunes it.** The Desktop page leads with a
  style picker, Sumi (the left rail) or Obi (the floating top bar), that swaps the
  running bar live. For Sumi it edits the frame and the left rail as before; for
  Obi it shows a per-widget show/hide panel, so the workspaces, media, audio,
  connections, battery, tray and weather chips turn on and off, saved per style in
  shell.json (`quickshell/pages/BarStudioPage.qml`, `quickshell/Hub.qml`).

### Fixed
- **Nothing the Hub opens can bring up a second desktop.** The Hub talks to the
  shell with `qs -c shell ipc call ...` and opens terminals for updates,
  rollbacks, dictation models and the GPU switch. A Quickshell instance that has
  crashed once keeps `__QUICKSHELL_CRASH_INFO_FD` in the environment it hands its
  children, and Quickshell reads that before it parses arguments, so those `qs`
  calls relaunched the desktop config instead of talking to it: two bars, two
  docks. All eighteen launches now go through `Spawn` (`Ryoku.Ui.Singletons`),
  which unsets the handle for the child; the terminals are routed too, so a `qs`
  the user runs inside one is clean as well.
- **The Hub stops waking a sleeping discrete GPU to look at it.** Two polls called
  `nvidia-smi` unconditionally, and that pulls a runtime-suspended card straight
  back out of D3 -- about 10 W on a hybrid laptop. The Profile plate polls every
  1.5s and the GPU page every 2s, so either one, left open, held the dGPU awake and
  silently cancelled the saving the whole hybrid setup exists for; the GPU page was
  the worse of the two, since it woke the card in order to report a number that
  then described the woken state rather than the idle one. Both now read the
  driver's `power/runtime_status` first (one sysfs read, no process spawn, never
  touches the card). The plate rests its GPU fields at zero, exactly as on a
  machine with no NVIDIA card; the GPU page says so outright, reporting
  "suspended, drawing no power" instead of a fabricated reading. This is the guard
  the bar's GPU telemetry already had; these two were the callers missing it
  (`quickshell/Singletons/LiveStats.qml`, `quickshell/pages/GpuPage.qml`).
- **"Open in settings" from the Store lands on the page it promised.** The
  handoff starts the Hub and then IPC-calls `nav open <section>`, but the
  remembered-section restore is a Process: on a cold start its result arrived
  after the deep link and dragged the user back to whatever page they had open
  last, so the button looked like it did nothing. An explicit jump now latches
  and the restore stands down (`quickshell/Hub.qml`, `quickshell/shell.qml`).
- **Fastfetch can be reset to the default.** The page offered "Apply Installed
  Style" from the Store but no way back to the built-in readout; a "Reset to
  Default" action now rewrites config.jsonc from the default model
  (`backend/fastfetch.go`, `quickshell/pages/FastfetchPage.qml`).
- **The App Launcher settings page renders again.** `launcherRoot` fell back to
  `Qt.resolvedUrl`, which resolves to an unusable qrc path in the deployed Hub, so
  the launcher catalogue never loaded and the preview plus every style, palette,
  and motion control drew blank. It now reads the launcher the shell installs
  under `$XDG_CONFIG_HOME/quickshell/launcher` (`quickshell/pages/LauncherPage.qml`).
- **The tiling-layout preview animates again.** Windows -> Layout declares a
  `layoutdemo` row for the looping dwindle/master/scrolling diagram, but
  `SettingsSheet` had no renderer for that control, so it fell through to the
  text field and drew an empty card. It now renders as a full-width band: the
  `art/tiling-<layout>.gif` diagram beside the layout name and blurb, swapped
  live as the picker changes (`quickshell/SettingsSheet.qml`).
- **"Never ask" reaches its fix when the keyring is still encrypted.** `keyring
  init` records never-ask on a box whose keyring is password-protected and leaves
  the file intact, so the mode reads as chosen while every login still prompts.
  Picking the mode that was already selected returned early, which left the
  convert and start-fresh controls unreachable and the option looking dead. The
  Lockscreen page now opens that row as soon as it sees never-ask against an
  encrypted keyring, and picking never-ask again offers it too
  (`quickshell/pages/LockscreenPage.qml`).


### Fixed
- **Adaptive sync stopped switching itself back off.** `hyprctl` reports vrr as a
  bool of whether the link is doing adaptive sync right now, not the mode that
  was set, so On read back as Off whenever nothing was driving it and Fullscreen
  read back as Off outside fullscreen. The Displays page took that reading as the
  current value and saved it over the choice. The mode now comes from the last
  applied layout (`system/hardware/display/ryoku-monitor`).
- **SDR brightness reaches past 2x.** The stepper stopped at 2.0, which is a
  Ryoku limit and not a Hyprland one (it accepts well beyond that), so SDR
  content stayed dim in HDR on a bright panel with the control already at its
  end. The ladder now runs to 6.0, fine to 2.0 and coarser above
  (`quickshell/pages/DisplaysPage.qml`).

### Added
- **Bar Studio lists the Music widget.** The rail's music spectrum widget joins
  the catalogue picker as "Music" (`quickshell/barstudio/CatalogLabels.qml`).

### Fixed
- **Adding a widget to a rail turns that rail on.** The bottom and right rails
  ship off, so dropping a widget onto one in Bar Studio changed the config but
  left nothing on the desktop -- the add read as fully broken. Every add now
  enables the rail it lands on, so "I added a widget, show it" always holds; a
  rail is hidden again with its own Show-this-rail switch, after the fact
  (`quickshell/barstudio/BarStudioModel.js`).
- **Appearance's colour controls apply when you set them, and the live scheme
  regenerates again.** Three faults stacked. The mode and contrast knobs staged
  behind the shared Save, so setting them appeared to do nothing until you found
  the action bar; they now write straight through, as the scheme picker already
  did. `matugen set` unmarshalled the payload onto a zero struct, so every save
  from this page wrote `themeRyokuApps: false` and emptied the roster it does not
  show; it merges onto the stored config now, and the page sends only the two keys
  it owns. And the ALGORITHM picker could select `scheme-monochrome`, which drains
  the colour out of every wallpaper -- indistinguishable from live colours being
  broken -- so it is gone (`backend/matugen.go`, `quickshell/pages/AppearancePage.qml`).

### Added
- **Recording has a Save recordings to setting.** The output directory was the
  one recording knob no UI could reach: the recorder read it from the
  environment, the deck hardcoded it, and this page only described it. It is a
  key in recording.json now like every other setting on the page, and everything
  that writes or lists a recording resolves it. Empty keeps following your
  Videos folder (`quickshell/pages/RecordingPage.qml`).

### Changed
- **The Theme tab leads with colour generation, and the 57 named palettes sit in
  a drawer.** Mode and contrast are what the live scheme is made of, so they come
  first; the scheme section keeps the two dynamic picks and the palette in use
  visible and folds the rest behind ALL THEMES, instead of a six-row wall of
  swatches between the reader and everything below it
  (`quickshell/pages/AppearancePage.qml`).
- **The palette cache path is `~/.cache/ryoku/colors.json`, and the hub palette
  singleton is `Palette`.** `wallustCacheDir()` is renamed `ryokuCacheDir()` and
  points at `~/.cache/ryoku/`, the rotating-border blocks read `hypr-colors.lua`
  from there, and the hub's `Wallust` singleton (Profile plate and clock preview)
  is renamed `Palette`. The clock accent choice `wallust` is renamed `palette` to
  match. The retired wallust engine leaves no path or type name behind
  (`backend/schemes.go`, `backend/matugen.go`, `backend/rice.go`, `backend/hypr.go`,
  `quickshell/Singletons/`, `quickshell/ClockPreview.qml`, `quickshell/schema/WidgetsPage.js`).
- **Appearance > Theme now picks the colour scheme from the daemon's named
  catalog, the same settings seam the shell sidebar theme picker uses.** The old
  Follow / Light / Dark / Mono segmented control -- which drove the hub's own
  `theme.json` scheme through `ryoku-hub hypr scheme` -- is replaced by a
  swatch-card picker over `theme.theme`, written through the settings daemon
  (`Settings.patch`): Follow Wallpaper and the shipped Default as first-class
  cards, then the 57 named palettes each as their own surface, name and
  two-by-three swatch grid, so the Hub and the sidebar read and write one truth.
  A card applies instantly (like the sidebar): the daemon resolves the palette
  into `themePalette` and fans it into the shell and every app, so the scheme
  sits outside the page's staged Save -- the Material You (Matugen) engine and
  knobs and Theme Apps still ride Save. The card catalog is a generated preview
  projection of the daemon's theme table, cross-checked byte-for-byte against the
  sidebar's `MenuTheme.qml` (`pages/AppearancePage.qml`, `schema/ThemeCatalog.js`,
  `schema/AppearancePage.js`).
- **Bar Studio edits only the essentials that provably change the running
  desktop.** Pick an edge from the four rail tabs to put that rail on the bench;
  every edit lands on the running desktop as you make it and rides the Hub's Save
  and Revert. The frame controls are the draw toggle, opacity, band thickness and
  corner radius; each rail has its on/off and thickness; and each rail's three
  zones hold its widgets. Every zone is its own titled section with a numbered,
  reorderable list and a per-zone drawer that offers the widgets that fit the rail
  and are not already on it; the controls use a plain click handler so a tap
  always lands inside the page scroll, which the old compact reorder buttons lost.
  The widget-radius knob and the two-look style switch are gone (they had no live
  consumer, and `ryoku doctor` strips the dead keys); the band thickness and
  corner radius are wired to new keys the shell actually reads (`frameThickness`,
  `frameCorner`), replacing the inert `frameBorder`/`frameRadius`. The per-rail
  auto-hide choice is dropped too: a hover-hidden bar could not be brought back
  because the overlay input mask does not widen on hover, so every rail stays
  pinned. The bounded menus and the stash and system surfaces are still never
  dropped: every edit clones the whole `frameBars` object, so an untouched subtree
  always survives (`pages/BarStudioPage.qml`, `barstudio/ZoneEditor.qml`,
  `barstudio/BarStudioModel.js`, `barstudio/CatalogLabels.qml`,
  `barstudio/qmldir`, `Hub.qml`).
- **Ryoku Settings now describes the Atoll-only shell instead of the retired
  style catalogue. The Bar page keeps the two-look Atoll control, live bar
  geometry and preserved sidebar-content controls, and drops style, island and
  sidebar-opener settings that no longer have a runtime consumer. The Desktop
  Widgets page now edits the wallpaper clock only. The Ryoku theme preset and
  rice look allowlist use Atoll, so an old style cannot be reapplied through a
  preset or imported rice (`schema/BarPage.js`, `schema/WidgetsPage.js`,
  `pages/BarPage.qml`, `pages/WidgetsPage.qml`, `backend/rice.go`,
  `backend/schemes.go`).

### Fixed
- **Backdrop frost now says what it affects.** The launcher editor calls the
  control **Backdrop frost** and explains that it blurs the captured desktop
  seen through the result drawer; zero keeps the drawer solid
  (`quickshell/pages/LauncherPage.qml`).
- **The App Launcher preview now shows the launcher, at its true scale.** The
  old full-width mock only repeated the hero art, so it made the shutter look
  larger and structurally different from the real palette. The specimen now
  keeps the live 720 x 250 hero ratio, search line, scope keys and compact
  centered physical size. The page also exposes **Type settle** (120-700 ms),
  which controls when a completed typed-result deck is released
  (`quickshell/pages/LauncherPage.qml`, `schema/LauncherPage.js`).
- **The App Launcher editor and live launcher now share the same hero crop.**
  The page calls the image a hero instead of a home-card backdrop, keeps the
  image picker and direct drag-to-frame interaction, and renders through the
  same `Ryoku.Ui.HeroCrop` cover/focal-point math as the live shutter. Wide,
  portrait, fallback, and off-centre images therefore land in the launcher
  exactly where the saved preview put them
  (`quickshell/pages/LauncherPage.qml`, `Ryoku.Ui/HeroCrop.qml`).
- **Switching the engine back to Wallust actually reverts now.** Turning the
  Material You toggle off only re-fanned the Matugen colours still sitting in
  `colors.json`, so the desktop stayed on the M3 palette -- the switch looked
  like a no-op. It now re-derives: the change back to Wallust re-applies the
  current scheme (follow re-runs Wallust on the wallpaper, a fixed light/dark
  scheme reloads its palette), replacing the stale Matugen palette instead of
  re-fanning it. A same-engine change (per-app toggle) keeps the fast re-fan
  path (`backend/matugen.go`).
- **Wallust themes every app again (Nautilus, Discord, Steam, ghostty, ...),
  not just the shell.** The Material 3 app templates use M3 role names
  (`primary`, `surface`, `on_surface`, ...) that only exist under the Matugen
  engine; on Wallust the render carrier held base16 only, so the first
  unresolved role aborted the *whole* matugen render and every GTK/Qt app froze
  on its last theme -- most visibly Nautilus keeping a light background after a
  light Matugen theme. The carrier now maps base16 -> the M3 roles, so the
  templates resolve on Wallust too and the app suite re-themes with the
  wallpaper (`backend/matugen.go`).
- **Theme tab leads with Wallust; Matugen is an opt-in "advanced" section, and
  each app has a button to its template.** The Wallust/Matugen picker no longer
  sits at the top as a co-equal choice: Wallust (the default) drives the palette,
  and the Material You (Matugen) engine plus its algorithm, mode and tuning now
  live under a collapsed "MATERIAL YOU (ADVANCED)" toggle, so the Material 3 look
  reads as opt-in. In Theme Apps each app gained a folder button that opens its
  template under `~/.config/matugen/templates`. The folder-icon recolour also
  tints muted wallpapers instead of dropping to grey, so a low-saturation accent
  still reads as a colour (`pages/AppearancePage.qml`,
  `hyprland/scripts/ryoku-cmd-folders`).
- **Theme tab: palette changes go through Save instead of silent auto-apply.**
  The engine (Wallust / Matugen), scheme, Material 3 tuning, Ryoku interface and
  per-app toggles applied the instant you touched them and never lit the action
  bar, so the Save button stayed greyed and the edits felt lost -- unlike every
  other page in the Hub. They now stage into a draft that raises the shared Save
  (and Revert): pick freely, then commit in one click, and Revert or an unsaved
  quit drops the staged edits. Staging also stops the contrast slider re-running
  matugen on every drag frame (`Hub.qml` gains `pageDirty` + `savePage` /
  `revertPage`; `pages/AppearancePage.qml`).
- **Matugen (Material 3) is merge-ready: live wallpapers, real app theming, and
  the panel folded into Theme.** The Material 3 engine now samples a still frame
  from a live/video wallpaper before running matugen (it panicked on a `.webm`,
  silently aborting the whole apply -- shell, apps, and the folder recolour), and
  a scheme or per-app change now re-fans the palette live on the wallust engine
  too, not only matugen. The standalone Matugen tab is gone: its controls live
  under Appearance > Theme, engine-first (Wallust / Matugen), with the wallpaper
  gallery dropped for room and the app list trimmed to the templates that are
  actually toggleable plus a note that terminal, borders and Qt6 always follow and
  Discord, Telegram, OBS, Zed, Steam and Heroic need the theme picked inside the
  app once. The wallpaper->folder-colour post_hook the PR's older `config.toml`
  had dropped is restored (`backend/matugen.go`, `pages/AppearancePage.qml`).
- **Matugen: the visualiser, folder icons and window border follow the wallpaper
  even with Ryoku Interface set to Original.** Those three read
  `~/.cache/wallust/colors.json` directly (no `followWallpaper` gate), so writing
  the monochrome palette to that file when Ryoku Interface was Original dragged
  them mono too, though the toggle only promises to keep the Hub, pill and widgets
  mono. Matugen now always writes the wallpaper's Material 3 palette to
  `colors.json` and keeps the shell mono through `followWallpaper` alone, so on the
  Matugen engine those accents track the wallpaper on both settings while the
  chrome still honours the toggle (`backend/matugen.go`).
- **The theme scheme control shows the mode you are actually on.** The palette
  offers Follow, Light, Dark and now Mono; the fourth was missing, so a desktop
  on the Mono palette (the Ryoku default) lit no segment and the control read as
  if nothing was selected. Mono is now a first-class option, and its blurb no
  longer claims it tracks the wallpaper (`pages/AppearancePage.qml`).
- **Every page's section eyebrow matches the rail again.** Pages hard-code the
  "you are here" group above their title, and the task-oriented regroup had left
  fifteen of them stale: Input, GPU, Displays and Connections claimed SYSTEM
  while they live under Devices; Keybinds, Window Rules, App Overrides and Layer
  Rules pointed at the retired ADVANCED group instead of Apps & Keys; Recording,
  Dictation and Fastfetch were not Tools; and Autostart, Environment and
  Performance were not System. Their section register numbers were corrected too
  (`pages/*.qml`).
- **The Advanced settings switch stays where you left it.** It persisted through
  `ryoku-hub config set advanced`, but the config CLI never knew that key, so the
  write failed silently and every reopen came back with Advanced off, the deep
  knobs re-hidden. Added the key with a round-trip test (`backend/config.go`,
  `backend/config_test.go`).
- **Rices > Browse gains a Refresh button.** The community-store grid fetched its
  catalogue only once per Hub session (`showBrowse` pulled it only while empty),
  so a rice newly added to `ryoku-extras` never appeared without reopening the
  Hub, and the sole re-pull was the empty-state "Try again". A Refresh button now
  re-runs `ryoku-hub rice catalog` (already network-first with CDN-busting),
  matching the Add-ons store and Lockscreen (`pages/AppearancePage.qml`).
- **Matugen (fixed-scheme path): pre-create the template output dirs.**
  `backend/schemes.go` (`renderApps`) makes the output dirs before matugen runs so
  its "folder doesn't exist" warnings stay out of the log (matugen already
  self-creates them, and its errors were already surfaced here). GTK/Qt generation
  is intact -- verified live; the reported "no themes" failure is now diagnosable
  via the daemon's newly surfaced matugen errors (see ryoku/shell).
- **Settings nav rail: long translated category labels no longer collide with the
  kanji seal.** The Latin label in `Hub.qml` now elides within the space before the
  right-aligned kanji (Portuguese "Widgets da área de trabalho", "Substituições de
  aplicativos"); short labels are unchanged.
- **Language > Generate with AI now explains the key file.**
  `schema/ShellSettingsPage.js` states that Ryoku auto-creates
  `~/.config/ryoku/i18n-llm.json` on login and the user pastes an Anthropic/OpenAI
  key into it (button and file were wired but undocumented).

### Added
- **Shell settings are flagged in red in the rail.** Every rail section that
  configures the Ryoku shell rather than the Hyprland compositor now carries a
  small red tick at its inner edge, so the shell pages (Bar, Frame, Desktop,
  Widgets, App Launcher, Lockscreen, Appearance, Connections, Recording, and the
  rest) read apart from the compositor pages (Displays, Input, Cursor, Windows,
  Animations, Keybinds, Window Rules, App Overrides, Layer Rules, Autostart,
  Environment) at a glance (`Hub.qml`).
- **Updates moved to a top-right corner button with a live badge.** The Updates
  section left the rail for a compact English UPDATES chip pinned to the Hub's
  top-right corner, riding the empty top strip clear of each page's running-head
  marginalia: it opens the Updates page from anywhere and wears a red dot
  whenever the channel sits behind origin. The dot uses a new fixed `Tokens.alert` red
  that never follows the wallpaper, so an update always reads as an update even
  under a themed palette; the `Updates` singleton self-checks on load and on the
  configured cadence, so the badge is live. The write ledger drops below the
  button on the pages that show it (`Hub.qml`, `Ryoku.Ui` `Tokens.alert`).
- **The Advanced switch curates the rail, and moves to its foot.** It used to
  only reveal the deep knobs buried inside a few pages -- an effect you had to
  already be on the right page to notice -- so the switch read as inert. Now
  Advanced off also trims the sidebar to the everyday sections (Profile,
  Displays, Connections, Input, Windows, Appearance, Bar, Desktop, Lockscreen,
  App Launcher, Keybinds, Store, Installed), folding the power-user
  ones (Cursor, GPU, Frame, Widgets, Animations, the per-window/layer rules and
  App Overrides, every Tool, Performance/Autostart/Environment and Rashin) away
  until it is on. Whole all-advanced groups (Tools) collapse header and all, the
  open section always stays listed so a toggle never strands you, and search
  still reaches everything. The switch itself leaves the top of the rail for its
  foot, seated below the barcode plate as persistent chrome (`Hub.qml`).
- **Displays page: live drag, no cursor-trapping gaps, and a main display.** The
  arrangement canvas now moves each display tile live under the cursor (it only
  jumped to the drop point before). Dropping a display always snaps it flush to a
  neighbour, and a layout opened with a gap is tidied at once -- Hyprland cannot
  move the cursor across a gap, so a separated layout stranded a screen. A new
  "Set as main" control (and a MAIN tile badge) puts a display at the global
  origin, Hyprland's primary / cursor-home corner. The contiguity and main
  geometry live in a unit-tested `pages/lib/arrange.js` (`pages/DisplaysPage.qml`,
  `pages/lib/arrange.test.mjs`, `schema/DisplaysPage.js`).
- **The `dyad` dual-edge bar is selectable from Settings, and Jules3182 is
  credited.** The bar-style gallery gains `dyad` (Jules3182's dual-edge
  floating-island bar) with its own "Dyad look" toggle -- faithful dark capsules
  or Ryoku-native grainy paper chips -- and the Credits page lists Jules3182's
  dotfiles beside the other bar sources (`schema/ShellSettingsPage.js`, `Hub.qml`,
  `pages/CreditsPage.qml`).
- **Multi-language UI with self-maintaining translations.** Ryoku surfaces read
  through one `I18n` singleton (`Ryoku.Ui`): `I18n.tr("English")` returns the
  current language or the English key as a fallback, so a partly-translated UI is
  never broken. Language comes from `~/.config/ryoku/i18n.json` (default `auto`,
  which follows the OS locale) and switching it retranslates every open surface
  live. Wrapping the schema renderer (`SettingsSheet`) translates every settings
  page's labels and descriptions at once; the GPU page is wrapped too. Translation
  files are generated, never hand-edited: `ryoku/ui/i18n-sync.py` extracts English
  and machine-translates only the strings each language is missing (keyless, so it
  runs in CI), with `overrides/<lang>.json` preserving human fixes; a workflow
  regenerates and commits them on every update. First languages: Spanish, French,
  Portuguese, and Brazilian Portuguese.
- **The Lockscreen page gains an "At sign-in" keyring section.** A compact
  hairline card above the skin gallery, in the page's own bespoke language: a
  three-mode chip row (Unlock at sign-in / Never ask / Ask each time) over a live
  status line read from `ryoku keyring status --json` (keyring format, the
  daemon, and the caveats -- an encrypted keyring that only unlocks if its
  password is your login password, the autologin conflict). Picking a mode runs
  `ryoku keyring set <mode>` (pkexec pops polkit for the root PAM half, the same
  UX as applying a skin). When a mode is blocked by an encrypted keyring, an
  inline password field converts it (`--convert --password-stdin`, the secret
  fed through stdin, never argv) or "Start fresh" resets it after a confirm. New
  schema search entries surface it under keyring, secrets, passwords, unlock, and
  sign-in (`pages/LockscreenPage.qml`, `schema/LockscreenPage.js`).
- **The Displays page gains per-monitor colour management, including HDR.** Each
  display gets a COLOUR control (sRGB / Wide / HDR) beside Adaptive sync; picking
  HDR reveals an SDR brightness stepper (1.0x-2.0x) that lifts SDR content into
  the HDR range. The choice maps to Hyprland's `cm` (with 10-bit depth on Wide
  and HDR) and rides Apply, the persisted layout and named profiles like every
  other per-monitor setting. A panel that cannot do HDR has the compositor
  resolve it back to sRGB, so the page reflects that honestly on the next read
  (`pages/DisplaysPage.qml`, `schema/DisplaysPage.js`).
- **A "Theme apps" toggle extends the palette past the shell into GTK / GUI
  apps.** The Appearance page's Theme tab, under the palette scheme, gains a
  switch (`ryoku-hub hypr theme-apps`) that decides whether Files, text editors
  and other GTK / libadwaita apps recolour to the wallpaper or the locked
  scheme, or stay stock. On renders the GTK stylesheets through matugen; off
  blanks them so apps fall back to Adwaita. The shell, terminal, borders and Qt
  always track the palette. A rice now carries the choice (`color.themeApps`),
  so a shared full-system look reaches (or spares) the recipient's apps the same
  way it did the author's, and the Rices tab lists the GTK apps it touches
  (`schemes.go`, `hypr.go`, `rice.go`, `pages/AppearancePage.qml`).
- **Performance ships cheap on RAM by default, and RyoLayer gets an on/off on the
  Shell page.** The Performance page's memory unloads (launcher, overview,
  visualiser, covered desktop widgets) now default ON, so a fresh desktop frees
  every idle surface, and it adds an "Unload the widget board" toggle for
  RyoLayer. The Shell page's DESKTOP tab gains an "Enable widget board" switch
  that turns RyoLayer (the Super+G overlay) on or off entirely
  (`pages/PerformancePage.qml`, `schema/PerformancePage.js`,
  `schema/ShellSettingsPage.js`, `Hub.qml`).
- **The GPU page gains live, per-session tuning, and a full beta-18 rework.** It
  now explains itself (plain-language purpose plus a live status line) and, below
  the render-mode selector, a TUNING section that probes the machine
  (`ryoku-hub gpu tune caps`) and shows only the knobs that hardware actually
  exposes: NVIDIA power limit (where the driver still allows it) and persistence,
  AMD performance level and power cap, and Intel frequency. (The ACPI thermal
  profile started here too, and moved to the CPU power profiles above once it
  became clear ppd rewrites it on every switch.) Overclock, undervolt,
  clock-lock and manual fan sit
  behind an Advanced disclosure with a bone-plate warning. Everything is runtime
  sysfs / nvidia-smi state applied through one pkexec batch and gone on reboot,
  so a reboot (or `gpu tune reset`) is the whole backup. Named presets (Quiet /
  Balanced / Performance plus your own) persist to
  `~/.config/ryoku/gpu-presets.json`; built-ins are symbolic and skip any knob a
  box lacks. The specimen is rebuilt as a Ticks-framed instrument plate under the
  描画 watermark, no bespoke card (`GpuPage.qml`, `gputune.go`, `gpupreset.go`).

### Changed
- **The DESKTOP section is rebuilt around objects, so each thing has one home.**
  Window settings were scattered across Appearance (Windows/Effects/Borders
  tabs), the Shell page, and Animations; now every window setting lives on one
  **Windows** page with clean tabs (Layout, Look, Borders, Motion). The old
  catch-all Shell page split into three object pages that match how you think
  about the desktop: **Bar** (the panel, clusters, island, sidebars), **Frame**
  (shape, surface, shadow, notifications) and **Desktop** (brand, weather, the
  visualiser). The pointer left Appearance for its own **Cursor** page under
  Devices, next to Input, its theme catalogue intact. Appearance is trimmed to
  what it is really about (theme, comfort, rices), and the sheet machinery its
  moved tabs no longer needed is gone (199 lines). The rail is reordered so
  related pages sit together and "Desktop Widgets" reads as "Widgets" beside its
  Desktop sibling (`Hub.qml`, `pages/WindowsPage.qml`, `pages/BarPage.qml`,
  `pages/FramePage.qml`, `pages/DesktopPage.qml`, `pages/CursorPage.qml`,
  `pages/AppearancePage.qml`).
- **Progressive disclosure: one Advanced switch calms every settings page.** A
  global toggle in the rail hides the deep, rarely-touched knobs behind it: blur
  and shadow sub-tuning, dwindle and master internals, the visualiser's spectrum
  and motion, per-style bar variants, frame grain and edge melt. The default view
  shows the settings you actually reach for; search still finds a hidden knob, and
  flipping the switch reveals them all in place (`SchemaPage.qml`,
  `SettingsSheet.qml`, `Hub.qml`, and the page schemas).
- **Ryoku Settings reorganized around how you look for a setting, not how it is
  implemented.** The rail is regrouped into task-oriented sections -- OVERVIEW,
  DEVICES (displays, connections, input, GPU), DESKTOP (appearance, shell,
  animations, lockscreen, launcher, widgets), APPS & KEYS (keybinds + window /
  app / layer rules), TOOLS (recording, dictation, fastfetch), SYSTEM
  (performance, autostart, environment, updates) and ADD-ONS (store, installed,
  rashin) -- so recording/dictation/fastfetch read as tools, performance and the
  agent OS leave the old ADVANCED catch-all, and the group holding the open
  section lifts up the ink ramp as a quiet monochrome "you are here" (`Hub.qml`).
- **Global search reaches every page, the words people actually type, and whole
  phrases.** Each section carries a keyword set, so `wifi` / `bluetooth` /
  `hotspot` find Connections, `agent` finds Rashin, `plugin` finds the Store, and
  synonyms the labels avoid (`transparency`->opacity, `startup`->autostart,
  `screensaver`->lockscreen, `visualizer`) resolve. Multi-word queries no longer
  cliff to nothing when one word is out of vocabulary -- scoring is tolerant,
  summing the words that match and scaling by coverage, so `dark mode`, `second
  monitor` and `turn off blur` land their page instead of blanking. A setting
  also matches its option values (`h264`, `dwindle`, `dark`, `fahrenheit`); tab
  names are searchable; engineering-only surface rows (action buttons,
  dynamic-title notes) no longer pollute results; and a page whose keywords own
  the queried word floats above a stray control that merely mentions it, so a
  bare `blur` / `cursor` / `battery` lands the section, not a decoy (`Hub.qml`).
- **Appearance is re-tabbed by task: the 73-setting Look tab became Windows +
  Effects, and the Wallpaper tab is reframed as Theme.** The old Look wall (window
  shape, tiling, gaps, behaviour, blur, shadows, glow, glass, opacity, motion) is
  now **Windows** (shape, tiling, gaps, behaviour) and **Effects** (the visual
  layers). The former Wallpaper tab -- which already led with the light/dark/follow
  colour scheme and Apply-Ryoku-theme above the wallpaper gallery -- is now named
  **Theme**, since choosing a scheme or wallpaper is how you theme the desktop, so
  `dark mode` / `theme` / `accent` land an obvious tab instead of hiding under
  "Wallpaper". Seven tabs, sized to clear the write-ledger column
  (`schema/AppearancePage.js`, `pages/AppearancePage.qml`).
- **The Installed and Updates pages fill their dead space with a poster.** A
  short plugin list or an up-to-date channel used to leave a large empty column;
  each now closes on a `Decor` specimen (ink-only, no control) that gives the
  section its face, matching the rest of the Hub (`pages/AddonsPage.qml`,
  `pages/UpdatesPage.qml`).
- **Shell settings show only the options the active bar style actually uses.**
  Beyond the Style gallery, each bar style now exposes just the settings its bar
  reads: `washi` shows only its Washi Look, `delos` its island modules / edge /
  radius, the band skins (`noctalia` / `caelestia` / `aegis` / `stele`) the
  module layout, `atoll` only position and thickness, and so on, so a style never
  lists a knob that does nothing for it (e.g. atoll no longer shows the washi or
  island settings). A schema row carries a `styles` list and the sheet hides it
  while the drafted `barStyle` is not in it, live as you switch styles in the
  gallery (`schema/ShellSettingsPage.js`, `SettingsSheet.qml`, `SchemaPage.qml`,
  `pages/ShellPage.qml`).
- **Ryoku Settings writes its generated Hyprland Lua into the `user_edits`
  overlay.** `settings.lua` and `rebinds.lua` are authored under
  `~/.config/ryoku/user_edits/hypr` (the source that survives updates) and
  reflected into the live `~/.config/hypr`, so a Save still hot-reloads at once
  (`backend/hypr.go`).
- **One Keybinds page for every shortcut: Apps, System, Custom.** Default Apps is
  folded in. **Apps** picks what each launcher key opens (browser, terminal,
  editor, files, notes) -- installed apps as chips, a filterable catalogue of
  every installed app (an executable cheatsheet), or any typed command -- and
  rebinds that key right beside it. **System** rebinds the built-in shortcuts
  (Close, Fullscreen, focus, workspaces). **Custom** layers your own, now with the
  same app picker on Run-command rows so you never need to know an executable
  name. App choices launch through the `ryoku-app` resolver (applied on the next
  press, no reload; $BROWSER/$TERMINAL exported for the CLI and xdg-open). A key
  change is a pure remap through the generated `rebinds.lua` that binds.lua's K()
  consults, so shipped and custom binds never double-fire and overlaps are named
  as you go; rebinds reset per row or all at once. Adds a shared filterable
  `AppPicker`; removes the standalone Default Apps page and its nav entry
  (`pages/KeybindsPage.qml`, `ui/AppPicker.qml`, `Hub.qml`, `backend/apps.go`,
  `backend/keybinds.go`, `hyprland/scripts/ryoku-app`, `hyprland/modules/binds.lua`).
- **Keybinds you can record by pressing them, with named conflicts.** The custom
  editor no longer makes you type "SUPER + J" by hand: every row has a record
  button (and the section's + records a brand-new bind in one click) that
  captures the next combo you press. Even shipped chords like SUPER + Q are
  caught safely, because recording first enters a do-nothing Hyprland submap
  where only its own binds fire, so the combo reaches the Hub instead of closing
  it (Esc, a timeout, or a click outside cancels). A captured bind that shadows a
  shipped one now names it ("Shadows shipped: Close active window") instead of a
  bare "shipped", and Clear all became Restore defaults. Adds the submap module
  `hyprland/modules/record.lua` (`pages/KeybindsPage.qml`, `hyprland/hyprland.lua`).
- **The Shell page's Desktop tab picks images and locations instead of typing
  paths and city guesses.** The brand Logo image was a raw path field; it is now
  an image control: a live thumbnail of the current mark, a Choose button that
  opens a file browser, and Clear (falls back to the text glyph). The weather
  Location was a free-text guess Open-Meteo might or might not geocode; it is now
  a live-autocomplete field: as you type, the same keyless Open-Meteo geocoder
  the weather widgets resolve with suggests real places as "City / Region /
  Country", and picking one disambiguates (Tokyo, Japan vs Tokyo Hill, Texas)
  and records the resolver cache (`~/.local/state/ryoku/weather-loc.json`) so the
  pill, launcher and desktop widget all land on exactly that place instead of
  re-geocoding. Typing freely still works; empty still locates by IP. Two
  reusable schema control types back this (`image` and `location` in
  `SettingsSheet.qml`), usable by any page (`schema/ShellSettingsPage.js`,
  `SchemaPage.qml`).
- **The file/image picker is one shared component now.** The monochrome
  image/folder browser was copied per page; it is promoted to `Ryoku.Ui.PickFile`
  and the Appearance page (border image, rice wallpaper, rice export/import) uses
  the shared one, so the Desktop tab's image picker and every existing picker are
  the same widget (`ryoku/ui/PickFile.qml`, `pages/AppearancePage.qml`).
- **Rices capture the whole desktop now, and their previews tell the truth.**
  A rice snapshots three more look stores -- desktop widgets (clock and
  calendar), the audio visualiser, and the desktop decors, whose pictures are
  bundled into the rice (`rice://` assets) and land under
  `~/.config/ryoku/rice-assets/<slug>/` on apply, so a shared decor never
  points at a file that exists only on the author's disk. The launcher look
  gained its card knobs (`bgBlur`, `radius`, greeting and weather toggles),
  the shell look carries `frameEnabled`, and the brand (name + mark, with the
  mark image bundled) travels as a new opt-in layer routed to `brand.json`.
  Every save now writes `preview.png` from the wallpaper as it stands at that
  moment: a still is scaled down, a live (video) wall contributes the frame
  the palette is tuned to (the wallust offset), so the tile and detail show
  the wall of when it was saved -- an mp4 is never handed to an `<Image>`
  again (a live-wall rice previously drew a broken tile). Live walls are
  captured as the actual clip, badge `LIVE` on the tile and detail, and apply
  routes them into `~/Pictures/livewalls/` so Super+W keeps cycling them.
  `.previous`/`.baseline` snapshots grew to all eight stores, so Restore
  original reverts widgets, visualiser, decors and brand too
  (`backend/rice.go`, `pages/AppearancePage.qml`, `schema/RicesPage.js`).
- **Applying a rice is a choice, not a package deal.** ALSO SETS is now a row
  of toggles (KDE's global-theme partial apply): every behaviour bundle the
  rice carries -- keybinds, input, window rules, layer rules, per-app
  overrides, autostart, environment, brand -- applies by default and taps off
  individually, so a recipient can take the look and leave the keybinds
  (`pages/AppearancePage.qml`).
- **Border colours live with the scheme that governs them, and a colour is a
  swatch now, not a hex string.** The active/inactive window-frame colours moved
  out of Borders and under the Theme tab's colour scheme (Follow / Light /
  Dark), so the one decision -- follow the wallpaper or use fixed colours -- and
  the colours it controls sit in one place instead of split across two tabs. A
  new `ColorField` renders a live swatch with a click-to-open picker beside the
  hex, used wherever a colour was a bare hex field (border, shadow, glow, glass,
  OSD, fastfetch accent), so a colour reads as a colour rather than a code
  (`ColorField.qml`, `SettingsSheet.qml`, `pages/AppearancePage.qml`,
  `schema/AppearancePage.js`).

### Added
- **The capture card shows its coverage before you name the rice.** A
  `ryoku-hub rice preflight` readout lists what the save will carry: the
  wallpaper kind (live video or still), the decor count, widgets and
  visualiser, the colour mode, and the non-empty behaviour layers -- so
  "everything travels" is visible, not asserted (`backend/rice.go`,
  `pages/AppearancePage.qml`).
- **Import closes the sharing loop.** `ryoku-hub rice import <folder>` (and
  the IMPORT button beside Save) installs an exported rice folder as a local
  rice, de-duping the slug and skipping the export's reading matter, so a
  rice folder someone sends you is one pick away from applying
  (`backend/rice.go`, `pages/AppearancePage.qml`).

### Fixed
- **The colour picker is Ryoku's own paper-and-ink surface, not a grey web
  dialog.** Clicking a colour swatch opened the platform `ColorDialog`, which
  ignored the theme. It now opens an in-app picker on the bar's own black surface:
  a saturation/value field, a hue rail, a live swatch and a mono hex field, all
  drawn from `Tokens` (`ColorField.qml`).
- **A colour setting no longer prints its hex on top of its own control.** The
  SURFACE colour cells reserved no footer for the swatch and still showed the raw
  hex as the cell value, so the `ColorField` overlapped the cell content and
  spilled into the gap between cards. Colour cells now reserve the control footer
  and blank the redundant value, like the picker and image cells
  (`SettingsSheet.qml`).
- **Text settings save the value you typed, not the one before it.** A text
  field (the desktop brand name, the mark glyph) committed its edit only on
  focus loss, but clicking Save never blurs the field, so the typed value was
  dropped and the setting "would not save". Fields now commit as you type, so
  Save always writes what is on screen (`SettingsSheet.qml`).
- **The Fastfetch preview shows the emblem at its real size, and an Auto fit
  sizes it undistorted.** The readout preview drew the emblem as a fixed 84x84
  square, so changing Width, Height or Pad moved nothing -- the preview never
  matched the terminal. The emblem is now measured in the readout's own
  character cells (a Width x Height box, shifted right by Pad), and the whole
  readout scales to fit the card, so it is a true specimen: adjusting the size
  resizes it exactly as fastfetch lays it out. A new Auto fit button holds the
  width and sets the height to the art's own aspect against the terminal's cell
  ratio, so a picked image renders square instead of stretched
  (`pages/FastfetchPage.qml`).
- **Bar style previews look like the bars.** The Shell page's bar STYLE
  gallery drew abstract shapes that did not resemble the skins they name. Each
  tile now paints a faithful mini-bar in the skin's own treatment: noctalia's
  dot workspaces and clock pill, caelestia's numbered cell strip in one
  container pill, aegis's flat modules with an accent underline, stele's
  bracket cells, the three rounded islands of triptych and the single floating
  one of delos, nacre's islands under a hairline top edge, and inir, aurora and
  angel as flat solid, glass and heavy-base panels. Drawn once in
  `ui/Singletons/Silhouette.qml`, so the gallery tile and the ryowalls mock
  desktop cannot disagree with the real bar.
- **The Displays scale stepper steps through real scales now.** It stepped the
  percentage by 25 from whatever the compositor last reported, so on most
  panels a single press requested a scale Hyprland cannot hold (1.60 + a step =
  1.85, a clean divisor of nothing common): the compositor refused it, drew the
  "Invalid scale" overlay, substituted a neighbour, and the read-back looked
  like arbitrary numbers -- worst on low-res screens, whose valid scales are
  sparse. The stepper now walks the selected mode's ladder of Hyprland-valid
  scales (`scaleLadders` from `ryoku-monitor list`: the same 1/120
  whole-logical-pixel rule the compositor enforces, floored at a 640x360
  logical desktop, so 720p offers 0.5x through 2x in 13 steps), a resolution
  change re-snaps the staged scale to the new mode's ladder, and Apply reloads
  the live list afterwards so the action bar reports what the compositor
  actually accepted instead of assuming the request stuck
  (`pages/DisplaysPage.qml`).
- **Ryoku Settings fits a 720p screen.** The window rule floats it at 1360x880
  and the window pinned a 1280x820 minimum, so on anything smaller (a 720p
  panel, or a scaled low-res one) the bottom action bar -- Apply itself -- and
  the right-hand controls sat off screen. The window now clamps its maximum
  size (and its minimum with it) to the screen it is on; Hyprland sizes the
  rule into the client's hint and centres the clamped result in the usable
  area, while roomy screens keep the exact previous size (`shell.qml`).
- **Wide segmented controls no longer swallow their own label.** A segmented
  control with three or more options sat inline beside its label, so on a
  narrow card the label, value and description clamped to zero width and
  vanished, leaving the buttons alone in an empty card (worst on small
  screens). Any segmented with three or more options now drops to its own
  full-width band under the text, so the label always has room whatever the
  screen size (`SettingsSheet.qml`, `pages/AppearancePage.qml`).

### Changed
- **Fastfetch emblem is a gallery now, not a file hunt.** Adding your own art
  meant flipping the emblem to Image, finding a small Choose Image button, and
  walking a file dialog, with the art sized in cryptic character columns. The
  emblem is a visual picker now: a wall of ready art you click to set (the
  Ryoku brand marks and the shipped ryodecors, drawn as real thumbnails) plus
  a Your image tile that browses or takes a dropped file. The chosen emblem
  lights up in the wall and the readout preview updates live; ready art sets
  its source directly while your own file is imported and copied as before
  (`pages/FastfetchPage.qml`).
- **Appearance exposes the rest of Hyprland's look, and the layout engines.**
  The Look tab gains the decoration knobs it was missing (fullscreen opacity,
  dim for special and modal windows, dim-around, border-inside-window, the
  full blur set of contrast, brightness, special, popups, ignore-opacity,
  optimizations and vibrancy-darkness, plus sharp and scaled shadows) and the
  general ones (border grab area, resize cursor on border, resize corner,
  no-focus-fallback, workspace gaps). Dwindle and Master each get their own
  group, shown only while that layout is active, so their split, ratio, mfact,
  orientation and new-window knobs are finally reachable. Image-border sizes
  and insets, the glass tint, brightness and theme, and cursor shake-magnify
  are surfaced too. Every knob previews live and persists on Save
  (`backend/hypr.go`, `schema/AppearancePage.js`).
- **Shell exposes the island's dock edge.** The persistent dock already reads
  which screen edge it sits on, but the Shell page never offered it; it now
  sits in the bar's Island group as a four-way pick (top, bottom, left,
  right). The retired pill-era geometry keys stay out (the doctor wipes them),
  so no dead control is added (`schema/ShellSettingsPage.js`).
- **Appearance rebuilt to the register, overlaps gone.** The page opened on
  Rices behind a bare eyebrow with hardcoded font sizes, and three rows
  collided: the wallpaper blurb ran under SHUFFLE, the rice-capture name field
  under SAVE/CANCEL, and long rice names and change-summaries overflowed the
  detail header. It now leads on Look, wears the same register header as the
  schema pages (力 eyebrow with rule, marks and hairline leader, Fraunces
  title, blurb), splits the old SHAPE into SHAPE + TILING, and every font size
  is a `Tokens` value. The colliding rows clamp their width (`Math.max(0, ...)`)
  and long text elides, so nothing overlaps. The inline sheet stays (it carries
  the colour swatches and tiling demo the shared sheet cannot); every setting
  key and its wiring are untouched (`pages/AppearancePage.qml`,
  `schema/AppearancePage.js`).
- **Shell settings regrouped into six coherent tabs.** The global tab crammed
  fifteen unrelated settings, the visualiser spread seventeen across eight thin
  groups, and two sidebar groups carried bullet-char names. The desktop's brand
  and weather now sit in their own Desktop tab; global keeps only the shell-wide
  look (surface, roundness, shadow, text); the visualiser collapses to three
  groups (Style, Spectrum, Motion) led by its master toggle; and the sidebar
  groups read plainly. All 53 settings are preserved -- only tab, group and
  order changed (`schema/ShellSettingsPage.js`).
- **Profile reborn as a gothic system poster -- a live scan of the operator.**
  The Greek Lady Justice marble is retired; the plate is now a post-punk
  brutalist poster in the reference register. A cracked marble profile bust,
  fal-generated then baked to a high-contrast bone xerox (Bayer stipple,
  bone-on-transparent), bleeds across the black; the identity is set monumental
  in Fraunces over a huge 顔 watermark; the machine's vitals read as
  line-and-stat callouts pinned to the face like a body scan -- the CPU and GPU
  cores with temperatures, memory, network, and a fracture reading the beta
  version -- each a big live figure on a thin leader to the point it measures; a
  film-grain tooth and the audio-wave signal gif sit over it. Driven by a new `LiveStats` singleton
  that polls `/proc`, `sensors` and `nvidia-smi` every 1.5s while the plate is on
  screen and writes nothing. The Profile section is also wired into the hub nav
  (it was a nav entry with no page) (`pages/ProfilePage.qml`, `Hub.qml`;
  `Singletons/LiveStats.qml`, `art/profile-hero.png`, `art/grain.png`, new;
  `art/marble-justice.png` retired).
- **Decor picks apply live -- on Save and on "Next image", no restart.** A local
  decor edit (pick from the gallery + Save, "Next image", "Shuffle", reframe)
  persisted at once, but `DecorStore`'s own file-watch then re-broadcast and a
  stale re-read reverted the value just set: the box snapped back to the old art,
  so a pick only "took" after reopening the app and "Next image" needed two
  clicks to advance. `syncFromStore` now holds a short guard after any local write
  so it does not clobber the edit; external changes still land once the window
  passes. The editor's on-close reload also runs deferred (`Qt.callLater`) so the
  picked art repaints once the modal is gone, and shared `Cell.qml` clamps its
  text column against a negative width so a narrow cell no longer clips
  (`ui/Decor.qml`, `ui/Cell.qml`).
- **Decor art caches, so a section with decors stops glitching on select.** The
  decor image loaded with `cache: false`, so every reopen of a page with decors
  (Input has six, several of them large custom stills) re-decoded each one from
  disk -- a visible pop as the art loaded in. It now caches (`cache: true`): a
  decor's art is decoded once and reused across reopens, so the section paints
  from cache instead of re-reading the files (`ui/Decor.qml`).
- **Performance rebuilt as a two-column plate with a hawk specimen.** The ten
  tweaks sat in a 3-per-row grid that orphaned a cell in EYE CANDY and MEMORY
  (two-thirds of each second row dead) and left IDLE short, with no art at all.
  They now flow two-per-row in a left column, even rows, no orphans, beside a
  specimen rail: 疾風 ("swift as the wind"), a hawk graded to the bone duotone,
  the machine at peak performance. fal-generated, graded by hand
  (`pages/PerformancePage.qml`; `Ryoku.Ui` `Placard`;
  `ryoku/assets/ryodecors/hawk.png`, new).
- **Credits sheds the Greek marble for a bone-duotone roots tree.** The kansha
  poster carried a warm Three Graces statue (desaturated to grey at runtime), a
  Greek-noir holdover that clashed with the space-bone-grotesk rewrite. It is now
  an ancient tree, its roots gripping the black, fal-generated and graded by hand
  to the bone duotone (no marble, no colour), under a Fraunces-italic deck ("the
  roots we grow from"), a rotated poster spine, and the editorial gratitude
  ledger. Pure bone on black (`pages/CreditsPage.qml`; `art/roots.png`, new;
  `art/three-graces.png` retired).
- **Rashin wears Hermes's own face.** Advanced > Rashin is a key feature with room
  to grow, so it drops the Hub's chrome and wears the identity of the Rashin/Hermes
  dashboard it fronts (`127.0.0.1:3600`): the warm bone-on-black poster palette and
  Archivo Black + JetBrains Mono type mirrored from the dashboard's `base.css`. A
  full-bleed samurai hero banner opens it, then the live **model Hermes runs on**
  (e.g. `gpt-5.5`, via `openai-codex`, Hermes `v0.18.0`, read from `ryoku-rashin
  status`), a **FUNCTIONS** poster index of what Rashin does (vault, memory, skills,
  agents, chat, code -- with live vault/agent counts), a **TRY** list of example
  commands (`hermes gateway`, `hermes model`, `prowl-agent overview`, ...), and the
  master switch, one-click Hermes setup and dashboard link. Backend: `HermesInfo`
  (`status --json`) now carries the chosen `provider`/`model`. Archivo Black ships
  as a bundled font converted from the dashboard woff2, and the hero rides the
  `ryodecors` art path; the earlier pass's `ryoneedle`/`ryocompass` loops remain as
  `ryodecors` gallery art (`pages/RashinPage.qml`, `fonts/archivo-black.ttf`,
  `rashin/backend/hermes.go`, `ryoku/assets/ryodecors/rashin-hero.png`).
- **Animations, reorganized feel-first with a live motion preview.** The page
  led with a raw cubic-bezier editor and a per-leaf Hyprland override table, so it
  read as advanced. It now opens with named feels (Linear, Gentle, Smooth,
  Snappy, Bouncy) that reshape the curve in one tap, a live preview that slides a
  window along the selected curve so the easing is felt (feedback on change and
  tap, never a perpetual loop), the bezier kept as fine-tune, and the per-leaf
  table moved under an ADVANCED heading with a plain note. A bouncing-ball decor
  (滑らか, smooth) fills the section, drawn by a new deterministic
  `bin/art/ryobounce` and baked by `ryodither`; the loop joins the `ryodecors`
  shuffle gallery (`Ryoku.Ui` `Decor`; `ryoku/assets/ryodecors/bounce.gif`, new;
  `pages/AnimationsPage.qml`).
- **Desktop Widgets' live preview is a pinned side column, not a half-page mock.**
  The preview was a 300px full-width wallpaper mock that sat near-empty and placed
  its widgets by a broken centre-scaled anchor (a "top-left" clock floated
  mid-box), shoving the settings below the fold. It's now a pinned right-hand
  column of three live specimen cards -- clock, calendar, weather -- each
  rendering the real widget scaled to fit, dimmed under a struck header when off,
  with a 3x3 corner map marking where it sits; the settings sheet reflows to the
  left and scrolls full-height (`pages/WidgetsPage.qml`).
- **The Lockscreen section shows the whole qylock catalogue, cached.** It read
  only the installed skins (two), so the 38-design upstream set never appeared; it
  now pulls the live `ryoku-hub lock catalog`. Preview gifs cache locally on first
  open (`ryoku-hub lock cache`, warmed in the background) and refresh over time,
  so the grid stops re-streaming from GitHub on every scroll and survives the
  unauthenticated API rate limit -- the upstream tree is cached too, with a stale
  fallback so a rate-limited fetch never collapses the list to the two vendored
  skins. Picking a catalogue skin downloads and installs it (INSTALL + size hint,
  an Installing state); the full-screen Preview is gated to installed skins. The
  Refresh button pulls a fresh tree behind a spinner with a "+N new designs" /
  "Up to date" cue, finishing fast when nothing is new (`pages/LockscreenPage.qml`,
  `backend/lock.go`, `backend/lockcatalog.go`).
- **The Tiling layout picker shows what each layout does.** Under the dwindle /
  master / scrolling picker (Appearance > Look) a looping diagram plays the
  drafted layout -- windows binary-splitting smaller, a master frame beside a
  stack, or a panning column strip -- and swaps live as you click, before Save
  (it reads the live hypr draft). Bone-on-transparent line art matching the
  sheet, baked by `bin/art/tiling-demos` (`pages/AppearancePage.qml`,
  `schema/AppearancePage.js`; new `quickshell/art/tiling-{dwindle,master,scrolling}.gif`).
- **Decor and Placard art ships as user files in `~/Pictures/ryodecors`.** The
  baked noir set (the statues and moon, the Muybridge/phenakistoscope/earth/
  cradle gifs) and the specimen posters (katana, camera) moved out of the
  `Ryoku.Ui` module into `ryoku/assets/ryodecors`, laid beside `Wallpapers` and
  `livewalls` where a user can see and swap them. The installer seeds them,
  `ryoku-desktop` ships them to `/usr/share/ryoku/ryodecors`, and `ryoku doctor`
  tops up whatever a release adds -- so existing installs receive them on update,
  not just fresh ones. `Decor`/`Placard` resolve through a new `Ryoku.Ui`
  `Ryodecors` singleton; the editor gallery and custom picks are unchanged. Bake
  new art to match with `bin/art/ryodither` (`Ryoku.Ui`
  `Decor.qml`/`Placard.qml`/`Ryodecors.qml`).
- **Connections fills its dead right column with a katana specimen poster.**
  Below the 接続 hero card a slim right-hand bookmark carries a noir-baked
  katana (from the reference pin, mapped onto the ink ramp), a JP title, a
  chapter numeral, a quote, a barcode and a 断 seal -- ink only, no accent,
  shared across every subtab. The lists are held to its left edge so nothing
  overlaps, and it hides when the window is too narrow to spare a slim column
  (`Ryoku.Ui` `Placard`, new; `ryoku/assets/ryodecors/katana.png`, new;
  `pages/ConnectionsPage.qml`).
- **GPU fills its landscape foot with a real-time-render specimen.** Below the
  hardware card and the passthrough dossier, a full-width band carries a shaded
  torus knot -- a stand-in for the desktop's own render -- baked to the house
  dither and cover-filled so it fills the frame edge to edge, beside a 描画
  title, a 三次元 sub, a tate phrase, a caption, an instrument readout
  (SHADING/GEOMETRY/SURFACES/REFRESH), a barcode and a 描 seal. Drawn by a new
  `bin/art/ryorender` -- a deterministic 3D-render loop, like `ryowave` for
  audio, with `--shape` for knot, torus, sphere, cube or spring -- dithered by
  `ryodither`. `Decor` gains a `readout` row, and the five loops join the
  `ryodecors` shuffle gallery (`ryoku/ui/Decor.qml`; `ryoku/assets/ryodecors/`
  `render.gif`, `torus.gif`, `sphere.gif`, `cube.gif`, `spring.gif`, new;
  `pages/GpuPage.qml`).
- **Recording fills its marked right rail with a camera specimen poster.** The
  head and the QUALITY/ENCODER cells reflow into a left column (one cell per row
  while the poster shows, so no label elides), and a wide right rail carries a
  noir-baked camera dimensions blueprint, an editorial epigraph across the
  specimen's head (Fraunces italic), 録画, a chapter numeral, a quote, a barcode
  and a 録 seal. Same `Placard` idiom as Connections; the top-right running-head
  marginalia is subsumed by the poster's header. Hides when the window is too
  narrow to spare the rail (`ryoku/assets/ryodecors/camera.png`, new; `Ryoku.Ui`
  `Placard` gains a `motto` line and a HiDPI `sourceSize`; `pages/RecordingPage.qml`).
- **Dictation fills both its dead zones with voice decor.** A dithered audio-wave
  motion loop runs across the page foot (drawn by `bin/art/ryowave`, baked with
  `ryodither`), and a mic specimen -- the 1938 RCA ribbon-mic patent -- fills the
  right rail. Fine line-art dithers into noise, so the mic (and the katana and
  camera specimens) bake smooth instead: a new `bin/art/ryoduo` maps tone
  straight onto bone with no stipple. The whole decor set is now one bone
  (`#e8d8c9`) on a transparent ground, baked only by `ryodither` (grain) or
  `ryoduo` (smooth), with `bin/art/README.md` on which to reach for (`Ryoku.Ui`
  `Decor` gains `wave.gif` in its gallery; `ryoku/assets/ryodecors/{wave.gif,mic.png}`,
  new; `pages/DictationPage.qml`).
- **The monochrome instrument sheet holds together: a full-hub visual pass on
  every section and subtab.** Driven by screenshots of all 25 sections and
  their tabs on a live session, in one sweep:
  - *No more overlaps.* A long value (a file path) elides in the middle instead
    of running over the neighbouring cell; free-entry fields clip and live in a
    full-width band at the cell foot (like pick bars), so the brand row no
    longer smears `markImage` across the TEXT MARK cell; a gallery cell grows
    to hold its tiles, so the bar-skin gallery stops painting over the cells
    after it; the Widgets mock collapses a disabled widget instead of ghosting
    it at 28% over a live neighbour sharing the anchor (`Ryoku.Ui` `Cell`,
    `SettingsSheet.qml`, `pages/WidgetsPage.qml`).
  - *Cells stopped truncating their own labels.* The side column is opt-in: a
    page without a live preview gets the full content width (the "NO PREVIEW"
    plate is gone), and `Section.span` enforces a 290 px minimum cell, so
    "ENAB…"/"COR…"/"TILI…" read ENABLED, CORNERS, TILING everywhere
    (`Hub.qml`, `Ryoku.Ui` `Section`).
  - *The black is sandpaper, not a void.* Grain doubles to 0.10 so the matte
    speckle actually reads on #000 (`Tokens.grainOpacity`).
  - *The line vocabulary from the reference sheets.* Section marks lead with a
    mono `//` and close their rule with an end tick; framed blocks (the pinned
    preview, the state plate) wear HUD corner ticks (`Ryoku.Ui` `Ticks`, new).
  - *One acid drop of colour.* Following the acid rule (a black base, a single
    saturated accent spent only on state), the active rail item carries a 2 px
    vermillion tick and the unsaved-state dot beats in `Tokens.sun`; everything
    else stays ink (`Hub.qml`, `ActionBar`).
  - *Navigation.* The rail scrolls the active section into view (it used to sit
    clipped to a sliver at the rail edge), typing in Search now also filters the
    rail's sections, Credits is wired to its page instead of a porting plate,
    and `qs -c hub ipc call nav open <key>` jumps sections for scripts and QA
    (`shell.qml`, `Hub.qml`).
  - *Data fixes the sweep surfaced.* Wi-Fi signal shows real percentages and
    bars (Quickshell reports a 0..1 ratio; it was rounded to "1%"), and the
    brand logo row lost its leftover porting-note label
    (`pages/ConnectionsPage.qml`, `schema/ShellSettingsPage.js`).
  - *The reference sheet's full line language, second pass.* A `Reg`
    registration backdrop (faint dot grid, sparse + marks, print-register
    corner crosses) sits under every page; the rail masthead became a framed,
    corner-ticked poster plate (`力 RYOKU ARCH //SETTINGS_`, a `///` mark);
    the rail foot carries a genuine, scannable Code 39 plate (`RYOKU HUB`);
    nav groups wear `01..05` mono indexes with end-ticked rules; the page
    eyebrow runs the full width and closes with `+ ///`; section marks read
    `//TITLE_`; the preview label leads with `//` and the action bar with
    `///` (`Ryoku.Ui` `Reg` new, `Barcode` adopted, `Hub.qml`,
    `SchemaPage.qml`).
  - *Selection is typography, and Japanese carries its weight, third pass.* The
    lone vermillion nav tick (the one generic-UI tell left) is gone: a selected
    tab or nav item is bone with a `//` lead, and every nav row pairs its Latin
    name with its terse kanji seal (外観, 接続, 描画, 規則...), the two scripts
    sitting together as the texture. One shared `Tabs` plate replaces five
    hand-rolled tab bars (schema, Appearance, Connections, Keybinds, Store).
  - *Bento, so no row ends ragged.* `Spans.pack` greedy-fills each group's cells
    into flush 12-column rows and stretches the last to the edge, killing the
    right-half dead space on the schema and Appearance sheets; a 3-option `seg`
    widened so its value stops eliding (`TILING LAYOUT` reads `dwindle`, not
    `d..e`).
  - *Dead zones get meaning, not filler.* Empty states (window/app/layer rules,
    autostart, environment) are a composed plate: 空 in a ring `Motif` over a
    `// EMPTY_` caption. The idle diff panel is a framed specimen the way the
    reference tiles are built, a dithered torii under a solid label bar (so the
    caption always reads), a 空 · AT REST chip, and the brand set vertically as
    リョク; art is generated at dev time (`fal-ai/nano-banana-pro`) and graded to
    pure black. Imagery lands only where a page is about showing something; a
    functional panel gets line and type, never a floating photo (`Ryoku.Ui`
    `Tabs`/`Motif`/`Empty` new, `art/dither-torii.png`, `Hub.qml`, the five
    editor pages).
  - *No flicker on a section change.* The page swap crossfades through two
    loaders, so the content never blanks to bare paper mid-load, and the parked
    page is hidden once faded so a stale hover tooltip cannot leak through the
    overlay; the rail only scrolls the selection into view when it is actually
    off-screen and animates the scroll, so an in-view click never jumps the
    sidebar. `full` and the side ledger are derived from the section, not the
    loading item, so the rail, side column and bar never reflow mid-swap
    (`Hub.qml`).
  - *The at-rest specimen crossfades.* The idle torii plate and the pending diff
    list now fade between each other instead of hard-cutting when the first edit
    lands (`Hub.qml`).
  - *The pinned wireframe preview is gone.* It only duplicated the live desktop
    (edits already show there), so the shell's side column is purely the write
    ledger now (state + pending diff), and the sheet, nav and diff flickables
    reserve a scroll-rail gutter so the bar never overlaps content (`Hub.qml`,
    `SettingsSheet.qml`, `ShellPage.qml`, `AppearancePage.qml`,
    `AnimationsPage.qml`).
  - *The App Launcher page reads dense.* Its lone-cell SHAPE and BACKGROUND
    sections merge into one two-up PALETTE row, Home Card runs three-up, and the
    live preview spans the full width, so no row strands a cell in dead space
    (`LauncherPage.qml`).
- **The Input page, redesigned for personality (section-by-section pass).** The
  KEYBOARD MAP no longer scrolls: a compact live diagram is pinned under the head
  (deep-red `sunDeep` title) beside a decorative poster, so it stays in view
  while you edit and still shows the layout's legends (AZERTY, QWERTZ, Dvorak,
  Colemak, else QWERTY) and lights every remapped key to bone. Each section now
  fills its dead grid space with a `Decor` poster carrying its own kana (配列,
  変換, 操作, 触覚, 連打), so no section reads as a ragged half-row; POINTER's
  controls are reordered so the sliders pair and the rows pack full. The Caps
  Lock chips cell hugs its content (`Cell.neededHeight`) and a faint 入力
  `Watermark` dresses the background (`InputPage.qml`, `Ryoku.Ui`
  `KeyboardMap` compact mode, `Decor`, `Section.titleColor`).
- **Connections wears the same personality.** A faint 接続 `Watermark` sits
  behind the page and an editable `Decor` hero (接続 / ネットワーク, a rotating
  earth) fills the head's dead right, shared across the Wi-Fi / Bluetooth /
  Hotspot subtabs; the head text is bounded so it never crowds the hero and the
  network list is untouched (`ConnectionsPage.qml`).

### Added
- **Marginalia: brand ornament for the chrome dead zones.** Two new `Ryoku.Ui`
  primitives dress the empty margins the way the reference posters do, without
  ever crowding a control. `Pixel` draws a 1-bit dingbat from the brand
  vocabulary, Greek and Japanese, never arcade-alien: a Greek-key meander, a
  torii, seigaiha waves, a fluted column, an asanoha star. `Marginalia` sets one
  in a thin strip beside a katakana gloss, a numbered index plate and a chevron
  run, ink only so the acid accent stays on state. It runs app-wide in the dead
  chrome only: the rail foot's edition register (every page), the framed action
  bar's centre, and each full-bleed page's head margin and bar centre where those
  are genuinely empty (occupied heads and read-only pages are left alone)
  (`Ryoku.Ui` `Marginalia`/`Pixel` new, `Hub.qml`, `ActionBar.qml`, and the
  full-bleed pages: launcher, displays, keybinds, gpu, dictation, recording,
  fastfetch, widgets, lockscreen, addons, updates, performance, rashin).
- **Watermark: a page wears its section kanji.** A new `Ryoku.Ui` `Watermark`
  sets a page's section kanji huge and faint behind the content, bled off the
  lower-right and softened by a light blur, so a settings page has a face without
  a photo. It is the one blur allowed on an app surface, because it is background
  art, not panel depth: ~0.05 opacity, behind the head and the scroll, it never
  touches legibility (`Ryoku.Ui` `Watermark` new, `InputPage.qml`).
- **Decor: a decorative poster that fills a section's dead space.** A new
  `Ryoku.Ui` `Decor` turns an empty grid slot into a noir mini-poster in the
  reference style: a real image or gif (a Muybridge/phenakistoscope motion loop,
  a marble statue, the moon, Newton's cradle, a rotating earth), all baked to
  1-bit bone-on-black through an ordered dither, under a big Japanese title, a
  vertical tategaki line, a fine-print caption, a scannable barcode and a kanji
  seal. Right-click the art to open its editor: frame it like the App Launcher frames its hero -- the image covers the panel and
  is placed by a 0..1 focal point you drag, with a zoom (scroll, pinch, or the
  -/+ buttons; below 100% reveals more, above crops in) -- then pick from the
  gallery underneath (the baked set or a custom file of your own, desaturated to
  noir) and Save (or Enter; Cancel/Esc discards). The focal point is a fraction so
  the small preview crops identically to the box (WYSIWYG); choice and framing
  persist per box through `DecorStore`, and gifs autoplay; with no image it falls back to `DitherField`, a
  procedural fractal-noise field dithered in a Canvas. The art set is public
  domain, baked at build time and shipped with the module (`Ryoku.Ui`
  `Decor`/`DitherField`/`DecorStore` new, `ryoku/assets/ryodecors/*`, `InputPage.qml`,
  `ConnectionsPage.qml`).
- **Updates page stays useful when you are up to date.** A packaged box on the
  latest release showed an empty Updates page (nothing incoming). It now lists
  the recent changes the installed version carries, fetched from the GitHub
  commit history (best-effort, cached), under a "Recent changes" heading, while
  the "Update now" action stays hidden until an update is actually available
  (`internal/updater/{update,commits}.go`, `UpdatesPage.qml`, `Singletons/Updates.qml`).
- **App Launcher: a Background blur slider.** A new slider on the App Launcher
  page sets how much the desktop behind the command palette blurs while it is
  open (0 to 30 px; 0 keeps it sharp). It saves to `launcher.json` as `bgBlur`;
  the launcher then drives the compositor blur to that strength on open, on top
  of the global setting so it frosts even when window blur is off, and restores
  the prior blur on hide (`LauncherPage.qml`, `Hub.qml`, launcher `shell.qml`).
- **Fastfetch: a section to edit the branded terminal readout.** A new Desktop
  section (`ryoku-hub fastfetch` + `FastfetchPage.qml`) reads
  `~/.config/ryoku/fastfetch/config.jsonc` into a friendly model and writes it
  back, so the GUI and hand-edits share one file. Pick the emblem (an image, an
  SVG rasterized on import, an ASCII art file, a built-in, or none) and its size;
  set the accent; toggle, reorder and rename the readout rows; and edit the
  tagline, all beside a live preview that renders the real fastfetch output with
  its colours parsed into the panel, plus a Preview in terminal button for the
  exact thing. Edit config.jsonc opens the raw file; the shipped readout is
  untouched until you change something (`backend/fastfetch.go`, `FastfetchPage.qml`,
  `Hub.qml`).
- **Shell, Global gains a Brand section to change the logo globally.** Set the
  desktop's mark (a short text/glyph, or your own SVG/PNG logo) and name, written
  to `~/.config/ryoku/brand.json` and previewed live on your desktop like the
  other shell knobs, with a Save/Revert that follows the same draft model. A
  monochrome mark tints to your accent; a full-colour logo can show as-is. The
  section states the dimensions and format up front and leaves Ryoku's own apps
  on their own brand (`ShellSettingsPage.qml`).
- **Rices: the reworked, full-desktop theming system.** The Appearance
  **Themes** tab is now **Rices**: browse whole-desktop looks as big-preview
  cards, apply one in a tap, and restore your original setup in one click. A
  rice captures the whole look (the four `~/.config/ryoku` stores, wallpaper,
  launcher hero, cursor) as a named, versioned document; applying it merges only
  look keys so a recipient's personal settings stay put, flips the colour master
  and writes a fixed palette when the rice pins one, and every apply first
  snapshots the live setup so **Restore original** is a byte-for-byte revert.
  Save the current desktop as a rice, duplicate or delete your own, and see
  which is active. A **Browse** tab installs rices from the community store
  (`ryoku-extras`), and `ryoku-hub rice publish` extracts a local rice into the
  store ready to commit. Two showcase rices, **Lofi** (pixel-art warmth) and
  **Pastel** (soft, round, glassy), ship there as fixed-palette looks; their
  bespoke wallpapers arrive with the art (`RicesPage.qml`, `RiceTile.qml`,
  `RiceDetail.qml`, `AppearancePage.qml`, `backend/rice.go`,
  `backend/ricestore.go`).
- **Rices show a preview and take a wallpaper.** A rice with no image renders a
  live mockup from its own surface, accent and rounding, so both the tiles and
  the detail read at a glance; a captured rice shows its bundled wallpaper. The
  detail gains **Set wallpaper**, which bundles a chosen image into the rice
  (`ryoku-hub rice setwall`) as both its applied wallpaper and its preview. The
  store registry carries `accent`/`surface`/`rounding` hints so browse tiles
  preview before install (`RiceTile.qml`, `RiceDetail.qml`, `RicesPage.qml`,
  `backend/rice.go`, `backend/ricestore.go`).
- **See what a rice touches and export it.** The rice detail lists every file
  applying it writes (the four config stores, the regenerated Hyprland settings
  and colour caches) plus the assets it carries, each flagged as provided or
  left unchanged, and **View config** shows the manifest itself. **Export**
  extracts the whole setup into a folder you pick: the manifest, its assets, a
  readable `configs/` breakout, and a README, then offers to open it in your
  files (`ryoku-hub rice files`, `ryoku-hub rice export`; `RiceDetail.qml`,
  `RicesPage.qml`, `ConfigViewer.qml`, `ImagePicker.qml`, `backend/rice.go`).
- **A rice now carries every config, and its shape reaches the whole desktop.**
  **Save current setup** captures the full setup, not just the look: your
  keybinds, input, window and layer rules, per-app overrides, autostart and
  environment travel too (empty sections are skipped), each listed in the rice's
  file view, installed on apply and removed on **Restore original**. A rice's
  rounding now applies to the shell as well as the windows: the frame edge, the
  bar and island, the OSD and the inner chrome all follow it, so a square rice is
  square everywhere and a round one round everywhere. The shipped **Lofi** is
  fully square and **Pastel** fully round (`backend/rice.go`, `RicesPage.qml`,
  `ryoku-extras` rices).
- **The Visualizer tab gains four new looks and deeper control.** Style now
  offers **Line** (a stiff angular readout), **Segments** (a lit LED stack per
  band), **Radial** (a ring of bars around a pulsing centre) and **Circle** (a
  blob whose radius breathes with the music), beside Bars, Dots and Wave, with
  the picker promoted to a
  full-width row. New knobs: a **Frame rate** choice (30/45/60), **Adaptive
  quality** (auto-throttle under load), **Smoothing** and **Sensitivity** feel
  sliders, **Peak caps** for bars and segments, and a **Segments** count. The
  live preview renders every new look, cap and segment so you see the change
  before it reaches the desktop (`ShellSettingsPage.qml`, `VizPreview.qml`).
- **Recording page (System).** Screen recording finally has controls: framerate
  (30/60/120), constant vs variable framerate, quality (up to ultra), codec
  (H.264 / HEVC / AV1), GPU-or-CPU encoder, and cursor visibility, saved to
  `recording.json`. An "under the hood" card asks the recorder which backend and
  hardware encoder actually run on your machine (`RecordingPage.qml`, `Hub.qml`).
- **The Advanced pages explain themselves now.** Every config button carries a
  hover tooltip spelling out what it opens and whether edits survive an update.
  App Overrides gained a plain-language intro, a *pick from an open window* class
  picker (no more hunting for a window class in a terminal), and LOOK / EFFECTS
  groupings that say in words what Inherit, Off, and Force opaque do. Window
  Rules, Layer Rules, Autostart, and Environment each got a concrete one-line
  example of what to enter and when it takes effect. Sections can now carry a
  `description` line under their header (`HubButton.qml`, `SettingSection.qml`,
  `PageHeader.qml`, `AppOverridesPage.qml`, `WindowRulesPage.qml`,
  `LayerRulesPage.qml`, `AutostartPage.qml`, `EnvironmentPage.qml`).
- **Config buttons name the file and stop mislabeling your settings as
  defaults.** The two header buttons now match Ryoku's real config layering.
  **Edit user.lua** opens `hypr/user.lua`, the hand-written layer loaded last
  that wins over everything, now seeded with a header explaining that your GUI
  changes live elsewhere (`hypr.json`, generated into `settings.lua`) and
  survive updates, so it opens self-explanatory instead of blank. **View
  defaults** opens only Ryoku's shipped base modules, read-only; your generated
  `settings.lua` is no longer shown there as if it were a default. Displays
  edits `monitors_user.lua`, the Hub-owned JSON sections keep **Edit config**,
  GPU stays view-only, and every button's tooltip says what it opens and
  whether it survives an update (`Hub.qml`, `PageHeader.qml`,
  `hyprland/user.lua`).
- **Keybinds steer you to the Hub editor and flag conflicts.** The Custom editor
  checks every combo against the shipped legend and your other custom binds,
  amber-flagging one that shadows a Ryoku shortcut or duplicates another, and
  both the editor and the legend note that binds added by hand in
  `~/.config/hypr/user.lua` never appear here and are never conflict-checked, so
  the Hub is the place to add them (`KeybindsEditor.qml`, `KeybindLegend.qml`,
  `KeybindsPage.qml`).
- **Per-app appearance overrides (Advanced > App Overrides).** Give one app its
  own look on top of the global Appearance: match it by class (run `hyprctl
  clients` to find it) and an optional title, then set opacity, corners, border
  size, blur, shadow, dim, animations, or force it fully opaque. Anything left
  on Inherit follows the global setting, so it is additive, never a fork of the
  whole look. Each app becomes one Hyprland window rule on Save that beats the
  global decoration for its windows, so Chromium can be opaque, a terminal
  square, or a video player shadowless without the raw rule-per-property the
  Window Rules page beside it needs. New `AppOverridesPage.qml` on the shared
  `HyprStore` (a new `appOverrides` list), backed by an `AppOverride` type and
  `genAppOverride` in the Go backend (`hypr.go`), which only emits proven
  `hl.window_rule` fields so a bad name can never break `settings.lua`.
- **The Updates page shows a real, staged update.** Instead of a single progress
  "wave", the running view renders the update's ordered stages as a determinate
  multi-segment bar with the current step's label and a live log tail, streamed
  from the run-state file `ryoku update` publishes. A failed update gets its own
  view naming the step that broke, with a one-click roll back to the pre-update
  snapshot; a completed one flashes a check before folding away. The consent
  prompt's answer is now passed as a positional argument (no shell interpolation
  of the option label).
- **Bundles can ship their own code.** The bundle model gains item tiers
  (`core`, installed by "Install all"; `optional`, opt-in per item), an
  `interactive` flag for user-driven fetches (an aborted one reports *deferred*,
  not *failed*), a `nautilus-pack` item type that installs right-click
  file-manager scripts and removes them cleanly, and bundle store imagery
  (`icon`/`accent`/`preview`/`screenshots`, resolved to absolute URLs like
  plugin assets already are).
- **The bundle store looks like a real store.** Bundle cards and the detail
  view now show a hero image with a warm scrim, an install-progress badge, and
  source / tool-count chips (mirroring the plugin store); the text masonry
  became an image grid and the detail opens on a full-width hero banner.
- The Appearance and Animations pages can now enable and configure optional
  Hyprland compositor plugins, each folded into its natural home as a toggle that
  reveals its settings: **Realistic cursor motion** (rotate / tilt / stretch plus
  shake-to-find) on the **Cursor** tab; **Title bars** (height, text size, blur,
  window buttons) and **Liquid glass** (preset, blur, opacity) on the **Look**
  tab; an **Image border** (pick an image, scale, smoothing) on the **Borders**
  tab; and **Focus flash** (flash / shrink / slide) on the Animations page. The
  **Scrolling** tiling layout also gains column-width and follow-focus knobs (the
  scrolling layout is Hyprland core, not a plugin). Plugin settings apply on Save
  (a plugin loads on reload), written to `settings.lua` as an `hl.plugin.load`
  plus a loaded-guarded `hl.config`; a missing or version-mismatched plugin
  degrades to off instead of erroring the config.
- The Shell page gains a **Global** tab for the shell-wide look: inner
  **Roundness**, plus the frame melt, surface, shadow, and typography controls
  moved out of the Frame tab. Its **Font** picker now lists the fonts people rice
  with (JetBrains Mono, Fira Code, Hack, Cascadia Code, Iosevka, Meslo, and more)
  and only offers the ones actually installed, growing as you add your own.
- The Global tab also carries **weather**: a **Location** field (a city name, or
  blank to auto-locate by IP) and a **Units** switch (Auto / °C / °F).
- The Shell page gains a **Sidebar** tab for the two corner-summoned sidebars:
  enable the left (Features) and right (System) sides on their own, pick and order
  the panes each one shows, toggle open-on-hover vs click, and set the panel width
  and corner-hotspot size. Edits apply live to the running shell via `shell.json`.
- The bar **Style** picker offers **Delos** (one island). When it is picked, an
  **Island** section appears: set its corner **Roundness**, then check which modules the island carries
  (Workspaces, Clock, Date, Now-playing, Window title, Status, Tray). The
  island's dock (edge, position, hidden) round-trips through the settings file,
  so editing other options never disturbs where it sits.
- The Appearance page's **Look** tab gains window-motion toggles. **Wobbly
  windows** gives a dragged floating window a spring: it trails the cursor and
  settles with a little overshoot (a native `windowsMove` bezier, no plugin, so
  it works on a stock Hyprland). **Open / close** picks the window open and close
  style (Pop, Slide, Gnome). The **Borders** tab gains a **Rotating gradient
  border**: the active window's border sweeps a gradient of your accent colours
  (wallpaper-derived while colours follow the wallpaper, the fixed pair
  otherwise) at an adjustable speed. All three preview live and persist to
  `settings.lua`.
- An **App Launcher** page (Desktop): tune the command palette (Super+Space)
  from the Hub. Set its corner roundness, the home card's weather units
  (Auto/C/F), whether the greeting and weather show, and the backdrop. The
  backdrop is chosen from a thumbnail grid (no guessing by filename), dragged
  in a live preview to place the crop, and dimmed with a strength slider. It
  writes `~/.config/ryoku/launcher.json`, which the launcher watches, so a save
  shows on the next open.
- A **Dictation** page (System): switch on voice typing and pick the Voxtype
  speech-to-text engine, from local Whisper (Fast or Accurate) to the OpenAI
  API (with a key field). Models download and remove in the Hub with one click,
  no terminal; it writes Voxtype's config and drives its user service, while the
  shell keeps Super+` and the mic wave.
- **Shell -> Bar** offers two Ryoku-native bar skins next to the two carried
  ones. The Style control is now a dropdown of Noctalia, Caelestia, **Aegis**
  (a flat instrument panel: mono editorial clock, accent underlines, no module
  pills) and **Stele** (engraved bracket-cornered cells with an accent-framed
  active workspace). The pick writes `barStyle` and shows on the desktop at once.
- **Shell -> Bar** adds a third native skin, **Triptych**, to the Style
  dropdown: it groups the modules into three rounded islands on the band (left,
  a centre carrying the clock and now-playing, and right).

### Changed
- The sidebar sections are reordered for a cleaner scan: System leads with the
  everyday (Displays, Input, Keybinds, Connections) and drops the niche ones
  (GPU, Recording, Dictation) below; Desktop groups the shell chrome (Shell, App
  Launcher, Fastfetch) right after Appearance, then Widgets, Lockscreen and
  Animations (`Hub.qml`).
- Shell -> Bar now places the bar on any frame edge (Top / Bottom / Left /
  Right) and picks its skin (Noctalia / Caelestia, both carried one-to-one
  from the credited shells), next to the thickness and
  content toggles; the **Status glyphs** toggle covers the bar's
  network/battery/inbox cluster. The bar defaults flipped on to match the
  shell's new default face (the reset baseline follows), and the island's
  dead Width/Height knobs gave way to a note: the island sizes itself. A
  **Reserve space below the island** toggle closes the top gap when off
  (windows rise to the frame, the island floats over them).

### Removed
- **Appearance Themes is under construction.** The full-system theme "rices" (a
  bento grid that swapped the look and real Hyprland motion Lua) are retired: the
  tab now shows an "under construction" placeholder. Gone with them are the
  shipped `hyprland/themes/` folder, the `ryoku-hub hypr theme|themes|colorsource`
  backend, and the `theme.lua` layer that `hyprland.lua` loaded. Colours still
  follow the wallpaper or a fixed Light or Dark palette (Appearance -> Wallpaper).
  A leftover `~/.config/hypr/theme.lua` is pruned by `ryoku doctor`
  (`AppearancePage.qml`, `ThemesPage.qml`, `ThemeTile.qml`, `backend/theme.go`,
  `backend/schemes.go`, `backend/hypr.go`).

### Fixed
- **The Hub reopens on the section you left, not always Shell.** The current
  section is written to the Hub's config on every navigation (`ryoku-hub config
  set section`) -- the value it already read back at startup -- so closing on
  Input and reopening lands on Input (`Hub.qml`).
- **A Decor's art updates the moment you save, no restart.** While the editor
  is open the box sits behind the modal, so a new image or GIF picked in there
  changed the box's source while it was occluded and the async load never
  painted -- it looked stale until the next launch. Closing the editor now
  forces the box to reload its art, so the saved picture (or a fresh-started
  GIF) shows at once (`Decor.qml`).
- **A Wi-Fi network's password row can be dismissed again.** Tapping a secured,
  unknown network opened an inline password row that only closed on a successful
  connect, so deciding not to connect left it stuck open. Tapping the network
  again now toggles the row closed, and it gains an explicit close control
  (`WifiTab.qml`).
- **Applying a rice reports a failed store write instead of claiming success
  over mixed state.** The three look overlays (hypr, shell, launcher) discarded
  their write errors, so a disk-full or bad-permission failure mid-apply left
  some stores restyled and others not, with the UI saying done; the first
  failure now surfaces, and the pre-apply `.previous` snapshot stays the
  one-click way back (`backend/rice.go`).
- **Plugin and Nautilus-pack installs are all-or-nothing.** A failed download
  of a file the manifest names used to be skipped silently, landing a
  half-plugin (or a right-click pack missing actions) that still reported
  installed; a miss now aborts the install, `manifest.json` is written last so
  an aborted plugin never looks installed, and the payload files land through
  the atomic temp-and-rename writer (`backend/extras.go`).
- **Hub drawers and dropdowns animate open/close instead of snapping.** The
  Dropdown popup had no enter/exit transition (it blinked in and out), and the
  Wi-Fi password row, its "Connection failed" line, and the GPU readiness-checks
  disclosure toggled `visible` with no motion. All now fade and slide with the
  Hub's timing tokens (`Theme.quick`/`Theme.medium` + `Theme.ease`), matching
  the nav-rail drawers (`Dropdown.qml`, `WifiTab.qml`, `GpuPage.qml`).
- **Live preview and touchpad toggles work again.** Every appearance/input
  preview (and any saved tap-to-click divergence) generated
  `["tap-to-click"]`, a key the Hyprland Lua config rejects; because the
  whole `hl.config({...})` call is one statement, the error killed the entire
  block, so no slider previewed and a saved tap-to-click off silently
  disabled every other override in `settings.lua` on the next login. The
  generator now emits the hl API's `tap_to_click`.
- **Window rule actions No blur / No border / No shadow now apply.** They
  generated `noblur`/`noborder`/`noshadow`, all unknown to `hl.window_rule`,
  and one bad rule stopped `settings.lua` at that line (everything after it,
  binds, env, autostart, silently dropped). They map to the real fields now
  (`no_blur`, `border_size = 0`, `no_shadow`), verified against the live
  runtime.
- **Layer rule "Dim around" now applies** (`dim_around` is a bool in the hl
  API; the old `dim_around = 0.4` errored out the file). The layer "No
  shadow" action is gone from the page and a stored legacy rule is dropped at
  generation: layer surfaces lost that effect in Hyprland's rule rewrite, and
  emitting it would break the whole generated file.
- **The cursor picked in Appearance now reaches the apps you launch.** The
  override only ran `hyprctl setcursor` (compositor + XWayland); spawned apps
  kept reading the base `XCURSOR_*` env from `env.lua`. A diverged cursor now
  also exports `XCURSOR_THEME/SIZE` and `HYPRCURSOR_THEME/SIZE` from
  `settings.lua` (a later `hl.env` wins over the base), and `env.lua` gained
  the missing `HYPRCURSOR_THEME`. Revert/leaving a page also re-asserts the
  saved cursor, so an unsaved cursor preview no longer sticks until logout.
- **Reset to defaults on Input resets the workspace-swipe settings too** (the
  swipe toggle and finger count were skipped before; the reset now walks the
  full input domain).
- The Animations tree no longer lists Hyprland's internal leaves
  (`__internal_fadeCTM`).
- Desktop Widgets: the page now watches `widgets.json` and folds external
  edits into unedited fields, so dragging a widget on the desktop while the
  page is open no longer gets clobbered by the next Save (same treatment for
  `visualizer.json` on the Shell page, which the deck's quick toggle writes).
- "Ryoku Default" on the Themes page is the shipped baseline again: its look
  had drifted to an older rice (rounding 16, gaps 8/26, border 3), so applying
  it pinned non-default values; its look is now empty and folds to the exact
  `decoration.lua` defaults, and `HyprStore`'s initial draft matches them too.
- Connections > Bluetooth no longer shows a dead switch when the service is
  gone. With no org.bluez on the bus (bluez missing or bluetoothd stopped),
  `Bluetooth.defaultAdapter` is null and the old page still rendered "Bluetooth
  is off." with a live-looking toggle that silently did nothing -- exactly what
  a bluez-less install showed. The adapter toggle now hides without an adapter,
  the placeholder says the service isn't running, and a **Start service** pill
  revives it (`pkexec systemctl enable --now bluetooth.service`, the polkit
  prompt via hyprpolkitagent) with a transient failure line. An rfkill-blocked
  radio (airplane mode, a laptop radio key) is surfaced as "Bluetooth is
  blocked." and the toggle unblocks first (`rfkill unblock bluetooth`,
  seat-writable via systemd uaccess), powering the adapter when the unblock
  lands, instead of asking BlueZ for a Powered=true it refuses.
- GPU page no longer offers to "fix" a disabled IOMMU it cannot fix. On an
  Intel host with IOMMU off, the capability engine used to show a warn ("Ryoku
  can add intel_iommu=on") and a `needs-setup` verdict with an Enable button,
  but the enable path never touched the kernel cmdline, and the one function
  that would (`addCmdlineTokens`) edited the `cmdline:` line that
  `limine-mkinitcpio-hook` regenerates on every kernel update, so any such
  edit silently reverted. Modern kernels already default `intel_iommu=on` when
  VT-d is present, so empty IOMMU groups mean VT-d is off in firmware, which
  only the BIOS/UEFI can change. IOMMU-off is now an honest hard fail for
  every vendor ("Enable IOMMU / VT-d / AMD-Vi in firmware."), matching the AMD
  path. Removed the unreachable `addCmdlineTokens`/`iommuFixable`/`pkgInRepo`
  dead code and their tests; `hwcaps_test.go` asserts the corrected verdict.

### Added
- **Security Key/Passkey Support**,
- Added security key/passkey support for authentication with `pam-u2f`.
- Added `ryoku security-key` commands for status, enrollment, removal, policy, and PAM wiring.
- Added support for FIDO2 PIN + touch authentication, including YubiKey FIPS devices that require user verification.
- Added passkey controls to Lockscreen Settings for sudo, admin prompts, and the SDDM sign-in screen.
- Added passkey enrollment and removal UI in Lockscreen Settings.
- Added SDDM greeter support for passkey PIN + touch login prompts.
- **Appearance / Look grew the rest of the decoration surface**, all live
  previewed: corner softness (`rounding_power`), dim-inactive with strength,
  blur X-ray, vibrancy and noise, shadow sharpness (`render_power`), the new
  glow (enabled, range, colour), drag-to-resize at edges (`resize_on_border`),
  floating-window snapping (`general:snap`), and the scrolling tiling layout
  next to dwindle/master.
- **Input covers the pointer and touchpad properly**: left-handed buttons,
  mouse natural scroll and scroll speed, middle-click paste
  (`misc:middle_click_paste`), numlock at login, touchpad tap-and-drag,
  click-by-finger-count, middle-click emulation and scroll speed, and the
  workspace swipe gained direction, create-new, and distance tuning
  (`gestures:*`).
- **Cursor comfort**: hide the cursor after an idle timeout or while typing
  (`cursor:inactive_timeout`, `cursor:hide_on_key_press`).
- **Animations rows gained a style picker** for the families that support one
  (windows pop-in/slide/gnomed, workspace slide/fade variants, layer styles);
  a base style like `popin 78%` shows as-is until you pick another.
- **Window rules: the full useful action set.** New actions: maximize, square
  corners, never dim, no animations, force opaque, blur X-ray, never take
  focus, hold focus (dialogs), keep aspect ratio, pseudo-tile, block
  idle/sleep (always/focus/fullscreen), and ignore app request
  (maximize/fullscreen/activate/activatefocus), the last two with inline
  choice values. Layer rules gained blur X-ray and show-above-lockscreen.
- Comfort tab surfaces a failure from `brightnessctl` or the night-light
  helper instead of pretending the slider applied.
- Themes now declare their decoration nuances (`roundingPower`,
  `blurVibrancy`, `blurNoise`) in `theme.json`'s look instead of raw Lua in
  `init.lua`, so the Appearance sliders reflect the live values after a theme
  applies; `init.lua` is motion-only. An already-applied theme's stale
  `theme.lua` self-heals on the next hub open (`hypr get`): its nuance values
  fold into still-default store fields (the live look does not move) and the
  copy is rewritten from the migrated, motion-only `init.lua`, so the sliders
  stop snapping back on Save.
- **Credits** section (pinned in the nav under a heart): a showcase "thank you"
  screen, Profile's twin in build and mood. kansha (感謝) meets the Three Graces
  of Greek myth: the marble trio dissolves off the right the way Lady Justice
  anchors the Profile (dissolve baked into the asset's alpha, so it melts into
  the canvas with no seam). The projects Ryoku stands on read as editorial type
  lines (name, then role · author in mono, hairline rules, no boxes), each
  opening its home with a click where one is known; a separate band credits the
  alpha and beta testers who keep finding the bugs. `CreditsPage.qml`, a `heart`
  glyph in `Icon.qml`, wired into `Hub.qml`; art (`art/three-graces.png`)
  generated with fal.ai and alpha-ramped locally.
- Every section whose GUI maps to a real config file gains a `CONFIG` chip next to
  its title (in the shared `PageHeader`): it opens that file in `nvim` (side by
  side, in a kitty window). The Hyprland sections (Input, Appearance, Animations,
  Keybinds, Window/Layer Rules, Autostart, Environment) open their base module
  beside `user.lua`, the file edits persist in (the Hub regenerates `settings.lua`
  from its JSON, so base-module and `settings.lua` edits do not survive, but
  `user.lua` loads last and always wins); Displays opens `monitors.lua` beside
  `monitors_user.lua`; GPU opens `gpu.lua`; Shell and Widgets open their `~/.config/ryoku/*.json`. The
  chip is hidden for sections with no editable file (Profile, Connections, Updates,
  Store, Add-ons, Lockscreen).
- The **Store**: the plugin Discover catalogue and the Extras bundles are unified
  into one section with a Plugins / Bundles switch. The separate Plugins and Extras
  nav entries are gone, and installed-plugin management moved to the Add-ons
  section, so the Store only browses and installs.
- An **Add-ons** section: installed plugins as a bento grid, each card opening that
  plugin's own settings - rendered from its `metadata.settings` schema by
  `PluginSettingsForm` (dropdown / toggle / slider / text controls grouped under
  mono headers), plus its enable toggle, host, and a remove action. Changes persist
  to `plugins.json` through `ryoku-plugins-place`, so the desktop retunes live; a
  plugin ships no settings QML, only the schema.
- Updates: `ryoku update` can pause on a question (enabling the snapshot helpers)
  and the Updates page renders it inline, in the `UpdateStatus` idiom: an ember
  rule, a headline and detail, and dossier-stamp Install / Skip actions (no
  centred pill modal). The tap writes the choice to the run-state back-channel the
  update is waiting on.
- Plugins: a plugin's settings now follow its lifecycle. `ryoku-hub extras` seeds
  a plugin's manifest presets into `plugins.json` (`<id>.settings`) on install and
  forgets the whole entry on uninstall, so a widget's settings appear with it and
  disappear when it is removed (through `ryoku-plugins-place seed` / `forget`).
- A **Desktop Widgets** section: a live editor for the clock and weather widgets
  on the wallpaper (`WidgetsPage`, with Clock and Weather tabs). Each tab pairs a
  live preview that mirrors the running design (`ClockPreview`/`WeatherPreview`,
  driven by the real wallust palette via a new hub `Wallust` singleton) with full
  controls: face/design, 12/24h and seconds, the date design, the C/F unit and
  today/week scope, the accent source, size, background (none/card/glass) and
  radius, placement (a snap zone or a free X/Y) with a desktop lock, and opacity. Edits write
  `~/.config/ryoku/widgets.json` throttled and atomically (the widgets host
  watches it, so the desktop retunes live), with Save/Revert/Reset and a
  leave-without-save restore, matching Shell Settings. Adds a `widgets` nav icon.
- A **Connections** section: Wi-Fi, Bluetooth, and Hotspot, each a subtab
  (`ConnectionsPage` + `WifiTab`/`BluetoothTab`/`HotspotTab`), ported from the shell's
  Link surfaces into the hub palette. Wi-Fi lists live networks (Quickshell Networking)
  with connect/disconnect, an inline password for secured unknowns (`nmcli --ask`, the
  secret fed via stdin), and rescan; Bluetooth toggles the adapter, scans, and
  connects/pairs (`bluetoothctl`); Hotspot toggles and edits the SSID/password for the
  `RyokuHotspot` AP (`nmcli`). The nav rail now scrolls when its sections overflow,
  keeping the 力 footer pinned.
- A **Profile** section: a showcase screen built for sharable rice screenshots. The
  shell pill's SYSTEM specimen card, reproduced as a hub-palette twin (`ProfileCard`,
  fed by a hub `SysInfo` reading the shared `ryoku-sysinfo`), sits on the left as the
  hero; a dossier (`ProfileStats`) sits on the right with a live clock, a vitals
  strip (load, CPU temp, processes, battery, displays), runtime spec lines
  (compositor, architecture, swap), a package wave with explicit/AUR/total counts,
  the look (cursor, fonts), and the wallust palette as a spectrum. Extended values
  come from a new `ryoku-profile-stats` helper; no addresses are shown, so the shot
  is safe to post. Drawn entirely in the card's carbon vocabulary (mono labels,
  hairline type-lines, tabular figures) over an ambient, vignetted backdrop.
- A **Lockscreen** section: the full qylock theme catalogue as a bento grid in the
  Appearance/Extras style, fetched live from the upstream repo (`ryoku-hub lock
  catalog`) so new and fixed skins appear without a Ryoku release. Each tile loops
  a preview of the real lockscreen (a local gif for the two vendored clockwork
  skins, the upstream `Assets` gif streamed for the rest, loaded only near the
  viewport). Selecting a skin makes it both the in-session lock (`ryoku-hub lock
  set`, writing `~/.config/qylock/theme`, the preference `lock.sh` reads) and the
  SDDM greeter (`ryoku-hub lock apply-greeter`, reinstalled under the fixed
  `/usr/share/sddm/themes/ryoku`); the greeter half lives on a system path, so it
  escalates with pkexec, leaving only the login/auth flow untouched. Skins not yet
  installed download first (`ryoku-hub lock install`, with the size shown up front).
  **Preview** launches an installed skin live without changing the selection;
  **Refresh** re-syncs; offline falls back to the installed skins.
- Shell Settings, Island tab: an **Appearance** group to choose the island style
  (Island, Floating, None) plus a **Reveal on hover** toggle that hides the island
  at rest and shows it on a top-centre hover. Writes `islandStyle` / `islandAutohide`
  to `shell.json` live, like the other shell knobs, with the frame left untouched.
- A **Themes** tab in Appearance: full-system "rices" as a bento grid in the
  Extras style. Each theme is a folder under `hyprland/themes/<slug>/` with a look
  (`theme.json`) and real Hyprland Lua (`init.lua`: motion design and decoration
  finish, the actual system change, not just colours). Applying one
  (`ryoku-hub hypr theme <slug>`) folds the look onto the appearance store (so
  Look/Borders reflect it), installs its `init.lua` (loaded before settings.lua,
  so a knob still wins), and reloads. Ships **Ryoku Default** (the shipped look),
  Tokyo Night, Aqua (glass), Catppuccin, Gruvbox, Nord, and Rosé Pine. Colours are
  a **separate toggle**, independent of the theme: they either track the wallpaper
  (wallust) or use the theme's own palette (locked so a wallpaper change keeps it)
  via `ryoku-hub hypr colorsource follow|fixed`. The frame and island stay Ryoku.
- The settings brand mark uses the real Ryoku icon asset instead of a procedural
  gradient square.
- **Ryoku Settings**: the hub is now a full settings app for everything the
  Hyprland (Lua) config drives, plus the shell. New sections, each a live editor:
  **Displays** (detect and arrange monitors on a drag canvas with snapping;
  per-monitor resolution, refresh, scale, rotation, adaptive sync, mirror, and
  enable/disable; Apply live or save hardware-keyed layout profiles, via
  `ryoku-monitor`), **Appearance** (gaps, rounding, borders, opacity, blur,
  shadows, layout, animations, border colours, cursor theme/size), **Input**
  (keyboard layout/variant/options, pointer feel, touchpad, key repeat), an
  editable **Keybinds** Custom tab beside the live legend, and **Window Rules**,
  **Autostart**, and **Environment** list editors.
- The override engine: `ryoku-hub hypr get|defaults|save|preview|restore` keeps a
  single JSON document at `~/.config/ryoku/hypr.json` and generates
  `~/.config/hypr/settings.lua` (only the values that diverge from the shipped
  defaults), which `hyprland.lua` loads after the base modules and before
  `user.lua`. Scalar edits preview at once via `hyprctl eval` (flash-free); Save
  persists and reloads. `cursors` and `layouts` enumerate installed cursor themes
  and X11 keyboard layouts. New `HyprStore` engine and `Dropdown`/`MonitorTile`
  components; new `DisplaysPage`, `AppearancePage`, `InputPage`, `WindowRulesPage`,
  `AutostartPage`, `EnvironmentPage`, `KeybindLegend`, and `KeybindsEditor`.
- Appearance also carries a **Wallpaper** tab (a grid that retheme the desktop by
  routing the pick through `ryoku-shell wallpaper`, so the wallust palette follows
  it) and a **Comfort** tab (backlight via `brightnessctl`, night light via
  `ryoku-cmd-nightlight`), both applied at once.
- An **Animations** section: the live Hyprland animation tree (read via `hyprctl
  animations -j`, never a hardcoded copy) with per-leaf enable/speed/bezier and a
  visual bezier-curve editor (drag the two control points, live preview). Curves
  and per-leaf overrides persist to `settings.lua` (`hl.curve`/`hl.animation`) via
  a new `anim` domain in the override store. New `AnimationsPage`, `BezierEditor`,
  and `AnimRow` components.
- Input gains a touchpad **workspace-swipe** gesture (3 or 4 fingers), emitted as
  `hl.gesture` and previewed live.
- A **Layer Rules** editor: blur/dim/no-animation rules on layer-shell surfaces by
  namespace, emitted as `hl.layer_rule` (new `layerRules` override domain,
  `LayerRulesPage`).
- A **Shell Settings** section: a live editor for the shell's look. **Frame** and
  **Island** tabs expose the knobs with the control each one wants, steppers with
  manual entry for exact pixels (radius, border, sizes, corners, gap), sliders for
  values tuned by eye (opacity, shadow strength, edge/bud melt), and a swatch with
  hex and dark presets for the surface colour, grouped under section headers. Every
  edit is applied to the running shell at once by writing `~/.config/ryoku/shell.json`
  (throttled, atomic), which the shell watches, so the preview is the actual desktop,
  the frame around the window and the island above it, not a mock pane. The action
  bar tracks the dirty state; Save keeps the look, Revert and leaving the section put
  the saved one back, and Reset to defaults restores the shipped values. A
  **Visualizer** tab tunes the desktop audio spectrum beside a live animated
  preview window: style (bars, wave, or dots), position (bottom, top, centre),
  shape (rounded or flat), mirror, on/off, band count, height, bar width, bloom,
  reflection, and the idle wave, writing `~/.config/ryoku/visualizer.json` the same
  live way. New `NumberField`, `SliderRow`, `Slider`, `ColorField`, `ToggleRow`,
  `ChoiceRow`, `SettingSection`, `VizPreview`, and `ShellSettingsPage` components.
- An Updates section wired to the `ryoku` CLI (`ryoku status --json`): a
  typographic status header (installed version, the pending-update count, and a
  live "checked Xm ago") over the real list of pending package updates (each
  `name old -> new`), with an automatic-check schedule in the top right (Off /
  Hourly / Daily / Weekly, persisted to the hub's TOML via an `update_interval`
  key) that re-runs the check on its cadence. "Update now" runs the real
  `ryoku update` in a terminal; the page mirrors its progress from the run-state
  file the CLI publishes (a spinner and a Ryoku wave while it applies), and the
  shell's update island reads the same file. A live count badge rides the nav
  rail. When the system is current there are no rows ("Everything is up to
  date") and the island stays hidden.
- Ryoku Hub: the desktop's central control center, a native Qt6/QML app
  (Quickshell, not a webview) with Kirigami-style sidebar navigation. Opened with
  `Super + ,`; it floats and centres on top of the current windows via a Hyprland
  window rule.
- `backend/` `ryoku-hub`, a Go data plane the QML shells out to: `ryoku-hub
  keybinds` parses the live Hyprland binds (`~/.config/hypr/modules/binds.lua`,
  the single source of truth) into categorised JSON, prettifying key tokens and
  deriving descriptions from each bind's comment or dispatcher; `ryoku-hub config
  get|set` persists hub state as TOML at `~/.config/ryoku/hub.toml` (atomic
  write), starting with the last open section.
- `quickshell/` the UI: a `FloatingWindow` with a navigation rail and a content
  area. The **Keybinds** section is functional, rendering the full shortcut
  legend as a flat list (ember section headers with a hairline rule, mechanical
  keycaps). **Extras** is under construction (its controls will likely use GTK4 +
  libadwaita through the Kirigami addons).
- A global fuzzy finder in the sidebar, focused with `Ctrl + K`. It searches
  content across every section: fuzzy-ranked keybinds (tagged with their
  category) and matching section names you can jump to. The matcher is a small
  subsequence scorer in `quickshell/fuzzy.js`.
- Visual language follows the shell: a deep warm canvas with the brand orange as
  the single deliberate accent, the 力 mark, JetBrains Mono keycaps, and the
  shell's morph motion (a single sliding selection indicator in the rail).

### Changed
- Colour sourcing is one master, not three toggles. "Colours follow wallpaper"
  in Appearance -> Themes is the single switch; the Borders "Follow wallpaper
  palette" and Shell "Match wallpaper" toggles are gone, and window borders and
  shell chrome now follow that one master (read from `theme.json`
  `followWallpaper`). The Borders tab shows its fixed-colour fields only when the
  master is off. The backend no longer runs `wallust` directly: `applyTheme`,
  `setFollowWallpaper`, and `applyScheme("follow")` write their intent and call
  `ryoku-shell wallpaper repaint`, so a theme apply or a toggle derives the same
  palette as a normal wallpaper change (honouring the ryowalls per-image tune).
- Single-select controls read as one family. The active choice in `ChoiceRow`
  (Input, Displays, GPU, Shell, Widgets, Appearance) and the pick-one pills for
  plugin placement and host now wear the same dark raised pill (`keyTop` +
  hairline, bright label) as the `Segmented` tab bar and the nav rail, instead of
  a solid ember block. The brand orange stays an accent, never a fill.
- **GPU section is graphics-only.** It chooses which GPU Ryoku renders on (Hybrid
  / Performance / Passthrough) and sets up the optional GPU-passthrough stack
  (binds the discrete GPU to vfio so a VM can own it), with the readiness dossier
  behind a disclosure instead of filling the page. The specimen card is a sibling
  of the Profile card (carbon, holographic wash, cursor foil, parallax tilt, the
  Ryoku wave): a VRAM badge, the render GPU as the hero, and both GPUs in a dossier
  box with a DISPLAY/FREE marker. Running virtual machines moved to the **ryovm**
  app: the Machine tab, the windowed-VM launcher, and the `ryoku-hub vm`
  subcommand (with `qemu.go`/`vmrun.go`/`vmxml.go`/`vmsnapshot.go`) are removed;
  the hub no longer launches or manages VMs.
- Add-ons: a plugin's `image` setting opens the system file chooser (via the
  desktop portal) on click, instead of a raw text field.
- Store: the catalogue refresh moved to a single control to the left of the
  Plugins / Bundles switch, refreshing whichever catalogue is shown; the embedded
  pages no longer show their own refresh inside the store.
- Add-ons: the per-plugin settings detail drops the showcase backdrop (the warm
  glow read muddy behind a form); the bento grid keeps it.
- Plugins store: the Install / Installed / Remove actions match the update consent
  prompt - outlined ember "stamp" buttons (a thin ember border + mono uppercase
  label, no fill) for the live action and hairline ghost stamps for the rest,
  replacing the generic bright full-pill.
- The sidebar brand is a centred masthead: the wide-tracked **RYOKU ARCH**
  wordmark and a "system and shell settings" subtitle sit over a dimmed 力
  backdrop (a soft warm glow and a faint grid, echoing the Profile portrait
  window). The old flat logo image is gone (`brand-icon.png` deleted) and the
  expand/collapse-all control moves beside the search so the masthead owns its row.
- The Profile showcase frame (soft glow, faint grid, vignette, corner ticks) is
  extracted to a shared `ShowcaseBackdrop` and now sits behind the **Store** and
  **Add-ons** pages too, so the three screens read as one family; the Add-ons
  bento cards gain a lifted drop shadow.
- `HubButton` (the Save/Revert/Reset bar on every settings page) and every primary
  action across the hub (Store Install, the update consent Install) are outlined
  ember stamps in the Profile dossier idiom: a small-radius carbon chip with a mono
  uppercase label and ember as a thin accent (border + label), never a fill.
- The sidebar is rebuilt as three bands: **Profile** pinned at the top on its own
  (no more single-item "You" drawer), the functional groups scrolling in the
  middle, and **Updates** pinned at the foot so its pending-update badge stays in
  view. The middle groups are **System** (Displays, Input, Keybinds, Connections),
  **Desktop** (the visual sections), **Add-ons** (Plugins, Extras), and
  **Advanced** (Window/Layer Rules, Autostart, Environment) at the bottom. Each
  group is a drawer that animates open and closed; only the group holding the
  current section starts open, and an expand/collapse-all control in the header
  reveals or tucks the rest. Group headers adopt the Profile dossier idiom (a
  brand accent dot, a larger mono label, hairline rules between bands and groups),
  and nav rows gain a hover highlight that previews the selection.
- Renamed the product to **Ryoku Settings** (window title, sidebar, the `Super +
  ,` legend, and the float/centre window rule), keeping the internal `ryoku-hub`
  binary, `quickshell/hub` config, and `qs -c hub` invocation. The sidebar is now
  grouped (Displays & look, Input & shortcuts, Session, Desktop) and the hub opens
  on Displays by default.
- `backend/`: the keybind legend parser keeps lambda binds (multi-dispatch
  actions like `Super + A`, which floats and centres) in the legend, taking the
  description from the trailing comment, instead of dropping every bind whose
  action is not a bare `hl.dsp` expression.
- The **Updates** section tracks the git update channel (`main`) instead of pacman
  packages: the status header, the count badge, and the list show the commits the
  checkout is behind `origin/main` (subject + short hash), driven by the `channel`
  field `ryoku status --json` now publishes. "Up to date" shows when current.

### Fixed
- **Passkey PAM keeps PIN verification.** Applying sudo, admin-prompt, or SDDM
  targets now preserves the configured FIDO2 PIN policy instead of falling back to
  touch-only PAM lines.
- **The SDDM greeter shows passkey prompts.** Passkey login now surfaces PAM touch
  prompts and accepts the FIDO PIN through the sign-in field instead of leaving
  the greeter stuck on a static waiting message.
- **Passkey setup opens an interactive terminal.** Settings now launches
  enrollment in a terminal so PIN-based keys can prompt correctly, then refreshes
  the passkey list after setup.
- **Passkey management has its own home.** Lockscreen Settings separates passkey
  policy from fingerprint management and lists enrolled passkeys with remove
  actions in the right-hand management column.
- **The login screen keeps the lock skin you pick.** Choosing a lockscreen skin
  applies it as the SDDM greeter too, but a skin pulled from the catalogue
  downloads into a 0700 user-owned dir (`os.MkdirTemp`), and the `cp -a` into
  `/usr/share/sddm/themes/ryoku` preserved that owner and mode. The greeter runs
  as the unprivileged `sddm` user, which then could not read the theme, so SDDM
  silently fell back to its embedded theme on every boot (it bit only users who
  had switched skins). `installGreeter` now normalizes the installed greeter to
  root-owned and world-readable, so the picked skin survives a reboot. Covered by
  `lock_test.go`; `ryoku doctor` heals boxes already broken this way.
- **Input: "Follow mouse" now takes effect.** The Hub's input default was out of
  sync with the shipped Hyprland config (`input.lua` ships `follow_mouse = 2`, the
  backend and the QML store both assumed `1`), so the diff-based generator wrote no
  override when "Normal" was picked and the base config's click-to-focus stayed in
  force. Aligned the default to `2`, so choosing "Normal" now writes
  `follow_mouse = 1` and the window under the cursor becomes active on hover.
- **Enable passthrough now installs the AUR stack.** Looking Glass and the kvmfr
  module are AUR-only, but the privileged `gpu apply enable` ran under pkexec and
  only `pacman`-installed the official core, so it printed a `yay -S` hint and left
  kvmfr absent: passthrough never turned on, even after a relogin. Enable now
  builds the AUR pieces as the invoking user (the Hub launches it in a floating
  terminal), then escalates for the system setup, and the plan reports honest
  state instead of claiming an install it never performed.
- Plugins: installing a plugin now fetches every file it declares, not just its
  entry points. `ensurePlugin` also pulls a `files` manifest array (helper QML and
  assets), so a multi-file plugin (one whose view imports a sibling component, or
  ships a sample image) installs complete instead of rendering nothing.
- Plugins / Extras: a catalogue refresh now reflects a just-pushed change at
  once. `ryoku-hub extras` fetches bypass the GitHub raw CDN cache (a unique
  query param plus a `no-cache` header), which had served a stale `registry.json`
  for minutes, so a newly published addon stayed invisible until the CDN expired.
- Ryoku Hub: `Super + ,` no longer goes dead after the hub is dismissed with the
  compositor's close (`Super + Q`). The keybind guards against a second instance
  with `flock` held for the life of the `qs -c hub` process; an external close
  only hid the window while the process kept running, pinning the lock so further
  presses silently no-opped. The `FloatingWindow` now quits on its `closed`
  signal, so every dismissal releases the lock.
- Animations: the bezier editor clamps control points to Hyprland's valid range
  (X in [0,1], Y in [-1,2]) and the canvas spans exactly that, so a handle dragged
  off-canvas can no longer write an out-of-range curve that broke `settings.lua`
  on reload (and silently stopped every other override from applying).
- Displays: Mirror and Extend are disabled with a single monitor, and a failed or
  empty detection shows a clear message with a Retry button instead of a permanent
  "Detecting displays" (most often a stale `ryoku-monitor` without the `list`
  subcommand; see the shell deploy fix).
- Appearance: the tab content is top-aligned instead of vertically centred, so the
  shorter tabs (Cursor, Wallpaper, Comfort) no longer open with a large gap.
