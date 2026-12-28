pragma ComponentBehavior: Bound
import QtQuick
import "attached"

// A widget whose content moves on its own, in a small window beside the desktop.
// Its slot stays on the desktop with the place, the plate and the pointer; only
// the content leaves, shadow included, so nothing about it looks different.
AttachedSeat {
    id: root

    required property WidgetSlot slot
    // Builds the same content as the slot's own, for the window.
    required property Component twin
    property bool allowed: false
    // Everything the content draws, from its own corner. The slot's layer cuts it
    // at the slot; without that layer all of it shows.
    property rect inkRect: Qt.rect(0, 0, root.slot.cw, root.slot.ch)
    readonly property rect drawn: root.slot.contentLayered
        ? Qt.rect(0, 0, root.slot.cw, root.slot.ch) : root.inkRect
    // The same on the desktop, for every place the scene can put the slot.
    readonly property var boxes: root.slot.sceneBoxes.map(box => {
        const k = box.width / root.slot.width;
        return Qt.rect(box.x + (root.slot.pad + root.drawn.x) * k,
            box.y + (root.slot.pad + root.drawn.y) * k,
            root.drawn.width * k, root.drawn.height * k);
    })

    anchors.fill: parent
    detachable: root.allowed && root.slot.atRest
    paintRect: {
        // the scene grows the shadow with the widget; the frost's blur stays as it is
        const spread = root.slot.contentLayered ? root.slot.contentReach : 4;
        const areas = root.slot.sceneBoxes.map((box, i) => {
            const reach = spread * Math.max(1, box.width / root.slot.width)
                + (root.blurred ? root.blurMax : 0);
            const b = root.boxes[i];
            return Qt.rect(b.x - reach, b.y - reach, b.width + reach * 2, b.height + reach * 2);
        });
        const left = Math.min(...areas.map(a => a.x));
        const top = Math.min(...areas.map(a => a.y));
        return Qt.rect(left, top, Math.max(...areas.map(a => a.x + a.width)) - left,
            Math.max(...areas.map(a => a.y + a.height)) - top);
    }
    look: Component {
        Item {
            opacity: root.slot.opacity
            Item {
                x: root.slot.x
                y: root.slot.y
                width: root.slot.width
                height: root.slot.height
                transform: [
                    Scale {
                        origin.x: root.slot.width / 2
                        origin.y: root.slot.height / 2
                        xScale: root.slot.sceneScale
                        yScale: root.slot.sceneScale
                    },
                    Translate { x: root.slot.sceneDx; y: root.slot.sceneDy }
                ]
                Item {
                    x: root.slot.pad
                    y: root.slot.pad
                    width: root.slot.cw
                    height: root.slot.ch
                    layer.enabled: root.slot.contentLayered
                    layer.smooth: true
                    layer.effect: root.slot.contentEffect
                    Loader {
                        id: twinLoader
                        sourceComponent: root.twin
                        Binding { target: twinLoader.item; property: "underL"; value: root.slot.underL; when: twinLoader.item !== null }
                        Binding { target: twinLoader.item; property: "inkColorA"; value: root.slot.inkColorA; when: twinLoader.item !== null }
                    }
                }
            }
        }
    }

    Binding { target: root.slot; property: "drawnBoxes"; value: root.boxes }
    Binding {
        target: root.slot
        property: "contentAway"
        value: root.away
    }
}
