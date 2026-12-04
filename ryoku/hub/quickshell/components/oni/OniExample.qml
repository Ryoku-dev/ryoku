pragma ComponentBehavior: Bound

import QtQuick
import Lithic
import Ryoku.Ui.Singletons

Column {
    id: root
    width: parent ? parent.width : 0
    spacing: LithicTokens.space.s2
    property int step: 0

    Timer {
        interval: 2400
        repeat: true
        running: root.visible && !!root.Window.window && root.Window.window.active && !Lithic.reduceMotion
        onTriggered: root.step = (root.step + 1) % 3
    }
    Item {
        width: parent.width
        implicitHeight: intro.implicitHeight
        Label {
            id: intro
            width: parent.width
            text: I18n.tr("With Oni Actions, select text or an image, open Oni, then choose an action.")
            typeRole: "body"
            wrapMode: Text.Wrap
            elide: Text.ElideNone
        }
    }
    CutRect {
        width: parent.width
        implicitHeight: example.implicitHeight + 2 * LithicTokens.space.s3
        fill: Lithic.stone4
        strokeColor: Lithic.vein
        strokeWidth: LithicTokens.size.hairline
        cut: LithicTokens.cut.small
        Column {
            id: example
            anchors.left: parent.left
            anchors.right: parent.right
            anchors.verticalCenter: parent.verticalCenter
            anchors.margins: LithicTokens.space.s3
            spacing: LithicTokens.space.s1
            Label {
                width: parent.width
                text: I18n.tr("Example: a phrase you want to translate")
                typeRole: "detail"
                inkRole: "fg2"
            }
            Flow {
                width: parent.width
                spacing: LithicTokens.space.s1
                Repeater {
                    model: [I18n.tr("Translate"), I18n.tr("Rewrite"), I18n.tr("Fix grammar"), I18n.tr("Continue writing")]
                    delegate: CutRect {
                        id: actionTile
                        required property int index
                        required property string modelData
                        width: action.implicitWidth + 2 * LithicTokens.space.s2
                        height: action.implicitHeight + 2 * LithicTokens.space.s1
                        cut: LithicTokens.cut.small
                        fill: root.step === 2 && index === 0 ? Lithic.alpha(Lithic.fg, LithicTokens.alpha.hoverPlane) : "transparent"
                        Label { id: action; anchors.centerIn: parent; text: actionTile.modelData; typeRole: "detail" }
                    }
                }
            }
        }
    }
    Label {
        width: parent.width
        text: I18n.tr("Text and image actions are being built. More Oni features are planned.")
        typeRole: "detail"
        inkRole: "fg2"
        wrapMode: Text.Wrap
        elide: Text.ElideNone
    }
}
