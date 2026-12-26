pragma ComponentBehavior: Bound

import QtQuick
import shell.services
import Ryoku.Ui.Singletons
import Lithic
import "look"
import "designs"

Item {
    id: root

    property real s: 1
    property string title: ""
    property string gloss: ""
    property string ordinal: ""
    property string cardId: ""
    property var host: null
    property bool resizable: true
    property bool minimalWhenPinned: false
    property real preferredHeight: 0
    property int appearIndex: 0

    readonly property bool pinned: root.cardId.length > 0 && GameBarStore.isPinned(root.cardId)
    readonly property bool minimal: root.minimalWhenPinned && root.pinned && !GameBarStore.open
    readonly property string iconGlyph: root.host ? root.host.glyphFor(root.cardId) : ""
    readonly property bool barOpen: GameBarStore.open

    default property alias body: bodyArea.data

    readonly property real space1: LithicTokens.space.s1 * root.s
    readonly property real space2: LithicTokens.space.s2 * root.s
    readonly property real space3: LithicTokens.space.s3 * root.s
    readonly property real space4: LithicTokens.space.s4 * root.s
    readonly property real grab: root.minimal ? 0 : 6 * root.s
    readonly property real pad: root.minimal ? 0 : (chromeLoader.item ? chromeLoader.item.contentPad : 10 * root.s)
    readonly property real head: chromeLoader.item ? chromeLoader.item.headH : 36 * root.s
    readonly property real gripSize: 18 * root.s

    property string dragMode: ""
    readonly property bool dragging: root.dragMode === "move"
    readonly property bool resizing: root.dragMode === "resize"

    // Style-authentic spatial entrance
    property real enterOpacity: 1
    property real enterShiftY: 0
    property real enterScale: 1

    function playReveal() {
        if (GameBarTone.reduceMotion || (root.host && root.host.fadeMs <= 0) || root.minimal) {
            root.enterOpacity = 1;
            root.enterShiftY = 0;
            root.enterScale = 1;
            return;
        }
        revealAnim.stop();
        root.enterOpacity = 0;
        root.enterShiftY = GameBarTone.material ? 22 * root.s
            : (GameBarTone.adwaita ? 14 * root.s
            : (GameBarTone.fluent ? -10 * root.s : 14 * root.s));
        root.enterScale = GameBarTone.material ? 0.90 : (GameBarTone.lithic ? 0.98 : 1);
        revealAnim.start();
    }

    Component.onCompleted: root.playReveal()

    SequentialAnimation {
        id: revealAnim
        PauseAnimation {
            duration: GameBarTone.adwaita ? 0
                : Math.min(root.appearIndex, 6) * (GameBarTone.material ? 36 : 26)
        }
        ParallelAnimation {
            NumberAnimation {
                target: root
                property: "enterOpacity"
                to: 1
                duration: GameBarTone.dur(GameBarTone.adwaita ? 200 : (GameBarTone.fluent ? 200 : 240))
                easing.type: Easing.BezierSpline
                easing.bezierCurve: Lithic.curveTint
            }
            NumberAnimation {
                target: root
                property: "enterShiftY"
                to: 0
                duration: GameBarTone.dur(GameBarTone.material ? 420 : (GameBarTone.adwaita ? 200 : (GameBarTone.fluent ? 240 : 340)))
                easing.type: Easing.BezierSpline
                easing.bezierCurve: GameBarTone.material ? GameBarTone.springFast
                    : (GameBarTone.fluent ? GameBarTone.fluentIn
                    : (GameBarTone.adwaita ? GameBarTone.adwaitaEase : Lithic.curveMove))
            }
            NumberAnimation {
                target: root
                property: "enterScale"
                to: 1
                duration: GameBarTone.dur(GameBarTone.material ? 420 : 320)
                easing.type: Easing.BezierSpline
                easing.bezierCurve: GameBarTone.material ? GameBarTone.springFast : Lithic.curveMove
            }
        }
    }

    DragHandler {
        id: drag
        target: null
        acceptedButtons: Qt.LeftButton
        dragThreshold: 3
        onActiveChanged: {
            if (!root.host)
                return;
            if (active) {
                const p = drag.centroid.pressPosition;
                const edge = root.grab + root.gripSize;
                root.dragMode = root.resizable && !root.minimal
                    && p.x >= root.width - edge && p.y >= root.height - edge
                    ? "resize" : "move";
                if (root.dragMode === "resize") {
                    root.host.beginResize(root.cardId);
                    root.host.resizeBy(root.cardId, drag.translation.x, drag.translation.y);
                } else {
                    root.host.beginDrag(root.cardId);
                    root.host.dragBy(root.cardId, drag.translation.x, drag.translation.y);
                }
            } else {
                if (root.dragMode === "resize")
                    root.host.endResize(root.cardId);
                else if (root.dragMode === "move")
                    root.host.endDrag(root.cardId);
                root.dragMode = "";
            }
        }
        onTranslationChanged: if (active && root.host) {
            if (root.dragMode === "resize")
                root.host.resizeBy(root.cardId, drag.translation.x, drag.translation.y);
            else if (root.dragMode === "move")
                root.host.dragBy(root.cardId, drag.translation.x, drag.translation.y);
        }
    }

    Item {
        id: logical
        anchors.fill: parent
        readonly property real lithicScale: root.s
        opacity: root.enterOpacity
        transform: Translate { y: root.enterShiftY }
        scale: root.enterScale * (root.dragging && !GameBarTone.reduceMotion
            ? (GameBarTone.material ? 1.028 : (GameBarTone.adwaita ? 1.0 : 1.014)) : 1)

        Behavior on scale {
            NumberAnimation {
                duration: GameBarTone.dur(GameBarTone.material ? 300 : 180)
                easing.type: Easing.BezierSpline
                easing.bezierCurve: GameBarTone.material ? GameBarTone.springFast : Lithic.curveMark
            }
        }

        Item {
            id: frame
            anchors.fill: parent
            anchors.margins: root.minimal ? 0 : root.grab

            Loader {
                id: chromeLoader
                anchors.fill: parent
                active: !root.minimal
                sourceComponent: GameBarTone.material ? materialChrome
                    : GameBarTone.adwaita ? adwaitaChrome
                    : GameBarTone.fluent ? fluentChrome
                    : lithicChrome
            }

            Component { id: lithicChrome; LithicCardChrome { card: root } }
            Component { id: materialChrome; MaterialCardChrome { card: root } }
            Component { id: adwaitaChrome; AdwaitaCardChrome { card: root } }
            Component { id: fluentChrome; FluentCardChrome { card: root } }

            Item {
                id: content
                x: root.minimal ? 0 : root.pad
                y: root.minimal ? 0 : (chromeLoader.item ? chromeLoader.item.contentTop : Math.round(48 * root.s))
                width: Math.max(0, frame.width - (root.minimal ? 0 : root.pad * 2))
                height: Math.max(0, frame.height - y - (root.minimal ? 0 : root.pad))
                clip: !root.minimal

                Item {
                    id: bodyArea
                    anchors.fill: parent
                }
            }

            MouseArea {
                visible: root.resizable && !root.minimal && root.barOpen
                width: root.gripSize
                height: root.gripSize
                x: frame.width - width
                y: frame.height - height
                hoverEnabled: true
                acceptedButtons: Qt.NoButton
                cursorShape: Qt.SizeFDiagCursor
            }
        }
    }
}
