pragma ComponentBehavior: Bound
import QtQuick
import Ryoku.Ui

// Where one moving part of the desktop shows: on the desktop itself, or in a
// small window of its own that repaints without the desktop. The desktop keeps
// its own copy and draws it unless `away`; the window builds `look` as a second
// one. The two overlap for a frame or two at each change, since separate
// surfaces cannot swap on the same frame and a gap would blink.
Item {
    id: root

    property bool detachable: false
    property real dpr: 1
    // Everything the part paints, in this item's coordinates.
    property rect paintRect
    property Component look: null
    property Component cover: null
    property bool live: true
    // The blur the desktop lays over the part, with its reach. `blurred` keeps the
    // texture while the blur rests at zero, as the desktop's own does.
    property bool blurred: false
    property real blur: 0
    property int blurMax: 0

    readonly property rect area: {
        const b = PlaceMath.pixelBox(root.paintRect, root.dpr, root.width, root.height);
        return Qt.rect(b.x, b.y, b.width, b.height);
    }
    readonly property bool wanted: root.detachable && root.area.width > 0 && root.area.height > 0

    // Leaving waits for the placement to hold still, so a dragged part or a
    // widget crossing it never opens and closes windows; coming back is at once.
    onWantedChanged: root.replace()
    onAreaChanged: root.replace()
    onCoverChanged: root.replace()
    Component.onCompleted: root.replace()
    function replace() {
        if (surface.active)
            root.returning = true;
        if (root.wanted)
            settle.restart();
        else
            settle.stop();
    }
    Timer {
        id: settle
        interval: 400
        onTriggered: {
            if (surface.active || !root.wanted)
                return;
            surface.area = root.area;
            surface.cover = root.cover;
            surface.active = true;
        }
    }

    // A cover that has to load again sends the part home the same way.
    Connections {
        target: surface.item
        function onCoveredChanged() {
            if (!surface.item.covered && surface.item.shown)
                root.replace();
        }
    }

    readonly property bool away: surface.active && !root.returning
        && surface.item !== null && surface.item.ready

    // The window closes once the desktop has shown the part again: the first
    // swap may be a frame already under way without it, the third proves the
    // second was taken. A desktop that is not drawing (screen off) swaps
    // nothing, so time also ends it.
    property bool returning: false
    property int swaps: 0
    onReturningChanged: {
        root.swaps = 0;
        if (root.returning && root.Window.window)
            root.Window.window.update();
    }
    function closeWindow() {
        surface.active = false;
        root.returning = false;
        // Removing the window does not repaint what it covered, which would
        // leave both copies on screen until the desktop next changes.
        if (root.Window.window)
            root.Window.window.update();
        if (root.wanted)
            settle.restart();
    }
    Connections {
        target: root.Window.window
        enabled: root.returning
        function onFrameSwapped() {
            root.swaps += 1;
            if (root.swaps >= 3)
                root.closeWindow();
            else
                root.Window.window.update();
        }
    }
    Timer {
        interval: 1000
        running: root.returning
        onTriggered: root.closeWindow()
    }

    Loader {
        id: surface
        // Held as they were on leaving, so the window stays put while the part
        // makes its way back.
        property rect area
        property Component cover: null
        active: false
        sourceComponent: AttachedSurface {
            area: surface.area
            cover: surface.cover
            desktop: Qt.size(root.width, root.height)
            live: root.live
            look: root.look
            blurred: root.blurred
            blur: root.blur
            blurMax: root.blurMax
        }
    }
}
