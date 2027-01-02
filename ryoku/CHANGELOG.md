# Changelog: ryoku/

## Unreleased
- Fixed: on Hyprland, keyboard layout sync no longer fails when a keyboard's
  name starts with a dash.
- On Hyprland, Super+Ctrl+1 to 0 switch desktops, the blocks of ten workspaces
  in the overview. Change the keys in Settings > Windows > Keyboard shortcuts.
- Ryotunes' Subsonic settings and long queue message are translated into all
  eight languages.
- Ryotunes' folders of Spotify playlists are translated into all eight
  languages.
- Fixed: if the default look could not be applied at your first login, a later
  login no longer applies it over your wallpaper or settings once you have
  changed any.
- Fixed: tray icons now respond consistently to clicks and scrolling in Rail,
  Kairos and Orpheus. Menus load nested actions when opened, and each icon
  updates independently when an app has several tray entries.
- Fixed: on Hyprland, connecting a keyboard no longer undoes a simultaneous
  layout switch, and the lock screen shows the layout again when a keyboard
  takes longer to become ready after wake. Keyboards with the same layout list
  now always follow the one switched last.
- Ryotunes Spatial speaks your language: the stage, presets, pan, depth and
  split bands are translated into all eight languages.
- Fixed: connecting Bluetooth headphones with media controls no longer shows
  the keyboard layout pop-up on Hyprland.
- Fixed: on Fedora and Void Linux, a voice command that was not understood no
  longer says to install Ryoni from Ryoku apps, where it is not listed. It says
  Ryoni is not available for the system yet.
- Free asks of Ryoku Ember, for people without the plan: once the Ryoku server
  counts them, the Ryoku Account page and Oni Helper say how many are left and
  when the next one comes back. Until then nothing changes, and this computer's
  mark, by which they are counted, stays here. It is not used with the plan.
- Fixed: the phone app's texts that say where to press on the computer named the
  buttons in English, mostly in German, Russian, French, Hindi and Italian. They
  now use the words the computer shows. The phone gets them with its next version.
- Fixed: a long entry in the launcher's app details, such as a browser's "new
  private window" in Italian, no longer ends in dots. It takes a second line.
- **Ryoku's own texts are translated again in all seven languages.** About 270
  newer sentences in each of Spanish, German, Russian, Brazilian Portuguese,
  French, Hindi and Italian were still in English: the screen and window effects,
  the messages of an update on Void, why the Store could not install or remove
  something, and texts in Ryofiles and Hikari. Texts that come with Store items,
  such as subshells and plugins, can still be in English.
- Removed: Ryoku now comes in eight languages: English, Spanish, German,
  Russian, Brazilian Portuguese, French, Hindi and Italian. The other 27 are
  gone. If you used one of them, Ryoku follows your system's language when it is
  one of the eight, and shows English otherwise. Portuguese from Portugal now
  shows Brazilian Portuguese on the desktop. Dates, times and numbers keep your
  region, and you can still pick any regional format.
- **Windows speaks Italian.** The five pages in Settings, from Window behaviour to
  Hyprdrive, were mostly in English for Italian users, with the options that only
  niri, Hyprland or Umbriel show. The Umbriel options on the Animations page are
  in too. 1009 strings are now reviewed by an Italian speaker.
- **Less of Ryoku stays in English.** Widget names, the animation and subshell
  settings, Hyprdrive's shortcuts, the window manager's notes and newer app
  texts had no translation in any language.
- **The rest of the desktop speaks Italian.** The bar, launcher, lock screen,
  apps and most of the other pages were still in English or in rough machine
  wording for Italian users. Agents translated and re-read them in context; the
  strings an Italian speaker reviewed are left as they wrote them, bar three
  that did not fit where they are shown.
- **Desktop speaks Italian.** The nine pages in Settings, from Subshells to
  Game bar, were mostly in English for Italian users. 402 strings are now
  reviewed by an Italian speaker.
- **The guide and the docs name the right places again.** They still sent people
  to Settings pages that had moved, such as the bar, the app launcher and
  Desktop add-ons, and to a Store category for bars that is gone. Subshells are
  described as they work now, and a check stops the names from drifting again.
- **Appearance speaks Italian.** The nine pages in Settings, from Style to Lock
  screen, were mostly in English for Italian users, and so were the menu and the
  messages every page shares. 825 strings are now reviewed by an Italian speaker.
- Ask your agent to use `ryoku-cleanup` after an update to find personal
  workarounds that now duplicate or conflict with built-in behavior.
- **Ryoku Account speaks Italian.** The page in Settings was mostly in English
  for Italian users. 39 strings are now reviewed by an Italian speaker.
- **The text editor says what it is doing on its first start.** It downloads its
  plugins once, and that was an empty window until it finished. Without internet
  it quit, so a text file never opened. Now the file opens without the plugins
  and the next start tries again.
- **System check speaks Italian.** The page in Settings was mostly in English
  for Italian users, and some of the rest was hard to follow. 52 strings are
  now reviewed by an Italian speaker.
- **Lithic has layers.** The sidebar, the page, the cards on it and the menus
  over it are each their own tone, in dark and light, with Ryoku's colours and
  the wallpaper's. Dark Lithic used to paint all but the menus the same black.
  Boxes to type in and switches that are off are cut into their card.
- **The shell wears Lithic's layers too.** Ask, Kit, the clipboard, quick
  settings, the power menu, notifications, the overview, dictation and Ryoshot
  have all four corners cut, where two used to stay square, and their header,
  list, footer and cards each have a tone. The overview takes the desktop's
  accent colour instead of a fixed red.
- **Lithic is softer to look at.** Every corner is one clean 45 degree cut that
  eases into its edges, and its size follows the part: small on a button or a
  switch, larger on a card or a window. A press still deepens the cut.
  Material, Adwaita and Fluent look as before.
- **Browsers can set themselves as the default again.** The desktop no longer
  sets `BROWSER` from the browser shortcut. A value you set yourself is kept.
  Sign out and back in after updating to clear an old session value.
- **Cards and the system card show installed memory.** A 32 GiB machine
  showed 33 GB, because memory was counted in decimal gigabytes. Ryoku now
  reads the installed size from the firmware's list of memory modules, so the
  same machine shows 32 GB. Without that list it estimates from the kernel's
  memory and rounds up to a whole GB. Used memory is shown in the same unit.
- **The styles skill keeps dragged rows, drop gaps and volume pills under the pointer.** Direct manipulation stays with the grab in docked and full-page views, including the grab offset, the landing gap, edge scrolling, and a volume pill that follows the cursor without changing the shown percentage on hover.
- Use Super+Shift+[ and Super+Shift+] to switch between grouped windows.
- **Older installs hear about Ryoni once.** New Arch and CachyOS installs carry
  Ryoni; an install from before that gets one notification at login with the
  size and a button to the Ryoku apps page. Nothing is installed, and it stays
  silent if you unticked, removed or turned off Ryoni.
- **Custom shortcuts have timing and repeat controls.** Settings offers the
  modes the compositor can run and warns when a chord conflicts. With the
  shipped Hyprland keyboard rules or a niri build that supports release
  shortcuts, Alt+Shift switches layouts on release without switching during
  another key chord. Older niri builds retain the regular XKB layout switch.
