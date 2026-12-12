pragma ComponentBehavior: Bound
import "Layouts.js" as L
import QtQuick
import Quickshell
import Quickshell.Wayland
import shell.services
import "../../../modules/wallpaper" as Wall

PanelWindow {
    id: root
    required property var scene
    screen: scene.modelData
    color: "transparent"
    exclusionMode: ExclusionMode.Ignore
    anchors {
        left: true
        right: true
        top: true
        bottom: true
    }
    WlrLayershell.layer: WlrLayer.Bottom
    WlrLayershell.namespace: "ryoku-desktop-widgets"
    mask: Region {
        regions: Array.from({
            length: cards.count
        }, (_, i) => cards.itemAt(i)?.area).filter(Boolean)
    }
    Wall.Wallpaper { id: wall; screen: root.screen }
    SystemClock {
        id: tick
        precision: SystemClock.Minutes
    }
    Repeater {
        id: cards
        model: root.scene.pinned
        delegate: LaunchWidget {
            id: tile
            required property string modelData
            kind: L.baseKind(modelData)
            layout: L.cardLayout(root.scene.layout,modelData)
            owner: "desktop-pin-" + root.scene.output + modelData
            clock: tick
            output: root.scene.output
            glass: true
            hasGlassBacking: true
            GlassSurface {
                anchors.fill: parent
                z: -1
                screenSize: Qt.size(root.width, root.height)
                origin: Qt.point(tile.x, tile.y)
                wallpaper: wall.wallpaperUrl
                fit: wall.fit
                radius: tile.radius
            }
            readonly property Region area: Region {
                item: tile
            }
            readonly property var placement: layout.pins?.[modelData] || [0, 0, 0.4]
            readonly property real dx: Math.max(1, root.width - width - 24)
            readonly property real dy: Math.max(1, root.height - height - 24)
            width: Math.min(root.width - 24, 160 + placement[2] * 200)
            height: Math.min(root.height - 24, 120 + placement[2] * 96)
            x: 12 + Math.max(0, Math.min(dx, placement[0] * dx + (drag.active ? drag.activeTranslation.x : 0)))
            y: 12 + Math.max(0, Math.min(dy, placement[1] * dy + (drag.active ? drag.activeTranslation.y : 0)))
            z: drag.active ? 1 : 0
            function save(a, b, c) {
                const value = [a, b, c].map(v => Math.max(0, Math.min(1, v)));
                root.scene.update({
                    pins: Object.assign({}, layout.pins, {
                        [modelData]: value
                    })
                });
            }
            DragHandler {
                id: drag
                target: null
                property vector2d baseline
                onActiveChanged: {
                    if (active)
                        baseline = persistentTranslation.minus(activeTranslation);
                    else
                        tile.save(tile.placement[0] + (persistentTranslation.x - baseline.x) / tile.dx, tile.placement[1] + (persistentTranslation.y - baseline.y) / tile.dy, tile.placement[2]);
                }
            }
            TapHandler {
                acceptedButtons: Qt.RightButton
                onTapped: tile.save(tile.placement[0], tile.placement[1], tile.placement[2] >= 0.99 ? 0 : tile.placement[2] + 0.2)
            }
            Behavior on width {
                NumberAnimation {
                    duration: Preferences.ms(180)
                    easing.type: Easing.OutCubic
                }
            }
            Behavior on height {
                NumberAnimation {
                    duration: Preferences.ms(180)
                    easing.type: Easing.OutCubic
                }
            }
            onOpenPage: name => root.scene.overlay = name === "Music" ? name : "Widgets"
            onRunGroup: Preferences.launchGroup(root.scene.layout, root.scene.output)
        }
    }
}
