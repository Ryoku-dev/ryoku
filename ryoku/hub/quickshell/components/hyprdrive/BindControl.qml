import QtQuick
import Lithic
import Ryoku.Ui.Singletons
import "../../Singletons"
import "../shortcuts/binds.js" as Binds
import "../mouse-touchpad/gestures.js" as Gestures

// one Hyprdrive shortcut, as Keyboard shortcuts draws one: its keys in a field you
// record a new chord into, and Turn off / Turn on. A chord Ryoku or another Hyprdrive
// shortcut already uses is refused, saying which; clearing the field gives the shipped
// chord back. Super alone, the swipe and the wheel are not keyboard chords, so those
// show their keys and keep only the switch.
Row {
    id: root

    // set by RowControl: the row (row.hd is the window manager's status for this
    // shortcut, row.taken every chord Ryoku binds, row.others the other shortcuts),
    // its on/off value and the commit that writes it
    property var row: null
    property var value: undefined
    property var commit: null

    readonly property var hd: root.row ? root.row.hd : null
    readonly property bool on: root.value === true
    readonly property bool swipe: !!root.hd && root.hd.id === "swipe-overview"
    readonly property bool pluginOn: Changes.value({ store: "desktop", key: "wm.hyprland.plugins.hyprdrive.enabled" }) === true
    // The store keeps the swipe while Hyprdrive is off. The switch reads off
    // until the plugin is on, which is when the gesture can run.
    readonly property bool live: root.swipe ? root.pluginOn && root.on : root.on
    readonly property bool recordable: !!root.hd && root.hd.recordable === true
    readonly property string current: root.hd && root.hd.chords.length > 0 ? root.hd.chords[0] : ""
    property string note: ""

    spacing: LithicTokens.space.s2

    readonly property var swipeBind: ({ store: "desktop", key: "wm.hyprland.plugins.hyprdrive.binds.swipe-overview" })
    readonly property var gesturesBind: ({ store: "desktop", key: "input.gestures" })
    readonly property var legacySwipeBind: ({ store: "desktop", key: "input.workspaceSwipe" })
    readonly property var gestures: {
        Changes.revision;
        return Gestures.list(Changes.value(root.gesturesBind), Changes.value(root.legacySwipeBind),
            Changes.value({ store: "desktop", key: "input.swipeFingers" }));
    }
    readonly property var shadows: root.gestures.filter(Gestures.shadowsSwipe)

    function describe(g) {
        return Gestures.describe(g, text => I18n.tr(text));
    }

    function conflictText() {
        const names = root.shadows.map(root.describe);
        const list = names.length === 1 ? names[0]
            : I18n.tr("%1 and %2").arg(names.slice(0, -1).join(", ")).arg(names[names.length - 1]);
        return I18n.tr("The overview needs three fingers up and down. This switches off %1 so the overview can use them. The gesture stays in the list, off, and you can turn it back on from Gestures.").arg(list);
    }

    // the overview swipe on, a colliding entry off, and the old switch cleared.
    // an empty list is the sideways swipe, so that swipe is written first.
    function commitSwipe() {
        const parts = [];
        const handoff = Gestures.swipeHandoff(
            Changes.value(root.gesturesBind),
            Changes.value(root.legacySwipeBind),
            Changes.value({ store: "desktop", key: "input.swipeFingers" }));
        if (handoff.clearSwitch)
            parts.push({ bind: root.legacySwipeBind, after: false,
                         label: I18n.tr("Swipe between workspaces") });
        if (handoff.gestures)
            parts.push({ bind: root.gesturesBind, after: handoff.gestures,
                         label: I18n.tr("Touchpad gesture") });
        else if (root.shadows.length > 0) {
            const blocked = root.shadows;
            const next = root.gestures.map(g => blocked.indexOf(g) >= 0
                ? Object.assign({}, g, { enabled: false }) : g);
            parts.push({ bind: root.gesturesBind, after: next,
                         label: I18n.tr("Touchpad gesture") });
        }
        parts.push({ bind: root.swipeBind, after: true,
                     label: I18n.tr("Swipe up with three fingers for the overview") });
        Changes.setMany(parts, "hyprdrive",
            I18n.tr("Three-finger swipe for the overview"),
            I18n.tr("The overview follows three fingers; swiping down closes it"));
    }

    function armSwipe() {
        if (root.shadows.length === 0 || !(root.row && root.row.hub)) {
            root.commitSwipe();
            return;
        }
        root.row.hub.confirm({
            title: I18n.tr("Use the three-finger swipe for the overview?"),
            text: root.conflictText(),
            actionText: I18n.tr("Use the swipe"),
            destructive: false
        }, () => root.commitSwipe(), null);
    }

    function activate() {
        if (root.swipe) {
            if (!root.pluginOn)
                return;
            if (root.live)
                root.commit(false);
            else
                root.armSwipe();
            return;
        }
        if (root.commit)
            root.commit(!root.on);
    }

    // a chord in one spelling, so "SUPER + Shift + l" and "SHIFT + SUPER + L" meet
    function norm(chord) {
        var mods = ["SUPER", "SHIFT", "CTRL", "CONTROL", "ALT", "META", "MOD4", "MOD1"];
        var held = [], keys = [];
        String(chord || "").split("+").forEach(function (part) {
            var t = part.trim().toUpperCase();
            if (t === "")
                return;
            if (t === "CONTROL")
                t = "CTRL";
            if (mods.indexOf(t) >= 0)
                held.push(t);
            else
                keys.push(t);
        });
        held.sort();
        return held.concat(keys).join("+");
    }

    // who holds this chord now: a Ryoku shortcut or another Hyprdrive one
    function holder(store) {
        var n = root.norm(store);
        var taken = (root.row && root.row.taken) || [];
        for (var i = 0; i < taken.length; i++)
            if (root.norm(taken[i].chord) === n)
                return taken[i].label;
        var others = (root.row && root.row.others) || [];
        for (var j = 0; j < others.length; j++)
            if (others[j].id !== root.hd.id && (others[j].chords || []).some(c => root.norm(c) === n))
                return I18n.tr("Hyprdrive's %1").arg(I18n.tr(others[j].label));
        return "";
    }

    function chordBind() {
        return { store: "desktop", key: "wm.hyprland.plugins.hyprdrive.chords." + root.hd.id };
    }

    function writeChord(store) {
        Changes.set(root.chordBind(), store, I18n.tr("Keys for %1").arg(I18n.tr(root.row.label)), "hyprdrive");
    }

    function rebindField() {
        field.chord = Qt.binding(() => root.current ? Binds.toField(root.current) : "");
    }

    ChordField {
        id: field
        visible: root.recordable
        width: 200
        enabled: root.live
        accessibleName: I18n.tr(root.row ? root.row.label : "")
        placeholder: root.live ? I18n.tr("Not set") : I18n.tr("Turned off")
        chord: root.current ? Binds.toField(root.current) : ""
        conflict: root.note
        onRecordingChanged: {
            if (recording)
                root.note = "";
        }
        onRecorded: chord => {
            var store = Binds.toStore(chord);
            var h = root.holder(store);
            if (h && root.norm(store) !== root.norm(root.current)) {
                root.note = I18n.tr("Already used by %1").arg(h);
                root.rebindField();
                return;
            }
            root.note = "";
            // the shipped chord is no override: it is stored as none
            var shipped = root.hd.default && root.hd.default.length === 1 && root.norm(store) === root.norm(root.hd.default[0]);
            root.writeChord(shipped ? "" : store);
            root.rebindField();
        }
        onCleared: {
            root.note = "";
            root.writeChord("");
            root.rebindField();
        }
    }

    Label {
        visible: !root.recordable
        anchors.verticalCenter: parent.verticalCenter
        width: Math.min(implicitWidth, 200)
        text: root.row ? I18n.tr(root.row.keysText || "") : ""
        typeRole: "detail"
        inkRole: root.live ? "fg" : "fg3"
    }

    Plaque {
        anchors.verticalCenter: parent.verticalCenter
        kind: "quiet"
        small: true
        enabled: !root.swipe || root.pluginOn
        text: root.live ? I18n.tr("Turn off") : I18n.tr("Turn on")
        accessibleName: (root.live ? I18n.tr("Turn off %1") : I18n.tr("Turn on %1")).arg(I18n.tr(root.row ? root.row.label : ""))
        onClicked: root.activate()
    }
}