- **The shell loads on Void again** (#1181). A setting card and Lithic's
  disclosure group set an accessibility state that only Qt 6.12 has, and Void
  ships Qt 6.11, so the whole shell refused to load. The state is now set
  through a binding that older Qt ignores with a warning, and a lint keeps
  6.12-only properties out of shipped QML.
- **Key sounds are available on Umbriel and stay off until you enable them.**
  Umbriel's settings now include key sounds, with sound profile, volume and a
  key release switch. The engine starts silent on both niri and Umbriel until
  you turn key sounds on.
- **Window behaviour sets the tiling layout again with Hyprdrive on.** A
  desktop changed with Super+Shift+L keeps its layout only until you pick a
  layout on Window behaviour, or set that desktop's layout another way. The
  Mosaic switch on the Hyprdrive page now decides whether Mosaic is offered
  and cycled, and the "New desktops use Mosaic" switch, which did nothing, is
  gone.
- **Rebuilding Hyprdrive follows your update track.** A stable box builds the
  fork's `main` branch and an unstable box its `unstable-dev`, as `ryoku
  channel` reports it. A clone with neither branch still builds the old `ryoku`
  branch.
- **Umbriel's shortcuts match the other window managers.** Super+wheel switches
  workspaces instead of stepping through columns. Super+H hides a window,
  Super+Alt+H shows the scratchpad, Super+Ctrl+Page Up and Page Down reorder
  workspaces, Super+Enter opens your chosen terminal, and Quick settings and the
  Game Bar open while an app holds the shortcuts. Super+Q asks first where the
  shell or bar style does.
- **Workspace shortcuts work on AZERTY, Czech and other layouts whose top row
  types symbols (#1059).** Super, Super+Shift and Super+Alt with a number key
  follow the key on every window manager, and so do your own shortcuts on a
  number. On AZERTY the 6 key is also minus, so Shrink window moves to the key
  right of 0 and Settings shows it there.
- **Num Lock on at sign-in works from Umbriel too.** The sign-in screen reads the
  choice from `/var/lib/ryoku/greeter-numlock`, which only the Hyprland and niri
  providers wrote, so a pick made on Umbriel never reached it.
- **The pointer style you pick stays picked.** On niri, the first wallpaper
  colour change recorded the pointer in use and every later pick lost to that
  record. On Hyprland, login set the shipped pointer and the picked one side by
  side, so either could win. On Umbriel, Follow the wallpaper was written as a
  theme name that does not exist. GTK apps now follow the pick on every window
  manager.
- Umbriel starts with the default keyboard layout even before you change any
  settings. The switch checks the required configuration files before logout.
- The lock screen runs in a separate session scope where supported, so a shell restart leaves it running (#1077).
- **Umbriel carries keybinds and Hub settings over properly.** The generated
  bind table now uses Umbriel 1.0.0's action dialect (the colon forms were
  silently ignored by the compositor), rebinds resolve with the same priority
  rules as niri so a swapped or switched-off chord lands instead of reading
  as a collision, custom shortcuts render and list in the legend, and focus
  follows the pointer writes the mode Umbriel expects. A checkout deploy now
  lays the Umbriel config tree it previously skipped, which had left live
  sessions running the compositor's built-in defaults while Hub display and
  input choices were written to files nothing read.
- **An experimental session's Hub rows stop hiding.** The shell daemon now
  canvasses every provider the seam knows when computing dead settings keys,
  and login/update session detection does the same. Umbriel sessions no
  longer lose the tiling-layout picker and every other modelled row to a
  stale offer list, while the compositor switch still offers only shipped
  providers.
- **Umbriel settings reach parity with the other compositors in the Hub.**
  Appearance (blur, borders, corners, shadows, dimming, opacity rules),
  layout and gaps, the animation tables, cursor theme, gestures, environment,
  default apps and autostart now write through to Umbriel, as do window
  rules, app overrides and layer rules; the border follows the wallpaper
  through the palette act and displays honour HDR and SDR white. Over a
  hundred Umbriel-only rows (layout options, hot corners, overview, effects,
  per-animation easing) join them on the shared pages, with each layout's own
  rows showing only while that layout is selected. Its four layouts cycle
  on Super+Shift+L and pick live from the bar's layout menu, as Hyprdrive
  does on Hyprland. The Hub picker gains Stacking where the compositor
  offers it, through a new stackingLayout capability, and each layout's own
  settings show only while it is selected. The wobble toggle drives both
  halves of the feel (the move spring and the elastic drag deformation);
  either half still has its own advanced row. Keys Umbriel cannot
  express are reported in the "cannot do" list instead of being hidden or
  dropped silently.
- **Oni connects agent harnesses to Ryoku tools and knowledge.** Choose a
  harness in Settings and use your Ryoku Account for context requests.
- **Ryoni and Oni are independent applications.** Their source, runtime,
  harness integrations and install/uninstall flows now live in
  [Ryoku-dev/ryoni](https://github.com/Ryoku-dev/ryoni). The desktop no longer
  bundles or starts them.
- **Oni is rebuilt around your own harness and models, with nothing hosted.**
  The daemon is `onid`, the command line `ryoni` and everything is set up in
  the new Oni app; `ryoku-oni` is gone with no alias. Context lookups read
  this computer and the shipped wiki only, and no Ryoku Account is needed.
  Oni stays off until you turn it on, and nothing of it runs while it is off
  (`oni/`, `docs/oni.md`).
- **The Gate gives your harnesses one model endpoint on this computer.** It
  speaks Anthropic Messages, OpenAI Responses and Chat Completions on
  `127.0.0.1:4102` and fails over before the first byte. It has no built-in
  provider list: it uses only the OpenAI-compatible endpoints you add (their
  key kept in Kura), the llama.cpp servers you list, and the sign-ins your
  harnesses already hold, which pass through untouched without Oni keeping
  them, Claude Code's and now Codex's. It is off by default. Connecting a
  harness while the Gate is on writes the Gate into its own config with a
  backup and a receipt, undone on disconnect, Gate off, Oni off, `onid retire`
  and package removal (on NixOS, run `onid retire` first). Ollama support is
  removed; local models come from llama.cpp (`oni/`, `docs/oni.md`).
- **Smart routing works with no decision model.** Each request is sorted light,
  standard or strong by rules, using the models' classes (your setting, size,
  listing or name), and a one-request tools test tells which models call tools.
  An optional decision model can refine the rules and never blocks an answer:
  TypeSafe's Jev or another System One endpoint, a classifier URL, or a small
  local `llama-server` with Julia-1 or Laya (under 600 MB, downloaded only when
  you ask). A decider off this computer stays off until you confirm that your
  last message goes to its host (`oni/internal/gate/`).
- **Chats with your harness run in Oni and survive closing the window.** Oni
  hosts each chat over ACP (omp and Hermes directly, Claude Code, Codex and pi
  through an adapter you install), in read-only, ask or auto mode. A harness's
  questions show as approvals on the desktop and in the chat, transcripts are
  kept redacted unless you turn `chat.history` off, temporary chats leave
  nothing behind, and a chat resumes after Oni restarts (`oni/internal/chat/`).
- **Ryoni has one rail, an Inbox and places.** The rail holds Chat, Inbox, Work,
  Bots and Oni, with Settings at the foot and the place's key action (New chat,
  New project, New bot) on top. The Inbox is the one feed of Oni's approvals, a
  harness's questions, your bots' questions and reports and memory suggestions.
  A high-risk approval can only be answered from its open card, where Deny is
  the main button; a bot's proposal makes nothing until you read it and press
  Create; Always allow and deleting a chat end with Undo. Oni's setup pages
  moved under Settings, and Keyboard and Zoom under Appearance
  (`oni/app/internal/app/`).
- **Chats fork, link and start chats of their own.** Fork any finished answer:
  the copy is exact where the harness can copy its own session (omp) and a recap
  otherwise, and the chat says which. A harness in a chat starts a child chat
  with `ryoni tool chat new` once you allow it; the child gets only its task, a
  mode no wider than its parent's, and its questions come to you. Drag a chat
  onto another, or type `@`, to give a message a short summary of it. A side
  panel shows what changed where the chat works and its family of chats, and
  review comments written on a diff go to the chat as one message
  (`oni/internal/chat/`).
- **Work reads your Git projects and makes worktrees.** Add a repository, see
  its checkouts, changes and history, make worktrees under Oni's data folder on
  a new branch, an existing one or detached, and switch branches. A switch or a
  removal is refused while a chat works in the checkout, or when it would lose
  changes. Commit and push stay in the terminal. Git runs with hooks, pagers
  and prompts off (`oni/internal/git/`, `ryoni work`).
- **Bots work for you while you are away.** A bot is a harness with a soul,
  memory in plain Markdown, a work folder, tasks, schedules and the Kura items
  you give it, run in the Shield. It runs on cron, once or by hand, or on an
  event: a loopback webhook with a secret header, or a battery, network, USB or
  session change. A question or a permission parks the run in the Inbox for up
  to 24 hours, and no answer counts as no. Nothing of a bot runs while it is
  idle: the shell holds the one timer. There are dreams, templates, quiet
  hours, monthly token limits and Kura grants (`oni/internal/bot/`, `ryoni bot`).
- **The Gate takes a key or a variable bound to its host in one press.** A key
  Kura holds that is not bound to the endpoint's host says so on the Models
  page and binds in one press after you prove the passphrase; the Gate may
  now send a variable too, never a login (`oni/internal/gate/`).
- **Oni can use your apps by element or by position.** `ryoni tool desktop`
  reads a window as an indexed tree, waits, clicks, sets fields, pastes, presses
  keys and takes window pictures with numbered marks, and `ryoni tool plan`
  runs a checked list of steps after one approval. Password managers are
  refused and shortcuts that lock, close or end the session ask every time
  (`oni/internal/system/tools/`).
- **Browser use is opt-in and ships with Ryoku.** Turn it on and Oni drives
  Obscura, a small headless browser (about 45 MB running), by default, or the
  full Chromium engine with `--engine full`. Both programs come with Ryoku, so
  Oni downloads nothing; it asks once per site and opens no control port on
  this machine (`oni/internal/browser/`).
- **Kura keeps keys, variables and logins sealed.** An agent uses an item
  through `ryoni http`, `ryoni run` or `ryoni fill` and never reads it. Each
  item is bound to hosts, programs or windows, a use outside them needs your
  passphrase, and the docs say plainly what it does not protect.
- **Oni runs a harness in the Shield.** Asks from the desktop run inside
  bubblewrap with your keys, browser profiles, history and Oni's own files
  hidden, and only the workspace and the harness's own folders writable. A
  harness can be switched to run open.
- **Only you answer Oni's approvals.** The Inbox, the desktop pop-up and the
  Ryoni app answer them; `ryoni` and the program that asked cannot. Reading
  another app's window asks once per app, like a screenshot.
- **Doctor moves Oni to its new layout once.** The ask history leaves
  `shell.json`, the retired `oni.screenAssistant` and `oni.voiceCommand` keys go, the request log
  becomes private, harness skills and hooks that still call `ryoku-oni` are
  refreshed while Oni is on, and old `ryoku-oni` binaries in `~/.local/bin`
  are removed (`cli/internal/doctor/reconcile_oni_layout.go`).
- **Ryostore installs with its bundled customisations.** Checkout deployments
  keep the executable and content together in the selected user data directory.
- **The overview keybind works on Umbriel.** The provider sent actions over
  Umbriel's socket in a retired `msg` form, which the compositor rejected, so
  Super+Tab opened nothing. It now sends the typed `action` request Umbriel
  accepts and names each argument the way the compositor expects
  (`wm/umbriel/client.go`).
- **Umbriel's shortcuts keep working after a settings save (#1071).** The
  generated bind table wrote every action with its argument glued on by a
  colon ("spawn:kitty"), which Umbriel reads as one unknown action name, so
  the compositor ignored 141 of the 195 generated binds and a save in the Hub
  left the desktop without shortcuts. The table now writes Umbriel's own word
  form ("spawn kitty"), the focus-follows-mouse row writes the enum Umbriel
  accepts ("sloppy" when focus follows the pointer, "off" otherwise), and a
  test fails if a colon form ever returns (`wm/umbriel/binds.toml`,
  `wm/umbriel/apply_wm.go`, `wm/umbriel/rebinds_test.go`).
- **The touchpad has its own pointer speed (#945).** `desktop.input.touchSensitivity`
  sets it apart from the mouse; unset, it follows the mouse sensitivity, so
  nothing changes until it is moved. niri writes it into its touchpad block;
  Hyprland, which has only one global sensitivity, pushes it to each touchpad
  as a per-device override at login and after every reload
  (`wm/hyprland/act.go`, `hyprland/modules/touchpad.lua`).
- **Ryoku Settings, Ryostore and the welcome window open at their size in any
  language (#981).** Hyprland and niri placed them by their window title,
  which the interface language translates, so on a non-English desktop they
  opened tiled. Each app carries its own Wayland app id now and the rules and
  the Hub's work-area fit match it (`hyprland/modules/window_rules.lua`,
  `wm/niri/config_rules.go`); niri also floats Ryostore at 1180x760, as
  Hyprland does.
- **Hyakki and Rashin no longer ship with Ryoku.** They live in their
  own repository now. The Alt+Space bar keeps web search, quick sums and
  downloads; its ask view, recent asks and the pinned answer bubble are gone,
  and doctor strips the retired `ask.bubble` keys from `shell.json` and removes
  a leftover `ryoku-rashin` package.
- **Updating clears Hyakki and Rashin away without losing anything.** Once,
  doctor stops their services, removes the `hyakki` and `ryoku-rashin`
  packages and moves their settings, sessions, memory, models, caches and any
  local builds into `~/.local/share/ryoku/retired/hyakki-rashin-<time>/`, each
  at its old path under the home, with a README. A Hyakki installed again later
  is left alone.
- **Hyakki replaces Rashin and Theia.** One native app, the Oni daemon and Oni
  Vision handle the assistant and its optional desktop features. The Hub and
  shortcuts open Hyakki rather than keeping the old assistant alongside it.
  Existing app data moves through a backed-up migration; the shared Ryoku
  vault, external models and local Git work stay in place.
  Migration refuses busy owners before retiring their units, and suppresses
  inherited activation for this user without changing other users. The first
  login keeps an explicit Off choice.
- **Tracked labels release retired font shapers.** Cached outlines no longer
  keep the old theme's loaded font maps alive.
- **Umbriel is a supported compositor, packaged from distribution and
  third-party repositories.**
  It speaks Umbriel's typed JSON IPC, reports caps and state, maps neutral
  actions to `umbriel msg`, writes the generated config from the neutral
  store and renders display layouts into `monitors.toml`. The compositor
  itself comes from Arch extra, Terra nightlies or UniversalRepository
  depending on the distribution, never from a Ryoku build, and the switch
  flows say so. The Hub's keybind legend reads the full shipped
  catalogue again. Refresh is converted from millihertz, bad values are dropped
  before they reach the config, and the pin, display-cycle and wheel-workspace
  chords now match the legend. Adaptive sync is hidden where the compositor
  cannot perform it. Rebinds, disabled chords and workspace families now reach
  the compositor from Settings. Keyboard layout, repeat and Num Lock settings
  reach the compositor, and switching between two layouts works live.
- **Wayfire support was removed.** Ryoku now supports Hyprland, niri and
  Umbriel;
  doctor moves an older Wayfire installation to a supported desktop before
  removing its retired variant.
- **Alt+Space no longer depends on Rashin.** The `shell.ask` shortcut opens the
  Rashin bar, whose web search and downloads work with Rashin off or absent,
  so it stays bound without `rashind` (`wm/binds.go` and its vendored copies).
- **Rashin runs Ask, Agents, Teams and Dreams on one native engine.** External
  ACP harnesses and team sign-in are gone; local models run on demand before
  free remote models. Learning is opt-in, and the app follows the desktop's
  four styles. Adapted engine work credits oh-my-pi (MIT).
- **Rashin sets each local model up for the computer it runs on.** It reads
  the model's GGUF header and the hardware (a discrete card before an
  integrated GPU, then the processor), picks context, offload and cache to
  fit, retries smaller when a load fails, and says before a download whether
  a model fits, splits, is too big or can't do Rashin's work. Models can be
  added from a Hugging Face repository or link, or a `.gguf` file, with the
  best quant preselected; each model's settings stay Automatic unless
  overridden (`ryoku/rashin/internal/localmodels/plan.go`, `hardware.go`).
- **Theia's and Rashin's long menus scroll inside the screen.** Theia's language
  and "..." menus and the Rashin app's pickers hold about ten rows, open on the
  side with room without covering their button, and scroll with the wheel and
  keys (`shell/quickshell/shell/modules/sight/`,
  `docs/lithic/library/go/kit/menu.go`).
- **Theia fixes or translates selected text by default.** In place keeps text
  in your language and corrects its spelling, grammar and punctuation, translating
  other languages instead. Failure toasts explain the model or paste problem.
- **In place copies terminal results instead of pretending to replace them.**
  The result stays on the clipboard with an explanation; no text or paste
  shortcut is sent to the terminal and no Undo is offered.
- **Theia's panel text sits where it should.** Tab labels share one baseline,
  pinned actions included, and sit centred with the selected tab in their
  track; More sheet rows have room around their description and keyboard
  focus, the follow-up text and caret line up, model names stay inside the
  footer, In place errors wrap to show their full reason, and the answer no
  longer shows through the sheet's corner
  (`shell/quickshell/shell/modules/sight/`).
- **Rashin's glance reads and writes in more ways for Theia.** It summarizes,
  deep reads, solves, makes a quiz, defines a word, rewrites, changes tone,
  smooths phrasing, sounds like you, says how a message reads, drafts three
  replies and gives a rough machine-writing check; `rashin glance --option
  key=value` tries each from a terminal
  (`rashin/internal/protocol/glance.go`, `rashin/internal/ask/glance.go`,
  `rashin/internal/daemon/glance.go`, `rashin/cmd/rashin/glance.go`).
- **English spelling and grammar checks are built in**
  Short passages with a typo stay on this computer, saved words keep their
  casing and work in every dialect, and checked words show without raw backticks
  (`rashin/internal/grammar/`, `rashin/internal/writing/`,
  `rashin/internal/daemon/writing.go`).
- **Rashin's 20 optional features start off and have their own Features settings**
  The Hub shows how many are on and opens the app to change them without starting it just to read settings
- **Ask's composer has a prompt library, Improve, writing tools and Analyze a
  file.** Type a slash for your prompts and built-in templates, improve or fix
  a draft with Ctrl+Z to undo, and attach a file with a question already
  written (`rashin/internal/prompts/`, `rashin/internal/app/chat/composer.go`).
- **Ask's writing review shows each replacement before you apply it, and Writing opens a menu of actions without a selected placeholder**
  Longer reviews scroll above the action row, and replacement previews use the same mono text as the explanations
- **Ask can read an audio file or a video link.** A recording becomes a
  transcript and a summary, and a video link gets a summary with key moments
  from its subtitles or its sound; only public internet links work, and
  downloads go through a guarded local proxy
  (`rashin/internal/media/`, `rashin/internal/ask/attach.go`).
- **Ask answers can be compared, shared and tidied away.** Ask two more
  models and keep the lane you like, turn an answer into a picture, ask again
  about an earlier picture, star or archive conversations and pick up where
  you left off (`rashin/internal/app/chat/compare.go`, `share.go`,
  `rashin/internal/app/pages/ask/list.go`).
- **Ask shows its search steps, mind maps and page previews**
  See what it searched and read, explore a mind map and choose whether a page it made can run scripts
- **Agents can use your own MCP servers and ask you to set something up.**
  Add a server with its sign-in and a health check, agents reach signed-in
  servers through a local proxy so they never see a token, and an agent that
  needs you shows numbered steps with Done and Skip (`rashin/internal/mcpservers/`,
  `rashin/internal/teams/approvals.go`).
- **Dreams can do deep research, and routines can run on a schedule on their
  own.** A research dream plans, gathers sources and presents a cited report,
  and a routine can ask a question or start a dream, with a record of every run
  (`rashin/internal/teams/dream.go`, `routines.go`, `runs.go`).
- **Rashin has Collections, About you and Disk care.** Save answers and
  excerpts, check saved links against public addresses only, chat with a whole
  collection that loads 20 items at a time, tell Rashin your name and how you
  like answers, and see what agents keep on disk and clear it safely
  (`rashin/internal/collections/`, `rashin/internal/app/pages/index/`,
  `rashin/internal/daemon/disk.go`).
- **The shortcut list has Theia in place, and Sight's rows read Theia.** Right
  Ctrl tapped three times with text selected, read by the shell daemon like the
  other two gestures (`wm/binds.go`).
- **Fedora and Void can install Theia's reading voice on request**
  English writing checks need no extra package on any edition
  (`fedora/packages/translations.tsv`, `void/packages/translations.tsv`).
- **Rashin answers screen captures through a quick glance.** `glance` runs a
  temporary Ask with no tools on Rashin's fast route, or on the harness Ask
  uses with the model set for it; local Ollama and llama.cpp models count when
  their server reports vision, pictures over 8 MiB are scaled down instead of
  refused, a kept capture conversation keeps its picture, answers name the
  user's language instead of guessing it from the capture, translations name
  their source and target, and `rashin glance` tries it from a terminal
  (`rashin/internal/daemon/glance.go`, `rashin/internal/ask/glance.go`,
  `rashin/internal/protocol/glance.go`, `rashin/internal/gateway/local.go`,
  `rashin/internal/attachment/shrink.go`).
- **The shortcut list carries gestures the shell daemon reads itself.** A
  daemon row is a key tapped a number of times or held while highlighting,
  chosen from a short list of modifiers (`GestureKeys`); it shows on every
  window manager and is never written into a compositor's config
  (`wm/binds.go`).
- **Hyprdrive, an optional overview and the Mosaic layout, for Hyprland.** Off
  until it is turned on in Settings > Windows > Hyprdrive, which first lists
  every shortcut it adds and every Ryoku one it would replace; a shortcut that
  replaces one stays off until turned on, and each takes new keys there. The
  provider writes one fenced block at the end of `~/.config/hypr/user.lua` and
  gives the file back byte for byte when it is off. Mosaic joins the tiling
  layouts in Window behaviour while it is on, its chrome follows the style, it
  numbers desktops in Ryoku's blocks of ten, and its keys follow the keymap
  (`ryoku/wm/hyprland/hyprdrive.go`, `hub/quickshell/pages/Hyprdrive.qml`).
- **Cycling a desktop's layout keeps the other desktops' Mosaic choices.** A
  layouts file Hyprdrive cannot read is an error, not an empty file that the
  next write replaces (`ryoku/wm/hyprland/hyprdrive.go`).
- **A remembered Mosaic layout falls back to Split while Hyprdrive is not
  loaded.** Per-display tiling no longer hands Hyprland a layout it does not
  know after the plugin is turned off or fails to load (`ryoku/wm/hyprland/act.go`).
- **A Hyprland plugin can build from a branch other than its repository's
  default.** A plugin entry's `Branch` is the branch the rebuild reads
  `hyprpm.toml` from and builds without a pin (`ryoku/wm/hyprland/config_plugins_build.go`).
- **A settings row can depend on several settings at once.** `when` with more
  than one key requires all of them (`when.also`), and a row hidden by one leads
  a search to the setting that hides it (`hub/quickshell/components/SettingsPage.qml`).
- **Lithic's ChordField can record modifiers alone.** With `modifiersAlone`,
  holding Super+Alt and letting go records `Super+Alt`
  (`docs/lithic/library/qml/Lithic/ChordField.qml`).
- **Ask and the Agent chat no longer fetch images from a reply or open
  arbitrary links.** Images in an answer show as their alt text, so a reply
  cannot make the shell call out to a host, and only web and mail links open
  (`shell/quickshell/shell/modules/ask/`,
  `shell/quickshell/shell/services/lib/markdown.js`).
- **Rashin names why Claude Code's adapter failed to start.** An agent error now
  carries the adapter's own reason (the log's last line only for a bare internal
  error, never a lone brace), `claude-agent-acp` is preferred over the
  deprecated `claude-code-acp`, and an adapter whose bundled Claude never
  installed runs on the Claude Code already on the box
  (`rashin/internal/harness/`).
- **Two-battery laptops read the combined charge.** The daemon's battery
  frame takes level, state, rate and time from UPower's aggregate (then the
  active pack, then the first), keeps presence, health and capacity on the
  physical pack, and the popout only says On AC when the adapter is plugged
  in (`ryoku/shell/ipc/battery.go`).
- **Fedora and Void install every library Rashin and the voice engine are
  built to expect.** The RPM specs and the Void template name the full Wayland,
  Mesa and GCC runtime sets the Arch recipes depend on, and the Void gate no
  longer asks for a package that is gone
  (`fedora/packages/rpm/ryoku-rashin.spec`, `void/packages/srcpkgs/ryoku-rashin/template`).
- **Fedora and Void know the voice engine again.** `ryoku-dictation` has its
  translation rows and is a dependency of `ryoku-desktop` on both, and the rows
  Voxtype left behind are gone (`fedora/packages/translations.tsv`,
  `void/packages/translations.tsv`).
- **Updating a source checkout no longer leaves a CMakeFiles folder at its
  root.** The SPIRV headers check runs cmake's package probe in a scratch
  directory (`ryoku/dictation/deploy.sh`).
- **Updating no longer stops at the voice engine on a box without the SPIRV
  headers.** The deploy check, the package recipes and the build host list now
  name `spirv-headers` (Fedora `spirv-headers-devel`, Void `SPIRV-Headers`),
  which ggml's Vulkan backend needs to configure
  (`ryoku/dictation/deploy.sh`, `release/packages/ryoku-dictation/PKGBUILD`).
- **Both island gears open Kairos settings.** The separate control below the
  tiles opens Ryoku Settings.
- **Ryoport opens on checkout boxes with an older desktop package.**
  Its verified native release replaces the retired launcher without taking
  files away from the installed package
- **Checkout updates leave brand images and npm defaults ready for packages.**
  Identical unowned copies no longer block a later system upgrade
- **The bar's battery, brightness and volume readouts come from the shell
  daemon.** UPower, the panel backlight and the PipeWire default levels are
  read once in Go and streamed on the `battery`, `backlight` and `audio`
  bus topics; the QML services are views of those frames, so the shell
  tracks no extra D-Bus devices, the brightness fader lost its 1.5s poll and
  the volume OSD needs no PipeWire object
  (`ryoku/shell/ipc/battery.go`, `ryoku/shell/ipc/audio.go`,
  `ryoku/shell/quickshell/shell/services/Battery.qml`).
- **Stopping voice typing keeps the text field focused**, held shortcut modifiers
  no longer turn typed text into workspace actions, and typing follows the
  desktop keyboard layout in native and XWayland apps
- **Voice typing survives Hyperion updates**, doctor keeps the source-installed
  engine when an older desktop package is still installed
- **Voice typing is Ryoku's own.** A new `ryoku-dictate` daemon records the
  microphone over PipeWire, transcribes on the machine with transcribe.cpp
  (Parakeet or Whisper on ggml) and puts the words into the focused window, by
  paste or by typing through the Wayland virtual-keyboard protocol. Voxtype, its
  AUR package, its Python config editor, the Redux adapter and the cava meter
  behind the voice card are gone. Models download separately in Settings and
  the engine starts on demand. `Super + grave` is unchanged, see
  `docs/dictation.md`.
- **The desktop and apps now render in Geologica, the brand UI face.** A new
  ttf-geologica package ships the same cuts the shell and Hub embed, and it is
  the default for GTK, Qt and the shell on every edition; the terminal keeps
  its own face (`release/packages/ttf-geologica`,
  `void/packages/srcpkgs/ttf-geologica`,
  `fedora/system/extras/ryoku-install-extra`, `system/packages/base.packages`,
  `ryoku/shell/ipc/matugen.go`, `ryoku/ui/Singletons/Tokens.qml`).
- **Rashin has Dreams: a team that works until what you asked for is built.**
  You are the CEO; a manager agent interviews you about the design and the
  task, hires the members it needs on harnesses the dream is signed in to,
  hands out pieces, has them reviewed and tested, and presents the result
  with evidence. Accept ends the dream, notes send the team back to work. A
  dream runs without confirmations and without a token cap unless you set
  one, keeps its own folder under `~/Dreams`, hidden from every other team,
  and stops to ask if the manager stalls for six turns. Rashin's danger
  floor still asks and sudo never runs; a dream has no device access such as
  flashing a board. Parts of the manager's instructions are adapted from
  Paperclip (MIT) (`rashin/internal/teams/dream*.go`, `rashin dreams`).
- **Scrolling fast through Rashin's Settings no longer lags.** A frame lays
  out only the groups on screen instead of all of Teams, Memory or Skills,
  reads the app state without copying it and stops redrawing the sidebar's
  icons, about half the time and a sixth of the memory per frame
  (`rashin/internal/app/pages/settings/blocks.go`).
- **Rashin shows each provider's logo.** Settings > Providers, the Ask model
  menu and the Agents harness picker lead each provider and harness with its
  mark from lobe-icons, drawn in Rashin's own ink and brighter under the
  pointer; a provider lobe-icons has no mark for shows its initial
  (`rashin/internal/app/look/logos`, `bin/ryoku-dev-sync-provider-logos`).
- **Rashin's Ask can answer through Codex, Claude Code or omp.** Settings >
  Ask > Answer with picks Rashin's providers or any installed harness; new
  asks in the app then run on that harness with its own models in the
  composer, which says what answers. Read only, Ask first and YOLO still
  decide what it may change, and in Read only the harness runs in a sandbox
  that keeps the whole computer read-only, so a harness that writes without
  asking changes nothing either. A harness that cannot start says why, and
  asks from the bar and the terminal stay on the providers
  (`rashin/internal/harness/ask.go`, `rashin/internal/daemon/sandbox.go`).
- **Rashin lists every model a provider serves.** Each provider's own listing
  is read, with your key or none where it is public, kept for six hours and
  merged with Rashin's picks, so NVIDIA shows its whole free catalogue and
  OpenRouter its 454 models, 15 of them free. A model counts as free only when
  its listing says so, and Auto, Fast and Smart use only free models whose tool
  support is known. Seventeen free providers came in from the free-provider
  lists (`rashin/internal/gateway/discover.go`).
- **Settings > Providers says how much of each free allowance is left.** A
  folded provider gets one line such as "Free tokens today: 412,300 of
  500,000 left, as of 2 min ago" or "Credits: $4.21 of $10 left", and the
  unfolded one lists every window with where it came from beside what
  Rashin sent there today and this month. Figures come from the providers'
  rate-limit headers, from OpenRouter, DeepSeek, SiliconFlow and Pollinations
  account endpoints (read at most every ten minutes, only while Providers or
  the Ask model menu is open, or on Test), and otherwise from the limits the
  free-provider lists document (`rashin/internal/gateway/limits.go`).
- **Kairos looks and works like Android 17.** Quick settings is a full shade
  now, with paged tiles you can move, resize, add and remove, brightness and
  volume sliders, the media control, grouped notifications and a power menu
  (`shell/subshells/kairos/qml/quicksettings`, `qml/kit`).
- **The Kairos island shows what changed.** Volume, mic and brightness
  changes widen the clock into a level bar, new notifications drop out of it
  as cards you can act on, and a dot says when something is unread or the
  screen is recording. Both have a switch in Kairos settings.
- **Kairos quick settings stays open until you click outside it.** The pointer
  wandering off no longer closes it, and `ryoku-shell ipc call kairos
  quickSettings` opens it from a keybind.
- **Hovering the Kairos island opens Android's first pull.** A large clock
  with the date, battery and today's weather, and five round chips you can
  toggle right there. The date wheel is gone.
- **Kairos moves at your screen's refresh rate.** The island, shade, launcher,
  tiles and switches grow and settle the way Android 17 does on every frame,
  so a 144 or 165 Hz screen no longer sees it step at about 60, and reversing
  a hover keeps its momentum.
- **Edit Kairos tiles the Android way.** Drag tiles to reorder them, drag a
  tile's handle to resize it, drag it to the top to remove it, and choose the
  chips, weather and battery the island shows when you hover it.
- **The Kairos music bubble opens on hover.** Rest the pointer on it and it
  grows straight into the now-playing panel; a click raises the player. The
  peek size setting is gone.
- **Kairos settings look like Android's large-screen Settings.** A searchable
  list of categories with live summaries beside the selected page, and the
  window opens without a stutter or a flash of text.
- **The Kairos island is one liquid body.** The music bubble buds out of the
  clock, melts into it up close and jiggles as it moves, and opening the
  island no longer redraws its text every frame.
- **The Kairos launcher is an app drawer.** Super+Space grows the island into
  a search field, the five apps you open most and every app in a grid, with
  arrow keys and a right-click menu for each app's own actions. Kairos
  settings, the music island and the Wi-Fi, Bluetooth, Display and Sound
  pages share the same look.
- **Rashin is rebuilt as Ryoku's optional AI system.** Its free-model router,
  read-only Ask agent, external coding harnesses, project and system Index,
  command line and Lithic app now share one socket-activated daemon.
- **Rashin remembers you.** Once you say yes in Ask, Rashin learns facts about
  you and your projects from quiet conversations, keeps them as plain
  Markdown in the vault (`memory/rashin/`) and gives Ask, agents and teams
  what helps: a short card about you, the facts that fit the question, and
  tools to search, remember and forget. Temporary conversations leave
  nothing behind (`rashin/internal/memory`, `rashin/internal/ask/memory.go`).
- **Rashin memory can use Hindsight or Honcho.** Hindsight is set up on this
  computer with `uv` from a hashed lock, or reached at an address; Honcho at
  an address. `ryoku-rashin` now ships the MIT Hindsight Go client and
  validator.v2 (Apache-2.0), listed in NOTICE, and installs
  LICENSE.validator (`rashin/internal/memory/external.go`).
- **Rashin credits the projects its memory adapts.** `rashin/NOTICE` has a
  block for each source of the code and prompts the memory took, from Hermes
  Agent, OpenClaw, Hindsight, nanobot, PicoClaw, Engram, OpenAI Codex, mem0,
  Letta and Letta Code, and the package installs `LICENSE.apache-2.0` beside it.
- **Every Rashin model has Superpowers, OpenSpec, Spec Kit and Elephant and
  Goldfish built in.** Ask, agents and team members are told the sets that
  are on and search and read them with the `skills` and `skill` tools; a team
  lead is pointed to Elephant and Goldfish for designs and to Spec Kit or
  OpenSpec for larger features, and team sandboxes see the skills read-only.
  Sets turn off for every model or per team (`rashin/internal/skills`).
- **`rashin skills` lists, searches and reads the built-in skills**, and
  `rashin skills setup speckit [dir]` puts Spec Kit's scripts and templates
  into a project that lacks them (`rashin/cmd/rashin/skills.go`).
- **Rashin credits the skill sets it ships.** Superpowers, OpenSpec, Spec Kit
  and Elephant and Goldfish are vendored unchanged from pinned commits in
  `rashin/internal/skills/sets`, which `bin/ryoku-dev-sync-rashin-skills`
  rebuilds; `rashin/NOTICE` has a block for each, and the package installs
  their licenses as `LICENSE.superpowers`, `LICENSE.openspec`,
  `LICENSE.speckit` and `LICENSE.egm`.
- **Teams remember between runs.** A team keeps facts of its own, a routine's
  run starts with the last run's report, and what a team learns about you
  waits in the Inbox as a suggestion (`rashin/internal/teams/hooks.go`).
- **`rashin memory` reads and changes memory from a terminal**: status, list,
  search, add, forget, card, past conversations and learning now
  (`rashin/cmd/rashin/memory.go`).
- **Rashin has a Teams mode.** A team is a lead and up to five more agents
  with one purpose and a folder of its own; give it a task and it works in an
  ordinary agent session, hands pieces to its members and leaves a report in
  the Inbox. The Teams button or Ctrl T switches the app to it
  (`rashin/internal/teams`, `rashin/internal/app/pages/teams`).
- **Teams keep credentials their agents never see.** Values are sealed in
  Rashin's credential vault under a key kept in the login keyring, and Rashin
  adds them to a request or a mail itself, only for allowed hosts and after
  you approve the exact action. A request can save its answer into the
  team's folder (`rashin/internal/vault`, `rashin/internal/teams/egress.go`).
- **Team agents run in a sandbox.** Each one runs in bubblewrap with the
  filesystem read-only except its team folder, Rashin's state and the keyrings
  hidden, and its own socket that serves only its own tools
  (`rashin/internal/sandbox`, `rashin/internal/daemon/sandbox.go`).
- **Team agents can no longer reach your computer's daemons or desktop.**
  Every Rashin sandbox (team agents, harness Checks, team screen apps and a
  Read only Ask) now sees an empty `/run`, so the Docker, libvirt, system
  bus, Tailscale and systemd sockets are gone from it, and Nix's, Incus' and
  LXD's sockets are hidden too. Programs inside run through `rashin scope`,
  which on Linux 6.12 or newer keeps them from other programs' hidden
  sockets, such as your desktop's X server, and from signalling anything
  outside; Settings > Teams says when the kernel is too old. Names still
  resolve, and the network stays shared (`rashin/internal/sandbox`,
  `rashin/cmd/rashin/scope.go`).
- **Team agents never see your secrets.** Every team sandbox and harness Check
  always hides SSH and GPG keys, password stores, keyrings, git and `gh`
  credentials, cloud CLIs, package registry tokens, browsers, mail and chat
  apps, shell histories, Rashin's own state and every harness's own state,
  whatever the hidden list says, and a team agent starts without the login
  session's environment. Settings > Teams > Sandbox shows that list as fixed
  lines above your own (`rashin/internal/protocol/types.go`,
  `rashin/internal/daemon/sandbox.go`).
- **Teams sign in separately.** Each team runs each of its harnesses in a
  home of its own, so a team can no longer change your own omp, hermes or
  claude setup, nor read or change another team's. A team's Settings tab
  opens a harness's sign-in or setup in its home, and a setup can start from
  another team's config, never its login; a task of a team that is not
  signed in waits with Sign in for Teams in the Inbox. While a task runs,
  the home's instructions, config, skills, memories and extensions are
  read-only, and before each one Rashin puts them back as you signed them in,
  moves what a run added into a quarantine and tells you once
  (`rashin/internal/harness/teamhome.go`).
- **Rashin keeps secrets out of its logs and team agents out of other
  indexes.** Session logs are scrubbed of vault values, provider keys and
  token-shaped secrets after every turn, split ones included, and the old
  ones once; a team agent reads only the indexes inside its own folders and
  is no longer sent to the vault its sandbox hides (`rashin/internal/redact`,
  `rashin/internal/session/scrub.go`, `rashin/internal/daemon/indexscope.go`).
- **Teams can work on a schedule.** Routines give a team a task on a cron
  schedule; while one is on the daemon stays up and `rashind-routines` wakes
  it after a login or a reboot (`rashin/internal/teams/schedule.go`).
- **Activity says who did what.** An append-only ledger records every task,
  approval, credential use and failure by you, a routine, an agent or Rashin,
  and marks what happened while no window was open
  (`rashin/internal/teams/ledger.go`).
- **Rashin's app has a new layout.** A sidebar that folds to a rail, one
  reading column for questions and answers, and every page in the same frame
  with one search field (`rashin/internal/app`).
- **Rashin's app draws Material Symbols Sharp.** Every icon in the app comes
  from Lithic's `symbols` package, and the current destination in the sidebar
  shows its filled icon (`rashin/internal/app/look/icons.go`).
- **Rashin's app has a Contrast and a Tint.** Contrast (Standard or High)
  sets the stones further apart and Tint (Off, Low or Medium) gives them a
  touch of the wallpaper colour; Rashin starts on Standard and Low, and a
  change restyles the open window at once (`rashin/internal/app/state`).
- **Rashin's app takes Lithic's new type and selection.** Text is set in
  Geologica and literal data in Martian Mono, both embedded in the app, and
  the selection is a solid fill near the text colour without the side blade
  (`rashin/internal/app`).
- **Rashin can serve its providers to other programs.** Settings > Local API
  or `rashin api on` gives an address and a key in the shape of OpenAI's API,
  so an editor or another agent uses the same free models, keys and failover.
  It listens on this machine only, answers nothing without the key, and
  keeps the daemon running while it is on (`rashin/internal/gateway/api.go`,
  `rashin/internal/daemon/api.go`).
- **Rashin's app works with the desktop around it.** Attach, Add project and
  Add folder open the system file chooser, Ctrl V attaches an image from the
  clipboard, and a desktop notification says when an agent asks, fails or
  finishes while the window is not in front (`rashin/internal/app/desktop`).
- **The composer does more with the keyboard.** Up brings back what you sent,
  `/` lists the harness's commands, each conversation keeps its unsent text,
  and Settings > Keyboard lists every shortcut (`rashin/internal/app/chat`).
- **An empty Rashin page says what to do next.** A new ask shows which
  providers can answer, the Agents board lists where a session can work or how
  to install a harness, and an empty sidebar list says what it will hold.
- **Rashin takes any file you attach.** Ask sends a picture to a model that
  reads pictures and says which providers have one when none is in use, and
  writes a text file into the question. An agent gets pictures as pictures and
  every other file as a link it opens itself. A follow-up that waits in the
  queue keeps its attachments, and so does asking again
  (`rashin/internal/attachment`, `rashin/internal/ask/attach.go`).
- **Text in a Rashin answer can be marked and copied.** Any paragraph,
  question or block of code, with the pointer. A second press takes a word, a
  whole path or a whole command, and the message menu copies the marked words
  or quotes them in the reply (`rashin/internal/app/chat/inline_select.go`).
- **A waiting agent can be answered from the keyboard.** With nothing typed,
  Enter allows once and Escape refuses, and the composer says so. Words in the
  field are still a message (`rashin/internal/app/chat/permission.go`).
- **Ask can be allowed to change things.** A conversation in the app is Read
  only, Ask first or YOLO, picked in its composer. Ask first shows each command
  or file change and waits for you; YOLO runs them and still stops at a
  destructive command. A changed file keeps its earlier version, and asks from
  the bar and the terminal stay read only (`rashin/internal/ask/act.go`).
- **Agents ask as much as you choose, from the composer.** Ask before changes,
  ask every time or YOLO, on the Agents board and in every session, and the
  same choice in Settings (`rashin/internal/app/env/approvals.go`).
- **A session shows what its harness will really use.** Its model, mode and
  every option the harness offers, such as how hard to think, are there when
  the session opens, not after the first prompt. A long model list is searched
  by typing, and the Agents board and Settings show the harness's own setup,
  for omp the model behind each role (`rashin/internal/harness/setup.go`,
  `rashin/internal/app/look/picker.go`).
- **Every Rashin request knows where it runs.** Ask is told what Rashin is and
  how it is reached, and an agent hears before its first prompt that it runs
  on Ryoku, where the vault is, and that its folder has a built-in code search
  with the commands to use it (`rashin/internal/brief`).
- **The folder an agent works in is indexed by itself.** Starting a session in
  a repository registers and refreshes its index, so `rashin search` answers
  there at once, by meaning too (`rashin/internal/daemon/brief.go`).
- **Run runs a proposed command in the conversation.** No terminal opens: the
  command runs in the background, its output shows as it comes with the time
  it has taken, Stop ends it, and Ask answers from what it printed. A small
  icon still opens a terminal, and a command that asks for a password goes
  there (`rashin/internal/ask/run.go`, `rashin/internal/app/chat/answer.go`).
- **Commands Ask runs show their output while they run.** One that takes more
  than a moment unfolds and prints as it goes, not all at once at the end.
- **The daemon makes way for an update by itself.** A running `rashind` kept
  serving old code for as long as the app stayed open. It now exits once its
  program was replaced and nothing is running, and the app reconnects to the
  new one (`rashin/internal/daemon/replaced.go`).
- **Answers read more calmly.** Lines stand further apart, list items too,
  and a name written as code sits in the sentence without gaps around it. A
  command an answer offers to run is shown once, in one slab with its Run
  button, where the text mentions it (`rashin/internal/app/chat/reading.go`,
  `answer.go`).
- **`ryoku-app` hands a target to any role.** `ryoku-app files -- ~/Work` opens
  the chosen file manager at that folder (`shell/scripts/ryoku-app`).
- **Prowl and the Rashin 1 lanes are removed.** Rashin no longer carries the
  Prowl gateway, web dashboard, Hermes setup, terminal recipes or command
  learning.
- **Ryoport now updates as an independent app.** `ryoku update` follows its
  signed release package without reinstalling a removed copy or downgrading a
  newer build. Doctor adopts existing installs and remembers the old installer
  opt-out before removing its retired `ryovm.desktop` override.

### Fixed
- **The Music widget's video and GIF chooser fits the Stage drawer (#1000).**
  It opened at a fixed desktop size inside the narrow drawer and was cut
  off; it now covers the drawer page and shrinks its card to fit.
- **The launcher draws fog as a cloud over mist lines, like Shima (#922).**
  It showed three bare lines while Shima showed a fogged cloud for the same
  weather; the launcher now uses the pill's fogged-cloud glyph.
- **Removing a palette bridge integration can no longer get stuck.** A file
  the user had already deleted, or a Zen profile that was gone, stopped the
  removal before it updated its list of owned files, so every later try
  stopped at the same place. A missing file now counts as removed, a file that
  will not go stays listed for the next try, and the list always matches what
  is left (`palette-bridge/remove-integrations.sh`).
- **Rashin's menus, pickers and dialogs work from the keyboard.** Its vendored
  Lithic Gio kit still held the popover that pulled focus back every frame;
  the re-vendored kit chooses in pickers and menus with the keys, focuses a
  dialog's first control and closes on Escape in order
  (`rashin/vendor/github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit`).
- **Rashin's composer takes the pointer and the keyboard.** An invisible drop
  area covered it, so no click reached the text, attach, the model or the
  harness. Typing also went nowhere after a menu, the search field or a
  dialog closed, and after a shortcut changed the page
  (`rashin/internal/app/chat`, `rashin/internal/app/look/overlays.go`).
- **Rashin's switches change what they name.** "Use this provider" sent back
  the value it already had, and the provider list no longer reorders under the
  pointer while a row is open (`rashin/internal/app/pages/settings`).
- **The harness picked for a session is the one Settings shows.** The Agents
  board, the new session dialog and Move to Agent now all set the default
  (`rashin/internal/app/env/harness.go`).
- **Fields in Rashin can be seen before they are pressed.** The composer and
  the search fields on the work pane keep a hairline at rest; a wallpaper
  palette does not show one tone step as an edge (`docs/lithic/palette.md`).
- **Rashin's answers show names and paths as written.** `XDG_RUNTIME_DIR`,
  `snake_case` and `*.go` lost their marks to italics. Long addresses, long
  commands, text without spaces and table cells were cut at one line; they
  wrap now. Emphasis shows on a font with no italic, an address written out
  is a link, and a long answer no longer drops frames
  (`rashin/internal/app/chat/inline.go`, `inline_layout.go`).
- **A question no longer vanishes from its own transcript.** The first events
  of a new session could be wiped when its replay arrived after them
  (`rashin/internal/app/state/store.go`).
- **Escape no longer refuses an agent's request by accident.** It did so
  whatever it was pressed for, with words in the composer included.
- **Agent sessions are named after what you asked.** Every one whose harness
  sent no title read New session (`rashin/internal/daemon/sessions.go`).
- **A short conversation stands at the top of its pane.** Opened from the
  home page it hung from the bottom with a gap above it
  (`rashin/internal/app/chat/scroll.go`).
- **Settings scrolls from anywhere in its pane.** The wheel only moved it
  with the pointer over the middle column.
- **What Rashin opens comes up in front of it.** With the window floating, a
  terminal, a folder, a file or the file chooser opened underneath it, took
  the keyboard and could not be seen, so Open a terminal here looked dead. The
  new window is now placed in front (`rashin/internal/app/desktop/front.go`).
- **Open the folder opens the file manager.** It asked the desktop what opens
  a folder, which can be a terminal. It now uses the file manager chosen for
  Ryoku (`rashin/internal/app/env/launch.go`).
- **Ask runs the everyday read commands itself.** `head -20`, `tail -5`,
  `2>/dev/null`, `2>&1` and a bare `~` were taken for changes, so a question
  like which file is largest ended in a command for you to run, marked
  Changes files (`rashin/internal/ask/command`).
- **An answer no longer offers a folder as a command.** Naming `/proc` or
  `/dev/null` in passing made buttons that opened or ran them
  (`rashin/internal/ask/answer.go`).
- **Ask set to act runs the command instead of handing it to you.** A
  command it could not prove harmless was turned down whatever the setting,
  so with YOLO on it still ended in a command for you to run. The setting
  decides now: it runs, or asks first. A model that proposes out of habit is
  told once to run it itself (`rashin/internal/ask/act.go`).
- **Ask finishes the slow reads.** `find ... -exec du` and `xargs du` count as
  reads, and a command gets two minutes where it had fifteen seconds, so
  "which file is largest" is answered with the file
  (`rashin/internal/ask/command/readonly.go`).
- **A command that names a credential never runs from Ask.** Not with YOLO
  either: what a command prints is sent to the model.
- **Run in terminal shows what it runs.** The window showed nothing until the
  command finished, which for a slow one looked dead. The command is printed
  first, as if typed, and a failure says its exit status
  (`rashin/internal/app/env/launch.go`).
- **The last change of an answer is always drawn.** One that arrived while
  the window was drawing could stay off screen until the pointer moved: the
  end of a turn, or the app coming back after the daemon restarted
  (`rashin/internal/app/shell/redraw.go`).
- **The send button turns back from Stop by itself.** After a turn it stayed
  on Stop until the pointer moved (`rashin/internal/app/chat/composer.go`).
- **Opening an agent session by its id opens it in Agents.** `rashin-app
  --session <id>` and `rashin open --session <id>` showed it as an empty ask.
- **Doctor no longer fails every update over Ryoport's files.** When the
  installed `ryoku-desktop` still ships Ryoport, doctor leaves it with a note
  instead of a refused `pacman -U`, and a first install now says install
  (`cli/internal/apprelease/install.go`).
- **Rashin's index reads C and C++.** Classes, structs, enums, functions and
  `Class::method` definitions with their class, a header with C++ in it read
  as C++, and `find` giving the definition before the declaration. An index
  built before rereads only those files on its next refresh
  (`rashin/internal/index/extract/cfamily.go`).
- **Agents get Rashin's tools.** Every agent session is handed Rashin's own
  MCP server with the code search, its goal and its screen, and its brief says
  which languages the index holds (`rashin/cmd/rashin/mcp.go`).
- **An agent's subagents stand in a box of their own.** Running or done, it
  says how many work, finished or failed and for how long, and unfolds to each
  subagent's steps and answer, from omp's task tool and Claude Code's Agent
  calls (`rashin/internal/app/chat/agents.go`).
- **`/goal` keeps an agent at work until the goal is done.** Rashin starts the
  next turn itself until the agent reports the goal done or blocked or the
  turn budget runs out; pause, stop and clear sit over the composer
  (`rashin/internal/daemon/goals.go`).
- **An agent can use apps on a screen of its own.** Once you agree it gets a
  hidden desktop where it opens, clicks and types; you can watch it in the
  side panel or full size, take it over and hand it back, and it hands it to
  you for a sign-in (`rashin/internal/screen`, `wm/niri/nest.go`).
- **A finished turn folds its work.** "Worked for 2 min 14 s" stands for the
  steps, thoughts and subagents behind the answer and unfolds to them
  (`rashin/internal/app/chat/fold.go`).
- **A running turn says how long it has worked.** From three seconds on the
  mark under the transcript reads "Working for 12 s", so a quiet stretch
  between steps no longer looks hung (`rashin/internal/app/chat/view.go`).
- **A row in Rashin stops glowing when the pointer leaves the window.** The
  hover stayed lit until the pointer came back (`rashin/internal/app/look`).
- **Ryotunes picks floating or tiled itself.** Its own setting decides on niri
  and Hyprland alike, and its mini player always floats, so the desktop no
  longer forces a floating rule on it (`wm/niri/config_rules.go`,
  `hyprland/modules/window_rules.lua`).
- **English no longer parses a catalog of itself.** `en.json` maps every
  string to itself, and every QML process (shell, Hub, Ryogami picker,
  RyoStore) spent about 20 MB holding it; English now skips the file and
  returns the keys (`ui/Singletons/I18n.qml`).
- **Rashin's agent only holds memory while you use it.** The chat agent starts
  when a chat opens and leaves two minutes after the last one closes, then
  loads the same conversation back next time (`rashin/backend/ws.go`).
- **Prowl's gateway runs only when something needs it.** It stops 15 minutes
  after its last use, and the Hub's Rashin page can keep it running for other
  apps (`rashin/backend/gatewaydemand.go`).
- **The warm provider process leaves when idle.** It starts with the first
  window action and exits after 30 s without one, so an idle desktop keeps
  only the provider's event watcher (`wm/warm.go`).
- **Window actions reuse one provider process.** Each compositor provider has
  a `serve` verb, and the daemon keeps one warm, so a dock click or a
  workspace switch no longer starts a provider process (`wm/serve.go`,
  `wm/warm.go`).
- **Rashin's shell commands use `ryoku-shell ipc`.** Its GUI map, QS Bar
  command block and skills name `ryoku-shell ipc call`, it probes the QS Bar
  catalogue only while QS Bar is active, and its read-only classifier knows the
  new verb (`rashin/backend`).
- **Grok's weekly meter drops an old reading once a newer one says otherwise.**
  A newer non-weekly or ended allowance in Grok's log let the collector fall
  back to the last weekly reading it had kept, so a spent week could keep
  showing as full; the meter's corners follow the style too
  (`rashin/usage/grok-usage`).
- **Codex limits come from OpenCode only when you turn it on.** The Codex CLI's
  own login answers first, and reading through OpenCode's ChatGPT login is a
  QS Bar switch (Widgets, AI usage, off by default); its token only ever goes
  to ChatGPT (`rashin/usage/codex-usage`).

### Added
- **The AI usage Codex card reads its 5 h and weekly limits from OpenCode.**
  When OpenCode is signed in to ChatGPT, the card shows both windows as bars
  and does not need the Codex CLI; Codex's own login remains the fallback. The
  Codex bar chip shows both percentages and their reset countdowns.
### Changed
- **The brightness keys move by the step Ryoku Settings names.** The media-key
  binds on Hyprland, niri and Wayfire pass `up`/`down` instead of a literal 5,
  so changing the step needs no compositor reload or config rewrite; the
  explicit `+N`/`-N` forms still work for scripts
  (`hyprland/modules/binds.lua`, `wm/niri/config_binds.go`,
  `wm/wayfire/config_binds.go`).

### Added
- **The AI usage widget tracks Grok.** A new `grok-usage` collector sums the
  Grok CLI's finished turns from its local session logs, once each, into the
  same cache the other agents use, and reads the weekly plan limit (percent
  used, reset and tier, as `/usage` shows it) from the last reading Grok's CLI
  logged. Grok gets a bar chip ("Grok 5% · 5d 4h") and a panel card with the
  weekly meter and pace, tokens and API value today, the last seven days and a
  per-model breakdown. With no current reading the chip shows today's tokens
  instead. Tick it under Widgets, AI usage, Tools (`rashin/usage/`,
  `shell/services/AiUsage.qml`, `qsbar`, `orpheus`).

### Added
### Fixed
- **Ryotunes 1.2.8 opens floating again, and its mini player stays tiled.**
  The app now maps with its own `ryotunes` app id instead of Quickshell's, so
  the rule that matched Quickshell plus the title stopped firing; Hyprland and
  Wayfire match the `ryotunes` app id with the `Ryotunes` title now
  (`hyprland/modules/window_rules.lua`, `wm/wayfire/config_rules.go`).
- **Ryoku Settings, Ryostore, Ryovm and the welcome window open at their size
  in any language (#981).** Hyprland, niri and Wayfire placed them by their
  window title, which the interface language translates, so on a non-English
  desktop they opened tiled; the rules match each app's own app id now
  (`hyprland/modules/window_rules.lua`, `wm/niri/config_rules.go`,
  `wm/wayfire/config_rules.go`). niri also floats Ryostore and Ryovm at
  1180x760, as Hyprland does.
- **Opening the Ryogami wallpaper picker opts out of MangoHud (#903).**
  MangoHud's Vulkan layer hooks into Qt Multimedia's FFmpeg device initialization
  during card video previews and crashes; the picker now starts with `DISABLE_MANGOHUD=1`
  (`shell/ryogami/daemon/process.go`).
- **Dolphin's Ryoku entry reads "Set as Ryoku Wallpaper".** A Ryoku session
  also lists Plasma's own "Set as Wallpaper", so the two had the same name; the
  Ryoku one is told apart now, and a very long file name imports on drives
  without hard links (`apps/dolphin/`, `shell/ryogami/daemon/library_import.go`).
- **Dolphin's Set as Wallpaper sets the Ryoku wallpaper.** Plasma's own action
  asks the Plasma shell over D-Bus, so on a Ryoku session it failed with "The
  name is not activatable". A service menu now runs the new
  `ryogami wallpaper import`, which copies the picture into the wallpaper
  library so it shows up in the picker, then sets it. The menu entry is hidden
  in a Plasma session, so Plasma's own action keeps working there
  (`apps/dolphin/`, `shell/ryogami/`).
- **Ryostore opens floating at the size it was designed for.** Its Hyprland
  rules shared a name, so the title rule was replaced by a class rule that
  matched nothing, and Wayfire's app-id rule carried a smaller geometry than
  the title one; now that the store has a stable app id, both compositors float
  it as designed (`hyprland/modules/window_rules.lua`,
  `wm/wayfire/config_rules.go`).
- **Displays names the screen a mirrored display copies.** Hyprland reports a
  mirror's source as a monitor number, so the MIRROR OF field read "None" on a
  display that was mirroring, and an Apply saved that number, which can point
  at another screen after a replug. The Hyprland provider now reports the
  source output's name (`wm/hyprland/watch.go`).
- **A critical notification now shows through Do Not Disturb.** The shell held
  back every popup and chime while Do Not Disturb was on, so a notification the
  user has to act on, such as a Bluetooth pairing code or the critical battery
  alert, never appeared and timed out unseen. Critical notifications pass
  Do Not Disturb now; Game Mode, which turns it on to keep popups off a
  fullscreen game, still holds back everything. Normal and low notifications
  are held back as before, and the Python bar follows the same rule for its
  popups and its sound. Nomarchy keeps its own, narrower rule for what passes
  Do Not Disturb, and the shell's sound follows it (`shell/services/Notifs.qml`,
  `shell/services/Config.qml`, the
  Python bar's `Notification.qml` and `NotificationPopups.qml`,
  `../tests/notification-sounds.qml`).
- **qsbar's now-playing widget holds steady between browser tracks (#1005).**
  A browser reports a stopped player for a moment when a video ends, which
  shrank the widget to its idle note and grew it back on every skip. A lost
  player is now held for a second and a half; a player that quits still
  leaves at once.
- **The launcher draws fog as a cloud over mist lines, like Shima (#922).**
  It showed three bare lines while Shima showed a fogged cloud for the same
  weather; the launcher now uses the pill's fogged-cloud glyph.
- **The Music widget's video and GIF chooser fits the Stage drawer (#1000).**
  It opened at a fixed desktop size inside the narrow drawer and was cut
  off; it now covers the drawer page and shrinks its card to fit.
- **Section eyebrows stay inside their card in longer languages (#958).**
  The now-playing popout and the weather card cut a long translated label
  short with an ellipsis instead of letting it run over the next column.
- **A missing profile picture no longer fills the shell log (#977).** The
  avatar looks for each picture quietly before loading it, so an account
  without one logs nothing, and a picture saved later as `~/.face` shows up
  without a restart.
- **AI translation and the language tools work from the installed package.**
  `/usr/bin/ryoku-i18n` looked for its language table at `/usr/langs.json`
  and crashed; an installed copy now reads `/usr/share/ryoku/i18n`, where the
  package lays the table and the catalog, while a checkout keeps using its
  own tree (`i18n/tools/sync.py`).
- **The battery readout follows the real charge on two-battery laptops.** The
  bar widget, the battery popout and the low-battery alerts bound to the first
  battery UPower lists, which its controller can park at 99 % "Not charging"
  for hours while the other pack carries the machine; the readout then froze
  at "On AC · Full" and the warnings never armed. They read the aggregate
  charge now (falling back to the active pack where a UPower version's
  synthetic display device misbehaves), and only say "On AC" when a charger
  is actually attached (#845).
- **Rashin Ask and Agent no longer hang on "waking the needle" (#811).** The
  code index rebuilds in the background and the Prowl code tools join a chat
  once it is current, so a slow rebuild can't time the session out.
- **A Hyprland plugin built for another Hyprland no longer fills the config with
  errors (#828).** Such a copy is skipped for a matching packaged one, and a
  plugin that pauses itself gets none of its settings applied (`wm/hyprland`).
- **The Rashin console's Skills tab opens on a box without Hermes.** The page
  broke on the empty skill list the daemon sent and kept saying it was reading
  skills; it now shows the agents' skills, or says what went wrong
  (`rashin/backend/`, `rashin/web/`).
- **Rashin names why Claude Code's adapter failed to start.** The error now
  carries the adapter's own reason instead of the last log line, the current
  `claude-agent-acp` is preferred over the deprecated `claude-code-acp`, and an
  adapter whose bundled Claude never installed runs on the Claude Code already
  on the box (`rashin/backend/`).
- **A new Agent chat no longer picks up the old chat's reply, and the chat
  list marks the one you are in (#847, #848).** A turn still running when you
  started a new chat or opened another kept streaming into the chat on screen,
  and the list kept marking the latest chat. Frames now stay with their own
  session and the list follows the chat you open, in the Alt+Space bar and the
  Rashin console.
- **Fastfetch reads the wallpaper-tinted config again.** The effective config
  keeps the `// ryoku:` header comments from `config.jsonc`, so it is now
  cached as `fastfetch-effective.jsonc`; fastfetch rejects comments in a
  `.json` file and every terminal opened with a parse error (#746).
- **Rebuilding a Hyprland plugin after an update compiles it fresh.** Leftover
  objects no longer produce a copy for the old Hyprland that Hyprland refuses.
  Such a copy now counts as stale, so the doctor rebuilds it (`wm/hyprland`).
- Fix with AI can use Codex with a repair-specific model and reasoning effort.
  Terminal launches now precede the health scan so progress and errors stay visible.
- **Fix with AI keeps user unit overrides working for every account.** The
  repair playbook tells the agent to write `%h` in a user unit drop-in instead
  of one user's home path, which another user cannot read.
- **Adaptive sync keeps its saved state in Displays.** Hyprland and niri now
  report the configured choice instead of whether the panel happens to be using
  adaptive sync at that moment, so a later Apply cannot turn it off.
- **Long Rashin conversations open at their newest message.** Restored history
  stays behind one loading state, and rapid session choices settle on the last
  selected conversation (`rashin/backend/`, `rashin/web/`).
- **Translucent tiled windows blur on Hyprland again.** The Hub now restores
  blur after lowering window opacity, including per-app opacity overrides.
- **The login screen appears without a six-second black screen, at the
  panel's top refresh rate.** The greeter asked `modetest` for the card by
  `/dev/dri` path, which its `-D` (a legacy bus id) never opens, so every boot
  polled until the settle deadline and then fell back to weston's preferred
  mode. It now probes by DRM driver, keeps only connectors sysfs reports on the
  chosen card, and starts weston at once when the card cannot be probed
  (`lockscreen/sddm/ryoku-greeter`).
- **Super+Arrow crosses screens from fullscreen windows again.** The shortcuts
  now use Hyprland's width and height fields and fall back to normal directional
  focus when monitor geometry is unavailable (`hyprland/modules/binds.lua`).
- **Fullscreen browsers no longer make some HDR displays go black.** Automatic
  HDR switching starts off on Hyprland, while Settings offers an opt-in switch
  for panels that handle the mode change (`hyprland/modules/render.lua`,
  `wm/hyprland/`).
- **Hyprland no longer draws its splash text at startup.** Splash rendering is
  off beside the already disabled logo, so the first frame is the wallpaper
  (`hyprland/modules/misc.lua`, contributed by feelyourwarmth).
- **Holding a mute, mic-mute or play key on niri toggles once.** niri repeats
  binds while a key is held, so a slightly long press could mute and unmute
  the microphone again or pause and resume playback; these toggles now ignore
  repeat like they do on Hyprland and Wayfire (`wm/niri/config_binds.go`).
- **niri can always recover desktop shortcuts from an application's keyboard
  grab.** Controls and the shortcut-inhibit toggle now bypass the inhibitor,
  matching the recovery bindings on Hyprland and Wayfire
  (`wm/niri/config_binds.go`).
- **Rashin history finds conversations in both chat lanes again.** It reads
  Hermes's current workspace column when ACP omits that metadata, so saved
  Agent and Chat sessions remain visible and reopenable (`rashin/backend/`).
- **Game Mode's live strip comes from the shipped Hyprland config.** Turning it on
  loads the same module that config reloads keep applying while it stays on
  (`wm/hyprland/act.go`).
- **Whole column widths and opacities no longer break niri settings.** The
  provider writes these values as float literals so niri can load the generated
  config (`wm/niri/config_layout.go`, `wm/niri/config_rules.go`).
- **Wallpaper previews tint the shell without changing application themes.**
  Cancelling restores the previous colours, while applying runs the normal
  theme update (`shell/ryogami/daemon/preview.go`, `shell/quickshell/`).
- **Desktop apps and folders work under every bar style.** Desktop placement
  reads the editor's settings again, app choices resolve installed entries,
  and a new folder opens for renaming after the menu closes. Shima's desktop
  menu and empty-notifications message read naturally in Spanish
  (`shell/quickshell/stage/modules/ii/background/shortcuts/DesktopShortcuts.qml`,
  `shell/quickshell/stage/services/AppSearch.qml`, `ui/Chips.qml`,
  `shell/quickshell/shell/modules/desktop/DesktopContextMenu.qml`, `i18n/catalog/`).
- **Bar Studio and RyoStore show every bar style again.** Subshells remain
  grouped on their own pages while also appearing in the complete bar-style
  galleries, with Python selecting its real shell instead of disappearing
  (`hub/quickshell/pages/`, `apps/ryostore/`).
- **New desktop folders appear and open ready to rename.** Creating one turns
  desktop icons back on when they were hidden, gives an empty folder its proper
  glyph, and opens its name field instead of an app picker
  (`shell/quickshell/shell/modules/desktop/Desktop.qml`,
  `shell/quickshell/stage/modules/ii/background/shortcuts/`).
- **Shima's workspace card shows the apps on every workspace.** Opaque
  workspace and window IDs now pass through the neutral window-manager frames
  without numeric coercion (`shell/quickshell/inir/modules/iris/components/IrisColumnStrip.qml`).
- **Shima lists floating windows in its workspace card.** File managers, Ryoku
  Hub, and other real application windows now appear whether tiled or floating
  (`shell/quickshell/inir/modules/iris/components/IrisColumnStrip.qml`).
- **Super+Space closes when the desktop around it is clicked.** Hero, OkShell,
  and Kairos now keep search focus and click-away dismissal in one surface,
  matching the other launchers without disturbing Escape, dragging, or answer
  selection (`shell/quickshell/shell/modules/launcher/variants/`,
  `../docs/launcher.md`).
- **Apps launched from the shell live independently from it.** Launcher, dock,
  desktop and Hub actions now pass through `ryoku-host app`, which gives each
  application its own systemd scope or detached Void session without leaking
  Quickshell crash state. The shell survives a child OOM and is deprioritized by
  oomd (`cli/internal/host/app.go`, `ui/Singletons/Spawn.qml`,
  `shell/systemd/user/ryoku-shell.service`, `shell/quickshell/`).
- **Switching workspaces no longer probes the monitors.** Every switch ran
  `ddcutil detect`, about half a second of i2c traffic that woke the GPU from
  idle. The probe now runs only when a display is plugged in or removed, and
  only while the brightness faders are open (`shell/quickshell/shell/services/Devices.qml`,
  `shell/quickshell/shell/services/lib/displays.js`).
- **Hyprland state reads no longer launch processes.** The provider reads
  monitors, workspaces, windows and devices over Hyprland's request socket
  instead of running `hyprctl`, and Ryogami watches the window list only while
  a fullscreen, maximized or full-width pause rule needs it
  (`wm/hyprland/query.go`, `shell/ryogami/daemon/restore_watch.go`).
- **The palette bridge sleeps while nothing changes.** It used to wake every
  second to check whether a folder above the palette had been renamed. It now
  watches those folders for a rename or removal and picks up the new location
  at once, with a once-a-minute check only as a safety net
  (`palette-bridge/watch.go`).
- **Shelly's Flatpak pages work on CachyOS.** CachyOS split the Flatpak
  implementation into `shelly-flatpak-backend`, while Ryoku installed only the
  main package. Fresh installs carry both, and doctor adds the backend to
  existing Shelly installations (`cli/internal/doctor/reconcile_shelly.go`,
  `../system/packages/cachyos.packages`).
- **Super+Arrow focus leaves fullscreen windows for another screen.** From a
  fullscreen or maximized window, an arrow moves to the screen in that direction
  when one exists; without one, Hyprland still reaches the neighbouring window
  on the same tape. niri now carries the same arrows across a screen edge, while
  ordinary tiled-window focus stays unchanged (`hyprland/modules/binds.lua`,
  `wm/hyprland/legend_test.go`, `wm/niri/config_binds.go`,
  `wm/niri/config_binds_test.go`).
- **Palette Bridge settings explain missing prerequisites.** The status action
  remains available without the bridge package and reports missing installation
  or recipes. Disabled setup actions name the packages and recipe setting to
  repair instead of saying only “Not available on this setup”
  (`shell/ryogami/daemon/palette_bridge.go`, `shell/ryogami/picker/`).
- **Spotify details and Zen browser chrome follow the active palette.** Active
  playback icons and dots, track highlights, artist links, Home navigation and
  tooltips use bridge colours instead of fixed green/gray values. Artist and
  playlist action areas use palette tints instead of artwork-derived washes. Zen's current
  toolbar layers and expanded address field use live extension colours without
  circular CSS variables (`palette-bridge/spicetify/`, `palette-bridge/templates/zen.css`).
- **A settings edit is never missed mid-write.** The shell could read
  `shell.json` the moment the writer created it, latch that empty state as
  current, and then treat the finished write as unchanged, keeping the old
  settings until the next edit. The finished write now always reloads
  (`shell/ipc/settings.go`).
- **The AI usage collectors run only for tools in use.** The five-minute
  timer launched all three collectors even on a box with none of their tools.
  One guard, `ryoku-ai-usage`, now runs each collector only when its CLI is on
  PATH or its local data exists, and launches nothing otherwise. Void's runit
  service calls the same guard every period instead of the collectors
  directly (`rashin/usage/ryoku-ai-usage`, `rashin/systemd/`,
  `void/init/user/ryoku-ai-usage/run`).
- **Palette Bridge works with the current config and service layout.** Vesktop
  and Zen now use a dedicated supplemental Matugen file instead of forking the
  shipped app roster, setup renders the active carrier immediately without
  calling materialize, package activation no longer tries to compile Go into
  the user's home, and service management uses `ryoku-host` on every edition.
  Existing bridge-owned Matugen forks migrate on the next setup or doctor run
  (`palette-bridge/`, `cli/internal/doctor/reconcile_vesktop_palette.go`).
- **Rashin's quick Ask checks the live machine before answering.** Its one-line
  launcher instruction now puts read-only tools ahead of brevity for
  current-state questions, and the overview reads AMD Radeon utilisation and
  VRAM from amdgpu sysfs instead of treating every non-NVIDIA GPU as absent
  (`rashin/backend/ask.go`, `rashin/backend/vitals.go`).
- **The palette bridge themes the Flathub Vesktop and Zen.** Fedora and Void
  users get both from Flathub, which keeps each app's settings in its own
  `~/.var/app` folder. Vesktop setup and removal use the Flathub settings,
  QuickCSS and theme folder unless native Vesktop has run (the Vencord settings
  Ryoku seeds on every box do not count), and Zen setup finds the profile under
  the Flathub build's `.zen` or `config/zen`
  (`palette-bridge/install-integrations.sh`,
  `palette-bridge/remove-integrations.sh`, `palette-bridge/vesktop/quickcss.sh`).
- **The palette bridge health check reads right on Void.** `doctor.sh` asks
  `ryoku-host svc --user is-active` whether the bridge runs instead of
  `systemctl --user`, which Void does not have (`palette-bridge/doctor.sh`).
- **Vesktop keeps following wallpaper changes.** Palette updates preserve the
  QuickCSS file inode so Vencord's file watcher continues receiving changes
  after the first update (`palette-bridge/vesktop/quickcss.sh`).
- **Rashin's agent pointer says whose notes folders it means.** The block it
  writes into each agent's instructions named `memory/` and `journal/` without
  saying they are the vault's, which read as the agent's own memory store; it
  now names both as vault folders, and the docs example matches the block the
  code writes (`rashin/backend/`).

### Added
- **The default rice wears Kairos and Rashin knows the new shell model.** Noc
  keeps Orpheus, Ask and Agent point at Bar Studio, Subshells and the Stage Editor,
  and niri's close bind follows the active item like Hyprland (`rashin/`, `wm/`).
- **Critical alerts can stay behind Do Not Disturb.** Settings › Desktop ›
  Notifications has a "Critical alerts break through" switch, on by default.
  Turned off, Do Not Disturb holds back critical notifications too, as it did
  before (`shell/services/Notifs.qml`, `hub/quickshell/schema/DesktopPage.js`,
  `shell/ipc/settings.go`).
- **Ryogami offers opt-in Spotify styling and palette bridge controls.**
  Integrations > Palette bridge adds neutral Spotify styling, accent strength,
  surface brightness, separate sidebar/player/card tint, independent button,
  progress and link accents, neutral text and colour-wash controls in collapsible
  groups. The original palette
  mapping stays the default; preferences repaint the running client without
  an app restart. The page also offers explicit per-app setup/removal, service
  controls, status and palette health checks (`shell/ryogami/`, `palette-bridge/`).
- **Ryoku Settings has a per-compositor window size.** Full page remains the
  default on Hyprland and Wayfire; niri keeps its normal column unless Custom
  is chosen. Custom centres a percentage-based size without shrinking below
  the Settings layout's usable floor (`wm/{hyprland,niri,wayfire}/`,
  `hyprland/modules/window_rules.lua`).
- **Phone windows float on every compositor.** The scrcpy mirror and app
  windows (`ryoku-phone-*`) open floating at a phone's proportions on Hyprland,
  niri and Wayfire, and the Super+K bind is listed as Kit
  (`wm/binds.go`, `wm/niri/config_rules.go`, `wm/wayfire/config_rules.go`,
  `hyprland/modules/window_rules.lua`).
- **A catalogue bind can need a program.** `wm.CatalogBind.Needs` names the
  optional app a bind launches; while that program is not on PATH every
  provider registers no chord for it (the Hyprland K() table carries `false`,
  niri and Wayfire leave it out of the rendered config) and the legend row
  names what is missing. The Ask bar and the Rashin window are the first two,
  so removing Rashin takes Alt+Space and Super+Alt+Space with it instead of
  leaving keys that open a surface that can only say it is gone.
- **`FileDialogHost` (`Ryoku.Ui`): the one way a surface opens the system file
  or folder dialog.** It takes a `FileDialog`'s `title`, `nameFilters` and
  `currentFolder`, builds the dialog for the window it opens in and drops it
  when that window is rebuilt, which is what Quickshell does to every hidden
  layer-shell or popup window. A `FileDialog` declared directly in a surface
  outlives its implementation and crashes on its next open.
- **The desktop now has a Fedora host path.** Package and service actions use
  DNF and systemd through `ryoku-host`, the Hub reflects Fedora's unavailable
  snapshot and AUR capabilities, and updates and compositor package switches
  avoid pacman-only commands. Update, status, and doctor name an unpublished
  Fedora release instead of reporting an empty package set.
- **The window-manager seam can vet plugins and read foreign configs.** Each
  provider declares which foreign shell interfaces it serves, and
  `ryoku wm compat <dir>` scans a plugin folder for the ones it needs and says
  whether the running compositor can run it. Providers also answer
  `import metadata|scan`, so the niri provider can read a niri config tree and
  hand back a neutral mapping. `ryoku wm outputs <file>` applies a neutral output
  layout through the same seam (`wm/compat.go`, `wm/niri/import_*.go`,
  `cli/wm.go`).
- **New accounts start with the Ryoku default rice.** The packaged look carries
  the maintainer's current QS Bar, window styling, visualizer, input and brand
  choices without machine-specific paths, keyboard layout, app pins or a fixed
  wallpaper. On the first graphical login Ryoku waits for the desktop services,
  applies the look, and chooses a random wallpaper from the seeded library
  (`assets/rices/default/`, `shell/scripts/ryoku-session-intro`).
- **Prowl plugs into Rashin without owning a harness.** The console's Prowl
  section manages its external model gateway, code index, portable skills,
  providers, routing sets, activity, projects, and harness connections. The
  daemon proxies the management API with the machine token and accepts it only
  from its own console (`rashin/web/src/lib/pages/prowl/`,
  `rashin/backend/prowlgw.go`).
- **A Prowl connection and a Prowl default are separate choices.** Connect
  adds `auto` and Prowl's toolkit without changing the harness default; a new
  Default to Prowl auto switch makes that explicit choice. Updates and
  `ryoku-rashin wire` refresh credentials only for connected harnesses, without
  adding one, changing a default, or restarting the Agent
  (`rashin/backend/agents.go`, `rashin/backend/harnesses.go`,
  `rashin/web/src/lib/pages/prowl/`).
- **Rashin keeps one model pick per harness.** A choice made in any surface is
  applied to Agent, Chat, new and loaded sessions, respawns, and private Ask
  sessions. The saved pick stays visible when unavailable instead of silently
  falling back, while Prowl's Active set remains one option beside the
  harness's own models (`rashin/backend/modelpick.go`,
  `rashin/backend/acp.go`, `rashin/web/src/lib/chat/`).
