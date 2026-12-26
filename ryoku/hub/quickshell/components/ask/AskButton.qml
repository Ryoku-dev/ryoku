import QtQuick
import Quickshell
import Lithic
import Ryoku.Ui.Singletons
import "../../Singletons"
import "../../registry/registry.js" as Registry
import "../"
import "desk.js" as Desk

// the header's way to ask: Oni Helper opens its bubble under this button
IconButton {
    id: button

    required property var hub

    glyph: "chat_bubble"
    accessibleName: I18n.tr("Ask")

    Tooltip {
        anchorItem: button
        text: button.accessibleName
    }

    // exit 42 stands for "not installed": the page that installs it opens instead.
    // The context goes in by stdin; printf is the shell's own, so no argv holds it
    readonly property string script: "command -v oni-helper >/dev/null 2>&1 || exit 42; printf %s \"$RYOKU_ASK\" | oni-helper ask settings"

    // the key's bubble opens under this button too, so both ways ask with the same context
    function context() {
        var page = Registry.page(button.hub.pageId);
        var at = button.mapToItem(null, 0, 0);
        return Desk.context(button.hub.pageId, page ? I18n.tr(page.title) : I18n.tr("Home"), Quickshell.screens,
            { x: Math.round(at.x), y: Math.round(at.y), w: Math.round(button.width), h: Math.round(button.height) });
    }

    onClicked: {
        Changes.run(["sh", "-c", button.script], (ok, out, err, code) => {
            if (code === 42)
                button.hub.navigate("oni-helper", "");
            // 3: Oni Helper is turned off and has already opened its switch
            else if (!ok && code !== 3)
                button.hub.confirm({ title: I18n.tr("Ask did not open"), text: Desk.unopened(err, I18n.tr), actionText: I18n.tr("OK"), destructive: false });
        }, { timeout: 10000, env: { RYOKU_ASK: JSON.stringify(button.context()) } });
    }
}
