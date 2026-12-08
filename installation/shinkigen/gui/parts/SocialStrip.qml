pragma ComponentBehavior: Bound

import QtQuick
import Lithic
import "../core"

// the places to find Ryoku as one strip: a label on a hairline, then every card the bridge's
// `socials` op lists ([{id, label, url, size, rows}]) in one row that runs exactly the
// strip's width. Each card shows the platform's logo (art/socials/<id>.svg, Simple Icons,
// CC0) or, for the docs, the 力 mark, as a dot matrix. While `cycle` runs, the cards turn
// into their QR codes on their own, one after another: each code holds about 6 s to be
// scanned, then the card goes back to its mark and rests, and the windows are staggered so
// one or two codes show at a time, never all. A click pins a card as its code; `showQr`
// pins every card. Reduced motion keeps the marks still (a click still pins). The cards
// rise in one after another when `revealed`
Item {
    id: root

    property string label: ""
    property real unit: 1
    property real gap: Math.round(16 * root.unit)
    // pin every card as its code
    property bool showQr: false
    // let the cards turn into their codes on their own
    property bool cycle: true
    property bool revealed: true
    // ms before the first card rises
    property int delay: 0
    // the cards, from the bridge
    property var socials: []

    // one card's code window: the 700 ms morph in, then 6 s to scan
    readonly property int window: 6700
    // the cycle: wide enough that the evenly staggered windows overlap two deep at most
    readonly property int period: Math.max(root.window * 2, Math.ceil(root.window * root.count / 2))
    readonly property bool _cycling: root.cycle && root.revealed && root.visible && root.count > 0
        && !Lithic.reduceMotion
    // the clock: when the cycle began (after the marks have been seen for a moment), and now
    property real _start: 0
    property real _now: 0

    on_CyclingChanged: {
        if (root._cycling) {
            root._now = Date.now();
            root._start = root._now + root.delay + 2400;
        }
    }

    // four ticks a second, only while the cycle runs: enough for 700 ms morphs to start on time
    Timer {
        interval: 250
        repeat: true
        running: root._cycling
        onTriggered: root._now = Date.now()
    }

    // the number of the code window card `i` is in now, or -1 between windows. The cards
    // take their turns out of order (0, 3, 1, 4, 2, 5 for six), so neighbours rarely turn
    // one right after the other
    function windowOf(i) {
        const n = root.count;
        if (!root._cycling || n === 0)
            return -1;
        const slot = i % 2 === 0 ? i / 2 : Math.ceil(n / 2) + (i - 1) / 2;
        const d = root._now - (root._start + slot * root.period / n);
        if (d < 0)
            return -1;
        const k = Math.floor(d / root.period);
        return d - k * root.period < root.window ? k : -1;
    }

    // the marks drawn from text rather than a logo file
    readonly property var glyphs: ({ docs: "力" })
    readonly property var logos: ["discord", "youtube", "reddit", "x", "kofi"]
    readonly property int count: root.socials.length
    readonly property real side: root.count > 0
        ? Math.floor((root.width - root.gap * (root.count - 1)) / root.count) : 0
    // what is left over spreads into the gaps, so the last card ends on the strip's edge
    readonly property real spread: root.count > 1 ? (root.width - root.side * root.count) / (root.count - 1) : 0

    implicitHeight: tagRow.height + Math.round(12 * root.unit) + cards.height
    visible: root.count > 0

    Component.onCompleted: {
        Installer.call("socials", {}, (ok, result, error) => {
            if (ok && result && result.items)
                root.socials = result.items;
            else
                console.warn("shinkigen: socials:", error);
        });
    }

    function _logo(id) {
        return root.logos.indexOf(id) >= 0 ? "file://" + Look.guiDir + "/art/socials/" + id + ".svg" : "";
    }

    // the label on a hairline that runs to the strip's edge
    Item {
        id: tagRow
        width: root.width
        height: Math.round(16 * root.unit)
        opacity: root.revealed ? 1 : 0
        Behavior on opacity {
            SequentialAnimation {
                PauseAnimation { duration: Lithic.reduceMotion ? 0 : Math.max(0, root.delay - 100) }
                NumberAnimation { duration: Lithic.duration(420) }
            }
        }

        Label {
            id: tag
            anchors.verticalCenter: parent.verticalCenter
            text: root.label
            typeRole: "label"
            inkRole: "fg3"
            font.pixelSize: Math.round(12 * root.unit)
        }

        Rectangle {
            x: Math.round(tag.width + 12 * root.unit)
            y: Math.round(tagRow.height / 2)
            width: Math.max(0, tagRow.width - x)
            height: 1
            color: Lithic.vein
        }
    }

    Row {
        id: cards
        y: tagRow.height + Math.round(12 * root.unit)
        spacing: root.spread
        height: cards.childrenRect.height

        Repeater {
            model: root.socials

            SocialCard {
                id: card
                required property var modelData
                required property int index
                readonly property string kind: String(card.modelData.id || "")
                readonly property int lag: Lithic.reduceMotion ? 0 : root.delay + [0, 55, 120, 170, 215, 270][card.index % 6]

                width: root.side
                height: root.side + card._captionRoom
                unit: root.unit
                label: String(card.modelData.label || "")
                url: String(card.modelData.url || "")
                logo: root._logo(card.kind)
                glyph: root.glyphs[card.kind] || String(card.modelData.label || "?").charAt(0)
                // as the bridge sent it: a QVariantList is no JS Array, and the card reads
                // it by index
                qrRows: card.modelData.rows
                showQr: root.showQr
                autoWindow: root.windowOf(card.index)
                // an address fits under a wide card only
                captionAddress: root.side >= 150 * root.unit
                opacity: root.revealed ? 1 : 0
                transform: Translate {
                    y: root.revealed ? 0 : Math.round(16 * root.unit)
                    Behavior on y {
                        SequentialAnimation {
                            PauseAnimation { duration: card.lag }
                            NumberAnimation {
                                duration: Lithic.duration(420)
                                easing.type: Easing.BezierSpline
                                easing.bezierCurve: [0.16, 1, 0.3, 1, 1, 1]
                            }
                        }
                    }
                }
                Behavior on opacity {
                    SequentialAnimation {
                        PauseAnimation { duration: card.lag }
                        NumberAnimation { duration: Lithic.duration(420) }
                    }
                }

                // the caption under each card already names it, so the Reticle brackets the
                // card without a label (a label above would cross the strip's header)
                Magnet {
                    label: card.qrShown ? "QR  " + card.label.toUpperCase() : card.label.toUpperCase()
                    labelSide: "none"
                }
            }
        }
    }
}
