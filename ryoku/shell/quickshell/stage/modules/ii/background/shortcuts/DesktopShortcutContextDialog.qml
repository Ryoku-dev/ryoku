pragma ComponentBehavior: Bound

import QtQuick
import QtQuick.Layouts
import Quickshell
import Lithic as L
import Ryoku.Ui.Singletons
import stage.services
import stage.modules.common
import stage.modules.common.widgets

ItemContextDialog {
    id: root
    required property var entry
    required property string screenName
    property string page: ""
    property string memberId: ""
    property string pendingAction: ""
    // >1 when the menu was opened on an icon inside a multi-selection: the
    // destructive action then speaks for the whole set, the rest for the
    // clicked entry alone.
    property int selectionCount: 1
    // The ids the selection pages act on: the whole selection when the menu
    // opened on a selected icon, else the clicked one alone.
    property var selectedIds: []
    // Other outputs the icons can be sent to.
    readonly property var otherScreens: Quickshell.screens.filter(s => s.name !== root.screenName)
    readonly property bool writable: Persistent.ready && !Persistent.blockWrites
    readonly property var member: (entry.apps ?? []).find(app => app.id === memberId) ?? null
    readonly property var otherFolders: DesktopShortcuts.folders(root.screenName)
        .filter(folder => folder.id !== root.entry.id)

    title: entry.name || entry.id || ""
    subtitle: root.selectionCount > 1 ? Translation.tr("%1 items selected").arg(String(root.selectionCount))
        : entry.path || (entry.type === "group"
            ? (entry.stack ? Translation.tr("Stack") : Translation.tr("Folder"))
            : entry.type === "url" ? Translation.tr("Web link") : Translation.tr("Application"))
    iconSymbol: entry.type === "group" ? "folder" : ""
    iconSource: entry.type === "group" ? "" : Quickshell.iconPath(entry.icon || (entry.type === "directory"
        ? "folder" : entry.type === "url" ? "internet-web-browser" : "text-x-generic"), "image-missing")

    // Windows-like contextual actions. The source stays untouched: the
    // clipboard receives data via wl-copy with single-quote escaping.
    function copyText(text) {
        if (!text)
            return;
        Quickshell.execDetached(["bash", "-c", `printf '%s' '${StringUtils.shellSingleQuoteEscape(text)}' | wl-copy`]);
    }
    function revealInFolder() {
        const target = root.entry.path;
        if (!target)
            return;
        if (root.entry.type === "directory")
            Spawn.runApp(["xdg-open", target], { label: "folder" });
        else
            Spawn.runApp(["xdg-open", target.substring(0, target.lastIndexOf("/") + 1) || "/"], { label: "folder" });
        root.dismiss();
    }
    // A copy answers in place before the menu goes: the row fills, its icon
    // turns into a check and its label says so, long enough to be read.
    function confirmCopy(id) {
        root.confirmAction(id, Translation.tr("Copied"));
        copiedDismiss.restart();
    }
    Timer {
        id: copiedDismiss
        interval: 850
        onTriggered: root.dismiss()
    }

    // File managers expect a URI list; a web shortcut is already a URI.
    function copyItemReference() {
        const target = root.entry.path;
        if (!target)
            return;
        root.copyText(root.entry.type === "url" ? target
            : "file://" + encodeURI(target).replace(/#/g, "%23").replace(/\?/g, "%3F"));
    }
    actions: [
        { id: "open", text: entry.type === "group"
            ? (entry.stack ? Translation.tr("Open stack") : Translation.tr("Open folder"))
            : Translation.tr("Open"),
            icon: entry.type === "group" ? "apps" : "open_in_new", submenu: entry.type === "group" },
        { id: "rename", text: entry.type === "group"
            ? (entry.stack ? Translation.tr("Rename stack") : Translation.tr("Rename folder"))
            : Translation.tr("Rename shortcut"), icon: "edit", submenu: true, enabled: root.writable },
        { id: "details", text: Translation.tr("Details"), icon: "info", submenu: true },
        { id: "reveal", text: Translation.tr("Show in folder"), icon: "folder_open",
            visible: entry.path !== "" && entry.type !== "url" },
        { id: "copyName", text: Translation.tr("Copy name"), icon: "content_copy", visible: entry.name !== "" },
        { id: "copyPath", text: entry.type === "url" ? Translation.tr("Copy URL") : Translation.tr("Copy path"),
            icon: "content_paste", visible: entry.path !== "" },
        { id: "copyItem", text: Translation.tr("Copy"), icon: "file_copy", visible: entry.path !== "" },
        { id: "arrange", text: Translation.tr("Arrange selection"), icon: "align_horizontal_left",
            submenu: true, visible: root.selectionCount > 1, enabled: root.writable },
        { id: "screen", text: root.selectionCount > 1 ? Translation.tr("Move selection to screen")
            : Translation.tr("Move to screen"), icon: "screen_share",
            submenu: true, visible: root.otherScreens.length > 0, enabled: root.writable },
        { id: "remove", text: root.selectionCount > 1 ? Translation.tr("Remove selected items")
            : Translation.tr("Remove from desktop"), icon: "remove_circle_outline",
            destructive: true, enabled: root.writable }
    ].filter(action => action.visible !== false)
    pageComponent: page === "rename" ? renamePage : page === "members" ? membersPage
        : page === "add" ? addPage : page === "member" ? memberPage : page === "moveMember" ? moveMemberPage
        : page === "details" ? detailsPage : page === "arrange" ? arrangePage
        : page === "screen" ? screenPage : null
    pageDepth: page === "" ? 0
        : (page === "add" || page === "member" ? 2 : page === "moveMember" ? 3 : 1)
    onBackRequested: root.back()
    function back() {
        root.page = root.page === "moveMember" ? "member"
            : root.page === "add" || root.page === "member" ? "members" : "";
    }
    function launch(item) {
        DesktopShortcuts.launch(item);
        root.dismiss();
    }
    onActionTriggered: actionId => {
        if (actionId === "open") {
            if (root.entry.type === "group")
                root.page = "members";
            else
                root.launch(root.entry);
        } else if (actionId === "remove") {
            root.pendingAction = "remove";
            root.dismiss();
        } else if (actionId === "reveal") {
            root.revealInFolder();
        } else if (actionId === "copyName") {
            root.copyText(root.entry.name || "");
            root.confirmCopy(actionId);
        } else if (actionId === "copyPath") {
            root.copyText(root.entry.path || "");
            root.confirmCopy(actionId);
        } else if (actionId === "copyItem") {
            root.copyItemReference();
            root.confirmCopy(actionId);
        } else {
            root.page = actionId;
        }
    }

    // The pages' parts wear the card's Lithic menu look: rows hover and press
    // on the menu plane, a back control heads each page.
    component PageHeader: Item {
        id: header
        property string title: ""
        signal backRequested()
        Layout.fillWidth: true
        implicitHeight: L.LithicTokens.size.menuItem

        L.CutRect {
            id: backButton
            anchors.left: parent.left
            anchors.verticalCenter: parent.verticalCenter
            width: L.LithicTokens.size.menuItem
            height: L.LithicTokens.size.menuItem
            cut: 0
            fill: backTap.pressed ? L.Lithic.pressRow(L.Lithic.stone4, 1)
                : backHover.hovered ? L.Lithic.hoverPlane(L.Lithic.stone4, 1) : "transparent"
            L.ChiselColorBehavior on fill {
                duration: backHover.hovered ? L.LithicTokens.motion.hoverIn : L.LithicTokens.motion.hoverOut
            }
            L.Glyph {
                anchors.centerIn: parent
                name: "arrow_back"
                size: L.LithicTokens.size.menuIcon
                ink: L.Lithic.fg2
            }
            HoverHandler {
                id: backHover
                cursorShape: Qt.PointingHandCursor
            }
            TapHandler {
                id: backTap
                onTapped: header.backRequested()
            }
        }
        L.Label {
            anchors.left: backButton.right
            anchors.leftMargin: L.LithicTokens.size.menuIconGap
            anchors.right: parent.right
            anchors.verticalCenter: parent.verticalCenter
            text: header.title
            typeRole: "label"
        }
        onBackRequested: root.back()
    }

    component MenuField: L.TextField {
        id: field
        property bool inputEnabled: true
        function focusField(all: bool): void {
            field.forceActiveFocus();
            if (all)
                field.selectAll();
        }
        enabled: inputEnabled
        Layout.fillWidth: true
    }

    component Hint: L.Label {
        Layout.fillWidth: true
        Layout.leftMargin: L.LithicTokens.size.menuDividerInset
        typeRole: "detail"
        wrapMode: Text.Wrap
    }

    component MenuRow: Item {
        id: menuRow
        property string symbol: ""
        property string title: ""
        property string subtitle: ""
        property url iconSource: ""
        property string trailingKind: "none"
        property bool destructive: false
        property bool rowEnabled: true
        property bool first: false
        property bool last: false
        signal activated()
        Layout.fillWidth: true
        implicitHeight: L.LithicTokens.size.menuItem
            + (subtitle === "" ? 0 : L.LithicTokens.size.menuPaddingVertical * 2)
        activeFocusOnTab: rowEnabled
        readonly property color ink: !rowEnabled ? L.Lithic.fg3
            : destructive ? L.Lithic.jasper : L.Lithic.fg

        L.CutRect {
            anchors.fill: parent
            cut: 0
            fill: rowTap.pressed ? L.Lithic.pressRow(L.Lithic.stone4, 1)
                : rowHover.hovered ? L.Lithic.hoverPlane(L.Lithic.stone4, 1) : "transparent"
            L.ChiselColorBehavior on fill {
                duration: rowHover.hovered ? L.LithicTokens.motion.hoverIn : L.LithicTokens.motion.hoverOut
            }
        }
        L.FocusRing {
            x: -outset
            y: -outset
            width: parent.width + outset * 2
            height: parent.height + outset * 2
            keyboardFocusVisible: menuRow.activeFocus
            cut: 0
        }
        Image {
            id: rowImage
            anchors.left: parent.left
            anchors.leftMargin: L.LithicTokens.size.menuInset
            anchors.verticalCenter: parent.verticalCenter
            width: L.LithicTokens.size.menuIcon
            height: L.LithicTokens.size.menuIcon
            sourceSize: Qt.size(width, height)
            source: menuRow.iconSource
            visible: source.toString().length > 0
            fillMode: Image.PreserveAspectFit
        }
        L.Glyph {
            anchors.centerIn: rowImage
            visible: !rowImage.visible
            name: menuRow.symbol
            size: L.LithicTokens.size.menuIcon
            ink: !menuRow.rowEnabled ? L.Lithic.fg3
                : menuRow.destructive ? L.Lithic.jasper : L.Lithic.fg2
        }
        Column {
            anchors.left: rowImage.right
            anchors.leftMargin: L.LithicTokens.size.menuIconGap
            anchors.right: rowTail.left
            anchors.rightMargin: L.LithicTokens.size.menuShortcutGap
            anchors.verticalCenter: parent.verticalCenter
            L.Label {
                width: parent.width
                text: menuRow.title
                typeRole: "label"
                ink: menuRow.ink
            }
            L.Label {
                width: parent.width
                visible: menuRow.subtitle !== ""
                text: menuRow.subtitle
                typeRole: "detail"
                inkRole: "fg3"
            }
        }
        L.Label {
            id: rowTail
            anchors.right: parent.right
            anchors.rightMargin: L.LithicTokens.size.menuInset
            anchors.verticalCenter: parent.verticalCenter
            text: menuRow.trailingKind === "chevron" ? "›" : ""
            typeRole: "monoSm"
            inkRole: "fg3"
        }
        HoverHandler {
            id: rowHover
            enabled: menuRow.rowEnabled
            cursorShape: Qt.PointingHandCursor
        }
        TapHandler {
            id: rowTap
            enabled: menuRow.rowEnabled
            onTapped: menuRow.activated()
        }
        Keys.onPressed: event => {
            if ((event.key === Qt.Key_Return || event.key === Qt.Key_Enter
                || event.key === Qt.Key_Space) && !event.isAutoRepeat) {
                menuRow.activated();
                event.accepted = true;
            }
        }
    }

    Component {
        id: renamePage
        ColumnLayout {
            spacing: Tokens.s1
            PageHeader {
                title: root.entry.type === "group"
                    ? (root.entry.stack ? Translation.tr("Rename stack") : Translation.tr("Rename folder"))
                    : Translation.tr("Rename shortcut")
            }
            Hint {
                text: root.entry.type === "group"
                    ? (root.entry.stack ? Translation.tr("Choose a name for this stack")
                        : Translation.tr("Choose a name for this folder"))
                    : Translation.tr("Only the shortcut label changes")
            }
            MenuField {
                id: renameField
                Layout.bottomMargin: L.LithicTokens.size.menuPaddingVertical
                text: root.entry.name || ""
                inputEnabled: root.writable
                onAccepted: saveName.activated()
                Component.onCompleted: renameField.focusField(true)
            }
            MenuRow {
                id: saveName
                symbol: "check"
                title: Translation.tr("Save")
                rowEnabled: root.writable && renameField.text.trim().length > 0
                onActivated: {
                    if (!rowEnabled)
                        return;
                    DesktopShortcuts.rename(root.screenName, root.entry.id, renameField.text);
                    root.page = "";
                }
            }
        }
    }
    Component {
        id: membersPage
        ColumnLayout {
            id: membersColumn
            spacing: Tokens.s1
            readonly property var apps: root.entry.apps ?? []
            PageHeader { title: root.entry.name || Translation.tr("Folder") }
            MenuRow {
                visible: !root.entry.stack || root.entry.stack === "app"
                symbol: "add"
                title: Translation.tr("Add apps")
                trailingKind: "chevron"
                first: true
                last: membersColumn.apps.length === 0
                rowEnabled: root.writable
                onActivated: root.page = "add"
            }
            Repeater {
                model: membersColumn.apps
                delegate: MenuRow {
                    required property var modelData
                    required property int index
                    title: modelData.name
                    iconSource: Quickshell.iconPath(modelData.icon, "image-missing")
                    trailingKind: "chevron"
                    first: false
                    last: index === membersColumn.apps.length - 1
                    onActivated: {
                        root.memberId = modelData.id;
                        root.page = "member";
                    }
                }
            }
            Hint {
                Layout.margins: L.LithicTokens.size.menuDividerInset
                visible: membersColumn.apps.length === 0
                text: Translation.tr("This folder is empty.")
            }
        }
    }
    Component {
        id: memberPage
        ColumnLayout {
            spacing: Tokens.s1
            PageHeader { title: root.member?.name ?? "" }
            MenuRow {
                first: true
                last: false
                symbol: "open_in_new"
                title: Translation.tr("Open")
                rowEnabled: root.member !== null
                onActivated: root.launch(root.member)
            }
            MenuRow {
                first: false
                last: false
                visible: DesktopShortcuts.canTakeOut(root.screenName, root.entry.id)
                symbol: "drive_file_move"
                title: Translation.tr("Take out to the desktop")
                rowEnabled: root.writable && root.member !== null
                onActivated: {
                    DesktopShortcuts.takeOut(root.screenName, root.entry.id, root.memberId);
                    root.page = "members";
                }
            }
            MenuRow {
                first: false
                last: false
                symbol: "folder_copy"
                title: Translation.tr("Move to folder")
                trailingKind: "chevron"
                rowEnabled: root.writable && root.member !== null
                onActivated: root.page = "moveMember"
            }
            MenuRow {
                first: false
                last: true
                symbol: "remove_circle_outline"
                title: Translation.tr("Remove from desktop")
                destructive: true
                rowEnabled: root.writable && root.member !== null
                onActivated: {
                    DesktopShortcuts.removeApp(root.screenName, root.memberId);
                    root.page = "members";
                }
            }
        }
    }
    Component {
        id: moveMemberPage
        ColumnLayout {
            spacing: Tokens.s1
            PageHeader { title: Translation.tr("Move to folder") }
            Repeater {
                model: root.otherFolders
                delegate: MenuRow {
                    required property var modelData
                    required property int index
                    first: index === 0
                    last: false
                    symbol: "folder"
                    title: modelData.name
                    subtitle: Translation.tr("%1 apps").arg(String(modelData.count))
                    onActivated: {
                        DesktopShortcuts.moveToFolder(root.screenName, root.entry.id,
                            root.memberId, modelData.id);
                        root.page = "members";
                    }
                }
            }
            MenuRow {
                first: root.otherFolders.length === 0
                last: true
                symbol: "create_new_folder"
                title: Translation.tr("New folder")
                onActivated: {
                    DesktopShortcuts.moveToFolder(root.screenName, root.entry.id,
                        root.memberId, "");
                    root.page = "members";
                }
            }
        }
    }
    Component {
        id: addPage
        ColumnLayout {
            spacing: Tokens.s1
            PageHeader { title: Translation.tr("Add apps") }
            DesktopShortcutAppPicker {
                Layout.fillWidth: true
                screenName: root.screenName
                folderId: root.entry.id
                refreshKey: root.entry
                onDone: root.page = "members"
            }
        }
    }
    Component {
        id: detailsPage
        ColumnLayout {
            spacing: Tokens.s1
            PageHeader { title: Translation.tr("Details") }
            // The item's identity: its icon and kind over its full path.
            RowLayout {
                Layout.fillWidth: true
                Layout.margins: L.LithicTokens.size.menuDividerInset
                spacing: L.LithicTokens.size.menuIconGap
                Item {
                    implicitWidth: L.LithicTokens.size.iconPlaque
                    implicitHeight: L.LithicTokens.size.iconPlaque
                    Image {
                        anchors.fill: parent
                        sourceSize: Qt.size(width, height)
                        source: root.iconSource
                        visible: source.toString().length > 0
                        fillMode: Image.PreserveAspectFit
                    }
                    L.Glyph {
                        anchors.centerIn: parent
                        visible: root.iconSource.toString().length === 0
                        name: root.entry.type === "group" || root.entry.type === "directory" ? "folder"
                            : root.entry.type === "file" ? "description"
                            : root.entry.type === "url" ? "language" : "apps"
                        size: L.LithicTokens.size.iconPlaqueIcon
                        ink: L.Lithic.fg2
                    }
                }
                ColumnLayout {
                    Layout.fillWidth: true
                    spacing: 0
                    L.Label {
                        Layout.fillWidth: true
                        text: root.entry.type === "group"
                            ? (root.entry.stack ? Translation.tr("Stack") : Translation.tr("Folder"))
                            : root.entry.type === "directory" ? Translation.tr("Folder")
                            : root.entry.type === "file" ? Translation.tr("File")
                            : root.entry.type === "url" ? Translation.tr("Web link") : Translation.tr("Application")
                        typeRole: "label"
                    }
                    L.Label {
                        Layout.fillWidth: true
                        text: root.entry.path || root.entry.id || ""
                        typeRole: "monoSm"
                        inkRole: "fg3"
                        wrapMode: Text.WrapAnywhere
                        elide: Text.ElideNone
                        lineHeightMode: Text.ProportionalHeight
                        lineHeight: 1
                    }
                }
            }
        }
    }

    // A square tool on the menu plane, for the align strip.
    component ToolButton: L.CutRect {
        id: tool
        property string symbol: ""
        property string tip: ""
        signal clicked()
        Layout.fillWidth: true
        implicitHeight: L.LithicTokens.size.menuItem
        cut: L.LithicTokens.cut.small
        strokeColor: L.Lithic.vein
        strokeWidth: L.LithicTokens.size.hairline
        fill: toolTap.pressed ? L.Lithic.pressRow(L.Lithic.stone4, 1)
            : toolHover.hovered ? L.Lithic.hoverPlane(L.Lithic.stone4, 1) : "transparent"
        L.ChiselColorBehavior on fill {
            duration: toolHover.hovered ? L.LithicTokens.motion.hoverIn : L.LithicTokens.motion.hoverOut
        }
        L.Glyph {
            anchors.centerIn: parent
            name: tool.symbol
            size: L.LithicTokens.size.menuIcon
            ink: L.Lithic.fg2
            scale: toolTap.pressed ? 0.9 : 1
            Behavior on scale {
                NumberAnimation { duration: L.LithicTokens.motion.hoverIn; easing.type: Easing.OutCubic }
            }
        }
        HoverHandler {
            id: toolHover
            cursorShape: Qt.PointingHandCursor
        }
        TapHandler {
            id: toolTap
            onTapped: tool.clicked()
        }
    }

    Component {
        id: arrangePage
        ColumnLayout {
            spacing: Tokens.s1
            readonly property var ids: root.selectedIds
            PageHeader { title: Translation.tr("Arrange %1 items").arg(String(root.selectionCount)) }
            Hint {
                text: Translation.tr("Align")
            }
            GridLayout {
                Layout.fillWidth: true
                Layout.bottomMargin: L.LithicTokens.size.menuPaddingVertical
                columns: 3
                rowSpacing: L.LithicTokens.size.catalogueGridGap
                columnSpacing: L.LithicTokens.size.catalogueGridGap
                Repeater {
                    model: [
                        { mode: "left", symbol: "align_horizontal_left", tip: Translation.tr("Align left") },
                        { mode: "hcenter", symbol: "align_horizontal_center", tip: Translation.tr("Align centers horizontally") },
                        { mode: "right", symbol: "align_horizontal_right", tip: Translation.tr("Align right") },
                        { mode: "top", symbol: "align_vertical_top", tip: Translation.tr("Align top") },
                        { mode: "vcenter", symbol: "align_vertical_center", tip: Translation.tr("Align centers vertically") },
                        { mode: "bottom", symbol: "align_vertical_bottom", tip: Translation.tr("Align bottom") }
                    ]
                    delegate: ToolButton {
                        required property var modelData
                        symbol: modelData.symbol
                        tip: modelData.tip
                        onClicked: DesktopShortcuts.alignSelection(root.screenName, root.selectedIds, modelData.mode)
                    }
                }
            }
            MenuRow {
                first: true
                last: false
                symbol: "horizontal_distribute"
                title: Translation.tr("Distribute horizontally")
                onActivated: DesktopShortcuts.distributeSelection(root.screenName, root.selectedIds, "horizontal")
            }
            MenuRow {
                first: false
                last: false
                symbol: "vertical_distribute"
                title: Translation.tr("Distribute vertically")
                onActivated: DesktopShortcuts.distributeSelection(root.screenName, root.selectedIds, "vertical")
            }
            MenuRow {
                first: false
                last: false
                symbol: "view_agenda"
                title: Translation.tr("Stack in a column")
                onActivated: DesktopShortcuts.stackSelection(root.screenName, root.selectedIds, "column")
            }
            MenuRow {
                first: false
                last: !groupRow.visible
                symbol: "view_column"
                title: Translation.tr("Stack in a row")
                onActivated: DesktopShortcuts.stackSelection(root.screenName, root.selectedIds, "row")
            }
            MenuRow {
                id: groupRow
                first: false
                last: true
                visible: DesktopShortcuts.canGroup(root.screenName, root.selectedIds)
                symbol: "create_new_folder"
                title: Translation.tr("Put in a new folder")
                onActivated: {
                    DesktopShortcuts.groupSelection(root.screenName, root.selectedIds);
                    root.dismiss();
                }
            }
        }
    }
    Component {
        id: screenPage
        ColumnLayout {
            spacing: Tokens.s1
            PageHeader { title: Translation.tr("Move to screen") }
            Repeater {
                model: root.otherScreens
                delegate: MenuRow {
                    required property var modelData
                    required property int index
                    first: index === 0
                    last: index === root.otherScreens.length - 1
                    symbol: "monitor"
                    title: modelData.name
                    subtitle: modelData.model ?? ""
                    trailingKind: "chevron"
                    onActivated: {
                        const ids = root.selectedIds.length > 0 ? root.selectedIds : [root.entry.id];
                        const from = root.screenName;
                        const to = modelData.name;
                        root.dismiss();
                        Qt.callLater(() => DesktopShortcuts.moveToScreen(from, to, ids));
                    }
                }
            }
        }
    }
}
