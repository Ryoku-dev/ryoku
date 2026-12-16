pragma ComponentBehavior: Bound

import QtQuick
import Lithic
import "../core"
import "../parts"

// 始, the beginning. On the right the two hands as Installing left them: touching across the
// 力 mark, which glows gold with a slow afterglow (parts/Reach, settled). On the left the
// chapter head decodes ("Ryoku is installed", "Restart into Ryoku"), two readouts and
// a quiet Power off under it, and the places to find Ryoku (the bridge's socials) in a row
// at the bottom left. Restart is the frame's gold seal
Item {
    id: page

    required property var host
    required property int panelIndex
    property string kanji: "始"
    property string title: T.tr("Ryoku is installed")
    property string lead: T.tr("Restart into Ryoku")
    property string nextLabel: T.tr("Restart")
    property bool ownsNext: false
    property string art: "hands"

    readonly property real u: page.host.unit
    readonly property bool done: Installer.phase === "done"
    // the words wait for the page's entrance
    property bool revealed: false

    onDoneChanged: page._publish()
    Component.onCompleted: page._publish()

    function _publish() {
        page.host.blockNext = !page.done;
        page.host.nextHint = page.done ? "" : T.tr("The install has not finished.");
    }

    function enter() {
        page._publish();
        page.revealed = true;
        head.enter();
    }

    // ───────────── the hands ─────────────

    // the hands as Installing left them: touching, the mark gold, the afterglow breathing
    Reach {
        id: reach
        x: page.host.col(7)
        y: 0
        width: page.host.width - page.host.margin - page.host.col(7)
        height: page.host.height
        bandTop: page.host.safeTop
        bandBottom: page.host.safeBottom
        unit: page.u
        ambient: page.host.ambient
        live: page.host.current
        settled: true
        showSteps: false
    }

    // ───────────── the words ─────────────

    ChapterHead {
        id: head
        x: page.host.col(1)
        y: page.host.safeTop
        width: page.host.span(1, 5)
        unit: page.u
        number: page.panelIndex + 1
        kanji: page.kanji
        title: page.done ? page.title : T.tr("Not finished yet")
        lead: page.done ? page.lead : T.tr("The install has not finished.")
    }

    Column {
        id: facts
        x: page.host.col(1)
        y: Math.round((head.y + head.height + 56 * page.u) / (8 * page.u)) * Math.round(8 * page.u)
        width: page.host.span(1, 5)
        spacing: 0
        opacity: page.revealed && page.done ? 1 : 0
        transform: Translate {
            y: page.revealed ? 0 : Math.round(12 * page.u)
            Behavior on y {
                NumberAnimation {
                    duration: Lithic.duration(420)
                    easing.type: Easing.BezierSpline
                    easing.bezierCurve: [0.16, 1, 0.3, 1, 1, 1]
                }
            }
        }
        Behavior on opacity {
            SequentialAnimation {
                PauseAnimation { duration: Lithic.reduceMotion ? 0 : 260 }
                NumberAnimation { duration: Lithic.duration(420) }
            }
        }

        Readout {
            unit: page.u
            tag: "SYSTEM"

            Label {
                anchors.verticalCenter: parent.verticalCenter
                text: Look.product
                typeRole: "body"
                inkRole: "fg"
                font.pixelSize: Math.round(13 * page.u)
            }
        }

        Readout {
            unit: page.u
            tag: Installer.dryRun ? "DRY RUN" : "MEDIUM"
            closed: !firmware.visible

            Label {
                anchors.verticalCenter: parent.verticalCenter
                width: parent.width
                text: Installer.dryRun ? T.tr("Nothing was written to this machine")
                    : T.tr("Take out the install medium before it restarts")
                typeRole: "body"
                inkRole: "fg2"
                font.pixelSize: Math.round(13 * page.u)
                elide: Text.ElideRight
            }
        }

        Readout {
            id: firmware
            visible: Installer.secureBootResult !== ""
            unit: page.u
            tag: "SECURE BOOT"
            closed: true

            Label {
                anchors.verticalCenter: parent.verticalCenter
                width: parent.width
                text: Installer.secureBootResult === "enrolled"
                    ? T.tr("Keys added. Switch it on in the firmware, or later in Ryoku Hub › About")
                    : T.tr("Signed. Clear the firmware's keys, then turn it on in Ryoku Hub › About")
                typeRole: "body"
                inkRole: "fg2"
                font.pixelSize: Math.round(13 * page.u)
                elide: Text.ElideRight
            }
        }

        Switch {
            visible: firmware.visible
            text: T.tr("Restart into firmware settings")
            detail: Installer.secureBootResult === "enrolled" ? T.tr("Turn Secure Boot on there")
                : T.tr("Clear the keys there first")
            checked: Installer.restartToFirmware
            onToggled: Installer.restartToFirmware = !Installer.restartToFirmware
        }

        Item {
            width: 1
            height: Math.round(16 * page.u)
        }

        Plaque {
            id: powerOff
            // its words on the column's edge, not its padding
            x: -Math.round(powerOff.sideInset)
            kind: "quiet"
            small: true
            text: T.tr("Power off")
            activeFocusOnTab: true
            enabled: page.done
            onClicked: Installer.power("poweroff")
            Magnet { label: "POWER OFF" }
        }
    }

    // ───────────── the community ─────────────

    SocialStrip {
        id: community
        x: page.host.col(1)
        width: page.host.span(1, 5)
        height: community.implicitHeight
        y: page.host.safeBottom - community.height
        unit: page.u
        gap: page.host.gutter
        label: T.tr("Find us")
        // they rise one after another once the words are in
        revealed: page.revealed
        // a light machine keeps the marks still; a click still turns a card into its code
        cycle: !Look.lite
        delay: 520
    }
}
