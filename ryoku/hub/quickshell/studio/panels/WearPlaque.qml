import QtQuick
import Lithic
import Ryoku.Ui.Singletons
import "../../Singletons"

// puts the open design on this machine's card and takes it off again. The card draws the project
// itself, so every later change shows on it without pressing anything
Plaque {
    id: root
    property var project: null
    property var host: null
    readonly property bool worn: !!Badge.live && !!root.project && Badge.live.id === root.project.projectId

    kind: root.worn ? "line" : "gold"
    glyph: root.worn ? "check" : "style"
    text: root.worn ? I18n.tr("On your card") : I18n.tr("Use on my card")
    enabled: !!root.project && root.project.projectId !== ""

    function put(id, said) {
        root.busy = true;
        Changes.run(["ryoku-hub", "studio"].concat(id === "" ? ["unwear"] : ["wear", id]), function (ok, out, err) {
            root.busy = false;
            Badge.readLive();
            if (ok)
                said();
            else
                root.project.error = root.project.explain(I18n.tr("Your card could not be changed."), out, err);
        }, { timeout: 15000 });
    }
    onClicked: {
        var before = Badge.live ? Badge.live.id : "";
        if (root.worn) {
            root.put("", () => root.host.say(I18n.tr("Your card is back to how it was."), I18n.tr("Undo"), () => root.put(before, () => {})));
            return;
        }
        root.project.flush(ok => {
            if (ok)
                root.put(root.project.projectId, () => root.host.say(I18n.tr("On your card. Changes here show on it at once."),
                    I18n.tr("Undo"), () => root.put(before, () => {})));
        });
    }
}
