# Gokko enhanced customization

Select Gokko and its Dock in Ryoku. In Gokko System Settings, open General and find **Enhanced customization** under Shell. It starts off. Turning it on replaces the stock dock with an editable one. The nine squares open Launchpad. Spotlight keeps the normal launcher shortcut. Turn the switch off to unload enhanced windows and restore the original dock. The global Ryoku dock visibility preference still matters.

Both parts are required. The Ryoku shell exposes the entry point and the Gokko catalogue package provides the host, toggle and renderer. An older host continues using stock Gokko. If loading fails, check the Gokko settings status and Quickshell log. Keep your settings while updating both packages.

[Contributor guide](../../../../../../docs/desktop-experience-contributing.md)

- Use Categories in the corner menu to open application category cards. Click a category to see its apps. Escape returns to the previous view. Category browsing does not change manually arranged folders.
- Drag icons to reorder. Right-click an app to rename it, set a theme icon or absolute image path, hide it, toggle a shared dock pin or add it to the launch group. Give apps the same folder name to group them. Clear that field to remove an app from a folder.
- Type to search. Start with `/` and at least two characters to search non-hidden paths under home up to six levels deep, capped at 60 results. Enter opens the selected result. Simple two-number arithmetic shows the answer. Escape steps back.
- Spaces saves named layouts on the current output. Choose a workspace if the provider offers one. Run group launches the layout’s apps. Move open group windows here separately requests moves for all matching windows. Review your group before using it. Workspace ids can change across sessions.
- Open Add widget from the top right menu. Choose a shape to add it. Right-click an existing card for sizing, text, photos, GIFs or desktop pinning. The handle moves a card within the page. Clipboard previews may expose sensitive data while sharing your screen.
- Ctrl-click apps or choose Select apps. Click more apps to extend the selection. Type a folder name and press Enter to group them. You can also ungroup, hide, show or add the selection to the current workflow. Escape cancels selection.
- Use Appearance to adjust the current Launchpad Space. Use defaults clears its overrides. Launchpad always follows the current Ryogami wallpaper; the legacy Glowing override is ignored. Glowing is a decorative Dock tile. The separate Glass icons option needs Optics and shader support.
- Right-click Dock space between items to browse the gallery. Right-click a widget to edit it, duplicate supported designs, or switch to the gallery or Dock settings. Drag the handle above a tile to move it. In Dock settings, Dock Items also offers arrow controls. Dock Spaces are independent of Launchpad. Applying a preset creates a new Dock Space. Undo returns to the previous snapshot.
- Weather uses the system city unless you enter a separate city. That name is sent to Ryoku’s geocoding provider and weather results are cached. Use the matching shell daemon with weather.city support. Enter only trusted local paths and import only trusted presets. Background Sounds start on request. Account widgets are unavailable.
- On Classic and Minimal calendars, use the arrows for adjacent dates and the date to return to today. On Modern, click a weekday or use the arrows to change week. Agendas read local Ryoku events.
- Ctrl+, opens preferences. Ctrl+M opens music. Ctrl+Tab changes space. Ctrl+Enter launches the group. The alternate profile maps these last three actions to Alt+M, Alt+S and Alt+Enter inside the launcher.
- The shelf shares Ryoku pins and running windows. Edit dock reveals drag handles outside the dock. The material comes from Gokko's desktop widgets. See LICENSE-MacShell and NOTICE-MacShell. The renderer uses the wallpaper and falls back to Gokko's frosted material without shader support.
- By default the launcher follows the current Ryogami wallpaper for its monitor, including its fit mode. Adjust Wallpaper blur under Material. The system performance preference can disable blur. Live video uses Optics and respects reduced motion. Older background and per-space wallpaper choices are retained in saved preferences but no longer used by the launcher.

Motion speed is independent of the global Ryoku animation scale, defaults to 80 percent, and still honours reduced-motion preferences.

Preferences are under `$XDG_CONFIG_HOME/ryoku` (normally `~/.config/ryoku`). The live file is `desktop-experience.json`. Export replaces `desktop-experience.preset.json` in the same directory. Import reads that file. Both may contain notes, application names and local file paths. Restore swaps with the previous in-memory snapshot after a reset, deletion or import. Keep a copy of an important preset outside the directory. A malformed live file disables writes. Preserve it and move it aside with the shell closed before restarting.

Turn off Enhanced customization before removing the preview. Existing layout preferences can stay in place. When downgrading, preserve a copy of the newer file and the matching MacDock settings. No separate service is installed.

Runtime needs the existing Ryoku shell services, Qt Quick, Qt Multimedia, Quickshell, Ryogami for the shared background and GNU findutils for filename search. MPRIS exposes players without new credentials. Lyrics and artwork depend on Ryoku’s music provider. See docs/desktop-experience.md in the source tree for verification and limits.

To reorder items, right-click the Dock and choose Edit dock, or right-click an empty Launchpad area and choose Edit layout. Handles appear only in edit mode; choose Done editing or Done to leave it. The main Dock gallery excludes unavailable business integrations, which are described separately under Integrations.

### Widget backgrounds

Launchpad cards use solid colours, plain frosted translucency over the blurred wallpaper, or their own artwork. The search and other glass controls retain Gokko's material. Dock catalogue widgets additionally support Liquid Glass. Right-click a catalogue widget to edit its material, colour and opacity. Artwork-colour music and full artwork designs draw their own backgrounds. Minimal, Minimal Art Color and Vinyl Art Color are available in both galleries. Back up preferences before using a build older than these material options.


### App folders and vinyl widgets

Right-click the enhanced Dock and choose Create folder with apps. Enter a name and select installed apps in the editor. Click the folder icon to open its app grid; click outside to close it. App Folder is also available in both galleries under Items. Existing named launcher groups remain supported. Folder (filesystem) opens the configured directory in the file manager.

Horizontal vinyl widgets frame a cropped record with track artwork in the center. Square and portrait variants show the full disc. Playback drives the rotation and pausing stops it. The fullscreen vinyl presentation is unchanged.


### Launchpad activation

In Dock settings > General, choose Hot corner (default), Dock button, or Both. Hold the pointer briefly at the bottom-left corner of the enhanced Dock's output to open Launchpad. The Dock context menu also offers Open Launchpad. Spotlight remains the primary launcher. The paired MacShell catalogue uses its original desktop-widget glass material for Spotlight.
