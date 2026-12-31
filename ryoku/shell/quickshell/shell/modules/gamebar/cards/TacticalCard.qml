pragma ComponentBehavior: Bound

import QtQuick
import shell.services
import ".."
import Ryoku.Ui.Singletons
import Lithic
import "../look"

GameBarCard {
    id: card

    title: I18n.tr("Tactical")
    ordinal: "09"
    gloss: "戦術"
    resizable: true

    readonly property var quickToggles: [
        { id: "dnd", label: I18n.tr("Quiet"), glyph: "notifications_off", on: Toggles.dnd, tone: "needsYou" },
        { id: "awake", label: I18n.tr("Awake"), glyph: "coffee", on: Toggles.keepAwake, tone: "becoming" },
        { id: "night", label: I18n.tr("Night"), glyph: "bedtime", on: Toggles.nightOn, tone: "needsYou" }
    ]

    function flip(id) {
        if (id === "dnd") Toggles.toggleDnd();
        else if (id === "awake") Toggles.toggleCaffeine();
        else if (id === "night") Toggles.toggleNight();
    }

    readonly property var profileLabels: {
        const list = PowerProfiles.profiles || [];
        const out = [];
        for (let i = 0; i < list.length; i++) {
            const p = list[i];
            if (p === "power-saver") out.push(I18n.tr("Saver"));
            else if (p === "balanced") out.push(I18n.tr("Balanced"));
            else if (p === "performance") out.push(I18n.tr("Perf"));
            else out.push(p);
        }
        return out;
    }

    readonly property int profileIndex: {
        const list = PowerProfiles.profiles || [];
        return Math.max(0, list.indexOf(PowerProfiles.profile));
    }

    readonly property string netStatus: {
        if (Network.connection && Network.connection.online === true) {
            if (Network.kind === "wifi" && Network.activeSsid.length > 0)
                return Network.activeSsid;
            if (Network.kind === "ethernet" || Network.kind === "wired")
                return I18n.tr("Wired");
            return I18n.tr("Online");
        }
        return I18n.tr("Offline");
    }

    readonly property real chromeH: card.grab * 2 + card.pad * 2 + card.head + Math.round(14 * card.s)
    preferredHeight: card.chromeH + (tacticalHost.wide ? Math.max(leftCol.implicitHeight, rightCol.implicitHeight)
        : (leftCol.implicitHeight + card.space2 + rightCol.implicitHeight))

    Component.onCompleted: PowerProfiles.setActive(card, true)
    Component.onDestruction: PowerProfiles.setActive(card, false)

    Flickable {
        id: tacticalFlick
        anchors.fill: parent
        contentWidth: width
        contentHeight: tacticalHost.wide
            ? Math.max(leftCol.implicitHeight, rightCol.implicitHeight)
            : (leftCol.implicitHeight + card.space2 + rightCol.implicitHeight)
        boundsBehavior: Flickable.StopAtBounds
        interactive: contentHeight > height
        clip: true

        Item {
            id: tacticalHost
            width: tacticalFlick.width - (tacticalRail.visible ? Math.round(8 * card.s) : 0)
            height: Math.max(tacticalFlick.height, tacticalFlick.contentHeight)
            readonly property bool wide: width >= Math.round(440 * card.s)

        // Left / Top: Hero Game Mode Master Banner + 3-across Quick Switches
        Column {
            id: leftCol
            anchors.left: parent.left
            anchors.top: parent.top
            width: tacticalHost.wide ? Math.round(parent.width * 0.48) : parent.width
            spacing: card.space2

            // Hero Game Mode master switch
            Item {
                id: gmBanner
                width: parent.width
                height: Math.round(52 * card.s)
                readonly property bool active: Toggles.gameMode
                property real held: gmArea.pressed ? 1 : 0
                ChiselNumberBehavior on held { duration: Lithic.style.motion.press }

                CutRect {
                    anchors.fill: parent
                    part: "card"
                    partTo: "buttonPress"
                    morph: gmBanner.held
                    fill: gmBanner.active
                        ? Lithic.mix(GameBarTone.card, GameBarTone.jade, GameBarTone.dark ? 0.22 : 0.14)
                        : (gmArea.containsMouse ? GameBarTone.field : GameBarTone.card)
                    strokeColor: gmBanner.active ? GameBarTone.jade : GameBarTone.cardStroke
                    strokeWidth: LithicTokens.size.hairline
                    ChiselColorBehavior on fill { duration: GameBarTone.dur(140) }
                    ChiselColorBehavior on strokeColor { duration: GameBarTone.dur(140) }
                }

                Item {
                    anchors.fill: parent
                    anchors.leftMargin: Math.round(12 * card.s)
                    anchors.rightMargin: Math.round(12 * card.s)

                    Row {
                        anchors.left: parent.left
                        anchors.right: gmPill.left
                        anchors.rightMargin: Math.round(8 * card.s)
                        anchors.verticalCenter: parent.verticalCenter
                        spacing: Math.round(10 * card.s)

                        Glyph {
                            anchors.verticalCenter: parent.verticalCenter
                            name: "sports_esports"
                            size: 22
                            ink: gmBanner.active ? GameBarTone.jade : GameBarTone.ink2
                        }

                        Column {
                            anchors.verticalCenter: parent.verticalCenter
                            width: Math.max(0, parent.width - Math.round(32 * card.s))
                            spacing: 1 * card.s

                            Label {
                                width: parent.width
                                text: I18n.tr("Game mode")
                                elide: Text.ElideRight
                                typeRole: "label"
                                font.weight: Font.Bold
                                ink: GameBarTone.ink
                            }
                            Label {
                                width: parent.width
                                text: gmBanner.active ? I18n.tr("Notifications silenced") : I18n.tr("Tap to engage")
                                elide: Text.ElideRight
                                typeRole: "caption"
                                ink: gmBanner.active ? GameBarTone.jade : GameBarTone.ink3
                            }
                        }
                    }

                    CutRect {
                        id: gmPill
                        anchors.right: parent.right
                        anchors.verticalCenter: parent.verticalCenter
                        width: gmStateLbl.implicitWidth + Math.round(14 * card.s)
                        height: Math.round(22 * card.s)
                        part: "chip"
                        fill: gmBanner.active ? GameBarTone.jade : GameBarTone.field

                        Label {
                            id: gmStateLbl
                            anchors.centerIn: parent
                            text: gmBanner.active ? I18n.tr("Live") : I18n.tr("Off")
                            typeRole: "monoSm"
                            font.capitalization: Font.AllUppercase
                            font.weight: Font.Bold
                            ink: gmBanner.active ? Lithic.inkOn(GameBarTone.jade) : GameBarTone.ink3
                        }
                    }
                }

                MouseArea {
                    id: gmArea
                    anchors.fill: parent
                    hoverEnabled: true
                    cursorShape: Qt.PointingHandCursor
                    onClicked: Toggles.toggleGame()
                }
            }

            // 3-across tactile quick switches
            Row {
                width: parent.width
                spacing: card.space2

                Repeater {
                    model: card.quickToggles
                    delegate: Item {
                        id: qSw
                        required property var modelData
                        readonly property bool on: modelData.on === true
                        property real held: qArea.pressed ? 1 : 0
                        ChiselNumberBehavior on held { duration: Lithic.style.motion.press }

                        width: (parent.width - card.space2 * 2) / 3
                        height: Math.round(54 * card.s)

                        CutRect {
                            anchors.fill: parent
                            part: "card"
                            partTo: "buttonPress"
                            morph: qSw.held
                            fill: qSw.on ? GameBarTone.container
                                : (qArea.containsMouse ? GameBarTone.field : GameBarTone.card)
                            strokeColor: qSw.on ? Lithic.alpha(GameBarTone.select, 0.65) : GameBarTone.cardStroke
                            strokeWidth: LithicTokens.size.hairline
                            ChiselColorBehavior on fill { duration: GameBarTone.dur(120) }
                        }

                        Column {
                            anchors.centerIn: parent
                            spacing: Math.round(3 * card.s)
                            transform: Translate {
                                y: qArea.pressed ? Lithic.pressSink * card.s : 0
                                ChiselNumberBehavior on y { duration: Lithic.style.motion.press }
                            }

                            Glyph {
                                anchors.horizontalCenter: parent.horizontalCenter
                                name: qSw.modelData.glyph
                                size: 18
                                ink: qSw.on ? GameBarTone.select : GameBarTone.ink2
                            }
                            Label {
                                anchors.horizontalCenter: parent.horizontalCenter
                                text: qSw.modelData.label
                                typeRole: "caption"
                                font.weight: qSw.on ? Font.DemiBold : Font.Normal
                                ink: qSw.on ? GameBarTone.containerInk : GameBarTone.ink2
                            }
                        }

                        MouseArea {
                            id: qArea
                            anchors.fill: parent
                            hoverEnabled: true
                            cursorShape: Qt.PointingHandCursor
                            onClicked: card.flip(qSw.modelData.id)
                        }
                    }
                }
            }
        }

        // Right / Bottom: Power profile, Brightness, Network + Mic
        Column {
            id: rightCol
            x: tacticalHost.wide ? leftCol.width + card.space2 : 0
            y: tacticalHost.wide ? 0 : leftCol.height + card.space2
            width: tacticalHost.wide ? parent.width - leftCol.width - card.space2 : parent.width
            spacing: card.space2

            CutRect {
                visible: PowerProfiles.available
                width: parent.width
                height: Math.round(62 * card.s)
                part: "card"
                fill: GameBarTone.card
                strokeColor: GameBarTone.cardStroke
                strokeWidth: LithicTokens.size.hairline

                Column {
                    anchors.fill: parent
                    anchors.margins: Math.round(8 * card.s)
                    spacing: Math.round(4 * card.s)

                    Label {
                        text: I18n.tr("Power profile")
                        typeRole: "monoSm"
                        font.capitalization: Font.AllUppercase
                        font.letterSpacing: 0.9
                        inkRole: "fg3"
                    }

                    Segmented {
                        width: parent.width
                        model: card.profileLabels
                        currentIndex: card.profileIndex
                        onActivated: index => {
                            const list = PowerProfiles.profiles || [];
                            if (index >= 0 && index < list.length)
                                PowerProfiles.setProfile(list[index]);
                        }
                    }
                }
            }

            CutRect {
                visible: Devices.backlightAvailable
                width: parent.width
                height: Math.round(50 * card.s)
                part: "card"
                fill: GameBarTone.card
                strokeColor: GameBarTone.cardStroke
                strokeWidth: LithicTokens.size.hairline

                Column {
                    anchors.fill: parent
                    anchors.margins: Math.round(8 * card.s)
                    spacing: Math.round(2 * card.s)

                    Item {
                        width: parent.width
                        height: Math.round(14 * card.s)
                        Label {
                            anchors.left: parent.left
                            anchors.verticalCenter: parent.verticalCenter
                            text: I18n.tr("Brightness")
                            typeRole: "monoSm"
                            font.capitalization: Font.AllUppercase
                            inkRole: "fg3"
                        }
                        Label {
                            anchors.right: parent.right
                            anchors.verticalCenter: parent.verticalCenter
                            text: Devices.backlightPct + "%"
                            typeRole: "monoSm"
                            ink: GameBarTone.ink2
                            numeric: true
                        }
                    }

                    Slider {
                        width: parent.width
                        height: Math.round(20 * card.s)
                        from: 1
                        to: 100
                        stepSize: 1
                        value: Devices.backlightPct
                        plane: GameBarTone.card
                        Accessible.name: I18n.tr("Brightness")
                        onMoved: Devices.setBacklight(value)
                    }
                }
            }

            CutRect {
                width: parent.width
                height: Math.round(42 * card.s)
                part: "card"
                fill: GameBarTone.card
                strokeColor: GameBarTone.cardStroke
                strokeWidth: LithicTokens.size.hairline

                Item {
                    anchors.fill: parent
                    anchors.leftMargin: Math.round(10 * card.s)
                    anchors.rightMargin: Math.round(6 * card.s)

                    Row {
                        anchors.left: parent.left
                        anchors.right: micPlaque.left
                        anchors.rightMargin: Math.round(8 * card.s)
                        anchors.verticalCenter: parent.verticalCenter
                        spacing: Math.round(8 * card.s)

                        Flake {
                            anchors.verticalCenter: parent.verticalCenter
                            tone: Network.connection && Network.connection.online === true ? "alive" : "failed"
                        }

                        Label {
                            anchors.verticalCenter: parent.verticalCenter
                            width: Math.max(0, parent.width - Math.round(24 * card.s))
                            text: card.netStatus
                            elide: Text.ElideRight
                            typeRole: "detail"
                            ink: GameBarTone.ink
                        }
                    }

                    Plaque {
                        id: micPlaque
                        anchors.right: parent.right
                        anchors.verticalCenter: parent.verticalCenter
                        small: true
                        kind: Toggles.micMuted ? "dangerLine" : "quiet"
                        glyph: Toggles.micMuted ? "mic_off" : "mic"
                        text: Toggles.micMuted ? I18n.tr("Muted") : I18n.tr("Mic")
                        onClicked: Toggles.toggleMic()
                    }
                }
            }
        }
    }
    }

    ScrollRail {
        id: tacticalRail
        flickable: tacticalFlick
        anchors.right: parent.right
        anchors.top: parent.top
        anchors.bottom: parent.bottom
    }
}
