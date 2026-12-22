import QtQuick
import Lithic
import Ryoku.Ui.Singletons

// A card file in the binder, as the pictures the locked box drew: its poster, and its loop while
// the pointer rests on it or when `animate` is set. Nothing of the card's own code runs here.
Item {
    id: root

    required property var entry
    property bool interactive: true
    property bool animate: false
    signal chosen()

    readonly property bool pointed: root.visible && root.interactive && pointer.containsMouse && !Lithic.reduceMotion
    readonly property bool moving: !!root.entry.loop && (root.animate || root.pointed)
    height: width * 880 / 630
    activeFocusOnTab: root.interactive
    Accessible.role: root.interactive ? Accessible.Button : Accessible.Graphic
    Accessible.name: I18n.tr("%1, card file").arg(root.entry.name)
    Keys.onReturnPressed: if (root.interactive) root.chosen()
    Keys.onEnterPressed: if (root.interactive) root.chosen()
    Keys.onSpacePressed: if (root.interactive) root.chosen()

    CutRect {
        anchors.fill: parent
        part: "card"
        fill: Lithic.stone2
        strokeWidth: root.activeFocus ? 2 : 1
        strokeColor: root.activeFocus ? Lithic.gold : Lithic.vein
    }
    Image {
        anchors.fill: parent
        anchors.margins: 2
        visible: !root.moving
        source: root.entry.poster ? "file://" + root.entry.poster : ""
        fillMode: Image.PreserveAspectCrop
        cache: false
        asynchronous: true
    }
    AnimatedImage {
        anchors.fill: parent
        anchors.margins: 2
        visible: root.moving
        source: root.moving ? "file://" + root.entry.loop : ""
        fillMode: Image.PreserveAspectCrop
        cache: false
        playing: root.moving
    }
    Column {
        anchors.centerIn: parent
        width: parent.width - 24
        spacing: LithicTokens.space.s2
        visible: !root.entry.poster
        Label { width: parent.width; text: root.entry.name; textFormat: Text.PlainText; typeRole: "title"; horizontalAlignment: Text.AlignHCenter; wrapMode: Text.Wrap; maximumLineCount: 3 }
        Label { width: parent.width; text: I18n.tr("The locked box has not drawn this card."); typeRole: "detail"; inkRole: "fg2"; horizontalAlignment: Text.AlignHCenter; wrapMode: Text.Wrap; elide: Text.ElideNone }
    }
    // the mark every card file wears, so a picture card is never mistaken for one
    CutRect {
        x: 8
        y: 8
        width: markRow.implicitWidth + 16
        height: markRow.implicitHeight + 8
        cut: 5
        fill: Lithic.alpha(Lithic.ground, 0.86)
        strokeWidth: 1
        strokeColor: Lithic.gold
        Row {
            id: markRow
            anchors.centerIn: parent
            spacing: LithicTokens.space.s1
            Glyph { anchors.verticalCenter: parent.verticalCenter; name: "package_2"; size: 14; ink: Lithic.gold }
            Label { anchors.verticalCenter: parent.verticalCenter; text: I18n.tr("Card file"); typeRole: "caption"; ink: Lithic.gold }
        }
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
