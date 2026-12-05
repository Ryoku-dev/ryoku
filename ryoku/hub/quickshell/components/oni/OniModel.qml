pragma ComponentBehavior: Bound

import QtQuick
import Quickshell.Io
import Lithic
import Ryoku.Ui.Singletons
import "../../Singletons"

// The default model for quick Alt+Space asks, chosen per selected harness from
// that harness's real catalog (ACP for ACP harnesses, its model command
// otherwise). Oni no longer ships model lists; they come from the harness.
Column {
    id: root

    width: parent ? parent.width : 0
    spacing: LithicTokens.space.s2

    readonly property string harness: String(Settings.get("oni.harness") || "")
    readonly property string current: String(Settings.get("oni.model") || "")
    property var models: []
    property string filter: ""
    property bool busy: false
    property bool loaded: false
    property string error: ""
    property string picking: ""

    readonly property var shown: {
        const text = root.filter.trim().toLowerCase();
        if (text.length === 0)
            return root.models.slice(0, 120);
        const out = [];
        for (var i = 0; i < root.models.length && out.length < 120; i++) {
            const m = root.models[i];
            const name = String(m.name || m.id || "").toLowerCase();
            const prov = String(m.provider || "").toLowerCase();
            if (name.indexOf(text) >= 0 || prov.indexOf(text) >= 0)
                out.push(m);
        }
        return out;
    }

    function load() {
        if (root.busy || root.harness.length === 0)
            return;
        root.busy = true;
        proc.running = true;
    }
    function pick(id) {
        if (!Settings.ready)
            return;
        root.picking = id;
        Settings.patch("oni.model", id, function(ok, why) {
            root.picking = "";
            if (!ok)
                root.error = String(why || I18n.tr("Could not save the default model."));
        });
    }

    onHarnessChanged: {
        root.loaded = false;
        root.models = [];
        root.load();
    }

    Process {
        id: proc
        command: ["ryoku-oni", "models", root.harness]
        stdout: StdioCollector { id: out }
        stderr: StdioCollector { id: errs }
        onExited: (code, status) => {
            root.busy = false;
            if (code !== 0) {
                root.error = String(errs.text || "").trim() || I18n.tr("Could not read this harness's models.");
                return;
            }
            try {
                const result = JSON.parse(out.text);
                root.models = Array.isArray(result.options) ? result.options : [];
                root.loaded = true;
                root.error = "";
            } catch (e) {
                root.error = I18n.tr("Oni returned an invalid model list.");
            }
        }
    }

    Component.onCompleted: root.load()

    Label {
        width: parent.width
        text: I18n.tr("Default model for quick Alt+Space asks. The list comes from the selected harness itself.")
        typeRole: "body"
        wrapMode: Text.Wrap
        elide: Text.ElideNone
    }
    Label {
        width: parent.width
        visible: root.error !== ""
        text: root.error
        typeRole: "detail"
        inkRole: "fg2"
        wrapMode: Text.Wrap
        elide: Text.ElideNone
    }
    SettingRow {
        width: parent.width
        title: I18n.tr("Current default")
        detail: root.current.length > 0 ? root.current : I18n.tr("The harness's own default.")
        Plaque {
            small: true
            kind: "line"
            text: I18n.tr("Refresh")
            enabled: !root.busy
            onClicked: root.load()
        }
    }
    Rectangle {
        width: parent.width
        height: 34
        radius: LithicTokens.cut.small
        color: Lithic.alpha(Lithic.fg, 0.04)
        border.color: Lithic.alpha(Lithic.fg, 0.08)
        border.width: LithicTokens.size.hairline
        TextInput {
            anchors.fill: parent
            anchors.leftMargin: LithicTokens.space.s2
            anchors.rightMargin: LithicTokens.space.s2
            verticalAlignment: TextInput.AlignVCenter
            clip: true
            color: Lithic.fg
            selectionColor: Lithic.sel
            selectedTextColor: Lithic.onSel
            font.family: Lithic.font.sans
            font.pixelSize: 13
            renderType: Text.NativeRendering
            onTextChanged: root.filter = text
            Text {
                anchors.fill: parent
                verticalAlignment: Text.AlignVCenter
                visible: parent.text.length === 0
                text: I18n.tr("Filter models…")
                color: Lithic.fg3
                font: parent.font
                renderType: Text.NativeRendering
            }
        }
    }
    ListView {
        width: parent.width
        height: 260
        visible: root.loaded
        model: root.shown
        clip: true
        spacing: 2
        delegate: Item {
            id: row
            required property var modelData
            width: ListView.view ? ListView.view.width : root.width
            height: 34

            readonly property string id: String(modelData.id || modelData.name || "")
            readonly property bool isCurrent: row.id === root.current

            Rectangle {
                anchors.fill: parent
                radius: LithicTokens.cut.small
                color: row.isCurrent ? Lithic.alpha(Lithic.sel, 0.12) : rowHover.hovered ? Lithic.alpha(Lithic.fg, 0.04) : "transparent"
            }
            Text {
                anchors.left: parent.left
                anchors.leftMargin: LithicTokens.space.s2
                anchors.right: selectBox.left
                anchors.rightMargin: LithicTokens.space.s2
                anchors.verticalCenter: parent.verticalCenter
                elide: Text.ElideRight
                text: (row.isCurrent ? "✓ " : "") + String(modelData.name || modelData.id || "") + (String(modelData.provider || "").length > 0 ? "  ·  " + String(modelData.provider) : "")
                color: row.isCurrent ? Lithic.fg : Lithic.fg2
                font.family: Lithic.font.sans
                font.pixelSize: 13
                renderType: Text.NativeRendering
            }
            Item {
                id: selectBox
                anchors.right: parent.right
                anchors.rightMargin: LithicTokens.space.s2
                anchors.verticalCenter: parent.verticalCenter
                width: selectPlate.implicitWidth
                height: parent.height
                Plaque {
                    id: selectPlate
                    anchors.verticalCenter: parent.verticalCenter
                    small: true
                    kind: "line"
                    text: row.isCurrent ? I18n.tr("Default") : I18n.tr("Use")
                    enabled: !row.isCurrent && root.picking.length === 0
                    onClicked: root.pick(row.id)
                }
            }
            MouseArea {
                id: rowHover
                anchors.fill: parent
                hoverEnabled: true
                acceptedButtons: Qt.NoButton
            }
        }
    }
}
