# Credits

Ryoku is built on a lot of other people's work. This file lists it by category: the
projects underneath the desktop, the shells and subshells it carries or ports, the
apps, fonts, art, models and libraries, and the people who wrote and tested it.

Each entry gives the name, a link, the licence and what it does in Ryoku. Licences
come from the file named in this repo, the upstream's own licence file, or the
package metadata. Anything that could not be confirmed is in
[Licence still to confirm](#licence-still-to-confirm) at the end instead of being
guessed. [`NOTICE`](NOTICE) holds the formal attribution for code inside this repo.

Ryoku itself is released under the GNU General Public License version 3
([`LICENSE`](LICENSE)).

## Contents

- [Foundations](#foundations)
- [Compositors and the shell toolkit](#compositors-and-the-shell-toolkit)
- [Desktop tools and daemons](#desktop-tools-and-daemons)
- [Shells and subshells](#shells-and-subshells)
- [Desktop widgets](#desktop-widgets)
- [Lock screen and greeter](#lock-screen-and-greeter)
- [Apps and their upstreams](#apps-and-their-upstreams)
- [Fonts and icons](#fonts-and-icons)
- [Art, wallpapers and sounds](#art-wallpapers-and-sounds)
- [Models](#models)
- [Libraries](#libraries)
- [Inspirations](#inspirations)
- [Contributors and alpha helpers](#contributors-and-alpha-helpers)
- [Store authors](#store-authors)
- [Licence still to confirm](#licence-still-to-confirm)

## Foundations

- **Omarchy**, https://github.com/basecamp/omarchy, MIT, by David Heinemeier
  Hansson and contributors. Ryoku's alpha series (through v0.1.1-alpha) began as a
  fork of Omarchy. The beta tree was rebuilt from an empty root and shares no code
  with it.
- **Arch Linux**, https://archlinux.org. The base of the Arch edition and the
  package sets the installer pacstraps.
- **archiso**, https://gitlab.archlinux.org/archlinux/archiso, GPL-3.0-or-later.
  Builds the live ISO.
- **Linux**, https://github.com/archlinux/linux, GPL-2.0-only. The default kernel.
- **CachyOS**, https://cachyos.org, by the CachyOS team. The CachyOS edition and the
  optional Gaming with CachyOS layer: its kernel, repos, settings, keyring, scx
  schedulers, ananicy rules, gaming meta, hello, kernel manager, package installer,
  rate-mirrors, chwd, shelly and btrfs-assistant.
- **Fedora®**, https://fedoraproject.org. The Fedora edition, reached by converting
  an existing Fedora install with the shell installer.
- **Void Linux**, https://voidlinux.org. The Void edition (glibc, runit).
- **Ryoku on NixOS**, https://github.com/Ryoku-dev/Ryoku-on-NixOS. The declarative
  NixOS port of the desktop.
- **Limine**, https://github.com/Limine-Bootloader/Limine, BSD-2-Clause. The
  bootloader.
- **limine-snapper-sync** and **limine-mkinitcpio-hook**,
  https://gitlab.com/Zesko/limine-snapper-sync and
  https://gitlab.com/Zesko/limine-entry-tool, GPL-3.0. Snapshot boot entries.
- **Snapper**, https://github.com/openSUSE/snapper, GPL-2.0-only, with **snap-pac**
  and **btrfs-progs** (GPL-2.0-only). Snapshots and rollback.
- **mkinitcpio**, https://github.com/archlinux/mkinitcpio, GPL-2.0-only. The
  initramfs.
- **Plymouth**, https://www.freedesktop.org/wiki/Software/Plymouth/,
  GPL-2.0-or-later. The boot splash.
- **SDDM**, https://github.com/sddm/sddm, GPL-2.0-only. The login manager, with
  **Weston** (MIT) as the greeter compositor.
- **PipeWire** (MIT, LGPL-2.1-or-later) and **WirePlumber** (MIT),
  https://pipewire.org. Audio.
- **BlueZ**, http://www.bluez.org, GPL-2.0-only. Bluetooth.
- **NetworkManager**, https://networkmanager.dev, LGPL-2.1-or-later and
  GPL-2.0-or-later. Networking.
- **Mesa**, https://mesa3d.org, MIT and BSD-3-Clause and SGI-B-2.0. Graphics.
- **polkit**, LGPL-2.0-or-later. Authentication prompts.
- **Flatpak**, https://flatpak.org, LGPL-2.1-or-later. Sandboxed apps.

Fedora is a registered trademark of Red Hat, Inc., or its subsidiaries in the
United States and other countries.

## Compositors and the shell toolkit

- **Hyprland**, https://github.com/hyprwm/Hyprland, BSD-3-Clause, by Vaxry and the
  Hyprland contributors. The compositor of the Hyprland edition.
- **hyprwm tools**, https://github.com/hyprwm, BSD-3-Clause: hyprpolkitagent,
  aquamarine, hyprsunset, hypridle and hyprpicker. Helpers on the Hyprland edition.
- **niri**, https://github.com/YaLTeR/niri, GPL-3.0-or-later, by YaLTeR and
  contributors. The compositor of the niri edition.
- **xwayland-satellite**, https://github.com/Supreeeme/xwayland-satellite,
  MPL-2.0. X11 apps on niri. Ryoku builds it with a popup-focus fix.
- **wlsunset**, https://sr.ht/~kennylevinsen/wlsunset, MIT. Night light on niri.
- **xdg-desktop-portal-gnome**,
  https://gitlab.gnome.org/GNOME/xdg-desktop-portal-gnome, LGPL-2.1-or-later. The
  portal on niri.
- **Umbriel**, Noctalia's compositor, https://docs.noctalia.dev/umbriel/configuration/.
  An experimental third compositor provider, hidden and not packaged.
- **Quickshell**, https://git.outfoxxed.me/quickshell/quickshell, LGPL-3.0-only, by
  outfoxxed and contributors. The runtime the whole desktop UI runs on.
- **Qt 6**, https://www.qt.io, LGPL-3.0 and GPL-3.0. QML, Quick3D and the Wayland
  platform.
- **wlr-layer-shell protocol**, Copyright © 2017 Drew DeVault, MIT-style. Used by
  the live wallpaper client in `ryoku/shell/livewall/`. The virtual-keyboard
  protocol voice typing implements is MIT, from wlroots.

## Desktop tools and daemons

**Colour and capture**
- **matugen**, https://github.com/InioX/matugen, GPL-2.0-only. Builds the palette
  from the wallpaper, with the templates in `ryoku/shell/matugen/templates/`.
- **gpu-screen-recorder**, https://git.dec05eba.com/gpu-screen-recorder,
  GPL-3.0-only, by dec05eba. Screen recording and replay.
- **grim** (MIT), **slurp** (MIT), **wl-clipboard** (GPL-3.0-or-later),
  **wl-clip-persist** (https://github.com/Linus789/wl-clip-persist) and **wtype**
  (MIT). Screenshots, region picks, the clipboard and typed input.
- **hyprpicker**, BSD-3-Clause. Colour picking.

**Media, recognition and utilities**
- **playerctl** (LGPL-3.0-only), **brightnessctl** (MIT), **cava** (MIT),
  **fuzzel** (MIT), **jq** (MIT), **ffmpeg** (GPL-3.0-only), **mpv**
  (GPL-2.0-or-later and LGPL-2.1-or-later), **tesseract** (Apache), **zbar**,
  **songrec** (GPL-3.0-only), **libqalculate** (GPL-2.0), **translate-shell**
  (Unlicense), **waifu2x-ncnn-vulkan** (MIT). Media keys, brightness, the
  visualizer, text and QR recognition, song recognition, the calculator,
  translation and upscaling underneath the shell.
- **yt-dlp**, https://github.com/yt-dlp/yt-dlp, Unlicense, by the yt-dlp
  contributors. Video links in Ask, Downloads' fallback for other sites and
  YouTube client facts.

**Hardware and system**
- **ddcutil** (GPL-2.0), **openrgb** (GPL-2.0), **upower** (GPL-2.0),
  **power-profiles-daemon** (GPL-3.0-only). External monitor brightness, RGB
  lighting, battery and power profiles.
- **asusctl**, https://github.com/OpenGamingCollective/asusctl, MPL-2.0. ASUS
  laptop controls.
- **dualsensectl**, https://github.com/nowrep/dualsensectl, GPL-2.0-only.
  DualSense controller controls.
- **game-devices-udev**, https://codeberg.org/fabiscafe/game-devices-udev, MIT.
  Controller udev rules.
- **xpadneo**, https://github.com/atar-axis/xpadneo, GPL-2.0-only and
  GPL-3.0-or-later. Xbox controllers over Bluetooth.
- **broadcom-bt-firmware**, https://github.com/winterheart/broadcom-bt-firmware.
  Broadcom Bluetooth firmware.
- **nvibrant**, https://github.com/Tremeschin/nvibrant. Digital vibrance on NVIDIA.
- **qmk_hid**, https://github.com/FrameworkComputer/qmk_hid. Framework keyboard
  control.
- **quickemu**, https://github.com/quickemu-project/quickemu, with
  **qemu-desktop**. Virtual machines.
- **bubblewrap**. Sandboxing.
- **mise**, https://github.com/jdx/mise. Developer tool versions.
- **gamescope** (BSD-2-Clause and BSD-3-Clause), **gamemode**, **mangohud**.
  Gaming.

**Phone**
- **scrcpy**, https://github.com/Genymobile/scrcpy, Apache-2.0. Phone mirroring,
  webcam and microphone.
- **LocalSend**, https://github.com/localsend/localsend, Apache-2.0. Sending files
  to and from phones.
- **KDE Connect** and **android-tools**. Phone pairing and adb.

**Hyprland plugins**
- **Hyprdrive**, https://github.com/dragosol/Hyprdrive, by dragos and
  contributors, descended from hyprland-plugins' scrolloverview by Vaxry and
  yayuuu. Ryoku's fork, https://github.com/Ryoku-dev/ryoku-hyprdrive (the `ryoku`
  branch), is BSD-3-Clause. The mission-control overview, Mosaic layouts and window
  motion, drawn in the Lithic style.
- **hyprland-plugins**, https://github.com/hyprwm/hyprland-plugins, BSD-3-Clause.
  hyprbars, hyprfocus, borders-plus-plus and the rest.
- **hypr-dynamic-cursors**, https://github.com/VirtCode/hypr-dynamic-cursors,
  GPL-3.0-or-later. Cursor motion effects.
- **hyprglass**, https://github.com/hyprnux/hyprglass, GPL-3.0-or-later. Glass
  window effects.
- **hyprgrass**, https://github.com/horriblename/hyprgrass, Apache-2.0. Touch
  gestures.
- **imgborders**, https://codeberg.org/zacoons/imgborders, GPL-3.0-or-later. Image
  window borders.
- **xdg-desktop-portal-hyprland**,
  https://github.com/hyprwm/xdg-desktop-portal-hyprland, BSD-3-Clause. The portal
  on Hyprland, built by Ryoku.
- **hyprland-preview-share-picker**,
  https://github.com/WhySoBad/hyprland-preview-share-picker, MIT. The screen share
  picker with previews.

**Key sounds**
- **Mechvibes**, https://github.com/hainguyents13/mechvibes, MIT, by hainguyents13
  and contributors. The eleven key sound profiles (Cherry MX blue, brown, black and
  red, Topre, NK Cream, Holy Panda, Tealios, creamy and two Everglides) are real
  switch recordings cut from its packs. `ryoku/keysounds/profiles.txt` names the
  pack behind each.

**Voice typing**
- **transcribe.cpp**, https://github.com/handy-computer/transcribe.cpp, MIT, by
  handy-computer. The speech-to-text engine (v0.4.2).
- **ggml**, https://github.com/ggml-org/ggml, MIT. The inference library under it,
  with the CPU backend and optional Vulkan.

**Wallpaper**
- **skwd-wall**, https://github.com/liixini/skwd-wall, by liixini. The Ryogami
  wallpaper picker is a port of skwd-wall v2: its interface, picker styles, card
  shader, motion model and settings folio. GPL-3.0-or-later as the picker's
  `NOTICE` records.
- **skwd-paper**, by liixini, packaged as `skwd-paper-bin`. Wallpaper Engine scenes
  and the still and video renderers.
- **kwepaperpicker**, https://github.com/theblack-don/kwepaperpicker,
  GPL-3.0-or-later, by Black Don. The picker's Deck layout: paint-chip cards,
  spectrum ribbon, hand geometry, favourites ticks and hover glimpses.

**Downloads**
- **Prism**, https://github.com/FortoGraphy/prism-download-manager, MIT, by Jan
  Sechovec and contributors. Downloads' segmented transfers, resume, folders and
  checksums, rewritten in Go inside ryoget.
- **anacrolix/torrent**, https://github.com/anacrolix/torrent, MPL-2.0, by Matt
  Joiner. Downloads' BitTorrent engine.
- **Motrix**, https://github.com/agalwood/Motrix, MIT, by agalwood. Download manager
  reference.
- **cobalt**, https://github.com/imputnet/cobalt, AGPL-3.0, by imput. Media link
  handling reference, from a retired integration.
- **Wiktionary**, https://en.wiktionary.org/, CC BY-SA 4.0, through
  FreeDictionaryAPI.com. Definitions in web search.

**Terminal and shell**
- **kitty** (GPL-3.0-only), **ghostty** (https://github.com/ghostty-org/ghostty,
  MIT), **fish** (GPL-2.0-only and others), **zsh**. Terminals and shells.
- **Oh My Zsh**, https://github.com/ohmyzsh/ohmyzsh, MIT. The Zsh setup, packaged
  at a pinned commit as `ryoku-oh-my-zsh`.
- **ble.sh**, https://github.com/akinomyoga/ble.sh, BSD-3-Clause. Syntax
  highlighting and suggestions in Bash.
- **starship** (ISC), **fastfetch** (MIT), **zoxide** (MIT), **fzf** (MIT), **eza**
  (EUPL-1.2), **bat** (Apache-2.0 or MIT), **btop** (Apache-2.0), **yazi** (MIT),
  **lazygit** (MIT), **neovim** (Apache-2.0 and Vim), **zsh-autosuggestions** (MIT),
  **zsh-syntax-highlighting** (BSD-3-Clause). The terminal tools Ryoku configures.
- **lazy.nvim**, https://github.com/folke/lazy.nvim, Apache-2.0, by folke. Bootstraps
  the Neovim plugins.

**Ryoku's own tools from other repos**
- **gpk (GlazePKG)**, https://github.com/neur0map/glazepkg, GPL-3.0-or-later, by
  neur0map. Package browsing across managers.
- **palette-bridge**, MIT, Copyright (c) 2026 Rayyan. Carries the wallpaper colours
  into Zen, Spotify, Vesktop and other apps.

## Shells and subshells

**Inside the Ryoku tree**
- **Ryoku shell**, Ryoku's own, GPL-3.0. Its frame-blob rendering (the Ryoku.Blobs
  plugin) and some animation and motion curves are adapted from
  **Caelestia**, https://github.com/caelestia-dots/shell, GPL-3.0, by
  caelestia-dots. The browser theme's colour mapping is ported from
  caelestia-firefox.
- **DankMaterialShell**, https://github.com/AvengeMedia/DankMaterialShell, MIT,
  Copyright (c) 2025 Avenge Media LLC. Parts of the display configuration UI.
- **OkShell**, https://github.com/JohnOberhauser/OkShell, GPL-3.0, by John
  Oberhauser. The frame-bar layout, the rail and widget catalogue organisation and
  the Bar Studio workflow, adapted at commit 87a9d09d.
- **ii-p3drovfx**, https://github.com/P3DROVFX/ii-p3drovfx, GPL-3.0, by P3DROVFX
  and contributors. The Stage Editor is based on its Edit Mode. Kit's Dev tools,
  Commands, Typing test and Phone sections and the phone module are based on its
  cheatsheet pages, phone services and Phone sidebar. The Game Bar's Discord Voice
  widget comes from it too, where the widget is credited to xephy and the end4-pC
  contributors and its RPC approach to **dms-discord-widget** by PandorasFox
  (https://github.com/PandorasFox/dms-discord-widget).
- **ii-vynx**, https://github.com/vaguesyntax/ii-vynx, GPL-3.0, by vaguesyntax. In
  the Stage Editor's lineage.
- **illogical-impulse**, https://github.com/end-4/dots-hyprland, GPL-3.0, by end-4.
  In the Stage Editor's lineage, the source of its symbolic icons, and the layout
  the Game Bar follows without copying code.
- **iNiR**, https://github.com/snowarch/inir, GPL-3.0 with section 7 terms, by
  snowarch. The Stage Editor's symbolic icons (from end-4, by way of iNiR) and the
  Shape desktop widget (ported from iRiS). Based on iNiR by snowarch
  (https://github.com/snowarch/inir).
- **Orpheus** and **Kairos**, Ryoku originals by the Ryoku Team, GPL-3.0. The two
  built-in subshells.
- **rishot**, https://github.com/Gakuseei/rishot, MIT, Copyright (c) 2026 Gakuseei.
  Ryoshot, the screenshot tool, is derived from it. Its licence is in
  `ryoku/shell/quickshell/ryoshot/LICENSE`.
- **dusky**, https://github.com/dusklinux/dusky, MIT, by dusklinux. The Hyprland
  animation presets (air, bounce, dusky, exaggerated, fade, fast, hallucination,
  mechanical, minimal, rage, slowmotion) are ported from it, and the recolour
  templates are credited to it.
- **noctalia**, https://github.com/noctalia-dev/noctalia-shell, MIT, by
  noctalia-dev. Shell polish.
- **NibrasShell**, https://github.com/AhmedSaadi0/NibrasShell, MIT, by Ahmed Saadi.
  The depth effect engine.
- **cava-bg**, https://github.com/leriart/cava-bg, MIT, by leriart. Audio-reactive
  wallpapers.
- **Brain_Shell**, https://github.com/Brainitech/Brain_Shell, AGPL-3.0, by
  Brainitech. Shell craft.
- **ActivSpot**, https://github.com/Devvvmn/ActivSpot, GPL-3.0, by Devvvmn. Window
  spotlight.
- **hyprmod**, https://github.com/BlueManCZ/hyprmod, GPL-3.0, by BlueManCZ. Window
  manager tooling.
- **dotfiles**, https://github.com/matteogini/dotfiles, by matteogini. Dotfile
  craft.

**Store subshells**

Each item carries its upstream's licence and its own NOTICE in
[RyoStore](https://github.com/Ryoku-dev/ryostore-revamped/tree/main/subshells).

<!-- store-subshells: filled at release -->
- **Caelestia** (`caelestia`), GPL-3.0-only. Based on Caelestia by caelestia-dots
  (https://github.com/caelestia-dots/shell), port by lhen.
- **Chroma** (`chroma`), MIT. Based on chroma-shell by aethctl
  (https://github.com/aethctl/chroma-shell).
- **Dynamic Island** (`dynamic-island`), MIT. Based on quickshell-DynamicIsland by
  Alan Betty (https://github.com/Alan-Betty/quickshell-DynamicIsland), ports by
  Alan-Betty and eduardoaugustolb.
- **Gokko** (`gokko`), MIT. Based on MacShell by Rickky (0-ss)
  (https://github.com/0-ss/MacShell), integration by aethctl. Fixes ported from
  zSnowww's store pull requests.
- **Imi** (`imi`), GPL-3.0-only. Based on P3DROVFX's fork of end-4's
  illogical-impulse, adaptation and maintenance by dodo986.
- **Shima** (`iris`), GPL-3.0-only with section 7 terms.
  Based on iNiR by snowarch (https://github.com/snowarch/inir). iNiR is itself a fork of end-4's
  illogical-impulse.
- **Karuma** (`karuma`), MIT, by feelyourwarmth. A Ryoku original inspired by the
  original Ma layout.
- **Lumania** (`lumania`), MIT. Based on lumania-shell by rover
  (https://github.com/rover-001/lumania-shell), port by dodo986.
- **Nomarchy** (`nomarchy`), MIT. Based on the Omarchy quattro shell by 37signals
  LLC and the Omarchy contributors (https://github.com/basecamp/omarchy), with
  credit to Noctalia Shell and its contributors (https://github.com/noctalia-dev/noctalia).
- **Orbit** (`orbit`), GPL-3.0-only, by aethctl. A Ryoku original.
- **Python** (`python`), AGPL-3.0-or-later, based on Serpantinum by ilyamiro
  (https://github.com/ilyamiro/serpantinum). Its desktop components and options
  come from Ryoku and stay GPL-3.0-or-later. "Serpantinum" and its logo belong to
  ilyamiro.
- **QS Bar** (`qsbar`), MIT. Based on Quickshell Rise by HANCORE-linux
  (https://github.com/HANCORE-linux/quickshell-dots).
- **Ricelin** (`ricelin`), MIT. Based on Ricelin by Gakuseei
  (https://github.com/Gakuseei/Ricelin), maintained in the store by
  feelyourwarmth.
- **Sukunabikona** (`sukunabikona`), GPL-3.0-only, by aethctl. A Ryoku original
  from the 2026 showcase competition.
- **Tansu** (`tansu`), GPL-3.0-only. Based on SekaiPop by Blapples
  (https://github.com/Blapples/SekaiPop), port by dodo986. Its character themes
  are fan references to Project SEKAI COLORFUL STAGE! and are unofficial.

New items, entered from their upstreams and pending NOTICE review:
- **ii-p3drovfx** (`ii-p3drovfx`), GPL-3.0. Based on ii-p3drovfx by P3DROVFX
  (https://github.com/P3DROVFX/ii-p3drovfx), which builds on ii-vynx by
  vaguesyntax and end-4's illogical-impulse.
- **end-4-PC**, GPL-3.0. Based on end4-pC by pctrade
  (https://github.com/pctrade/end4-pC). Its README credits end-4, gh0stzk (weather
  API), StarS2112 and simeulinuxkaliaiwr (shaders).
- **minflair** (`minflair`), GPL-3.0. Based on minflair by t4lentles5
  (https://github.com/t4lentles5/minflair).
- **hakuspace**, MIT, Copyright (c) 2026 Hakuimaku. Based on
  hakuspace by Hakuimaku (https://github.com/hakuimaku/hakuspace).
- **0xta**, AGPL-3.0. Based on Ambxst by Axenide
  (https://github.com/Axenide/Ambxst). Ambxst's name, logo and icon are trademarks
  of Adriano Tisera and are not used. Its README credits outfoxxed, end-4,
  soramanew, tr1x_em, Darsh, Mario, Samouly, Brys, Zen and kh, and its warning tone
  is Polite Warning Tone by nlux (CC BY 4.0).
- **Gokko** (`gokko`), MIT. Rebuilt faithfully on MacShell by 0-ss (Rickky),
  https://github.com/0-ss/MacShell.
- **Tansu** (`tansu`), GPL-3.0. Rebuilt faithfully on SekaiPop by Blapples,
  https://github.com/Blapples/SekaiPop.
<!-- /store-subshells -->

## Desktop widgets

- **ii desktop widgets**, GPL-3.0, from **ii-p3drovfx** by P3DROVFX. The Stage
  Editor's widget families (bluetooth, clock, media, photo, system, utility,
  weather) and their faces are vendored from its registry snapshot at 70cfc1b09.
- **Shape**, GPL-3.0 with section 7 terms, ported from iRiS in **iNiR** by snowarch.
  Based on iNiR by snowarch (https://github.com/snowarch/inir).
- **Calendar sync and LocalSend helpers** and the phone and device images in the
  Stage Editor, GPL-3.0, adapted through ii-p3drovfx.
- **rounded-polygon-ts**, https://github.com/Knugel/rounded-polygon-ts, Apache-2.0,
  by Knugel, a port of the AndroidX shape library. The Stage Editor's morphing
  shapes are a QML port of it.
- **fuzzysort**, https://github.com/farzher/fuzzysort, MIT, Copyright (c) 2018
  Stephen Kamenar. Fuzzy search in the Stage Editor.

## Lock screen and greeter

- **qylock**, https://github.com/Darkkal44/qylock, GPL-3.0, by Darkkal44. The SDDM
  login greeter (the clockwork theme) and the in-session lock, vendored trimmed at
  commit cde4d11e. Ryoku's changes (the SDDM shim fixes, parallel fingerprint and
  password conversations, the security-key conversation) are listed in
  `ryoku/lockscreen/qylock/README.ryoku.md`. The store's lock screen skins are
  qylock skins by Darkkal44, plus one each by Ivan (venchik111), root-sec and
  CratusGod.
- **Outfit**, https://github.com/Outfitio/Outfit-Fonts, OFL-1.1. The clock numerals
  of the orbital skin.

## Apps and their upstreams

- **Ryotunes**, https://github.com/Ryoku-dev/ryotunes, GPL-3.0-or-later. The music
  app, a modified work derived from **LiMusic** by SimoHypers
  (https://github.com/SimoHypers/limusic, GPL-3.0). It takes in LiMusic's changes
  from v0.5.7 through v0.5.10. Spotify playback uses **librespot** with nolight132's
  librespot-audio fork. Japanese lyrics romanize with the **mecab-ipadic** 2.7.0
  dictionary, Copyright Nara Institute of Science and Technology (NAIST), as
  compiled for vibrato by daac-tools, shipped under its own licence.
- **Hyakki**, MIT. The optional agent app, an unofficial fork of **T3 Code** by T3
  Tools, Inc. and the T3 Code contributors (https://github.com/pingdotgg/t3code,
  MIT). Not affiliated with or endorsed by T3 Tools, Inc.
- **Ryoport**, https://github.com/Ryoku-dev/ryoport, GPL-3.0-or-later. Built on
  **Gio** (https://gioui.org, Unlicense or MIT, by Elias Naur and the Gio authors).
- **Ryomanager**, https://github.com/Ryoku-dev/ryomanager, GPL-3.0-or-later. A
  **Tauri 2** app.
- **RyoStore**, the store app in `ryoku/apps/ryostore/`, GPL-3.0.
- **ryoku-discord**, https://github.com/niqqudim/ryoku-discord, MIT, by Ron
  (niqqudim). The default Vesktop and Equibop theme, shipped unmodified. It builds
  on **midnight** (https://github.com/refact0r/midnight-discord) and **system24**
  (https://github.com/refact0r/system24) by refact0r, both MIT. A performance
  adaptation is by Sipper1236 (https://github.com/Sipper1236/ryoku-discord).
- **Vencord** (https://github.com/Vendicated/Vencord, GPL-3.0) and **Equicord**
  (https://github.com/Equicord/Equicord, GPL-3.0). The Game Bar's Discord Voice
  companion is built as a plugin for them at install time.
- **Ryoku Browser theme extension**, `ryoku/browser/`. Its Material colour role to
  Firefox colour mapping is ported from caelestia-firefox.

## Fonts and icons

- **Geologica**, https://github.com/googlefonts/geologica, OFL-1.1, by Monokrom,
  Sindre Bremnes and Frode Helland. The Lithic text face, cut into static Regular,
  Medium and Bold.
- **Martian Mono**, https://github.com/evilmartians/mono, OFL-1.1, by Roman Shamin
  and Evil Martians. The Lithic monospace face, cut into static Regular and Bold.
- **Material Symbols**, https://github.com/google/material-design-icons,
  Apache-2.0, by Google. The Lithic Gio icons (Sharp, weight 400, converted to
  IconVG) and the variable icon font the shell uses.
- **Roboto Condensed Bold**, Apache-2.0. The UI subset embedded in the wallpaper
  picker, from skwd-wall.
- **Nerd Fonts**, https://github.com/ryanoasis/nerd-fonts, by ryanoasis. Symbols Nerd
  Font (MIT) in the picker, and JetBrains Mono, FiraCode and Hack Nerd Fonts
  (OFL-1.1 and MIT with Bitstream Vera) in the package sets.
- **Space Grotesk** (https://github.com/floriankarsten/space-grotesk), **Maple
  Mono NF** (https://github.com/subframe7536/maple-font), **Readex Pro**
  (https://github.com/ThomasJockin/readexpro) and **Rubik**
  (https://github.com/googlefonts/rubik), all OFL-1.1. Packaged fonts.
- **Inter** (OFL-1.1), **Noto** (OFL-1.1), **Fraunces** by Undercase Type (OFL-1.1).
  Fonts in the package sets.
- **Papirus** (GPL-3.0), **Adwaita** (CC-BY-SA-3.0 or LGPL-3.0-only) and
  **adw-gtk-theme** (https://github.com/lassekongo83/adw-gtk3). Icons and the GTK
  theme.
- **Bibata**, https://github.com/ful1e5/Bibata_Cursor, GPL-3.0-or-later, by ful1e5.
  The cursors, packaged as `ryoku-cursors`.
- **Material Bibata**, https://github.com/SakibShahariar/material-bibata-cursor,
  MIT, by SakibShahariar. The recipe for the optional Material cursor, built from
  rtgiskard's Bibata SVG sources.
- **Vimix** (vinceliuice, GPL-3.0-or-later), **phinger-cursors** (phisch),
  **catppuccin cursors** and **apple_cursor** (ful1e5). Other cursor themes in the
  package sets.
- **lobe-icons**, https://github.com/lobehub/lobe-icons, MIT, by LobeHub. Provider
  logos.

## Art, wallpapers and sounds

- **Caracalla Farnese**, "Caracalla MAN Napoli Inv6033 n01" by Marie-Lan Nguyen,
  CC BY 2.5,
  https://commons.wikimedia.org/wiki/File:Caracalla_MAN_Napoli_Inv6033_n01.jpg.
  The statue on Settings' Home and the system card, upscaled and cut from its
  background.
- **Page plates** in Settings, from Wikimedia Commons. The file pages are in
  `ryoku/hub/quickshell/registry/plates.js`.
  - Laocoon, Vatican Museums, by Marie-Lan Nguyen, CC BY 3.0
  - Boxer at Rest, by Marie-Lan Nguyen, CC BY 2.5
  - Farnese Hercules, by Marie-Lan Nguyen, CC BY 2.5
  - Belvedere Torso, by Richard Mortel, CC BY 2.0
  - Bernini's Rape of Proserpina, by Sailko, CC BY 3.0
  - Michelangelo's David, by Jörg Bittner Unna, CC BY 4.0
  - Colossus of Constantine, by Daderot, CC0 1.0
  - Dying Gaul, by Jastrow, public domain
  - Farnese Atlas, by Roberto De Martino, public domain
- **freedesktop.org sound theme**,
  https://freedesktop.org/wiki/Specifications/sound-theme-spec/. The desktop sound
  cues.
  - notification, by Damien Sandras, GPL-2.0-or-later
  - battery-full, by Dr. Richard Boulanger et al, CC BY 3.0
  - shutter, by freesound user horsthorstensen, CC BY-SA
  - volume-change, by Lucas McCallister, CC BY-SA
  - warning, plug, unplug, device added and device removed, by Ivica Bukvic, CC BY-SA
- **Monkeytype**, https://github.com/monkeytypegame/monkeytype, GPL-3.0 only, by
  Miodec and contributors. The typing test's word lists and key sounds.
- **Mechvibes** key sound recordings, see
  [Desktop tools and daemons](#desktop-tools-and-daemons).
- **Shipped wallpapers** in `ryoku/assets/wallpapers/` and the **ryodecors** in
  `ryoku/assets/ryodecors/`. Their sources are being traced, see
  [Licence still to confirm](#licence-still-to-confirm).
- The Ryoku logo and marks and the notification and OSD style previews are Ryoku's
  own work. The figures on the cards and posters are generated during development
  and finished by hand.

## Models

- **NVIDIA Parakeet TDT-CTC 110M**, CC-BY-4.0, converted and quantised to GGUF by
  handy-computer (https://huggingface.co/handy-computer/parakeet-tdt_ctc-110m-gguf).
  The English voice typing model the package ships.
- **NVIDIA Parakeet TDT 0.6B** and **Ultra** (CC-BY-4.0, NVIDIA) and **Whisper
  large-v3-turbo** (MIT, OpenAI), via handy-computer. Optional voice typing
  downloads.
- **U-2-Net**, https://github.com/xuebinqin/U-2-Net, Apache-2.0, and **Silueta**,
  MIT, by xuebinqin. The fast Stage cutout models, downloaded on demand.
- **BiRefNet**, https://github.com/ZhengPeng7/BiRefNet, MIT, by ZhengPeng7. The
  fine Stage cutout models, downloaded on demand.
- **Depth Anything V2**, https://github.com/DepthAnything/Depth-Anything-V2, by the
  Depth Anything team, as exported by **Depth-Anything-ONNX**
  (https://github.com/fabio-sim/Depth-Anything-ONNX, Apache-2.0, by fabio-sim).
  Spatial depth for parallax wallpapers, downloaded on demand. Small is Apache-2.0.
  Base and Large are CC-BY-NC-4.0 and non-commercial.

## Libraries

**Go**
- **godbus/dbus**, https://github.com/godbus/dbus, BSD-2-Clause. D-Bus in the CLI,
  the Settings backend and the shell daemon.
- **BurntSushi/toml**, https://github.com/BurntSushi/toml, MIT. TOML in the Settings
  backend, the window-manager seam and the store.
- **golang.org/x** (sys, text, net, time, image, exp/shiny), BSD-3-Clause.
- **Bubble Tea**, **Lip Gloss**, **Harmonica**, **x/ansi** and **Ultraviolet** by
  Charm (https://github.com/charmbracelet), MIT. The installer TUI, the shell
  installer and the Lithic terminal library.
- **qrterminal**, https://github.com/mdp/qrterminal, MIT-style, Copyright 2019 Mark
  Percival. QR codes in the installer.
- **sahilm/fuzzy**, https://github.com/sahilm/fuzzy, MIT. Fuzzy search in the
  installer.
- **Gio**, https://gioui.org, Unlicense or MIT, by Elias Naur and the Gio authors.
  The Lithic Go library and the Gio apps.
- **anacrolix/torrent** and **anacrolix/generics**, MPL-2.0, **pion** (MIT) and
  **hls-m3u8** by Eyevinn (MIT-style). The ryoget download engine, with its vendored
  dependencies carrying their own licence files.

**Other**
- **rembg**, https://github.com/danielgatis/rembg, MIT, on **ONNX Runtime**
  (https://github.com/microsoft/onnxruntime, MIT). Runs the Stage cutout models,
  installed on first use.
- **librespot**, https://github.com/librespot-org/librespot. Spotify in Ryotunes.
- **Tauri**, https://tauri.app. Ryomanager.

## Inspirations

Design influences, no code taken.

- **Android 17 and Material 3 Expressive**, by Google. Kairos and the layout style
  of Settings.
- **Material, Adwaita and Fluent**, by Google, GNOME and Microsoft. Three of the
  four design styles.
- **Serpantinum's wallpaper picker**, by ilyamiro. The Duel picker style.
- **end-4's illogical-impulse overlay**. The Game Bar layout.
- **auto-cpufreq**, https://github.com/AdnanHodzic/auto-cpufreq, GPL-3.0, by Adnan
  Hodzic. The usual reference for power tuning.
- **Apple's Liquid Glass**, through MacShell. The look of Gokko.

## Contributors and alpha helpers

Ryoku is led and mostly written by **neur0map**.

**Maintainers on the Keepsake page**
- aethctl, Lead Developer, https://github.com/aethctl
- feelyourwarmth, Maintainer
- PrayToWin, Contributor, https://github.com/eximora-private
- Mo, Tester

**Alpha helpers.** The people who helped lift Ryoku up in its alpha days, testing it
before anyone else, as named on the About page.
- bhimio1, https://github.com/bhimio1
- povargg, https://github.com/povargg
- godspeed1709, https://github.com/godspeed1709
- VortexVirus, https://github.com/VortexVirus
- Lowingx, https://github.com/Lowingx
- ΛVΛLON, https://github.com/Aval0n-01
- JaviBOT96, https://github.com/JaviBOT96

**Code contributors to Ryoku** (https://github.com/Ryoku-dev/ryoku), by GitHub
login, most commits first:
itsKontra, dodo986, simaanc, aethctl, eximora-private, Satirito, vampireJSV,
feelyourwarmth, raellx22, AkiVonAkira, methos28, Ronin-CK, Voyrox, tattwamashi,
eduardoaugustolb, leandrop-dev, devbu7z, techapostle, Matcraft94, manujagg, Matsha,
icyzh, ClimaxSteam, nightlys, alvarossantos, den-tanui, madhavkhoslaa, Lowingx,
ashmitvoid, 5aranx, SourceAura, wolf1999h, natxobsd, kiosvantra, googin447-star,
ecoolcat, desouzafelipe, Z3dan, KakashiTech, Sipper1236, Random-Coder-Dude,
RaRaiRen, neerajdad123-byte, marcchabot, leriart, Kavy-Codes, JuverDev, Shinkei,
renoschubert, harshsinghmp, CratusGod, AbdukahharS, AJIADb9.

Names in the commit history without a matched GitHub login: Aether, san, rayyan,
Clem, Daniel Badde, Chris Baugus, Josevi, Chandra Kant, LangerSword, Nate
Stahlberg, Dmytro Chornyi, mehrad, AmirHossein Talebian, Kantemir Bifov, Kian
Dadkhah, Mehdi Karimi, iMo-ali, jinwoo, Kunmun, Mmadan128, Benjamin, Jorge
Ramírez, Maxie, Saransh Singh (Splo1t), Tuff_gong, wellwellwell01001000.

**Ryotunes** (https://github.com/Ryoku-dev/ryotunes): ashmitvoid, PeekMusic,
eximora-private, Satirito, 5aranx, 77Darius77, Aaron2711-lol, LangerSword, Z3dan.

## Store authors

**Subshell authors** (RyoStore, `subshells/*/item.toml`)
- aethctl: Chroma, Gokko, Orbit, Sukunabikona
- dodo986: Imi, Tansu, and the Lumania port
- feelyourwarmth: Karuma, Ricelin
- lhen: Caelestia
- Alan-Betty and eduardoaugustolb: Dynamic Island
- rover: Lumania
- ilyamiro: Python
- HANCORE-linux: QS Bar
- snowarch and the iNiR contributors: Shima
- 37signals LLC and the Omarchy contributors, and the Noctalia contributors:
  Nomarchy
- Upstream authors whose work became store items: Rickky (0-ss, MacShell), Blapples
  (SekaiPop), Gakuseei (Ricelin)

**Store contributors** (https://github.com/Ryoku-dev/ryostore, the community
catalogue): aethctl, dodo986, eduardoaugustolb, klopster, feelyourwarmth,
mysweetpea, zSnowww, Satirito, lhenr1que, mannish01, CratusGod, vampireJSV,
visnudeva, madhavkhoslaa, Kavy-Codes, leandrofelix-dev, eduardojvieira, GbaGuy,
safloresmo, hshindys, root-secyrity, itsKontra, Voyrox, wolf1999h, niqqudim,
luminordagent, hectorbaez81, eximora-private, den-tanui, sannidhyas, venchik111,
Apersant1, Alan-Betty, AdriLabTech, hatem, h-jangra, KingsMill8, Lowingx,
Zatch07.

**Item authors in the community catalogue**
- Darkkal44: 38 lock screens from qylock
- Chintanpatel24 (awesome-fastfetch-collection): 45 fastfetch emblems and 10
  layouts, with kuruma-config, MiZentUi, Cmdr_Scotty, esplatanukis2-wq, rorfetch,
  ghosttree, LainOS, sofijacom, harilvfs, Beastboy999cr, aayushchalise and
  kitty-cachyos
- aethctl: 4 bar styles and 15 fastfetch layouts, one with Sipper1236
- pctrade (end4-pC): 15 widget plugins, GPL-3.0-only
- Ivan (venchik111): 6 Nothing plugins and a lock screen, MIT
- 0xSrcAura (SourceAura): 5 items, including the yatagarasu-roost plugin
- dodo986: 2 bar styles and a launcher
- Madhav Khosla: caffeinated, kbd-layouts and docker-ctl
- CratusGod: kotoba, dragshift and the Oneshot-themed lock screen
- vampirejsv: public-ip and kdeconnect-status
- guyb: launchpad and strata
- hshindys: prayer-times and radio-atlas, with Akshar Patel
- hectorbaez81: gpu-monitor and power-menu-v2
- root-sec: window-stash and a lock screen
- ran: apptime
- itsKontra: bluetooth-profiles
- Ankur: coffee
- Yash Parmar (Zatch07): gmail
- Himanshu: key-visualizer
- Samuel Flores: github-heatmap
- Lucy E. Arias (Matcraft94): gitlab-heatmap
- dajax: goxlr
- Sannidhya Sandheer: game-memory-mode
- AdriLabTech: claude-companion
- KingsMill8: sayalarm
- Felix (leandrofelix-dev): power-button
- Ron (niqqudim), with a performance adaptation by Sipper1236: the Vesktop theme
- noctalia-dev: the 118 colour schemes, imported from noctalia-colorschemes
  (https://github.com/noctalia-dev/noctalia-colorschemes), MIT

## Licence still to confirm

These are credited above, but their licence or source is not recorded yet.

- **Ryoku's own licence wording.** `LICENSE` and `NOTICE` say GPL-3.0, the
  PKGBUILDs under `release/packages/` say GPL-3.0-or-later.
- **Shipped wallpapers** (`ryoku/assets/wallpapers/`, 59 files) and the rice
  wallpapers. File names point to wallhaven, pixiv and Reddit, and no credit file
  exists.
- **ryodecors** (`ryoku/assets/ryodecors/`). Some show classical works, and the
  source photographs are not recorded.
- **Maintainer portraits** on the Keepsake page. Origin and rights not recorded.
- **skwd-wall and skwd-paper.** The picker's `NOTICE` and the `skwd-paper-bin`
  PKGBUILD say GPL-3.0-or-later, and the upstream repos now show MIT.
- **Hyprdrive upstream.** Ryoku's fork is BSD-3-Clause, and dragosol/Hyprdrive now
  shows GPL-3.0.
- **Open Runde** in the Gokko store item. Its NOTICE says the font needs its own
  check, and no licence file ships with it.
- **Outfit** in the qylock orbital skin. The upstream is OFL-1.1, but no licence
  text ships beside the font.
- **Mechvibes pack authors.** The packs are MIT through Mechvibes, the individual
  recordists are not named.
- **Ricelin.** The store's `item.toml` lists feelyourwarmth as author and
  `ryoku-original`, while its LICENSE and PROVENANCE name Gakuseei as the original
  author.
- **Umbriel.** No upstream repo or licence in the tree.
- **matteogini/dotfiles** and **dms-discord-widget** show no licence on GitHub.
- **caelestia-firefox.** The browser theme mapping cites it, and no repo was found.
- **Matugen templates** in `ryoku/shell/matugen/templates/`. Origin not recorded.
- **awesome-fastfetch-collection.** Licence not found.
- **Ambxst assets.** The 0xta item's brand logos and example wallpapers have
  unknown terms upstream, and the Ambxst logo is CC BY-NC 4.0.
- **ii-p3drovfx, end-4-PC, minflair, hakuspace, 0xta, Gokko and Tansu.** The new
  store items are pending NOTICE review.
- **Arch, CachyOS, Fedora and Void package licences** and the hardware helpers
  without a licence field (broadcom-bt-firmware, nvibrant, qmk_hid, quickemu,
  mise, zbar, KDE Connect) are not listed one by one here.
