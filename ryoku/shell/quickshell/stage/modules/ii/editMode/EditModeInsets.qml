pragma Singleton

import Quickshell
import stage
import stage.modules.common
import stage.modules.common.functions

/**
 * The edges the bar and the dock occupy, and the Edit Mode viewport.
 *
 * The bar and the dock are part of the desktop the mode edits, so their
 * windows draw themselves into the card on the desktop's own matrix
 * (shell.modules.stage.frame): the viewport reserves neither, and the card is
 * the whole screen, bar and dock included, shrunk. Three windows derive the
 * viewport here - the wallpaper surface, the widgets surface and the chrome -
 * and a second file working it out would be a second answer to "where is the
 * desktop".
 *
 * `insetsFor` answers where the panels sit on the real screen, for a layout
 * inside the desktop that keeps clear of them (desktop icons with
 * `avoidPanels`). It reads only what the running panels publish: every bar
 * surface that reserves an edge (`GlobalStates.barInsets`) and the dock
 * (`GlobalStates.dockInsets`), each from its own exclusive zone. No bar or a
 * bar that reserves nothing gives no inset.
 *
 * `barSide` and `barThickness` are the vendored ii bar's configuration, which
 * the editor chrome still places its own guides by.
 */
Singleton {
    id: root

    readonly property bool barVertical: Config.options?.bar?.vertical ?? false
    // `bar.bottom` is the bar's far side on both axes: bottom for the
    // horizontal bar, right for the vertical one (VerticalBar.qml anchors on
    // the same flag).
    readonly property string barSide: root.barVertical
        ? ((Config.options?.bar?.bottom ?? false) ? "right" : "left")
        : ((Config.options?.bar?.bottom ?? false) ? "bottom" : "top")
    // The Hug style draws its screen corners below the body; the Float style
    // already carries its gaps inside barHeight.
    readonly property real barThickness: (root.barVertical
            ? Appearance.sizes.verticalBarWindowWidth
            : Appearance.sizes.barHeight)
        + ((Config.options?.bar?.cornerStyle ?? 0) === 0 ? Appearance.rounding.screenRounding : 0)

    // Panels can share an edge (a bottom bar over a bottom dock), so the terms
    // add rather than the larger winning.
    function insetsFor(screenName) {
        const insets = { "top": 0, "bottom": 0, "left": 0, "right": 0 };
        const add = entry => {
            if (entry && (entry.side in insets) && entry.thickness > 0)
                insets[entry.side] += entry.thickness;
        };
        const bars = GlobalStates.barInsets[screenName] ?? {};
        for (const source in bars)
            add(bars[source]);
        add(GlobalStates.dockInsets[screenName]);
        return insets;
    }

    // The one derivation of the viewport every surface reads: the Appearance
    // tokens through edit_mode.js's arithmetic, over the whole screen.
    function viewportFor(screenName, screenWidth, screenHeight) {
        return EditModeLogic.viewportGeometry({
            "screenWidth": screenWidth,
            "screenHeight": screenHeight,
            "drawerWidth": Appearance.sizes.editModeDrawerWidth,
            "margin": Appearance.sizes.editModeMargin,
            "edgeMargin": Appearance.sizes.editModeEdgeMargin,
            "chromeThickness": Appearance.sizes.toolbarHeight,
            "bottomThickness": Appearance.sizes.stageStripHeight
        });
    }

    // The desktop's shrink as one matrix, for a surface that hosts the real
    // desktop (Ryoku's wallpaper and widget layer) rather than the reference's
    // own background windows. Same arithmetic the chrome frames itself with:
    // the viewport above, the mode's progress, the drawer's sideways travel.
    function editMatrixFor(screenName, screenWidth, screenHeight, progress, drawerProgress) {
        const viewport = root.viewportFor(screenName, screenWidth, screenHeight);
        const shift = EditModeLogic.drawerTravel(viewport) * drawerProgress;
        const t = EditModeLogic.atProgress(viewport, progress, shift);
        return Qt.matrix4x4(
            t.scale, 0, 0, t.x,
            0, t.scale, 0, t.y,
            0, 0, 1, 0,
            0, 0, 0, 1);
    }

    // The card that matrix draws the desktop into, as a rect in screen space:
    // what EditModeCard cuts its blurred surround around (the reference's
    // BackgroundRoot.editCard, for a surface that is not the reference's).
    function cardRectFor(screenName, screenWidth, screenHeight, progress, drawerProgress) {
        const viewport = root.viewportFor(screenName, screenWidth, screenHeight);
        const shift = EditModeLogic.drawerTravel(viewport) * drawerProgress;
        const c = EditModeLogic.cardRect(viewport, progress, screenWidth, screenHeight, shift);
        return Qt.rect(c.x, c.y, c.width, c.height);
    }
}
