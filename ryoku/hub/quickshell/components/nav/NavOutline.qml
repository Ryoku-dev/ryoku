import QtQuick
import QtQuick.Templates as T
import Lithic
import "../../Singletons"

// the open page's sections, hung under its line like a file's symbols: the one being read is
// marked as the page scrolls, and choosing one brings it to the top of the page
Item {
    id: root

    required property var hub
    required property var tree
    property bool shown: false
    property bool animate: true
    readonly property var sections: root.shown ? root.hub.outline : []
    readonly property int current: root.shown ? root.hub.outlineIndex : -1
    readonly property real rowHeight: Tone.engraved ? 26 : 32
    readonly property real textStart: Tone.engraved ? 55 : Tone.navText + 12

    width: parent ? parent.width : 0
    height: root.shown && root.sections.length >= 2 ? list.implicitHeight + 4 : 0
    clip: true
    visible: height > 0
    Behavior on height {
        enabled: root.animate
        NumberAnimation { duration: Tone.unfold; easing.type: Tone.ease; easing.bezierCurve: Lithic.curveMove }
    }

    // the thread the sections hang on, from under the page's mark to the last of them; every
    // part is placed by anchors, so a right-to-left language mirrors it
    Rectangle {
        visible: Tone.engraved
        anchors.left: parent.left
        anchors.leftMargin: 36
        y: 0
        width: 1
        height: Math.max(0, list.implicitHeight - root.rowHeight / 2)
        color: Tone.guide
    }

    Column {
        id: list
        width: parent.width

        Repeater {
            model: root.sections
            delegate: T.AbstractButton {
                id: line
                required property string modelData
                required property int index
                readonly property bool here: line.index === root.current
                width: list.width
                height: Math.max(root.rowHeight, title.implicitHeight + 10)
                hoverEnabled: true
                focusPolicy: Qt.TabFocus
                Accessible.role: Accessible.Button
                Accessible.name: line.modelData
                onClicked: root.hub.chooseSection(line.index)
                Keys.onReturnPressed: line.clicked()
                Keys.onEnterPressed: line.clicked()
                Keys.onUpPressed: root.tree.step(line, -1)
                Keys.onDownPressed: root.tree.step(line, 1)

                background: Item {
                    CutRect {
                        anchors.fill: parent
                        anchors.leftMargin: Tone.engraved ? 46 : Tone.navText - 4
                        anchors.rightMargin: Tone.navEdge
                        part: "nav"
                        pressSource: line
                        fill: line.down ? Tone.press : Tone.hover
                        opacity: line.hovered || line.visualFocus ? 1 : 0
                        Behavior on opacity { NumberAnimation { duration: Tone.quick } }
                        FocusRing {
                            anchors.fill: parent
                            keyboardFocusVisible: line.visualFocus
                            part: "nav"
                        }
                    }
                }

                contentItem: Item {
                    Rectangle {
                        id: node
                        visible: Tone.engraved
                        anchors.left: parent.left
                        anchors.leftMargin: 36 - width / 2 + 0.5
                        anchors.verticalCenter: parent.verticalCenter
                        width: line.here ? 7 : 5
                        height: width
                        radius: width / 2
                        color: line.here ? Tone.accent : Tone.side
                        border.width: line.here ? 0 : 1
                        border.color: line.hovered ? Lithic.fg2 : Tone.guide
                        ChiselNumberBehavior on width { mark: true }
                        Behavior on color { ColorAnimation { duration: Tone.quick } }
                    }
                    Label {
                        id: title
                        wrapMode: Text.Wrap
                        maximumLineCount: 2
                        // named, or a Latin title follows its own direction and strays from its dot when mirrored
                        horizontalAlignment: Text.AlignLeft
                        anchors.left: parent.left
                        anchors.leftMargin: root.textStart + (Tone.engraved && line.hovered && !line.here ? 2 : 0)
                        anchors.right: parent.right
                        anchors.rightMargin: Tone.engraved ? 10 : Tone.navEdge + 12
                        anchors.verticalCenter: parent.verticalCenter
                        text: line.modelData
                        typeRole: Tone.engraved ? "caption" : "detail"
                        ink: line.here ? (Tone.engraved ? Lithic.fg : Lithic.goldInk) : line.hovered ? Lithic.fg2 : Tone.engraved ? Lithic.fg3 : Lithic.fg2
                        font.weight: !line.here ? Font.Normal : Tone.engraved ? Font.DemiBold : Font.Medium
                        Behavior on anchors.leftMargin { NumberAnimation { duration: Tone.travel; easing.type: Tone.ease; easing.bezierCurve: Lithic.curveMove } }
                        Behavior on ink { ColorAnimation { duration: Tone.quick } }
                    }
                }
            }
        }
    }
}
