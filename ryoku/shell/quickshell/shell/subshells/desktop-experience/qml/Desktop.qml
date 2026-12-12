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
    function appearance(key) {
        return layout.appearance?.[key] ?? Preferences.get(key)
    }
    property string folder: ""
    property bool hiddenMode: false
    property bool categoryMode: false
    property string category: ""
    property var editing: null
    property string page: ""
    property string widgetToken: ""
    function patchCard(token,fields){
        update({cards:Object.assign({},layout.cards,{[token]:Object.assign({},layout.cards?.[token],fields)})})
    }
    readonly property bool sidePanel:page==="Widgets"||page==="Settings"
    readonly property string query: search.text.trim()
    readonly property bool files: query.startsWith("/")
    readonly property var categoryCards: categoryMode && !query ? L.categories(DesktopEntries.applications.values, layout) : []
    readonly property bool showingCategories: categoryMode && !category && !query
    readonly property var cells: files ? finder.matches : categoryMode && !query ? (category ? categoryCards.find(c => c.name === category)?.children || [] : categoryCards) : L.apps(DesktopEntries.applications.values, layout, query, folder, hiddenMode)
    readonly property var selected: cells[selection]
    readonly property string result: L.calculate(query)
    readonly property real density: Math.max(0.65, Math.min(width / 1440, height / 850))
    readonly property int size: Math.round(appearance("size") * density)
    readonly property int gap: appearance("gap")
    property var marked: []
    property bool selecting: false
    property bool editMode: false
    function mark(app) {
        if (!app?.entry)
            return
        selecting = true
        marked = L.toggle(marked, app.id)
    }
    function finishBatch(action) {
        if (action && marked.length) {
            Preferences.previous = Preferences.data
            update(L.batch(layout, marked, action, folderName.text))
        }
        marked = []
        selecting = false
        folderName.clear()
        search.forceActiveFocus()
    }
    property int selection: 0
    property bool keyboardSelecting: false
    property bool entered: false
    readonly property bool revealed: entered && opened
    opacity: revealed ? 1 : 0
    Behavior on opacity {
        NumberAnimation {
            duration: Preferences.ms(360)
            easing.type: Easing.InOutQuad
        }
    }
    Component.onCompleted: {
        entered = true;
        search.forceActiveFocus();
    }
    onOpenedChanged: {
        if (opened) search.forceActiveFocus();
        else editMode = false;
    }
    onCellsChanged: {
        selection = 0;
        keyboardSelecting = false;
        if (grid)
            grid.currentIndex=0;
    }
    onPageChanged: if (!page)
        search.forceActiveFocus()
    function reorder(ids,to) {
        update({order:ids.concat(layout.order.filter(k=>!ids.includes(k)))})
        Qt.callLater(function(){
            selection=to
            grid.reveal(to)
        })
    }
    function update(changes) {
        const next = profile.layouts.slice();
        next[profile.index] = Object.assign({}, layout, changes);
        Preferences.setScreen(output, {
            index: profile.index,
            layouts: next
        });
    }
    function switchTo(i) {
        finishBatch("")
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
        if (selecting) {
            mark(app)
            return
        }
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
        else if (selecting)
            finishBatch("")
        else if (editMode)
            editMode = false;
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
        sequence: "Ctrl+Space"
        enabled: !root.page && !!root.selected?.entry
        onActivated: root.mark(root.selected)
    }
    Shortcut {
        sequence: "Ctrl+G"
        enabled: !root.page && !root.selecting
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
    readonly property bool optical: !!appearance("glass") && Preferences.quality === 2 && GraphicsInfo.api !== GraphicsInfo.Software
    readonly property bool glassReady: !Perf.blurDisabled && GraphicsInfo.api !== GraphicsInfo.Software
    property alias background: back
    property alias overlayBackground: sceneLayer
    readonly property real revealScale: body.scale
    Item {
        id: sceneLayer
        anchors.fill: parent
        layer.enabled: root.glassReady && (toolsMenu.visible || !!root.page)
        layer.textureSize: Qt.size(Math.max(1,Math.round(width*.75)),Math.max(1,Math.round(height*.75)))
        layer.mipmap: true
    Backdrop {
        id: back
        layer.enabled: root.glassReady
        layer.textureSize: Qt.size(Math.max(1, Math.round(width * .67)), Math.max(1, Math.round(height * .67)))
        anchors.fill: parent
        blurAmount: root.appearance("wallpaperBlur") / 100
        source: wall.wallpaperUrl
        video: wall.videoPaused ? "" : wall.videoUrl
        fit: wall.fit
    }
    MouseArea {
        anchors.fill: parent
        acceptedButtons: Qt.LeftButton | Qt.RightButton
        onClicked: mouse => {
            if (mouse.button === Qt.RightButton)
                toolsMenu.popup();
            else if (!root.editMode)
                root.back();
        }
    }
    Item {
        id: body
        width: parent.width * 0.92
        height: parent.height * 0.90
        readonly property bool wide: width >= 790 && height >= 380
        anchors.centerIn: parent
        scale: root.revealed ? root.page && !root.sidePanel ? 0.97 : 1 : 0.94
        opacity: root.page && !root.sidePanel ? 0.28 : 1
        enabled: !root.page
        Behavior on scale {
            NumberAnimation {
                duration: Preferences.ms(460)
                easing.type: Easing.OutCubic
            }
        }
        Behavior on opacity {
            NumberAnimation {
                duration: Preferences.ms(300)
                easing.type: Easing.InOutQuad
            }
        }
        Row {
            id: top
            anchors.horizontalCenter: parent.horizontalCenter
            spacing: 8
            Chip {
                visible: !root.selecting && (!!root.category || !!root.folder || root.hiddenMode)
                text: "‹  " + (root.category || root.folder || "Hidden")
                onClicked: root.back()
            }
            Field {
                id: search
                glassSample: back
                visible: !root.selecting
                width: Math.max(135, root.width * 0.18)
                height: Math.max(25, 31 * root.density)
                font.pixelSize: Math.max(11, 13 * root.density)
                placeholderText: "⌕  Search"
                onAccepted: root.activate(root.selected)
                Keys.priority: Keys.BeforeItem
                Keys.onPressed: event => {
                    if(event.key===Qt.Key_PageDown||event.key===Qt.Key_PageUp){
                        grid.turn(event.key===Qt.Key_PageDown?1:-1)
                        event.accepted=true
                        return
                    }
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
                    grid.reveal(root.selection);
                    event.accepted = true;
                }
            }
            Flow {
                visible: root.selecting
                width: Math.min(640, body.width - 8)
                spacing: 6
                Field {
                    id: folderName
                    width: Math.min(166, parent.width)
                    height: 36
                    placeholderText: root.marked.length + " selected · Folder"
                    onAccepted: if (text.trim() && root.marked.length) root.finishBatch("folder")
                }
                Chip {
                    text: "Group"
                    enabled: !!folderName.text.trim() && root.marked.length > 0
                    onClicked: root.finishBatch("folder")
                }
                Chip {
                    text: "Ungroup"
                    enabled: root.marked.some(id => !!root.layout.group[id])
                    onClicked: root.finishBatch("ungroup")
                }
                Chip {
                    text: root.hiddenMode ? "Show" : "Hide"
                    enabled: root.marked.length > 0
                    onClicked: root.finishBatch(root.hiddenMode ? "show" : "hide")
                }
                Chip {
                    text: "Add to workflow"
                    enabled: root.marked.length > 0
                    onClicked: root.finishBatch("workflow")
                }
                Chip {
                    text: "Cancel"
                    onClicked: root.finishBatch("")
                }
            }
        }
        Chip {
            anchors.right: toolsButton.left
            anchors.rightMargin: 8
            anchors.top: parent.top
            visible: root.editMode
            text: "Done"
            height: toolsButton.height
            onClicked: root.editMode = false
        }
        Chip {
            id: toolsButton
            glassSample: back
            visible: !root.selecting
            anchors.right: parent.right
            anchors.top: parent.top
            width: Math.max(28, 34 * root.density)
            height: width
            text: "≡"
            onClicked: toolsMenu.open()
            GlassMenu {
                id: toolsMenu
                sample: sceneLayer
                x: toolsButton.width - width
                y: toolsButton.height + 6
                width: Math.max(190, 210 * root.density)
                padding: 6
                Repeater {
                    model: [
                        [root.editMode ? "Done editing" : "Edit layout", "edit"],
                        [root.categoryMode ? "App grid" : "Categories", "categories"],
                        ["Select apps", "select"], ["Spaces", "Spaces"], ["Add widget", "Widgets"], ["Dock settings","Dock settings"],
                        ["Appearance", "Settings"], ["Music", "Music"],
                        ["Hidden apps", "hidden"], ["Run group", "run"]
                    ]
                    delegate: MenuItem {
                        required property var modelData
                        text: modelData[0]
                        height: 33
                        enabled: modelData[1] !== "run" || root.layout.workflow.length > 0
                        contentItem: Row {
                            spacing:10
                            LabelText {
                                width:24;height:33;horizontalAlignment:Text.AlignHCenter
                                text:({edit:"✎",categories:"▦",select:"✓",Spaces:"▱",Widgets:"+","Dock settings":"▤",Settings:"⚙",Music:"♫",hidden:"◌",run:"▶"})[modelData[1]]||""
                                font.pixelSize:15;color:"#dcffffff"
                            }
                            LabelText {text:modelData[0];height:33;font.pixelSize:13}
                        }
                        background: Rectangle { radius: 8; color: parent.highlighted ? "#35ffffff" : "transparent" }
                        onTriggered: {
                            const action = modelData[1];
                            toolsMenu.close();
                            if (action === "edit") {
                                root.editMode = !root.editMode;
                            } else if (action === "select") {
                                root.selecting = true
                                root.categoryMode = false
                                root.category = ""
                                if (root.files) search.clear()
                            } else if (action === "categories")
                                root.toggleCategories();
                            else if (action === "hidden") {
                                root.categoryMode = false;
                                root.category = "";
                                root.folder = "";
                                root.hiddenMode = true;
                                search.clear();
                            } else if (action === "run")
                                root.launchGroup();
                            else {
                                if (action === "Widgets") root.editMode = true;
                                root.widgetToken=""; root.page = action;
                            }
                        }
                    }
                }
            }
        }
        LaunchGrid {
            id:grid
            desk:root
            anchors {top:top.bottom;topMargin:root.height*.018;bottom:parent.bottom;bottomMargin:20;left:parent.left;right:parent.right}
        }
        Row {
            anchors.horizontalCenter:parent.horizontalCenter
            anchors.bottom:parent.bottom
            spacing:7
            Repeater {
                model:grid.count
                delegate:Rectangle {
                    required property int index
                    height:7;width:7;radius:4;color:index===grid.currentIndex?"white":"#66ffffff"
                    TapHandler{onTapped:grid.turn(index-grid.currentIndex)}
                }
            }
        }
        LabelText {
            anchors.centerIn:parent
            visible:!root.cells.length&&(!grid.cards||!root.layout.widgets.length)
            text:root.result?"= "+root.result:root.files?finder.error||(finder.query.length<2?"Type a filename":"No matches"):"No apps"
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
