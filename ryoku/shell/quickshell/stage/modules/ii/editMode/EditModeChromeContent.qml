import QtQuick
import QtQuick.Layouts
import Quickshell
import Lithic
import stage
import stage.services
import stage.modules.common
import stage.modules.common.widgets
import stage.modules.common.functions

/**
 * Edit Mode's chrome: the toolbar above the shrunk desktop.
 *
 * Everything is placed off `card`, the rectangle the desktop is drawn at -
 * the same arithmetic the desktop's own transform is built out of - so the
 * chrome cannot be a pixel off the thing it frames. That also gives the motion
 * for free and gives it the right shape: `card` is a function of the mode's
 * progress, so the toolbar rises out of the top band exactly as fast as the
 * desktop shrinks away from it. Nothing here carries a Behavior of its own, and
 * must not: a Behavior whose target moves every frame restarts every frame
 * and never ticks.
 *
 * The toolbar owns the display target and catalogue controls. The catalogue
 * opens on the right, into room the geometry has already taken out of the
 * desktop's width.
 */
Item {
    id: root

    // The desktop's rectangle on screen. Defaults to the whole item, so an
    // unconnected instance parks its chrome off the edge rather than somewhere
    // arbitrary.
    property rect card: Qt.rect(0, 0, root.width, root.height)
    // The screen minus what the bar and the dock occupy, interpolated on the
    // same progress as `card`. The toolbar clamps itself to this area and to
    // the card's top edge.
    property rect area: Qt.rect(0, 0, root.width, root.height)
    // The toolbar belongs to the card, not to the empty band above it.  Keep a
    // small clearance from the usable edge and from the drawer when a narrow
    // monitor leaves very little room for the chrome.
    readonly property real toolbarGap: Math.max(4, Math.min(
        Appearance.sizes.editModeEdgeMargin,
        Appearance.rounding.small))
    readonly property real toolbarLeftLimit: root.area.x + root.toolbarGap
    readonly property real toolbarRightLimit: Math.max(root.toolbarLeftLimit,
        (root.drawer.width > 0 ? root.drawer.x : root.area.x + root.area.width)
        - root.toolbarGap)
    readonly property real toolbarAvailableWidth: Math.max(1,
        root.toolbarRightLimit - root.toolbarLeftLimit)
    readonly property var visibleExtraSections: Config.extraSections.filter(
        section => section.hidden !== true)
    // A provider section marked `lead` (Scene) opens the row; the rest follow
    // the built-in catalogues.
    readonly property var leadSections: root.visibleExtraSections.filter(section => section.lead === true)
    readonly property var tailSections: root.visibleExtraSections.filter(section => section.lead !== true)
    // Keep labels at their real size. When the drawer narrows a 1280px screen,
    // low-priority labels fold to icons and stay named by tooltips.
    readonly property bool compactToolbar: root.toolbarAvailableWidth < 1040
        || root.visibleExtraSections.length > 2
    readonly property real toolbarScale: toolbar.implicitWidth > 0
        ? Math.min(1, root.toolbarAvailableWidth / toolbar.implicitWidth) : 1
    readonly property real toolbarVisualWidth: toolbar.implicitWidth * root.toolbarScale
    readonly property real toolbarVisualHeight: toolbar.implicitHeight * root.toolbarScale
    readonly property real toolbarX: Math.max(root.toolbarLeftLimit,
        Math.min(root.toolbarRightLimit - root.toolbarVisualWidth,
            root.card.x + (root.card.width - root.toolbarVisualWidth) / 2))
    readonly property real toolbarTopLimit: root.area.y + root.toolbarGap
    readonly property real toolbarBottomLimit: Math.max(root.toolbarTopLimit,
        root.area.y + root.area.height - root.toolbarVisualHeight - root.toolbarGap)
    readonly property real toolbarYFromCard: root.card.y
        - root.toolbarVisualHeight - root.toolbarGap
    readonly property real toolbarY: Math.max(root.toolbarTopLimit,
        Math.min(root.toolbarBottomLimit, root.toolbarYFromCard))

    signal doneRequested()
    signal undoRequested()
    signal redoRequested()
    signal tabRequested(string tab)
    signal snapToggleRequested()
    signal drawerToggleRequested()
    // The toolbar's second way into the panel: the bar's own quick settings,
    // which are a page of the catalogue rather than a panel of their own.
    signal drawerPageRequested(string section, string page)
    // The drawer's gestures, relayed: the surface owns the geometry and every write.
    signal drawerAddRequested(string widgetId, real dropX, real dropY)
    signal drawerAddWidgetRequested(string widgetId)
    signal drawerBarPlaceRequested(string componentId, string bucket)
    signal drawerBarRemoveRequested(string componentId)
    signal drawerBarDragMoved(string componentId, real x, real y)
    signal drawerBarDropRequested(string componentId, real x, real y)
    signal drawerBarDragCancelled()
    signal drawerAddAppRequested(string appId, real dropX, real dropY)
    signal drawerToggleAppRequested(string appId)
    signal drawerAddAppPairRequested(string firstAppId, string secondAppId, string name)
    signal drawerAddFolderRequested(string folderName, var appsList)
    signal drawerClearHomeScreenAppsRequested()
    signal drawerLockLayoutResetRequested()
    // "widgets", "bar", "dock" or "lockIslands": that surface back to the
    // shell's defaults, as one history entry.
    signal drawerResetRequested(string what)

    // The drawer's reveal, from the same geometry the card is: its width is
    // the drawer's on the drawer's scalar, so the panel slides out of the
    // card's right edge exactly as fast as the desktop makes room for it.
    property rect drawer: Qt.rect(root.width, 0, 0, 0)
    readonly property alias drawerItem: drawerReveal
    // Whether the catalogue's search field holds the keyboard: the surface
    // takes focus for it and gives it straight back.
    readonly property bool drawerSearchFocused: drawerLoader.item ? drawerLoader.item.searchFocused : false
    property string drawerScreenName: ""

    // Published for the surface's input mask: the only pixels of a
    // screen-sized layer surface that may take a click.
    // The layer-shell Region must receive an untransformed item.  The visual
    // toolbar may be scaled on a narrow monitor, but handing that transformed
    // item to Region can make the overlay claim a much larger area and swallow
    // the bar's drag surface.
    readonly property alias toolbarItem: toolbarFrame
    // The guide's card is the other one, while a guided session is on.
    readonly property alias guideItem: guide.cardItem

    // The toolbar's rectangle, for a surface that is not this one. The
    // Welcome's collapsed pill parks beside the toolbar and has no other way
    // to know where it ended up.
    readonly property rect toolbarRect: Qt.rect(root.toolbarX, root.toolbarY,
        root.toolbarVisualWidth, root.toolbarVisualHeight)
    // The chrome only exists on the screen the mode is on, so there is never a
    // second one racing this write.
    onToolbarRectChanged: GlobalStates.editToolbarRect = root.toolbarRect

    // ── The toolbar's cascade ────────────────────────────────────────────────
    // The pill rises out of the band as one piece (its `y` is a function of
    // `card`), and its contents used to arrive with it in a single flat frame:
    // eight controls appearing at once, which reads as a screenshot rather than
    // as a toolbar being handed to you.
    //
    // Derived from `editProgress` rather than animated here, and that is the
    // whole trick. That scalar already carries the mode's clock - one Behavior,
    // in GlobalStates - so a piece's own reveal is arithmetic on it: the piece
    // at slot N waits `N * staggerStep` of the entry and then takes
    // `revealSpan` to arrive. Nothing here holds a timer, nothing restarts, and
    // the cascade plays BACKWARDS on the way out for free, because the same
    // scalar runs back down to zero. An animation of its own could do none of
    // that, and a declarative one whose target moves every frame restarts
    // every frame and never ticks at all (b710ef731).
    readonly property real staggerStep: 0.06
    readonly property real revealSpan: 0.5

    function slotReveal(slot) {
        const t = (GlobalStates.editProgress - slot * root.staggerStep) / root.revealSpan;
        return Math.max(0, Math.min(1, t));
    }

    // Scale rather than an offset: a `y` translate would take the control
    // outside the pill it is arriving into, and the pill does not clip.
    function slotScale(slot) {
        return 0.72 + 0.28 * root.slotReveal(slot);
    }

    // The toolbar's own body, claiming the cursor for the whole of it. Without
    // it the gaps between the buttons - the toolbar's padding and the rules -
    // set no cursor at all, so whatever the last surface asked for stays up
    // and the hand the buttons DO ask for reads as intermittent rather than as
    // the pointer answering the button. `Qt.NoButton` keeps it out of the way
    // of every real click, and it sits under the toolbar so each button's own
    // hand still wins over it.
    MouseArea {
        x: root.toolbarX
        y: root.toolbarY
        width: root.toolbarVisualWidth
        height: root.toolbarVisualHeight
        z: -1
        acceptedButtons: Qt.NoButton
        hoverEnabled: true
        cursorShape: Qt.ArrowCursor
    }

    Item {
        id: toolbarFrame
        x: root.toolbarX
        y: root.toolbarY
        width: root.toolbarVisualWidth
        height: root.toolbarVisualHeight

        // The toolbar plate, in the desktop's style: the pane's plane and
        // stroke, cut or rounded by the library.
        CutRect {
            id: toolbar
            readonly property var planes: Lithic.planes()
            x: 0
            y: 0
            implicitWidth: toolbarRow.implicitWidth + LithicTokens.space.s2 * 2
            implicitHeight: Appearance.sizes.toolbarHeight
            width: implicitWidth
            height: implicitHeight
            scale: root.toolbarScale
            transformOrigin: Item.TopLeft
            cut: LithicTokens.cut.mid
            fill: toolbar.planes.pane
            strokeWidth: 1
            strokeColor: toolbar.planes.paneStroke !== undefined && toolbar.planes.paneStroke !== null
                ? toolbar.planes.paneStroke : Lithic.vein

            component Rule: Rectangle {
                anchors.verticalCenter: parent ? parent.verticalCenter : undefined
                width: 1
                height: 22
                color: Lithic.vein
            }

            Row {
                id: toolbarRow
                anchors.centerIn: parent
                spacing: LithicTokens.space.s1

                // The output name replaces the old one-item Desktop tab. With
                // several outputs it cycles the edit target; with one it
                // remains a stable label for the canvas being framed.
                EditToolButton {
                    id: monitorButton
                    readonly property var screens: Quickshell.screens
                    anchors.verticalCenter: parent.verticalCenter
                    opacity: root.slotReveal(0)
                    scale: root.slotScale(0)
                    glyph: "monitor"
                    text: GlobalStates.editModeMonitor !== ""
                        ? GlobalStates.editModeMonitor
                        : (monitorButton.screens.length > 0 ? monitorButton.screens[0].name : Translation.tr("Display"))
                    compact: root.compactToolbar && monitorButton.screens.length > 1
                    tooltip: monitorButton.screens.length > 1
                        ? Translation.tr("Edit the next display")
                        : Translation.tr("Editing %1").arg(monitorButton.text)
                    onClicked: {
                        const names = Array.from(monitorButton.screens).map(screen => screen.name);
                        if (names.length < 2)
                            return;
                        const at = names.indexOf(GlobalStates.editModeMonitor);
                        GlobalStates.switchEditMonitor(names[(at + 1) % names.length]);
                    }
                }

                Rule {
                    opacity: root.slotReveal(0)
                }

                // The catalogues, one semantic group. The provider's lead
                // section (Scene) comes first and keeps its label even when the
                // others fold to icons on a narrow screen.
                Row {
                    id: sectionGroup
                    anchors.verticalCenter: parent.verticalCenter
                    opacity: root.slotReveal(1)
                    scale: root.slotScale(1)
                    spacing: LithicTokens.space.s1

                    component SectionChip: EditToolButton {
                        id: chip
                        required property string section
                        property string page: ""
                        readonly property bool open: GlobalStates.editDrawerOpen
                            && GlobalStates.editDrawerSection === chip.section
                        anchors.verticalCenter: parent ? parent.verticalCenter : undefined
                        compact: root.compactToolbar && !chip.signature
                        toggled: chip.open
                        onClicked: {
                            if (chip.open) {
                                root.drawerToggleRequested();
                                return;
                            }
                            root.drawerPageRequested(chip.section, chip.page);
                        }
                    }

                    Repeater {
                        model: root.leadSections
                        delegate: SectionChip {
                            required property var modelData
                            section: modelData.section
                            glyph: modelData.icon
                            text: modelData.label
                            tooltip: modelData.tooltip
                            signature: modelData.signature === true
                            badge: modelData.badge ?? null
                        }
                    }
                    SectionChip {
                        section: "widgets"
                        glyph: "widgets"
                        text: Translation.tr("Widgets")
                        tooltip: Translation.tr("Add, arrange and set up desktop widgets")
                    }
                    // The wallpaper on its own: which picture each screen
                    // shows and how the desktop card sits while framing.
                    SectionChip {
                        section: "wallpaper"
                        glyph: "wallpaper"
                        text: Translation.tr("Wallpaper")
                        tooltip: GlobalStates.editLockPreview
                            ? Translation.tr("Lock screen wallpaper")
                            : Translation.tr("Wallpaper, position and screens")
                    }
                    Repeater {
                        model: root.tailSections
                        delegate: SectionChip {
                            required property var modelData
                            section: modelData.section
                            glyph: modelData.icon
                            text: modelData.label
                            tooltip: modelData.tooltip
                        }
                    }
                    SectionChip {
                        section: "dock"
                        glyph: "dock"
                        text: Translation.tr("Dock")
                        tooltip: Translation.tr("Dock design, apps and behaviour")
                    }
                    SectionChip {
                        section: "style"
                        glyph: "palette"
                        text: Translation.tr("Style")
                        tooltip: Translation.tr("Style presets, and a way to your colours")
                    }
                }

                Rule {
                    opacity: root.slotReveal(2)
                }

                // X-ray: the scene opened into its planes over the card.
                EditToolButton {
                    id: xrayButton
                    readonly property var provider: Config.widgetProvider
                    visible: !!xrayButton.provider && xrayButton.provider.xrayAvailable === true
                    anchors.verticalCenter: parent.verticalCenter
                    opacity: root.slotReveal(2)
                    scale: root.slotScale(2)
                    glyph: "view_in_ar"
                    text: Translation.tr("X-ray")
                    compact: root.compactToolbar
                    toggled: !!xrayButton.provider && xrayButton.provider.xray === true
                    tooltip: Translation.tr("See the desktop as its layers (X)")
                    onClicked: xrayButton.provider.setXray(!xrayButton.provider.xray)
                }

                // Edge snapping, drawn as state: the guides a dragged widget
                // latches onto.
                EditToolButton {
                    id: snapButton
                    anchors.verticalCenter: parent.verticalCenter
                    opacity: root.slotReveal(3)
                    scale: root.slotScale(3)
                    compact: true
                    glyph: Config.widgetSnapEnabled ? "grid_guides" : "grid_off"
                    toggled: Config.widgetSnapEnabled
                    tooltip: Config.widgetSnapEnabled
                        ? Translation.tr("Edge snapping on")
                        : Translation.tr("Edge snapping off")
                    onClicked: root.snapToggleRequested()
                }

                Rule {
                    opacity: root.slotReveal(4)
                }

                // Disabled rather than hidden when their stack is empty, so the
                // toolbar never slides under the pointer on the first edit.
                IconPlaque {
                    id: undoButton
                    anchors.verticalCenter: parent.verticalCenter
                    opacity: root.slotReveal(4)
                    scale: root.slotScale(4)
                    kind: "quiet"
                    small: true
                    glyph: "undo"
                    accessibleName: Translation.tr("Undo (Ctrl+Z)")
                    enabled: GlobalStates.editCanUndo
                    onClicked: root.undoRequested()
                }
                IconPlaque {
                    id: redoButton
                    anchors.verticalCenter: parent.verticalCenter
                    opacity: root.slotReveal(5)
                    scale: root.slotScale(5)
                    kind: "quiet"
                    small: true
                    glyph: "redo"
                    accessibleName: Translation.tr("Redo (Ctrl+Shift+Z)")
                    enabled: GlobalStates.editCanRedo
                    onClicked: root.redoRequested()
                }

                // The labelled exit is the permanent primary action.
                Plaque {
                    id: doneButton
                    anchors.verticalCenter: parent.verticalCenter
                    opacity: root.slotReveal(6)
                    scale: root.slotScale(6)
                    kind: "gold"
                    small: true
                    glyph: "check"
                    text: Translation.tr("Done")
                    onClicked: root.doneRequested()
                }
            }
        }
    }

    // ── Under the card: the stage strip, the scene's layers in order ─────────
    // It rides the card the way the toolbar does, and arrives in the same
    // cascade. The lock screen has no scene, so the strip stands down there.
    readonly property alias stripItem: stripHost
    Item {
        id: stripHost
        readonly property var provider: Config.widgetProvider
        readonly property bool wanted: !!stripHost.provider && !GlobalStates.editLockPreview
        x: root.card.x
        y: root.card.y + root.card.height + root.toolbarGap
        width: stripHost.wanted ? root.card.width : 0
        height: stripHost.wanted ? Appearance.sizes.stageStripHeight : 0
        opacity: root.slotReveal(3)
        scale: root.slotScale(3)
        transformOrigin: Item.Top

        Loader {
            anchors.fill: parent
            active: stripHost.wanted
            sourceComponent: GlobalStates.editDrawerSection === "dock" && !PanelFamily.touchFirst
                ? dockControls : stripHost.provider ? stripHost.provider.stripComponent : null
        }
        Component {
            id: dockControls
            EditDockStrip {
                onPageRequested: page => {
                    if (drawerLoader.item)
                        drawerLoader.item.clearSearch();
                    root.drawerPageRequested("dock", page);
                }
            }
        }
    }

    // ── Over the card: X-ray ─────────────────────────────────────────────────
    // Loaded while it is wanted and for as long as its fold back takes, so the
    // planes close into the card instead of vanishing.
    readonly property alias xrayItem: xrayHost
    Item {
        id: xrayHost
        readonly property var provider: Config.widgetProvider
        readonly property bool wanted: !!xrayHost.provider && xrayHost.provider.xray === true
            && !GlobalStates.editLockPreview
        // Set as X-ray stops being wanted and cleared once the fold reaches the
        // card: state, not a read of the loaded item, since whether there is an
        // item at all follows from it.
        property bool folding: false
        onWantedChanged: {
            if (!xrayHost.wanted)
                xrayHost.folding = !!xrayLoader.item && xrayLoader.item.morph > 0.001;
        }
        x: root.card.x
        y: root.card.y
        width: xrayLoader.active ? root.card.width : 0
        height: xrayLoader.active ? root.card.height : 0

        Loader {
            id: xrayLoader
            anchors.fill: parent
            active: xrayHost.wanted || xrayHost.folding
            sourceComponent: xrayHost.provider ? xrayHost.provider.xrayComponent : null
        }
        Connections {
            target: xrayLoader.item
            function onMorphChanged() {
                if (!xrayHost.wanted && xrayLoader.item.morph <= 0.001)
                    xrayHost.folding = false;
            }
        }
        Binding {
            target: xrayLoader.item
            property: "shown"
            value: xrayHost.wanted
            when: xrayLoader.item !== null
        }
    }

    // The tour of the toolbar, shown only while a guide is hosting the session.
    // Above the toolbar in declaration order so its card is never behind the
    //control it points at.
    EditModeGuide {
        id: guide
        anchors.fill: parent
        z: 150
        tabsTarget: monitorButton
        sectionsTarget: sectionGroup
        historyTarget: undoButton
        doneTarget: doneButton
        drawerTarget: drawerReveal
    }

    // Clicking anywhere but the field lets the keyboard go. Only this surface
    // needs the catcher: a click on the desktop lands on another surface, which
    // takes the keyboard with it and deactivates this window on its own. The
    // press is declined rather than consumed, so whatever was actually clicked
    // still gets it.
    MouseArea {
        anchors.fill: parent
        z: 200
        enabled: root.drawerSearchFocused
        acceptedButtons: Qt.AllButtons
        onPressed: mouse => {
            if (drawerLoader.item && !drawerLoader.item.pointInSearchField(mouse.x, mouse.y))
                drawerLoader.item.releaseSearchFocus();
            mouse.accepted = false;
        }
    }

    // The reveal: a clip the width of the drawer's animated scalar, with the
    // full-width panel anchored to its left edge, so the panel slides in from
    // the card's right edge and its contents never reflow.
    Item {
        id: drawerReveal
        x: root.drawer.x
        y: root.drawer.y
        width: root.drawer.width
        height: root.drawer.height
        clip: true
        visible: width > 0

        Loader {
            id: drawerLoader
            anchors.fill: parent
            active: GlobalStates.editDrawerOpen || GlobalStates.editDrawerProgress > 0
            sourceComponent: EditModeDrawer {
                anchors.fill: parent
                ghostParent: root
                screenName: root.drawerScreenName
                onAddRequested: (widgetId, dropX, dropY) => root.drawerAddRequested(widgetId, dropX, dropY)
                onLockLayoutResetRequested: root.drawerLockLayoutResetRequested()
                onResetRequested: what => root.drawerResetRequested(what)
                onAddInstanceRequested: widgetId => root.drawerAddWidgetRequested(widgetId)
                onBarPlaceRequested: (componentId, bucket) => root.drawerBarPlaceRequested(componentId, bucket)
                onBarRemoveRequested: componentId => root.drawerBarRemoveRequested(componentId)
                onBarDragMoved: (componentId, x, y) => root.drawerBarDragMoved(componentId, x, y)
                onBarDropRequested: (componentId, x, y) => root.drawerBarDropRequested(componentId, x, y)
                onBarDragCancelled: root.drawerBarDragCancelled()
                onAddAppRequested: (appId, dropX, dropY) => root.drawerAddAppRequested(appId, dropX, dropY)
                onToggleAppOnHomeScreenRequested: appId => root.drawerToggleAppRequested(appId)
                onAddAppPairRequested: (firstAppId, secondAppId, name) => root.drawerAddAppPairRequested(firstAppId, secondAppId, name)
                onAddFolderRequested: (folderName, appsList) => root.drawerAddFolderRequested(folderName, appsList)
                onClearHomeScreenAppsRequested: root.drawerClearHomeScreenAppsRequested()
            }
        }
    }
}
