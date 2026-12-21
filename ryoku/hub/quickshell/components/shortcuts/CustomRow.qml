import QtQuick
import Lithic
import Ryoku.Ui.Singletons
import "../../Singletons"
import "binds.js" as Binds

// one of the user's own shortcuts: its keys, what it does, and the command it runs
Column {
    id: item

    required property int customIndex
    required property var host
    property bool first: false
    readonly property var entry: item.host.custom[item.customIndex] || ({})
    readonly property string action: item.entry.action || "exec"
    readonly property bool runs: item.action === "exec"
    readonly property bool releases: Settings.supports("releaseBinds")
    // where every shortcut runs on the press, two on the same keys always clash
    readonly property var holder: ({ kind: "custom", index: item.customIndex, release: item.releases && !Settings.supports("cleanReleaseBinds") ? item.entry.release === true : undefined })
    readonly property string rowId: "custom." + item.customIndex
    property string attempt: ""
    property string attemptNote: ""
    readonly property string standingNote: {
        const h = Binds.clash(item.host.holders, item.entry.keys || "", item.holder);
        return h ? I18n.tr("Already used by %1").arg(item.host.holderName(h)) : "";
    }
    readonly property Item focusTarget: field
    readonly property alias settingRow: settingRow
    readonly property alias chordField: field

    spacing: LithicTokens.space.s2

    readonly property string oniCommand: Binds.appCommand(item.entry.value, "oni-helper", ["toggle", "open"])

    function title() {
        if (!item.runs)
            return item.host.actionLabel(item.action);
        if (oniCommand === "toggle")
            return I18n.tr("Oni Helper: Ask about selection");
        if (oniCommand === "open")
            return I18n.tr("Oni Helper: Selection actions");
        const command = String(item.entry.value || "").trim().split(/\s+/)[0] || "";
        const program = command.slice(command.lastIndexOf("/") + 1);
        return program.length > 0 ? I18n.tr("Run %1").arg(program) : I18n.tr("Run a command");
    }

    function fieldChord() {
        return item.host.shown(item.attempt.length > 0 ? item.attempt : (item.entry.keys || ""));
    }

    function rebindField() {
        field.chord = Qt.binding(item.fieldChord);
    }

    // Escape drops a refused chord before it leaves the page; otherwise it passes on
    function dropAttempt(event) {
        event.accepted = item.attempt.length > 0;
        if (!event.accepted)
            return;
        item.attempt = "";
        item.attemptNote = "";
        item.rebindField();
    }

    function take(chord) {
        const store = Binds.toStore(chord);
        const h = Binds.clash(item.host.holders, store, item.holder);
        if (h) {
            item.attempt = store;
            item.attemptNote = I18n.tr("Already used by %1").arg(item.host.holderName(h));
            item.rebindField();
            return;
        }
        item.attempt = "";
        item.attemptNote = "";
        item.host.patchCustom(item.customIndex, "keys", store);
        item.rebindField();
    }

    SettingRow {
        id: settingRow
        width: parent.width
        first: item.first
        title: item.title()
        detail: item.host.customReason(item.customIndex)
        highlighted: item.host.highlightId === item.rowId

        ChordField {
            id: field
            width: Math.min(Math.max(implicitWidth, 200),
                            Lithic.style.size.settingsControlMax - remove.width - LithicTokens.space.s2)
            enabled: item.host.ready
            modifiersAlone: item.entry.release === true && Settings.supports("cleanReleaseBinds")
            accessibleName: I18n.tr("Keys for %1").arg(settingRow.title)
            chord: item.fieldChord()
            conflict: item.attemptNote.length > 0 ? item.attemptNote : item.standingNote
            onRecordingChanged: {
                if (recording) {
                    item.attempt = "";
                    item.attemptNote = "";
                }
                item.host.noteRecording(field, recording);
            }
            onRecorded: chord => item.take(chord)
            onCleared: {
                item.rebindField();
                item.host.patchCustom(item.customIndex, "keys", "");
            }
            onActiveFocusChanged: {
                if (!activeFocus && item.attempt.length > 0) {
                    item.attempt = "";
                    item.attemptNote = "";
                    item.rebindField();
                }
            }
            Keys.onEscapePressed: event => item.dropAttempt(event)
        }

        IconPlaque {
            id: remove
            y: (Lithic.style.size.textFieldHeight - height) / 2
            kind: "quiet"
            small: true
            glyph: "delete"
            enabled: item.host.ready
            accessibleName: I18n.tr("Remove %1").arg(settingRow.title)
            onClicked: item.host.removeCustom(item.customIndex)
        }
    }

    Flow {
        id: choices
        // a narrow window gives the command a line of its own
        readonly property real rest: width - actionPicker.width - spacing - (momentPicker.visible ? momentPicker.width + spacing : 0) - (repeatPicker.visible ? repeatPicker.width + spacing : 0)
        width: parent.width
        spacing: LithicTokens.space.s2

        Picker {
            id: actionPicker
            width: Math.min(200, choices.width)
            options: item.host.actionOptions.map(o => I18n.tr(o.label))
            currentIndex: item.host.actionOptions.findIndex(o => o.key === item.action)
            overlayParent: item.host.hub.overlayItem
            enabled: item.host.ready
            Accessible.name: I18n.tr("What %1 does").arg(settingRow.title)
            onActivated: index => item.host.patchCustom(item.customIndex, "action", item.host.actionOptions[index].key)
        }

        Picker {
            id: momentPicker
            visible: item.releases || item.entry.release === true
            width: Math.min(170, choices.width)
            options: [I18n.tr("When pressed"), { label: Settings.supports("cleanReleaseBinds") ? I18n.tr("On release if used alone") : I18n.tr("When released"), disabled: !item.releases }]
            currentIndex: item.entry.release === true ? 1 : 0
            overlayParent: item.host.hub.overlayItem
            enabled: item.host.ready
            Accessible.name: I18n.tr("When %1 runs").arg(settingRow.title)
            onActivated: index => {
                momentPicker.currentIndex = Qt.binding(() => item.entry.release === true ? 1 : 0);
                const next = index === 1;
                if (next && !item.releases)
                    return;
                if (!next && /^(SUPER|CTRL|ALT|SHIFT)(\s*\+\s*(SUPER|CTRL|ALT|SHIFT))*$/i.test(item.entry.keys || "")) {
                    item.attemptNote = I18n.tr("Use a release shortcut for modifier keys alone.");
                    return;
                }
                const proposed = Object.assign({}, item.holder);
                if (proposed.release !== undefined)
                    proposed.release = next;
                const h = Binds.clash(item.host.holders, item.entry.keys || "", proposed);
                if (h) {
                    item.attemptNote = I18n.tr("Already used by %1").arg(item.host.holderName(h));
                    return;
                }
                item.attemptNote = "";
                item.host.patchCustom(item.customIndex, "release", next);
            }
        }

        Picker {
            id: repeatPicker
            visible: Settings.supports("bindRepeat") && item.entry.release !== true
            width: Math.min(170, choices.width)
            options: [I18n.tr("System default"), I18n.tr("Run once"), I18n.tr("Repeat while held")]
            readonly property int savedIndex: item.entry.repeat == null ? 0 : (item.entry.repeat ? 2 : 1)
            currentIndex: savedIndex
            overlayParent: item.host.hub.overlayItem
            enabled: item.host.ready
            Accessible.name: I18n.tr("Shortcut repeat")
            onActivated: index => {
                repeatPicker.currentIndex = Qt.binding(() => repeatPicker.savedIndex);
                item.host.patchCustom(item.customIndex, "repeat", index === 0 ? null : index === 2);
            }
        }

        TextField {
            id: command
            visible: item.runs
            width: choices.rest >= 260 ? choices.rest : choices.width
            mono: true
            enabled: item.host.ready
            placeholderText: I18n.tr("Command to run, like firefox")
            text: item.entry.value || ""
            Accessible.name: I18n.tr("Command")
            onEditingFinished: {
                if (text !== (item.entry.value || ""))
                    item.host.patchCustom(item.customIndex, "value", text);
            }
            // an undo puts the saved command back in the field
            Connections {
                target: item
                function onEntryChanged() {
                    if (!command.activeFocus)
                        command.text = item.entry.value || "";
                }
            }
        }
    }
}
