pragma ComponentBehavior: Bound
import QtQuick
import Lithic
import Qt.labs.folderlistmodel
import Quickshell
import shell.modules.desktop.Singletons
import "music"
import Ryoku.Ui.Singletons

// The desktop's own video/GIF chooser, in the shell's ink rather than the
// system's file dialog: a paper card over a dim scrim, a folder list on the
// left and a live 9:16 preview of the highlighted clip on the right (the same
// backdrop the widget plays), then Use to set it. Opened from a widget's
// right-click menu; emits the chosen file URL.
Item {
    id: picker

    anchors.fill: parent
    visible: picker.open || fade.running

    property bool open: false
    signal chose(string url)

    readonly property string home: Quickshell.env("HOME") || ""
    property url folder: "file://" + picker.home
    property string sel: ""          // absolute path of the highlighted file

    onOpenChanged: if (picker.open) { picker.folder = "file://" + picker.home; picker.sel = ""; }

    function goUp() {
        const f = "" + picker.folder;
        if (f === "file:///")
            return;
        picker.folder = f.replace(/\/[^/]+\/?$/, "") || "file:///";
    }
    function baseName(p) {
        const s = ("" + p).replace(/\/+$/, "");
        return s.slice(s.lastIndexOf("/") + 1);
    }

    opacity: picker.open ? 1 : 0
    Behavior on opacity { NumberAnimation { id: fade; duration: Lithic.motion.overlay; easing.type: Theme.ease } }

    // scrim: dismiss on click-away.
    Rectangle {
        anchors.fill: parent
        color: Lithic.scrim
        MouseArea { anchors.fill: parent; onClicked: picker.open = false }
    }

    CutRect {
        id: card
        readonly property var planes: Lithic.planes(Lithic.design)
        anchors.centerIn: parent
        width: Math.min(660, picker.width - 32)
        height: Math.min(420, picker.height - 32)
        cut: Lithic.cut.large
        fill: card.planes.pane
        strokeWidth: LithicTokens.size.hairline
        strokeColor: card.planes.paneStroke
        // eat clicks so the scrim doesn't close it.
        MouseArea { anchors.fill: parent }

        scale: picker.open ? 1 : 0.96
        Behavior on scale { NumberAnimation { duration: Lithic.motion.overlay; easing.type: Theme.ease } }

        // ── header ──
        Label {
            id: title
            anchors.left: parent.left
            anchors.right: closeBtn.left
            anchors.top: parent.top
            anchors.margins: Theme.s4
            text: I18n.tr("Choose video or GIF")
            typeRole: "row"
        }
        IconPlaque {
            id: closeBtn
            anchors.right: parent.right
            anchors.verticalCenter: title.verticalCenter
            anchors.rightMargin: Theme.s4
            glyph: "close"
            kind: "quiet"
            small: true
            accessibleName: I18n.tr("Close")
            onClicked: picker.open = false
        }

        // ── path bar ──
        CutRect {
            id: pathBar
            anchors.left: parent.left
            anchors.right: parent.right
            anchors.top: title.bottom
            anchors.leftMargin: 16
            anchors.rightMargin: 16
            anchors.topMargin: 12
            height: 26
            cut: Lithic.cut.mid
            fill: card.planes.card
            strokeWidth: LithicTokens.size.hairline
            strokeColor: card.planes.cardStroke

            Text {
                anchors.left: parent.left
                anchors.verticalCenter: parent.verticalCenter
                anchors.leftMargin: 9
                text: "\u2191"
                color: upHov.hovered ? Lithic.fg : Lithic.fg2
                font.pixelSize: 13
                HoverHandler { id: upHov; cursorShape: Qt.PointingHandCursor }
                TapHandler { onTapped: picker.goUp() }
            }
            Text {
                anchors.left: parent.left
                anchors.right: parent.right
                anchors.leftMargin: 30
                anchors.rightMargin: 10
                anchors.verticalCenter: parent.verticalCenter
                text: ("" + picker.folder).replace("file://" + picker.home, "~").replace("file://", "")
                elide: Text.ElideLeft
                color: Lithic.fg2
                font.family: Lithic.font.mono
                font.pixelSize: 10
            }
        }

        // ── file list ──
        ListView {
            id: list
            anchors.left: parent.left
            anchors.top: pathBar.bottom
            anchors.bottom: useBtn.top
            width: Math.min(320, (card.width - 46) * 0.55)
            anchors.leftMargin: 16
            anchors.topMargin: 10
            anchors.bottomMargin: 12
            clip: true
            spacing: 2
            boundsBehavior: Flickable.StopAtBounds

            model: FolderListModel {
                folder: picker.folder
                showDirs: true
                showDirsFirst: true
                showHidden: false
                caseSensitive: false
                sortField: FolderListModel.Name
                nameFilters: ["*.mp4", "*.webm", "*.mkv", "*.mov", "*.m4v", "*.avi", "*.gif"]
            }

            delegate: CutRect {
                id: row
                required property string fileName
                required property string filePath
                required property bool fileIsDir
                width: list.width
                height: 30
                cut: Lithic.cut.small
                readonly property bool active: !row.fileIsDir && picker.sel === row.filePath
                fill: row.active ? Lithic.container
                    : rowHov.hovered ? Lithic.hoverPlane(card.fill) : "transparent"
                Behavior on fill { ColorAnimation { duration: Lithic.motion.hover } }

                HoverHandler { id: rowHov; cursorShape: Qt.PointingHandCursor }
                TapHandler {
                    onTapped: row.fileIsDir ? (picker.folder = "file://" + row.filePath) : (picker.sel = row.filePath)
                    onDoubleTapped: if (!row.fileIsDir) { picker.chose("file://" + row.filePath); picker.open = false; }
                }

                Text {
                    anchors.left: parent.left
                    anchors.right: parent.right
                    anchors.verticalCenter: parent.verticalCenter
                    anchors.leftMargin: 10
                    anchors.rightMargin: 10
                    text: (row.fileIsDir ? "\u203A  " : "") + row.fileName
                    elide: Text.ElideMiddle
                    color: row.active ? Lithic.containerInk : row.fileIsDir ? Lithic.fg : Lithic.fg2
                    font.family: Lithic.font.sans
                    font.pixelSize: 12
                }
            }
        }

        // ── preview (the real backdrop) ──
        CutRect {
            id: previewFrame
            anchors.left: list.right
            anchors.right: parent.right
            anchors.top: pathBar.bottom
            anchors.bottom: useBtn.top
            anchors.leftMargin: 14
            anchors.rightMargin: 16
            anchors.topMargin: 10
            anchors.bottomMargin: 12
            cut: Lithic.cut.mid
            fill: card.planes.card
            strokeWidth: LithicTokens.size.hairline
            strokeColor: card.planes.cardStroke
            clip: true

            MusicBackdrop {
                anchors.fill: parent
                anchors.margins: previewFrame.cut
                radius: previewFrame.rounded ? Lithic.cornerRadius(Lithic.cut.small, width, height) : 0
                source: picker.sel
                active: picker.visible && picker.sel.length > 0
            }
            Text {
                anchors.centerIn: parent
                visible: picker.sel.length === 0
                text: I18n.tr("Pick a file to preview")
                width: parent.width - Theme.s4
                wrapMode: Text.WordWrap
                horizontalAlignment: Text.AlignHCenter
                color: Lithic.fg2
                font.family: Lithic.font.sans
                font.pixelSize: 11
            }
        }

        // ── use ──
        Plaque {
            id: useBtn
            anchors.right: parent.right
            anchors.bottom: parent.bottom
            anchors.margins: Theme.s4
            small: true
            enabled: picker.sel.length > 0
            text: I18n.tr("Use this")
            onClicked: { picker.chose("file://" + picker.sel); picker.open = false; }
        }
    }
}
