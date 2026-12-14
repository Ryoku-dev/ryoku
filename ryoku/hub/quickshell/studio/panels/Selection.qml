import QtQuick
import Ryoku.Ui.Singletons

// the chosen layers as the inspector edits them: what they have in common, and changes made to
// all of them. A key keeps the steps of one drag together as one Undo step
QtObject {
    id: root
    property var project: null

    readonly property var layers: root.project && root.project.data
        ? root.project.selected.map(id => root.project.layer(id)).filter(l => !!l) : []
    readonly property var ids: root.layers.map(l => l.id)
    readonly property var first: root.layers.length > 0 ? root.layers[0] : null
    readonly property bool one: root.layers.length === 1
    readonly property bool locked: root.layers.some(l => l.locked)
    readonly property var inks: root.project && root.project.data ? root.project.data.card.palette : ({})
    readonly property var swatches: [
        { label: I18n.tr("Ink"), color: root.inks.ink },
        { label: I18n.tr("Accent"), color: root.inks.accent },
        { label: I18n.tr("Plate"), color: root.inks.plate },
        { label: I18n.tr("Rim"), color: root.inks.rim }
    ].filter(s => !!s.color)
    property int serial: 0

    function all(kinds) {
        return root.layers.length > 0 && root.layers.every(l => kinds.indexOf(l.kind) >= 0);
    }
    // the value every chosen layer shares, or undefined when they differ
    function common(read) {
        if (!root.first)
            return undefined;
        var value = JSON.stringify(read(root.first));
        return root.layers.every(l => JSON.stringify(read(l)) === value) ? read(root.first) : undefined;
    }
    function set(patch, key) {
        root.project.updateMany(root.ids, patch, key || "");
    }
    // a patch that differs per layer
    function setEach(patchOf, key) {
        var k = key || "each-" + (++root.serial);
        root.layers.forEach(l => root.project.update(l.id, patchOf(l), k));
    }
}