- **Prowl ships off and starts with Rashin.** `ryoku-prowl.service` (port 8788)
  has no install target: `ryoku-rashin.service` wants it and it is bound to
  Rashin, so enabling Rashin brings both up and disabling Rashin stops both
  (`rashin/systemd/`).
- **The Stage Editor is the desktop's edit mode.** Its toolbar frames one
  monitor at a time, names the edited display and cycles displays from its chip,
  while the drawer keeps the active catalogue instead of repeating those tabs.
  Widget frames appear on hover or selection with four resize handles, a size
  badge, snapping guides, and Settings and Remove actions. Settings opens a
  hidden drawer page with quick size, lock, depth, and remove controls above the
  full widget inspector. Every committed edit joins one undo stack
  (`shell/quickshell/shell/modules/stage/`,
  `shell/quickshell/stage/modules/ii/editMode/`).
- **The live desktop is the editor's document.** Its drawer lists Ryoku's real
  built-ins, Shima and Python faces, and installed plugin sets. Multi-select,
  group moves, keyboard nudging, alignment, ryogami's per-screen wallpaper and
  framing, style presets, desktop icons, and per-output widget layouts all work
  on the rounded live card. The desktop menu has Wallpaper and Search in its
  quick row and one Edit desktop action; bar, dock, and lockscreen editing stay
  in the Hub (`shell/quickshell/shell/modules/desktop/`,
  `shell/quickshell/stage/modules/ii/editMode/`).
