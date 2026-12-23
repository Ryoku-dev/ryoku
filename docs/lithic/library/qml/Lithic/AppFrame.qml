import QtQuick
import QtQuick.Templates as T

T.Control {
    id: root
    readonly property var _s: Lithic.styleOf(root)

    default property alias workData: workHost.data
    property alias listData: listHost.data
    property alias overlayData: overlayHost.data
    property bool showList: true
    property string compactView: "work"
    property bool customDecorations: true
    property int currentDestination: 0
    property var destinations: [
        { label: Lithic.tr("Fleet"), glyph: "dns" },
        { label: Lithic.tr("Activity"), glyph: "history" },
        { label: Lithic.tr("Settings"), glyph: "tune" }
    ]
    property bool showNew: true
    property int footIndex: destinations.length - 1
    property int notchIndex: -1
    property Component brandMark: null
    // false: compact shows no bottom rail and the host brings its own navigation
    property bool compactBar: true
    // true: the work content lies on the ground, edge to edge, with no stone and no inset
    // under it; for a view that is a plate of its own, such as a host's home
    property bool workFlush: false
    property Component windowControlsComponent: defaultWindowControls
    property string previewState: ""
    readonly property string sizeClass: width >= LithicTokens.breakpoint.expanded
                                         ? "expanded"
                                         : width >= LithicTokens.breakpoint.medium
                                           ? "medium" : "compact"
    readonly property bool compact: sizeClass === "compact"
    readonly property real railWidth: sizeClass === "expanded"
                                      ? root._s.size.railExpanded
                                      : sizeClass === "medium"
                                        ? root._s.size.railMedium : 0
    // a host whose list pane is a short index, not a resource list, may set it narrower
    property real listWidth: sizeClass === "expanded"
                             ? root._s.size.listExpanded
                             : root._s.size.listMedium
    readonly property real contentX: railWidth + (compact ? 0 : root._s.size.paneGap)
    readonly property real paneBottom: compact && compactBar
                                       ? height - root._s.size.railBottomHeight
                                         - root._s.size.paneGap
                                       : height

    signal homeTriggered()
    signal destinationTriggered(int index, string label)
    signal newItemTriggered(int index, string label)
    signal minimizeRequested()
    signal maximizeRequested()
    signal closeRequested()

    implicitWidth: root._s.size.windowDefaultWidth
    implicitHeight: root._s.size.windowDefaultHeight
    padding: 0
    clip: true
    Accessible.role: Accessible.Window

    background: Rectangle { color: root._s.look.layer ? Lithic.paint("side", root._s) : Lithic.ground }

    contentItem: Item {
        Rail {
            id: rail
            x: 0
            visible: !root.compact || root.compactBar
            y: root.compact ? root.height - root._s.size.railBottomHeight : 0
            width: root.compact ? root.width : root.railWidth
            height: root.compact ? root._s.size.railBottomHeight : root.height
            sizeClass: root.sizeClass
            currentIndex: root.currentDestination
            destinations: root.destinations
            overlayParent: overlayHost
            previewState: root.previewState
            showNew: root.showNew
            footIndex: root.footIndex
            notchIndex: root.notchIndex
            brandMark: root.brandMark
            onHomeTriggered: root.homeTriggered()
            onDestinationTriggered: (index, label) => {
                root.currentDestination = index
                // the pick moved the rail itself; it follows the frame again so later navigation shows on it
                rail.currentIndex = Qt.binding(() => root.currentDestination)
                root.destinationTriggered(index, label)
            }
            onNewItemTriggered: (index, label) => root.newItemTriggered(index, label)
        }

        // each pane is a tone of its own over the ground; a style may outline them too. A pane
        // that runs to the window's foot runs a hairline past it, so no line lies on the edge
        CutRect {
            id: listPane
            visible: root.showList && (!root.compact || root.compactView === "list")
            x: root.compact ? 0 : root.contentX
            y: root._s.size.paneTop
            width: root.compact ? root.width : root.listWidth
            height: Math.max(0, root.paneBottom - y) + root._s.size.hairline
            fill: Lithic.paint("listPane", root._s)
            strokeColor: Lithic.paint("paneStroke", root._s)
            strokeWidth: root._s.size.hairline
            part: "pane"
            cutBottomLeft: 0
            cutBottomRight: 0

            Item {
                id: listHost
                anchors.fill: parent
                anchors.bottomMargin: root._s.size.hairline
                anchors.topMargin: root.customDecorations
                                   ? root._s.size.paneDecorStrip : 0
            }
        }

        CutRect {
            id: workPane
            visible: !root.compact || root.compactView === "work" || !root.showList
            x: root.compact ? 0
                            : root.contentX
                              + (root.showList ? root.listWidth + root._s.size.paneGap : 0)
            y: root._s.size.paneTop
            width: root.compact ? root.width : Math.max(0, root.width - x)
            height: Math.max(0, root.paneBottom - y) + root._s.size.hairline
            fill: root.workFlush ? "transparent" : Lithic.paint("pane", root._s)
            lit: !root.workFlush
            strokeColor: root.workFlush ? "transparent" : Lithic.paint("paneStroke", root._s)
            strokeWidth: root._s.size.hairline
            part: "pane"
            cutBottomLeft: 0
            cutBottomRight: 0

            Item {
                id: workHost
                anchors.fill: parent
                readonly property real inset: root.workFlush ? 0 : root._s.size.workContentInset
                anchors.leftMargin: workHost.inset
                anchors.rightMargin: workHost.inset
                anchors.bottomMargin: workHost.inset + root._s.size.hairline
                anchors.topMargin: root.workFlush ? 0
                                   : root._s.size.workContentInset
                                     + (root.customDecorations
                                        ? root._s.size.paneDecorStrip : 0)
                clip: true
            }

            Loader {
                visible: root.customDecorations
                anchors.right: parent.right
                anchors.rightMargin: LithicTokens.space.s2
                anchors.top: parent.top
                height: root._s.size.paneDecorStrip
                sourceComponent: root.windowControlsComponent
            }
        }

        Item {
            id: overlayHost
            anchors.fill: parent
            z: 100
        }
    }

    Component {
        id: defaultWindowControls
        Row {
            spacing: LithicTokens.space.s1
            Plaque {
                small: true
                kind: "quiet"
                glyph: "remove"
                text: ""
                accessibleName: Lithic.tr("Minimize")
                onClicked: root.minimizeRequested()
            }
            Plaque {
                small: true
                kind: "quiet"
                glyph: "crop_square"
                text: ""
                accessibleName: Lithic.tr("Maximize")
                onClicked: root.maximizeRequested()
            }
            Plaque {
                small: true
                kind: "quiet"
                glyph: "close"
                text: ""
                accessibleName: Lithic.tr("Close")
                onClicked: root.closeRequested()
            }
        }
    }
}
