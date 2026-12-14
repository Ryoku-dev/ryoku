import QtQuick
import Lithic as Lc
import Qt.labs.folderlistmodel
import Quickshell
import Quickshell.Io
import Ryoku.Ui.Singletons

// The form that sends a rice to the Store. `ryostore submit` does the work and opens the
// filled-in pull request; this collects what only its author knows. Pictures are taken with
// the picker out of the way, so it steps aside and comes back (PickerState.away).
Item {
    id: root

    property PickerState state
    property string slug: ""

    // "account" while looking for the GitHub sign-in, then "missing", "signin" or "form"
    property string step: "account"
    readonly property bool starting: root.step === "account"
    readonly property bool busy: accountProc.running || signInProc.running || pictureProc.running || sendProc.running
    readonly property bool sending: sendProc.running
    property string problem: ""

    property string desktop: ""
    property var pictures: []
    property bool mine: false
    readonly property string about: aboutText.text.replace(/\s+/g, " ").trim()
    readonly property string shots: (Quickshell.env("XDG_PICTURES_DIR") || Quickshell.env("HOME") + "/Pictures") + "/Screenshots"

    readonly property string missing: root.step !== "form" ? ""
        : root.desktop === "" ? I18n.tr("The picture of your empty desktop is missing.")
        : root.about.length < 80 ? I18n.tr("Say a little more about how it looks: %1 more characters.").arg(80 - root.about.length)
        : root.about.length > 600 ? I18n.tr("Shorten the text by %1 characters.").arg(root.about.length - 600)
        : wallpaperField.text.trim() === "" ? I18n.tr("Say who made the wallpaper.")
        : root.pictures.length === 0 ? I18n.tr("Pick one to three pictures of it in use.")
        : !root.mine ? I18n.tr("Confirm that you may share it.") : ""
    readonly property bool ready: !root.busy && (root.step === "signin" || root.step === "form" && root.missing === "")

    signal sent()

    function begin(slug) {
        if (slug !== root.slug) {
            root.slug = slug
            root.desktop = ""
            root.pictures = []
            root.mine = false
            aboutText.text = ""
            wallpaperField.text = ""
        }
        root.problem = ""
        root.step = "account"
        accountProc.running = true
    }
    function commit() {
        if (!root.ready)
            return
        root.problem = ""
        if (root.step === "signin") {
            root._stepAside()
            signInProc.running = true
            return
        }
        var args = ["ryostore", "submit", root.slug, "--yes", "--about", root.about,
                    "--wallpaper", wallpaperField.text.trim(), "--desktop", root.desktop]
        for (var i = 0; i < root.pictures.length; ++i)
            args.push("--picture", root.pictures[i])
        sendProc.command = args
        sendProc.running = true
    }
    function takePicture(empty) {
        if (pictureProc.running)
            return
        root.problem = ""
        pictureProc.empty = empty
        pictureProc.command = ["ryoku-hub", "rice", "picture"].concat(empty ? ["--empty"] : [], [root.slug])
        root._stepAside()
        pictureProc.running = true
    }
    function toggle(path) {
        var at = root.pictures.indexOf(path)
        if (at >= 0)
            root.pictures = root.pictures.filter(p => p !== path)
        else if (root.pictures.length < 3)
            root.pictures = root.pictures.concat([path])
    }
    function _stepAside() {
        root.state.away = true
        root.state.hideRequested()
    }
    function _plain(text) { return String(text).trim().replace(/^(ryostore|ryoku-hub): */gm, "") }

    Process {
        id: accountProc
        command: ["sh", "-c", "command -v gh >/dev/null || exit 3; gh auth token --hostname github.com >/dev/null 2>&1"]
        onExited: (code) => {
            root.step = code === 3 ? "missing" : code !== 0 ? "signin" : "form"
            if (root.step === "form" && root.desktop === "")
                root.takePicture(true)
        }
    }
    Process {
        id: signInProc
        command: ["ryoku-app", "terminal", "--", "gh", "auth", "login", "--hostname", "github.com", "--git-protocol", "https", "--web"]
        onExited: {
            root.state.showRequested()
            root.step = "account"
            accountProc.running = true
        }
    }
    Process {
        id: pictureProc
        property bool empty: false
        stdout: StdioCollector { id: pictureOut }
        stderr: StdioCollector { id: pictureErr }
        onExited: (code) => {
            root.state.showRequested()
            var path = pictureOut.text.trim()
            if (code !== 0 || path === "")
                root.problem = root._plain(pictureErr.text) || I18n.tr("The picture could not be taken.")
            else if (pictureProc.empty)
                root.desktop = path
            else
                root.toggle(path)
        }
    }
    Process {
        id: sendProc
        stdout: StdioCollector {}
        stderr: StdioCollector { id: sendErr }
        onExited: (code) => {
            if (code === 0)
                root.sent()
            else
                root.problem = root._plain(sendErr.text) || I18n.tr("It could not be sent.")
        }
    }

    component Note: Text {
        wrapMode: Text.WordWrap
        font.family: Theme.sans
        font.weight: Font.Medium
        font.pixelSize: Theme.fontBase
        color: Theme.withAlpha(Theme.surfaceText, 0.56)
        renderType: Text.NativeRendering
    }
    component Shot: Lc.CutRect {
        id: shot
        property string path: ""
        property bool chosen: false
        clip: true
        fill: Theme.withAlpha(Theme.surfaceContainer, 0.6)
        strokeWidth: shot.chosen ? 2 : 1
        strokeColor: shot.chosen ? Theme.surfaceText : Theme.withAlpha(Theme.outline, 0.4)
        Image {
            anchors.fill: parent
            anchors.margins: shot.strokeWidth
            source: shot.path !== "" ? Library.fileUrl(shot.path) : ""
            fillMode: Image.PreserveAspectCrop
            asynchronous: true
            sourceSize.width: 480
        }
    }

    Note {
        anchors.centerIn: parent
        width: Math.min(parent.width, 460 * Theme.scale)
        horizontalAlignment: Text.AlignHCenter
        visible: root.step === "missing" || root.step === "signin"
        font.pixelSize: Theme.fontField
        text: root.step === "missing"
            ? I18n.tr("Sending a rice needs GitHub's command line tool. Install the package github-cli (called gh on Fedora), then try again.")
            : I18n.tr("Submissions go through GitHub, and you are not signed in yet. The button opens a terminal that shows you a code and takes you to GitHub.")
    }

    Row {
        id: form
        visible: root.step === "form"
        anchors.fill: parent
        spacing: 26 * Theme.scale

        Column {
            width: Math.round((form.width - form.spacing) * 0.46)
            spacing: 9 * Theme.scale

            SectionLabel { width: parent.width; text: I18n.tr("What it looks like") }
            Lc.CutRect {
                width: parent.width
                height: 112 * Theme.scale
                cut: Lc.LithicTokens.cut.small * Theme.scale
                fill: Lc.Lithic.field
                strokeWidth: aboutText.activeFocus ? 2 : 1
                strokeColor: aboutText.activeFocus ? Lc.Lithic.sel : Lc.Lithic.alpha(Lc.Lithic.fg, 0.12)
                Flickable {
                    id: aboutView
                    anchors.fill: parent
                    anchors.margins: 9 * Theme.scale
                    contentHeight: aboutText.implicitHeight
                    clip: true
                    boundsBehavior: Flickable.StopAtBounds
                    TextEdit {
                        id: aboutText
                        width: aboutView.width
                        height: Math.max(implicitHeight, aboutView.height)
                        wrapMode: TextEdit.Wrap
                        textFormat: TextEdit.PlainText
                        font.family: Theme.sans
                        font.weight: Font.Medium
                        font.pixelSize: Theme.fontLabel
                        color: Theme.surfaceText
                        selectionColor: Theme.withAlpha(Theme.surfaceText, 0.24)
                        selectedTextColor: Theme.surfaceText
                        selectByMouse: true
                        renderType: Text.NativeRendering
                        KeyNavigation.tab: wallpaperField
                        KeyNavigation.priority: KeyNavigation.BeforeItem
                        onCursorRectangleChanged: {
                            if (cursorRectangle.y < aboutView.contentY)
                                aboutView.contentY = cursorRectangle.y
                            else if (cursorRectangle.y + cursorRectangle.height > aboutView.contentY + aboutView.height)
                                aboutView.contentY = cursorRectangle.y + cursorRectangle.height - aboutView.height
                        }
                        Note {
                            visible: aboutText.text === ""
                            width: parent.width
                            font: aboutText.font
                            color: Theme.withAlpha(Theme.surfaceText, 0.42)
                            text: I18n.tr("Two or three sentences: the mood, the colours, the bar, the widgets.")
                        }
                    }
                }
            }
            Item { width: 1; height: 2 * Theme.scale }
            SectionLabel { width: parent.width; text: I18n.tr("Wallpaper by") }
            TextField {
                id: wallpaperField
                width: parent.width
                height: 34 * Theme.scale
                variant: "field"
                placeholder: I18n.tr("Name of the artist, and a link if there is one")
            }
            Item { width: 1; height: 4 * Theme.scale }
            ToggleRow {
                width: parent.width
                bound: false
                boundValue: root.mine
                control: ({
                    label: I18n.tr("I made this look and may share it"),
                    help: I18n.tr("That includes the wallpaper and the pictures. You will update the rice when a new Ryoku needs it.")
                })
                onEdited: (value) => root.mine = value
            }
            Note {
                width: parent.width
                text: I18n.tr("Your keys, window rules, startup programs, location, accounts and folders are left out.")
            }
        }

        Column {
            id: gallery
            width: form.width - form.spacing - Math.round((form.width - form.spacing) * 0.46)
            spacing: 9 * Theme.scale

            SectionLabel { width: parent.width; text: I18n.tr("Your empty desktop") }
            Row {
                width: parent.width
                spacing: 12 * Theme.scale
                Shot {
                    id: desktopShot
                    width: Math.round(gallery.width * 0.4)
                    height: Math.round(width * 0.6)
                    path: root.desktop
                }
                Column {
                    width: parent.width - desktopShot.width - parent.spacing
                    anchors.verticalCenter: parent.verticalCenter
                    spacing: 8 * Theme.scale
                    Note {
                        width: parent.width
                        text: I18n.tr("Ryoku took this on a workspace without windows. Check that no widget shows something private.")
                    }
                    FixedButton {
                        mode: "action"
                        label: I18n.tr("Take it again")
                        enabled: !root.busy
                        onTriggered: root.takePicture(true)
                    }
                }
            }
            Item { width: 1; height: 2 * Theme.scale }
            SectionLabel { width: parent.width; text: I18n.tr("In use, %1 of 3").arg(root.pictures.length) }
            Row {
                width: parent.width
                spacing: 12 * Theme.scale
                FixedButton {
                    id: takeButton
                    mode: "action"
                    label: I18n.tr("Take one in 5 seconds")
                    enabled: !root.busy && root.pictures.length < 3
                    onTriggered: root.takePicture(false)
                }
                Note {
                    width: parent.width - takeButton.width - parent.spacing
                    anchors.verticalCenter: parent.verticalCenter
                    text: recent.count > 0 ? I18n.tr("Or pick from your newest screenshots.") : I18n.tr("Open a few windows first.")
                }
            }
            GridView {
                id: grid
                width: parent.width
                height: Math.max(0, form.height - y)
                clip: true
                boundsBehavior: Flickable.StopAtBounds
                cellWidth: Math.floor(width / 3)
                cellHeight: Math.round(cellWidth * 0.62)
                model: FolderListModel {
                    id: recent
                    folder: Library.fileUrl(root.shots)
                    nameFilters: ["*.png", "*.jpg", "*.jpeg", "*.webp"]
                    showDirs: false
                    sortField: FolderListModel.Time
                }
                delegate: Item {
                    id: tile
                    required property string filePath
                    readonly property int place: root.pictures.indexOf(tile.filePath)
                    width: grid.cellWidth
                    height: grid.cellHeight
                    Shot {
                        anchors.fill: parent
                        anchors.margins: 3 * Theme.scale
                        path: tile.filePath
                        chosen: tile.place >= 0
                        opacity: tile.place >= 0 || root.pictures.length < 3 ? 1 : 0.4
                        Rectangle {
                            visible: tile.place >= 0
                            anchors.top: parent.top
                            anchors.left: parent.left
                            width: 22 * Theme.scale
                            height: width
                            color: Theme.surfaceText
                            Text {
                                anchors.centerIn: parent
                                text: tile.place + 1
                                font.family: Theme.sans
                                font.weight: Font.DemiBold
                                font.pixelSize: Theme.fontBase
                                color: Theme.surface
                                renderType: Text.NativeRendering
                            }
                        }
                        MouseArea {
                            anchors.fill: parent
                            cursorShape: Qt.PointingHandCursor
                            onClicked: root.toggle(tile.filePath)
                        }
                    }
                }
            }
        }
    }
}
