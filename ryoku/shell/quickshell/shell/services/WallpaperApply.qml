pragma Singleton

import QtQuick
import Quickshell

// How a wallpaper picker chosen in Hub changes the wallpaper. Ryogami owns
// every wallpaper and its transitions, so a picker never draws one itself: it
// hands Ryogami an absolute path through the same verbs Super+W's picker uses.
// An empty output means every output.
Singleton {
    id: root

    function args(mode, path, output) {
        const argv = ["ryogami", "wallpaper", mode];
        if (output)
            argv.push("--screen", String(output));
        if (path)
            argv.push(String(path));
        return argv;
    }

    // Set the wallpaper.
    function apply(path, output) {
        if (!path)
            return;
        Quickshell.execDetached(root.args("set", path, output));
    }

    // Show a wallpaper without keeping it, for hover previews.
    function preview(path, output) {
        if (!path)
            return;
        Quickshell.execDetached(root.args("preview", path, output));
    }

    function clearPreview() {
        Quickshell.execDetached(["ryogami", "wallpaper", "preview-clear"]);
    }
}
