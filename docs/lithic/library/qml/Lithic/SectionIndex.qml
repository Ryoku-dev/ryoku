import QtQuick
import QtQuick.Templates as T

T.Control {
    id: root
    readonly property var _s: Lithic.styleOf(root)

    property var sections: []
    property int currentIndex: 0
    property string sizeClass: "expanded"
    property Item overlayParent: null
    property string previewState: ""
    property string accessibleName: Lithic.tr("Go to a section")
    readonly property bool expanded: sizeClass === "expanded"
    readonly property real _row: root._s.look.layer ? root._s.size.navHeight : root._s.size.sectionIndexRow
    readonly property real _rowGap: root._s.look.layer ? 0 : root._s.size.sectionIndexRowGap

    signal activated(int index)

    implicitWidth: expanded ? root._s.size.sectionIndexWidth
                            : picker.implicitWidth
    implicitHeight: expanded
                    ? sections.length * root._row
                      + Math.max(0, sections.length - 1)
                        * root._rowGap
                    : picker.implicitHeight
    padding: 0
    Accessible.role: Accessible.List
    Accessible.name: accessibleName

    function sectionLabel(index) {
        const entry = sections[index]
        return typeof entry === "string" ? entry : entry.label || ""
    }

    function choose(index) {
        currentIndex = index
        activated(index)
    }

    background: null

    contentItem: Item {
        Item {
            anchors.fill: parent
            visible: root.expanded

            LiquidMark {
                key: Math.max(0, Math.min(root.currentIndex, root.sections.length - 1))
                targetY: key * (root._row
                                + root._rowGap)
                targetWidth: parent.width
                targetHeight: root._row
                fill: Lithic.paint("navOn", root._s)
                part: "nav"
            }

            Repeater {
                model: root.sections
                delegate: T.AbstractButton {
                    id: sectionButton
                    required property var modelData
                    required property int index
                    y: index * (root._row
                                + root._rowGap)
                    width: parent.width
                    height: root._row
                    text: typeof modelData === "string" ? modelData : modelData.label || ""
                    hoverEnabled: true
                    activeFocusOnTab: true
                    Accessible.name: text
                    Accessible.role: Accessible.Button
                    onClicked: root.choose(index)

                    HoverHandler { cursorShape: Qt.PointingHandCursor }

                    background: CutRect {
                        fill: parent.hovered && root.currentIndex !== index
                              || root.previewState === "hover"
                              ? (root._s.look.layer ? Lithic.stateFill("transparent", Lithic.paint("navInk", root._s), true, sectionButton.down, sectionButton.visualFocus) : Lithic.stone3)
                              : "transparent"
                        part: "nav"
                        pressSource: sectionButton
                        pressInk: Lithic.paint("navInk", root._s)
                        ChiselColorBehavior on fill {
                            duration: parent.hovered || root.previewState === "hover"
                                      ? Lithic.style.motion.hoverIn
                                      : Lithic.style.motion.hoverOut
                        }
                        FocusRing {
                            x: -outset
                            y: -outset
                            width: parent.width + outset * 2
                            height: parent.height + outset * 2
                            keyboardFocusVisible: sectionButton.visualFocus
                            part: "nav"
                        }
                    }

                    contentItem: Label {
                        leftPadding: root._s.size.sectionIndexInset
                        text: parent.text
                        typeRole: "label"
                        ink: Lithic.paint(root.currentIndex === index ? "navOnInk" : "navInk", root._s)
                        verticalAlignment: Text.AlignVCenter
                    }
                }
            }
        }

        Picker {
            id: picker
            visible: !root.expanded
            width: parent.width
            options: root.sections
            overlayParent: root.overlayParent
            previewState: root.previewState
            Accessible.name: root.accessibleName
            onActivated: index => root.choose(index)
        }

        Binding {
            target: picker
            property: "currentIndex"
            value: root.currentIndex
        }
    }
}
