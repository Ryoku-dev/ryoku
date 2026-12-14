import QtQuick
import Lithic as L

// bounded integer, as two buttons: the row's readout says the number. Holding
// repeats, and a spent bound goes quiet.
Row {
    id: step

    property int value: 0
    property int from: 0
    property int to: 100
    property int stepBy: (to - from) > 60 ? 4 : 1
    signal modified(int v)
    // what a setting row keeps free for it, whatever width its host reserved
    readonly property real leastWidth: implicitWidth

    function activate(up) { bump(up) }
    function bump(up) {
        modified(Math.max(from, Math.min(to, value + (up ? stepBy : -stepBy))));
    }

    spacing: L.LithicTokens.space.s1

    Repeater {
        model: [false, true]
        L.IconPlaque {
            required property bool modelData
            small: true
            kind: "tonal"
            glyph: modelData ? "add" : "remove"
            accessibleName: modelData ? L.Lithic.tr("Increase") : L.Lithic.tr("Decrease")
            enabled: modelData ? step.value < step.to : step.value > step.from
            focusPolicy: Qt.TabFocus
            autoRepeat: true
            autoRepeatDelay: 400
            autoRepeatInterval: 125
            onClicked: step.bump(modelData)
        }
    }
}
