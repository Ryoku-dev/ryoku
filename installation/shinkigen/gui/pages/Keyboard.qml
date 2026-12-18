pragma ComponentBehavior: Bound

import QtQuick
import Quickshell
import Lithic
import "../core"
import "../parts"

// chapter two, 鍵: the keyboard. Under the chapter head a tape of every layout slides under
// a fixed bracket, with a search well at its left that runs it to the best match. Below, on
// the tape's axis, a drawing of the keyboard (ANSI, or ISO for the layouts with the extra
// key) learns the layout as you type: each key lights as it is pressed and keeps the
// character it produced, and the last forty characters stand above it as a dot-matrix
// strip. Formats (the locale) at the bottom left. On the live medium a new layout needs the
// kiosk to start again under it: Continue saves the answers, lands the relaunch on the next
// page and leaves with exit 75 (the code shinkigen-session relaunches on). Never in a dry run
Item {
    id: page

    required property var host
    required property int panelIndex
    property string kanji: "鍵"
    readonly property string title: T.tr("Keyboard")
    readonly property string lead: T.tr("Pick a layout, then type to see your keys")
    readonly property string nextLabel: page.relaunches ? T.tr("Apply and continue") : ""
    property bool ownsNext: false
    property string art: ""

    focus: true

    readonly property real u: page.host.unit
    readonly property var facts: Installer.facts
    readonly property var keymaps: page.facts && Array.isArray(page.facts.keymaps) ? page.facts.keymaps : []
    readonly property var locales: page.facts && Array.isArray(page.facts.locales) ? page.facts.locales : []
    readonly property string chosen: String(Installer.answers.keymap || "")
    readonly property string chosenLocale: String(Installer.answers.locale || "")
    readonly property int chosenIndex: {
        for (let i = 0; i < page.keymaps.length; i++) {
            if (String(page.keymaps[i].id) === page.chosen)
                return i;
        }
        return 0;
    }
    readonly property var names: page.keymaps.map(k => ({ label: String(k.label || k.id) }))
    readonly property string shownId: tape.index >= 0 && page.keymaps[tape.index] ? String(page.keymaps[tape.index].id) : page.chosen

    // the layout the kiosk runs under now: the relaunch hands it over, a first start is "us"
    readonly property string activeKeymap: String(Quickshell.env("RYOKU_KB_PRESET") || "us")
    readonly property bool relaunches: String(Quickshell.env("RYOKU_SESSION") || "") === "shinkigen"
        && !Installer.dryRun && page.chosen.length > 0 && page.chosen !== page.activeKeymap

    // ISO boards carry the extra key beside the left Shift; the US family, the Cyrillic and
    // the East Asian maps are drawn ANSI
    readonly property bool iso: !/^(us|en|ansi|dvorak($|-programmer|-l$|-r$)|colemak|carpalx|ru|ua|by|bg|il|jp|kr|tw|th|ir|kazakh|ky|tj|mk|amiga-us|atari-us|applkey|backspace|ctrl|defkeymap|euro|keypad|unicode|windowkeys|bashkir|ttwin|tralt)/i.test(page.chosen)

    property string typed: ""
    property bool leaving: false

    // the chosen language's own formats first, then the rest in the bridge's order
    readonly property var localeOptions: {
        const lang = String(Installer.answers.lang || "en").split(/[-_.]/)[0];
        const own = [];
        const rest = [];
        for (const l of page.locales) {
            const id = String(l.id || "");
            if (id.startsWith(lang + "_") || id.startsWith(lang + "."))
                own.push(l);
            else
                rest.push(l);
        }
        return own.concat(rest);
    }
    readonly property int localeIndex: {
        for (let i = 0; i < page.localeOptions.length; i++) {
            if (String(page.localeOptions[i].id) === page.chosenLocale)
                return i;
        }
        return -1;
    }
    // how the chosen formats write a date and a number
    readonly property string formatSample: {
        const id = page.chosenLocale.split(".")[0];
        if (id.length === 0)
            return "";
        const loc = Qt.locale(id);
        const sample = new Date(2026, 11, 7, 18, 30);
        return sample.toLocaleDateString(loc, Locale.ShortFormat) + "   "
            + sample.toLocaleTimeString(loc, Locale.ShortFormat) + "   "
            + Number(1234567.89).toLocaleString(loc, "f", 2) + "   " + loc.currencySymbol(Locale.CurrencySymbol);
    }
    readonly property bool blocked: page.facts === null || page.keymaps.length === 0
        || Installer.pendingKeyboard.length > 0 || Installer.keyboardError.length > 0
        || page.chosen.length === 0 || page.chosenLocale.length === 0

    function enter() {
        page._sync();
        head.enter();
        if (!tape.moving && tape.target !== page.chosenIndex)
            tape.moveTo(page.chosenIndex, false);
        page.forceActiveFocus();
    }

    function leave() {
    }

    function choose(id) {
        if (!id || id === Installer.pendingKeyboard || (id === page.chosen && !Installer.pendingKeyboard && !Installer.keyboardError))
            return;
        Installer.setKeyboard(String(id));
    }

    // the tape may still be sliding toward a layout: that one is the answer. Then the
    // relaunch: answers on disk with the next page as the place to come back to, then exit 75
    // once the write has landed
    function beforeNext() {
        const pick = page.keymaps[tape.target];
        if (pick && String(pick.id) !== page.chosen) {
            page.choose(String(pick.id));
            return false;
        }
        if (Installer.pendingKeyboard || Installer.keyboardError)
            return false;
        if (!page.relaunches)
            return true;
        if (page.leaving)
            return false;
        page.leaving = true;
        Installer.rememberPage(page.host.index + 1);
        Installer._persist();
        relaunch.start();
        return false;
    }

    // the best layout for a query: a name or id starting with it, then containing it
    function find(query) {
        const q = String(query || "").trim().toLowerCase();
        if (q.length === 0)
            return -1;
        const keys = k => [String(k.label || "").toLowerCase(), String(k.id || "").toLowerCase()];
        for (let i = 0; i < page.keymaps.length; i++) {
            if (keys(page.keymaps[i]).some(s => s.startsWith(q)))
                return i;
        }
        for (let i = 0; i < page.keymaps.length; i++) {
            if (keys(page.keymaps[i]).some(s => s.indexOf(q) >= 0))
                return i;
        }
        return -1;
    }

    function _sync() {
        page.host.blockNext = page.blocked;
        page.host.nextHint = Installer.keyboardError || (page.blocked ? T.tr("Choose a keyboard layout")
            : page.relaunches ? T.tr("The installer restarts briefly to use this layout") : "");
    }

    Connections {
        target: Installer
        function onKeyboardErrorChanged() {
            page._sync();
            if (Installer.keyboardError && page.host.current)
                page.host.notify(Installer.keyboardError);
        }
    }
    onBlockedChanged: page._sync()
    onRelaunchesChanged: page._sync()
    onChosenIndexChanged: {
        if (!tape.moving && tape.target !== page.chosenIndex)
            tape.moveTo(page.chosenIndex, false);
    }
    // a new layout means new characters under the same keys
    onChosenChanged: board.reset()
    Component.onCompleted: {
        page._sync();
        tape.moveTo(page.chosenIndex, false);
    }

    Timer {
        id: relaunch
        interval: 500
        onTriggered: Qt.exit(75)
    }

    // every key lights its cap; characters go to the strip; the arrows also slide the tape.
    // Return and Escape light too, and still go on to the frame (continue and back)
    Keys.onPressed: event => {
        if (!page.host.current) {
            event.accepted = false;
            return;
        }
        board.press(event.nativeScanCode - 8, event.text);
        const k = event.key;
        // a Keys handler accepts by default: say so, or Return and Escape never reach the frame
        if (k === Qt.Key_Return || k === Qt.Key_Enter || k === Qt.Key_Escape) {
            event.accepted = false;
            return;
        }
        event.accepted = true;
        if (k === Qt.Key_Left || k === Qt.Key_Right) {
            tape.moveBy(k === Qt.Key_Left ? -1 : 1);
        } else if (k === Qt.Key_Backspace) {
            page.typed = page.typed.slice(0, -1);
        } else if (event.text.length > 0 && event.text.charCodeAt(0) >= 32 && event.text.charCodeAt(0) !== 127
                && !(event.modifiers & (Qt.ControlModifier | Qt.MetaModifier))) {
            page.typed = (page.typed + event.text).slice(-40);
        }
    }

    // a click anywhere off the search and the formats hands the keys back to the drawing
    TapHandler {
        onTapped: point => {
            const keep = [search, formats];
            for (const item of keep) {
                const p = item.mapFromItem(page, point.position.x, point.position.y);
                if (item.contains(p))
                    return;
            }
            page.forceActiveFocus();
        }
    }

    ChapterHead {
        id: head
        x: page.host.col(1)
        y: page.host.safeTop
        width: page.host.span(1, 6)
        number: 2
        kanji: page.kanji
        title: page.title
        lead: page.lead
        unit: page.u
    }

    // ───────────── the tape ─────────────

    SeekField {
        id: search
        x: page.host.col(1)
        y: head.y + head.height + Math.round(40 * page.u)
        width: Math.round(260 * page.u)
        unit: page.u
        placeholder: T.tr("Find a layout")
        onTextChanged: {
            const hit = page.find(search.text);
            if (hit >= 0)
                tape.moveTo(hit, true);
        }
        onAccepted: {
            const pick = page.keymaps[tape.target];
            if (pick)
                page.choose(String(pick.id));
            page.forceActiveFocus();
        }
        onDismissed: page.forceActiveFocus()
        onStepped: by => tape.moveBy(by)
    }

    Tape {
        id: tape
        x: search.x + search.width + page.host.gutter
        y: search.y
        width: page.width - page.host.margin - x
        height: search.height
        unit: page.u
        model: page.names
        onSettled: index => {
            const pick = page.keymaps[index];
            if (pick)
                page.choose(String(pick.id));
        }
    }

    // the tape's centre line: the axis the strip and the drawing stand on
    readonly property real axis: Math.round(tape.x + tape.width / 2)

    // under the bracket: the layout's id and its place on the tape
    Label {
        x: Math.round(page.axis - width / 2)
        y: tape.y + tape.height + Math.round(10 * page.u)
        text: page.shownId.toUpperCase() + "   " + String(tape.index + 1).padStart(3, "0") + " / " + String(page.keymaps.length).padStart(3, "0")
        typeRole: "mono"
        numeric: true
        inkRole: "fg3"
        font.pixelSize: Math.max(7, Math.round(10 * page.u))
        font.letterSpacing: Math.round(12 * page.u) / 10
        elide: Text.ElideNone
    }

    // ───────────── the drawing ─────────────

    readonly property real _stripH: Math.round(44 * page.u)
    readonly property real _bandTop: tape.y + tape.height + Math.round(48 * page.u)
    readonly property real _bandBottom: formats.y - Math.round(32 * page.u)
    readonly property real _groupH: page._stripH + Math.round(20 * page.u) + board.height
    readonly property real _groupY: Math.round(page._bandTop + Math.max(0, (page._bandBottom - page._bandTop - page._groupH) / 2))

    // the last forty characters, as a dot matrix centred on the axis, a caret after them
    Item {
        id: strip
        x: board.x
        y: page._groupY
        width: board.width
        height: page._stripH

        // the instrument tags on the strip's line, over the drawing's corners
        Label {
            anchors.verticalCenter: parent.verticalCenter
            text: page.iso ? "ISO 105" : "ANSI 104"
            typeRole: "mono"
            inkRole: "fg3"
            font.pixelSize: Math.max(7, Math.round(10 * page.u))
            font.letterSpacing: Math.round(12 * page.u) / 10
            elide: Text.ElideNone
        }
        Label {
            anchors.right: parent.right
            anchors.verticalCenter: parent.verticalCenter
            text: String(page.typed.length).padStart(2, "0") + " / 40"
            typeRole: "mono"
            numeric: true
            inkRole: "fg3"
            font.pixelSize: Math.max(7, Math.round(10 * page.u))
            font.letterSpacing: Math.round(12 * page.u) / 10
            elide: Text.ElideNone
        }

        DotText {
            id: typedText
            x: Math.round(page.axis - strip.x - (typedText.implicitWidth + caret.width + Math.round(4 * page.u)) / 2)
            anchors.verticalCenter: parent.verticalCenter
            text: page.typed
            pixelSize: Math.round(30 * page.u)
            pitch: Math.max(1.5, Math.round(2 * page.u))
            ink: Lithic.fg
            accent: Lithic.sel
        }

        Rectangle {
            id: caret
            x: typedText.x + typedText.implicitWidth + Math.round(4 * page.u)
            anchors.verticalCenter: parent.verticalCenter
            width: Math.max(2, Math.round(2 * page.u))
            height: Math.round(28 * page.u)
            color: Lithic.sel
            opacity: page.host.current && page.activeFocus ? 1 : 0.35
            SequentialAnimation on visible {
                running: page.host.ambient && page.host.current && !Lithic.reduceMotion
                loops: Animation.Infinite
                alwaysRunToEnd: true
                PropertyAction { value: true }
                PauseAnimation { duration: 560 }
                PropertyAction { value: false }
                PauseAnimation { duration: 420 }
                PropertyAction { value: true }
            }
        }
    }

    KeyboardViz {
        id: board
        x: Math.round(page.axis - board.width / 2)
        y: strip.y + strip.height + Math.round(20 * page.u)
        width: board.implicitWidth
        height: board.implicitHeight
        unit: page.u
        iso: page.iso
    }

    // ───────────── formats ─────────────

    // a compact trigger over the Lithic Picker, which keeps its menu: the picker sits
    // invisible with its field's foot on the trigger's, so the menu opens from here
    Item {
        id: formats
        x: page.host.col(1)
        y: page.host.safeBottom - height
        width: formatsLabel.width + Math.round(16 * page.u) + trigger.width
        height: Math.round(34 * page.u)

        Label {
            id: formatsLabel
            anchors.verticalCenter: parent.verticalCenter
            text: T.tr("Formats")
            typeRole: "label"
            inkRole: "fg2"
            font.pixelSize: Math.round(12 * page.u)
            elide: Text.ElideNone
        }

        Picker {
            id: picker
            x: trigger.x
            y: trigger.height - LithicTokens.size.pickerHeight
            width: trigger.width
            opacity: 0
            activeFocusOnTab: false
            options: page.localeOptions.map(l => ({ label: String(l.label || l.id) }))
            currentIndex: page.localeIndex
            overlayParent: page
            enabled: page.localeOptions.length > 0
            onActivated: index => {
                const pick = page.localeOptions[index];
                if (pick)
                    Installer.set("locale", String(pick.id));
                page.forceActiveFocus();
            }
        }

        Item {
            id: trigger
            x: formatsLabel.width + Math.round(16 * page.u)
            width: Math.round(240 * page.u)
            height: parent.height

            Magnet {
                label: T.tr("Formats")
                labelSide: "none"
            }
            // an exclusive grab, so the hidden Picker underneath does not toggle the
            // menu shut on the same click (#1160)
            TapHandler {
                gesturePolicy: TapHandler.ReleaseWithinBounds
                onTapped: picker.opened ? picker.close() : picker.open()
            }

            CutRect {
                anchors.fill: parent
                cut: Math.round(6 * page.u)
                fill: Pointer.target === trigger ? Lithic.mix(Lithic.field, Lithic.fg, 0.06) : Lithic.field
                strokeWidth: 1
                strokeColor: picker.opened ? Lithic.fg2 : Lithic.edge
                Behavior on fill { ColorAnimation { duration: Lithic.duration(160) } }
            }
            Label {
                x: Math.round(12 * page.u)
                width: parent.width - x - Math.round(34 * page.u)
                anchors.verticalCenter: parent.verticalCenter
                text: picker.value.length > 0 ? picker.value : page.chosenLocale
                typeRole: "mono"
                ink: Lithic.fg
                font.pixelSize: Math.round(12 * page.u)
            }
            Glyph {
                anchors.right: parent.right
                anchors.rightMargin: Math.round(10 * page.u)
                anchors.verticalCenter: parent.verticalCenter
                name: picker.opened ? "expand_less" : "expand_more"
                size: 18
                ink: Lithic.fg2
            }
        }
    }

    // what the formats look like
    Label {
        x: formats.x + formats.width + Math.round(20 * page.u)
        anchors.verticalCenter: formats.verticalCenter
        text: page.formatSample
        typeRole: "mono"
        numeric: true
        inkRole: "fg3"
        font.pixelSize: Math.max(7, Math.round(10 * page.u))
        font.letterSpacing: Math.round(8 * page.u) / 10
        elide: Text.ElideNone
    }
}
