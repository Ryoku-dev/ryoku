# Workspaces and windowed applications

To open apps such as Ryotunes, a browser and Obsidian windowed on a new workspace, run `ryoni tool exec ryoku wm state`, choose a workspace with no windows, then run `ryoni tool exec ryoku wm act workspace.focus <workspace-id>`. Launch missing apps; move existing windows with `ryoni tool exec ryoku wm act window.moveToWorkspace <window-id> <workspace-id>`. If the provider supports floating and a target is not floating, run `ryoni tool exec ryoku wm act window.float <window-id>` once. Re-read state to verify.

Every `ryoni tool exec` asks the person first unless their rules allow commands or full access is on, and an approved command runs outside the Shield, as the person. Opening an app with `ryoni tool apps open` asks too. Ask for the whole plan once in words rather than surprising the person with a run of approvals.

To open apps on a new workspace, choose an empty non-special workspace on the desired output (`windows` is zero), then use `ryoni tool exec ryoku wm act workspace.focus <workspace-id>`. Read state again and confirm it is active. There is no portable create-workspace action: if no empty workspace is reported, say so rather than inventing an ID. Workspace identities may change; refresh state if necessary.

To open a browser, Obsidian or Ryotunes in that workspace, inspect existing windows first. Use `ryoni tool apps find <query>` and `ryoni tool apps open <desktop-id>` to launch missing apps. Launch is asynchronous and can reuse an existing window. Compare IDs before and after, match `appId`, `title` and `pid`, and wait for the window; do not guess if matches are ambiguous.

To move an existing app window to the new workspace, use `ryoni tool exec ryoku wm act window.moveToWorkspace <window-id> <workspace-id>`. The move can change focus. Refresh state and confirm each window's `workspace` equals the chosen workspace ID. Use `ryoni tool exec ryoku wm act window.focus <window-id>` to focus a particular window.

For a windowed or floating Ryotunes window, inspect the target window's normalized `floating` field. With a provider that supplies floating state, omission means false. If it is false, use `ryoni tool exec ryoku wm act window.float <window-id>` once; it toggles, so never repeat blindly. Verify `floating` is true in fresh state. If the meaning of windowed is unclear, ask whether floating is intended.

The neutral window state does not expose a per-window fullscreen flag, and `window.fullscreen` toggles; it cannot safely prove or ensure that a window is not fullscreen. `window.place <window-id> <x> <y> <width> <height> <output>` floats and sets an output-relative logical rectangle, but also moves and resizes the window. Use it only when geometry was requested.
