pragma ComponentBehavior: Bound

import QtQuick
import QtQuick.Effects
import Lithic
import Ryoku.Ui.Singletons
import "../../Singletons"
import "../../components"
import "../editor/Studio.js" as Studio
import "PlaneNames.js" as PlaneNames

// the card's layers, front first, under the plane each one lives on. A press selects (the
// whole group for a grouped layer), Ctrl adds or takes away one, Shift takes a run; dragging
// a row restacks it, onto another plane too. Double-click or F2 renames
Item {
    id: root

    property var project: null
    property var library: null
    property var canvas: null
    property Item overlayParent: null

    // front of the card to the back, then the badge's own mark
    readonly property var planes: Studio.planes.filter(p => p !== "emblem").reverse().concat(["emblem"])
        .map(p => ({ id: p, label: PlaneNames.label(p, I18n.tr), hint: PlaneNames.hint(p, I18n.tr) }))
    readonly property var layers: root.project && root.project.data ? root.project.data.layers : []
    readonly property var selected: root.project ? root.project.selected : []
    // headers and layers as the list shows them: { header, plane, label, hint, count, layer }
    readonly property var rows: {
        var out = [];
        root.planes.forEach(p => {
            var mine = root.layers.filter(l => l.plane === p.id).reverse();
            if (mine.length === 0)
                return;
            out.push({ header: true, plane: p.id, label: p.label, hint: p.hint, count: mine.length, layer: null });
            mine.forEach(l => out.push({ header: false, plane: p.id, label: "", hint: "", count: 0, layer: l }));
        });
        return out;
    }
    readonly property var order: root.rows.filter(r => !r.header).map(r => r.layer.id)
    readonly property bool grouped: root.selected.some(id => {
        var l = root.project.layer(id);
        return !!l && l.group !== "";
    })

    property string anchorId: ""
    property string renaming: ""
    property string dragId: ""
    // where a dragged row would land: { plane, layerId ("" = the plane's front), above, y }
    property var target: null

    function pick(id, modifiers) {
        var layer = root.project.layer(id);
        if (!layer)
            return;
        if (modifiers & Qt.ShiftModifier && root.anchorId !== "") {
            var a = root.order.indexOf(root.anchorId), b = root.order.indexOf(id);
            var run = root.order.slice(Math.min(a, b), Math.max(a, b) + 1);
            root.project.select(modifiers & Qt.ControlModifier ? root.selected.concat(run.filter(r => root.selected.indexOf(r) < 0)) : run);
            return;
        }
        root.anchorId = id;
        if (modifiers & Qt.ControlModifier) {
            root.project.select(root.selected.indexOf(id) >= 0 ? root.selected.filter(s => s !== id) : root.selected.concat([id]));
            return;
        }
        root.project.select(layer.group !== "" ? root.layers.filter(l => l.group === layer.group).map(l => l.id) : [id]);
    }
    function step(delta, extend) {
        if (root.order.length === 0)
            return;
        var from = root.selected.length > 0 ? root.order.indexOf(root.selected[root.selected.length - 1]) : -1;
        var next = root.order[Math.max(0, Math.min(root.order.length - 1, from < 0 ? 0 : from + delta))];
        if (extend)
            root.pick(next, Qt.ShiftModifier);
        else {
            root.anchorId = next;
            root.project.select([next]);
        }
        list.positionViewAtIndex(root.rows.findIndex(r => !r.header && r.layer.id === next), ListView.Contain);
    }
    function rename(id, name) {
        root.renaming = "";
        var clean = name.trim().slice(0, Studio.LIMITS.name);
        var layer = root.project.layer(id);
        if (layer && clean !== "" && clean !== layer.name)
            root.project.update(id, { name: clean }, "");
    }

    // the row under a point of the list's content, and which side of it
    function aim(y) {
        var index = list.indexAt(1, y);
        var item = index >= 0 ? list.itemAtIndex(index) : null;
        if (!item)
            return null;
        var row = root.rows[index];
        if (row.header)
            return { plane: row.plane, layerId: "", above: false, y: item.y + item.height };
        var above = y < item.y + item.height / 2;
        return { plane: row.plane, layerId: row.layer.id, above: above, y: above ? item.y : item.y + item.height };
    }
    // above a layer is in front of it, so after it in the bottom-first list
    function drop(id, aimed) {
        var layer = root.project.layer(id);
        if (!layer || !aimed || aimed.layerId === id)
            return;
        var rest = root.layers.filter(l => l.id !== id);
        var to;
        if (aimed.layerId !== "") {
            var at = rest.findIndex(l => l.id === aimed.layerId);
            to = aimed.above ? at + 1 : at;
        } else {
            var last = -1;
            rest.forEach((l, i) => { if (l.plane === aimed.plane) last = i; });
            to = last >= 0 ? last + 1 : rest.length;
        }
        if (layer.plane !== aimed.plane)
            root.project.update(id, { plane: aimed.plane }, "");
        if (root.layers.findIndex(l => l.id === id) !== to)
            root.project.move(id, to);
    }

    Picker {
        id: focus
        width: parent.width
        overlayParent: root.overlayParent
        readonly property var names: [""].concat(root.planes.map(p => p.id))
        options: [I18n.tr("Whole card")].concat(root.planes.map(p => p.label))
        Accessible.name: I18n.tr("Show on the canvas")
        Binding on currentIndex {
            value: root.canvas ? Math.max(0, focus.names.indexOf(root.canvas.focusPlane)) : 0
        }
        onActivated: index => root.canvas.focusPlane = focus.names[index]
    }
    Empty {
        anchors.centerIn: list
        width: Math.min(list.width, 280)
        visible: root.layers.length === 0
        glyph: "layers"
        title: I18n.tr("Nothing on the card yet")
        body: I18n.tr("Everything you add shows up here, front first.")
    }
    ListView {
        id: list
        anchors.top: focus.bottom
        anchors.topMargin: LithicTokens.space.s2
        anchors.bottom: tools.top
        anchors.bottomMargin: LithicTokens.space.s2
        width: parent.width - LithicTokens.space.s3
        model: root.rows
        clip: true
        reuseItems: true
        boundsBehavior: Flickable.StopAtBounds
        activeFocusOnTab: true
        keyNavigationEnabled: false
        Accessible.role: Accessible.List
        Accessible.name: I18n.tr("Layers")

        Keys.onUpPressed: event => root.step(-1, event.modifiers & Qt.ShiftModifier)
        Keys.onDownPressed: event => root.step(1, event.modifiers & Qt.ShiftModifier)
        Keys.onDeletePressed: if (root.selected.length > 0) root.project.remove(root.selected)
        Keys.onPressed: event => {
            var ctrl = event.modifiers & Qt.ControlModifier;
            if (event.key === Qt.Key_Backspace && root.selected.length > 0)
                root.project.remove(root.selected);
            else if (event.key === Qt.Key_F2 && root.selected.length === 1)
                root.renaming = root.selected[0];
            else if (ctrl && event.key === Qt.Key_D && root.selected.length > 0)
                root.project.duplicate(root.selected);
            else if (ctrl && event.key === Qt.Key_G && event.modifiers & Qt.ShiftModifier && root.grouped)
                root.project.ungroup(root.selected);
            else if (ctrl && event.key === Qt.Key_G && root.selected.length > 1)
                root.project.group(root.selected);
            else if (ctrl && event.key === Qt.Key_A)
                root.project.select(root.order);
            else
                return;
            event.accepted = true;
        }

        delegate: Item {
            id: row
            required property var modelData
            required property int index
            readonly property var spec: row.modelData.layer
            readonly property bool chosen: !!row.spec && root.selected.indexOf(row.spec.id) >= 0
            width: list.width
            height: row.modelData.header ? (row.modelData.hint !== "" ? 34 + hintLabel.implicitHeight : 34) : 44

            // a plane's name and count
            Item {
                visible: row.modelData.header
                anchors.fill: parent
                Column {
                    x: LithicTokens.space.s2
                    width: parent.width - x - countLabel.width - LithicTokens.space.s4
                    anchors.bottom: parent.bottom
                    anchors.bottomMargin: LithicTokens.space.s1
                    Label {
                        width: parent.width
                        text: row.modelData.label
                        typeRole: "group"
                        inkRole: "fg3"
                    }
                    Label {
                        id: hintLabel
                        width: parent.width
                        visible: row.modelData.hint !== ""
                        text: row.modelData.hint
                        typeRole: "caption"
                        inkRole: "fg3"
                        wrapMode: Text.Wrap
                        elide: Text.ElideNone
                    }
                }
                Label {
                    id: countLabel
                    anchors.right: parent.right
                    anchors.rightMargin: LithicTokens.space.s2
                    anchors.bottom: parent.bottom
                    anchors.bottomMargin: LithicTokens.space.s1
                    text: row.modelData.count
                    typeRole: "caption"
                    inkRole: "fg3"
                    numeric: true
                }
            }

            Item {
                visible: !row.modelData.header
                anchors.fill: parent
                Accessible.role: Accessible.ListItem
                Accessible.name: row.spec ? row.spec.name : ""
                Accessible.selected: row.chosen

                CutRect {
                    anchors.fill: parent
                    cut: Tone.rowCut
                    fill: row.chosen ? Tone.select : press.pressed ? Tone.press : press.containsMouse ? Tone.hover : "transparent"
                    opacity: root.dragId !== "" && row.spec && root.dragId === row.spec.id ? 0.5 : 1
                }
                MouseArea {
                    id: press
                    anchors.fill: parent
                    hoverEnabled: true
                    preventStealing: true
                    property real startY: 0
                    cursorShape: root.dragId !== "" ? Qt.ClosedHandCursor : Qt.ArrowCursor
                    onPressed: m => {
                        press.startY = m.y;
                        list.forceActiveFocus();
                    }
                    onPositionChanged: m => {
                        if (!press.pressed || !row.spec || row.spec.locked)
                            return;
                        if (root.dragId === "" && Math.abs(m.y - press.startY) > 6)
                            root.dragId = row.spec.id;
                        if (root.dragId !== "") {
                            var p = press.mapToItem(list.contentItem, m.x, m.y);
                            root.target = root.aim(p.y);
                            edge.pointerY = press.mapToItem(list, m.x, m.y).y;
                        }
                    }
                    onReleased: m => {
                        if (root.dragId !== "") {
                            var id = root.dragId;
                            var aimed = root.target;
                            root.dragId = "";
                            root.target = null;
                            root.drop(id, aimed);
                        } else if (row.spec) {
                            root.pick(row.spec.id, m.modifiers);
                        }
                    }
                    onCanceled: {
                        root.dragId = "";
                        root.target = null;
                    }
                    onDoubleClicked: if (row.spec) root.renaming = row.spec.id
                }

                Thumb {
                    id: thumb
                    x: LithicTokens.space.s2 + (row.spec && row.spec.group !== "" ? LithicTokens.space.s3 : 0)
                    anchors.verticalCenter: parent.verticalCenter
                    spec: row.spec
                    project: root.project
                    library: root.library
                }
                Label {
                    id: nameLabel
                    visible: !!row.spec && root.renaming !== row.spec.id
                    anchors.left: thumb.right
                    anchors.leftMargin: LithicTokens.space.s2
                    anchors.right: marks.left
                    anchors.rightMargin: LithicTokens.space.s2
                    anchors.verticalCenter: parent.verticalCenter
                    text: row.spec ? row.spec.name : ""
                    typeRole: "label"
                    ink: row.chosen ? Tone.selectInk : row.spec && row.spec.visible ? Lithic.fg : Lithic.fg3
                    textFormat: Text.PlainText
                    elide: Text.ElideRight
                }
                TextField {
                    id: nameField
                    visible: !!row.spec && root.renaming === row.spec.id
                    anchors.left: nameLabel.left
                    anchors.right: nameLabel.right
                    anchors.verticalCenter: parent.verticalCenter
                    maximumLength: Studio.LIMITS.name
                    Accessible.name: I18n.tr("Layer name")
                    onVisibleChanged: if (visible) {
                        text = row.spec.name;
                        forceActiveFocus();
                        selectAll();
                    }
                    onEditingFinished: if (visible) root.rename(row.spec.id, text)
                    Keys.onEscapePressed: {
                        root.renaming = "";
                        list.forceActiveFocus();
                    }
                }
                Row {
                    id: marks
                    anchors.right: parent.right
                    anchors.rightMargin: LithicTokens.space.s1
                    anchors.verticalCenter: parent.verticalCenter
                    Glyph {
                        anchors.verticalCenter: parent.verticalCenter
                        visible: !!row.spec && (row.spec.motion || []).length > 0
                        name: "animation"
                        size: 16
                        ink: Lithic.fg3
                    }
                    IconButton {
                        glyph: row.spec && row.spec.visible ? "visibility" : "visibility_off"
                        accessibleName: row.spec && row.spec.visible ? I18n.tr("Hide %1").replace("%1", row.spec.name)
                            : I18n.tr("Show %1").replace("%1", row.spec ? row.spec.name : "")
                        onClicked: root.project.update(row.spec.id, { visible: !row.spec.visible }, "")
                    }
                    IconButton {
                        glyph: row.spec && row.spec.locked ? "lock" : "lock_open"
                        accessibleName: row.spec && row.spec.locked ? I18n.tr("Unlock %1").replace("%1", row.spec.name)
                            : I18n.tr("Lock %1").replace("%1", row.spec ? row.spec.name : "")
                        onClicked: root.project.update(row.spec.id, { locked: !row.spec.locked }, "")
                    }
                }
            }
        }

        // where the dragged row will land
        Rectangle {
            parent: list.contentItem
            visible: root.dragId !== "" && root.target !== null
            y: root.target ? root.target.y - height / 2 : 0
            width: list.width
            height: 2
            color: Lithic.sel
        }
    }
    ScrollRail {
        flickable: list
        anchors.top: list.top
        anchors.bottom: list.bottom
        anchors.right: parent.right
    }

    // a held drag near either end of the list keeps scrolling it
    Timer {
        id: edge
        property real pointerY: 0
        readonly property real zone: 28
        interval: 16
        repeat: true
        running: root.dragId !== "" && (edge.pointerY < edge.zone || edge.pointerY > list.height - edge.zone)
        onTriggered: {
            var speed = edge.pointerY < edge.zone ? -8 : 8;
            list.contentY = Math.max(0, Math.min(list.contentHeight - list.height, list.contentY + speed));
        }
    }

    Row {
        id: tools
        anchors.bottom: parent.bottom
        spacing: LithicTokens.space.s1
        IconButton {
            glyph: "join"
            accessibleName: I18n.tr("Group the chosen layers")
            enabled: root.selected.length > 1
            opacity: enabled ? 1 : Lithic.disabledOpacity
            onClicked: root.project.group(root.selected)
        }
        IconButton {
            glyph: "call_split"
            accessibleName: I18n.tr("Ungroup")
            enabled: root.grouped
            opacity: enabled ? 1 : Lithic.disabledOpacity
            onClicked: root.project.ungroup(root.selected)
        }
        IconButton {
            glyph: "content_copy"
            accessibleName: I18n.tr("Duplicate")
            enabled: root.selected.length > 0
            opacity: enabled ? 1 : Lithic.disabledOpacity
            onClicked: root.project.duplicate(root.selected)
        }
        IconButton {
            glyph: "delete"
            accessibleName: I18n.tr("Delete")
            enabled: root.selected.length > 0
            opacity: enabled ? 1 : Lithic.disabledOpacity
            onClicked: root.project.remove(root.selected)
        }
    }

    // a layer as it looks, its own colours kept, on the field
    component Thumb: CutRect {
        id: thumbRoot
        property var spec: null
        property var project: null
        property var library: null
        readonly property bool art: !!thumbRoot.spec && ["shape", "icon", "image"].indexOf(thumbRoot.spec.kind) >= 0
        readonly property bool tinted: !!thumbRoot.spec && (thumbRoot.spec.kind !== "image" || thumbRoot.spec.color !== "")
        width: 32
        height: 32
        cut: LithicTokens.cut.token
        fill: Lithic.field
        strokeColor: Lithic.vein
        strokeWidth: Lithic.style.size.hairline
        Image {
            id: thumbArt
            anchors.fill: parent
            anchors.margins: LithicTokens.space.s1
            visible: thumbRoot.art && !thumbRoot.tinted
            source: !thumbRoot.art ? "" : thumbRoot.spec.kind === "image" ? thumbRoot.project.assetUrl(thumbRoot.spec.src) : thumbRoot.library.url(thumbRoot.spec.src)
            sourceSize.width: 64
            sourceSize.height: 64
            fillMode: Image.PreserveAspectFit
            asynchronous: true
            mirror: !!thumbRoot.spec && thumbRoot.spec.flipX
            mirrorVertically: !!thumbRoot.spec && thumbRoot.spec.flipY
        }
        MultiEffect {
            anchors.fill: thumbArt
            visible: thumbRoot.art && thumbRoot.tinted
            source: thumbArt
            colorization: 1
            colorizationColor: thumbRoot.spec && thumbRoot.spec.color !== "" ? thumbRoot.spec.color : Lithic.fg
            opacity: thumbRoot.spec ? Math.max(0.3, thumbRoot.spec.opacity) : 1
        }
        Glyph {
            anchors.centerIn: parent
            visible: !!thumbRoot.spec && (thumbRoot.spec.kind === "path" || thumbRoot.spec.kind === "qml")
            name: thumbRoot.spec && thumbRoot.spec.kind === "qml" ? "code" : "draw"
            size: 18
            ink: thumbRoot.spec && thumbRoot.spec.color !== "" ? thumbRoot.spec.color : Lithic.fg
        }
        Label {
            anchors.centerIn: parent
            visible: !!thumbRoot.spec && thumbRoot.spec.kind === "text"
            text: "Aa"
            typeRole: "label"
            ink: thumbRoot.spec && thumbRoot.spec.color !== "" ? thumbRoot.spec.color : Lithic.fg
        }
    }
}