- **The visualizer is edited instance by instance in the Stage Editor.** The
  catalogue leads with a gallery of every look, then Look, Place, Colour,
  Motion, Shape, and Field controls. Each `visualizer:<index>` has its own frame
  and grip; selecting it retargets the catalogue. `Super+Alt+M` opens the
  catalogue with an instance selected
  (`shell/quickshell/shell/modules/visualizer/`,
  `shell/quickshell/shell/modules/stage/StageVisualizerPage.qml`,
  `shell/quickshell/shell/modules/stage/StageWidgetProvider.qml`).
- **Depth has its complete scene workflow in the Stage Editor.** Scene, Layers,
  Look, Motion, and Front tabs cover Plain, Depth, Parallax, cut progress and
  recovery, model quality and removal, per-layer placement, look and motion
  controls, and which widgets rise over the subject. Picture and PNG pickers,
  confirmed cut-out clearing, and a live preview stay in the catalogue
  (`shell/quickshell/shell/modules/stage/StageDepthPage.qml`,
  `shell/quickshell/shell/modules/stage/StageDepthOptions.qml`,
  `shell/quickshell/shell/modules/stage/StageDepthHero.qml`).
- **Ask, Agent, and Chat have separate jobs and histories.** Ask serves the bar,
  launcher, console Ask sheet, and `rashin` command through a Prowl route or a
  fresh private read-only harness session, recording only
  `rashin-asks.jsonl`. Agent is the persistent machine-aware session on the
  bar, bubble, and console; Chat is the plain console harness session.
  Continue with the agent adds a From Ask card for the next turn, while Move
  to the agent runs the question immediately (`rashin/backend/askserve.go`,
  `rashin/backend/handoff.go`, `rashin/web/src/pages/AskSheet.svelte`).
- **The Agent can open in its harness terminal.** `ryoku-rashin terminal`
  resumes the current session in Hermes, omp, Claude Code, or Codex when
  supported. Agent backends now include Hermes, Codex through `codex-acp`,
  Claude Code through either ACP adapter, omp, opencode, and Gemini CLI
  (`rashin/backend/chatbackend.go`, `rashin/backend/chatterminal.go`,
  `rashin/web/src/lib/pages/chat/ChatWorkspace.svelte`).
- **A wiki for people new to Ryoku.** Plain-language guides (Linux basics, the
  desktop, Hyprland in Lua, niri in KDL, Quickshell QML, the Go tools, Rashin)
  ship with Rashin, are mirrored into the vault so the Needle cites them, and
  render on the console's Wiki sheet (`rashin/wiki/`).
- **The `ryoku` skill learns the window-manager seam and how to build.** `wm.md`
  (`ryoku wm`, where each compositor's config is authored, where a user's
  change goes) and `build.md` (a Quickshell plugin end to end, QML and Go the
  Ryoku way) join the skill; its intro no longer assumes Hyprland, and the
  package now ships every guide (`troubleshoot.md` had been left out).
- **Rashin has its own seal.** A sibling of the 力 tile: the cross 十 that
  ends 針 (needle), drawn as a compass needle with a vermillion north and the
  pivot left as tile (`assets/brand/rashin-mark.svg`, with one-colour and
  small cuts and a `Rashin 羅針` lockup). It is the app icon, the console's
  favicon and brand seal, and the Ask bar's header mark, replacing the
  borrowed Ryoku logo.
- **niri raises the reload cover at login.** The session autostart chain
  calls `ryoku-reload-cover begin boot` after the environment push and before
  `session-start` restarts the shell services, so a fresh niri desktop is
  covered from the greeter handoff until the loaded shell releases it,
  matching Hyprland (`niri/autostart.kdl`).
- **Rashin's companion window opens the full console.** `rashin-app` hosts the
  daemon's Svelte console at `#/agent`, with separate Agent, Ask, and Chat
  sheets. Agent carries sessions, tools, approvals, model controls, hand-off
  cards, and Open in terminal; Ask carries streaming read-only answers, route
  choice, history, cancel, and the Agent hand-off. Super+Alt+Space summons the
  single window, and Open Rashin raises it from the bar
  (`rashin/app/`, `rashin/web/`, `wm/binds.go`,
  `wm/niri/config_binds.go`).
- **The night light can run on the clock.** Hub > Displays > Night light
  gained an AT THE CLOCK switch with START AT and OFF AT rows: a 12-hour
  time you step by the hour, flip AM/PM, or type, wrapping midnight, so a
  fixed bedtime no longer has to borrow the weather's sunset
  (`shell/ipc/nightlight_schedule.go`, `hub/quickshell/pages/DisplaysPage.qml`).
