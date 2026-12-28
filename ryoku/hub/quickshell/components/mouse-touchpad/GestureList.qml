import QtQuick
import Lithic
import Ryoku.Ui.Singletons
import "../../Singletons"
import "gestures.js" as Gestures

// the touchpad gestures: each one is a finger count and a direction that runs one action
Column {
    id: root

    property Item overlayParent: null

    readonly property var gesturesBind: ({ store: "desktop", key: "input.gestures" })
    readonly property var swipeBind: ({ store: "desktop", key: "input.workspaceSwipe" })
    readonly property var gestures: {
        Changes.revision;
        return Gestures.list(Changes.value(root.gesturesBind), Changes.value(root.swipeBind),
            Changes.value({ store: "desktop", key: "input.swipeFingers" }));
    }
    readonly property string error: Changes.error(root.gesturesBind)

    readonly property var directionLabels: ({
        horizontal: I18n.tr("Left and right"), vertical: I18n.tr("Up and down"),
        // not Up and Down, those say a server runs or not in some languages
        left: root.capital(I18n.tr("left")), right: root.capital(I18n.tr("right")),
        up: root.capital(I18n.tr("up")), down: root.capital(I18n.tr("down")),
        swipe: I18n.tr("Any swipe"), pinch: I18n.tr("Pinch"),
        pinchin: I18n.tr("Pinch in"), pinchout: I18n.tr("Pinch out")
    })
    readonly property var actionLabels: ({
        workspace: I18n.tr("Switch workspace"), special: I18n.tr("Special workspace"),
        move: I18n.tr("Move window"), resize: I18n.tr("Resize window"), close: I18n.tr("Close window"),
        float: I18n.tr("Float window"), fullscreen: I18n.tr("Fullscreen window"),
        cursor_zoom: I18n.tr("Cursor zoom"), scroll_move: I18n.tr("Scroll-drag window"),
        volume: I18n.tr("Volume")
    })
    readonly property var modeLabels: ({
        toggle: I18n.tr("Toggle"), float: I18n.tr("Float"), tile: I18n.tr("Tile"),
        fullscreen: I18n.tr("Fullscreen"), maximize: I18n.tr("Maximize"),
        live: I18n.tr("Follow fingers"), mult: I18n.tr("Multiply"),
        up: I18n.tr("Volume up"), down: I18n.tr("Volume down"), both: I18n.tr("Volume up and down"),
        speakers: I18n.tr("Mute speakers"), microphone: I18n.tr("Mute microphone"),
        "speakers+microphone": I18n.tr("Mute speakers and microphone")
    })

    function capital(word) {
        return word.charAt(0).toUpperCase() + word.slice(1);
    }

    function problemText(code) {
        switch (code) {
        case "zoom-level": return I18n.tr("Set a zoom level above 0. A level below 1 zooms out.");
        case "toggle-zoom": return I18n.tr("Toggle needs a zoom level above 1.");
        case "mult-pinch": return I18n.tr("Multiplying a pinch by more than 1 only zooms in. Choose Follow fingers.");
        case "volume-direction": return I18n.tr("Choose Up and down or Pinch to adjust volume in both directions.");
        case "incomplete": return I18n.tr("Pick a direction and an action.");
        case "taken": return I18n.tr("A gesture above already uses this finger count and direction.");
        }
        return "";
    }

    function zoomHint(g) {
        if (g.action !== "cursor_zoom")
            return "";
        if (g.mode === "toggle")
            return I18n.tr("Jumps to the zoom level. The next pinch returns to normal size. Either direction flips it, so a pinch meant to zoom out can zoom in.");
        if (g.mode === "mult")
            return I18n.tr("Multiplies by the zoom level on every pinch. Above 1 only zooms in. Below 1 zooms out, and it cannot go under normal size.");
        return I18n.tr("Spread fingers to zoom in, pinch together to zoom out. It stops at normal size.");
    }

    function titleOf(g) {
        return I18n.tr("%1 fingers, %2").arg(Gestures.fingers(g)).arg(root.directionLabels[g.direction] || I18n.tr("no direction yet"));
    }

    function detailOf(g) {
        var what = root.actionLabels[g.action] || I18n.tr("No action yet");
        if (g.mode && root.modeLabels[g.mode])
            what = I18n.tr("%1, %2").arg(what).arg(root.modeLabels[g.mode]);
        return g.enabled ? what : I18n.tr("%1 (off)").arg(what);
    }

    // the old swipe switch goes off with the first edit, or an empty list would bring its swipe back
    function save(next, label) {
        if (Changes.value(root.swipeBind) === true)
            Changes.set(root.swipeBind, false, I18n.tr("Swipe between workspaces"), "mouse-touchpad");
        Changes.set(root.gesturesBind, next, label, "mouse-touchpad");
    }

    width: parent ? parent.width : 0
    spacing: LithicTokens.space.s1

    ListEditor {
        id: gestureList
        width: parent.width
        model: root.gestures
        accessibleName: I18n.tr("Touchpad gestures")
        addText: I18n.tr("Add a gesture")
        doneText: I18n.tr("Save")
        emptyText: I18n.tr("No gestures. Add one to close, float, fullscreen or zoom with your fingers.")
        titleOf: item => root.titleOf(item)
        detailOf: item => root.detailOf(item)
        editor: gestureEditor
        onAdded: item => root.save(root.gestures.concat([item]), I18n.tr("Touchpad gesture added"))
        onEdited: (index, item) => {
            var next = root.gestures.slice();
            next[index] = item;
            root.save(next, I18n.tr("Touchpad gesture"));
        }
        onRemoved: index => {
            var next = root.gestures.slice();
            next.splice(index, 1);
            root.save(next, I18n.tr("Touchpad gesture removed"));
        }
    }

    Row {
        width: parent.width
        visible: root.error.length > 0
        spacing: LithicTokens.space.s3
        Label {
            anchors.verticalCenter: parent.verticalCenter
            width: Math.min(implicitWidth, parent.width - retry.width - parent.spacing)
            text: I18n.tr(root.error)
            typeRole: "detail"
            ink: Lithic.jasper
            wrapMode: Text.Wrap
            elide: Text.ElideNone
        }
        Plaque {
            id: retry
            anchors.verticalCenter: parent.verticalCenter
            kind: "quiet"
            small: true
            glyph: "refresh"
            text: I18n.tr("Retry")
            onClicked: Changes.retry(root.gesturesBind)
        }
    }

    Component {
        id: gestureEditor
        Column {
            id: ed

            property var item
            property var draft: Gestures.blank()
            readonly property int at: gestureList.editingIndex
            readonly property string problem: Gestures.problem(ed.draft, root.gestures.slice(0, ed.at))
            readonly property bool valid: ed.problem === ""
            readonly property var modes: Gestures.modes[ed.draft.action] || []
            function value() {
                return Object.assign({}, ed.draft);
            }
            function edit(updates) {
                ed.draft = Gestures.changed(ed.draft, updates);
            }

            Component.onCompleted: {
                ed.draft = Object.assign(Gestures.blank(), ed.item || {});
                if (ed.draft.action === "mute")
                    ed.edit({ action: "volume", mode: "speakers" });
                if (ed.draft.action === "volume" && !ed.draft.mode)
                    ed.edit({ mode: "both" });
                nameField.text = String(ed.draft.workspaceName || "");
                zoomField.text = String(ed.draft.zoomLevel || "");
            }

            width: parent ? parent.width : 0
            spacing: 0

            SettingRow {
                width: parent.width
                first: true
                plane: Lithic.field
                title: I18n.tr("On")
                activatable: true
                onActivated: ed.edit({ enabled: ed.draft.enabled !== true })
                Toggle {
                    checked: ed.draft.enabled === true
                    Accessible.name: I18n.tr("On")
                    onToggled: ed.edit({ enabled: checked })
                }
            }
            SettingRow {
                width: parent.width
                plane: Lithic.field
                title: I18n.tr("Fingers")
                Segmented {
                    model: [I18n.tr("3 fingers"), I18n.tr("4 fingers")]
                    currentIndex: Gestures.fingers(ed.draft) === 4 ? 1 : 0
                    accessibleName: I18n.tr("Fingers")
                    onActivated: index => ed.edit({ fingers: index === 1 ? 4 : 3 })
                }
            }
            SettingRow {
                width: parent.width
                plane: Lithic.field
                title: I18n.tr("Direction")
                Picker {
                    width: Math.min(Math.max(implicitWidth, 220), Lithic.style.size.settingsControlMax)
                    options: Gestures.directions.map(d => root.directionLabels[d])
                    currentIndex: Gestures.directions.indexOf(ed.draft.direction)
                    overlayParent: root.overlayParent
                    Accessible.name: I18n.tr("Direction")
                    onActivated: index => ed.edit({ direction: Gestures.directions[index] })
                }
            }
            SettingRow {
                width: parent.width
                plane: Lithic.field
                title: I18n.tr("Action")
                Picker {
                    width: Math.min(Math.max(implicitWidth, 220), Lithic.style.size.settingsControlMax)
                    options: Gestures.actions.map(a => root.actionLabels[a])
                    currentIndex: Gestures.actions.indexOf(ed.draft.action)
                    overlayParent: root.overlayParent
                    Accessible.name: I18n.tr("Action")
                    onActivated: index => ed.edit({ action: Gestures.actions[index] })
                }
            }
            SettingRow {
                width: parent.width
                visible: ed.draft.action === "volume"
                plane: Lithic.field
                title: I18n.tr("Volume control")
                Picker {
                    width: Math.min(Math.max(implicitWidth, 220), Lithic.style.size.settingsControlMax)
                    options: ed.modes.map(m => root.modeLabels[m])
                    currentIndex: ed.modes.indexOf(ed.draft.mode)
                    overlayParent: root.overlayParent
                    Accessible.name: I18n.tr("Volume control")
                    onActivated: index => ed.edit({ mode: ed.modes[index] })
                }
            }
            SettingRow {
                width: parent.width
                visible: ed.modes.length > 0 && ed.draft.action !== "volume"
                plane: Lithic.field
                title: I18n.tr("Mode")
                Segmented {
                    model: ed.modes.map(m => root.modeLabels[m])
                    currentIndex: Math.max(0, ed.modes.indexOf(ed.draft.mode))
                    accessibleName: I18n.tr("Mode")
                    onActivated: index => ed.edit({ mode: ed.modes[index] })
                }
            }
            SettingRow {
                width: parent.width
                visible: ed.draft.action === "special"
                plane: Lithic.field
                title: I18n.tr("Special workspace")
                TextField {
                    id: nameField
                    width: 200
                    mono: true
                    placeholderText: "scratch"
                    Accessible.name: I18n.tr("Special workspace")
                    onTextEdited: ed.edit({ workspaceName: text.trim() })
                }
            }
            SettingRow {
                width: parent.width
                visible: ed.draft.action === "cursor_zoom" && ed.draft.mode !== "live"
                plane: Lithic.field
                title: I18n.tr("Zoom level")
                detail: I18n.tr("Above 1 zooms in. Below 1 zooms out.")
                TextField {
                    id: zoomField
                    width: 120
                    mono: true
                    placeholderText: "1.5"
                    Accessible.name: I18n.tr("Zoom level")
                    onTextEdited: ed.edit({ zoomLevel: text.trim() })
                }
            }

            Repeater {
                model: [
                    { text: Gestures.sharesAxis(ed.draft, root.gestures) ? I18n.tr("A 3-finger and a 4-finger gesture share this direction. The touchpad locks onto the first count it sees, so a 4-finger swipe that starts at 3 fingers runs the 3-finger gesture.") : "", warn: false },
                    { text: root.zoomHint(ed.draft), warn: false },
                    { text: root.problemText(ed.problem), warn: true }
                ].filter(n => n.text !== "")
                delegate: Label {
                    required property var modelData
                    width: ed.width
                    topPadding: LithicTokens.space.s2
                    text: modelData.text
                    typeRole: "detail"
                    ink: modelData.warn ? Lithic.jasper : Lithic.fg2
                    wrapMode: Text.Wrap
                    elide: Text.ElideNone
                }
            }
        }
    }
}
