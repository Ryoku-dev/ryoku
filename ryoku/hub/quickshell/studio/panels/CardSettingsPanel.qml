pragma ComponentBehavior: Bound

import QtQuick
import Lithic
import Ryoku.Ui.Singletons

// the card itself, shown while no layer is chosen: colours in plain sight, the rest in folds
Item {
    id: root
    property var project: null
    required property var canvas
    property Item overlayParent: null
    property var opened: ({})
    signal qmlRequested()

    readonly property var doc: root.project ? root.project.data : null
    readonly property var swatches: root.doc ? [
        { label: I18n.tr("Words"), color: root.doc.card.palette.ink },
        { label: I18n.tr("Accent"), color: root.doc.card.palette.accent },
        { label: I18n.tr("Plate"), color: root.doc.card.palette.plate },
        { label: I18n.tr("Border"), color: root.doc.card.palette.rim }
    ] : []

    Flickable {
        id: flick
        anchors.fill: parent
        contentHeight: page.implicitHeight + LithicTokens.space.s4
        boundsBehavior: Flickable.StopAtBounds
        clip: true

        Loader {
            id: page
            active: !!root.doc
            width: flick.width - LithicTokens.space.s4
            sourceComponent: Column {
                spacing: LithicTokens.space.s3
                Label {
                    width: parent.width
                    text: I18n.tr("The card")
                    typeRole: "title"
                }
                Label {
                    width: parent.width
                    text: I18n.tr("Press something on the card to change it. These are the card's own colours and finishes.")
                    typeRole: "detail"
                    inkRole: "fg2"
                    wrapMode: Text.Wrap
                    elide: Text.ElideNone
                }
                Fold {
                    memory: root.opened
                    key: "scene"
                    text: I18n.tr("Interactive scene")
                    sourceComponent: SceneControls { project: root.project; canvas: root.canvas; overlayParent: root.overlayParent; swatches: root.swatches }
                }
                Fold {
                    memory: root.opened
                    key: "surface"
                    text: I18n.tr("Foil and pixels")
                    sourceComponent: SceneControls { project: root.project; canvas: root.canvas; surface: true }
                }
                Fold {
                    memory: root.opened
                    key: "sticker"
                    text: I18n.tr("Layout and sticker")
                    sourceComponent: StickerControls {
                        project: root.project
                        swatches: root.swatches
                        overlayParent: root.overlayParent
                    }
                }
                CardColours {
                    width: parent.width
                    project: root.project
                    overlayParent: root.overlayParent
                }
                Fold {
                    memory: root.opened
                    key: "effects"
                    readonly property int count: (root.doc.card.effects || []).length
                    text: count > 0 ? I18n.tr("Finishes") + " · " + count : I18n.tr("Finishes")
                    sourceComponent: CardEffects {
                        project: root.project
                        swatches: root.swatches
                        overlayParent: root.overlayParent
                    }
                }
                Fold {
                    memory: root.opened
                    key: "words"
                    text: I18n.tr("Words and badge")
                    sourceComponent: CardWords {
                        project: root.project
                        swatches: root.swatches
                        overlayParent: root.overlayParent
                    }
                }
                Fold {
                    memory: root.opened
                    key: "depth"
                    text: I18n.tr("Depth")
                    sourceComponent: CardDepth { project: root.project }
                }
                Fold {
                    memory: root.opened
                    key: "qml"
                    text: I18n.tr("Your own QML")
                    sourceComponent: CardOwnQml {
                        project: root.project
                        overlayParent: root.overlayParent
                        onFileRequested: root.qmlRequested()
                    }
                }
            }
        }
    }
    ScrollRail {
        flickable: flick
        anchors.top: flick.top
        anchors.bottom: flick.bottom
        anchors.right: flick.right
    }
}
