pragma ComponentBehavior: Bound

import QtQuick
import Lithic
import "../core"
import "../parts"
import "../parts/accounts.js" as Accounts

// chapter 9, 名: who uses the machine. On the left an identity card written in place: the
// holder's initials as a dot matrix, the full name, the account and the machine's names,
// the password twice, and a passport-style machine strip that follows every keystroke. On
// the right the world as time zones, the chosen one bracketed with its offset; a city is
// found by typing (six rows under the field) or by clicking its dot, or left to be detected
// automatically. The account follows the name until the reader writes one of their own
Item {
    id: page

    required property var host
    required property int panelIndex
    property string kanji: "名"
    property string title: T.tr("Account")
    property string lead: T.tr("Your account and this machine's name")
    property string nextLabel: ""
    property bool ownsNext: false
    property string art: ""

    focus: true

    readonly property real u: page.host.unit
    readonly property var a: Installer.answers || ({})
    readonly property var f: Installer.facts || ({})
    // every zone the install accepts (from the facts) and the ones the map can place
    readonly property var zoneIds: Array.isArray(page.f.timezones) ? page.f.timezones : []
    property var mapZones: []
    readonly property var mapIndex: {
        const out = {};
        for (let i = 0; i < page.mapZones.length; i++)
            out[page.mapZones[i].id] = page.mapZones[i];
        return out;
    }

    // the only things the answers do not hold: the second password, which fields the reader
    // has been through (an untouched empty field is not shouted at), whether the account is
    // the reader's own or still follows the name, the city search and the last city chosen
    // (for switching detection off again)
    property var dirty: ({})
    property bool usernameOwn: false
    property string query: ""
    property string lastCity: ""
    property string peek: ""
    property int activeRow: -1
    property int clock: 0
    // the field being written, for the line under the card
    property string focusKey: ""

    // ───────────── the grid ─────────────

    // the card spans columns 1-5, leaving column 6 as the channel between it and the map
    readonly property real cardW: page.host.span(1, 5)
    readonly property real cardH: Math.round(370 * page.u)
    readonly property real cardTop: {
        const step = page.host.baseStep;
        return Math.round((head.y + head.height + 48 * page.u) / step) * step;
    }
    readonly property real rowH: Math.round(34 * page.u)

    // ───────────── the TUI's rules (installation/tui/accounts.go, main.go validInput) ─────────────

    readonly property var tr: s => T.tr(s)
    // the other people's names: the first administrator's must not be one of them
    readonly property var otherNames: Accounts.people(page.a).map(p => String(p.username || ""))
    readonly property real minPassword: page.f.limits && page.f.limits.minPassword ? page.f.limits.minPassword : 0

    readonly property string fullNameError: Installer.nixos ? "" : Accounts.fullNameError(page.a.fullName, page.tr)
    readonly property string usernameError: Accounts.usernameError(page.a.username, page.otherNames, page.tr)
    readonly property string hostnameError: /^[A-Za-z0-9]([A-Za-z0-9-]{0,61}[A-Za-z0-9])?$/.test(String(page.a.hostname || ""))
        ? "" : T.tr("letters, digits, dashes, no leading or trailing dash")
    readonly property string passwordError: Accounts.passwordError(page.a.password, page.minPassword, page.tr)
    readonly property string confirmError: page.passwordError.length === 0 && Installer.passwordAgain !== String(page.a.password || "")
        ? T.tr("did not match, try again") : ""
    readonly property string timezoneError: {
        const tz = String(page.a.timezone || "");
        if (tz.length === 0 || page.zoneIds.length > 0 && page.zoneIds.indexOf(tz) < 0)
            return T.tr("Choose a time zone");
        return "";
    }

    // in the order the fields stand on the card
    readonly property string problem: page.fullNameError || page.usernameError || page.hostnameError
        || page.passwordError || page.confirmError || page.timezoneError

    onProblemChanged: page._publish()
    Component.onCompleted: {
        page._publish();
        page._loadZones();
    }

    function _publish() {
        page.host.blockNext = page.problem.length > 0;
        page.host.nextHint = page.problem;
    }

    function _loadZones() {
        Installer.call("zones", {}, (ok, result) => {
            if (ok && result && result.zones)
                page.mapZones = result.zones;
        });
    }

    function enter() {
        const user = String(page.a.username || "");
        page.usernameOwn = user.length > 0 && user !== page.suggest(page.a.fullName);
        if (String(page.a.hostname || "").length === 0)
            Installer.set("hostname", String(page.f.hostnameGuess || "ryoku"));
        if (String(page.a.timezone || "").length === 0)
            Installer.set("timezone", String(page.f.timezoneGuess || "UTC"));
        if (page.mapZones.length === 0)
            page._loadZones();
        page._publish();
        head.enter();
        map.play();
        arrive.restart();
        if (Lithic.reduceMotion)
            arrive.complete();
        if (String(page.a.fullName || "").length === 0 && user.length === 0)
            (Installer.nixos ? usernameField : fullNameField).focusField();
    }

    function leave() {
        page.peek = "";
    }

    function beforeNext() {
        // a shown error waits for the field to be visited: going on visits them all
        const all = Object.assign({}, page.dirty);
        for (const k of ["fullName", "username", "hostname", "password", "confirm", "timezone"])
            all[k] = true;
        page.dirty = all;
        return page.problem.length === 0;
    }

    function shown(key, error) {
        return page.dirty[key] === true ? error : "";
    }

    function touch(key) {
        if (page.dirty[key] === true)
            return;
        const next = Object.assign({}, page.dirty);
        next[key] = true;
        page.dirty = next;
    }

    function suggest(fullName) {
        return Accounts.suggest(fullName);
    }

    function setFullName(text) {
        page.touch("fullName");
        Installer.set("fullName", text);
        if (!page.usernameOwn)
            Installer.set("username", page.suggest(text));
    }

    function setUsername(text) {
        page.touch("username");
        // emptied, the account follows the name again
        page.usernameOwn = text.length > 0;
        Installer.set("username", text);
    }

    // ───────────── the card's words ─────────────

    readonly property var nameWords: String(page.a.fullName || "").trim().split(/\s+/).filter(w => w.length > 0)
    readonly property string initials: Accounts.initials(page.a.fullName, page.a.username)
    readonly property string strip1: "RYK<<" + (page.nameWords.length > 0 ? page.nameWords.join("<<")
        : String(page.a.username || ""))
    readonly property string strip2: [String(page.a.username || ""), String(page.a.hostname || ""),
        page.detect ? "AUTO" : page.zoneTitle(page.a.timezone).replace(/\s+/g, "<"),
        String(Look.version).replace(/\./g, "<")].join("<<")
    readonly property string issued: {
        const d = new Date();
        const two = n => (n < 10 ? "0" : "") + n;
        return T.tr("ISSUED") + " " + d.getFullYear() + " " + two(d.getMonth() + 1) + " " + two(d.getDate());
    }
    readonly property string help: {
        switch (page.focusKey) {
        case "fullName":
            return T.tr("Shown on the login screen. Optional.");
        case "username":
            return T.tr("Your login: lowercase letters, digits, _ and -, starting with a letter.");
        case "hostname":
            return T.tr("This machine's name on your network.");
        case "password":
            return T.tr("Asked when you log in and for changes to the system.");
        case "confirm":
            return T.tr("The same password again.");
        case "search":
            return T.tr("Type a city to search");
        }
        return T.tr("This is the first administrator: it can change the system with sudo.");
    }

    // ───────────── time zones ─────────────

    readonly property string zone: String(page.a.timezone || "")
    readonly property bool detect: page.zone === "auto"
    readonly property string guess: String(page.f.timezoneGuess || "")
    // the place the map brackets: the chosen city, or the guess while detection is on
    readonly property string mapChosen: page.detect ? page.guess : page.zone

    function zoneTitle(id) {
        const tz = String(id || "");
        if (tz === "auto")
            return T.tr("Detect automatically");
        if (tz === "UTC")
            return "UTC";
        const offset = /^Etc\/GMT([+-])(\d+)$/.exec(tz);
        // Etc's signs run backwards: Etc/GMT-3 is three hours ahead
        if (offset)
            return "UTC" + (offset[1] === "-" ? "+" : "-") + offset[2];
        const parts = tz.split("/");
        return parts[parts.length - 1].replace(/_/g, " ");
    }

    function zoneRegion(id) {
        const tz = String(id || "");
        if (tz === "UTC" || tz.startsWith("Etc/"))
            return T.tr("Offset");
        const parts = tz.split("/");
        return parts.slice(0, -1).join(" / ").replace(/_/g, " ");
    }

    function offsetOf(id) {
        const tz = String(id || "");
        const z = page.mapIndex[tz];
        if (z && z.offset)
            return String(z.offset);
        if (tz === "UTC")
            return "UTC+0";
        const etc = /^Etc\/GMT([+-])(\d+)$/.exec(tz);
        if (etc)
            return "UTC" + (etc[1] === "-" ? "+" : "-") + etc[2];
        return "";
    }

    function minutesOf(label) {
        const m = /UTC([+-])(\d+)(?::(\d+))?/.exec(String(label || ""));
        if (!m)
            return 0;
        const v = Number(m[2]) * 60 + Number(m[3] || 0);
        return m[1] === "-" ? -v : v;
    }

    readonly property string localTime: {
        void page.clock;
        const label = page.offsetOf(page.mapChosen);
        if (label.length === 0)
            return "";
        const t = new Date(Date.now() + page.minutesOf(label) * 60000);
        const two = n => (n < 10 ? "0" : "") + n;
        return two(t.getUTCHours()) + ":" + two(t.getUTCMinutes());
    }

    // with nothing typed: the places nearest the chosen one, the chosen first
    readonly property var nearby: {
        const here = page.mapIndex[page.mapChosen];
        if (!here)
            return page.zoneIds.filter(id => id !== "auto" && page.offsetOf(id) === page.offsetOf(page.mapChosen)).slice(0, 6);
        const k = Math.cos(Number(here.lat) * Math.PI / 180);
        const scored = page.mapZones.map(z => {
            let dl = Math.abs(Number(z.lon) - Number(here.lon));
            if (dl > 180)
                dl = 360 - dl;
            const dx = dl * k;
            const dy = Number(z.lat) - Number(here.lat);
            return { id: String(z.id), d: dx * dx + dy * dy };
        });
        scored.sort((x, y) => x.d - y.d);
        return scored.slice(0, 6).map(s => s.id);
    }

    readonly property var matches: {
        const q = page.query.trim().toLowerCase().replace(/_/g, " ");
        if (q.length === 0)
            return [];
        const starts = [];
        const contains = [];
        for (const id of page.zoneIds) {
            if (id === "auto")
                continue;
            const name = page.zoneTitle(id).toLowerCase();
            const whole = String(id).toLowerCase().replace(/_/g, " ");
            if (name.startsWith(q))
                starts.push(id);
            else if (whole.indexOf(q) >= 0 || name.indexOf(q) >= 0)
                contains.push(id);
            if (starts.length >= 6)
                break;
        }
        return starts.concat(contains).slice(0, 6);
    }
    readonly property bool searching: page.query.trim().length > 0
    readonly property var rows: page.searching ? page.matches : page.nearby

    onRowsChanged: page.activeRow = page.searching && page.rows.length > 0 ? 0 : -1

    function chooseZone(id) {
        if (!id)
            return;
        page.touch("timezone");
        page.lastCity = String(id);
        Installer.set("timezone", String(id));
    }

    function setDetect(on) {
        page.touch("timezone");
        if (on) {
            if (!page.detect && page.zone.length > 0)
                page.lastCity = page.zone;
            Installer.set("timezone", "auto");
        } else {
            Installer.set("timezone", page.lastCity || page.guess || "UTC");
        }
    }

    // the local clock under the map, only while this chapter is on screen
    Timer {
        interval: 15000
        repeat: true
        running: page.host.current
        triggeredOnStart: true
        onTriggered: page.clock++
    }

    // ───────────── arrival ─────────────

    property real cardIn: Lithic.reduceMotion ? 1 : 0
    property real mapIn: Lithic.reduceMotion ? 1 : 0
    property real findIn: Lithic.reduceMotion ? 1 : 0

    ParallelAnimation {
        id: arrive
        SequentialAnimation {
            PropertyAction { target: page; property: "cardIn"; value: 0 }
            PauseAnimation { duration: 120 }
            NumberAnimation {
                target: page; property: "cardIn"; to: 1; duration: 420
                easing.type: Easing.BezierSpline; easing.bezierCurve: [0.16, 1, 0.3, 1, 1, 1]
            }
        }
        SequentialAnimation {
            PropertyAction { target: page; property: "mapIn"; value: 0 }
            PauseAnimation { duration: 170 }
            NumberAnimation {
                target: page; property: "mapIn"; to: 1; duration: 420
                easing.type: Easing.BezierSpline; easing.bezierCurve: [0.16, 1, 0.3, 1, 1, 1]
            }
        }
        SequentialAnimation {
            PropertyAction { target: page; property: "findIn"; value: 0 }
            PauseAnimation { duration: 230 }
            NumberAnimation {
                target: page; property: "findIn"; to: 1; duration: 420
                easing.type: Easing.BezierSpline; easing.bezierCurve: [0.16, 1, 0.3, 1, 1, 1]
            }
        }
    }

    // ───────────── left: the head and the card ─────────────

    ChapterHead {
        id: head
        x: page.host.col(1)
        y: page.host.safeTop
        width: page.host.span(1, 6)
        unit: page.u
        number: page.panelIndex + 1
        kanji: page.kanji
        title: page.title
        lead: page.lead
    }

    IdCard {
        id: card
        x: page.host.col(1)
        y: page.cardTop + Math.round((1 - page.cardIn) * 16 * page.u)
        width: page.cardW
        height: page.cardH
        opacity: page.cardIn
        unit: page.u
        ambient: page.host.ambient
        initials: page.initials
        line1: page.strip1
        line2: page.strip2
        serial: page.issued
        tag: T.tr("ADMINISTRATOR")

        Column {
            id: fields
            width: parent.width
            // three 48u fields in the 160u beside the photo slot: their last line meets its foot
            spacing: Math.round(8 * page.u)

            InlineField {
                id: fullNameField
                visible: !Installer.nixos
                width: fields.width
                unit: page.u
                label: T.tr("Full name")
                placeholder: "Ada Lovelace"
                pixelSize: Math.round(22 * page.u)
                text: String(page.a.fullName || "")
                error: page.fullNameError
                onEdited: text => page.setFullName(text)
                onAccepted: usernameField.focusField()
                onEditingChanged: if (editing) page.focusKey = "fullName"
            }

            Row {
                width: fields.width
                spacing: Math.round(20 * page.u)

                InlineField {
                    id: usernameField
                    width: Math.round((fields.width - parent.spacing) / 2)
                    unit: page.u
                    label: Installer.nixos || page.usernameOwn ? T.tr("Username") : T.tr("Username, from your name")
                    placeholder: "ada"
                    mono: true
                    maximumLength: 32
                    readOnly: "username" in Installer.fixed
                    text: String(page.a.username || "")
                    error: String(page.a.username || "").length > 0 ? page.usernameError
                        : page.shown("username", page.usernameError)
                    onEdited: text => page.setUsername(text)
                    onAccepted: hostnameField.focusField()
                    onEditingChanged: {
                        if (editing)
                            page.focusKey = "username";
                        else
                            page.touch("username");
                    }
                }

                InlineField {
                    id: hostnameField
                    width: fields.width - usernameField.width - parent.spacing
                    unit: page.u
                    label: T.tr("Hostname")
                    placeholder: "ryoku"
                    mono: true
                    maximumLength: 63
                    readOnly: "hostname" in Installer.fixed
                    text: String(page.a.hostname || "")
                    error: page.shown("hostname", page.hostnameError)
                        || (String(page.a.hostname || "").length > 0 ? page.hostnameError : "")
                    onEdited: text => {
                        page.touch("hostname");
                        Installer.set("hostname", text);
                    }
                    onAccepted: passwordField.focusField()
                    onEditingChanged: if (editing) page.focusKey = "hostname"
                }
            }

            Row {
                width: fields.width
                spacing: Math.round(20 * page.u)

                InlineField {
                    id: passwordField
                    width: Math.round((fields.width - parent.spacing) / 2)
                    unit: page.u
                    label: T.tr("Password")
                    secret: true
                    text: String(page.a.password || "")
                    error: page.shown("password", page.passwordError)
                    onEdited: text => {
                        page.touch("password");
                        Installer.set("password", text);
                    }
                    onAccepted: confirmField.focusField()
                    onEditingChanged: {
                        if (editing)
                            page.focusKey = "password";
                        else if (String(page.a.password || "").length > 0)
                            page.touch("password");
                    }
                }

                InlineField {
                    id: confirmField
                    width: fields.width - passwordField.width - parent.spacing
                    unit: page.u
                    label: T.tr("Again")
                    secret: true
                    text: Installer.passwordAgain
                    error: page.shown("confirm", page.confirmError)
                    onEdited: text => {
                        Installer.passwordAgain = text;
                        // a match clears at once; a miss waits until the field is left
                        if (text === String(page.a.password || ""))
                            page.touch("confirm");
                    }
                    onAccepted: {
                        page.touch("confirm");
                        citySearch.forceActiveFocus(Qt.TabFocusReason);
                    }
                    onEditingChanged: {
                        if (editing)
                            page.focusKey = "confirm";
                        else if (Installer.passwordAgain.length > 0)
                            page.touch("confirm");
                    }
                }
            }
        }
    }

    // what the field being written is for
    Text {
        x: page.host.col(1)
        // on the search row's line across the page
        y: card.y + card.height + Math.round(24 * page.u)
        height: page.rowH
        verticalAlignment: Text.AlignVCenter
        width: page.cardW
        opacity: page.cardIn
        text: page.help
        color: Lithic.fg2
        font.family: Lithic.font.sans
        font.pixelSize: Math.round(13 * page.u)
        wrapMode: Text.Wrap
        renderType: Text.NativeRendering
    }

    // ───────────── right: the world ─────────────

    Item {
        id: mapHead
        x: page.host.col(7)
        y: page.cardTop - Math.round(28 * page.u)
        width: page.host.span(7, 12)
        height: Math.round(16 * page.u)
        opacity: page.mapIn

        Text {
            anchors.verticalCenter: parent.verticalCenter
            text: T.tr("Time zone")
            color: Lithic.fg3
            font.family: Lithic.font.sans
            font.pixelSize: Math.round(12 * page.u)
            renderType: Text.NativeRendering
        }
        Text {
            anchors.right: parent.right
            anchors.verticalCenter: parent.verticalCenter
            visible: page.localTime.length > 0
            text: T.tr("LOCAL") + "  " + page.localTime
            color: Lithic.fg2
            font.family: Lithic.font.mono
            font.pixelSize: Math.round(10 * page.u)
            font.letterSpacing: Math.round(1 * page.u)
            renderType: Text.NativeRendering
        }
    }

    WorldDots {
        id: map
        x: page.host.col(7)
        y: page.cardTop
        width: page.host.span(7, 12)
        height: page.cardH
        opacity: page.mapIn
        unit: page.u
        ambient: page.host.ambient
        zones: page.mapZones
        chosen: page.mapChosen
        guessed: page.detect
        chosenLabel: page.detect ? T.tr("Detect automatically") : String(page.mapChosen).replace(/_/g, " ")
        chosenOffset: page.detect ? "" : page.offsetOf(page.mapChosen)
        marked: page.searching ? page.matches : []
        peek: page.peek
        onPicked: id => page.chooseZone(id)
    }

    // the search and the detection switch, on one line under the map
    Item {
        id: findRow
        x: page.host.col(7)
        y: map.y + map.height + Math.round(24 * page.u) + Math.round((1 - page.findIn) * 12 * page.u)
        width: page.host.span(7, 12)
        height: page.rowH
        opacity: page.findIn

        // ── find a city ──
        Item {
            id: searchBox
            width: page.host.span(7, 10)
            height: page.rowH

            Magnet {
                id: searchMagnet
                label: T.tr("Find a city")
                cursorShape: Qt.IBeamCursor
            }

            CutRect {
                anchors.fill: parent
                cut: Math.round(6 * page.u)
                fill: "transparent"
                strokeWidth: 1
                strokeColor: citySearch.activeFocus ? Lithic.sel : searchMagnet.hovered ? Lithic.fg3 : Lithic.vein
            }

            Text {
                id: searchGlyph
                x: Math.round(10 * page.u)
                anchors.verticalCenter: parent.verticalCenter
                text: "search"
                color: citySearch.activeFocus ? Lithic.sel : Lithic.fg3
                font.family: Lithic.font.icons
                font.pixelSize: Math.round(16 * page.u)
                renderType: Text.NativeRendering
            }

            TextInput {
                id: citySearch
                anchors.left: searchGlyph.right
                anchors.leftMargin: Math.round(8 * page.u)
                anchors.right: parent.right
                anchors.rightMargin: Math.round(10 * page.u)
                anchors.verticalCenter: parent.verticalCenter
                height: parent.height
                verticalAlignment: TextInput.AlignVCenter
                color: Lithic.fg
                selectionColor: Lithic.sel
                selectedTextColor: Lithic.onSel
                selectByMouse: true
                clip: true
                font.family: Lithic.font.sans
                font.pixelSize: Math.round(13 * page.u)
                renderType: Text.NativeRendering
                onTextEdited: page.query = citySearch.text
                onActiveFocusChanged: if (activeFocus) page.focusKey = "search"
                // with a city typed, Return picks the active row and stays here; with nothing
                // typed it travels on to the frame as Continue
                Keys.onPressed: event => {
                    if (event.key === Qt.Key_Down) {
                        page.activeRow = Math.min(page.rows.length - 1, page.activeRow + 1);
                        event.accepted = true;
                    } else if (event.key === Qt.Key_Up) {
                        page.activeRow = Math.max(0, page.activeRow - 1);
                        event.accepted = true;
                    } else if ((event.key === Qt.Key_Return || event.key === Qt.Key_Enter) && page.searching) {
                        const i = page.activeRow >= 0 ? page.activeRow : 0;
                        if (page.rows.length > i)
                            page.chooseZone(page.rows[i]);
                        event.accepted = true;
                    } else if (event.key === Qt.Key_Escape && citySearch.text.length > 0) {
                        citySearch.text = "";
                        page.query = "";
                        event.accepted = true;
                    }
                }

                Text {
                    anchors.fill: parent
                    verticalAlignment: Text.AlignVCenter
                    visible: citySearch.text.length === 0 && citySearch.preeditText.length === 0
                    text: T.tr("Find a city")
                    color: Lithic.fg3
                    font: citySearch.font
                    renderType: Text.NativeRendering
                }
            }
        }

        // ── detect automatically ──
        Item {
            id: detectSwitch
            anchors.right: parent.right
            width: detectRow.implicitWidth
            height: page.rowH

            Magnet {
                id: detectMagnet
                // the switch reads its own name
                label: ""
            }
            TapHandler {
                onTapped: page.setDetect(!page.detect)
            }

            Row {
                id: detectRow
                anchors.verticalCenter: parent.verticalCenter
                spacing: Math.round(10 * page.u)

                Text {
                    anchors.verticalCenter: parent.verticalCenter
                    text: T.tr("Detect automatically")
                    color: detectMagnet.hovered ? Lithic.fg : Lithic.fg2
                    font.family: Lithic.font.sans
                    font.pixelSize: Math.round(13 * page.u)
                    renderType: Text.NativeRendering
                }

                // an 18u switch: a cut track, a square knob that runs across
                Item {
                    anchors.verticalCenter: parent.verticalCenter
                    width: Math.round(34 * page.u)
                    height: Math.round(18 * page.u)

                    CutRect {
                        anchors.fill: parent
                        cut: Math.round(4 * page.u)
                        fill: page.detect ? Lithic.alpha(Lithic.sel, 0.22) : "transparent"
                        strokeWidth: 1
                        strokeColor: page.detect ? Lithic.sel : detectMagnet.hovered ? Lithic.fg3 : Lithic.vein
                    }
                    Rectangle {
                        readonly property real knob: Math.round(10 * page.u)
                        x: page.detect ? parent.width - knob - Math.round(4 * page.u) : Math.round(4 * page.u)
                        anchors.verticalCenter: parent.verticalCenter
                        width: knob
                        height: knob
                        color: page.detect ? Lithic.sel : Lithic.fg3
                        Behavior on x {
                            enabled: !Lithic.reduceMotion
                            NumberAnimation { duration: 230; easing.type: Easing.BezierSpline; easing.bezierCurve: [0.65, 0, 0.35, 1, 1, 1] }
                        }
                    }
                }
            }
        }
    }

    // the rows: search hits, or the places nearest the chosen one
    Text {
        id: rowsCaption
        x: page.host.col(7)
        y: findRow.y + findRow.height + Math.round(14 * page.u)
        height: Math.round(18 * page.u)
        opacity: page.findIn
        verticalAlignment: Text.AlignVCenter
        text: page.searching
            ? (page.matches.length > 0 ? T.tr("Cities") : T.tr("No place by that name"))
            : page.detect ? T.tr("Detected on first boot, near %1").arg(page.zoneTitle(page.guess))
            : T.tr("Near %1").arg(page.zoneTitle(page.zone))
        color: Lithic.fg3
        font.family: Lithic.font.sans
        font.pixelSize: Math.round(12 * page.u)
        renderType: Text.NativeRendering
    }

    Column {
        id: rowList
        x: page.host.col(7)
        y: rowsCaption.y + rowsCaption.height + Math.round(6 * page.u)
        width: page.host.span(7, 12)
        opacity: page.findIn

        Rectangle {
            visible: page.rows.length > 0
            width: rowList.width
            height: 1
            color: Lithic.vein
        }

        Repeater {
            model: page.rows

            Item {
                id: zoneRow
                required property int index
                required property string modelData
                readonly property bool chosen: !page.detect && zoneRow.modelData === page.zone
                readonly property bool active: zoneRow.index === page.activeRow
                readonly property bool hot: rowMagnet.hovered || zoneRow.active
                readonly property bool pointed: rowMagnet.hovered
                width: rowList.width
                height: page.rowH

                onPointedChanged: {
                    if (zoneRow.pointed)
                        page.peek = zoneRow.modelData;
                    else if (page.peek === zoneRow.modelData)
                        page.peek = "";
                }

                Magnet {
                    id: rowMagnet
                    // the row reads its own city: the reticle only brackets it
                    label: ""
                }
                TapHandler {
                    onTapped: page.chooseZone(zoneRow.modelData)
                }

                Rectangle {
                    anchors.fill: parent
                    anchors.bottomMargin: 1
                    color: Lithic.alpha(Lithic.fg, zoneRow.hot ? 0.05 : 0)
                    Behavior on color { ColorAnimation { duration: Lithic.duration(160) } }
                }

                // the dot indicator
                Rectangle {
                    x: Math.round(4 * page.u)
                    anchors.verticalCenter: parent.verticalCenter
                    width: Math.round(6 * page.u)
                    height: width
                    radius: width / 2
                    color: zoneRow.chosen ? Lithic.sel : "transparent"
                    border.width: zoneRow.chosen ? 0 : 1
                    border.color: zoneRow.hot ? Lithic.fg2 : Lithic.fg3
                }

                Text {
                    id: cityText
                    x: Math.round(22 * page.u)
                    anchors.verticalCenter: parent.verticalCenter
                    text: page.zoneTitle(zoneRow.modelData)
                    color: zoneRow.chosen ? Lithic.sel : Lithic.fg
                    font.family: Lithic.font.sans
                    font.pixelSize: Math.round(13 * page.u)
                    renderType: Text.NativeRendering
                }

                Text {
                    anchors.left: cityText.right
                    anchors.leftMargin: Math.round(12 * page.u)
                    anchors.right: offsetText.left
                    anchors.rightMargin: Math.round(12 * page.u)
                    anchors.verticalCenter: parent.verticalCenter
                    text: page.zoneRegion(zoneRow.modelData)
                    color: Lithic.fg3
                    font.family: Lithic.font.mono
                    font.pixelSize: Math.round(10 * page.u)
                    elide: Text.ElideRight
                    renderType: Text.NativeRendering
                }

                Text {
                    id: offsetText
                    anchors.right: parent.right
                    anchors.rightMargin: Math.round(4 * page.u)
                    anchors.verticalCenter: parent.verticalCenter
                    text: page.offsetOf(zoneRow.modelData)
                    color: zoneRow.chosen ? Lithic.sel : Lithic.fg2
                    font.family: Lithic.font.mono
                    font.pixelSize: Math.round(10 * page.u)
                    renderType: Text.NativeRendering
                }

                Rectangle {
                    anchors.bottom: parent.bottom
                    width: parent.width
                    height: 1
                    color: Lithic.vein
                }
            }
        }
    }

    Text {
        visible: page.timezoneError.length > 0 && page.dirty.timezone === true
        x: page.host.col(7)
        y: rowList.y + rowList.height + Math.round(10 * page.u)
        text: page.timezoneError
        color: Lithic.jasper
        font.family: Lithic.font.sans
        font.pixelSize: Math.round(13 * page.u)
        renderType: Text.NativeRendering
    }
}
