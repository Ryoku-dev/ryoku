pragma ComponentBehavior: Bound

import QtQuick
import Lithic
import Ryoku.Ui.Singletons
import "../../Singletons"

// Home's card is authoritative here. Classic artwork stays behind an explicit
// editor tab, so a design is never silently replaced by the default portrait.
Item {
    id: root
    signal editRequested()
    signal shareRequested()
    signal sectionRequested(string name)
    readonly property string title: preview.card?.liveDesign?.name || Badge.ownDesign?.name || I18n.tr("Classic card")

    StudioPreview {
        id: preview
        current: true
        height: parent.height
        width: parent.width - details.width - LithicTokens.space.s5
    }
    Flickable {
        id: details
        width: Math.min(root.width * .45, 480)
        height: parent.height
        anchors.right: parent.right
        contentHeight: Math.max(height, content.height)
        boundsBehavior: Flickable.StopAtBounds
        clip: true
        Column {
            id: content
            y: Math.max(0, (details.height - height) / 2)
            width: details.width - LithicTokens.space.s4
            spacing: LithicTokens.space.s4
            Label {
                typeRole: "group"
                text: I18n.tr("On your Home")
                ink: Lithic.gold
            }
            Label {
                width: parent.width
                typeRole: "title"
                wrapMode: Text.Wrap
                elide: Text.ElideNone
                text: root.title
            }
            Label {
                width: parent.width
                typeRole: "body"
                ink: Lithic.fg2
                text: preview.interactive && preview.card?.sceneSettings?.preset === "dragon"
                    ? I18n.tr("Drag sideways to circle the dragon or vertically to look down from above. The dragon moves and breathes on its own. Send a playable copy to keep the interaction in Binder.")
                    : preview.interactive ? I18n.tr("Drag to explore, scroll to zoom or tap the scene. Send a playable copy to keep the interaction in Binder.")
                    : Badge.live ? I18n.tr("This design follows your edits. Open it to change the layers, animation or finish.")
                                 : I18n.tr("Choose a picture or GIF for the portrait. Create a design to use the entire card.")
                wrapMode: Text.Wrap
                elide: Text.ElideNone
            }
            Flow {
                width: parent.width
                spacing: LithicTokens.space.s2
                Plaque {
                    glyph: "brush"
                    text: Badge.live ? I18n.tr("Edit this design") : I18n.tr("Choose picture")
                    kind: "gold"
                    onClicked: root.editRequested()
                }
                Plaque {
                    glyph: "share"
                    text: I18n.tr("Share")
                    kind: "line"
                    onClicked: root.shareRequested()
                }
            }
            Flow {
                width: parent.width
                spacing: LithicTokens.space.s2
                Plaque {
                    small: true
                    kind: "quiet"
                    glyph: "add"
                    text: I18n.tr("New design")
                    onClicked: root.sectionRequested("create")
                }
                Plaque {
                    small: true
                    kind: "quiet"
                    glyph: "military_tech"
                    text: I18n.tr("Team badge")
                    onClicked: root.sectionRequested("badge")
                }
            }
        }
    }
    ScrollRail {
        flickable: details
        anchors.top: details.top
        anchors.bottom: details.bottom
        anchors.right: details.right
    }
}
