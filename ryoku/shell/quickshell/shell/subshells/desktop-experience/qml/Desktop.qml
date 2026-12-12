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
    signal dismiss
    readonly property var profile: Preferences.screen(output)
    readonly property var layout: profile.layouts[profile.index]
    property string folder: ""
    property bool hiddenMode: false
    property bool categoryMode: false
    property string category: ""
    property var editing: null
    property string page: ""
    readonly property string query: search.text.trim()
    readonly property bool files: query.startsWith("/")
    readonly property var categoryCards: categoryMode && !query ? L.categories(DesktopEntries.applications.values, layout) : []
    readonly property bool showingCategories: categoryMode && !category && !query
    readonly property var cells: files ? finder.matches : categoryMode && !query ? (category ? categoryCards.find(c => c.name === category)?.children || [] : categoryCards) : L.apps(DesktopEntries.applications.values, layout, query, folder, hiddenMode)
    readonly property var selected: cells[selection]
    readonly property string result: L.calculate(query)
    readonly property real density: Math.max(0.65, Math.min(width / 1440, height / 850))
    readonly property int size: Math.round(Preferences.get("size") * density)
    readonly property int gap: Preferences.get("gap")
    property int selection: 0
    property bool keyboardSelecting: false
    property bool entered: false
    readonly property bool revealed: entered && opened
    opacity: revealed ? 1 : 0
    Behavior on opacity {
        NumberAnimation {
            duration: Preferences.ms(180)
        }
    }
    Component.onCompleted: {
        entered = true;
        search.forceActiveFocus();
    }
    onOpenedChanged: if (opened)
        search.forceActiveFocus()
    onCellsChanged: {
        selection = 0;
        keyboardSelecting = false;
        if (grid)
            grid.positionViewAtBeginning();
    }
    onPageChanged: if (!page)
        search.forceActiveFocus()
    function update(changes) {
        const next = profile.layouts.slice();
        next[profile.index] = Object.assign({}, layout, changes);
        Preferences.setScreen(output, {
            index: profile.index,
            layouts: next
        });
    }
    function switchTo(i) {
        search.clear();
        folder = "";
        hiddenMode = false;
        categoryMode = false;
        category = "";
        Preferences.setScreen(output, {
            index: i,
            layouts: profile.layouts
        });
        const ws = Wm.workspaces.find(w => w.id === layout.workspace && w.canActivate && (!w.output || w.output === output));
        if (ws)
            Wm.focusWorkspace(ws.id);
    }
    function edit(app) {
        editing = app;
        page = "App";
    }
    function activate(app) {
        if (!app)
            return;
        if (app.children) {
            if (categoryMode)
                category = app.name;
            else
                folder = app.name;
            search.clear();
            return;
        }
        if (app.file)
            Qt.openUrlExternally("file://" + app.file.split("/").map(encodeURIComponent).join("/"));
        else
            AppLaunch.run(app.entry);
        dismiss();
    }
    function gather() {
        const destination = Wm.workspaces.find(w => w.id === layout.workspace && w.canActivate && (!w.output || w.output === output));
        if (!destination)
            return;
        let count = 0;
        for (const window of Wm.windows) {
            if (window.workspace === destination.id || !window.id || !window.appId)
                continue;
            if (!layout.workflow.some(id => Dock.sameApp(Dock.classOf(window), id)))
                continue;
            Wm.moveWindowToWorkspace(window.id, destination.id);
            count++;
        }
        Preferences.message = count ? "Requested moves for " + count + " windows" : "No matching windows to move";
    }
    function launchGroup() {
        Preferences.launchGroup(layout, output);
        dismiss();
    }
    function back() {
        if (page)
            page = "";
        else if (query)
            search.clear();
        else if (category) {
            category = "";
        } else if (categoryMode) {
            categoryMode = false;
        } else if (folder || hiddenMode) {
            folder = "";
            hiddenMode = false;
        } else
            dismiss();
    }
    function toggleCategories() {
        categoryMode = !categoryMode;
        category = "";
        folder = "";
        hiddenMode = false;
        search.clear();
    }
    Shortcut {
        sequence: "Ctrl+G"
        enabled: !root.page
        onActivated: root.toggleCategories()
    }
    Shortcut {
        sequence: "Escape"
        onActivated: root.back()
    }
    Shortcut {
        sequence: "Ctrl+,"
        onActivated: root.page = root.page ? "" : "Settings"
    }
    Shortcut {
        sequence: Preferences.get("keys") ? "Alt+M" : "Ctrl+M"
        onActivated: root.page = root.page === "Music" ? "" : "Music"
    }
    Shortcut {
        sequence: Preferences.get("keys") ? "Alt+S" : "Ctrl+Tab"
        onActivated: root.switchTo((root.profile.index + 1) % root.profile.layouts.length)
    }
    Shortcut {
        sequence: Preferences.get("keys") ? "Alt+Return" : "Ctrl+Return"
        enabled: !root.page && root.layout.workflow.length
        onActivated: root.launchGroup()
    }
    Wall.Wallpaper {
        id: wall
        screen: Quickshell.screens.find(s => s.name === root.output) || null
    }
    SearchFiles {
        id: finder
        query: root.files ? root.query.slice(1) : ""
    }
    property alias background: back
    readonly property real revealScale: body.scale
    Backdrop {
        id: back
        anchors.fill: parent
        source: root.layout.wallpaper.startsWith("/") ? "file://" + root.layout.wallpaper : wall.wallpaperUrl
        video: root.layout.wallpaper || wall.videoPaused ? "" : wall.videoUrl
    }
    MouseArea {
        anchors.fill: parent
        onClicked: root.back()
    }
    Item {
        id: body
        width: parent.width * 0.81
        height: parent.height * 0.90
        readonly property bool wide: width >= 790 && height >= 380
        anchors.centerIn: parent
        scale: root.revealed ? root.page ? 0.95 : 1 : 0.89
        opacity: root.page ? 0.28 : 1
        enabled: !root.page
        Behavior on scale {
            NumberAnimation {
                duration: Preferences.ms(380)
                easing.type: Easing.OutCubic
            }
        }
        Behavior on opacity {
            NumberAnimation {
                duration: Preferences.ms(180)
            }
        }
        Row {
            id: top
            anchors.horizontalCenter: parent.horizontalCenter
            spacing: 8
            Chip {
                visible: !!root.category || !!root.folder || root.hiddenMode
                text: "‹  " + (root.category || root.folder || "Hidden")
                onClicked: root.back()
            }
            Field {
                id: search
                width: Math.max(135, root.width * 0.18)
                height: Math.max(25, 31 * root.density)
                font.pixelSize: Math.max(11, 13 * root.density)
                placeholderText: "⌕  Search"
                onAccepted: root.activate(root.selected)
                Keys.priority: Keys.BeforeItem
                Keys.onPressed: event => {
                    let step = 0;
                    if (event.key === Qt.Key_Down)
                        step = grid.columns;
                    if (event.key === Qt.Key_Up)
                        step = -grid.columns;
                    if (event.key === Qt.Key_Left && !text)
                        step = -1;
                    if (event.key === Qt.Key_Right && !text)
                        step = 1;
                    if (!step)
                        return;
                    root.keyboardSelecting = true;
                    root.selection = Math.max(0, Math.min(root.cells.length - 1, root.selection + step));
                    grid.positionViewAtIndex(root.selection, GridView.Contain);
                    event.accepted = true;
                }
            }
        }
        Chip {
            id: toolsButton
            anchors.right: parent.right
            anchors.top: parent.top
            width: Math.max(28, 34 * root.density)
            height: width
            text: "•••"
            onClicked: toolsMenu.open()
            Menu {
                id: toolsMenu
                x: toolsButton.width - width
                y: toolsButton.height + 6
                width: Math.max(190, 210 * root.density)
                padding: 6
                background: Rectangle {
                    radius: 14
                    color: "#f21b1b22"
                    border.color: "#40ffffff"
                }
                Repeater {
                    model: [
                        [root.categoryMode ? "App grid" : "Categories", "categories"],
                        ["Spaces", "Spaces"], ["Add widget", "Widgets"],
                        ["Appearance", "Settings"], ["Music", "Music"],
                        ["Hidden apps", "hidden"], ["Run group", "run"]
                    ]
                    delegate: MenuItem {
                        required property var modelData
                        text: modelData[0]
                        enabled: modelData[1] !== "run" || root.layout.workflow.length > 0
                        contentItem: LabelText { text: parent.text; leftPadding: 10 }
                        background: Rectangle { radius: 8; color: parent.highlighted ? "#35ffffff" : "transparent" }
                        onTriggered: {
                            const action = modelData[1];
                            toolsMenu.close();
                            if (action === "categories")
                                root.toggleCategories();
                            else if (action === "hidden") {
                                root.categoryMode = false;
                                root.category = "";
                                root.folder = "";
                                root.hiddenMode = true;
                                search.clear();
                            } else if (action === "run")
                                root.launchGroup();
                            else
                                root.page = action;
                        }
                    }
                }
            }
        }
        WidgetRow {
            id: widgets
            anchors.top: top.bottom
            anchors.topMargin: root.height * 0.085
            width: visible && body.wide ? Math.min(Preferences.get("width") * root.density, body.width * 0.23, (height - Math.max(0, Math.min(root.layout.widgets.length, 3) - 1) * spacing) / Math.min(3.18, Math.max(1, root.layout.widgets.length + (root.layout.widgets.includes("Music") ? 0.18 : 0)))) : parent.width
            vertical: body.wide
            desk: root
            visible: !root.query && !root.folder && !root.hiddenMode && !root.categoryMode && body.height > 330 && root.layout.widgets.length > 0
            height: visible ? (vertical ? Math.max(0, body.height - root.height * 0.16) : Math.min(150 * root.density, body.height * 0.25)) : 0
        }
        GridView {
            id: grid
            readonly property int columns: Math.max(1, Math.min(root.showingCategories ? 4 : 6, Math.floor(width / (root.showingCategories ? 168 * root.density : root.size + 2 * root.gap * root.density))))
            anchors {
                top: widgets.visible && !widgets.vertical ? widgets.bottom : top.bottom
                topMargin: widgets.visible && !widgets.vertical ? 18 : root.height * (root.showingCategories ? 0.17 : 0.085)
                left: widgets.visible && widgets.vertical ? widgets.right : parent.left
                leftMargin: widgets.visible && widgets.vertical ? 18 * root.density : root.showingCategories ? body.width * 0.12 : 0
                right: parent.right
                rightMargin: root.showingCategories ? body.width * 0.12 : 0
                bottom: parent.bottom
                bottomMargin: 24 * root.density
            }
            clip: true
            cellWidth: Math.floor(width / columns)
            readonly property int rows: Math.max(1, Math.floor(height / (root.size + Math.max(40, root.gap + 16))))
            cellHeight: root.showingCategories ? Math.min(175 * root.density, Math.max(100, cellWidth * 0.75)) : Math.max(74 * root.density, Math.min(root.height * 0.16, root.size + 48 * root.density))
            snapMode: GridView.SnapToRow
            boundsBehavior: Flickable.StopAtBounds
            model: root.cells
            currentIndex: root.selection
            keyNavigationEnabled: false
            delegate: AppTile {
                id: tile
                width: grid.cellWidth
                height: grid.cellHeight
                desk: root
                iconSize: root.showingCategories ? Math.min(grid.cellWidth - 14 * root.density, 190 * root.density) : Math.min(root.size, grid.cellWidth * 0.66, Math.max(16, grid.cellHeight - 28 * root.density))
                categoryCard: root.showingCategories
                opacity: 0
                Component.onCompleted: entrance.start()
                transform: Translate {
                    id: arrival
                    y: 0
                }
                SequentialAnimation {
                    id: entrance
                    PauseAnimation {
                        duration: Preferences.ms(Math.min(140, (tile.index % grid.columns) * 16))
                    }
                    ParallelAnimation {
                        NumberAnimation {
                            target: tile
                            property: "opacity"
                            to: 1
                            duration: Preferences.ms(190)
                            easing.type: Easing.OutCubic
                        }
                        NumberAnimation {
                            target: arrival
                            property: "y"
                            from: 14
                            to: 0
                            duration: Preferences.ms(320)
                            easing.type: Easing.OutBack
                            easing.overshoot: 0.65
                        }
                    }
                }
                onMoved: to => {
                    const ids = L.move(root.cells.map(c => c.id), index, to);
                    root.update({
                        order: ids.concat(root.layout.order.filter(x => !ids.includes(x)))
                    });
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
    }
    Loader {
        anchors.fill: parent
        active: root.page !== ""
        sourceComponent: root.page === "Music" ? music : editor
        Component {
            id: music
            Player {
                owner: "desktop-launcher-" + root.output
                onClose: root.page = ""
            }
        }
        Component {
            id: editor
            Editor {
                desk: root
                onClose: root.page = ""
            }
        }
    }
}
