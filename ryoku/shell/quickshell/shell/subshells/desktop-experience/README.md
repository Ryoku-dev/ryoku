# Desktop experience (experimental)

This temporary id is available on the development branch. The package contains a per-output frame and an independent launcher. Nothing selects it at installation.

Open Settings → Desktop → Subshells and choose Desktop experience. The shell command is `ryoku-shell shells apply desktop-experience`. The bar settings action opens the same preferences as right-clicking the island. The standard Ryoku launcher binding opens the grid. Hover over the island to expand it. Moving the pointer outside closes the expanded view, leaving the compact island. The search icon opens the selected launcher.

- Use Categories in the corner menu to open application category cards. Click a category to see its apps. Escape returns to the previous view. Category browsing does not change manually arranged folders.
- Drag icons to reorder. Right-click an app to rename it, set a theme icon or absolute image path, hide it, toggle a shared dock pin or add it to the launch group. Give apps the same folder name to group them. Clear that field to remove an app from a folder.
- Type to search. Start with `/` and at least two characters to search non-hidden paths under home up to six levels deep, capped at 60 results. Enter opens the selected result. Simple two-number arithmetic shows the answer. Escape steps back.
- Spaces saves named layouts on the current output. Choose a workspace if the provider offers one. Run group launches the layout’s apps. Move open group windows here separately requests moves for all matching windows. Review your group before using it. Workspace ids can change across sessions.
- Widgets selects and orders the strip. Toggle Desktop next to a widget to keep it on this output in the active layout. Drag a pinned card to move it and right-click to cycle sizes. The existing Ryoku widgets remain independent. Scroll sideways or use the wheel when full. Set a photo or note here. The clipboard card shows the most recent preview, so leave it off during screen sharing. Click the card to copy that entry again.
- Ctrl+, opens preferences. Ctrl+M opens music. Ctrl+Tab changes space. Ctrl+Enter launches the group. The alternate profile maps these last three actions to Alt+M, Alt+S and Alt+Enter inside the launcher.
- The shelf shares Ryoku pins and running windows. Drag pins, middle-click for another instance or right-click for the standard dock menu. The native dock remains visible by default; smart and automatic hiding are optional. An existing selected dock contribution takes precedence.
- The launcher follows the current Ryogami wallpaper for its monitor, including its fit mode. Adjust Wallpaper blur under Material. The system performance preference can disable blur. Live video uses Optics and respects reduced motion. Older background and per-space wallpaper choices are retained in saved preferences but no longer used by the launcher.

Motion speed is independent of the global Ryoku animation scale, defaults to 80 percent, and still honours reduced-motion preferences.

Preferences are under `$XDG_CONFIG_HOME/ryoku` (normally `~/.config/ryoku`). The live file is `desktop-experience.json`. Export replaces `desktop-experience.preset.json` in the same directory. Import reads that file. Both may contain notes, application names and local file paths. Restore swaps with the previous in-memory snapshot after a reset, deletion or import. Keep a copy of an important preset outside the directory. A malformed live file disables writes. Preserve it and move it aside with the shell closed before restarting.

To switch back, apply your previous subshell, or use `ryoku-shell shells apply orpheus`. If the launcher was independently selected, choose the previous launcher in Settings too. To remove the experimental bundle, switch away first and return to an unmodified Ryoku package or prior NixOS generation. The two private JSON files may be kept for later. No separate system service is installed.

Runtime needs the existing Ryoku shell services, Qt Quick, Qt Multimedia, Quickshell, Ryogami for the shared background and GNU findutils for filename search. MPRIS exposes players without new credentials. Lyrics and artwork depend on Ryoku’s music provider. See docs/desktop-experience.md in the source tree for verification and limits.
