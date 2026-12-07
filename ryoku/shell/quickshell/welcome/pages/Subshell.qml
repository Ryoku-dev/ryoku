pragma ComponentBehavior: Bound

import QtQuick
import QtQuick.Templates as T
import Quickshell
import Lithic
import Ryoku.Ui.Singletons
import "../parts"

// the whole desktop to wear: two real subshells side by side, their own screenshots, and one
// liquid plate under the one in use. A choice is the daemon's: the plate follows the live
// barStyle, and the card being switched to while the daemon restarts the shell
Item {
    id: root

    required property var host

    readonly property var subshells: [
        { id: "kairos", name: I18n.tr("Kairos"), line: I18n.tr("A clock island that grows into music, quick settings and apps.") },
        { id: "orpheus", name: I18n.tr("Orpheus"), line: I18n.tr("A liquid edge that moves with your music.") }
    ]
    readonly property var planes: Lithic.planes()
    // the plate goes where the daemon is taking the desktop, then stays where it landed
    readonly property string marked: root.host.subshellBusy !== "" ? root.host.subshellBusy : root.host.subshell
    readonly property int markedIndex: root.subshells.findIndex(s => s.id === root.marked)

    function enter() {
        head.enter();
        tategaki.enter();
        markRise.play();
        for (let i = 0; i < cards.count; i++) {
            const card = cards.itemAt(i);
            if (card)
                card.rise.play();
        }
    }

    Head {
        id: head
        x: 0
        y: 0
        width: Math.max(0, root.width - tategaki.width - 48)
        number: "03"
        title: I18n.tr("Choose your subshell")
        lead: I18n.tr("A subshell is a whole desktop: bar, panels and quick settings. Both ship with Ryoku. Switch any time.")
    }

    Tategaki {
        id: tategaki
        anchors.right: parent.right
        anchors.rightMargin: 8
        y: 0
        text: "殻"
    }

    Item {
        id: deck

        // the plate stands this far outside the card it marks
        readonly property real pad: 6
        readonly property real gap: 24
        readonly property real cardWidth: Math.max(0, (deck.width - deck.pad * 2 - deck.gap) / 2)
        readonly property real cardHeight: Math.max(0, deck.height - deck.pad * 2)

        x: 0
        y: Math.max(head.height, tategaki.height * 0.75) + 28
        width: root.width
        height: Math.max(0, root.height - deck.y)

        LiquidMark {
            id: mark
            visible: root.markedIndex >= 0
            key: root.marked
            vertical: false
            targetX: root.markedIndex >= 0 ? root.markedIndex * (deck.cardWidth + deck.gap) : 0
            targetY: 0
            targetWidth: root.markedIndex >= 0 ? deck.cardWidth + deck.pad * 2 : 0
            targetHeight: deck.height
            cut: LithicTokens.cut.large
            fill: Lithic.container
            strokeColor: Lithic.sel
            strokeWidth: 1.5
        }

        Reveal {
            id: markRise
            item: mark
            order: 3
        }

        Repeater {
            id: cards
            model: root.subshells

            delegate: T.AbstractButton {
                id: card

                required property int index
                required property var modelData
                readonly property string subshellId: card.modelData.id
                readonly property bool inUse: root.host.subshell === card.subshellId
                readonly property bool busy: root.host.subshellBusy === card.subshellId
                readonly property bool lit: card.hovered || card.visualFocus
                readonly property real inner: 18
                readonly property real textHeight: nameLabel.height + 4 + lineLabel.height + 12 + stateRow.height
                readonly property Reveal rise: Reveal {
                    item: card
                    order: 3 + card.index
                }

                function choose() {
                    if (card.inUse || root.host.subshellBusy !== "")
                        return;
                    root.host.chooseSubshell(card.subshellId);
                }

                x: deck.pad + card.index * (deck.cardWidth + deck.gap)
                y: deck.pad
                width: deck.cardWidth
                height: deck.cardHeight
                padding: 0
                hoverEnabled: true
                focusPolicy: Qt.StrongFocus
                text: card.modelData.name
                Accessible.role: Accessible.RadioButton
                Accessible.name: card.modelData.name
                Accessible.description: card.modelData.line
                Accessible.checked: card.inUse
                onClicked: card.choose()
                Keys.onReturnPressed: card.choose()
                Keys.onEnterPressed: card.choose()

                background: null

                contentItem: Item {
                    Item {
                        id: lifted
                        width: card.width
                        height: card.height

                        transform: Translate {
                            y: (card.hovered ? -4 : 0) + (card.pressed ? Lithic.pressSink : 0)
                            Behavior on y {
                                NumberAnimation {
                                    duration: Lithic.duration(240)
                                    easing.type: Easing.OutCubic
                                }
                            }
                        }

                        FocusRing {
                            x: -outset
                            y: -outset
                            width: lifted.width + outset * 2
                            height: lifted.height + outset * 2
                            cut: LithicTokens.cut.large
                            keyboardFocusVisible: card.visualFocus
                        }

                        CutRect {
                            id: face
                            anchors.fill: parent
                            cut: LithicTokens.cut.large
                            fill: root.planes.card
                            strokeWidth: 1
                            strokeColor: card.lit ? Lithic.fg2 : Lithic.vein
                            Behavior on strokeColor {
                                ColorAnimation {
                                    duration: Lithic.duration(card.lit ? LithicTokens.motion.hoverIn : LithicTokens.motion.hoverOut)
                                    easing.type: Easing.OutCubic
                                }
                            }

                            // the subshell's own screenshot, a 16:9 window onto it
                            Item {
                                id: shot
                                readonly property real room: Math.max(0, face.height - card.inner * 2 - 16 - card.textHeight)
                                x: card.inner
                                y: card.inner
                                width: Math.max(0, Math.min(face.width - card.inner * 2, shot.room * 16 / 9))
                                height: shot.width * 9 / 16
                                clip: true

                                Hatch {
                                    anchors.fill: parent
                                    visible: picture.status !== Image.Ready
                                    color: Lithic.vein
                                }

                                Image {
                                    id: picture
                                    anchors.fill: parent
                                    // the shell tree sits beside this one; a relative url out of the config root
                                    // lands in Quickshell's qrc black hole, so go through the real directory
                                    source: "file://" + Quickshell.shellDir + "/../shell/subshells/" + card.subshellId + "/preview.webp"
                                    sourceSize.width: 1280
                                    sourceSize.height: 720
                                    fillMode: Image.PreserveAspectCrop
                                    asynchronous: true
                                    smooth: true
                                    mipmap: true
                                    opacity: picture.status === Image.Ready ? 1 : 0
                                    scale: card.hovered ? 1.035 : 1
                                    Behavior on opacity {
                                        NumberAnimation {
                                            duration: Lithic.duration(LithicTokens.motion.navigate)
                                            easing.type: Easing.BezierSpline
                                            easing.bezierCurve: Lithic.curve
                                        }
                                    }
                                    Behavior on scale {
                                        NumberAnimation {
                                            duration: Lithic.duration(240)
                                            easing.type: Easing.OutCubic
                                        }
                                    }
                                }

                                // a hairline frame
                                Rectangle {
                                    anchors.fill: parent
                                    color: "transparent"
                                    border.width: 1
                                    border.color: Lithic.edge
                                }
                            }

                            Label {
                                id: nameLabel
                                x: card.inner
                                anchors.top: shot.bottom
                                anchors.topMargin: 16
                                width: face.width - card.inner * 2
                                text: card.modelData.name
                                typeRole: "title"
                                font.pixelSize: 24
                                font.weight: Font.DemiBold
                                lineHeight: 30
                            }

                            Label {
                                id: lineLabel
                                x: card.inner
                                anchors.top: nameLabel.bottom
                                anchors.topMargin: 4
                                width: face.width - card.inner * 2
                                text: card.modelData.line
                                typeRole: "body"
                                inkRole: "fg2"
                            }

                            Item {
                                id: stateRow
                                x: card.inner
                                anchors.top: lineLabel.bottom
                                anchors.topMargin: 12
                                width: face.width - card.inner * 2
                                height: 22

                                Row {
                                    anchors.verticalCenter: parent.verticalCenter
                                    visible: card.busy
                                    spacing: 8
                                    Working {
                                        anchors.verticalCenter: parent.verticalCenter
                                        active: card.busy
                                        size: 14
                                    }
                                    Label {
                                        anchors.verticalCenter: parent.verticalCenter
                                        text: I18n.tr("Switching")
                                        typeRole: "label"
                                        inkRole: "fg2"
                                    }
                                }

                                Claim {
                                    anchors.verticalCenter: parent.verticalCenter
                                    visible: !card.busy && card.inUse
                                    tone: "alive"
                                    text: I18n.tr("In use")
                                }

                                Label {
                                    anchors.verticalCenter: parent.verticalCenter
                                    visible: !card.busy && !card.inUse
                                    text: I18n.tr("Click to wear it")
                                    typeRole: "monoSm"
                                    inkRole: "fg3"
                                    opacity: card.lit ? 1 : 0.8
                                    Behavior on opacity {
                                        NumberAnimation {
                                            duration: Lithic.duration(LithicTokens.motion.hoverIn)
                                            easing.type: Easing.OutCubic
                                        }
                                    }
                                }
                            }
                        }
                    }
                }
            }
        }
    }
}
