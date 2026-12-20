pragma ComponentBehavior: Bound

import QtQuick
import Lithic
import Ryoku.Ui.Singletons
import "../../components/app-rules"
import "../editor/Morph.js" as Morph
import "../editor/Studio.js" as Studio

// Targets are copied by value. Changing or removing a second drawing never
// breaks the first one's animation, and a layer remains self-contained.
Column {
    id: root
    required property var edit
    property Item overlayParent: null
    readonly property var chosen: edit.first || ({})
    readonly property var motion: chosen.motion || []
    readonly property bool lettering: chosen.kind === "text"
    readonly property string target: (lettering ? chosen.textPath : chosen.pathTo) || ""
    readonly property bool on: lettering ? !!target : motion.some(m => m.preset === "morph")
    readonly property bool full: !lettering && !on && motion.length >= Studio.LIMITS.motions
    readonly property bool single: lettering || Morph.single(chosen.path || "")
    readonly property bool closed: Morph.closed(chosen.path || "")
    readonly property var drawings: edit.project && edit.project.data ? edit.project.data.layers
        .filter(l => l.kind === "path" && l.id !== chosen.id && Morph.single(l.path) && (root.lettering || Morph.closed(l.path) === root.closed))
        .map(l => ({ id: l.id, label: l.name, path: l.path })) : []
    readonly property var shapes: lettering ? [
        { label: I18n.tr("Arch"), path: "M0 1000Q500 -1000 1000 1000" },
        { label: I18n.tr("Bowl"), path: "M0 0Q500 2000 1000 0" },
        { label: I18n.tr("Wave"), path: "M0 500C220 -850 780 1850 1000 500" },
        { label: I18n.tr("Ring"), path: "M500 1000A500 500 0 1 1 500 0A500 500 0 1 1 500 1000Z" }
    ] : closed ? [
        { label: I18n.tr("Circle"), path: "M500 0A500 500 0 1 1 500 1000A500 500 0 1 1 500 0Z" },
        { label: I18n.tr("Star"), path: "M500 0L610 368L1000 368L683 592L802 971L500 742L198 971L317 592L0 368L390 368Z" },
        { label: I18n.tr("Spark"), path: "M500 0Q552 448 1000 500Q552 552 500 1000Q448 552 0 500Q448 448 500 0Z" },
        { label: I18n.tr("Heart"), path: "M500 978C-480 286 265 -266 500 198C735 -266 1480 286 500 978Z" }
    ] : [
        { label: I18n.tr("Wave"), path: "M0 500C220 -850 780 1850 1000 500" },
        { label: I18n.tr("Bolt"), path: "M0 740L450 90L410 580L688 380L660 936L1000 100" },
        { label: I18n.tr("Arc"), path: "M0 1000Q500 -1000 1000 1000" },
        { label: I18n.tr("Line"), path: "M0 500L1000 500" }
    ]
    spacing: LithicTokens.space.s2

    function choosePath(data) {
        root.edit.set(root.lettering ? { textPath: data } : { pathTo: data });
    }

    PartRow {
        width: parent.width
        title: root.lettering ? I18n.tr("Text on a path") : I18n.tr("SVG morph")
        enabled: !root.full && root.single
        on: root.on
        onSwitched: enabled => {
            if (root.lettering) {
                root.choosePath(enabled ? root.shapes[0].path : "");
                return;
            }
            var next = root.motion.filter(m => m.preset !== "morph");
            if (enabled)
                next.push({ preset: "morph", amount: 1, speed: 1, phase: 0 });
            var target = root.chosen.pathTo || root.shapes.find(s => s.path !== root.chosen.path).path;
            root.edit.set({ motion: next, pathTo: target });
        }
        Flow {
            width: parent.width
            spacing: LithicTokens.space.s1
            Repeater {
                model: root.shapes
                delegate: Plaque {
                    required property var modelData
                    small: true
                    kind: root.target === modelData.path ? "on" : "quiet"
                    text: modelData.label
                    onClicked: root.choosePath(modelData.path)
                }
            }
        }
        Plaque {
            id: choose
            width: parent.width
            visible: root.drawings.length > 0
            text: I18n.tr("Copy another drawing")
            kind: "line"
            onClicked: choices.toggle()
            ChooserPopover {
                id: choices
                parent: root.overlayParent
                anchorItem: choose
                opener: choose
                entries: root.drawings
                onChosen: entry => root.choosePath(entry.path)
            }
        }
    }
    Label {
        width: parent.width
        visible: root.on || root.full || !root.single
        text: root.lettering ? I18n.tr("Resize the text box to change the curve. Draw a path to use your own.")
            : !root.single ? I18n.tr("Draw one continuous path to morph it.")
            : root.full ? I18n.tr("Turn off a motion to make room for a morph.")
            : I18n.tr("Press Space to watch. Set the speed and amount under Motion.")
        typeRole: "caption"
        inkRole: "fg3"
        wrapMode: Text.Wrap
        elide: Text.ElideNone
    }
}