- **The Cursor motion plugin says what it costs on NVIDIA.** Realistic
  cursor motion forces software cursor rendering, which reports say stutters
  when the pointer crosses monitors; the plugin's own card now carries that
  caveat whenever an NVIDIA driver is active, so the lag has a named suspect
  before a user hunts for it (issues #257, #259).
- **niri handles both laptop-lid edges natively.** The niri tree gained
  `niri/lid.kdl`: `lid-close` and `lid-open` switch events feed the shared
  clamshell owner, so an open can cancel a close still waiting on dock or power
  state. Verified docked mode remains awake and every other close goes through
  the fail-closed suspend transaction; niri retains its native panel topology
  (`niri/lid.kdl`, `niri/config.kdl`).
- **Focus follows the cursor by default on both desktops.** The neutral
  store's input default moves to followMouse 1 ("Focus under pointer"), which
  the Hyprland base module and the niri provider both ship, and niri caps the
  scroll jump at 0% the way the iNiR reference config does, so a pointer
  crossing onto a half-visible window never yanks the view. Boxes carrying the
  retired detached default get healed once by ryoku doctor, and a deliberate
  "Click to focus" pick afterwards sticks (`wm/hyprland`, `wm/niri`,
  `hyprland/modules/input.lua`).
- **One keybind catalogue for both compositors.** `wm/binds.go` names every
  shipped shortcut once (id, label, hint, category, default chord), and each
  provider's `binds` verb reports the full effective legend: what it bound,
  what the user rebound, and what it cannot do with a reason. New shortcuts on
  both desktops: Page Up/Down and Shift for workspace navigation and sending
  windows, Super+Alt+arrows to focus a screen and Shift/Ctrl variants to send a
  window or a whole workspace there, Alt+Tab for the last window, Super+T for
  a tabbed column or group, Super+D to maximise, Super+C to centre, Super+[ ]
  to merge a window into its neighbour, and the number pad for workspaces 1 to
  10 with NumLock on or off. niri also gains reorder-workspace (Super+Ctrl+Page
  Up/Down), first and last column, preset window heights and a shortcut
  inhibit toggle; Hyprland reports those as not available instead of hiding
  them (`wm/niri/config_binds.go`, `wm/hyprland/legend.go`).
- **The niri border follows the wallpaper palette, like Hyprland's.** The
  provider recolours the border from the live palette on every wallpaper or
  scheme change through a shared `paletteBorder` capability, and a new
  `Follow the wallpaper` switch on the Hub's Borders tab pins the fixed colours
  instead on either compositor (`wm/niri/act.go`, `wm/hyprland/act.go`,
  `shell/ipc/matugen.go`, `hub/quickshell/schema/WindowSettings.js`).
- **The niri provider models what niri 26.04 can do.** Blur (global passes and
  noise, per-window and per-app background effects), a border or focus ring
  choice with gradients, the workspace background, tabbed columns, preset
  window heights, the overview backdrop colour and workspace shadow, nine
  per-animation springs and curves, layer rules, the `columnwidth`, `minsize`,
  `maxsize`, `scrollfactor`, `tiledstate`, `babaisfloat`, `noshadow`, `blur`,
  `xray` and `blockout` window-rule actions, and the warp-to-focus, scroll
  cap, auto back-and-forth, mod key, power key and drag-edge input knobs, each
  a store key with a Hub row. The emitter is one concern per file and the
  unhonored reasons name what niri really lacks (`wm/niri/config_*.go`,
  `wm/niri/schema_*.json`, `wm/niri/apply.go`).
- **Seam actions for what used to be Hyprland-only scripts.** `nightlight.on`
  and `nightlight.off` with a `nightLight` capability, `input.touchpad` with
  `touchpadToggle`, `output.cycle` and `output.enable`, `window.summon` and
  `decoration.gameMode`; providers also publish the window-rule actions they
  honour (`wm/caps.go`, `wm/action.go`, `wm/hyprland/act.go`, `wm/niri/act.go`).
- **The Wm singleton answers an output's scale.** `Wm.outputScale(name)`
  reads the compositor's own scale factor for a monitor off the daemon's
  output state, so a surface can convert its logical rectangle back to
  physical pixels instead of guessing from the reported height
  (`ui/Singletons/Wm.qml`).

### Changed
- **Rashin's pieces live under `rashin/`.** The AI usage collectors moved from
  `shell/bin/` to `rashin/usage/`, the `ryoku-ai-usage` units from
  `shell/systemd/user/` to `rashin/systemd/`, and the companion window from
  `apps/rashin-app/` to `rashin/app/`. The dev deploy builds and installs them
  from there, and the desktop's materialized config no longer carries the AI
  usage units.
- **Ask can use the Agent model or a Prowl route.** Its separate route picker
  lists Agent model first, then Prowl's active set, capability axes, and named
  sets when available. Changing it never changes the harness model
  (`rashin/backend/quick.go`, `rashin/backend/backend_cmd.go`).

### Removed
- **Ryoku Settings no longer has a custom window size.** It always opens at
  each compositor's full-page fit; the stored size and Hyprland's generated
  `settings_window.lua` are dropped by `ryoku doctor`
  (`wm/{hyprland,niri,wayfire}/`, `hyprland/modules/window_rules.lua`,
  `cli/internal/doctor/reconcile_retired_settings_window.go`).
- **Rashin no longer knows prowl-agent.** It runs only the `prowl` binary, and
  the standalone `prowl api` server it used to spawn is replaced by the
  gateway's own code routes.
- **Desktop composition no longer has a second settings page in the Hub.**
  Depth, visualizer, and widget editing live only in the Stage Editor. The
  retired `desktop-scene`, `desktop-scene-visualizer`,
  `desktop-scene-widgets`, `stage`, `visualizer`, and `widgets` links open the
  matching editor catalogue, while the desktop menu's Settings row opens the
  Hub normally (`hub/quickshell/pages/DesktopScenePage.qml`,
  `hub/quickshell/schema/DesktopScenePage.js`, `shell/ipc/control.go`).

### Fixed
- **Zen palette setup finds absolute and installation-specific profiles.** The
  bridge installer honours `IsRelative=0` and modern `Install` defaults when
  Zen is closed, while explicit and running profiles keep precedence
  (`palette-bridge/install-integrations.sh`).
- **Wallpaper app colours recover when the palette cache is replaced.** The
  palette bridge reattaches after its cache directory or an ancestor is moved,
  deleted, or recreated, and reads the current palette as soon as it attaches.
  A first palette written during startup is picked up without another change.
- **Vesktop keeps custom QuickCSS and imports on wallpaper changes.** Palette
  updates merge only the bridge-owned colour block. Updates repair the exact
  legacy registration for enabled integrations; disabled and edited setups stay
  unchanged (`palette-bridge/`, `cli/internal/doctor/reconcile_vesktop_palette.go`).
- **The palette bridge waits for the first login instead of restart-looping at
  boot.** It starts without a palette, reports it unavailable until one is
  written, and watches for the cache directory to appear
  (`palette-bridge/main.go`, `palette-bridge/main_test.go`).
- **`ryoku-rashin ensure` starts Prowl's gateway before it exits.** The short
  CLI path now waits for the start command, and enabling Rashin completes
  `loginctl enable-linger` before a gateway start failure can be returned
  (`rashin/backend/prowlgw.go`, `rashin/backend/server.go`).
- **Niri keeps a connected display on after undocking.** Its provider watches
  the output-changing workspace event and transiently enables the built-in
  panel whenever every connected output is off. The generated KDL keeps the
  user's panel-off preference, so reconnecting the configured external display
  restores the chosen layout (`wm/niri/outputs.go`, `wm/niri/watch.go`).
- **Model choices no longer reset to Prowl auto.** The saved choice is keyed
  only by harness and is reapplied to every new, loaded, or respawned session;
  an unavailable choice stays saved and is reported honestly
  (`rashin/backend/modelpick.go`, `rashin/backend/acp.go`).
- **Ask no longer leaks into the Agent conversation.** Fast and escalated asks
  stay in Ask history, and Continue with the agent now carries the question and
  answer into a From Ask card that the next Agent turn receives
  (`rashin/backend/askserve.go`, `rashin/backend/handoff.go`,
  `rashin/backend/ws.go`).
- **Prowl maintenance no longer overrides harness defaults.** Update, deploy,
  doctor, daemon start, and `ryoku-rashin wire` refresh stale credentials only
  for already-connected harnesses and never activate Prowl auto or reset the
  Agent (`rashin/backend/harnesses.go`, `cli/internal/updater/update.go`).
- **Ask is read-only at both tool boundaries.** The classifier covers the
  commands that previously slipped through, quick tools stay bounded to reads,
  and denied work returns `needsAgent` with a reason instead of opening an Ask
  approval (`rashin/backend/readonly.go`, `rashin/backend/quicktools.go`,
  `rashin/backend/askserve.go`).
- **Mutating daemon routes reject browser forgery.** Agent, harness, default,
  terminal-resume, and fix routes require the dashboard origin and a non-simple
  request where applicable, while command-line callers on loopback still work
  (`rashin/backend/server.go`, `rashin/backend/fixsession.go`).
- **Keyboard repair rebuilds Fedora and Void boot images.** The CLI still
  prefers `mkinitcpio -P` where it is installed, then falls back to
  `dracut --regenerate-all --force` so the boot prompt keymap converges on
  hosts that use dracut.
- **A failed update names the packages that conflict.** pacman reports the pair
  on a `::` line and only the `error:` summary reached the terminal, so an
  aborted transaction read as "conflicting dependencies" with nothing to act on.
  That line is now a note like any other error
  (`cli/internal/updater/console.go`).
- **Wayfire window shadows no longer draw as a black frame.** Over a
  wallpaper, the decor drew a window's shadow with blending switched off, so
  the area around some apps (Zen, Discord, the Hub) turned solid black
  (`wm/wayfire/decor/src/transformer.cpp`).
- **The network kill switch's Restore button is visible while isolated.** The
  active card turns light and the button kept light text on it; it now takes
  the dark-on-light style the Hub's confirm buttons use
  (`hub/quickshell/pages/ConnectionsPage.qml`).
- **Wayfire's workspace pills, dock and tray agree with the screen again.**
  Windows were placed by their shadow, so a window at the left gap counted on
  the previous workspace and the dock lost it; workspace sets left behind by
  an output reconnect repeated every pill. A tray click now brings an app's
  window forward from another workspace instead of asking the app to, which
  Wayfire refuses (`wm/wayfire/frames.go`, `shell/ipc/tray.go`).
- **Super+D and Super+A on Wayfire match Hyprland.** Maximise fills the work
  area inside the gaps and a second press restores the window, instead of
  shrinking a window that opened maximised to a 100 px square; float centres
  the window at 1000x660. The Hub opens inside the gaps with its border on
  screen (`wm/wayfire/fit.go`, `wm/wayfire/pages.go`).
- **Wayfire applies Hub saves and display changes straight away.** Wayfire
  stops watching its config once the folder is replaced, so saves could land
  on disk and wait for the next login; display layouts never reached the file
  Wayfire reads at all. Every save now reloads the running compositor, a
  display save rebuilds that file, and the window ring follows the wallpaper
  colours live (`wm/wayfire/apply.go`, `wm/wayfire/outputs.go`).
- **Wayfire windows get rounded corners, borders and shadows.** The corner
  radius, softness, border and shadow settings on the Window Manager page now
  work on Wayfire as they do on Hyprland and niri, drawn by Ryoku's own window
  decor plugin, and a save applies them at once (`wm/wayfire/decor/`,
  `wm/wayfire/apply.go`, `../release/packages/ryoku-desktop-wayfire/PKGBUILD`).
- **Rashin opens on an NVIDIA display under compositors with explicit sync.**
  WebKitGTK 2.54 switched the window to GL mid-frame, NVIDIA turned on explicit
  sync for it, and the compositor dropped the app before its window appeared.
  The app now falls back to implicit sync on that driver, and links it opens
  keep explicit sync (`apps/rashin-app/main.cpp`).
- **The previous-track and touchpad keys work on Wayfire.** Their bindings
  named evdev keys that do not exist, so Wayfire dropped them at load; they now
  use the kernel's names (`wm/wayfire/config_binds.go`).
- **Wayfire's tiling shortcuts now act on the simple-tile layout.** Maximise
  and float work for tiled and floating windows, directional moves swap tiled
  neighbours, resize and preset keys change split weights, centre detaches
  before placing, and config reload reopens the deployed path
  (`wm/wayfire/act.go`, `wm/wayfire/config_binds.go`).
- **Wayfire closes one window per shortcut and gives Ryoku apps their intended
  geometry.** The compositor's duplicate close and workspace-switch defaults no
  longer fire beside the shared catalogue. The Hub opens as a full page fitted
  to the work area, clear of the shell's bar and frame, while Ryoku tools,
  dialogs, file choosers, PiP and remote-console windows stay
  out of the default tiling tree and use centred screen-fit rules
  (`wayfire/wayfire.ini`, `wm/wayfire/config_rules.go`).
- **Wayfire's Window Manager page now exposes its real compositor settings.**
  Tiling defaults, workspace grid and wraparound, title bars, blur, wobble,
  desktop zoom, Alt+Tab opacity, click-to-focus and XWayland controls write the
  matching Wayfire 0.11 options instead of leaving the page empty
  (`wm/wayfire/schema.json`, `wm/wayfire/apply.go`).
- **Every Wayfire keybind from the catalogue that Wayfire can express is
  wired.** The ten-workspace family on digits and the keypad, preset width
  stepping, the scratchpad, recovering a grabbed keyboard, Print and the media
  keys with the right repeat and always-on command modes now work; the chords
  Wayfire 0.11 has no action for (tabs, merging, wheel workspace steps,
  workspace reordering) say so in the switch review
  (`wm/wayfire/config_binds.go`).
- **Wayfire now keeps the complete shell window and display contract live.**
  Fullscreen changes immediately update fullscreen-sensitive bars, docks,
  notifications and OSDs; the scratchpad hides and restores windows without
  leaking backing workspaces into the bar; dock focus brings hidden windows
  back; and the width preset joins the existing window controls. Display state
  includes connector identity and modes, mirroring and HDR, while screen-off,
  wake and per-monitor power use Wayfire's output-power protocol.
- **Wayfire now carries the complete session contract.** qylock can acquire the
  compositor's secure session lock; Ryoku's idle timers can lock, suspend and
  power displays without a competing Wayfire screensaver; launched apps inherit
  the same cursor, Qt, GTK, QML and PATH environment as user services, including
  panel-vendor-safe NVIDIA video hints; activation, GTK protocol hints and
  shortcut inhibition are live; XWayland and the shared ten-workspace tiling
  model are explicit. Screenshots and screen sharing use the wlroots portal
  backend instead of the GNOME backend, which depends on Mutter's unavailable
  screencast service (`wayfire/wayfire.ini`, `wayfire/wayfire-portals.conf`,
  `lockscreen/sddm/ryoku-wayland-session`,
  `../release/packages/ryoku-desktop-wayfire/`).
- **Wayfire desktop settings now reach the compositor.** The provider applies
  the ten-workspace tiled grid, inner and outer gaps, baseline window opacity,
  complete keyboard, pointer and touchpad values, app roles, session
  environment and Wayfire's window animation styles. Motion defaults to 250 ms
  and global blur is opt-in instead of taxing every render pass. Unsupported
  focus opacity, rounding, shadows, cursor hiding and maximize correction stay
  visible as explicit switch losses (`wm/wayfire/apply.go`,
  `wm/wayfire/config_store.go`, `wm/wayfire/config_rules.go`,
  `wm/wayfire/schema_anim.json`).
- **Wayfire no longer counts the shell's own panels as windows.** The
  provider reported every layer-shell surface (bar, dock, backdrop) as an open
  window, so the dock saw itself on the workspace and rebuilt several times a
  second: a flickering dock and a pegged shell. Only real application windows
  reach the window list now, and the event stream skips frames that did not
  change (`wm/wayfire/frames.go`, `wm/wayfire/watch.go`).
- **Wayfire's config is recomposed when it is stale.** Every composed
  `wayfire.ini` carries a mark of the baseline it was built from, and
  materialize renders it again when the mark is missing or names an older
  baseline, so a raw baseline copy or an old compose no longer leaves Wayfire
  without its keybinds. A checkout box composes from the checkout's baseline
  (`wm/wayfire/apply.go`, `wm/detect.go`, `cli/internal/updater/materialize.go`,
  `shell/deploy.sh`).
- **Scrolling layouts switch workspaces without exposing hidden columns.** The
  generated Hyprland animation override replaces workspace translation with a
  fade while scrolling is active, keeping the Hub's workspace timing and curve
  when one is set, and leaves other layouts on their preset's style
  (`wm/hyprland/config_settings.go`).
- **Workspace clicks use the workspace the widget selected.** The neutral
  workspace action resolver now keeps an exact provider id before falling back
  to a display name, so overlapping ids and names cannot redirect focus or
  window moves to a different workspace (`ui/Singletons/Wm.qml`).
- **Wayfire windows stay attached to their workspace everywhere in the
  desktop.** Window and output frames now carry the same opaque workspace id as
  the workspace frame, so active-workspace filters, fullscreen checks, widget
  power saving, and deck frost see the windows on screen
  (`wm/wayfire/frames.go`, `wm/state.go`, `ui/Singletons/Wm.qml`).
- **Power profile controls work with Fedora's default provider.** The Hub,
  Nomarchy, game mode, and `ryoku-power` send profile reads and writes through
  the shell daemon's provider-neutral D-Bus client, so tuned-ppd works alongside
  the existing power-profiles-daemon path.
- **Fedora and Void desktop helpers stay on their native package managers.**
  Package search, update counters, build hints, Ryovm, Rashin package history,
  compositor reclaim, and Ryotunes installation no longer fall through to
  pacman-only commands. Screen recording also falls back to an encoder the
  machine supports when H.264 is unavailable.
- **Wayfire can send a window to the previous or next workspace.** The
  `SUPER + SHIFT + Prior` / `Next` rows were reported as unsupported because
  wayfire's grid has no native relative-move method; the provider now steps the
  focused window along its own grid with the same row-major wrap the workspace
  pills and `workspace.cycle` use, so the two chords work like they do on
  Hyprland and niri (`wm/wayfire/act.go`).
- **Ryostore finds script installers published under their bundle.** Bundles
  that ship their installer at `bundles/<id>/installers/<name>.sh` (Ryoku for
  Zed, The Influencer) failed to install with "the installer exited with an
  error" because the store only looked in the catalogue root; the owning
  bundle's directory is checked first now, with the root kept as the legacy
  fallback (`apps/ryostore/backend/extras_assets.go`).
- **The Prowl pages fit their window.** Overview's traffic and live-route cards
  span the page again instead of squeezing into half of it, where numbers ran
  past the card edge and left a tall empty card. Activity stacks its platform
  and model tables while they would be cut off, and the Toolkit and Rashin-lanes
  cards switch to their compact layout before they overflow
  (`rashin/web/src/lib/pages/prowl/`).
- **Console card headings keep their kanji gloss beside the title.** Long
  descriptions no longer let the gloss drift into the middle of the card
  (`rashin/web/src/lib/ui/Card.svelte`).
- **Project cards keep each number under its label.** Values no longer push
  across the column divider, and harness details line up the same way
  (`rashin/web/src/app.css`).
- **Visualizers drag like every other widget in the Stage Editor.** The frame
  owns the move, so the look follows the pointer one to one, snaps to the same
  guides, moves in a group, nudges with the arrows, and writes
  `visualizer.json` once on release instead of easing behind the pointer and
  rewriting the store every frame. The size grip and turn dot still work
  (`shell/quickshell/shell/modules/visualizer/`,
  `shell/quickshell/shell/modules/stage/StageSelection.qml`).
- **Every Desktop icons setting does something.** Show icons no longer writes
  the opposite value. Start from, Fill direction, Spacing, Edge margin, and Keep
  clear of panels re-lay the icons already on the desktop as one undo step,
  sorting orders folder and stack contents too, and the Auto label style follows
  the wallpaper's lightness again
  (`shell/quickshell/stage/modules/ii/editMode/EditDesktopIconsPage.qml`,
  `shell/quickshell/stage/modules/ii/background/shortcuts/`).
- **Desktop folders are real folders.** Add apps to desktop highlights an app
  wherever it is, including inside a folder or the Apps stack, says where it
  is, and can add straight into a folder or a new one; an app is never placed
  twice. Folders can be created from the desktop menu or the Desktop icons
  page, renamed in place, filled from the same app picker, and dissolved, and
  each app inside has Open, Take out, Move to folder, and Remove
  (`shell/quickshell/stage/modules/ii/background/shortcuts/`,
  `shell/quickshell/shell/modules/desktop/DesktopContextMenu.qml`).
- **Every widget moves in the Stage Editor again.** A press anywhere inside a
  widget's frame selects it and a drag moves it, whatever the widget's own
  buttons are and whichever bar style is on, for built-ins, Shima and Python
  faces, and store tiles alike; a selected group still moves together with one
  undo step. Double-click or right-click opens the widget's settings. A locked
  widget now shows a lock, says "Locked" when dragged, and has Lock and Unlock in
  its action strip instead of silently refusing to move
  (`shell/quickshell/shell/modules/stage/StageOutline.qml`,
  `shell/quickshell/shell/modules/desktop/WidgetSlot.qml`,
  `shell/quickshell/shell/modules/desktop/PluginDesktopSlot.qml`).
- **The framing dock's turn and mirror buttons work every time.** After a wheel,
  pinch, or touchpad zoom the steps were never written and the preview stopped
  following the dock, so a turn or mirror saved but did not show, and the next
  drag overwrote it. The settled steps are written now, the dock's buttons take
  the click even when the pointer drifts, and a click between buttons no longer
  reaches the picture's drag or double-click reset
  (`shell/quickshell/stage/services/WallpaperLayout.qml`,
  `shell/quickshell/stage/modules/ii/editMode/EditWallpaperFramingOverlay.qml`).
- **Wallpaper framing stays where it was released and every layer follows it.**
  Dragging after a zoom no longer bounces when the committed record reloads,
  and mirror or rotation redraws the shown picture after a reveal transition.
  Cut-outs and the Parallax backdrop now share the wallpaper's zoom, offset,
  rotation, and mirror. Widgets, icons, and the visualizer dim and stop taking
  input during framing (`shell/quickshell/stage/services/WallpaperLayout.qml`,
  `shell/quickshell/shell/modules/wallpaper/Backdrop.qml`,
  `shell/quickshell/shell/modules/wallpaper/WallpaperFramedPlane.qml`,
  `shell/quickshell/shell/modules/stage/StageLayer.qml`,
  `shell/quickshell/shell/modules/stage/StageBackdrop.qml`).
- **Desktop icons appear and respond as soon as their store is ready.** A late
  store load no longer leaves them hidden; adding and removing apps updates the
  desktop at once, and adding an app unhides the layer. Right-click opens the
  icon's own Open, Rename, Details, Copy, and Remove dialog, and files, folders,
  and web or mail links can be dropped onto the desktop
  (`shell/quickshell/stage/modules/ii/background/shortcuts/`).
- **Stage Style changes the live palette everywhere.** Mode, wallpaper scheme,
  source colour, and named themes now use the same `matugen.json` and
  `shell.json` seams as the Hub, so the page shows the real current state and
  every change can be undone. Saved looks include the wallpaper, theme, mode,
  scheme type, and source colour
  (`shell/quickshell/stage/modules/ii/editMode/EditStylePage.qml`,
  `shell/quickshell/stage/modules/ii/editMode/EditStylePresets.qml`).
- **Removing one visualizer no longer removes the rest.** Remove targets only
  the selected instance, turns the visualizer off only after the last one is
  gone, and undo restores the instance at its original index with all settings
  (`shell/quickshell/shell/modules/visualizer/Singletons/Config.qml`,
  `shell/quickshell/shell/modules/stage/StageWidgetProvider.qml`).
- **Canvas resizing writes once instead of on every pointer move.** The frame
  previews size locally, commits the per-display store on release, and creates
  one undo entry, keeping resize smooth and store reloads out of the gesture
  (`shell/quickshell/shell/modules/desktop/WidgetSlot.qml`,
  `shell/quickshell/shell/modules/desktop/PluginDesktopSlot.qml`,
  `shell/quickshell/shell/modules/stage/StageOutline.qml`).
- **Setting rows reserve the full requested control width.** `controlWidth` is
  no longer truncated to an integer, so buttons such as Choose keep their label
  instead of eliding it (`ui/SettingRow.qml`).
- **The keypad choice reaches the login greeter.** Both compositor providers
  now publish the session's effective numlock state to
  `/var/lib/ryoku/greeter-numlock` on every apply (the same hand-off shape as
  greeter-primary), so the login screen and the lock screen agree with the
  session instead of forcing the keypad on for everyone
  (`wm/greeter.go`, `wm/hyprland/apply.go`, `wm/niri/apply.go`).

- **The Glass plugin says what it costs on NVIDIA.** Liquid-glass blur and
  refraction re-render per window on every monitor, and reports say it turns
  visibly laggy on NVIDIA multi-monitor setups; the plugin's own card now
  carries that caveat whenever an NVIDIA driver is active, joining the
  Cursor motion plugin's note (`wm/hyprland/config_plugins_tier.go`).

- **The night light warms the screen on niri.** Users reported it doing
  nothing there. The niri backend is now wlsunset, the small day/night gamma
  daemon in extra, which speaks the gamma protocol niri serves and holds the
  screen at the chosen temperature; the shipped niri variant depends on it, so
  every install has the backend and the old gammastep drops out as an orphan
  on the next update (`wm/niri/act.go`, `wm/niri/caps.go`,
  `../release/packages/ryoku-desktop-niri/PKGBUILD`).
- **A category-folded Hermes skill reads as wired.** Hermes keeps skills under
  category folders, so `~/.hermes/skills/ryoku` can be a real directory with
  the skill link nested inside it. `ryoku-rashin status` only ever checked
  for the link itself, so it reported `skillWired: false` (and setup re-ran
  without fixing it) while the skill loaded fine (#297). Wire, status and
  unwire now follow that layout: a real dir with no SKILL.md of its own is a
  category, the link lives inside it, and unwire removes the link and leaves
  the folder. A foreign skill dir (one carrying its own SKILL.md) is still
  never clobbered (`rashin/backend/agents.go`).
- **Clicking SAVE no longer eats the text you just typed.** A TapHandler
  button never takes focus from a TextInput, so the field's editing-finished
  (its commit into the draft) did not fire when the user typed and clicked
  SAVE, REVERT or the list footer's + directly: the Session page's "At Login"
  commands looked saved, the row count persisted, and the text vanished at
  logout (#294). `Btn`/`IconBtn` gained a `stealFocus` opt-in that grabs
  focus on press the way a real toolkit button does; the action bar and the
  list footers use it. Row minus buttons stay passive (their commit's rebuild
  would destroy the delegate mid-tap), so the Session page also folds the
  one live edit into every list mutation.
- **Fn+F10 locks the touchpad again on laptops that report the key twice.**
  ASUS machines (and others) send the touchpad key from two input devices at
  once, so one press toggled the pad off and straight back on and the key
  looked dead. A second toggle within 0.7 s is now treated as the same press,
  on Hyprland and niri. A pad left locked off is also named with a toast at
  login, since the lock survives reboots by design.
- **Agent and Chat no longer stall on harmless commands or leave tool calls
  pending.** Tool updates carry their output as a list of blocks, which the
  daemon could not parse, so rows froze at PENDING. Rows now carry the command,
  final status, and output or diff. Read-only calls can run under the shared
  approval mode; writes, installs, and secret reads still ask. Harnesses that
  expose models as a config option also show and switch their complete list
  (`rashin/backend/acp.go`, `acptools.go`, `readonly.go`, `ws.go`,
  `config.go`).
- **Rashin's Hermes setup passes only the installer flags that build supports.**
  Setup hardcoded `--non-interactive --skip-browser --skip-computer-use`, but
  the official installer exits 1 on any option it does not recognize, so the
  day upstream dropped `--skip-computer-use` every "Set up Hermes agent" failed
  with `unknown option: --skip-computer-use` (issue #279). Setup now downloads
  the script and passes `--non-interactive` (the guard against the hidden tty
  prompt) plus each optional flag only when the downloaded script names it, so
  upstream growing or dropping an option can no longer break the one-click flow
  (`rashin/backend/setup.go`).
- **Suspend fails closed, wake recovery starts immediately, and fast user
  switching no longer exposes or blocks a session.** The foreground shell owns
  login1's delay inhibitor and long-lived hard block. Before that singleton
  moves, it confirms a session-and-generation-scoped qylock on the outgoing
  login; every other online same-user session is directly locked and observed
  for foreground activation. Package updates with only inactive sessions
  secure all of them without starting services against an SSH or stale display
  environment. The daemon reconnects to replaced login1 owners or signal
  streams without dropping valid protection. Resume starts output and lighting
  recovery immediately, puts a deadline on each compositor-provider attempt,
  and keeps retrying through the panel retrain window. Generated hypridle policy
  is idle-only. Login, deployment, and package updates replace power owners as
  one guarded transaction; doctor stages a complete qylock repair for the next
  managed shell activation. A failed live cutover stays protected until retry
  or reboot (`shell/ipc/sleepwake.go`,
  `system/hardware/power/ryoku-idle`,
  `system/hardware/power/ryoku-clamshell`, `hyprland/modules/misc.lua`).
- **A crashed lock client can no longer lock out later locks.** The wrapper's
  launch guard and generation lease were open fds that quickshell inherited
  into its coprocess tree; a watcher surviving a killed client kept holding the
  flock, and every later lock then exited silently without a screen. The
  client tree starts with both guard fds closed, so a stuck lock self-heals on
  the next request on either compositor (`qylock/quickshell-lockscreen/lock.sh`,
  `tests/qylock-lock-fd.sh`).
- **niri draws the window border the user sized.** niri 26.04 keeps its border
  off unless the block carries an explicit `on`, so the sized border never drew
  and the thickness slider did nothing; per-app overrides resolve the same way
  (`wm/niri/config_layout.go`).
- **A packaged niri box gets every helper the shell calls.** The neutral leaf
  scripts ship with the shell, hypridle and hyprpicker are base dependencies,
  idle management renders its own config from the Hub policy, and the dev
  deploy lays only the live provider's scripts so a checkout no longer masks
  what a package is missing (`release/packages/*/PKGBUILD`, `shell/deploy.sh`,
  `system/hardware/power/ryoku-idle`).
- Settings rejects null desktop save and preview requests before they can
  replace saved preferences. Empty JSON stores containing `null` now recover
  as an editable empty store instead of crashing the next edit.
- Saved window animation overrides using `snap` no longer report a missing
  bezier after switching presets. The base loader supplies the Minimal curve;
  active presets and custom curves can still override it.

### Added
- **`CardColumns`: a page body of blocks, laid into balanced columns.** It takes
  the children a page already declares, measures them at the column width, and
  splits them so the columns end level, with a `fullWidth: true` child taking a
  band across them; `colWidth` is published for a delegate that sizes itself to
  its column.
- **A numeric readout is typed into.** `SettingRow` turns a stepper's number or a
  slider's percentage into a field on click or Enter and reports the typed text,
  which `SettingsSheet` clamps into the row's own range and stores in the kind the
  row speaks.
- **A folded card says what it hides.** `SettingCard.summary` puts a count
  ("4 SWITCHES") in the header of a collapsed group, because a folded card with no
  trace of its contents reads as an empty one.

### Fixed
- **A Hub page holds still.** Section switches used to flicker: the incoming page
  was centred from its measured height and had its rows inflated by a timer that
  fired for up to three seconds after it appeared, so cards hopped while the reader
  was already looking at them. Content now anchors to the top, the fly-in is the
  crossfade alone, and the page's first layout is synchronous.
- **Every Hub scroller answers the wheel.** The rail, the page bodies and the
  popover lists showed a scrollbar that ignored the wheel, so a page taller than the
  window could only be dragged, and the rail's lower sections could not be reached
  by hand. `WheelScroll` scrolls them, clamped to their bounds.
- **Bar Studio uses the window.** BAR STYLE is a full-width band that fills its rows
  with tiles instead of cramming eight into half the page, and the LAYOUT card no
  longer promises controls that are not below it.
- **Widget previews stay inside their card.** A preview could be scaled past its
  natural size and clip flush against the footer, so the clock's digits ran into the
  widget's name and toggle; previews are now capped at their natural size and the
  clock reports its real height.
- **Descriptions are readable again.** `inkMuted` and `inkFaint` sat below the
  4.5:1 floor this document promises once the wallpaper dimmed the palette; both
  tiers are raised.
- **The Profile page says which compositor you are running.** The dossier read
  "Hyprland" from a hardcoded name; it now reads the session's own compositor.
- **A tab never moves its neighbours.** Every tab plate reserves the `//` lead as
  a slot and only inks it when active, so selecting a tab no longer widens that
  plate and shoves the others sideways, on any page.
- **A page's head and grid hold still across tabs.** The sheet's geometry comes
  from the page's width, not from how many groups the open tab happens to have.
  A one-group tab (Window Manager's `BORDERS`, `MOTION`) used to shrink the sheet
  to a narrow column in the middle of the window and drag the title and tab row
  with it, which read as the whole page shuffling.
- **Unfolding a group no longer moves cards between columns.** The column split
  is kept until the set of visible blocks changes, so a drawer that opens spreads
  only its own column; measured: cards in other columns keep their exact x and y.
- **The Updates version pairs are readable.** Each pair is two columns with the
  incoming version carrying more ink than the one it replaces, instead of one
  run-on string at the smallest type.
- **The Hub's page corners are quiet.** The decorative marginalia strips beside the
  FILES and UPDATES buttons are gone: they crowded those controls and carried
  hand-written group indices that were often wrong.

### Changed
- **Fix with AI opens the selected Agent harness in a terminal.** The doctor,
  Hub Updates page, console tips and findings, and `ryoku-rashin fix` launch a
  supported harness in the vault with the problem as its first message. It
  opens in place from a terminal or in the Default Apps terminal from a GUI,
  under its own user unit so a daemon restart does not close it
  (`rashin/backend/fixterm.go`, `fixcli.go`, `fixsession.go`,
  `rashin/web/`).
- **The Hub's chrome is one fixed layout, not a per-page guess.** The `FILES` and
  `UPDATES` chips are control-sized (`30` tall, `S4` padding) and take the page's
  own right inset, so they line up with the last card instead of floating inside
  it, and Profile's `EDIT` sits below them rather than stacking under `UPDATES`.
- **A tab switch fades instead of snapping.** The card set crossfades on a tab
  change the way a page swap does, and a disabled control stays legible at half
  opacity rather than nearly invisible.
- **Window Manager's cannot-do list folds.** The tab keeps the list, behind a
  header that says how many settings it holds, instead of opening on a wall of
  near-identical lines.
- **Input's keyboard band carries the facts.** The layout, variant, and the caps,
  compose and switch keys sit beside the diagram, and the pointer descriptions
  fit one line each.
- **Every hand-built list is on the settings-row rhythm.** Import's "what it
  brings over" plate, Updates' package and commit rows, and Displays' saved
  profiles drew their own tighter spacing (8px between lines, text close to the
  container edge); they are now cards and rows with `S4` insets and a hairline
  between rows, the same as every schema page.
- **Every description fits its row.** A settings description is one line and 60
  characters at a three-column card, a page blurb 70. Measured on the live Hub:
  no description elides any more (was 8), and the two-line rows fell from 52 to 7,
  all of them rows whose own control is wide.
- **Autostart and Environment are one Session page.** Two thin pages became one
  with two named clusters (what runs at login, the variables the session exports);
  an old deep link or the remembered section still lands on it.
- **`Sw` shows its state twice.** The track tints and the knob fills as the switch
  goes on, because an off switch drawn as an empty outline reads as an unchecked
  box at a glance.

### Added
- **The Hub fills the window it opens in.** A framed page takes the width beside
  the rail instead of a centred `Tokens.pageMax` column, its head sits on the body's
  grid, and the card grid runs as many columns as the measure holds (three on a
  page-wide window). A page with few groups gets fewer, wider columns rather than
  a lone card beside a window-wide gap. `Tokens.contentMax` still caps a stack of
  prose, and a page that reads better short caps itself.
- **The picker's option count is gone from the row.** `PickBar` showed how many
  options the catalogue held beside its chevron; that number means nothing to a
  reader, so the chevron alone is the affordance now.

### Removed
- **The Hub's orphaned rices schema.** `schema/RicesPage.js` was a generated
  inventory with no consumer left after the rices moved to ryogami.
- **The decor level and its rich tier.** `Tokens.decor` and the flags derived
  from it (`decorRich`, `decorMinimal`, `showPosters`, `showGrid`, `showGrain`,
  `showSeals`, `monoHeads`) are gone, along with the `hubDecor` shell.json key
  they read: one setting voice ships now. `fTitle` is 32 everywhere,
  `SettingCard` and `Cell` use sentence case at every width, `Grain` keeps a
  fixed art opacity, and the poster plates `Decor`, `Placard`, `DitherField` and
  the `DecorStore` singleton are deleted from `Ryoku.Ui` (their only callers were
  the Hub's rich tier and ryovm's hero plates).

- **The bar stream can drift again when nothing is playing.** A new "Drift when
  silent" switch keeps the gap stream animating on any power profile, not only
  Performance. It sits next to Gap animation in the bar control centre and under
  Settings > Performance, ships off so a quiet desktop still idles cheap, and
  music animates the bar either way (`shell/services/Perf.qml`,
  `bar/barstyles/qsbar/controlcenter/routes/BarsRoute.qml`).
- **Ryotunes skins are a RyoStore category.** RyoStore serves the community
  Ryotunes-skin catalogue as `ryotunes-skins` (group `wear`): a skin installs
  as a generic product into `~/.local/share/ryoku/ryotunes-skins/<id>/` with a
  receipt, and Ryotunes searches it as its "store" skin source. The store only
  installs and removes; the worn skin is chosen in Ryotunes (Settings ›
  Appearance, or `ryotunes-cli skin use`), and an item reads as active when
  `~/.config/ryotunes/client.json` `skin` equals its id. `ryostore open
  ryotunes-skins` opens the store on it
  (`apps/ryostore/backend/provider_ryotunes_skins.go`).
- **Key sounds: a keyboard sound on every key press, from the compositor.**
  `hyprland/plugins/keysounds` is Ryoku's first compositor plugin: Hyprland
  sees every key before any app does, so one plugin covers every window with
  nothing grabbing input. Samples play through libcanberra (the sound server
  caches them, so a press costs one small request and presses mix there), a
  random variant per press, with dedicated samples for Space, Enter and
  Backspace and their releases when the profile has them. Eleven profiles ship,
  each a recording of the real switch cut from the MIT-licensed Mechvibes packs
  at build time and named for it: cherry-mx-blue, cherry-mx-brown (default),
  cherry-mx-black, cherry-mx-red, topre, creamy, nk-cream, holy-panda, tealios,
  crystal-purple, oreo. `ryoku-keysounds-import <pack>` turns any Mechvibes
  pack into a profile of your own under `~/.local/share/ryoku/keysounds/`, and
  a plain folder of samples named by role is one too. Off by default;
  Settings > Plugins > Key sounds turns it on, picks the switch, sets the
  volume; a change is heard as it is picked. Package `ryoku-keysounds`.
- **Hyprland plugins rebuild themselves after a Hyprland bump.** Every plugin
  copy Ryoku builds carries an `.abi` receipt (the compositor build it was
  compiled for), `ryoku doctor` rebuilds each enabled plugin whose receipts no
  longer match the installed headers on every `ryoku update`, and `deploy.sh`
  builds through the same `ryoku-hub hypr plugins rebuild --stale` instead of
  its own makepkg loop, rebuilding on any ABI change rather than only a
  Hyprland version change, which is what left a cursor-motion plugin refusing
  to load after an aquamarine bump (`cli/internal/doctor/reconcile_hypr_plugins.go`,
  `shell/deploy.sh`; see `docs/hyprland-plugins.md`).
- **A documented fix for TVs and ultrawides that refuse a resolution.** Some
  panels (LG ultrawides, TVs over HDMI) list a mode but snap back to a smaller
  one, with Hyprland logging "REJECTED available mode" beside "atomic drm
  request: failed to commit" -- the DRM backend rejecting buffer-format modifiers
  for that sink. `monitors_user.lua.example` now documents the `AQ_NO_MODIFIERS=1`
  override that cures it (Ryoku already sets it on AMD/Intel but not nvidia, where
  it can crash a hybrid laptop, so a single-GPU nvidia TV box sets it by hand),
  plus a note on Hyprland's whole-pixel scale rule
  (`hyprland/monitors_user.lua.example`).
- **Ryotunes joins the matugen app suite.** The native music client reads its
  palette as a Ryoku skin: matugen fans the Material 3 roles into
  `~/.config/ryotunes/skins/matugen/skin.json`, the user skins dir where the
  client's Skin singleton loads it as the "System" theme, regenerated on every
  wallpaper change (`shell/matugen/templates/ryotunes.json`,
  `shell/matugen/apps.toml`, `shell/ipc/matugen.go`, `../hub/backend/matugen.go`).

### Fixed
- **One shared Bluetooth name resolver, used by every surface.** `Ryoku.Ui`
  gains `BtName`, which turns a Quickshell Bluetooth device into the name to
  show: it keeps a real user alias, otherwise takes the device-reported name,
  and skips a BlueZ alias that is only the device's own address
  (`ui/lib/bluetooth.js`).
- **Niri screen sharing works with the GNOME portal again.** Ryoku's
  `GDK_BACKEND=wayland,x11,*` preference was inherited by
  `xdg-desktop-portal-gnome`, which then treated the Niri session as an
  incompatible display server and exposed Settings only, leaving OBS,
  browsers and Electron clients without a ScreenCast backend. The portal
  service now drops only `GDK_BACKEND`, while normal GTK applications keep
  Ryoku's Wayland-first preference
  (`shell/systemd/user/xdg-desktop-portal-gnome.service.d/10-ryoku.conf`).
- **The gap stream clears when it stops instead of freezing a frame.** A silent
  bar with no drift left the last shader frame stuck in the gaps; it now hides,
  so the stream reads as off, then on when audio returns
  (`bar/barstyles/qsbar/modules/StreamShader.qml`).
- **Settings search for the workspace and launcher marks lands on the right tab
  again.** Those controls moved to the bar control centre's Identity tab, but
  the search index still sent "Workspace marker" and "Launcher mark" to the old
  Widgets page, so a search dropped you where they no longer were. They route to
  Identity now (`shell/modules/bar/barstyles/qsbar/controlcenter/ControlCenter.qml`).
- **Floating windows fit the screen they open on (#147).** Files, Ryoku
  Settings, Ryostore, Ryovm and the other fixed-size floating rules asked for
  1500x850 or bigger, so on a 1366x768 panel Files opened larger than the
  monitor and read as a stuck fullscreen that no dconf setting could undo. Every
  size in `hyprland/modules/window_rules.lua` is now capped at the monitor
  (92% wide, 88% tall) through Hyprland's size expressions, so the same rule
  fits a laptop panel and a desktop monitor.
- **Google Chrome loads pages and shares the keyring, like Chromium.** Ryoku
  pinned native Wayland and the GNOME keyring for Chromium (`chromium-flags.conf`)
  and for Electron apps (`ELECTRON_OZONE_PLATFORM_HINT`), but Google Chrome reads
  a different file, `chrome-flags.conf`, which nothing shipped -- so Chrome alone
  fell back to Xwayland, where on an NVIDIA card it renders pages blank while
  Discord and Chromium (both native Wayland) work. The one flags source now lays
  as both `chromium-flags.conf` and `chrome-flags.conf`, so Chrome gets
  `--ozone-platform=wayland` and `--password-store=gnome-libsecret` too. Delivered
  to fresh and existing boxes by the package and `materialize`.
- **Animations no longer break the desktop on a non-default preset.** Ryoku's
  signature window curves (`ryokuBloom`, `ryokuSettle`, plus `easeOutQuint`,
  `quick`, `almostLinear`, `ryokuWobble`) were defined only by the `ryoku`
  animation preset, yet the Hub's generated `settings.lua` references them for
  window motion on whatever preset is active -- so switching to any other preset
  (the dusky ports: bounce, air, fade, minimal, ...) left those beziers undefined
  and Hyprland threw its config-error overlay ("no bezier ryokuBloom /
  ryokuSettle"). The preset loader (`modules/animations.lua`) now defines these
  base curves before any preset loads, so `settings.lua`'s references always
  resolve; it ships in the desktop package, so `ryoku update` (materialize) heals
  an already-broken `settings.lua` with no regeneration.
- **Screen recording works on hybrid-GPU laptops again.** On a machine whose
  panel is driven by a card gpu-screen-recorder can't enumerate (an AMD iGPU
  display alongside a discrete NVIDIA GPU), the backend probe mistook the webcam
  gsr lists (`/dev/video0|1920x1080@30hz`) for a monitor and launched a KMS
  capture that died at once with "no /dev/dri/cardX device found", so recording
  closed instantly. With a live wallpaper up it fell to wf-recorder, whose VAAPI
  can't encode the compositor's dma-buf here, so it dropped to software and
  choked after ~5s. Such a box now records through gpu-screen-recorder's portal
  capture (PipeWire, GPU-encoded, and it composites the live wallpaper in), and
  the probe no longer counts a webcam as a monitor. KMS capture still leads where
  it works, so ordinary machines are unchanged. Ryoku Motion (studio) capture
  shares the path and is fixed too.
- **Recording no longer saves an empty clip when the desktop portal stalls.** On
  the hybrid boxes that record through gpu-screen-recorder's portal capture, some
  xdg-desktop-portal backends never negotiate a stream -- gsr stays alive but
  writes nothing, and a stalled gsr ignores SIGINT/SIGTERM so even stop couldn't
  end it. The recorder now judges the capture by frames actually landing, force-
  kills a stalled gsr, and falls back to wf-recorder (caching that backend so the
  next capture skips the doomed portal probe).
- **The dock's window preview no longer opens alongside the music card.**
  Hovering the dock's music chip raised its now-playing card but also popped the
  app window-preview strip, because the band suppressed the app preview from a
  cursor coordinate that could desync from the chip. It now keys the suppression
  off the chip's own hover -- the same signal that raises the music card -- so the
  two surfaces are mutually exclusive.
- **Device lighting is re-applied on resume from suspend.** Theme colours only
  reached the RGB devices on a palette change and at login, so after waking from
  suspend an OpenRGB motherboard/RAM/mouse (which reset on power loss) sat on its
  firmware default and the keyboard could hold a stale colour. The always-on
  shell daemon re-applies it on the wake edge, beside restoring output power, so
  the job no longer rides a hypridle `after_sleep_cmd` -- the generated idle
  config carries no sleep hooks at all.
- **Video decode no longer freezes on hybrid laptops.** The session forced the
  nvidia VA-API/GLX drivers whenever the nvidia driver merely existed, so on a
  hybrid where the Intel or AMD iGPU drives the panel, video froze. It now takes
  the nvidia path only when nvidia actually drives the internal panel -- read
  from which card's connected eDP/LVDS/DSI connector reports -- and lets mesa
  auto-detect otherwise.
- **Recording no longer fails when a live wallpaper is up on a hybrid GPU.**
  With a live wallpaper the recorder captures through the desktop portal (gsr's
  KMS path drops the wallpaper layer); on some multi-GPU AMD boxes the portal's
  DMA-BUF negotiation fails, but gsr stayed alive long enough to pass the old
  2.5s liveness probe, so the recorder committed to a dead capture and cached the
  portal as working. The probe now requires the output file to actually grow
  before committing; a portal that produces nothing is marked bad and the capture
  falls back to wf-recorder (which records the composite, live wallpaper included).
- **GTK and Qt apps prefer native Wayland, so they scale crisply instead of
  breaking at fractional scales.** The session now sets `GDK_BACKEND`,
  `QT_QPA_PLATFORM`, `QT_AUTO_SCREEN_SCALE_FACTOR` and
  `QT_WAYLAND_DISABLE_WINDOWDECORATION` to name Wayland first (falling back to
  X11). On Wayland an app takes the compositor's fractional scale; under XWayland
  the same app hits `force_zero_scaling` and, at a non-integer or sub-1 scale,
  drew at 1:1 in the corner of a logical-sized window with empty margin around it.
  XWayland output now also uses nearest-neighbour filtering, keeping the residual
  scaled apps pixel-crisp rather than blurred. Ported from caelestia, dusky, and
  omarchy.
- **Rashin's one-click Hermes setup no longer stalls forever at "installing
  chrome" and "uv lock".** Setup ran the upstream installer as `curl | bash`,
  leaving its stdin on the pipe, so its optional-package steps (Playwright
  Chromium, whose deps helper is apt-only and hangs on Arch; and the `uv sync`
  build tools) fell back to a hidden `/dev/tty` prompt and blocked on a y/n and a
  sudo password the floating terminal never showed. Setup now downloads the
  installer and runs it `--non-interactive --skip-browser --skip-computer-use`
  (the desktop's own chromium covers the browser), and `ryoku-rashin` ships `gcc`
  so uv's native builds work without that apt-only helper
  (`rashin/backend/setup.go`, `release/packages/ryoku-rashin/PKGBUILD`).

### Added
- **`Spawn` (`Ryoku.Ui.Singletons`): the one way a surface starts a process.**
  `Spawn.run(argv)` (and `environment: Spawn.env` for a declarative `Process`)
  launches with Quickshell's private crash-recovery variables unset. An instance
  that has crashed once keeps `__QUICKSHELL_CRASH_INFO_FD` in its environment,
  naming the memfd of the config it came back from, and Quickshell reads it before
  it parses any argument, so a child inheriting it relaunched the desktop instead
  of starting itself. Every launch that can reach Quickshell, a desktop entry, an
  app or a terminal now goes through it; `ryoku-app` drops the same variables
  before it execs the terminal, so what a user types there is clean too. The rule
  is in `docs/conventions.md`.
- **The screenshot tool got the upgrade it needed, and learned to pin.** ryoshot
  now carries fourteen single-key tools that remember their own colour, width and
  fill, eight grips that recrop the captured region after the fact, a proper
  redaction that cannot be read back, a spotlight lens, an OCR region grab, Shift
  constraints, a colour picker with an eyedropper, and persisted settings. Ctrl+P
  pins the finished shot to the desktop as a floating card that outlives ryoshot,
  served by a new on-demand `ryopin` surface. The whole surface, Beautify
  included, now retints from the wallpaper palette like the rest of the desktop.
  See `ryoku/shell/CHANGELOG.md` for the detail.
- **`ryoku-app <role> -- <program>`** runs a program inside the app the role
  points at, so the shell can put a `Terminal=true` desktop entry in the user's
  own terminal without every caller learning that kitty and foot take trailing
  argv while alacritty and xterm need `-e` (`hyprland/scripts/ryoku-app`).

### Fixed
- **Rashin's vitals stream stops waking a sleeping discrete GPU.** `gpuVitals`
  called `nvidia-smi` on every tick and the `/ws/vitals` websocket ticks every 2s,
  so any connected Rashin client dragged a runtime-suspended card back out of D3
  (about 10 W on a hybrid laptop) twice a second and held it awake for the whole
  session. It now checks `power/runtime_status` first -- one sysfs read, no process
  spawn, and it never touches the card -- and reports no GPU while it sleeps, the
  same nil it already returned when nvidia-smi was absent
  (`rashin/backend/vitals.go`).
- **quickshell no longer SIGABRTs on every follow-wallpaper palette change.**
  `ryoku-cmd-folders` minted a brand-new timestamped icon-theme directory per
  palette change and switched the active theme straight to it, so the shell
  resolved a folder icon against a theme tree being deleted out from under it and
  aborted inside `QQuickPixmap::load` (a `__cxa_pure_virtual` call under
  `QIcon::pixmap` -> `QPlatformPixmap::fromFile`, issue #47). The script now keeps
  one fixed theme name whose content is published by an atomic symlink rename, so
  a concurrent reader sees either the whole old tree or the whole new one; it
  holds the previous generation one extra cycle so an in-flight lookup still
  resolves, and reaps the per-change directories older boxes leaked under
  `~/.local/share/icons` (`hyprland/scripts/ryoku-cmd-folders`).
- **Chromium's "is sharing your screen" bar no longer sits dead in the middle of
  the desktop.** On native Wayland that widget maps with an empty app_id and its
  geometry computed against the wrong work area (Chromium 517327175), so it lands
  mid-screen and accepts no pointer input at all: with the cursor confirmed on
  Stop sharing, and again on Hide, neither button fires, and there is no Chromium
  flag or policy that suppresses it. A window rule parks it on a special
  workspace instead, silently so the workspace never opens, and `no_focus` stops
  a widget you cannot click from taking the keyboard. The browser's own tab
  indicator and the site's stop control still show a capture is live
  (`hyprland/modules/window_rules.lua`).
- **Ryoku Settings groups keybinds under real section names again.** The legend
  read binds.lua a line at a time and opened a category on every comment line, so
  a section whose comment ran over several lines produced one empty category per
  line and filed its binds under the closing sentence of the paragraph. The
  Keybinds page listed eight empty groups and put the workspace binds under "on.
  Super+Alt+N sends the active window to that slot, staying on this desktop."
  Only the line that opens a comment block titles a category now, cut at its
  first sentence (`hub/backend/keybinds.go`).
- **Screen sharing asks which window or display to share again.** Nothing ever
  stops `graphical-session.target`, so `xdg-desktop-portal`, which is only
  `PartOf=` it, survived logout and kept answering for a compositor that had
  exited. Every ScreenCast request then timed out inside the frontend instead of
  reaching the hyprland backend: no source picker opened, and Discord, Chromium
  and every Electron client were handed nothing and reported the share as simply
  not working, with no error anywhere the user could see. The autostart now
  restarts the portal services once the desktop is up, and `ryoku doctor` heals a
  running session by comparing the frontend's start time against the
  compositor's (`hyprland/modules/autostart.lua`,
  `cli/internal/doctor/reconcile_portal_session.go`).
- **An autostarted or D-Bus-activated app now sees the session's environment.**
  The env push named five variables by hand, so anything systemd or D-Bus
  launched, an `~/.config/autostart` entry or the file manager over
  `org.freedesktop.FileManager1`, missed every other one: without
  `ELECTRON_OZONE_PLATFORM_HINT` an Electron app can land on Xwayland where it
  has no working screen capture, and without `GSK_RENDERER=gl` a GTK4 app takes
  the Mutter-only renderer path that never connects on wlroots and hangs at
  startup. It pushes `--all` now, so a variable added in `env.lua`, the Hub's
  Environment page, or `user.lua` reaches both launch paths with no second list
  to keep in step (`hyprland/modules/autostart.lua`).
- **Hyprland no longer crash-loops at login on hybrid NVIDIA boxes.** The mesa
  screencopy workaround `AQ_NO_MODIFIERS=1` forced modifier-less buffers NVIDIA
  can't import, so the first multi-GPU commit failed `drmModeAddFB2` and SIGABRTed.
  It is now set only when no NVIDIA driver is present (`hyprland/modules/env.lua`).
- **Ryoku Settings no longer goes invisible after switching to another monitor.**
  The window sized itself from `win.screen`, which briefly dangles during a
  monitor switch (non-null but reporting size 0); the unguarded read drove
  min/maximumSize negative and Quickshell forwarded that to the compositor,
  shrinking the toplevel to nothing (invisible and click-dead) while `qs` kept
  the single-instance lock so reopening no-oped. The read now requires a positive
  size (`hub/quickshell/shell.qml`).
- **Unplugging an external monitor no longer strands the remaining display.**
  Hotplug handling only re-ran DPI autoscale on `monitor.added`; `monitor.removed`
  now re-runs it too, so undocking re-lays out and re-scales the monitors that
  stay instead of leaving one at the gone display's offset with a blank wallpaper
  (`hyprland/modules/displays.lua`).
- **The Steam overlay and games no longer lag from the desktop compositor.** A
  game window (Steam, `steam_app_*`, gamescope) already dropped blur and shadow
  but still vsynced through the compositor, so opening the Steam overlay broke
  direct scanout and tanked the frame rate. Game windows now take the low-latency
  tearing path by default (`general.allow_tearing` plus an `immediate` rule on the
  steam-native match), cutting input lag and the overlay's frame-time hit with no
  Game Mode toggle; only an unthrottled fullscreen game tears, never the desktop
  (`hyprland/modules/decoration.lua`, `hyprland/modules/window_rules.lua`).

### Added
- **The screen-share source picker looks like the rest of the desktop.**
  `hyprland-preview-share-picker` shipped with no config, so the chooser opened
  as stock GTK in a themed session. It has one now, and a matugen template
  renders its stylesheet from the live palette on every wallpaper change: one
  click to pick, monitors labelled so the wrong screen is not a coin flip, and
  the restore-token checkbox hidden because `xdph.conf` answers it
  (`apps/hyprland-preview-share-picker/config.yaml`,
  `shell/matugen/templates/share-picker.css`, `hyprland/xdph.conf`).
- **Chromium pins the Wayland backend.** Chromium only recently made Wayland its
  default on Linux, and under Xwayland it never reaches the PipeWire capturer:
  `getDisplayMedia` falls back to X11 capture, which cannot see a native Wayland
  window, so screen sharing offers an empty or black source list. The flag makes
  that independent of the default (`apps/chromium-flags.conf`).
- **Setup verifies the chat backend before declaring success.** After enabling
  the daemon, `ryoku-rashin setup` runs `hermes acp --check` and reports whether
  the chat will actually start, so a working hermes CLI that still cannot run
  the ACP adapter surfaces at setup instead of as a silently dead chat later
  (`rashin/backend/setup.go`).
- **Super+Shift+A restarts audio.** Runs `ryoku-restart-audio` to recover sound
  when it does not come back after an update (`hyprland/modules/binds.lua`).

### Changed
- **Super+H hides the focused window, Super+Alt+H peeks the scratchpad.** Super+H
  was the peek and Super+Shift+H the stash, and the stash forced the window
  floating at 1280x800 centred, so a tiled window never came back to its slot.
  Super+H is now a round trip: it sends the focused window to the scratchpad, or
  brings it back when pressed on one already there, leaving geometry alone so
  hiding works as the minimise Hyprland does not have. Peeking moves to
  Super+Alt+H and Super+Shift+H is retired
  (`hyprland/modules/binds.lua`, `hyprland/scripts/ryoku-workspace`).
- **Super+T opens the Stash Features sidebar.** The floating Features page (the
  Stash board, with room for more panes) now has a keybind, growing from the
  right edge (`ryoku-shell menu stash`); Super+Shift+T (terminal) is unchanged
  (`hyprland/modules/binds.lua`).
- **Administrator passwords are asked for on a Ryoku island.** The shell daemon
  now registers as the PolicyKit1 authentication agent, so a privileged action
  prompts on the same island the keyring prompt uses instead of the stock Qt
  agent's grey dialog, and `hyprpolkitagent` is no longer started
  (`hyprland/modules/env.lua`, `hyprland/modules/autostart.lua`).
- **No raw "scale changed" popup when displays rescale.**
  `misc.disable_scale_notification` is set, so a login/hotplug/undock rescale by
  `ryoku-monitor` no longer flashes Hyprland's own toast over the shell's OSD
  (`hyprland/modules/misc.lua`).

### Changed
- **Super+W opens the wallpaper + theme menu bottom-centre; Super+C is freed.**
  The keybind now grows the frame's wallpaper menu from the bottom-centre edge
  (`ryoku-shell menu wallpaper`) instead of the old bottom-left menu, and the
  former Super+C binding is removed (`hyprland/modules/binds.lua`).
- **The desktop shell now has one Atoll bar and one bar-owned popup.** The
  ilyamiro and Ryoku Atoll looks remain, with their weather, media, connectivity,
  volume, battery and notification readouts left visible but inert. Power still
  opens from `Super+Escape` or the Atoll button; the old renderers, Washi and
  Atoll popup sets, sidebar entry paths, and their commands and settings are
  removed. Both sidebar bodies and their Stash/System logic remain mounted for
  the next UI, while the app launcher and frame stay in place. Ryoku Settings
  exposes only the live Atoll contract, and `ryoku doctor` prunes retired
  `shell.json` keys without touching preserved sidebar state.

### Fixed
- **Screen recording no longer leaves the desktop black or colour-inverted.**
  On GPUs whose DRM buffer modifiers Hyprland's screencopy path mishandles, the
  output was mis-restored when a capture ended, so after any capture (OBS,
  gpu-screen-recorder, hyprpicker, a screenshot) the whole screen could go black
  then negative until a reconfigure (Hyprland #11315, #8134). `AQ_NO_MODIFIERS=1`
  in the aquamarine backend sidesteps it; effective on the next login, and safe
  to drop once the upstream screencopy fix ships (`hyprland/modules/env.lua`).
- **The screen's colours are restored after a recording.** gpu-screen-recorder's
  KMS capture leaves Hyprland's colour management in CM space, washing the whole
  desktop out until the output is reconfigured (Hyprland #11284, #9286). Stopping
  a recording now waits for the recorder to release the capture, then reloads
  Hyprland to reset the screen (`hyprland/scripts/ryoku-cmd-screenrecord`).
- **Steam Big Picture and launched games render native and stay awake.** Steam is
  an XWayland app, so Big Picture and the client (class `steam`), launched games
  (`steam_app_*`) and `gamescope` inherited the desktop blur and shadow (per-frame
  GPU cost and a floating-card look) and the 0.94 inactive opacity, which turned a
  game translucent the moment focus left it; `hypridle` also had no fullscreen
  exception, so controller-only play dimmed at 5 min and locked at 10. A window
  rule now strips blur and shadow, forces them opaque, and inhibits idle while
  fullscreen (`hyprland/modules/window_rules.lua`).
- **Multi-monitor: switching to a workspace on another monitor no longer drags
  its windows to the focused monitor.** `scripts/ryoku-workspace` dropped the
  `workspace.move({ monitor = "current" })` that pulled the target workspace onto
  the active monitor before focusing it; it now just focuses the workspace, which
  already moves focus to the monitor that owns it (single-monitor unaffected).
- **`hyprpolkitagent.service` no longer fails out of the box.** `modules/autostart`
  imports `WAYLAND_DISPLAY` (and the session env) into the systemd user manager
  with `dbus-update-activation-environment --systemd` before starting the session,
  so hyprpolkitagent's `ConditionEnvironment=WAYLAND_DISPLAY` is satisfied, and
  `shell/systemd/user/hyprland-session.target` now Wants/After
  `graphical-session.target` so it is actually activated.
- **`ui/Seg` no longer clips long translated option labels.** Each segment sizes
  to its own text and the group wraps to a second line when its slot is narrow
  (Portuguese `Padrão|Plano|Adaptativo`, `arredondado|plano`); short sets unchanged.

### Added
- **The FN touchpad-lock key now toggles the touchpad.** New
  `scripts/ryoku-cmd-touchpad`, bound to `XF86TouchpadToggle`/`On`/`Off` in
  `modules/binds`, enables or disables every touchpad through `hyprctl eval`
  (`hl.device{ enabled }`, since the Lua config parser rejects the old
  `hyprctl keyword` device path), so the one hardware key that did nothing now
  works like the volume and brightness keys. The Ryoku Settings Keybinds legend
  reads the new binds live.
- **Brightness keys work on laptops AND desktop monitors.** New
  `scripts/ryoku-cmd-brightness`, bound to `XF86MonBrightnessUp`/`Down` in
  `modules/binds`, drives the laptop backlight through `brightnessctl` and every
  external monitor through `ddcutil` (DDC/CI) at once, so brightness is not
  laptop-only. `modules/autostart` also seeds the AI-translation key file
  (`ryoku-i18n ensure`).
- `hyprland` + `system/hardware/power`: **clamshell mode -- close the lid without
  sleeping when docked.** A new `modules/lid.lua` binds the laptop lid switch
  (`bindl switch:Lid Switch`) to `ryoku-clamshell lid`, which runs the shared
  lid-close policy (secure the lock when the close will suspend, then blank the
  internal panel when an external display is attached) and restores the layout
  on open. Autostart launches the `ryoku-clamshell` daemon that keeps the machine
  awake on lid close while on AC power with an external display (macOS-style:
  both are required, else it suspends); live docked mode treats the close as an
  output handoff and leaves the external session active. niri runs the same
  policy from its native `lid-close` switch event. The suspend policy and the
  logind drop-in live in `system/hardware/power/`.
- `hyprland` + `shell`: **`Super+Alt+D` opens the right (System) sidebar**, the
  mirror of `Super+D` for the left (Features) sidebar. The bind runs
  `ryoku-shell system`, a new IPC verb that toggles the System control centre;
  the Hub's keybind reference lists it automatically since it reads `binds.lua`
  (`hyprland/modules/binds.lua`, `shell/ipc/daemon.go`).
- `hyprland` + `hub`: **recordings are constant-framerate and crisp by default,
  and now configurable.** `ryoku-cmd-screenrecord` recorded variable-framerate
  with no quality flag, so clips felt like 30fps and imported as ~30 in editors.
  It now defaults to constant 60fps (`-fm cfr`) at `very_high`, and reads
  fps/quality/codec/encoder from `recording.json`, which the Hub's new Recording
  page writes. wf-recorder (the multi-GPU fallback) gained matching quality
  (VAAPI qp / x264 crf). Env vars still override everything.
- `hyprland` + `cli` + `shell`: **`user.lua` ships seeded with a header, not
  empty.** The hand-written override file Hyprland loads last is now seeded on
  install (like `keyboard.lua`) with a comment block spelling out the load
  order: Ryoku's base modules (replaced by updates), then `settings.lua`
  (generated from your Hub choices in `hypr.json`, rebuilt on Save), then
  `user.lua` (yours, never touched). `ryoku materialize` and `deploy.sh` seed
  it only when absent and never clobber it, so a hand-edit sticks across
  updates (`hyprland/user.lua`, `materialize.go`, `deploy.sh`).
- `rashin/backend`: **user.md works on a dev checkout now.** Without a packaged
  `/usr/share/ryoku/config`, Rashin gave up and treated all of `~/.config` as
  potentially user-owned. It now derives the baseline from the checkout
  `ryoku deploy` records (`~/.local/state/ryoku/repo`), diffing that checkout's
  `hyprland` tree, where the Ryoku-vs-user ownership actually lives, against
  `~/.config/hypr`; and even with no baseline at all it still names the
  always-user override files (`user.lua`, `monitors_user.lua`, ...), so an agent
  on a dev box can still tell Ryoku defaults from the user's own edits (`user.go`).
- `hyprland`: **Super+Esc opens the power menu** (`ryoku-shell power`) -- a
  vertical session strip (lock, logout, shutdown, restart, sleep). It is the
  delos bar's power access, since power leaves the island, but the bind works
  in every bar style.
- `rashin/backend` + `apps/fish` + `docs/rashin-terminal.md`: **Rashin in the
  terminal**, the command-line surface for the read-only Ask system. The
  `rashin` command turns natural language into an answer plus an optional
  ready-to-run command plan and places the selected command on the shell
  prompt. Its Prowl fast path gets terminal context, vault maps, bounded
  read-only tools, and the `propose` schema; its fallback is a fresh private
  read-only harness session. Neither path runs a command, presents an Ask
  approval, or writes to the Agent transcript. The daemon validates binaries
  and paths and assigns read/write/system/danger tiers. Shell adapters add
  Alt+R, correction reporting, and recipes; `habits.md` carries directory
  names and shell rhythms. The bar, launcher, console Ask sheet, and terminal
  share `rashin-asks.jsonl`, while `rashin -c` carries only the previous
  terminal exchange into a new ask (`rashin/backend/termserve.go`,
  `rashin/backend/termcli.go`, `apps/fish/conf.d/rashin.fish`).
- `shell/quickshell/overview` + `hyprland`: a new full-screen workspace overview
  (Super+Tab), a launcher-style expo that replaces the pill's workspace switcher.
  The compositor blurs the desktop (an `overview` layer rule) and a filmstrip
  shows the current desktop's workspaces as scaled mini-desktops with LIVE window
  previews (Quickshell `ScreencopyView` captures off-workspace toplevels, no
  compositor plugin). Click a workspace to switch, click a window to focus, drag
  a window between workspaces or up onto the desktop strip, hover a window for a
  ✕ that closes it, scroll/Tab to cycle the selection, Enter to commit, Esc to
  dismiss. Subtle Ryoku chrome: sharp corners, hard offset shadows, one
  vermillion accent, mono zero-padded workspace numerals with a small app-icon
  roster. A second level sits on top: DESKTOPS, each a block of ten workspace
  ids with its own 01..10 set; the top strip switches desktops (or Super+Alt+Tab
  cycles them) so you can keep separate sets of workspaces for different work.
  Empty gaps render as thin numbered slats so they stay visible and reachable
  without eating a full cell. `hyprland/scripts/ryoku-workspace` derives the
  current desktop from the active workspace and makes `Super+N` / `Super+Alt+N`
  desktop-relative (on desktop 2, `Super+3` focuses ws13, never ws3, and windows
  never jump desktops); the redundant Alt+Tab window switcher bind is removed.
- `rashin/backend` + `shell/quickshell/launcher`: **Quick Ask has bounded
  read-only tools.** A selected Prowl route can inspect machine facts, files,
  the Prowl code index, and URLs before answering. Broader read-only work opens
  a fresh private harness session; work that needs mutation returns
  `needsAgent` with a reason. Turns continue after the launcher closes, Cancel
  stops only the active ask, and `\resume` recalls `rashin-asks.jsonl` without
  another model call (`rashin/backend/quicktools.go`,
  `rashin/backend/askserve.go`, `rashin/backend/askhistory.go`).
- `rashin/` + `hub/quickshell/RashinPage.qml`: **Ryoku Rashin** is an optional
  local agent OS, off by default. One daemon maintains the fenced machine
  vault, serves the embedded Svelte console on loopback, runs Agent and Chat
  harness sessions, and handles separate read-only asks. Setup can install
  Hermes without clobbering an existing configuration; wiring adds reversible
  vault and skill pointers to detected harnesses. The Hub controls the gate,
  setup, and console, while the user service exits immediately until enabled
  (`rashin/backend/`, `rashin/web/`, `rashin/systemd/`).
- `rashin/web` + `rashin/backend`: the console grows from a glance into a
  **full local-agent utility**. Agent and Chat use separate three-pane
  workspaces with sessions, transcripts, tools, approvals, images, models, and
  usage; Ask gets its own read-only sheet and history. Memory, Skills, System,
  Vault, Wiki, Prowl, and About expose the daemon's local machine state. The
  Prowl section hosts the external gateway, code index, portable skills, and
  harness connections without replacing the user's harness model
  (`rashin/web/`, `rashin/backend/server.go`,
  `rashin/backend/prowlgw.go`).
- `shell/quickshell/launcher` + `rashin/backend`: a quick Ask answer is a
  launch point, not a dead end. The answer text is selectable and `/api/ask`
  returns verified action chips for files, directories, URLs, runnable
  backtick commands, and colours. Copy handles the whole answer; Continue with
  the agent carries a completed question and answer into Agent, while Move to
  the agent runs unfinished or `needsAgent` work there. Nonexistent paths and
  non-runnable command spans are dropped
  (`shell/quickshell/launcher/shared/AskPanel.qml`,
  `rashin/backend/ask.go`, `rashin/backend/handoff.go`).
- `rashin/backend`: **Ask has a fast route and a private harness route.** Prowl
  routes use its authenticated chat-completions gateway and bounded read-only
  tools. Agent model skips that path, and broader inspection opens a fresh
  read-only harness session for the ask. Both record only
  `rashin-asks.jsonl`; neither joins the Agent transcript or offers approvals
  (`rashin/backend/quick.go`, `askserve.go`, `lane.go`).
- `shell/quickshell/launcher` + `rashin/backend`: **The launcher learns the
  read-only Ask flow.** A `\` prefix streams working and answer markers, shows
  verified action chips, and can explicitly hand the result to Agent. Continue
  with the agent adds a From Ask card for the next message; Move to the agent
  runs the question immediately. No Ask tool call waits on an approval
  (`shell/quickshell/launcher/shared/AskPanel.qml`,
  `rashin/backend/handoff.go`).
- `rashin/systemd` + `rashin/backend` + `hyprland/modules/autostart`: the
  daemon now runs as a **systemd user unit** (`ryoku-rashin.service`) instead
  of riding the Hyprland session. `ryoku-rashin enable` does
  `systemctl --user enable --now`, so the dashboard is up at every login,
  survives compositor restarts, and restarts on crash; `enable --at-boot`
  adds `loginctl enable-linger` so it starts with the machine, before login.
  The unit runs `serve --if-enabled`, keeping `rashin.json` the single gate;
  without systemd everything falls back to the old detached spawn. The
  package ships the unit to `/usr/lib/systemd/user`, `deploy.sh` to
  `~/.config/systemd/user` (ExecStart rewritten to `~/.local/bin`), and the
  autostart.lua line is gone.
- `rashin/backend/web`: a **working strip** under the chat banner: while the
  agent acts, a pulsing dot names what it is doing live from the hermes
  stream (the running tool's title, `thinking`, `writing`, `waiting for your
  approval`), clearing at turn end and staying quiet during history replays.
  The hero and composer copy now call Rashin what it is, the needle (羅針),
  not the compass (羅針盤), whose 盤 is the dashboard itself.
- `rashin/backend` + `cli`: the vault gains two more generated layers, and the
  index follows the system. `ryoku-repo.md` is a **pre-indexed map of the Ryoku
  monorepo itself** (layout with file counts, key entry points, docs list),
  generated at package build by the `ryoku-rashin` PKGBUILD and shipped to
  `/usr/share/ryoku/rashin/ryoku-repo.md` (a dev `deploy.sh` writes the same
  snapshot to `~/.local/state/ryoku/rashin-repo.md`), so agents navigate the
  distro's source without a checkout. `user.md` is the **user-owned changes
  layer**: it hash-diffs the shipped base config against the live `~/.config`
  and lists override files, edited files, and removed files, reindexed
  separately by a 2-minute fingerprint watcher in the daemon whenever the
  user's config drifts. `ryoku update` now reindexes the vault after configs
  land on both channels (checkout and packaged), best effort, so the maps
  always describe the system that is actually running.
- `rashin/backend/web`: the dashboard scales to the viewport instead of hugging
  the left edge on wide screens: the content column centres (up to 1480px),
  and the hero, stat blocks, type, and chat art grow with `clamp()` between
  laptop and desktop sizes.
- `hub/quickshell/PerformancePage` + `shell/quickshell/{visualizer,pill,widgets}`:
  a **Performance Optimizations** section in Ryoku Settings, tweaks for modest
  hardware (most off by default; the visualiser freeze defaults on) and written to
  `~/.config/ryoku/performance.json` (watched live, no reload). Freeze the
  visualiser when no audio plays (it stops drawing at zero CPU and resumes on
  sound), unload the visualiser entirely when silent to free its ~190 MB of
  GPU/scene-graph memory (the daemon parks the process after a 30s silence grace
  and brings it back on audio, gated so a probe failure never drops the surface),
  freeze the pill bead's idle swirl, pause the desktop widgets' animation while
  windows cover them, and unload the widgets entirely once every screen is
  covered to free their ~250-400 MB (reloaded the moment an empty desktop
  returns). The visualiser also runs `cava` only while audio
  actually plays (default on), so a silent desktop no longer samples at 60fps for
  nothing.
- `hyprland/scripts/ryoku-cmd-game-mode` + `system/hardware/network` +
  `shell/quickshell/pill`: a one-click **Game Mode** in the Control Deck. A
  Utilities switch flips `Flags.gameMode`; the shell bridges it to the helper,
  which strips the compositor to its low-latency path through `hyprctl eval` (the
  Lua-parser path, since `hyprctl keyword` is rejected): no blur/shadow/rounding,
  animations off, `allow_tearing` with an immediate rule, and fullscreen-only VRR.
  It disables 802.11 power-save on every WiFi device (a pure latency win, with no
  reconnect and no throughput cap) via the privileged `ryoku-wifi-powersave`
  helper (`iw`), authorized passwordless by a polkit rule so the toggle stays one
  click, and pulls Do-Not-Disturb on. Fully reversible: `hyprctl reload` drops the
  eval overrides, the WiFi helper restores each device's prior power-save, and DND
  returns. Adds `iw` to the base set. Covered by `tests/game-mode.sh` and
  `tests/wifi-powersave.sh`.
- `shell/quickshell/plugins` + `hub/quickshell/PluginsPage`: a shell plugin
  system. A plugin ships a service + one adaptive `content/Widget.qml` (glyph /
  compact / full); the shell owns each host's layer, shape, size, and motion, so
  plugins read as native. v1 hosts: frame popout (fused into the frame blob in the
  pill) and desktop widget (the wallpaper layer). Discovery is
  `plugins/discover.sh` (catalogue + `~/.config/ryoku/plugins.json`), the
  signature kit is the `Ryoku.PluginKit` QML module (`plugins/kit`), placement is
  edited in Ryoku Settings -> Plugins and persisted by `ryoku-plugins-place`, and
  `ryoku-shell plugin <id>` toggles a frame popout. The legacy `wallhaven` plugin
  is reworked as the worked example. See `docs/plugins.md`.
- `hub/quickshell/GpuPage` + `hub/backend/gpu`: a System -> GPU page with a
  hardware-capability engine. Choose the graphics mode (Hybrid, Performance,
  Passthrough) and set up the optional GPU-passthrough stack, gated by checks (CPU
  virt, IOMMU, isolated dGPU group, which GPU drives the display, RAM, the virt
  stack) so it refuses anything unsafe. Dynamic vfio bind/unbind via a libvirt
  hook (no boot-time binding), kvmfr Looking Glass, swtpm + Secure Boot. The
  one-time "Enable passthrough" is reversible. Running virtual machines lives in
  the `apps/ryovm` app (quickemu/quickget), not the hub.
- `hyprland/binds` + `hyprland/resize`: working window resize. `Super + Ctrl +
  arrows` resize the active window directly (repeating); the `Super + R` resize
  mode also accepts `hjkl`, exits on `Super + R`, `Esc`, or `Return`, and shows a
  toast on entry, since entering a submap is otherwise silent.
- `hyprland/binds` + `hyprland/animations`: a scratchpad you can fill. `Super +
  Shift + H` stashes the active window into `special:scratch` as a tidy 1280x800
  centred float, `Super + H` toggles it, and a new `specialWorkspace` slide-and-fade
  drops it in.
- `shell/quickshell/sidebar` QuickStrip: a Night Light quick-toggle joins Do Not
  Disturb and Keep Awake, reading and toggling `hyprsunset` (the warm screen) live
  via the night-light script, so it stays in sync with the `Super + U` utility and
  the hub's Comfort tab.
- `hyprland/binds`: `Super + K` opens the keybind reference, the hub's live
  shortcut legend read from `binds.lua`, so the full shortcut list is one key
  away.
- `shell/quickshell/pill/Bar.qml` + `hub` (Shell -> Bar): an opt-in top bar, an
  alternative to the morphing pill island. The pill draws it inside the frame's
  own blob field, so the frame's top simply thickens into the bar (no separate
  program, no seam): the brand mark and workspace dots on the left, the clock in
  the centre (it opens the calendar), now-playing, the system tray and power on
  the right. Ryoku Settings -> Shell -> Bar turns it on, which hides the resting
  pill island so the two never overlap; surfaces still open from their keybinds
  and melt in and out of the bar centre. Default off.
- `shell/quickshell/switcher` + `hyprland/binds`: an Alt-Tab window switcher. A
  full-screen overlay (its own `qs -c switcher` instance, like ryoshot) lists the
  open windows in most-recently-used order as app-icon + title cards, opens with
  the previous window selected (hold Alt, tap Tab, release to switch back), and
  Tab or the arrows cycle, Enter or a click activates, Escape cancels. Bound to
  `Alt + Tab`; the frame and pill identity are untouched (separate overlay layer).
- `hyprland/themes/{washi,soft_color,mountains,crt,drift}`: five more theme rices.
  `washi` (warm vermilion on dark paper, clinical motion), `soft_color` (dreamy
  peach pastel on slate-blue), `mountains` (desaturated earth tones) and `crt`
  (cyan phosphor glow on near-black) ship fixed palettes; `drift` is a slow, airy,
  breathing look-only rice that follows the wallpaper. All opt-in from Ryoku
  Settings; the frame and island keep the Ryoku identity.
- `hyprland/themes/compact` and `hyprland/themes/glass`: two look-only rices
  (colours still follow the wallpaper). `compact` is dense and tight (small gaps,
  light rounding, no shadow, a soft pop); `glass` is heavy frosted blur with
  translucent windows and a gentle springy pop. Both opt-in from Ryoku Settings and
  keep the frame and island identity.
- `hyprland/themes/cassette`: a new flat, sharp, sepia theme rice (no blur or
  shadow, `rounding 0`, tight gaps) in a muted YoRHa/NieR palette, filling the gap
  left by the rounded, glassy default set. Opt-in from Ryoku Settings; the frame
  and island keep the Ryoku identity, and its fixed palette applies when colours
  are set to the theme rather than the wallpaper.
- `hyprland/monitors_user.lua.example`: a hand-written manual monitor override.
  `hyprland.lua` now `require`s `monitors_user` (a `pcall`, after the generated
  `monitors.lua`), so `~/.config/hypr/monitors_user.lua` wins and lets you force a
  mode, a custom modeline, position, scale, rotation, or mirror for a panel whose
  EDID is wrong (for example a fake/generic EDID). It is never shipped or
  overwritten, and `ryoku-monitor` leaves any output named in it alone.
- `hyprland/themes/`: full-system theme "rices", one folder each, with the look
  (`theme.json`), real Hyprland Lua (`init.lua`: motion and decoration finish), and
  a 16-colour `colors.json` for fixed palettes. Ships **default** (the shipped
  look), Tokyo Night, Aqua, Catppuccin, Gruvbox, Nord, and Rosé Pine. The active
  theme's `init.lua` is loaded by `hyprland.lua` (as `theme`) before `settings.lua`.
  Ryoku Settings applies them and toggles whether colours follow the wallpaper.
- `hyprland/hyprland.lua`: loads a generated `settings.lua` after the base modules
  and before `user.lua`, the override file Ryoku Settings writes. Missing by
  default (a `pcall` no-op); the hub creates it on first use. `window_rules` and
  the `Super + ,` legend now read "Ryoku Settings".
- `hyprland/hyprland.lua`: loads the runtime-generated drop-ins `gpu.lua` and
  `monitors.lua` with `pcall` (like `settings`, `theme`, and `user` already are),
  so a half-written or corrupt one -- which a crash or a GPU reset can leave behind,
  since those fire monitor events that rewrite `monitors.lua` -- falls back to
  Hyprland's defaults instead of dropping the whole config into emergency mode.
  `ryoku doctor` repairs the file and autoscale regenerates it on the next login.
- `hyprland/scripts/ryoku-cmd-nightlight`: `status`, `on [temp]`, and `off`
  subcommands (with the saved temperature persisted) so Ryoku Settings' Comfort
  tab can show and set the night light; the bare call still toggles for Super+U.
- `hyprland/modules/binds`: `Super + P` toggles the displays between mirror
  (duplicate) and extend, via `ryoku-monitor toggle`.
- `hyprland/modules/binds`: `Super + Tab` opens the pill's workspace switcher
  overview (`ryoku-shell workspaces`) for moving windows between workspaces.
- `hyprland/modules/binds`: `Super + M` toggles the desktop audio visualiser
  (`ryoku-shell visualizer`).
- `hyprland/modules/binds`: `Super + Shift + M` raises the visualiser over the
  windows on demand (`ryoku-shell visualizer-overlay`), flipping back to the desktop.
- `hyprland/modules/decoration`: a touch more room around tiled windows
  (`gaps_out` 24 -> 26, `gaps_in` 7 -> 8) for a clear frame-to-window vs
  window-to-window gap hierarchy that reads with the frame's new contact shadow.
- `hyprland/`: the Hyprland config in Lua, modular (entrypoint plus modules for
  input, decoration, animations, binds, window rules, ryoshot, and autostart)
  with hardware-managed gpu/keyboard/monitors. Launches the Ryoku shell and the
  laptop-only idle policy.
- `lockscreen/`: the vendored qylock clockwork theme, its installer, and the SDDM
  setup.
- `apps/`: kitty, fastfetch (with the branded wrapper), fish (greeting off),
  starship, and nautilus notes.
- `assets/`: the 力 brand logo and icons, plus the shipped wallpaper collection
  (`wallpapers/`) that installs to `~/Pictures/Wallpapers`; `ryoku-shell` picks a
  random one on first login.
- `shell/`: the Quickshell desktop UI (pill, sidebar, ryoshot),
  the wallust palette generation, the qt/kde theme, the user session target, and
  the `ryoku-shell` Go control-plane daemon (`ipc/`).
- `hyprland/` autostart and `shell/ipc`: apply wallust colors to
  OpenRGB-compatible keyboards and lighting devices through `ryoku-leds`.
- `hyprland/` autostart: set GTK apps to dark through `gsettings`
  (`color-scheme` prefer-dark, `gtk-theme` Adwaita-dark), so nautilus and other
  GTK apps match the dark Qt and kitty theme.
- `hyprland/` binds and autostart: tap ``Super+` `` to start Handy speech-to-text
  and the live mic wave, tap again to stop (`ryoku-shell voice`); autostart Handy hidden and
  tray-less (it is keybind-driven and configured from app search) when the
  optional `handy` binary is installed.
- `hyprland/` autostart: normalize the default microphone to unity gain on login
  through `ryoku-mic`, so an over-amplified codec does not clip Handy's recording
  or peg the voice wave.

### Changed
- `shell/quickshell/visualizer` + `hub/quickshell`: **the `line` visualiser
  style is now an oscilloscope** that draws the actual playback waveform, not a
  spectrum with sharp points. A new `Waveform` singleton captures the default
  sink's monitor (PipeWire-native, downsampled by `wavecap.py`) and the line
  traces it live: a glowing filament on a baseline that flatlines in silence and
  moves with the music, wearing the heart-monitor look as skin over a real music
  visualiser. Capture runs only while the style is selected and tears down with
  the surface. The Shell settings preview mirrors it and the style picker labels
  it "Monitor" (the `line` key is unchanged) (`Visualizer.qml`, `Waveform.qml`,
  `wavecap.py`, `VizPreview.qml`, `ShellSettingsPage.qml`).
- `shell/quickshell/{pill,widgets}`: the always-on shell layers render on demand
  (the basic Qt loop) instead of the threaded loop, which on NVIDIA spun the
  render thread every vsync whenever a live MultiEffect (card shadows, the bead
  glow) sat in the scene and burned idle CPU on a static desktop. On-demand
  rendering idles properly, roughly halving each layer's idle cost, with no
  visual change. Album art in the music island and OSD is now decoded at the
  thumbnail size instead of at full resolution.
- `hyprland/binds`: `Super + A` floats the active window at a fixed 1000x660,
  centred (press again tiles it back), instead of floating it at its current size.
- `hyprland/modules/binds`: reworked the keymap. `Super + arrow` keys move focus
  between windows and `Super + Shift + arrow` move the active window; `Super + 1..0`
  still focus workspaces but moving the active window there is now `Super + Alt + 1..0`.
  `Super + A` floats and centres the active window as a toggle (press again to tile
  it back), replacing the old `Super + A` / `Super + Shift + A` float/tile pair.
  `Super + R` enters a resize mode (`hyprland/modules/resize`, a submap where the
  arrows resize and Escape exits) and `Super + H` toggles the scratchpad (special
  workspace). `Super + arrow` no longer cycles workspaces (the number row does).
- `hyprland/modules/binds`: `Super + 1..0` now shows that workspace on the monitor
  under the cursor (the workspace is pulled to the focused monitor first) instead
  of yanking focus to wherever the workspace lived, so the number keys drive
  whichever screen the mouse is on rather than always the laptop. `Super + Alt +
  1..0` sends the active window to that workspace, on that screen.
- Tuned Hyprland window decoration and motion for the Ryoku shell: stronger
  shadows, softer translucency, wider breathing room, and branded open/close
  curves.
- Consolidated everything under a single `ryoku/` tree: the former top-level
  `shell/` now lives at `ryoku/shell/`, its modular Hyprland config replaced the
  old flat `ryoku/hyprland` (one Hyprland config now), and the duplicate
  `shell/fish` (with its non-brand greeting) was dropped for `ryoku/apps/fish`.

### Fixed
- `hyprland/modules/autostart.lua`: the first-run welcome walkthrough is no longer
  suppressed forever when it fails to launch. The launch chained `qs -c welcome`,
  `mkdir`, and `touch welcome-seen` with `;`, so the seen-flag was written even
  when `qs` exited without showing the tour, and the walkthrough never returned. It
  now gates the flag on `qs` succeeding (`&&`), so a first-boot launch failure
  retries on the next login instead of marking the tour seen.
- `hyprland/modules/autostart.lua`: booting a snapshot from the Limine menu now
  actually offers the one-click restore. limine-snapper-sync ships its restore
  prompt as an XDG autostart entry, but Hyprland runs no XDG autostart manager,
  so under Ryoku's own session the notification never fired and a user booted
  into a snapshot got no cue to restore it. Autostart now runs
  `limine-snapper-restore --notify` (command-gated); on a normal boot it
  detects no snapshot and exits silently.
- `hyprland/modules/autostart.lua`: the welcome tour's double-fire guard now
  actually guards. `flock -o` closes the lock fd before exec, releasing the
  lock the instant `qs -c welcome` starts, so two racing autostart fires could
  both open the tour; and the lock file lived at a fixed `/tmp` path one user
  owns, so on a multi-user box the second user's flock failed to open and their
  first-login tour was silently skipped (the seen-marker still got written).
  The `-o` is gone and the lock lives under `$XDG_RUNTIME_DIR`.
- `hyprland/modules/env.lua` + `shell/qt6ct`: app logos in the launcher's
  all-apps grid resolve again. `QT_QPA_PLATFORMTHEME` was `kde`, but the `kde`
  platform-theme plugin comes only from `plasma-integration` (a 122-package
  Plasma pull), which this Plasma-free desktop never installed, so Qt resolved
  no icon theme at all and searched hicolor only. Named freedesktop icons like
  the Avahi entries' `network-wired` fell back to the broken-image placeholder.
  Switched back to the `qt6ct` platform theme (its plugin ships with `qt6ct`,
  already in the base set) and ship `qt6ct/qt6ct.conf` with `icon_theme=`
  `Papirus-Dark` and the Fusion style. Removed the now-dead `kde/kdeglobals`:
  its KDE ColorScheme was equally inert without the missing plugin, and keeping
  its `[Icons]` line would duplicate the icon-theme source.
- `cli/doctor`: the limine-snapper-sync checks only run when limine is
  actually installed. A GRUB box with a healthy snapper setup (converted
  CachyOS installs, typically) was flagged inconsistent forever, with a fix
  suggestion that could not work there.
- `hyprland/hyprland.lua`: no more "Your config has errors" flash on a fresh
  first boot. Hyprland reports even a `pcall`'d `require()` of a missing module
  in the config-error overlay, and six optional drop-ins (`monitors_user`,
  `theme`, `settings`, `modules.private`, `ghosttype`, `user`) legitimately do
  not exist on a new home. The loader now probes with `package.searchpath`
  first and only requires files that are actually there.
- `shell/quickshell/{visualizer,pill,widgets}` + `shell/ipc`: a memory leak on this
  Qt 6.11 / NVIDIA stack where any continuously-animating or continuously-composited
  element grows RSS without bound (a plain rotating rectangle leaks ~0.9 MB/min and
  never settles; a frozen visualiser stays flat). Fixes: the visualiser idle wave
  freezes when silent by default (resuming instantly on audio); the pill bead is
  removed entirely (its 12fps idle-swirl Canvas was the worst pill offender) and the
  WaveMeter held static; and the desktop widgets, which ride the wallpaper and are
  invisible whenever a window covers every screen, are unloaded there by the daemon
  and reloaded the instant an empty desktop returns (they otherwise kept rendering
  and ran a day's uptime past 1.5 GB). Active content animates as before.
- `shell/quickshell/pill`: opening a pill surface that grabs the keyboard (the
  control deck, launcher, clipboard, calendar, ...) and closing it left the
  previously focused window un-typeable. The pill is one always-mapped layer that
  toggles its keyboard focus Exclusive while a surface is open and None when it
  closes; Hyprland leaves the keyboard on the released layer (the window still
  reports as active, so a plain refocus is a no-op) until a real focus change.
  On close the shell now hands focus back to the active window by bouncing off the
  next window and refocusing it. A launched app still wins (it maps and grabs
  focus via focus_on_activate after the handback). Verified live with synthetic
  keystrokes: typing is dead after closing the deck without the fix and restored
  with it, and the launcher still focuses the app it launched.
- `hub/backend/qemu`: a windowed VM booted to the UEFI shell / PXE ("failed to
  load Boot0002 ... Not Found", then "Start PXE over IPv4") instead of the
  installer ISO, even with the ISO correctly attached. OVMF boots by its own
  persistent NVRAM order (`*_VARS.fd`) and ignores `-boot order=dc`; that NVRAM
  goes stale (a boot entry pointing at a device that no longer exists) and falls
  through to PXE. Attach the disk and ISO as explicit devices with `bootindex`
  (ISO 1, disk 2), which QEMU passes via fw_cfg and OVMF honours over its saved
  order, so the ISO boots deterministically. Fixes it on already-affected VMs
  without wiping their NVRAM. Verified live: reproduced the PXE screen with the
  real config, then booted Void to the desktop with the same stale NVRAM.
- `hyprland/modules/misc`: a newly opened or re-raised window (notably Discord and
  Vivaldi) sometimes came up un-typeable until you moved it to another monitor or
  reopened it. The modular config refactor had silently dropped the `misc`/`xwayland`
  block, reverting `focus_on_activate` to its `false` default, so an app's
  xdg-activation focus request was ignored whenever the window landed off the focused
  workspace/monitor; `follow_mouse = 2` then removed the pointer fallback that had
  been masking it. Restores the block as a dedicated module: `focus_on_activate = true`,
  `xwayland.force_zero_scaling` (crisp Chromium/Electron on HiDPI/fractional displays),
  and `disable_hyprland_logo`.
- `hyprland/scripts/ryoku-cmd-mirror`: the webcam mirror (力 deck -> Tools) ran at
  5-15 fps and stuttered because mpv negotiated the camera's raw YUYV stream, which
  is USB-bandwidth capped (about 5 fps at 1080p, 10 at 720p). It now asks the camera
  for MJPEG when it offers it (probed with ffmpeg, falling back to the default so a
  raw-only camera still works), restoring the full 30 fps, and renders explicitly
  through `--vo=gpu-next` (libplacebo) so a stray software `vo` in mpv.conf can't
  bog it down.
- Hyprland: DPI autoscale now re-runs when a display is hotplugged, not only at
  login, so an external monitor plugged in mid-session is positioned and scaled
  immediately instead of coming up at 1x until the next relogin.
- Hyprland: a monitor connected mid-session now gets the current wallpaper painted
  onto it automatically. The hotplug handler repaints every output (via `ryoku-shell
  wallpaper refresh`) once autoscale has settled the new mode, so the screen no
  longer comes up on a black background until the next manual wallpaper change.
- Hyprland: the NVIDIA VA-API/GLX env hints (`LIBVA_DRIVER_NAME`,
  `__GLX_VENDOR_LIBRARY_NAME`, the `__GL_*` toggles) were set on every machine,
  breaking hardware video decode and Xwayland GL on AMD and Intel. They now
  apply only when the NVIDIA driver is present; mesa auto-detects elsewhere.
- Hyprland: a window stranded in maximize when a Chromium/Electron app leaves
  page fullscreen (a spurious mode-1 event on exit) is reset to normal, so the
  window returns to its original size instead of staying expanded.
- `hub`: the Shell settings subtabs (Frame, Island, Bar, Visualizer) centred their
  content in the panel, so short tabs dropped their controls into the middle with a
  large empty gap above. The tab content top-aligns now.
- `hub/backend` (`gpu caps`) + `hub/quickshell/GpuPage`: the System -> GPU page
  could sit on "Detecting..." forever. `ryoku-hub gpu caps` shelled out to the
  GPU detector with no time limit, so a wedged host probe (a runtime-suspended
  or stuck `nvidia-smi`) hung the whole call and the page never resolved. The
  caps call now runs under a hard timeout (its own process group, killed on
  expiry so an orphaned probe can't hold the pipe open), and the page surfaces a
  failed or timed-out probe with a Retry instead of an endless spinner.
- `shell/deploy.sh` + `hub/backend` (`gpu caps`): a dev deploy installed
  `ryoku-hub` but not `ryoku-gpu`/`ryoku-gpu-detect`, so the hub called a stale
  detector that predates `detect --json` and prints its table; the parser then
  failed with a cryptic "invalid character 'C'". Deploy now installs the GPU
  detector alongside the hub (fixing both the GPU page and autostart pinning),
  and `gpu caps` reports an out-of-date `ryoku-gpu` plainly instead of leaking
  the parser error. Retry clears the prior failure so it visibly re-checks.
- `hub/backend` (`vm setup`, `gpu apply`) + `hub/quickshell/GpuPage`: "Install
  QEMU" reported success even when pacman failed (the install ran best-effort and
  the "Done" line printed unconditionally), so the page kept asking to install.
  The install now propagates pacman's exit status, verifies `qemu-system-x86_64`
  is actually present, and on failure points at `ryoku update`; the passthrough
  enable aborts the same way instead of writing config over a failed install. The
  Machine tab also re-checks on its own while the install runs, so it advances
  without a manual Recheck.
- `hub/backend` (`vm`, qemu) + `hub/quickshell/GpuPage`: a windowed VM failed to
  start on some machines and left a window that could not be closed. It rendered
  through host GL (`virtio-vga-gl` + `gtk,gl=on`), whose EGL path is brittle under
  Wayland and depends on the host GPU, so it opened on one GPU and failed to start
  on another. It now uses 2D `virtio-vga` in a plain GTK window: no host GL,
  identical on AMD, NVIDIA and Intel, and a picture for every guest (installers
  included). OVMF firmware is detected across edk2 layouts instead of one
  hardcoded path, and a launch that dies is reported with QEMU's log tail (and the
  VM is detected as running, so Stop works) instead of a silent "failed to start".
- `hyprland/modules/input`: a newly opened window was not active until the mouse
  moved onto it. `follow_mouse = 1` refocuses whatever the pointer sits over, so a
  window spawned away from the cursor lost focus at once. `follow_mouse = 2`
  detaches keyboard focus from the pointer: a new window keeps focus, and a click
  moves it.
- `hyprland/hyprland.lua`: a broken optional drop-in says so in the log. An
  `optional()` module that exists but fails to load (a syntax error in a
  hand-edited `user.lua` or `monitors_user.lua`) was swallowed whole, so the
  user's edits silently did nothing; the pcall error is now printed, naming
  the module and the parse failure, while the config still degrades instead
  of hitting the emergency overlay.
