import QtQuick
import QtQuick.Templates as T
import Lithic
import Ryoku.Ui.Singletons

// the one modal that shows pictures: with details it opens on them (scrolling under a head
// and above an action row that always shows), and enlarging a picture swaps the details for
// the viewer in place; without details it is only the viewer. Escape leaves the viewer first,
// then closes. It sizes to the window, at most 860 wide and 90% of the window high
Dialog {
    id: root
    objectName: "hub-picture-dialog"

    property string heading: ""
    property var images: []
    // the details shown before a picture is enlarged; none makes this a picture viewer only
    property Component details: null
    // the footer's actions, as a Lithic Dialog's: { text, kind, glyph, enabled, busy }; each closes
    property var footerActions: []
    signal footerTriggered(int index)

    readonly property bool hasDetails: root.details !== null
    readonly property bool viewing: !root.hasDetails || root._viewing
    readonly property alias viewer: pictureViewer
    property bool _viewing: false

    readonly property real roomHeight: root.parent
        ? Math.min(root.parent.height * 0.9, root.parent.height - 2 * LithicTokens.size.dialogMargin) : 600
    readonly property real bodyRoom: Math.max(0, root.roomHeight - root.topPadding - root.bottomPadding)
    // the part of the details in view, in the details' own coordinates: Qt still draws a Shape
    // (every CutRect) scrolled wholly out of a clip, so the details hide those beyond it
    readonly property real detailsTop: flick.contentY
    readonly property real detailsBottom: flick.contentY + flick.height

    // enlarge picture `index`, opening the dialog when it is closed
    function view(index) {
        root._viewing = true;
        pictureViewer.show(index);
        if (!root.opened)
            root.open();
    }
    function leaveViewer() {
        if (root.hasDetails)
            root._viewing = false;
        else
            root.close();
    }

    title: ""
    actions: []
    dialogWidth: 860
    // Escape goes to the Shortcut below while a picture is enlarged over the details
    closePolicy: root.viewing && root.hasDetails ? T.Popup.CloseOnPressOutside : (T.Popup.CloseOnEscape | T.Popup.CloseOnPressOutside)
    onClosed: root._viewing = false

    Item {
        id: body
        width: parent.width
        readonly property real footerSpace: footer.visible ? footer.height + LithicTokens.size.dialogActionsGap : 0
        readonly property real natural: head.height + LithicTokens.size.dialogTitleGap
            + (detailsLoader.item ? detailsLoader.item.implicitHeight : 0) + body.footerSpace
        implicitHeight: root.viewing ? root.bodyRoom : Math.min(body.natural, root.bodyRoom)
        ChiselNumberBehavior on implicitHeight { duration: LithicTokens.motion.unfold; enabled: root.opened }

        Shortcut {
            sequence: "Escape"
            enabled: root.opened && root.viewing && root.hasDetails
            onActivated: root.leaveViewer()
        }

        // the details: the name, then a pane that scrolls. The pane comes first so the keys
        // start on the details, not on Close
        Item {
            id: detailsPane
            anchors.fill: parent
            anchors.bottomMargin: body.footerSpace
            opacity: root.viewing ? 0 : 1
            visible: root.hasDetails && opacity > 0
            enabled: !root.viewing
            ChiselNumberBehavior on opacity { duration: LithicTokens.motion.select }

            Flickable {
                id: flick
                anchors.top: head.bottom
                anchors.topMargin: LithicTokens.size.dialogTitleGap
                anchors.bottom: parent.bottom
                width: parent.width
                clip: true
                contentWidth: width
                contentHeight: detailsLoader.item ? detailsLoader.item.implicitHeight : 0
                boundsBehavior: Flickable.StopAtBounds

                // a control reached with Tab scrolls into view
                readonly property Item focused: Window.activeFocusItem
                onFocusedChanged: {
                    var item = flick.focused;
                    for (var up = item; up; up = up.parent) {
                        if (up !== detailsLoader)
                            continue;
                        var top = item.mapToItem(flick.contentItem, 0, 0).y;
                        if (top < flick.contentY)
                            flick.contentY = Math.max(0, top);
                        else if (top + item.height > flick.contentY + flick.height)
                            flick.contentY = Math.max(0, Math.min(flick.contentHeight - flick.height, top + item.height - flick.height));
                        return;
                    }
                }

                Loader {
                    id: detailsLoader
                    width: flick.width - (rail.overflowing ? LithicTokens.space.s3 : 0)
                    sourceComponent: root.details
                }
            }

            ScrollRail {
                id: rail
                flickable: flick
                anchors.top: flick.top
                anchors.bottom: flick.bottom
                anchors.right: flick.right
            }

            Item {
                id: head
                width: parent.width
                height: Math.max(headingLabel.implicitHeight, closeButton.height)

                Label {
                    id: headingLabel
                    anchors.left: parent.left
                    anchors.right: closeButton.left
                    anchors.rightMargin: LithicTokens.space.s3
                    anchors.verticalCenter: parent.verticalCenter
                    text: root.heading
                    typeRole: "sentence"
                    inkRole: "fg"
                    wrapMode: Text.Wrap
                    maximumLineCount: 2
                    elide: Text.ElideRight
                }
                IconPlaque {
                    id: closeButton
                    anchors.right: parent.right
                    anchors.verticalCenter: parent.verticalCenter
                    kind: "quiet"
                    glyph: "close"
                    accessibleName: I18n.tr("Close")
                    onClicked: root.close()
                }
            }
        }

        // the enlarged picture, in place of the details
        ImageViewer {
            id: pictureViewer
            anchors.fill: parent
            anchors.bottomMargin: body.footerSpace
            images: root.images
            title: root.heading
            active: root.opened && root.viewing
            backText: root.hasDetails ? I18n.tr("Back") : I18n.tr("Close")
            backGlyph: root.hasDetails ? "arrow_back" : "close"
            opacity: root.viewing ? 1 : 0
            visible: opacity > 0
            enabled: root.viewing
            ChiselNumberBehavior on opacity { duration: LithicTokens.motion.select }
            onBackRequested: root.leaveViewer()
        }

        // the actions, in sight under either
        Row {
            id: footer
            anchors.bottom: parent.bottom
            width: parent.width
            visible: root.footerActions.length > 0
            spacing: LithicTokens.size.dialogActionGap

            Repeater {
                model: root.footerActions
                delegate: Plaque {
                    required property var modelData
                    required property int index
                    text: modelData.text || ""
                    glyph: modelData.glyph || ""
                    kind: modelData.kind || "quiet"
                    busy: !!modelData.busy
                    enabled: modelData.enabled === undefined || !!modelData.enabled
                    onClicked: {
                        root.footerTriggered(index);
                        root.close();
                    }
                }
            }
        }
    }
}
