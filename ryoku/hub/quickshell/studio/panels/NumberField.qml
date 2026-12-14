import QtQuick
import Lithic
import Ryoku.Ui.Singletons

// a number typed or stepped with the arrow keys (Shift for ten steps); shown times factor
TextField {
    id: field
    property var value: undefined
    property real factor: 1
    property real from: -1e9
    property real to: 1e9
    property string unit: ""
    property string accessibleName: field.label
    // a held or repeated arrow key is one Undo step until the field loses focus
    property int session: 0
    readonly property string shown: field.value === undefined ? "" : String(Math.round(field.value * field.factor * 10) / 10) + field.unit
    signal committed(real value, string key)

    function send(v, k) {
        field.committed(Math.max(field.from, Math.min(field.to, v)), k);
    }
    function step(sign, event) {
        var base = field.value === undefined ? 0 : field.value;
        field.send(base + sign * (event.modifiers & Qt.ShiftModifier ? 10 : 1) / field.factor,
                   "step-" + field.accessibleName + "-" + field.session);
        field.text = Qt.binding(() => field.shown);
        event.accepted = true;
    }
    mono: true
    text: field.shown
    placeholderText: I18n.tr("Mixed")
    Accessible.name: field.accessibleName
    onActiveFocusChanged: if (activeFocus) field.session++
    Keys.onUpPressed: event => field.step(1, event)
    Keys.onDownPressed: event => field.step(-1, event)
    Keys.onEscapePressed: field.text = Qt.binding(() => field.shown)
    onEditingFinished: {
        var typed = parseFloat(field.text.replace(",", "."));
        if (field.text !== field.shown && !isNaN(typed))
            field.send(typed / field.factor, "");
        field.text = Qt.binding(() => field.shown);
    }
}
