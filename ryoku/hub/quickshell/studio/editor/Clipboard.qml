import QtQuick
import Quickshell
import Ryoku.Ui.Singletons
import "../../Singletons"
import "../panels/Resources.js" as Resources

// copy and paste on the card: layers of this design or another, a picture from any app, an SVG,
// a file, or plain words, whichever the clipboard holds
QtObject {
    id: root
    property var project: null
    // where a paste lands, "" for the design's own choice
    property string plane: ""
    readonly property string mark: "ryoku-card-layers:"

    function copy() {
        var chosen = root.project.data.layers.filter(l => root.project.selected.indexOf(l.id) >= 0);
        if (chosen.length > 0)
            Quickshell.clipboardText = root.mark + JSON.stringify(chosen);
        return chosen.length > 0;
    }
    function cut() {
        if (root.copy())
            root.project.remove(root.project.selected);
    }
    function paste() {
        var project = root.project;
        if (!project.data)
            return;
        var text = String(Quickshell.clipboardText || "");
        if (text.indexOf(root.mark) === 0) {
            var layers = [];
            try { layers = JSON.parse(text.slice(root.mark.length)); } catch (e) {}
            if (project.pasteLayers(layers) === 0)
                project.error = project.error || I18n.tr("Those layers hold pictures of another design. Add the pictures here first.");
            return;
        }
        var at = { plane: root.plane || project.homePlane() };
        var line = text.trim();
        if (/^(file:\/\/)?\/[^\n]+\.(png|jpe?g|webp|gif|svg|ase|aseprite|qml)$/i.test(line)) {
            project.importFile(line, null, at);
            return;
        }
        if (/<svg[\s>]/i.test(text) || Resources.hasLink(text) || Resources.looksBattlefield(text)) {
            project.paste(text, at.plane, "auto", res => { if (res.ok === false) project.error = res.error; });
            return;
        }
        // a copied picture often comes with text of its own, as from a web page, so it is asked for first
        Changes.run(["sh", "-c", "kind=$(wl-paste -l 2>/dev/null | grep -m1 -E '^image/(png|gif|webp|jpeg)$') || exit 3\n"
            + "file=$(mktemp --suffix=.${kind#image/} \"${XDG_RUNTIME_DIR:-/tmp}/ryoku-card-paste-XXXXXXXX\") || exit 1\n"
            + "wl-paste -t \"$kind\" > \"$file\" && printf %s \"$file\""], function (ok, out) {
            if (ok && out !== "") {
                project.importFile(out, () => Changes.run(["rm", "-f", "--", out]), Object.assign({ name: I18n.tr("Picture") }, at));
                return;
            }
            if (line !== "")
                project.addLayer(Object.assign({ kind: "text", text: line.slice(0, 160) }, at));
        }, { timeout: 10000 });
    }
}
