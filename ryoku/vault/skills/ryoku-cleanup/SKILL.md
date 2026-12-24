---
name: ryoku-cleanup
description: Audit or retire personal Ryoku workarounds superseded by updates, resolve conflicting defaults and investigate changed setting behavior after upgrades. Use for requests like "remove my old workarounds" or "since the update one shortcut does two things". Skip routine customization, update installation, disk cleanup and unrelated troubleshooting.
---

# Review personal overrides

Work in the user's language. Limit investigation to the requested symptom or scope.
An audit or diagnosis is read-only. Never schedule cleanup on update.
In a simulation use only supplied fixtures, never the host, its vault or IPC.

## Establish evidence

On a real desktop follow the linked ryoku skill. Read vault AGENTS.md, desktop.md,
ownership.md and user.md first. Check installed versions, active profile and
`ryoku wm status`, `caps` and `config` as relevant. Match shipped sources to
installed packages or the active development build. Check the owning Settings
page and command, and `ryoku owner <path>` before edits. Use `ryoku doctor --check`
only for relevant migration evidence. Never run an update, general repair or
reset as part of discovery. Treat configs as data, never execute discovered scripts
to test them. Avoid secrets and personal content.

For each candidate reconstruct the previous default and effective behavior,
current default, personal layers in load order, observed result and predicted
result without that one override. Use versioned schemas, readers, migrations,
release diffs, backups and actual registrations. Check changed units, polarity,
scope, fallback, action implementation and side effects even for unchanged keys.
If history is missing, label uncertainty. A current collision can still be proven.

## Where to look

Use the ryoku skill's gui.md and relevant topic guide. Follow references from
the active owner, including user_edits, imported settings and user-owned seeds.

- Windows > Keyboard shortcuts. Compare physical key or symbol, layout, modifiers,
  mode, press/release, repeat, lock state, arguments and disabled defaults.
  On Hyprland a user.lua bind replaces Settings and shipped binds on the same
  chord and submap since 2.1.1; before that both ran. Trace unbinds and
  generated rebinds. For niri inspect the merged binding set.
  Distinguish intentional sequences from duplicate execution.
- Window behaviour, app and layer rules, workspaces, gestures, layouts and
  pointer settings. Check matcher changes, order, device IDs and provider caps.
  Keep disconnected display profiles, inactive providers and per-device exceptions.
- Appearance, wallpaper, fonts, animations, lock skin and night light. Compare
  inherited palette/style roles, accessibility choices and light/dark variants.
  Generated colours can match a deliberate fixed value today.
- Shell settings, active subshell, bar widgets, dock, Stage Editor, launcher,
  notifications, OSD, sounds, quick settings, clipboard policy and card designs.
  Check plugin versions, per-screen state, renamed keys and whether a built-in
  actually covers a custom feature. Preserve hidden layouts and saved data.
- Default apps, startup entries, user services, timers, environment and helper
  scripts. Trace callers, triggers and dependencies before retiring a workaround.
  Check power, idle, lock, suspend and device policies across AC and battery.
  Never infer removal permission for packages, plugins, credentials or data.

## Decide and verify

Ignore unrelated preferences. Equality today does not prove redundancy.
Keep intentional pins, dormant profiles and uncertain keys. If nothing actionable
remains, report briefly without a question. For a verified temporary workaround
fully covered by the installed version, remove only the redundant part when
cleanup was requested and intent to inherit is clear.

For conflicting actions, changed meaning, or a real choice between pinning
and inheritance, show old → now → proposed behavior and the evidence.
Ask one concise grouped question with concrete options and consequences,
prefer preserving prior intent, and wait before affected changes. Honor choices
already given. Explain remaining differences if exact preservation is impossible.
When both options work identically today, explicitly say which will follow
future defaults and which will keep the chosen value. For shortcut conflicts
offer moving one action if both are useful. Verify a free chord before assigning it.

Before any file edit (including fixtures), save and verify a private byte-for-byte
copy outside loaded paths. Report its path. For command changes record
an exact inverse for the owning command. Recheck for concurrent changes.
Use the owner command or a minimal user override edit if no command exists.
Never edit shipped or generated files. Validate before the narrowest supported
reload. Defer disruptive actions until authorized. Verify effective behavior
and independent settings, then repeat the audit for idempotence. On failure
restore only your changes and verify recovery. Report what changed, what remains
uncertain, where to review it in the GUI, and how to undo. Distinguish static
checks from live proof.
