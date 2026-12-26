import QtQuick
import Lithic
import Ryoku.Ui.Singletons
import "binds.js" as Binds

// one shortcut the window manager lists: its keys, Turn off, and Reset when changed
SettingRow {
    id: row

    required property var bind
    required property var host
    readonly property string def: row.bind.combo || ""
    readonly property bool editable: row.bind.rebindable === true
    // Settings can move but never be switched off, so Super+, always reaches the Hub
    readonly property bool fixedOn: row.bind.noDisable === true
    readonly property bool canTurnOff: row.editable && !row.fixedOn
    readonly property bool off: !row.fixedOn && Binds.isOff(row.host.disabled, row.def)
    readonly property bool rebound: Binds.isRebound(row.host.rebinds, row.def)
    readonly property string current: row.host.effectiveBind(row.bind)
    // a refused chord in store form, shown with why until the next try
    property string attempt: ""
    property string attemptNote: ""
    // the shortcut holding the refused chord, when the two can trade keys
    property var swapWith: null
    readonly property string standingNote: {
        if (row.off || !row.rebound)
            return "";
        const h = Binds.clash(row.host.holders, row.current, { kind: "bind", id: row.bind.id });
        return h ? I18n.tr("Already used by %1").arg(row.host.holderName(h)) : "";
    }
    readonly property Item focusTarget: field.enabled ? field : (offPlaque.visible ? offPlaque : null)

    title: I18n.tr(row.bind.label)
    detail: row.bind.hint ? I18n.tr(row.bind.hint) : (row.editable ? "" : I18n.tr("Uses its own key, so it cannot be changed"))
    changed: row.rebound || row.off
    highlighted: row.host.highlightId === row.bind.id
    onResetRequested: row.host.resetBind(row.bind)

    function fieldChord() {
        if (row.attempt.length > 0)
            return row.host.shown(row.attempt);
        return row.off ? "" : row.host.shown(row.current);
    }

    // ChordField sets its own chord on a recording; hand the binding back
    function rebindField() {
        field.chord = Qt.binding(row.fieldChord);
    }

    function drop() {
        row.attempt = "";
        row.attemptNote = "";
        row.swapWith = null;
    }

    function refuse(chord, note) {
        row.swapWith = null;
        row.attempt = chord;
        row.attemptNote = note;
        row.rebindField();
    }

    function take(chord) {
        let store = Binds.toStore(chord);
        if (Binds.isFamily(row.def)) {
            const family = Binds.familyFrom(store);
            if (family === "") {
                row.refuse(store, I18n.tr("This shortcut needs a number key, like %1")
                           .arg(field.displayKeys(Binds.toField(row.def.replace("{n}", "1"))).join("+")));
                return;
            }
            store = family;
        }
        const h = Binds.clash(row.host.holders, store, { kind: "bind", id: row.bind.id });
        if (h) {
            row.refuse(store, I18n.tr("Already used by %1").arg(row.host.holderName(h)));
            row.swapWith = row.host.swapPartner(h, store);
            return;
        }
        row.drop();
        row.host.rebind(row.bind, store);
        row.rebindField();
    }

    ChordField {
        id: field
        width: Math.min(Math.max(implicitWidth, 200),
                        Lithic.style.size.settingsControlMax - (offPlaque.visible ? offPlaque.width + LithicTokens.space.s2 : 0))
        enabled: row.editable && !row.off && row.host.ready
        accessibleName: I18n.tr(row.bind.label)
        placeholder: row.off ? I18n.tr("Turned off") : I18n.tr("Not set")
        chord: row.fieldChord()
        conflict: row.attemptNote.length > 0 ? row.attemptNote : row.standingNote
        function startRecording() {
            if (!enabled)
                return;
            forceActiveFocus(Qt.OtherFocusReason);
            _recording = true;
        }
        onRecordingChanged: {
            if (recording)
                row.drop();
            row.host.noteRecording(field, recording);
        }
        onRecorded: chord => row.take(chord)
        onCleared: {
            row.rebindField();
            if (row.canTurnOff)
                row.host.setOff(row.bind, true);
        }
        onActiveFocusChanged: {
            if (!activeFocus && !offPlaque.activeFocus && row.attempt.length > 0) {
                row.drop();
                row.rebindField();
            }
        }
        // Escape drops a refused chord before it leaves the page; otherwise it passes on
        Keys.onEscapePressed: event => {
            event.accepted = row.attempt.length > 0;
            if (!event.accepted)
                return;
            row.drop();
            row.rebindField();
        }
    }

    Plaque {
        id: offPlaque
        // level with the field box, not with its conflict line
        y: (Lithic.style.size.textFieldHeight - height) / 2
        visible: row.canTurnOff
        width: row.host.offWidth
        kind: "quiet"
        small: true
        enabled: row.host.ready
        text: row.swapWith ? I18n.tr("Swap keys") : row.off ? I18n.tr("Turn on") : I18n.tr("Turn off")
        accessibleName: row.swapWith ? I18n.tr("Swap keys with %1").arg(I18n.tr(row.swapWith.label))
                      : (row.off ? I18n.tr("Turn on %1") : I18n.tr("Turn off %1")).arg(I18n.tr(row.bind.label))
        onClicked: {
            const other = row.swapWith;
            if (!other) {
                row.host.setOff(row.bind, !row.off);
                return;
            }
            row.drop();
            row.host.swap(row.bind, other);
            row.rebindField();
        }
        onActiveFocusChanged: {
            if (!activeFocus && !field.activeFocus && row.attempt.length > 0) {
                row.drop();
                row.rebindField();
            }
        }
    }
}
