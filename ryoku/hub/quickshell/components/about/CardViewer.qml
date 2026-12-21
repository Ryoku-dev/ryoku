import QtQuick
import Lithic
import Ryoku.Ui.Singletons
import "../../Singletons"
import ".."

// the system card large, over a shade, to read it whole: it fills the window's height, turns
// toward the pointer with its foil sliding, and closes on Escape, a click beside it or its
// close button
Item {
    id: root

    property bool opened: false
    readonly property var face: reader.item

    function open() {
        root.opened = true;
        root.forceActiveFocus();
    }
    function close() {
        root.opened = false;
    }

    anchors.fill: parent
    visible: shade.opacity > 0
    focus: root.opened
    Keys.onEscapePressed: root.close()

    Rectangle {
        id: shade
        anchors.fill: parent
        // deeper than a dialog's scrim: nothing behind should compete with the card
        color: Lithic.alpha("#000000", Lithic.dark ? 0.82 : 0.6)
        opacity: root.opened ? 1 : 0
        Behavior on opacity { NumberAnimation { duration: Tone.move; easing.type: Easing.OutCubic } }
        MouseArea {
            anchors.fill: parent
            onClicked: root.close()
        }
    }

    Item {
        id: holder
        readonly property real scaleTo: Math.min((root.height - 64) / 880, (root.width - 64) / 630, 1.4)
        width: 630 * holder.scaleTo
        height: 880 * holder.scaleTo
        anchors.centerIn: parent
        opacity: shade.opacity
        scale: 0.94 + 0.06 * shade.opacity
        readonly property bool pointed: tilt.containsMouse && !Lithic.reduceMotion
        Chase {
            id: tiltX
            target: holder.pointed ? Math.max(-1, Math.min(1, (tilt.mouseX / tilt.width - 0.5) * 2)) : 0
        }
        Chase {
            id: tiltY
            target: holder.pointed ? Math.max(-1, Math.min(1, (tilt.mouseY / tilt.height - 0.5) * 2)) : 0
        }
        transform: [
            Rotation { origin.x: holder.width / 2; origin.y: holder.height / 2; axis { x: 0; y: 1; z: 0 } angle: tiltX.value * 7 },
            Rotation { origin.x: holder.width / 2; origin.y: holder.height / 2; axis { x: 1; y: 0; z: 0 } angle: -tiltY.value * 5 }
        ]
        // Stop a tap on the artwork from reaching the dismissible shade.
        // Keep the input surface below the card so its own gestures win.
        MouseArea { anchors.fill: parent }
        Loader {
            id: reader
            active: root.visible
            sourceComponent: TradingCard {
                transformOrigin: Item.TopLeft
                scale: holder.scaleTo
                foil: Qt.vector2d(tiltX.value, tiltY.value)
                live: root.opened && !scenePaused && (holder.pointed || sceneActive)
            }
        }
        MouseArea {
            id: tilt
            anchors.fill: parent
            hoverEnabled: true
            acceptedButtons: Qt.NoButton
        }
    }

    Column {
        anchors.right: parent.right
        anchors.top: parent.top
        anchors.margins: LithicTokens.space.s4
        opacity: shade.opacity
        visible: root.opened
        spacing: LithicTokens.space.s2
        IconButton {
            glyph: "close"
            accessibleName: I18n.tr("Close the card")
            onClicked: root.close()
        }
        IconButton {
            visible: !!root.face && !!root.face.sticker
            glyph: "flip"
            accessibleName: root.face && root.face.flipped ? I18n.tr("Front") : I18n.tr("Back of card")
            onClicked: root.face.flip()
        }
        IconButton {
            visible: !!root.face && root.face.sceneActive && !Badge.video && !Lithic.reduceMotion
            glyph: root.face && root.face.scenePaused ? "play_arrow" : "pause"
            accessibleName: root.face && root.face.scenePaused ? I18n.tr("Play") : I18n.tr("Pause")
            onClicked: root.face.scenePaused = !root.face.scenePaused
        }
        IconButton {
            visible: !!root.face && root.face.sceneActive && !Badge.video && !Lithic.reduceMotion
            glyph: "replay"
            accessibleName: I18n.tr("Replay")
            onClicked: {
                root.face.flipped = false;
                root.face.scenePaused = false;
                root.face.replayScene();
                music.replay();
            }
        }
        CardVideo {
            compact: true
            owner: true
            activeView: root.opened && !!root.face?.liveDesign && !root.face.flipped
        }
        CardMusic {
            id: music
            compact: true
            owner: true
            activeView: root.opened && !!root.face?.liveDesign && !Badge.videoLoading && !Badge.video
            scenePaused: !!root.face?.scenePaused
        }
    }
}
