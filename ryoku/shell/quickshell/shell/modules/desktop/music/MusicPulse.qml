import QtQuick
import shell.modules.desktop.Singletons

// The now-playing pulse: a few bars that bounce while sound is moving, the small
// living sign a track is actually playing. Each bar's height is a function of the
// host's shared 20 Hz tick, so no animation of its own runs; when `live` drops
// the bars fall to a flat rest and the tick stops, so a paused or hidden sheet
// costs nothing.
Item {
    id: eq

    property real s: 1
    property color color: Theme.ink
    property bool live: false
    property int tick: 0
    property int bars: 4

    readonly property real barW: 3 * eq.s
    readonly property real gap: 2.5 * eq.s
    readonly property real maxH: 13 * eq.s
    readonly property real rest: 0.28

    implicitWidth: eq.bars * eq.barW + (eq.bars - 1) * eq.gap
    implicitHeight: eq.maxH

    Row {
        anchors.centerIn: parent
        spacing: eq.gap

        Repeater {
            model: eq.bars

            delegate: Item {
                id: bar
                required property int index
                width: eq.barW
                height: eq.maxH

                readonly property real level: 0.22 + 0.78 * Math.abs(Math.sin(
                    eq.tick * (0.29 + bar.index * 0.07) + bar.index * 1.9))

                Rectangle {
                    anchors.bottom: parent.bottom
                    width: parent.width
                    radius: width / 2
                    color: eq.color
                    height: (eq.live ? bar.level : eq.rest) * eq.maxH
                }
            }
        }
    }
}
