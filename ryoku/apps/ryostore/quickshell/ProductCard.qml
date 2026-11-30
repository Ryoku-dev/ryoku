import QtQuick
import Ryoku.Ui.Singletons
import "Singletons"

Item {
    id: card

    required property var item
    property bool selected: false
    property bool focusVisible: false
    property bool reducedMotion: false
    property bool hovered: hover.hovered
    property bool pressed: tap.pressed

    signal hoverChanged(bool hovered)
    signal activated()

    Rectangle {
        id: frame
        objectName: "ryostore-card-frame"
        anchors.fill: parent
        anchors.margins: Tokens.s2
        color: card.selected ? Tokens.tint5
              : (card.pressed ? Tokens.tint16 : (card.hovered ? Tokens.tint5 : Tokens.paper))
        border.width: card.focusVisible || card.selected ? Tokens.border * 2 : Tokens.border
        border.color: card.focusVisible ? Tokens.bone
                      : (card.selected || card.hovered ? Tokens.lineStrong : Tokens.line)
        scale: card.pressed ? 0.992 : (card.hovered ? 1.012 : 1)

        transform: Translate {
            y: card.pressed ? 0 : (card.hovered ? -Tokens.s1 : 0)
            Behavior on y {
                enabled: !card.reducedMotion
                NumberAnimation { duration: Tokens.move; easing.type: Tokens.ease }
            }
        }
        Behavior on scale {
            enabled: !card.reducedMotion
            NumberAnimation { duration: Tokens.snap; easing.type: Tokens.easeSnap }
        }
        Behavior on color {
            enabled: !card.reducedMotion
            ColorAnimation { duration: Tokens.snap }
        }
        Behavior on border.color {
            enabled: !card.reducedMotion
            ColorAnimation { duration: Tokens.snap }
        }

        ProductCover {
            id: cover
            anchors { left: parent.left; right: parent.right; top: parent.top }
            height: Math.round(parent.height * 0.67)
            item: card.item
            selected: false
            active: card.enabled && card.hovered && card.Window.window && card.Window.window.active
            zoomed: card.hovered || card.pressed
            reducedMotion: card.reducedMotion
        }

        // items from a store the user added wear its name on the cover
        Rectangle {
            id: sourceBadge
            objectName: "ryostore-card-source-badge"
            readonly property bool userSource: !!card.item && card.item.userSource === true
            visible: userSource
            anchors { left: cover.left; top: cover.top; margins: Tokens.s2 }
            width: Math.min(cover.width - Tokens.s2 * 2, sourceBadgeLabel.implicitWidth + Tokens.s2 * 2)
            height: sourceBadgeLabel.implicitHeight + Tokens.s1 * 2
            radius: Tokens.radius
            color: Tokens.paper
            border.width: Tokens.border
            border.color: card.hovered || card.selected ? Tokens.lineStrong : Tokens.line
            opacity: card.hovered || card.selected ? 1 : 0.92
            Behavior on border.color {
                enabled: !card.reducedMotion
                ColorAnimation { duration: Tokens.snap }
            }
            Behavior on opacity {
                enabled: !card.reducedMotion
                NumberAnimation { duration: Tokens.snap }
            }

            Text {
                id: sourceBadgeLabel
                anchors.centerIn: parent
                width: Math.min(implicitWidth, cover.width - Tokens.s2 * 4)
                text: String(card.item && (card.item.sourceName || card.item.source) || "").toUpperCase()
                color: Tokens.ink
                font.family: Tokens.mono
                font.pixelSize: Tokens.fMicro
                font.letterSpacing: Tokens.trackLabel
                elide: Text.ElideRight
            }
        }

        Column {
            objectName: "ryostore-cover-metadata"
            anchors {
                left: parent.left; leftMargin: Tokens.s3
                right: parent.right; rightMargin: Tokens.s3
                top: cover.bottom; topMargin: Tokens.s3
            }
            spacing: Tokens.s1

            Row {
                width: parent.width
                spacing: Tokens.s2

                Text {
                    width: parent.width - position.implicitWidth - parent.spacing
                    text: String(card.item && (card.item.name || card.item.id) || I18n.tr("Untitled"))
                    color: Tokens.ink
                    font.family: Tokens.display
                    font.pixelSize: Tokens.fRow
                    font.weight: Font.Medium
                    elide: Text.ElideRight
                }

                Text {
                    id: position
                    readonly property string tier: Store.resourceTierLabel(card.item)
                    objectName: "ryostore-card-category"
                    text: String(card.item && (card.item.categoryName || card.item.category) || "").toUpperCase()
                          + (tier !== "" ? " / " + tier : "")
                    color: Tokens.inkMuted
                    font.family: Tokens.mono
                    font.pixelSize: Tokens.fTiny
                    font.letterSpacing: Tokens.trackLabel
                    elide: Text.ElideRight
                }
            }

            ProvenanceTags {
                id: provenance
                objectName: "ryostore-card-provenance"
                width: parent.width
                item: card.item
            }

            Text {
                width: parent.width
                text: String(card.item && card.item.summary || "")
                visible: text !== ""
                color: Tokens.inkDim
                font.family: Tokens.ui
                font.pixelSize: Tokens.fSmall
                maximumLineCount: provenance.visible ? 1 : 2
                wrapMode: Text.Wrap
                elide: Text.ElideRight
            }
        }

        Rectangle {
            anchors { left: parent.left; right: parent.right; bottom: parent.bottom }
            height: Tokens.border * 2
            visible: card.selected
            color: Tokens.bone
        }
    }

    HoverHandler {
        id: hover
        cursorShape: Qt.PointingHandCursor
        onHoveredChanged: card.hoverChanged(hovered)
    }

    TapHandler {
        id: tap
        onTapped: card.activated()
    }
}
