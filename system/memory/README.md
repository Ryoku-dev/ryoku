# memory/

Keeps the desktop usable when memory runs out, on systemd installs (Arch and
CachyOS). `ryoku-desktop` ships these files; `services/manifest.tsv` turns on
`systemd-oomd` once.

| File | Installed as | What it does |
|---|---|---|
| `oomd.conf` | `/usr/lib/systemd/oomd.conf.d/10-ryoku.conf` | act after 10 s at 60% memory pressure |
| `app.slice.conf` | `/usr/lib/systemd/user/app.slice.d/10-ryoku-oomd.conf` | apps may be killed |
| `session.slice.conf` | `/usr/lib/systemd/user/session.slice.d/10-ryoku-memory.conf` | shell keeps 768M, no swap |
| `user-memory-low.conf` | `user.slice.d` and `user-.slice.d` in `/usr/lib/systemd/system` | parents grant the 768M |
| `user-service-memory-low.conf` | `/usr/lib/systemd/system/user@.service.d/10-ryoku-memory.conf` | same, for the user manager |

Apps started through `ryoku-host app`, the shell or niri run in `app.slice`.
Apps Hyprland starts from a keybind stay in the login session's scope, so
`systemd-oomd` does not pick them; the kernel's own OOM killer still does.
Override a value with a drop-in of the same name in `/etc/systemd`.
