<div align="center">

<img src="ryoku/assets/brand/logo-mark-v2.png" alt="Ryoku" width="120" />

# Ryoku

**力と美のために** &middot; *For the sake of power and beauty.*

A complete Linux desktop with its own installer, for Arch, CachyOS, Void, Fedora and NixOS.

[![License: GPL-3.0](https://img.shields.io/badge/license-GPL--3.0-E2342A?style=flat-square&labelColor=161b22)](LICENSE)
[![Discord](https://img.shields.io/badge/Discord-join-161b22?style=flat-square&labelColor=161b22&logo=discord&logoColor=5865F2)](https://discord.gg/8KjBmUEyKA)
[![Reddit](https://img.shields.io/badge/Reddit-r%2FRyokuArch-161b22?style=flat-square&labelColor=161b22&logo=reddit&logoColor=FF4500)](https://www.reddit.com/r/RyokuArch/)

[Download](https://ryoku.dev) &middot; [Showroom](https://ryoku.dev/showroom) &middot; [Video](https://youtu.be/kx7VW4Mg0m4) &middot; [Guides](docs/structure.md#documentation-map) &middot; [Contributing](CONTRIBUTING.md)

</div>

<img src="docs/media/showroom/blue-hour.webp" alt="A Ryoku desktop at blue hour, with the bar along the top and a large clock on the wallpaper" width="100%" />

<table>
  <tr>
    <td width="33%"><img src="docs/media/showroom/red-august.webp" alt="A samurai under a red sun, the date in the corner" width="100%" /></td>
    <td width="33%"><img src="docs/media/showroom/teal.webp" alt="A teal figure with a red saber and a good-night card" width="100%" /></td>
    <td width="33%"><img src="docs/media/showroom/aether.webp" alt="A tan room with a profile and a terminal open" width="100%" /></td>
  </tr>
</table>

Ryoku (力) means power. The bar, launcher, sidebars, lock screen and settings are
made as one desktop, and they take their colours from your wallpaper. You change
it by clicking, in Ryoku Settings (`Super + ,`), not by editing files. The Store
adds more desktops, bars, widgets and lock screens. The current release is
Ryoku 2.1, Hyperion.

## Who makes it

- [**neur0map**](https://github.com/neur0map) is the creator, owner and lead developer of Ryoku, and makes and maintains the Arch, CachyOS, Void and Fedora versions.
- [**aethctl**](https://github.com/aethctl) and [**feelyourwarmth**](https://github.com/feelyourwarmth) maintain [Ryoku on NixOS](https://github.com/Ryoku-dev/Ryoku-on-NixOS), the NixOS port.
- [**dodo986**](https://github.com/dodo986) is the top contributor to the [Ryostore](https://github.com/Ryoku-dev/ryostore).

Many more people have sent patches, designs and bug reports, and [CREDITS.md](CREDITS.md)
names them. Ryoku is made in spare time, and [you can help](CONTRIBUTING.md).

## Editions

All five are stable. There is no Fedora ISO: Ryoku goes on a Fedora you already have.

| Edition | Window managers | How to get it |
|---|---|---|
| **Arch Linux** | Hyprland, niri, Umbriel | ISO, or [on a system you have](docs/install-without-iso.md#existing-arch-linux) |
| **CachyOS** | Hyprland, niri, Umbriel | ISO, or [on a system you have](docs/install-without-iso.md#existing-cachyos) |
| **Void Linux** (glibc) | niri, Umbriel | ISO, or [on a system you have](docs/install-without-iso.md#void-linux) |
| **Fedora** 44 and 45 | Hyprland, niri, Umbriel | [on a system you have](docs/install-without-iso.md#existing-fedora-44-or-45) |
| **NixOS** | see the port | [Ryoku on NixOS](https://github.com/Ryoku-dev/Ryoku-on-NixOS) |

All of them need a 64-bit Intel or AMD computer (`x86_64`) and a graphics card
that is not too old. [Hardware](docs/installation-hardware.md) has the details.

## Install

**On an empty disk.** Get the ISO from [ryoku.dev](https://ryoku.dev),
[check it](https://ryoku.dev/verify), write it to a USB stick and boot it with
Secure Boot off. The installer asks a few questions and does the rest.

**On a system you already have.** Run this as your normal user. It keeps your disk
layout and backs up the settings it changes, with a script to put them back.
Not for NixOS.

```bash
curl -fsSL https://raw.githubusercontent.com/Ryoku-dev/ryoku/main/ryoku-shell-installer/install.sh | bash
```

To see what it would do first, write `bash -s -- --dry-run` in place of `bash`.
It changes your whole desktop, so back up what matters. The
[guide](docs/install-without-iso.md) goes through each system step by step.

## Update

```bash
ryoku update            # Ryoku itself
ryoku update --system   # Ryoku and the rest of the system
ryoku rollback          # go back to an earlier version
```

Your own settings stay. If something looks wrong, run `ryoku doctor`.
[Updates](docs/updates.md) explains the stable and unstable versions, and
[the `ryoku` command](docs/cli.md) has the rest, a [last resort](docs/cli.md#ryoku-recovery) included.

## Credits and license

Ryoku uses parts from other shells and projects. [CREDITS.md](CREDITS.md) names them,
with what we took from each one. Some of them ask to be named here:
Based on iNiR by snowarch (https://github.com/snowarch/inir).

If you like Ryoku because of one of those shells, the best thing you can do is go to
that project, support it, and thank its people rather than us.

Ryoku is free software under the [GNU GPL v3](LICENSE), with [additional terms](NOTICE):
a modified version of Ryoku says so at the top of its README, with one line or
[the badge](CREDITS.md#credit-ryoku-in-your-readme). Subshells, themes, plugins and
rices for Ryoku do not need it.
