pragma ComponentBehavior: Bound

import QtQuick
import Lithic
import "../core"
import "../parts"

// chapter one, 新: the greeting and the language. On the left, under the chapter head,
// "Welcome to Ryoku" set as a dot matrix in the language under the drum's brackets (it
// decodes again whenever the drum moves on), and the language drum itself with a search
// well above it and an index scale beside it. On the right the Hannya mask in ASCII, the
// pointer's lens showing the photograph, and survey callouts running to the right margin.
// The language is set once the drum comes to rest
Item {
    id: page

    required property var host
    required property int panelIndex
    property string kanji: "新"
    readonly property string title: T.tr("Welcome")
    readonly property string lead: T.tr("Pick your language")
    readonly property string nextLabel: T.tr("Begin")
    property bool ownsNext: false
    property string art: "hannya"

    focus: true

    readonly property real u: page.host.unit
    readonly property var languages: Installer.facts && Array.isArray(Installer.facts.languages)
        && Installer.facts.languages.length > 0
        ? Installer.facts.languages
        : [{ id: "en", label: "English" }]
    readonly property string chosen: String(Installer.answers.lang || T.lang || "en")
    readonly property int chosenIndex: {
        for (let i = 0; i < page.languages.length; i++) {
            if (String(page.languages[i].id) === page.chosen)
                return i;
        }
        return 0;
    }
    readonly property var rows: page.languages.map(l => ({
        label: String(l.label || l.id),
        tag: String(l.id).replace("_", "-").toUpperCase()
    }))

    // every catalogue's language in English, for the search and the readout
    readonly property var english: ({
        ar: "Arabic", bn: "Bengali", cs: "Czech", de: "German", el: "Greek", en: "English",
        es: "Spanish", fa: "Persian", fi: "Finnish", fr: "French", he: "Hebrew", hi: "Hindi",
        hu: "Hungarian", id: "Indonesian", it: "Italian", ja: "Japanese", ko: "Korean",
        ml: "Malayalam", mr: "Marathi", nb: "Norwegian", nl: "Dutch", pl: "Polish",
        pt: "Portuguese", pt_BR: "Portuguese (Brazil)", ro: "Romanian", ru: "Russian",
        sv: "Swedish", ta: "Tamil", te: "Telugu", th: "Thai", tr: "Turkish", uk: "Ukrainian",
        vi: "Vietnamese", zh_CN: "Chinese (Simplified)", zh_TW: "Chinese (Traditional)"
    })

    // greetings read so far, by catalogue file
    property var greetings: ({ en: "Welcome to Ryoku" })
    property string _typed: ""

    function englishOf(id) {
        return page.english[T.fileFor(id)] || "";
    }

    function choose(id) {
        if (!id || id === page.chosen)
            return;
        Installer.setLang(String(id));
    }

    function enter() {
        head.enter();
        if (!drum.moving && drum.target !== page.chosenIndex)
            drum.moveTo(page.chosenIndex, false);
        page._greet(drum.index, true);
        // under lite the mask stands already resolved: no glyph flicker, no lens
        if (Look.lite) {
            lens.reveal = 1;
            page._lock();
        } else if (lens.reveal < 1) {
            lens.play();
        } else {
            page._lock();
        }
    }

    function leave() {
    }

    // the drum may still be turning toward a language: that one is the answer
    function beforeNext() {
        const pick = page.languages[drum.target];
        if (pick)
            page.choose(String(pick.id));
        return true;
    }

    // the best language for a query: a name, its English name or its id starting with it,
    // then containing it
    function find(query, from) {
        const q = String(query || "").trim().toLowerCase();
        const n = page.languages.length;
        if (q.length === 0 || n === 0)
            return -1;
        const keys = i => {
            const l = page.languages[i];
            return [String(l.label || "").toLowerCase(), page.englishOf(l.id).toLowerCase(), String(l.id).toLowerCase()];
        };
        const start = Math.max(0, from || 0);
        for (let k = 0; k < n; k++) {
            const i = (start + k) % n;
            if (keys(i).some(s => s.startsWith(q)))
                return i;
        }
        for (let i = 0; i < n; i++) {
            if (keys(i).some(s => s.indexOf(q) >= 0))
                return i;
        }
        return -1;
    }

    function _lock() {
        callouts.active = true;
        callouts.lock();
    }

    // the greeting in language i: from its catalogue's "Welcome to Ryoku" (or "Welcome"),
    // read once and kept; English while it loads or when the catalogue has neither
    function _greet(i, replay) {
        const lang = page.languages[i];
        if (!lang)
            return;
        const file = T.fileFor(lang.id);
        const known = page.greetings[file];
        if (known !== undefined) {
            page._show(known, replay);
            return;
        }
        const xhr = new XMLHttpRequest();
        xhr.onreadystatechange = () => {
            if (xhr.readyState !== XMLHttpRequest.DONE)
                return;
            const text = String(xhr.responseText || "");
            const pick = key => {
                const m = text.match(new RegExp("\"" + key + "\"\\s*:\\s*\"((?:[^\"\\\\]|\\\\.)*)\""));
                if (!m)
                    return "";
                try {
                    return String(JSON.parse("\"" + m[1] + "\""));
                } catch (e) {
                    return "";
                }
            };
            const found = pick("Welcome to Ryoku") || pick("Welcome") || "Welcome to Ryoku";
            const next = Object.assign({}, page.greetings);
            next[file] = found;
            page.greetings = next;
            if (page.languages[drum.index] && T.fileFor(page.languages[drum.index].id) === file)
                page._show(found, true);
        };
        xhr.open("GET", "file://" + Look.repo + "/ryoku/i18n/catalog/" + file + ".json");
        xhr.send();
    }

    function _show(text, replay) {
        if (text === greeting.text && !replay)
            return;
        greeting.text = text;
        if (page.host.current || replay)
            greeting.play();
    }

    Component.onCompleted: {
        drum.moveTo(page.chosenIndex, false);
        greeting.text = page.greetings.en;
    }

    onChosenIndexChanged: {
        if (!drum.moving && drum.target !== page.chosenIndex)
            drum.moveTo(page.chosenIndex, false);
    }

    Keys.onPressed: event => {
        // a Keys handler accepts by default: only the keys the drum takes stop here
        event.accepted = false;
        if (!page.host.current)
            return;
        const k = event.key;
        if (k === Qt.Key_Up || k === Qt.Key_Down) {
            drum.moveBy(k === Qt.Key_Up ? -1 : 1);
            event.accepted = true;
        } else if (k === Qt.Key_PageUp || k === Qt.Key_PageDown) {
            drum.moveBy(k === Qt.Key_PageUp ? -4 : 4);
            event.accepted = true;
        } else if (k === Qt.Key_Home || k === Qt.Key_End) {
            drum.moveTo(k === Qt.Key_Home ? 0 : page.languages.length - 1, true);
            event.accepted = true;
        } else if (event.text.length === 1 && event.text.charCodeAt(0) > 32
                && !(event.modifiers & (Qt.ControlModifier | Qt.AltModifier | Qt.MetaModifier))) {
            // type-ahead: the letters typed in quick succession find a language; one
            // letter again steps to the next language with it
            const again = page._typed === event.text.toLowerCase();
            page._typed = again ? page._typed : (page._typed + event.text).toLowerCase();
            typeAhead.restart();
            const hit = page.find(page._typed, again ? drum.target + 1 : 0);
            if (hit >= 0)
                drum.moveTo(hit, true);
            event.accepted = true;
        }
    }

    Timer {
        id: typeAhead
        interval: 900
        onTriggered: page._typed = ""
    }

    // a click anywhere off the search hands the keys back to the drum
    TapHandler {
        onTapped: point => {
            const p = search.mapFromItem(page, point.position.x, point.position.y);
            if (!search.contains(p))
                page.forceActiveFocus();
        }
    }

    // the drum passes over many languages; the greeting follows the one it rests on a beat
    Timer {
        id: greetLater
        interval: 70
        onTriggered: page._greet(drum.index, false)
    }

    // ───────────── the art: parallax at 0.85x of the camera ─────────────

    Item {
        id: artLayer
        width: page.width
        height: page.height
        transform: Translate {
            x: Math.round(-0.15 * (page.panelIndex * page.host.width - page.host.cameraX))
        }

        Lens {
            id: lens
            x: page.host.col(6)
            y: page.host.safeTop
            width: page.host.span(6, 10)
            height: Math.max(0, page.host.safeBottom - page.host.safeTop)
            source: Look.art("hannya")
            mode: 2
            lensMode: 0
            levels: Look.levels("hannya")
            unit: page.u
            ambient: page.host.ambient
            interactive: !Look.lite
            reveal: 0
            onResolved: page._lock()
        }

        Callouts {
            id: callouts
            x: lens.x
            y: lens.y
            width: page.width - page.host.margin - lens.x
            height: lens.height
            area: lens.paintedRect
            side: "right"
            column: page.host.col(11) - lens.x
            unit: page.u
            ambient: page.host.ambient
            blobs: Look.blobs("hannya")
        }
    }

    // ───────────── the left: head, greeting, drum ─────────────

    ChapterHead {
        id: head
        x: page.host.col(1)
        y: page.host.safeTop
        width: page.host.span(1, 5)
        number: 1
        kanji: page.kanji
        title: page.title
        lead: page.lead
        unit: page.u
    }

    readonly property real _greetBox: Math.round(86 * page.u)
    readonly property real _groupH: page._greetBox + Math.round(20 * page.u) + Math.round(48 * page.u)
        + search.height + Math.round(12 * page.u) + drum.height
    readonly property real _bandTop: head.y + head.height + Math.round(40 * page.u)
    readonly property real _groupY: Math.round(page._bandTop
        + Math.max(0, (page.host.safeBottom - page._bandTop - page._groupH) / 2))

    // the greeting set once at 64u, unseen: its real size with whatever fallback font the
    // script needs, so the dots can be fitted into the box both ways
    Text {
        id: greetProbe
        visible: false
        text: greeting.text
        textFormat: Text.PlainText
        font.family: Lithic.font.sans
        font.pixelSize: Math.round(64 * page.u)
        font.weight: Font.Medium
    }

    // the greeting, as large as 64u allows within the left five columns and its box
    Item {
        id: greetBox
        x: page.host.col(1)
        y: page._groupY
        width: page.host.span(1, 5)
        height: page._greetBox

        DotText {
            id: greeting
            anchors.verticalCenter: parent.verticalCenter
            pixelSize: Math.max(Math.round(28 * page.u), Math.floor(64 * page.u * Math.min(1,
                greetBox.width / Math.max(1, greetProbe.implicitWidth * 1.04),
                greetBox.height / Math.max(1, greetProbe.implicitHeight * 0.85))))
            pitch: Math.max(2, Math.round(3 * page.u))
            ink: Lithic.fg
            accent: Lithic.sel
            ambient: page.host.ambient
            reveal: 0
        }
    }

    // the readout under it: the language's id and English name
    Row {
        id: readout
        x: page.host.col(1)
        y: greetBox.y + greetBox.height + Math.round(4 * page.u)
        spacing: Math.round(14 * page.u)

        Label {
            text: drum.index >= 0 && page.rows[drum.index] ? page.rows[drum.index].tag : ""
            typeRole: "mono"
            ink: Lithic.sel
            font.pixelSize: Math.max(7, Math.round(10 * page.u))
            font.letterSpacing: Math.round(12 * page.u) / 10
            elide: Text.ElideNone
        }
        Rectangle {
            anchors.verticalCenter: parent.verticalCenter
            width: Math.round(28 * page.u)
            height: 1
            color: Lithic.vein
        }
        Label {
            text: drum.index >= 0 && page.languages[drum.index]
                ? page.englishOf(page.languages[drum.index].id).toUpperCase() : ""
            typeRole: "mono"
            inkRole: "fg3"
            font.pixelSize: Math.max(7, Math.round(10 * page.u))
            font.letterSpacing: Math.round(12 * page.u) / 10
            elide: Text.ElideNone
        }
    }

    SeekField {
        id: search
        x: page.host.col(1)
        y: readout.y + Math.round(48 * page.u)
        width: page.host.span(1, 4)
        unit: page.u
        placeholder: T.tr("Find a language")
        onTextChanged: {
            const hit = page.find(search.text, 0);
            if (hit >= 0)
                drum.moveTo(hit, true);
        }
        onAccepted: {
            const pick = page.languages[drum.target];
            if (pick)
                page.choose(String(pick.id));
            page.forceActiveFocus();
        }
        onDismissed: page.forceActiveFocus()
        onStepped: by => drum.moveBy(by)
    }

    Drum {
        id: drum
        x: page.host.col(1)
        y: search.y + search.height + Math.round(12 * page.u)
        width: page.host.span(1, 4)
        unit: page.u
        model: page.rows
        onIndexChanged: greetLater.restart()
        onSettled: index => {
            const pick = page.languages[index];
            if (pick)
                page.choose(String(pick.id));
        }
    }

    // the index scale beside the drum: a tick per language, the drum's place riding it
    Item {
        id: scale
        x: drum.x + drum.width + Math.round(20 * page.u)
        y: drum.y + Math.round(drum.rowHeight / 2)
        width: Math.round(90 * page.u)
        height: drum.height - drum.rowHeight
        enabled: false

        readonly property int n: page.languages.length
        readonly property real step: scale.n > 1 ? scale.height / (scale.n - 1) : 0

        Rectangle {
            width: 1
            height: scale.height
            color: Lithic.vein
        }

        Repeater {
            model: scale.n

            Rectangle {
                required property int index
                x: 1
                y: Math.round(index * scale.step)
                width: Math.round((index % 5 === 0 ? 8 : 4) * page.u)
                height: 1
                color: Lithic.fg3
                opacity: index % 5 === 0 ? 0.9 : 0.55
            }
        }

        Item {
            id: marker
            y: Math.round(Math.max(0, Math.min(scale.n - 1, drum.pos)) * scale.step)
            width: scale.width

            Rectangle {
                y: 0
                width: Math.round(14 * page.u)
                height: 1
                color: Lithic.sel
            }
            Label {
                x: Math.round(20 * page.u)
                anchors.verticalCenter: parent.top
                text: (drum.index < 9 ? "0" : "") + (drum.index + 1) + " / " + scale.n
                typeRole: "mono"
                numeric: true
                inkRole: "fg2"
                font.pixelSize: Math.max(7, Math.round(10 * page.u))
                elide: Text.ElideNone
            }
        }
    }
}
