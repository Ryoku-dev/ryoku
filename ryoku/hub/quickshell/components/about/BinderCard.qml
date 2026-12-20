import QtQuick
import Lithic
import ".."

// Both binder sizes draw the same live card, never a saved thumbnail.
Item {
    id: root
    required property var entry
    required property string cardsStoreRoot
    property bool interactive: true
    property bool showPrint: !root.entry.signed
    signal chosen()
    readonly property bool playable: !root.interactive && root.showPrint && !!root.entry.scene
    readonly property bool previewOnly: root.playable && face.sceneFallback
    readonly property bool canOrbit: root.playable && face.worldShown && !root.previewOnly && !root.paused && !root.flipped
    onCanOrbitChanged: if (canOrbit) forceActiveFocus()
    property alias paused: face.scenePaused
    property alias flipped: face.flipped
    function flip() { face.flip(); }
    function replay() { face.flipped = false; face.scenePaused = false; face.replayScene(); }
    height: width * 880 / 630
    activeFocusOnTab: root.interactive || root.playable
    Keys.onPressed: event => {
        if (root.canOrbit && event.modifiers === Qt.NoModifier)
            event.accepted = face.navigateScene(event.key);
    }
    Accessible.role: root.interactive ? Accessible.Button : Accessible.Graphic
    Accessible.name: root.entry.name
    Keys.onReturnPressed: if (root.interactive) root.chosen()
    Keys.onEnterPressed: if (root.interactive) root.chosen()
    Keys.onSpacePressed: event => {
        if (root.interactive) root.chosen();
        else event.accepted = root.canOrbit && face.navigateScene(Qt.Key_Space);
    }

    readonly property bool pointed: root.visible && pointer.containsMouse && !Lithic.reduceMotion
    Chase { id: tiltX; target: root.pointed ? (pointer.mouseX / root.width - 0.5) * 2 : 0 }
    Chase { id: tiltY; target: root.pointed ? (pointer.mouseY / root.height - 0.5) * 2 : 0 }
    transform: [
        Rotation { origin.x: root.width / 2; origin.y: root.height / 2; axis { x: 0; y: 1; z: 0 } angle: tiltX.value * 7 },
        Rotation { origin.x: root.width / 2; origin.y: root.height / 2; axis { x: 1; y: 0; z: 0 } angle: -tiltY.value * 5 }
    ]
    // Full-art prints have no baked-in border. Keep the sleeve outside the
    // print so the sticker, pin and pointer coordinates stay exactly in place.
    readonly property real rim: face.sharedPrint ? Math.max(3, Math.round(width / 68)) : 0
    readonly property color trim: face.pinSettings?.color || face.printScene?.pinAccent || Lithic.gold
    CutRect {
        id: sleeve
        visible: root.rim > 0
        anchors.fill: parent
        anchors.margins: -root.rim
        part: "card"
        fill: Lithic.mix(root.trim, Lithic.fg, 0.24 + (tiltX.value - tiltY.value) * 0.1)
        strokeWidth: Lithic.style.size.hairline
        strokeColor: Lithic.mix(root.trim, Lithic.ground, 0.48)
    }
    CutClip {
        anchors.fill: parent
        cut: face.sharedPrint ? lip.cut * Lithic.scaleOf(lip) : 0
        behind: sleeve.fill
        TradingCard {
            id: face
            sceneFocused: root.playable
            traded: root.entry
            showPrint: root.showPrint
            cardsStoreRoot: root.cardsStoreRoot
            transformOrigin: Item.TopLeft
            scale: root.width / designWidth
            foil: Qt.vector2d(tiltX.value, tiltY.value)
            live: root.playable ? root.visible && !root.paused : root.pointed
        }
    }
    CutRect {
        id: lip
        visible: face.sharedPrint
        anchors.fill: parent
        anchors.margins: -Lithic.style.size.hairline
        part: "card"
        strokeWidth: Lithic.style.size.hairline
        strokeColor: Lithic.mix(Lithic.ground, root.trim, 0.16)
    }
    CutRect {
        anchors.fill: parent
        anchors.margins: -root.rim - LithicTokens.space.s1
        part: "card"
        fill: "transparent"
        strokeWidth: 2
        strokeColor: Lithic.gold
        visible: root.activeFocus && root.interactive
    }
    MouseArea {
        id: pointer
        anchors.fill: parent
        hoverEnabled: true
        acceptedButtons: root.interactive ? Qt.LeftButton : Qt.NoButton
        cursorShape: root.interactive ? Qt.PointingHandCursor : Qt.ArrowCursor
        onClicked: if (root.interactive) root.chosen()
    }
}
