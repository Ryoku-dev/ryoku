pragma ComponentBehavior: Bound
import QtQuick
import Lithic
import shell.modules.desktop.Singletons

// The visualizer and widget inspector share the same HSV editor. A store
// with a separate preview path commits the final value on release.
Item {
    id: pick

    // [{ key, label, fallback }] -- the roles this picker cycles between.
    property var roles: []
    // read(key, fallbackHex) -> "#RRGGBB"; write(key, hex) -> void.
    property var readColor: null
    property var writeColor: null
    property var previewColor: null
    property bool showHexEntry: true

    property int index: 0
    readonly property var role: (pick.roles && pick.roles.length > index) ? pick.roles[index] : null

    property real hh: 0
    property real ss: 1
    property real vv: 1
    readonly property color cur: Qt.hsva(pick.hh, pick.ss, pick.vv, 1)
    readonly property string curHex: pick.hexOf(pick.cur)

    readonly property var presets: [
        pick.hexOf(Theme.accent), "#FFFFFF", "#C8CDD4", "#111318",
        pick.hexOf(Theme.brand), pick.hexOf(Theme.gold), "#7FBBB3"
    ]

    width: parent ? parent.width : 0
    implicitHeight: col.implicitHeight

    function hexOf(c) {
        return "#" + [c.r, c.g, c.b].map(function (x) {
            const s = Math.round(x * 255).toString(16);
            return s.length === 1 ? "0" + s : s;
        }).join("").toUpperCase();
    }
    function seed(c) {
        pick.hh = c.hsvHue < 0 ? 0 : c.hsvHue;
        pick.ss = c.hsvSaturation;
        pick.vv = c.hsvValue;
    }
    function curValue() {
        if (!pick.role || !pick.readColor)
            return pick.presets[0];
        return pick.readColor(pick.role.key, pick.role.fallback);
    }
    function seedFromRole() {
        const v = pick.curValue();
        pick.seed((v && String(v).length > 0) ? Qt.color(v) : Qt.color(pick.presets[0]));
    }
    function put(hex) {
        if (pick.role && pick.writeColor)
            pick.writeColor(pick.role.key, hex);
    }
    function preview() {
        if (pick.previewColor && pick.role)
            pick.previewColor(pick.role.key, pick.curHex);
        else
            pick.put(pick.curHex);
    }
    function selectRole(i) { pick.index = i; pick.seedFromRole(); }

    onRolesChanged: {
        if (pick.index >= pick.roles.length)
            pick.index = 0;
        pick.seedFromRole();
    }
    onVisibleChanged: if (visible) pick.seedFromRole()
    Component.onCompleted: pick.seedFromRole()

    Column {
        id: col
        width: parent.width
        spacing: Theme.s2

        // role swatches: tap to pick which ink the square edits.
        Flow {
            visible: pick.roles.length > 1
            width: parent.width
            spacing: Theme.s2
            Repeater {
                model: pick.roles
                CutRect {
                    id: chip
                    required property var modelData
                    required property int index
                    width: Theme.s5
                    height: Theme.s5
                    cut: Lithic.cut.token
                    readonly property string val: pick.readColor ? String(pick.readColor(chip.modelData.key, chip.modelData.fallback)) : ""
                    fill: chip.val.length > 0 ? chip.val : Lithic.field
                    strokeWidth: pick.index === chip.index ? Lithic.focusWidth : LithicTokens.size.hairline
                    strokeColor: pick.index === chip.index ? Lithic.fg : Lithic.edge
                    MouseArea {
                        anchors.fill: parent
                        cursorShape: Qt.PointingHandCursor
                        onClicked: pick.selectRole(chip.index)
                    }
                }
            }
        }

        Label {
            visible: text.length > 0
            text: pick.role?.label ?? ""
            typeRole: "group"
            inkRole: "fg2"
        }

        // saturation / value square for the current hue.
        Item {
            id: sv
            width: parent.width
            height: 96
            Rectangle { anchors.fill: parent; color: Qt.hsva(pick.hh, 1, 1, 1) }
            Rectangle {
                anchors.fill: parent
                gradient: Gradient {
                    orientation: Gradient.Horizontal
                    GradientStop { position: 0; color: "#ffffff" }
                    GradientStop { position: 1; color: "transparent" }
                }
            }
            Rectangle {
                anchors.fill: parent
                gradient: Gradient {
                    GradientStop { position: 0; color: "transparent" }
                    GradientStop { position: 1; color: "#000000" }
                }
            }
            Rectangle {
                width: 12
                height: 12
                radius: 6
                color: "transparent"
                border.width: 2
                border.color: pick.vv > 0.5 ? "#000000" : "#ffffff"
                x: pick.ss * sv.width - 6
                y: (1 - pick.vv) * sv.height - 6
            }
            MouseArea {
                anchors.fill: parent
                preventStealing: true
                function set(mx, my) {
                    pick.ss = Math.max(0, Math.min(1, mx / width));
                    pick.vv = Math.max(0, Math.min(1, 1 - my / height));
                    pick.preview();
                }
                onPressed: (e) => set(e.x, e.y)
                onPositionChanged: (e) => { if (pressed) set(e.x, e.y); }
                onReleased: if (pick.previewColor) pick.put(pick.curHex)
            }
        }

        // hue rail.
        Item {
            id: hueRail
            width: parent.width
            height: 12
            Rectangle {
                anchors.fill: parent
                gradient: Gradient {
                    orientation: Gradient.Horizontal
                    GradientStop { position: 0.000; color: "#ff0000" }
                    GradientStop { position: 0.167; color: "#ffff00" }
                    GradientStop { position: 0.333; color: "#00ff00" }
                    GradientStop { position: 0.500; color: "#00ffff" }
                    GradientStop { position: 0.667; color: "#0000ff" }
                    GradientStop { position: 0.833; color: "#ff00ff" }
                    GradientStop { position: 1.000; color: "#ff0000" }
                }
            }
            Rectangle {
                width: 4
                height: parent.height + 6
                y: -3
                x: Math.max(0, Math.min(hueRail.width - width, pick.hh * hueRail.width - 2))
                color: "#ffffff"
                border.width: 1
                border.color: "#000000"
            }
            MouseArea {
                anchors.fill: parent
                preventStealing: true
                function set(mx) { pick.hh = Math.max(0, Math.min(1, mx / width)); pick.preview(); }
                onPressed: (e) => set(e.x)
                onPositionChanged: (e) => { if (pressed) set(e.x); }
                onReleased: if (pick.previewColor) pick.put(pick.curHex)
            }
        }

        // hex readout / entry for the current role.
        CutRect {
            visible: pick.showHexEntry
            width: parent.width
            height: Theme.ctlH
            cut: Lithic.cut.small
            fill: Lithic.field
            strokeWidth: hexField.activeFocus ? Lithic.focusWidth : LithicTokens.size.hairline
            strokeColor: hexField.activeFocus ? Lithic.focusColor : Lithic.edge
            TextInput {
                id: hexField
                anchors.fill: parent
                anchors.leftMargin: Theme.s2
                anchors.rightMargin: Theme.s2
                verticalAlignment: TextInput.AlignVCenter
                clip: true
                color: Lithic.fg
                selectionColor: Lithic.sel
                selectedTextColor: Lithic.onSel
                font.family: Lithic.font.mono
                font.pixelSize: Theme.fSmall
                selectByMouse: true
                maximumLength: 7
                text: pick.curHex
                onActiveFocusChanged: if (activeFocus) selectAll()
                function commitText() {
                    let t = text.trim();
                    if (t.length > 0 && t[0] !== "#") t = "#" + t;
                    if (/^#[0-9a-fA-F]{6}$/.test(t)) {
                        pick.seed(Qt.color(t));
                        pick.put(pick.curHex);
                    }
                    text = Qt.binding(function () { return pick.curHex; });
                }
                Keys.onReturnPressed: commitText()
                Keys.onEnterPressed: commitText()
                onEditingFinished: commitText()
            }
        }

        // preset swatches, the wallpaper accent first.
        Flow {
            width: parent.width
            spacing: Theme.s2
            Repeater {
                model: pick.presets
                CutRect {
                    id: sw
                    required property string modelData
                    width: 20
                    height: 20
                    cut: Lithic.cut.token
                    fill: sw.modelData
                    strokeWidth: LithicTokens.size.hairline
                    strokeColor: Lithic.edge
                    MouseArea {
                        anchors.fill: parent
                        cursorShape: Qt.PointingHandCursor
                        onClicked: { pick.seed(Qt.color(sw.modelData)); pick.put(pick.curHex); }
                    }
                }
            }
        }
    }
}
