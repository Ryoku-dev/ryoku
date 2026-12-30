# Credits

Ryoku is built on a lot of other people's work. This file lists it by category: the
projects underneath the desktop, the shells and subshells it carries or ports, the
apps, fonts, art, models and libraries, and the people who wrote and tested it.

If you like Ryoku because of one of the projects below, go there first. Support that
project and thank its people rather than us.

Each entry gives the name, a link, the licence and what it does in Ryoku. Licences
come from the file named in this repo, the upstream's own licence file, or the
package metadata. Anything that could not be confirmed is in
[Licence still to confirm](#licence-still-to-confirm) at the end instead of being
guessed. [`NOTICE`](NOTICE) holds the formal attribution for code inside this repo.

Ryoku itself is released under the GNU General Public License version 3
([`LICENSE`](LICENSE)), with the additional terms at the top of [`NOTICE`](NOTICE).

## Credit Ryoku in your README

If your project is a modified version of Ryoku or copies parts of it, put this line at
the top of your README, before the title or directly under it:

```markdown
Based on Ryoku by neur0map (https://github.com/Ryoku-dev/ryoku)
```

Or use the badge in its place:

[![Based on Ryoku by neur0map](docs/badge/based-on-ryoku.svg)](https://github.com/Ryoku-dev/ryoku)

```markdown
[![Based on Ryoku by neur0map](https://raw.githubusercontent.com/Ryoku-dev/ryoku/unstable-dev/docs/badge/based-on-ryoku.svg)](https://github.com/Ryoku-dev/ryoku)
```

A subshell, bar style, widget, plugin, theme or rice for Ryoku does not need it. The
rule itself is at the top of [`NOTICE`](NOTICE).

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

- **Omarchy**, https://github.com/basecamp/omarchy, MIT, Copyright (c) David
  Heinemeier Hansson, by him and the Omarchy contributors. The script of the boot
  splash (`system/boot/plymouth/ryoku/ryoku.script`) is adapted from its Plymouth
  theme, and `ryoku-restart-audio` and the Bluetooth setup in `ryoku-bluetooth-tune`
  from its scripts. Its licence text is in [`NOTICE`](NOTICE). The Nomarchy subshell
  below is its shell.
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
- **Umbriel**, https://github.com/noctalia-dev/umbriel, MIT, by noctalia-dev and
  contributors. The compositor of the Umbriel edition on Arch, CachyOS, Fedora and
  Void.
- **Umbriel's effects**, from that repo and from
  https://github.com/noctalia-dev/community-umbriel-shaders by its contributors.
  Window and workspace effects, downloaded when you pick one. Each comes
  with its own licence file (Barrulus, MIT, and Noctalia, MIT).
- **hyprland-qt-support**, https://github.com/hyprwm/hyprland-qt-support,
  BSD-3-Clause, by hyprwm. The Qt style of Hyprland's own windows, built by Ryoku for
  Fedora.
- **Quickshell**, https://git.outfoxxed.me/quickshell/quickshell, LGPL-3.0-only, by
  outfoxxed and contributors. The runtime the whole desktop UI runs on.
- **Qt 6**, https://www.qt.io, LGPL-3.0 and GPL-3.0. QML, Quick3D and the Wayland
  platform.
- **wlr-layer-shell protocol**, Copyright © 2017 Drew DeVault, MIT-style. Used by
  the live wallpaper client in `ryoku/shell/livewall/`. The virtual-keyboard
  protocol voice typing implements is MIT, from wlroots, and so is the virtual-pointer
  protocol, Copyright © 2019 Josef Gajdusek, used in `ryoku/hub/input/`.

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
- **bubblewrap**, https://github.com/containers/bubblewrap. Sandboxing, and Oni's
  Shield.
- **Orca**, https://github.com/stablyai/orca, MIT, by Stably AI (Copyright Lovecast
  Inc.). The first Oni's desktop tools: the accessibility tree rendering, snapshot diff, key
  table and blocked shortcuts, error recovery and wait are ported from it.
- **typesafe-computer-use**, https://github.com/awlevin/typesafe-computer-use, MIT,
  by Aaron Levin. The closed step set and stall rule behind the first Oni's typed plans, and
  the row and place that tell apart repeated labels when voice asks Jev to click.
- **llama.cpp**, https://github.com/ggml-org/llama.cpp, MIT, by the ggml authors.
  Runs local models in Ryoni. Not shipped with Ryoku.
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
  yayuuu. Ryoku's fork, https://github.com/Ryoku-dev/ryoku-hyprdrive, is
  BSD-3-Clause. The mission-control overview, Mosaic layouts and window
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
  handy-computer. The speech-to-text engine (v0.6.0).
- **ggml**, https://github.com/ggml-org/ggml, MIT. The inference library under it,
  with the CPU backend and optional Vulkan.
- **TinyASR**, https://github.com/dkaraush/tinyasr, Apache-2.0, by dkaraush. The
  second voice typing engine, with its TinyLID language detector.
- **easyspeak**, https://github.com/ctsdownloads/easyspeak, GPL-3.0, by ctsdownloads.
  Voice control's phrase tables, head tracking words and built-in bookmarks follow it
  (`ryoku/cli/internal/agentdesktop/voice.go`).
- **YuNet** from **OpenCV Zoo**, https://github.com/opencv/opencv_zoo. The face
  detector behind head tracking, downloaded when you turn it on. YuNet is MIT,
  Copyright (c) 2020 Shiqi Yu.
- **Piper**, https://github.com/rhasspy/piper, MIT, by rhasspy. Reads answers aloud
  when it is installed.

**Wallpaper**
- **skwd-wall**, https://github.com/liixini/skwd-wall, by liixini. The Ryogami
  wallpaper picker is a port of skwd-wall v2: its interface, picker styles, card
  shader, motion model and settings folio. GPL-3.0-or-later as the picker's
  `NOTICE` records.
- **skwd-paper**, https://github.com/liixini/skwd-paper, MIT, Copyright (c) 2025-2026
  liixini, packaged as `skwd-paper-bin`. Wallpaper Engine scenes and the still and
  video renderers. The Studio and Sand wallpaper transitions in
  `ryoku/shell/quickshell/shell/modules/wallpaper/skwd/` are adapted from it, and
  Studio also carries work by the **three.js** authors (MIT). The `NOTICE` in that
  folder has the terms.
- **skwd-deck**, https://github.com/liixini/skwd-deck, MIT, by liixini. The reference
  for the list of transitions.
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
- **zsh-history-substring-search**,
  https://github.com/zsh-users/zsh-history-substring-search, BSD-3-Clause, by
  zsh-users. History search in Zsh.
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
  caelestia-firefox. The motion roles in `ryoku/ui/Anim.qml` and `Tokens.qml` are
  ported from it.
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
  snowarch. Based on iNiR by snowarch (https://github.com/snowarch/inir). These parts
  come from it, each of them changed for Ryoku:
  - the Shape desktop widget, ported from iRiS (`shell/modules/desktop/shape/`)
  - the recording island (`shell/modules/bar/RecordIsland.qml`)
  - the copy for Discord of a recording (`ryoku-cmd-discord-compress` and its part of
    `ryoku-cmd-record`)
  - the aura visualizer along the screen edges (`ryoku/ui/lib/aura.js`,
    `ryoku/ui/shaders/aura.frag`)
  - the Stage Editor's symbolic icons, from end-4 by way of iNiR
  - the Shima subshell, listed below
- **immaterial-impulse**, https://github.com/XephyLon/immaterial-impulse, GPL-3.0, by
  XephyLon. The logic of the Stage Editor's edit mode and of nudging widgets
  (`edit_mode.js`, changed for Ryoku, and `widget_nudge.js`, a plain copy, both from
  v0.32.0) and its edit card (`EditModeCard.qml`, changed for Ryoku).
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

Each item lives in
[RyoStore](https://github.com/Ryoku-dev/ryostore/tree/main/subshells)
with its upstream's licence unchanged, a NOTICE and a README that opens with its
upstream credit. Ryoku Hub tags every item by provenance: **Upstream** when the
store's bot keeps it in step with its upstream project, then **Official** when the
Ryoku team made its Ryoku side or **Community** when someone outside the team did.
The tags each item carries today are given after its licence.

- **0xta** (`oxta`), AGPL-3.0-only, Upstream and Official.
  0xta, based on Ambxst by Axenide (Adriano Tisera), https://github.com/Axenide/Ambxst,
  pinned at 730f0f7b (Ambxst 1.4.1 plus seven commits). It combines with Ryoku's
  GPL-3.0 under section 13 of the AGPL.
  - Ambxst is a trademark of Adriano Tisera. 0xta is not affiliated with or
    endorsed by Ambxst, ships none of its logos (CC BY-NC 4.0), and shows the
    current Ryoku logo where upstream draws them.
  - Polite Warning Tone by nlux (https://freesound.org/s/622773/), CC BY 4.0,
    unmodified.
  - Phosphor Icons 2.1.2 by Helena Zhang and Tobias Fried
    (https://phosphoricons.com), MIT.
  - Brightness.qml upstream came from Caelestia (caelestia-dots/shell, GPL-3.0),
    replaced by a Ryoku adapter, and BarPopup.qml is inspired by end-4's
    dots-hyprland (GPL-3.0).
  - Ambxst's README credits outfoxxed (Quickshell), end-4, soramanew, tr1x_em,
    Darsh (its-darsh, Fabric), Mario (mariokhz), Samouly, Brys (brys0), Zen
    (wer-zen) and kh.
- **Arcane** (`arcane`), GPL-3.0-or-later. By aethctl. A tarot-inspired rail, deck and
  launcher.
- **Caelestia** (`caelestia`), GPL-3.0-only, Upstream and Community.
  Based on the Caelestia shell by the caelestia-dots contributors
  (https://github.com/caelestia-dots/shell), pinned at b51fdb35, ported by lhen.
  - Its shape and wavy-line QML came from an earlier Ryoku port and from Imi by
    dodo986 (GPL-3.0).
- **Chroma** (`chroma`), MIT, Official.
  Based on chroma-shell by aethctl (https://github.com/aethctl/chroma-shell).
- **Dynamic Island** (`dynamic-island`), MIT, Community.
  Based on quickshell-DynamicIsland by Alan Betty
  (https://github.com/Alan-Betty/quickshell-DynamicIsland), ported by Alan-Betty
  and eduardoaugustolb.
- **Drehzahl** (`drehzahl`), MIT. By steve
  (https://github.com/SpaceCrafter29/ryoku-other-drehzahl). A lock screen with a rev
  counter.
- **end-4-PC** (`end-4-pc`), GPL-3.0-only, Upstream and Official.
  Based on end-4-PC by pc trade (https://github.com/pctrade/end4-pC), pinned at
  fdbcc083, a fork of end-4's illogical-impulse
  (https://github.com/end-4/dots-hyprland). Ported by the Ryoku Team.
  - Upstream credits gh0stzk (weather API), StarS2112 and simeulinuxkaliaiwr
    (shaders).
  - Handwriting fonts from Google Fonts (https://github.com/google/fonts): Caveat,
    Dancing Script, Great Vibes, Indie Flower, Kalam, Pacifico and Patrick Hand
    under OFL-1.1, and Permanent Marker under Apache-2.0.
  - The MJW desktop-widget port Ryoku shipped earlier, from end-4-PC 0ff392b,
    informed its widget host.
- **Glasspane** (`glasspane`), GPL-3.0-or-later. By aethctl. A taskbar and Start menu
  in the manner of Windows 11.
  - Fluent icons by Microsoft Corporation, MIT, with their licence beside them.
- **MacShell** (`gokko`), MIT and GPL-3.0-only, Upstream and Official. Named Gokko in
  earlier releases.
  Based on MacShell by Rickky (0-ss) and contributors
  (https://github.com/0-ss/MacShell), pinned at a4144b3d. Earlier Gokko releases
  started from d4f8500c. Integration by aethctl and the Ryoku Team.
  - The Bluetooth detection, Forget Network and Device, and monitor-unplug fixes
    are ports of Ryoku-dev/ryostore#222 and #224 by zSnowww.
  - The Open Runde fonts ship as MacShell bundles them, under their own licence.
  - The credits avatars belong to the people shown.
  - Apple's logo is not shipped. Its files hold the current Ryoku logo instead.
- **HakuSpace** (`hakuspace`), MIT, Upstream and Official.
  Based on HakuSpace by Hakuimaku (https://github.com/hakuimaku/hakuspace),
  Copyright (c) 2026 Hakuimaku, pinned at 1cc1afbb. Only the Hikai (Quickshell)
  mode is ported.
  - The preview and screenshots are upstream's captures, re-encoded. The bar mark
    is a Nerd Font (Material Design Icons) glyph.
- **Hi Widgets** (`netscope`), GPL-3.0-or-later. By Himanshu Chandani
  (https://github.com/himanshu110109/ryoku-widget-netscope). Desktop widgets.
- **ii-p3drovfx** (`ii-p3drovfx`), GPL-3.0-only and Apache-2.0 and MIT, Upstream
  and Official.
  Based on ii-p3drovfx by P3DROVFX (https://github.com/P3DROVFX/ii-p3drovfx), with
  Scrimas and contributors, pinned at dev 3086c28f. It is a fork of ii-vynx by
  vaguesyntax (https://github.com/vaguesyntax/ii-vynx), based on end-4's
  illogical-impulse (https://github.com/end-4/dots-hyprland).
  - The morphing shapes are rounded-polygon-qmljs by end-4
    (https://github.com/end-4/rounded-polygon-qmljs), Apache-2.0.
  - fuzzysort by Stephen Kamenar (https://github.com/farzher/fuzzysort), MIT.
  - Some icons carry their own MIT notices. Distribution, company and device
    marks among the icons and device images belong to their owners.
  - Apple's SF Pro Display, which upstream bundles, is not shipped.
  - The Google weather icons in `qml/assets/icons/google-weather/` ship as upstream
    carries them. Their origin and licence are still to confirm.
- **Imi** (`imi`), GPL-3.0-only, Official.
  Derived from ii-p3drovfx by P3DROVFX (https://github.com/P3DROVFX/ii-p3drovfx),
  a fork of end-4's illogical-impulse. Adaptation and maintenance by dodo986. Its
  dock moved here from Ryoku's ii dock.
  - Google Sans Flex (OFL-1.1), JetBrains Mono Nerd Font and Material Symbols
    Rounded, each with its licence beside it.
- **Internet Angel** (`internet-angel`), GPL-3.0-only. By dodo986. The Windose 20 desktop
  of NEEDY STREAMER OVERDOSE.
  - The sprites, room backgrounds, icons, stickers and the look are from NEEDY
    STREAMER OVERDOSE by WSS playground and Xemono, and belong to them.
  - PixelMplus10 by itouhiro and the M+ FONTS PROJECT, M+ FONT LICENSE, and Press
    Start 2P by CodeMan38, OFL-1.1.
- **Karuma** (`karuma`), MIT, Official.
  By feelyourwarmth, a paper-and-ink layout inspired by the original Ma layout.
  - Fraunces, Space Grotesk and Yuji Boku, each under OFL-1.1.
- **Lumania** (`lumania`), MIT, Official.
  Based on Lumania Shell by rover (https://github.com/rover-001/lumania-shell),
  pinned at 8f1c07f7, ported by dodo986.
- **Minecraft Clock** (`minecraft-clock`), MIT. By steve
  (https://github.com/SpaceCrafter29/ryoku-widget-minecraft-clock). A pixel desktop
  clock.
- **Minflair** (`minflair`), GPL-3.0-only, Upstream and Official.
  Based on Minflair by t4lentles5 (Omar Obregon)
  (https://github.com/t4lentles5/minflair), pinned at 0410b148 (v2.4.0). Ported by
  the Ryoku Team.
  - Tabler Icons (https://tabler.io/icons), MIT, Copyright (c) 2020-2024 Paweł
    Kuna.
  - The GitHub and Neovim icons are from Simple Icons (https://simpleicons.org),
    CC0 1.0. The marks belong to their owners.
  - Upstream's Hyprland logo is replaced by the current Ryoku logo.
  - The screenshots and preview are upstream's captures, resized.
- **Morph** (`sukunabikona`), GPL-3.0-only, Official. A Ryoku original by aethctl from
  the 2026 showcase competition, first named Sukunabikona. No third-party artwork,
  code or remote assets.
- **Nomarchy** (`nomarchy`), MIT, Upstream and Official.
  Based on the Omarchy quattro shell by 37signals LLC and the Omarchy contributors
  (https://github.com/basecamp/omarchy), pinned at d9b970dd.
  - Its shared shell component lineage credits Noctalia Shell and its contributors
    (https://github.com/noctalia-dev/noctalia).
- **Orbit** (`orbit`), GPL-3.0-only, Official.
  A Ryoku original by aethctl.
- **Pill Dock** (`pill-dock`) and **Pill Launcher** (`pill-launcher`), MIT. By steve
  (https://github.com/SpaceCrafter29/ryoku-other-pill-dock and
  https://github.com/SpaceCrafter29/ryoku-other-pill-launcher).
- **Python** (`python`), AGPL-3.0-or-later, Upstream and Official.
  Python is based on Serpantinum by ilyamiro and contributors
  (https://github.com/ilyamiro/serpantinum), tracking 3619689 (2.3.1) plus later
  master commits. Its desktop components and option pages come from Ryoku and stay
  GPL-3.0-or-later, and the two combine under section 13 of the AGPL.
  - "Serpantinum" and its logo belong to ilyamiro. Python does not carry its
    identity.
- **QS Bar** (`qsbar`), MIT, Official.
  Based on Quickshell Rise (quickshell-dots) by HANCORE-linux
  (https://github.com/HANCORE-linux/quickshell-dots). Ryoku integration by the
  Ryoku Team.
- **Ricelin** (`ricelin`), MIT, Upstream and Official. By Gakuseei, Copyright (c) 2026
  Gakuseei (https://github.com/Gakuseei/Ricelin). Ported by feelyourwarmth and Ryoku
  contributors.
- **Shima** (`iris`), GPL-3.0-only with section 7 terms, Upstream and Official.
  Based on iNiR by snowarch (https://github.com/snowarch/inir). Pinned at
  48cdcecb (2.33.0), with Ryoku integration by the Ryoku Team. iNiR is
  itself a fork of end-4's illogical-impulse.
  - Shima is a modified version. It is not iNiR or iRiS and uses none of their
    names, logos or the Kira mascot as its own.
  - Inter, Montserrat and Rubik, each under OFL-1.1.
- **SparkFrost** (`sparkfrost`), GPL-3.0-only. By BRSDaniel2
  (https://github.com/BRSDaniel2/ryoku-subshell-sparkfrost). A bar and menus of ice,
  gold and starlight.
  - Bebas Neue, Bungee, Caveat Brush, Cinzel, Great Vibes, Kaushan Script, New Rocker,
    Pixelify Sans and Tektur, with their OFL-1.1 licence beside them.
- **Tansu** (`tansu`), GPL-3.0-only, Upstream and Official.
  Based on SekaiPop by Blapples (https://github.com/Blapples/SekaiPop), pinned at
  5234432b (1.0.0). Tansu 1 and 2 were ported by dodo986 from da96f04b, and
  Tansu 3 was re-adopted by the Ryoku Team.
  - What SekaiPop credits: end-4's dots-hyprland (illogical-impulse, GPL-3.0) as
    its foundation, pCtrade's end4-pC for the aurora, dots, mirror and ring
    visualizers, P3DROVFX's illogical-impulse fork for the Discord voice service,
    and ilyamiro's Serpantinum for the equalizer engine.
  - emojibase (MIT) for the launcher's emoji data.
  - Solar Icon Set by 480 Design, CC BY 4.0.
  - Lyrics from LRCLIB, LyricsPlus, NetEase Cloud Music, QQ Music and Kugou, and
    Wallhaven for the wallpaper search.
  - Google Sans Flex, Copyright 2015 Google LLC, OFL-1.1.
  - Project SEKAI COLORFUL STAGE! marks, character themes and names are not shown.
- **Valentines** (`valentines`), GPL-3.0-only. By dodo986, built on the design of
  their music player **Valen** (https://github.com/dodo986/valen, GPL-3.0-only).
  - Bricolage Grotesque and Inter, OFL-1.1, and Material Symbols Rounded, Apache-2.0.
- **Waage** (`waage`), MIT. By steve
  (https://github.com/SpaceCrafter29/ryoku-other-waage). A floating bar.

## Desktop widgets

- **ii desktop widgets**, GPL-3.0, from **ii-p3drovfx** by P3DROVFX. The widget
  families (bluetooth, clock, media, photo, system, utility, weather) ship with the
  store's ii-p3drovfx item, no longer with Ryoku itself.
- **Shape**, GPL-3.0 with section 7 terms, ported from iRiS in **iNiR** by snowarch.
  Based on iNiR by snowarch (https://github.com/snowarch/inir).
- **Calendar sync and LocalSend helpers** and the phone and device images in the
  Stage Editor, GPL-3.0, adapted through ii-p3drovfx.
- **rounded-polygon-ts**, https://github.com/Knugel/rounded-polygon-ts, Apache-2.0,
  by Knugel, a port of the AndroidX shape library. The Stage Editor's morphing
  shapes are a QML port of it.
- **fuzzysort**, https://github.com/farzher/fuzzysort, MIT, Copyright (c) 2018
  Stephen Kamenar. Fuzzy search in the Stage Editor. It carries a changed copy of
  **FastPriorityQueue.js** by Daniel Lemire,
  https://github.com/lemire/FastPriorityQueue.js, Apache-2.0.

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
- **Card Studio**, `apps/card-studio/`, GPL-3.0. The editor for system cards. Its
  button, tooltip pattern and fallback colours come from **T3 Code** by T3 Tools, Inc.
  (https://github.com/pingdotgg/t3code, MIT), by way of Ryoni. It is built with
  **Electron** (https://github.com/electron/electron, MIT), **React**
  (https://github.com/react/react, MIT), **three.js**
  (https://github.com/mrdoob/three.js, MIT), **Base UI**
  (https://github.com/mui/base-ui, MIT), **Radix UI**
  (https://github.com/radix-ui/primitives, MIT), **Tailwind CSS**
  (https://github.com/tailwindlabs/tailwindcss, MIT), **tailwind-merge**
  (https://github.com/dcastil/tailwind-merge, MIT, by Dany Castillo), **clsx**
  (https://github.com/lukeed/clsx, MIT, by Luke Edwards), **class-variance-authority**
  (https://github.com/joe-bell/cva, Apache-2.0, by Joe Bell), **Phosphor Icons**
  (https://github.com/phosphor-icons/react, MIT, by Tobias Fried) and **Vite**
  (https://github.com/vitejs/vite, MIT, by Evan You).
- **Hikari**, https://github.com/Ryoku-dev/hikari, GPL-3.0-or-later, by dodo986. The
  optional game launcher. It carries the modding backend of **Amethyst Mod Manager**
  (https://github.com/ChrisDKN/Amethyst-Mod-Manager, GPL-3.0-or-later).
  Its `NOTICE` names that, the store engines it runs and the projects it learned from.
- **Oni Helper**, https://github.com/Ryoku-dev/oni-helper, GPL-3.0. The assistant for
  selected text, and its browser extension.
- **Ryoku Hub Companion**, https://github.com/Ryoku-dev/ryoku-hub-companion. The phone
  app.
- **Hyakki**, MIT. An earlier agent app, no longer part of Ryoku. An unofficial fork
  of **T3 Code** by T3 Tools, Inc. and the T3 Code contributors
  (https://github.com/pingdotgg/t3code, MIT). Not affiliated with or endorsed by T3
  Tools, Inc.
- **Ryoport**, https://github.com/Ryoku-dev/ryoport, GPL-3.0-or-later. Built on
  **Gio** (https://gioui.org, Unlicense or MIT, by Elias Naur and the Gio authors).
- **Ryomanager**, https://github.com/Ryoku-dev/ryomanager, GPL-3.0-or-later. The
  system manager, in Go and Qt Quick, with **go-sqlite3**
  (https://github.com/mattn/go-sqlite3, MIT, by Yasuhiro Matsumoto) for its history.
- **Ryofiles**, https://github.com/clem612/ryofiles, GPL-3.0-only, by Clem and the
  Ryofiles contributors. The optional, experimental file manager, packaged unchanged
  from the Ryoku-dev fork.
- **Valen**, https://github.com/dodo986/valen, GPL-3.0-only, by dodo986, and the agent
  programs **OMP** (https://github.com/can1357/oh-my-pi, MIT), **Pi**
  (https://github.com/earendil-works/pi, MIT) and **OpenCode**
  (https://github.com/anomalyco/opencode, MIT). The installer downloads each from its
  own project when you choose it, unchanged.
- **RyoStore**, the store app, https://github.com/Ryoku-dev/ryostore-app, GPL-3.0. It
  descends from RyoMarket by Aether.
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
- **Ryoni**, https://github.com/Ryoku-dev/ryoni, GPL-3.0. The agent desktop, in its
  own repo since December 2026. What today's Ryoni builds on, T3 Code, Orca,
  Paperclip, OMP, Pi, Superpowers, Freefall and more, is credited with licence texts
  in its
  [`desktop/licenses`](https://github.com/Ryoku-dev/ryoni/tree/unstable-dev/desktop/licenses).
  The first Ryoni lived in this repo, at `ryoku/oni/app`, and was built on Gio. Its
  code is still in this repo's history, so its credits stay here:
  - **Prowl**, https://github.com/neur0map/prowl-engine, MIT, by neur0map. The code
    index Oni's Knowledge page drives, and the provider catalogue Ryoni follows.
    Ryoni carries its own copy; the `prowl-engine` package installs it alone.
  - **Obscura**, https://github.com/h4ckf0r0day/obscura, Apache-2.0, by h4ckf0r0day.
    The light headless browser with its own engine that Oni drives over stdio for
    browser use. Shipped as the `obscura-bin` package.
  - **agent-browser**, https://github.com/vercel-labs/agent-browser, Apache-2.0, by
    Vercel. The command line Oni drives to open full pages in a Chromium-family
    browser. Shipped as the `agent-browser-bin` package.
  - **claude-agent-acp** (https://github.com/agentclientprotocol/claude-agent-acp)
    and **codex-acp** (https://github.com/agentclientprotocol/codex-acp), both
    Apache-2.0, by the Agent Client Protocol project. The adapters Oni runs for
    Claude Code and Codex chats. Shipped as the `claude-agent-acp-bin` and
    `codex-acp-bin` packages.
  - **Hermes Agent** (https://github.com/NousResearch/hermes-agent, MIT, Nous
    Research), **OpenClaw** (https://github.com/openclaw/openclaw, MIT, the
    OpenClaw Foundation), **Hindsight** (https://github.com/vectorize-io/hindsight,
    MIT, Vectorize AI), **PicoClaw** (https://github.com/sipeed/picoclaw, MIT, the
    PicoClaw contributors), **Engram**
    (https://github.com/Gentleman-Programming/engram, MIT, Alan Buscaglia),
    **OpenAI Codex** (https://github.com/openai/codex, Apache-2.0) and **Letta**
    (https://github.com/letta-ai/letta, Apache-2.0, the Letta authors). Memory's
    threat patterns, recall fence, budgets and reading rules, adapted in
    `internal/memory/`.
  - **Paperclip**, https://github.com/paperclipai/paperclip, MIT, by Paperclip AI.
    The company hierarchy Dream teams follow: you, a manager and its hires. No
    code is copied.
  - **Superpowers** (https://github.com/obra/superpowers, MIT, Jesse Vincent),
    **OpenSpec** (https://github.com/Fission-AI/OpenSpec, MIT), **Spec Kit**
    (https://github.com/github/spec-kit, MIT, GitHub) and the
    **Elephant-Goldfish Model** (https://github.com/google/elephant-goldfish-model,
    Apache-2.0, Google). Skills quoted in the app's preview data.
  - **Harper**, https://github.com/Automattic/harper, Apache-2.0, by Automattic and
    the Harper contributors. The grammar checker, ported to Go, with its word
    list from **SCOWL** (http://wordlist.sourceforge.net, by Kevin Atkinson, with
    VarCon, WordNet and Ispell terms) and a Go version of the **foldhash** word
    hash (https://github.com/orlp/foldhash, Zlib, by Orson Peters).
  - **write-good** (https://github.com/btford/write-good, MIT, Brian Ford),
    **retext-equality** (https://github.com/retextjs/retext-equality, MIT, Titus
    Wormer), **blocklint** (https://github.com/PrincetonUniversity/blocklint, MIT,
    Troy Comi), **proselint** (https://github.com/amperser/proselint,
    BSD-3-Clause, Jordan Suchow, Michael Pacer and Lara A. Ross) and
    **textstat** (https://github.com/textstat/textstat, MIT, Shivam Bansal). Terms
    and formulas in the writing checks.

## Fonts and icons

- **Geologica**, https://github.com/googlefonts/geologica, OFL-1.1, by Monokrom,
  Sindre Bremnes and Frode Helland. The Lithic text face, cut into static Regular,
  Medium and Bold.
- **Martian Mono**, https://github.com/evilmartians/mono, OFL-1.1, by Roman Shamin
  and Evil Martians. The Lithic monospace face, cut into static Regular and Bold.
- **Material Symbols**, https://github.com/google/material-design-icons,
  Apache-2.0, by Google. The Lithic Gio icons (Sharp, weight 400, converted to
  IconVG) and the variable icon font the shell uses.
- **Tabler Icons**, https://github.com/tabler/tabler-icons, MIT, by Paweł Kuna.
  Outline and filled icons in Card Studio's shape library, recoloured white for
  tinting (`ryoku/hub/quickshell/studio/library/`).
- **game-icons.net**, https://game-icons.net, CC BY 3.0, by Lorc, Delapouite and
  contributors. Emblem icons in Card Studio's shape library, recoloured white with
  their backgrounds removed; each icon keeps its author in the library manifest.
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
- **Vimix** (https://github.com/vinceliuice/Vimix-cursors, GPL-3.0-or-later, by
  vinceliuice), **phinger-cursors** (https://github.com/phisch/phinger-cursors,
  CC-BY-SA-4.0, by phisch), **catppuccin cursors**
  (https://github.com/catppuccin/cursors, GPL-2.0) and **apple_cursor**
  (https://github.com/ful1e5/apple_cursor, GPL-3.0, by ful1e5). Other cursor themes in
  the package sets.
- **lobe-icons**, https://github.com/lobehub/lobe-icons, MIT, by LobeHub. Provider
  logos.

## Art, wallpapers and sounds

- **Caracalla Farnese**, "Caracalla MAN Napoli Inv6033 n01" by Marie-Lan Nguyen,
  CC BY 2.5,
  https://commons.wikimedia.org/wiki/File:Caracalla_MAN_Napoli_Inv6033_n01.jpg.
  The statue on Settings' Home and the system card, upscaled and cut from its
  background.
- **The starting wallpaper**, `ryoku/assets/rices/default/farnese-atlas.webp`, is the
  Farnese Atlas, MANN Naples, by Roberto De Martino, public domain,
  https://commons.wikimedia.org/wiki/File:Atlante.JPG. Cut from its background
  and set as a 1-bit dither over a sun.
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
- **Ryoni**, https://github.com/Ryoku-dev/ryoni. Kit’s Bots tab uses Ryoni’s 24
  jelly onis, drawn in code for Ryoni. The original avatar was made with **Open
  Bot Avatar** by Dominik Scholz, https://github.com/DominikScholz/open-bot-avatar,
  MIT.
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
- **Shipped wallpapers** in `ryoku/assets/wallpapers/`. They were collected from
  Wallhaven (https://wallhaven.cc), where they are public, and some were sent in by
  users. The rights stay with the artists.
  `cornelius-dammrich-2003-mainshot-crop-hd-04.jpg` is by **Cornelius Dammrich**. If
  one of them is yours and you want to be named, or want the picture taken out, please
  open an issue: https://github.com/Ryoku-dev/ryoku/issues
- **ryodecors** in `ryoku/assets/ryodecors/`. Their sources are being traced, see
  [Licence still to confirm](#licence-still-to-confirm).
- The Ryoku logo and marks and the notification and OSD style previews are Ryoku's
  own work. The figures on the cards and posters are generated during development
  and finished by hand.

## Models

- **NVIDIA Parakeet TDT-CTC 110M**, CC-BY-4.0, converted and quantised to GGUF by
  handy-computer (https://huggingface.co/handy-computer/parakeet-tdt_ctc-110m-gguf).
  The English voice typing model, an optional download.
- **NVIDIA Parakeet TDT 0.6B** and **Ultra** (CC-BY-4.0, NVIDIA) and **Whisper
  large-v3-turbo** (MIT, OpenAI), via handy-computer. Optional voice typing
  downloads.
- **TinyASR language packs**, https://huggingface.co/TelegramMessenger/TinyASR,
  Apache-2.0, and **Silero VAD**, https://github.com/snakers4/silero-vad, MIT.
  Optional voice typing downloads.
- **U-2-Net**, https://github.com/xuebinqin/U-2-Net, Apache-2.0, and **Silueta**,
  MIT, by xuebinqin. The fast Stage cutout models, downloaded on demand.
- **BiRefNet**, https://github.com/ZhengPeng7/BiRefNet, MIT, by ZhengPeng7. The
  fine Stage cutout models, downloaded on demand.
- **Depth Anything V2**, https://github.com/DepthAnything/Depth-Anything-V2, by the
  Depth Anything team, as exported by **Depth-Anything-ONNX**
  (https://github.com/fabio-sim/Depth-Anything-ONNX, Apache-2.0, by fabio-sim).
  Spatial depth for parallax wallpapers, downloaded on demand. Small is Apache-2.0.
  Base and Large are CC-BY-NC-4.0 and non-commercial.

- **Julia-1** (SupersonicLabs) and **Laya** (Convai Innovations), Apache-2.0, as
  GGUF builds by ggml-org (https://huggingface.co/ggml-org/Julia-1-GGUF,
  https://huggingface.co/ggml-org/Laya-GGUF). Decision models for the
  first Oni's local decider.

## Libraries

**Go**
- **godbus/dbus**, https://github.com/godbus/dbus, BSD-2-Clause. D-Bus in the CLI,
  the Settings backend, the shell daemon and the Ryoni app.
- **BurntSushi/toml**, https://github.com/BurntSushi/toml, MIT. TOML in the Settings
  backend, the window-manager seam and the store.
- **golang.org/x** (sys, text, net, time, image, exp/shiny, crypto), BSD-3-Clause.
  crypto seals Kura in Oni. The Go fonts in golang.org/x/image, by Bigelow &
  Holmes, are linked into the Ryoni app under the same licence.
- **bbolt**, https://github.com/etcd-io/bbolt, MIT, by Ben Johnson and the etcd
  authors. The Gate's usage ledger in the first Oni.
- **Bubble Tea**, **Lip Gloss**, **Harmonica**, **x/ansi** and **Ultraviolet** by
  Charm (https://github.com/charmbracelet), MIT. The installer TUI, the shell
  installer and the Lithic terminal library.
- **qrterminal**, https://github.com/mdp/qrterminal, MIT-style, Copyright 2019 Mark
  Percival. QR codes in the installer.
- **sahilm/fuzzy**, https://github.com/sahilm/fuzzy, MIT. Fuzzy search in the
  installer.
- **Gio**, https://gioui.org, Unlicense or MIT, by Elias Naur and the Gio authors.
  The Lithic Go library and the Gio apps, the Ryoni app among them.
- **go-text/typesetting**, https://github.com/go-text/typesetting, Unlicense or
  BSD-3-Clause, with its HarfBuzz port under MIT. Text shaping in the Gio apps.
- **anacrolix/torrent** and **anacrolix/generics**, MPL-2.0, **pion** (MIT) and
  **hls-m3u8** by Eyevinn (MIT-style). The ryoget download engine, with its vendored
  dependencies carrying their own licence files.

**Other**
- **rembg**, https://github.com/danielgatis/rembg, MIT, on **ONNX Runtime**
  (https://github.com/microsoft/onnxruntime, MIT). Runs the Stage cutout models,
  installed on first use.
- **librespot**, https://github.com/librespot-org/librespot. Spotify in Ryotunes.
- **Tauri**, https://tauri.app. Earlier versions of Ryomanager.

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
- **Apple's Liquid Glass**, through MacShell. The look of that subshell.

## Contributors and alpha helpers

- **neur0map**, creator, owner and lead developer of Ryoku, makes and maintains the
  Arch, CachyOS, Void and Fedora versions, https://github.com/neur0map
- **aethctl** and **feelyourwarmth** maintain Ryoku on NixOS, the NixOS port,
  https://github.com/aethctl and https://github.com/feelyourwarmth
- **dodo986**, top contributor to the Ryostore, https://github.com/dodo986
- **Coolguy0405**, the night sky visualizer, https://github.com/Coolguy0405

**The people behind Ryoku on NixOS, on the Keepsake page**
- aethctl, Maintains the NixOS port, https://github.com/aethctl
- feelyourwarmth, Maintains the NixOS port, https://github.com/feelyourwarmth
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
- aethctl: Arcane, Chroma, Glasspane, Morph, Orbit, and the MacShell integration
- dodo986: Imi, Internet Angel, Valentines, the Lumania port, and Tansu 1 and 2
- feelyourwarmth: Karuma, and the Ricelin port
- steve: Drehzahl, Minecraft Clock, Pill Dock, Pill Launcher and Waage
- BRSDaniel2: SparkFrost
- Himanshu Chandani: Hi Widgets
- lhen: Caelestia
- Alan-Betty and eduardoaugustolb: Dynamic Island
- rover: Lumania
- ilyamiro: Python
- HANCORE-linux: QS Bar
- snowarch and the iNiR contributors: Shima
- 37signals LLC and the Omarchy contributors, and the Noctalia contributors:
  Nomarchy
- Axenide (Adriano Tisera): 0xta
- P3DROVFX, Scrimas, vaguesyntax and end-4: ii-p3drovfx
- pc trade and the end4-pC contributors, end-4 and the illogical-impulse
  contributors: end-4-PC
- t4lentles5 (Omar Obregon): Minflair
- Hakuimaku: HakuSpace
- Rickky (0-ss): MacShell
- Blapples: Tansu
- Gakuseei: Ricelin
- The Ryoku Team: the ports of 0xta, end-4-PC, MacShell, HakuSpace, ii-p3drovfx,
  Minflair, Nomarchy, Python, QS Bar, Shima and Tansu 3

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
- **Shipped wallpapers.** No licence or permission from the artists is recorded, and
  most of them are not named yet. The source of the noc rice's wallpaper is not
  recorded.
- **ryodecors** (`ryoku/assets/ryodecors/`). Some show classical works, and the
  source photographs are not recorded.
- **Maintainer portraits** on the Keepsake page. Origin and rights not recorded.
- **skwd-wall and skwd-paper.** The picker's `NOTICE` and the `skwd-paper-bin`
  PKGBUILD say GPL-3.0-or-later, and the upstream repos now show MIT.
- **Hyprdrive upstream.** Ryoku's fork is BSD-3-Clause, and dragosol/Hyprdrive now
  shows GPL-3.0.
- **Open Runde** in the MacShell store item. It ships as MacShell bundles it, under a
  licence separate from MIT, and no licence file ships with it.
- **LED Dot-Matrix, Ndot57 and nagasaki** in the ii-p3drovfx store item. Upstream
  states no licence for them, and its NOTICE asks for a check before downloads are
  enabled.
- **Google weather icons** in the ii-p3drovfx store item
  (`qml/assets/icons/google-weather/`). Origin and licence not recorded.
- **Outfit** in the qylock orbital skin. The upstream is OFL-1.1, but no licence
  text ships beside the font.
- **Mechvibes pack authors.** The packs are MIT through Mechvibes, the individual
  recordists are not named.
- **matteogini/dotfiles** and **dms-discord-widget** show no licence on GitHub.
- **caelestia-firefox.** The browser theme mapping cites it, and no repo was found.
- **Matugen templates** in `ryoku/shell/matugen/templates/`. Origin not recorded.
- **awesome-fastfetch-collection.** Licence not found.
- **Arch, CachyOS, Fedora and Void package licences** and the hardware helpers
  without a licence field (broadcom-bt-firmware, nvibrant, qmk_hid, quickemu,
  mise, zbar, KDE Connect) are not listed one by one here.
