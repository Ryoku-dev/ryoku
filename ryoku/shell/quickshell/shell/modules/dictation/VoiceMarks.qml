pragma ComponentBehavior: Bound

import QtQuick
import Quickshell
import Quickshell.Wayland
import Lithic as L
import Ryoku.Ui
import Ryoku.Blobs
import Ryoku.Ui.Singletons
import "shellcontrols.js" as Controls

// Voice Control's "show numbers" and "show grid". `ryoku agent voice` sends
// the marks in output-local logical pixels; each is drawn as a keycap, on the
// control or in the middle of its grid cell. The window takes no input, so the
// pointer and keyboard still reach the app underneath.
Scope {
    id: root

    property var marks: null
    // where "show numbers" looks for the shell's own windows: the shell body
    property QtObject scanRoot: null

    BusIpcHandler {
        target: "voicemarks"
        function show(json: string): void { root.marks = JSON.parse(json); }
        function hide(): void { root.marks = null; }
        // the shell's own clickable parts on an output, as [[x, y, w, h], ...]
        // in output-local pixels: the bar, quick settings and the dock are no
        // app's windows, so the accessibility snapshot never lists them
        function controls(output: string): string { return JSON.stringify(root.controlsOn(output)); }
    }

    function controlsOn(output: string): var {
        const panels = [];
        const seen = new Set();
        const walk = (o, depth) => {
            if (!o || depth > 64 || seen.has(o))
                return;
            seen.add(o);
            if (o.exclusionMode !== undefined && o.contentItem !== undefined) {
                if (o.visible && o.screen?.name === output && o.contentItem !== null)
                    panels.push(o);
                return;
            }
            for (const child of ObjectTree.childrenOf(o))
                walk(child, depth + 1);
        };
        walk(root.scanRoot, 0);

        const zoneOf = w => w.exclusionMode === ExclusionMode.Ignore ? -1
            : w.exclusionMode === ExclusionMode.Auto ? (w.anchors.top !== w.anchors.bottom ? w.height : w.width)
            : w.exclusiveZone;
        const screen = panels[0]?.screen;
        if (!screen)
            return [];
        const zones = panels.map(w => ({ edge: Controls.zoneEdge(w.anchors), size: zoneOf(w) }));
        const usable = Controls.usableArea(screen.width, screen.height, zones);
        const full = { x: 0, y: 0, w: screen.width, h: screen.height };

        const rects = [];
        for (const w of panels) {
            // a surface under the app windows, like the desktop's icons, is covered
            if (w === marksLoader.item || w.aboveWindows === false)
                continue;
            const at = Controls.place({ anchors: w.anchors, margins: w.margins, w: w.width, h: w.height },
                zoneOf(w) !== 0 ? full : usable);
            const content = w.contentItem;
            const scan = (it, clip) => {
                if (!it.visible || it.opacity < 0.05 || it.scale < 0.05)
                    return;
                const p = it.mapToItem(content, 0, 0);
                const box = { x: p.x, y: p.y, w: it.width, h: it.height };
                if (root.clickable(it)) {
                    const x0 = Math.max(box.x, clip.x), y0 = Math.max(box.y, clip.y);
                    const x1 = Math.min(box.x + box.w, clip.x + clip.w), y1 = Math.min(box.y + box.h, clip.y + clip.h);
                    if (x1 > x0 && y1 > y0)
                        rects.push({ x: at.x + x0, y: at.y + y0, w: x1 - x0, h: y1 - y0 });
                }
                const inner = it.clip ? { x: Math.max(box.x, clip.x), y: Math.max(box.y, clip.y),
                    w: Math.min(box.x + box.w, clip.x + clip.w) - Math.max(box.x, clip.x),
                    h: Math.min(box.y + box.h, clip.y + clip.h) - Math.max(box.y, clip.y) } : clip;
                for (const child of it.children)
                    scan(child, inner);
            };
            scan(content, { x: 0, y: 0, w: w.width, h: w.height });
        }
        return Controls.tidy(rects, screen.width, screen.height);
    }

    // what a click does something to: a mouse area that takes a button, a
    // button, a text field, or an item with a tap handler
    function clickable(it: var): bool {
        if (!it.enabled)
            return false;
        if (it.pressAndHoldInterval !== undefined && it.acceptedButtons !== undefined)
            return it.acceptedButtons !== Qt.NoButton;
        if (it.autoRepeatDelay !== undefined && it.down !== undefined)
            return true;
        if (it.cursorPosition !== undefined && it.readOnly === false)
            return true;
        for (const r of it.resources ?? [])
            if (r?.gesturePolicy !== undefined && r.enabled)
                return true;
        return false;
    }

    LazyLoader {
        id: marksLoader
        active: root.marks !== null
        PanelWindow {
            id: win

            readonly property real s: Tokens.uiScaleFor(screen ? screen.name : "")
            readonly property bool grid: root.marks?.grid ?? false

            screen: Quickshell.screens.find(scr => scr.name === root.marks?.output) || Quickshell.screens[0]
            color: "transparent"
            anchors { top: true; bottom: true; left: true; right: true }
            exclusionMode: ExclusionMode.Ignore
            WlrLayershell.layer: WlrLayer.Overlay
            WlrLayershell.namespace: "ryoku-voice-marks"
            WlrLayershell.keyboardFocus: WlrKeyboardFocus.None
            mask: Region {}

            Repeater {
                model: root.marks?.marks ?? []
                delegate: Item {
                    id: mark
                    required property var modelData
                    x: modelData.x
                    y: modelData.y
                    width: modelData.w
                    height: modelData.h

                    Rectangle {
                        visible: win.grid
                        anchors.fill: parent
                        color: "transparent"
                        border.width: 1
                        border.color: L.Lithic.paint("keyStroke")
                    }
                    // a control's number sits at its start, a cell's in its middle
                    L.CutRect {
                        x: win.grid ? (mark.width - width) / 2 : Math.max(0, Math.min(2, mark.width - width))
                        y: (mark.height - height) / 2
                        width: Math.max(height, capLabel.implicitWidth + L.LithicTokens.space.s2 * 2)
                        height: capLabel.implicitHeight + L.LithicTokens.space.s1 * 2
                        scale: win.s
                        part: "key"
                        fill: L.Lithic.paint("key")
                        strokeColor: L.Lithic.paint("keyStroke")
                        strokeWidth: 1

                        L.Label {
                            id: capLabel
                            anchors.centerIn: parent
                            text: mark.modelData.n
                            typeRole: "label"
                            inkRole: "fg"
                        }
                    }
                }
            }
        }
    }
}
