import QtQuick
import Lithic
import "../core"

// a Lithic label that decodes instead of fading: on play() and whenever `text` changes,
// wrong glyphs flicker in place and the real letters lock in. Short strings (under 20
// characters) change their wrong glyphs every 100 ms, lock the first two letters at 260 ms
// and one more every 100 ms; longer strings lock in a random order, two letters every
// 33 ms. Letters still scrambling wear `accent`. Its size is always the final text's, so
// nothing around it reflows while it decodes. Reduced motion shows the text at once
Item {
    id: root

    property string text: ""
    property bool mono: false
    property string typeRole: root.mono ? "mono" : "body"
    property color color: Lithic.fg
    property color accent: Lithic.sel
    property bool numeric: false
    // decode when `text` changes; off for labels that should only change in place
    property bool autoPlay: true
    property alias font: label.font
    property alias wrapMode: label.wrapMode
    property alias maximumLineCount: label.maximumLineCount
    property alias elide: label.elide
    property alias horizontalAlignment: label.horizontalAlignment
    property alias verticalAlignment: label.verticalAlignment
    property alias lineHeight: label.lineHeight
    readonly property bool running: ticker.running
    readonly property alias lineCount: label.lineCount

    signal decoded()

    property real _elapsed: 0
    property int _lastLocked: -1
    property int _lastFlicker: -1
    property var _order: []
    property string _shown: ""

    implicitWidth: measure.implicitWidth
    implicitHeight: label.implicitHeight

    function play() {
        ticker.stop();
        const n = root.text.length;
        // reduced motion and the lite film show the words at once
        if (Lithic.reduceMotion || Look.lite || n === 0) {
            root._shown = "";
            root.decoded();
            return;
        }
        if (n >= 20) {
            const order = [];
            for (let i = 0; i < n; i++)
                order.push(i);
            for (let i = n - 1; i > 0; i--) {
                const j = Math.floor(Math.random() * (i + 1));
                const t = order[i];
                order[i] = order[j];
                order[j] = t;
            }
            root._order = order;
        } else {
            root._order = [];
        }
        root._elapsed = 0;
        root._lastLocked = -1;
        root._lastFlicker = -1;
        root._step();
        ticker.start();
    }

    // a silent change (autoPlay off) shows the new text settled at once
    onTextChanged: {
        if (root.autoPlay) {
            root.play();
        } else {
            ticker.stop();
            root._shown = "";
        }
    }

    // how many letters stand locked after `ms`
    function _lockedAt(ms) {
        const n = root.text.length;
        if (n >= 20)
            return Math.min(n, Math.floor(ms / 33) * 2);
        if (ms < 260)
            return 0;
        // one letter every 100 ms, quicker for longer strings so a decode stays under ~900 ms
        const step = Math.min(100, 640 / Math.max(1, n - 2));
        return Math.min(n, 2 + Math.floor((ms - 260) / step));
    }

    function _wrong(c) {
        const upper = "ABCDEFGHJKLMNPQRSTUVWXYZ#%&*+=/<>";
        const lower = "abcdefghjkmnpqrstuvwxyz";
        const digits = "0123456789";
        const set = c >= "0" && c <= "9" ? digits : c >= "a" && c <= "z" ? lower : upper;
        return set.charAt(Math.floor(Math.random() * set.length));
    }

    function _escape(s) {
        return s.replace(/&/g, "&amp;").replace(/</g, "&lt;").replace(/>/g, "&gt;").replace(/\n/g, "<br>");
    }

    function _step() {
        const n = root.text.length;
        const locked = root._lockedAt(root._elapsed);
        const flicker = Math.floor(root._elapsed / 100);
        if (locked >= n) {
            ticker.stop();
            root._shown = "";
            root.decoded();
            return;
        }
        if (locked === root._lastLocked && flicker === root._lastFlicker)
            return;
        root._lastLocked = locked;
        root._lastFlicker = flicker;

        const isLocked = [];
        if (n >= 20) {
            for (let i = 0; i < n; i++)
                isLocked.push(false);
            for (let i = 0; i < locked; i++)
                isLocked[root._order[i]] = true;
        } else {
            for (let i = 0; i < n; i++)
                isLocked.push(i < locked);
        }

        const accent = root.accent.toString();
        let out = "";
        let run = "";
        for (let i = 0; i < n; i++) {
            const c = root.text.charAt(i);
            if (isLocked[i] || c === " " || c === "\n") {
                if (run.length > 0) {
                    out += "<font color=\"" + accent + "\">" + root._escape(run) + "</font>";
                    run = "";
                }
                out += root._escape(c);
            } else {
                run += root._wrong(c);
            }
        }
        if (run.length > 0)
            out += "<font color=\"" + accent + "\">" + root._escape(run) + "</font>";
        root._shown = out;
    }

    Timer {
        id: ticker
        interval: 33
        repeat: true
        onTriggered: {
            root._elapsed += ticker.interval;
            root._step();
        }
    }

    Label {
        id: label
        width: root.width
        typeRole: root.typeRole
        ink: root.color
        numeric: root.numeric
        // markup only while decoding, and then only markup this file wrote around escaped text
        textFormat: root._shown !== "" ? Text.StyledText : Text.PlainText
        text: root._shown !== "" ? root._shown : root.text
    }

    // the final text's size, so the decode never reflows its neighbours
    Text {
        id: measure
        visible: false
        textFormat: Text.PlainText
        text: root.text
        font: label.font
        lineHeightMode: label.lineHeightMode
        lineHeight: label.lineHeight
    }
}
