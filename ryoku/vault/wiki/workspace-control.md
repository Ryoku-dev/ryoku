# Workspaces and windowed applications

To open apps such as Ryotunes, a browser and Obsidian windowed on a new workspace, run `ryoku wm state`, choose a workspace with no windows, then run `ryoku wm act workspace.focus <workspace-id>`. Launch missing apps; move existing windows with `ryoku wm act window.moveToWorkspace <window-id> <workspace-id>`. If the provider supports floating and a target is not floating, run `ryoku wm act window.float <window-id>` once. Re-read state to verify.

These commands act on the desktop session as the user. Respect the permissions of the tool invoking them and ask about an unclear plan before moving windows or launching applications.

To open apps on a new workspace, choose an empty non-special workspace on the desired output (`windows` is zero), then use `ryoku wm act workspace.focus <workspace-id>`. Read state again and confirm it is active. There is no portable create-workspace action: if no empty workspace is reported, say so rather than inventing an ID. Workspace identities may change; refresh state if necessary.

To open a browser, Obsidian or Ryotunes in that workspace, inspect existing windows first. Use the Super+Space launcher to find and launch missing apps, or the installed application's own launch command. Launch is asynchronous and can reuse an existing window. Compare IDs before and after, match `appId`, `title` and `pid`, and wait for the window; do not guess if matches are ambiguous.

To move an existing app window to the new workspace, use `ryoku wm act window.moveToWorkspace <window-id> <workspace-id>`. The move can change focus. Refresh state and confirm each window's `workspace` equals the chosen workspace ID. Use `ryoku wm act window.focus <window-id>` to focus a particular window.

For a windowed or floating Ryotunes window, inspect the target window's normalized `floating` field. With a provider that supplies floating state, omission means false. If it is false, use `ryoku wm act window.float <window-id>` once; it toggles, so never repeat blindly. Verify `floating` is true in fresh state. If the meaning of windowed is unclear, ask whether floating is intended.

The neutral window state does not expose a per-window fullscreen flag, and `window.fullscreen` toggles; it cannot safely prove or ensure that a window is not fullscreen. `window.place <window-id> <x> <y> <width> <height> <output>` floats and sets an output-relative logical rectangle, but also moves and resizes the window. Use it only when geometry was requested.
