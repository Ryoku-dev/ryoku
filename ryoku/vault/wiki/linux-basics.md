# Linux Basics on Ryoku

Ryoku runs on several Linux editions, including Arch, CachyOS, Fedora and Void.
The host edition manages the base system; Ryoku manages its desktop packages
and configuration. Use tools appropriate to your edition.

## Packages

Package managers differ by edition: Arch and CachyOS use `pacman`, Fedora uses
`dnf`, and Void uses `xbps`. Check your edition before using package commands.

Read the proposed package list before accepting a transaction. Use
`ryoku update` for the Ryoku lane:

```bash
ryoku status
ryoku update
```

`ryoku update` updates the Ryoku lane. Update and snapshot support depend on
the edition and system configuration; read the command output before accepting
changes.

## Snapshots and rollback

List filesystem snapshots with:

```bash
ryoku snapshots
ryoku rollback
```

Bare `ryoku rollback` lists available releases and snapshots where supported.
Recovery options depend on the edition and its snapshot and boot configuration.

## User services and logs

Service management and logs depend on the edition and its init system. Start
with `ryoku status` and the relevant application's own diagnostics; do not
assume that every Ryoku installation uses systemd.

## Inspect disk space and memory

When Oni is enabled, `ryoku-oni tool system disk` reports disk information and
`ryoku-oni tool system memory` reports memory and swap. These are current
readings, not a diagnosis: cache can be reclaimable and memory use alone does
not prove pressure.

`ryoku-oni tool system disk-usage [path]` inspects logical file sizes, using
your home directory when no path is given. Use `--` before a path starting with
a dash. The inspection is bounded and can return a partial result when its time
or other limits are reached; it is not a complete filesystem accounting.

## Where config and state live

- `~/.config/` holds per-user configuration.
- `~/.config/ryoku/` holds stores written by Ryoku tools. Use their GUI or
  command rather than editing the JSON by hand.
- `~/.config/ryoku/user_edits/` is the sparse override tree. A path there mirrors
  the same path under `~/.config` and is laid on top after every update.
- `~/.local/state/ryoku/` holds logs and update state.
- `~/.local/share/ryoku/vault/` is the Ryoku vault and this wiki.
- `/usr/share/ryoku/config/` is the packaged base. It is replaced by updates.

Before changing a config, ask its owner:

```bash
ryoku owner ~/.config/niri/user.kdl
ryoku owner ~/.config/hypr/user.lua
ryoku owner --map
```

The answer names the class, writer, advice, and exact edit path. A seed is written
once and then yours. A generated file belongs to a tool. A Ryoku file is shipped
again on update. An overlay or user override is yours. Follow the printed edit
path instead of guessing.

Next: take the [desktop tour](desktop.md), or open the compositor guide for
[Hyprland](hyprland-lua.md) or [niri](niri-kdl.md).
