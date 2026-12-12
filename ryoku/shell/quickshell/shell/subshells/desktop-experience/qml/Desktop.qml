pragma ComponentBehavior: Bound
import QtQuick
import QtQuick.Controls
import Quickshell
import Ryoku.Ui.Singletons
import shell.services
import "../../../modules/wallpaper" as Wall
import "Layouts.js" as L

Item {
    id: root
    required property string output
    required property bool opened
    signal dismiss()
    readonly property var profile: Preferences.screen(output)
    readonly property var layout: profile.layouts[profile.index]
    property string folder: ""
    property bool hiddenMode: false
    property var editing: null
    property string page: ""
    readonly property string query: search.text.trim()
    readonly property bool files: query.startsWith("/")
    readonly property var cells: files ? finder.matches : L.apps(DesktopEntries.applications.values,layout,query,folder,hiddenMode)
    readonly property var selected: cells[selection]
    readonly property string result: L.calculate(query)
    readonly property int size: Preferences.get("size")
    readonly property int gap: Preferences.get("gap")
    property int selection: 0
    property bool entered: false
    readonly property bool revealed: entered && opened
    opacity: revealed ? 1 : 0
    Behavior on opacity { NumberAnimation { duration: Preferences.ms(180) } }
    Component.onCompleted: { entered = true; search.forceActiveFocus() }
    onOpenedChanged: if (opened) search.forceActiveFocus()
    onCellsChanged: selection = 0
    onPageChanged: if (!page) search.forceActiveFocus()
    function update(changes) {
        const next = profile.layouts.slice()
        next[profile.index] = Object.assign({},layout,changes)
        Preferences.setScreen(output,{index:profile.index,layouts:next})
    }
    function switchTo(i) {
        search.clear()
        folder = ""
        hiddenMode = false
        Preferences.setScreen(output,{index:i, layouts:profile.layouts})
        const ws = Wm.workspaces.find(w => w.id === layout.workspace && w.canActivate)
        if (ws) Wm.focusWorkspace(ws)
    }
    function edit(app) { editing = app; page = "App" }
    function activate(app) {
        if (!app) return
        if (app.children) { folder = app.name; search.clear(); return }
        if (app.file) Qt.openUrlExternally("file://" + app.file.split("/").map(encodeURIComponent).join("/"))
        else AppLaunch.run(app.entry)
        dismiss()
    }
    function launchGroup() {
        for (const id of layout.workflow) {
            const entry = DesktopEntries.byId(id)
            if (entry) AppLaunch.run(entry)
        }
        dismiss()
    }
    function back() {
        if (page) page = ""
        else if (query) search.clear()
        else if (folder || hiddenMode) { folder = ""; hiddenMode = false }
        else dismiss()
    }
    Shortcut { sequence: "Escape"; onActivated: root.back() }
    Shortcut { sequence: "Ctrl+,"; onActivated: root.page = root.page ? "" : "Settings" }
    Shortcut { sequence: "Ctrl+M"; onActivated: root.page = root.page === "Music" ? "" : "Music" }
    Shortcut { sequence: "Ctrl+Tab"; onActivated: root.switchTo((root.profile.index+1)%root.profile.layouts.length) }
    Shortcut { sequence: "Ctrl+Return"; enabled: !root.page && root.layout.workflow.length; onActivated: root.launchGroup() }
    Wall.Wallpaper { id: wall; screen: Quickshell.screens.find(s => s.name === root.output) || null }
    SearchFiles { id: finder; query: root.files ? root.query.slice(1) : "" }
    Backdrop {
        anchors.fill: parent
        source: root.layout.wallpaper.startsWith("/") ? "file://" + root.layout.wallpaper : wall.wallpaperUrl
        video: root.layout.wallpaper || wall.videoPaused ? "" : wall.videoUrl
    }
    MouseArea { anchors.fill: parent; onClicked: root.back() }
    Item {
        id: body
        width: Math.min(parent.width*0.9,Math.max(920,(root.size+root.gap*2)*9))
        height: parent.height - Math.min(140,parent.height*0.14)
        anchors.centerIn: parent
        scale: root.revealed ? root.page ? 0.95 : 1 : 0.89
        opacity: root.page ? 0.28 : 1
        enabled: !root.page
        Behavior on scale { NumberAnimation { duration: Preferences.ms(380); easing.type:Easing.OutCubic } }
        Behavior on opacity { NumberAnimation { duration: Preferences.ms(180) } }
        Row {
            id: top
            anchors.horizontalCenter: parent.horizontalCenter
            spacing: 8
            Chip { text: root.folder || (root.hiddenMode ? "Hidden" : root.layout.name); width: Math.min(144,body.width*0.22); onClicked: if (root.folder || root.hiddenMode) root.back(); else root.page = "Spaces" }
            Field {
                id: search
                width: Math.min(420,Math.max(84,body.width-top.children[0].width-110))
                placeholderText: "Search apps   ·   / for files"
                onAccepted: root.activate(root.selected)
                Keys.priority: Keys.BeforeItem
                Keys.onPressed: event => {
                    let step = 0
                    if (event.key === Qt.Key_Down) step = grid.columns
                    if (event.key === Qt.Key_Up) step = -grid.columns
                    if (event.key === Qt.Key_Left && !text) step = -1
                    if (event.key === Qt.Key_Right && !text) step = 1
                    if (!step) return
                    root.selection = Math.max(0,Math.min(root.cells.length-1,root.selection+step))
                    grid.positionViewAtIndex(root.selection,GridView.Contain)
                    event.accepted = true
                }
            }
            Chip { text: "♫"; onClicked: root.page = "Music" }
            Chip { text: "⚙"; onClicked: root.page = "Settings" }
        }
        WidgetRow {
            id: widgets
            anchors.top: top.bottom
            anchors.topMargin: 24
            width: parent.width
            desk: root
            visible: !root.query && !root.folder && !root.hiddenMode && body.height > 440 && root.layout.widgets.length
            height: visible ? Math.min(162,body.height*0.24) : 0
        }
        GridView {
            id: grid
            readonly property int columns: Math.max(1,Math.floor(width/(root.size+2*root.gap)))
            anchors { top: widgets.bottom; topMargin: 18; bottom: parent.bottom; bottomMargin: 48 }
            width: parent.width
            clip: true
            cellWidth: Math.floor(width/columns)
            cellHeight: root.size+root.gap+36
            boundsBehavior: Flickable.StopAtBounds
            model: root.cells
            currentIndex: root.selection
            keyNavigationEnabled: false
            delegate: AppTile {
                width: grid.cellWidth
                height: grid.cellHeight
                desk: root
                iconSize: root.size
                onMoved: to => {
                    const ids = L.move(root.cells.map(c => c.id),index,to)
                    root.update({order:ids.concat(root.layout.order.filter(x => !ids.includes(x)))})
                }
            }
            ScrollBar.vertical: ScrollBar {}
            LabelText {
                anchors.centerIn: parent
                visible: !grid.count
                font.pixelSize: Theme.fontXl
                text: root.result ? "= " + root.result : root.files ? finder.error || (finder.query.length < 2 ? "Type a filename" : "No matches") : "No apps"
            }
        }
        Row {
            anchors.bottom: parent.bottom
            anchors.horizontalCenter: parent.horizontalCenter
            spacing: 8
            Chip { text: "Spaces"; onClicked: root.page = "Spaces" }
            Chip { text: "Widgets"; onClicked: root.page = "Widgets" }
            Chip { text: "Run group"; visible: root.layout.workflow.length && body.width > 320; onClicked: root.launchGroup() }
        }
    }
    Loader {
        anchors.fill: parent
        active: root.page !== ""
        sourceComponent: root.page === "Music" ? music : editor
        Component { id: music; Player { onClose: root.page = "" } }
        Component { id: editor; Editor { desk: root; onClose: root.page = "" } }
    }
}
