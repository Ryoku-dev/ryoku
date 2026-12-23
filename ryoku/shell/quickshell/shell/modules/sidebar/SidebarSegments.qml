pragma ComponentBehavior: Bound

import QtQuick
import QtQuick.Controls as QQC
import Lithic
import Ryoku.Ui.Singletons
import shell.services
import "../ask/look"

Item {
    id: root

    property real s: 1
    property var options: []
    property var labels: ({})
    property var glyphs: ({})
    property string current: ""
    property string accessibleName: ""
    signal chose(string key)

    readonly property int count: root.options.length
    readonly property int index: root.options.indexOf(root.current)
    readonly property var style: Lithic.style
    readonly property bool joined: root.style.look.segments === "joined"
    readonly property real h: Math.round(root.style.size.segmentHeight * root.s)
    readonly property real gap: Math.round(root.style.size.segmentGap * root.s)
    readonly property real inset: Math.round((QsLook.lithic ? 3 : root.style.size.segmentInset) * root.s)
    readonly property real cell: root.count > 0
        ? (root.width - root.inset * 2 - root.gap * (root.count - 1)) / root.count : 0

    implicitHeight: root.h
    implicitWidth: Math.round(320 * root.s)
    Accessible.role: Accessible.List
    Accessible.name: root.accessibleName

    function label(key) {
        return I18n.tr(root.labels[key] !== undefined ? root.labels[key] : key);
    }
    function step(delta) {
        const next = Math.max(0, Math.min(root.count - 1, root.index + delta));
        if (next !== root.index && next >= 0)
            root.chose(root.options[next]);
    }

    CutRect {
        visible: !root.joined
        anchors.fill: parent
        part: "segmentTrack"
        cut: partCut("segmentTrack", "") * root.s
        fill: Lithic.paint("segmentTrack")
        strokeColor: Lithic.paint("segmentStroke")
        strokeWidth: Math.max(1, Math.round(root.s))
    }
    CutRect {
        visible: !root.joined && root.index >= 0
        x: root.inset + root.index * (root.cell + root.gap)
        y: root.inset
        width: root.cell
        height: root.h - root.inset * 2
        part: "segmentOn"
        cut: partCut("segmentOn", "") * root.s
        fill: Lithic.paint("segmentOn")
        ChiselNumberBehavior on x { duration: root.style.motion.select }
    }

    Row {
        x: root.inset
        y: root.inset
        spacing: root.gap

        Repeater {
            model: root.options

            delegate: QQC.AbstractButton {
                id: segment

                required property string modelData
                required property int index
                readonly property bool chosen: segment.modelData === root.current
                readonly property color ink: Lithic.paint(segment.chosen ? "segmentOnInk" : "segmentInk")

                width: root.cell
                height: root.h - root.inset * 2
                hoverEnabled: true
                focusPolicy: segment.chosen ? Qt.StrongFocus : Qt.NoFocus
                Accessible.role: Accessible.RadioButton
                Accessible.name: root.label(segment.modelData)
                Accessible.checkable: true
                Accessible.checked: segment.chosen
                onClicked: root.chose(segment.modelData)
                Keys.onLeftPressed: root.step(-1)
                Keys.onRightPressed: root.step(1)

                background: CutRect {
                    id: face
                    readonly property real inner: partCut(segment.chosen ? "segmentOn" : segment.down ? "segmentPress" : "segment", "") * root.s
                    readonly property real outer: root.joined ? partCut("segmentTrack", "") * root.s : face.inner
                    part: "segment"
                    cutTopLeft: segment.index === 0 ? face.outer : face.shown
                    cutBottomLeft: cutTopLeft
                    cutTopRight: segment.index === root.count - 1 ? face.outer : face.shown
                    cutBottomRight: cutTopRight
                    property real shown: face.inner
                    ChiselNumberBehavior on shown { mark: true; duration: root.style.motion.select }
                    readonly property color rest: !root.joined ? "transparent" : Lithic.paint(segment.chosen ? "segmentOn" : "segment")
                    fill: segment.chosen && !root.joined ? "transparent" : Lithic.stateFill(face.rest, segment.ink, segment.hovered, segment.down)
                    pressSource: segment
                    pressInk: segment.ink
                    ChiselColorBehavior on fill { duration: segment.hovered ? root.style.motion.hoverIn : root.style.motion.hoverOut }
                }

                contentItem: Item {
                    Row {
                        anchors.centerIn: parent
                        spacing: Math.round(6 * root.s)

                        Symbol {
                            id: mark
                            // the word comes first: the glyph goes when both will not fit
                            visible: name.length > 0 && root.cell > Math.round(96 * root.s)
                                && width + parent.spacing + word.implicitWidth + 8 * root.s <= root.cell
                            anchors.verticalCenter: parent.verticalCenter
                            s: root.s
                            name: root.glyphs[segment.modelData] || ""
                            size: 16
                            ink: segment.ink
                            chosen: segment.chosen
                        }
                        Text {
                            id: word
                            anchors.verticalCenter: parent.verticalCenter
                            width: Math.min(implicitWidth, root.cell - 8 * root.s - (mark.visible ? mark.width + parent.spacing : 0))
                            // two short words wrap; one long one steps down instead
                            height: segment.height
                            verticalAlignment: Text.AlignVCenter
                            fontSizeMode: Text.Fit
                            minimumPixelSize: Math.round(9 * root.s)
                            horizontalAlignment: Text.AlignHCenter
                            wrapMode: Text.WordWrap
                            maximumLineCount: 2
                            lineHeight: 0.9
                            text: root.label(segment.modelData)
                            color: segment.ink
                            font.family: QsLook.sans
                            font.pixelSize: Math.round(13 * root.s)
                            font.weight: segment.chosen ? Font.DemiBold : Font.Medium
                            elide: Text.ElideRight
                            renderType: Text.NativeRendering
                            Behavior on color {
                                ColorAnimation { duration: QsLook.dur(QsLook.stateMs) }
                            }
                        }
                    }
                }

                FocusFrame {
                    s: root.s
                    shown: segment.visualFocus
                    cut: face.shown
                }
                HoverHandler {
                    cursorShape: Qt.PointingHandCursor
                }
            }
        }
    }
}
