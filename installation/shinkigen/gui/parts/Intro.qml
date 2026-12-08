pragma ComponentBehavior: Bound

import QtQuick
import Lithic
import "../core"

// the opening film, once per session, about 16 s, over the host's dot field. Decodes stay
// quick; every beat then holds long enough to read:
//   0-1100       black; a dot pulses at the centre, the ring sweeps out with the field's reveal
//   1000-3300    新 紀 元 resolve one after another, 600 ms apart, each over 1.1 s, as large
//                ASCII glyphs (a Lens over each kanji grabbed to an image), 22 % of the
//                screen's height. The row is set as the dictionary splits the word: 新 apart,
//                紀元 (one word: era, epoch) close together
//   2300-8600    the glosses: a bracket draws under 新 and "shin / new" decodes (2300), then
//                one bracket spans 紀 and 元 and "kigen / era" decodes (3400); both hold
//   5000-8600    one line decodes under the row, "Shinkigen: the start of a new era", and
//                holds about 3 s
//   6000-8600    callouts lock on the two words, SHIN and KIGEN
//   8600-9800    the row dissolves in dither from the edges to 紀, where 力 resolves in
//                ASCII at the same place and size (the match cut)
//   9800-11500   力 holds 500 ms, a diagonal gold front wipes it into the clean mark at 1.86x,
//                then the mark arrives into its place in the lockup and settles
//   11100-12600  RYOKU types in as a dot matrix, a letter every 100 ms; the major version and
//                the codename decode after it, "the Shinkigen installer" under it
//   12600-15600  the lockup holds about 3 s, alive (creep 1.008 -> 1.001), callouts on the mark
//   15600-16300  the camera dives x20 into the mark in log space, easing in, and cuts: finished()
// Any key or click skips to the end. The host skips the film under reduced motion or when
// resuming. In lite mode (Look.lite) or without shaders (software rendering) the film is
// opacity only: the kanji, the glosses and the line fade in one after another and hold about
// 6 s, then cross-fade into the still lockup, which holds about 4 s, and the film ends
Item {
    id: intro

    property real unit: 1
    // the host's DotField; its `reveal` opens from the centre
    property Item field: null
    // software rendering: no shader beats
    property bool software: false
    // the cheap film (still kanji and glosses, then the still lockup, no shader layers): the
    // host's word, lite mode (slow graphics, see Look.lite), or the window's own renderer once
    // it is known (a host may hand `software` over before the scene graph is up)
    readonly property bool _soft: intro.software || Look.lite || GraphicsInfo.api === GraphicsInfo.Software

    signal finished()

    // ───────────── the kanji row ─────────────

    readonly property var kanji: ["新", "紀", "元"]
    // the dictionary's split (Daijisen: 新紀元, 新しい時代の出発点): 新 "new" and the one word
    // 紀元 "era". Each gloss spans glyphs `from` to `to`
    readonly property var glosses: [
        { from: 0, to: 0, reading: "shin", meaning: "new", tag: "SHIN" },
        { from: 1, to: 2, reading: "kigen", meaning: "era", tag: "KIGEN" }
    ]
    // a CJK face with real ideographs; the Lithic sans has none
    readonly property string cjkFamily: {
        const installed = Qt.fontFamilies();
        const wanted = ["Noto Sans CJK JP", "Noto Sans JP", "Source Han Sans JP", "Noto Sans CJK SC"];
        for (let i = 0; i < wanted.length; i++) {
            if (installed.indexOf(wanted[i]) !== -1)
                return wanted[i];
        }
        return Lithic.font.sans;
    }
    // the glyphs' ink height: 22 % of the screen
    readonly property real glyphH: Math.round(Math.max(120, intro.height * 0.22))
    // the point size that gives that ink height, from the three glyphs' tight box at 100 px
    readonly property real glyphPx: rowMetrics.tightBoundingRect.height > 0
        ? Math.round(intro.glyphH * 100 / rowMetrics.tightBoundingRect.height) : intro.glyphH
    // each glyph's ink at that size, relative to its pen origin on the baseline
    readonly property var tights: [km0.tightBoundingRect, km1.tightBoundingRect, km2.tightBoundingRect]
    // each glyph's ink on the screen, its centre on the row's grid
    function inkOf(i) {
        const t = intro.tights[i];
        const cx = intro.glyphX(i);
        return Qt.rect(cx - t.width / 2, intro.rowY - t.height / 2, t.width, t.height);
    }
    // the ink of a gloss's glyphs together
    function spanOf(g) {
        const a = intro.inkOf(g.from);
        const b = intro.inkOf(g.to);
        const top = Math.min(a.y, b.y);
        return Qt.rect(a.x, top, b.x + b.width - a.x, Math.max(a.y + a.height, b.y + b.height) - top);
    }
    // 新 stands apart with room for its callout label; 紀 and 元 sit close, one word
    readonly property real gapShin: Math.round(Math.max(intro.glyphH * 0.62, 176 * intro.unit))
    readonly property real gapKigen: Math.round(intro.glyphH * 0.18)
    readonly property real rowW: 3 * intro.glyphH + intro.gapShin + intro.gapKigen
    function glyphX(i) {
        const left = Math.round((intro.width - intro.rowW) / 2);
        return left + Math.round(intro.glyphH / 2) + i * intro.glyphH
            + (i > 0 ? intro.gapShin : 0) + (i > 1 ? intro.gapKigen : 0);
    }
    // each glyph's square box, a little larger than its ink
    readonly property real box: Math.round(intro.glyphH * 1.14)
    readonly property real asciiCell: Math.max(5, Math.round(intro.glyphH / 36))
    readonly property real readingPx: Math.max(9, Math.round(11 * intro.unit))
    readonly property real meaningPx: Math.max(11, Math.round(15 * intro.unit))
    readonly property real linePx: Math.max(15, Math.round(22 * intro.unit))
    readonly property real ruleGap: Math.round(16 * intro.unit)
    readonly property real tick: Math.round(6 * intro.unit)
    readonly property real glossGap: Math.round(12 * intro.unit)
    readonly property real glossStep: Math.round(18 * intro.unit)
    readonly property real lineGap: Math.round(40 * intro.unit)
    // the whole block (row, brackets, glosses, line) centred on the screen
    readonly property real blockH: intro.glyphH + intro.ruleGap + intro.glossGap + intro.glossStep
        + Math.round(intro.meaningPx * 1.4) + intro.lineGap + Math.round(intro.linePx * 1.4)
    readonly property real rowY: Math.round((intro.height - intro.blockH) / 2 + intro.glyphH / 2)
    // the brackets' rule under the glyphs, then the readings and meanings under it
    readonly property real ruleY: intro.rowY + Math.round(intro.glyphH / 2) + intro.ruleGap
    readonly property real glossY: intro.ruleY + intro.glossGap
    readonly property real lineY: intro.glossY + intro.glossStep + Math.round(intro.meaningPx * 1.4) + intro.lineGap

    // ───────────── the lockup ─────────────

    // the mark at rest: at 1.86x it stands as tall as a kanji, so the match cut lands in place
    readonly property real markH: Math.round(intro.glyphH / 1.86)
    readonly property real markW: Math.round(intro.markH * 556 / 482)
    // the dot matrix: caps 42 % of the mark, on a whole-pixel pitch
    readonly property real dot: Math.max(3, Math.round(intro.markH * 0.42 / 6.86))
    readonly property real dotSize: Math.round(intro.dot * 0.72 * 10) / 10
    readonly property real wordW: 29 * intro.dot
    // the text's cap height matches the dot matrix's: 6.72 pitches
    readonly property real capPx: capMetrics.capHeight > 0
        ? Math.round(6.72 * intro.dot * 100 / capMetrics.capHeight) : Math.round(intro.dot * 9.6)
    readonly property real markGap: Math.round(intro.markH * 0.3)
    readonly property real wordSpace: Math.round(intro.capPx * 0.34)
    readonly property real nameSpace: Math.round(intro.capPx * 0.26)
    readonly property real lockW: intro.markW + intro.markGap + intro.wordW + intro.wordSpace
        + major.implicitWidth + intro.nameSpace + codename.implicitWidth
    readonly property real markX: Math.round((intro.width - intro.lockW) / 2)
    readonly property real markY: Math.round(intro.height / 2 - intro.markH / 2)
    readonly property real wordX: intro.markX + intro.markW + intro.markGap
    // the dot matrix's caps centred on the mark; every word of the lockup on its baseline
    readonly property real wordY: Math.round(intro.height / 2 - 3.5 * intro.dot)
    readonly property real baseY: intro.wordY + Math.round(6.86 * intro.dot)

    // the identity's arrival: 1.86 at the match cut -> 1 in place
    property real arrive: 1.86
    // the lockup's life: 1.008 -> 1.001
    property real creep: 1.008
    // the dive: 0 at rest, 1 at x20
    property real dive: 0
    // the mark's draw-on: 0 ASCII, 1 clean
    property real draw: 0
    // the opening: the centre dot and the ring sweeping out with the field
    property real pulse: 0
    property real ring: 0
    // the letters typed, on the film's own clock so they keep step with the other beats
    property real typing: 0
    readonly property int typed: Math.min(intro.word.length, Math.floor(intro.typing))
    // the cheap film's steps: each element fades in over one step (500 ms) at its own place in
    // the order (kanji 0 to 1, the glosses 2 and 2.5, the line 3.5); then the cross-fade
    property real liteStep: 99
    property real liteCross: 0
    function _liteFade(order) {
        return intro._soft ? Math.max(0, Math.min(1, intro.liteStep - order)) : 1;
    }
    property bool _done: false
    property int _grabs: 0

    // the wordmark, a 5 x 7 dot matrix, one string a row
    readonly property string word: "RYOKU"
    readonly property var glyphRows: ({
        "R": ["11110", "10001", "10001", "11110", "10100", "10010", "10001"],
        "Y": ["10001", "10001", "01010", "00100", "00100", "00100", "00100"],
        "O": ["01110", "10001", "10001", "10001", "10001", "10001", "01110"],
        "K": ["10001", "10010", "10100", "11000", "10100", "10010", "10001"],
        "U": ["10001", "10001", "10001", "10001", "10001", "10001", "01110"]
    })
    readonly property var dots: {
        const out = [];
        for (let l = 0; l < intro.word.length; l++) {
            const rows = intro.glyphRows[intro.word[l]];
            for (let y = 0; y < 7; y++) {
                for (let x = 0; x < 5; x++) {
                    if (rows[y][x] === "1")
                        out.push({ letter: l, col: l * 6 + x, row: y });
                }
            }
        }
        return out;
    }

    readonly property var curveEnter: [0.16, 1, 0.3, 1, 1, 1]
    readonly property var curveExit: [0.7, 0, 0.84, 0, 1, 1]
    readonly property var curveMove: [0.65, 0, 0.35, 1, 1, 1]

    function start() {
        intro._done = false;
        intro.forceActiveFocus();
        if (Lithic.reduceMotion) {
            intro._end();
            return;
        }
        intro.typing = 0;
        intro.liteStep = 0;
        intro.liteCross = 0;
        intro.draw = 0;
        intro.arrive = 1.86;
        intro.creep = 1.008;
        intro.dive = 0;
        if (intro.field)
            intro.field.reveal = 0;
        launcher.tries = 0;
        launcher.restart();
    }

    // the film chosen once the window knows its renderer: GraphicsInfo is Unknown until the
    // scene graph is up
    function _roll() {
        if (intro._soft) {
            intro._liteStart();
            return;
        }
        // each glyph and the mark drawn to an image at its lens's size, once they are in a
        // window and have been drawn: retried each frame until then
        intro._grabs = 0;
        grabber.tries = 0;
        grabber.restart();
        film.start();
    }

    Timer {
        id: launcher
        property int tries: 0
        interval: 16
        repeat: true
        onTriggered: {
            launcher.tries++;
            if (GraphicsInfo.api === GraphicsInfo.Unknown && launcher.tries < 60)
                return;
            launcher.stop();
            intro._roll();
        }
    }

    function skip() {
        if (intro._done)
            return;
        launcher.stop();
        film.stop();
        softwareFilm.stop();
        grabber.stop();
        intro._end();
    }

    function _end() {
        if (intro._done)
            return;
        intro._done = true;
        if (intro.field)
            intro.field.reveal = 1;
        intro.visible = false;
        intro.finished();
    }

    function _cell(i) {
        return glyphs.itemAt(i);
    }

    // the glyph at i: its lens resolves the ASCII; a gloss draws its bracket and decodes
    function _resolve(i) {
        const c = intro._cell(i);
        if (c)
            c.resolve();
    }
    function _gloss(i) {
        const g = glossItems.itemAt(i);
        if (g)
            g.play();
    }
    function _dissolve(i) {
        const c = intro._cell(i);
        if (c)
            c.dissolve();
    }

    // the keys come by start(); the host takes them back when the film ends. Escape skips;
    // every other key is held so it cannot navigate the scroll under the film
    Keys.onPressed: event => {
        event.accepted = true;
        if (event.key === Qt.Key_Escape)
            intro.skip();
    }

    TapHandler {
        onTapped: intro.skip()
    }

    TextMetrics {
        id: rowMetrics
        font.family: intro.cjkFamily
        font.weight: Font.Bold
        font.pixelSize: 100
        text: intro.kanji.join("")
    }
    TextMetrics {
        id: km0
        font.family: intro.cjkFamily
        font.weight: Font.Bold
        font.pixelSize: intro.glyphPx
        text: intro.kanji[0]
    }
    TextMetrics {
        id: km1
        font.family: intro.cjkFamily
        font.weight: Font.Bold
        font.pixelSize: intro.glyphPx
        text: intro.kanji[1]
    }
    TextMetrics {
        id: km2
        font.family: intro.cjkFamily
        font.weight: Font.Bold
        font.pixelSize: intro.glyphPx
        text: intro.kanji[2]
    }

    FontMetrics {
        id: capMetrics
        font.family: Lithic.font.sans
        font.weight: Font.Medium
        font.pixelSize: 100
    }

    Timer {
        id: grabber
        property int tries: 0
        interval: 16
        repeat: true
        onTriggered: {
            grabber.tries++;
            if (grabber.tries > 1) {
                for (let i = 0; i < glyphs.count; i++) {
                    const c = intro._cell(i);
                    if (c && !c.grabbed && !c.asked)
                        c.grab();
                }
                if (!markSource.grabbed && !markSource.asked)
                    markSource.grab();
            }
            if (intro._grabs >= glyphs.count + 1) {
                grabber.stop();
                return;
            }
            // two seconds without a window: the film goes on without the ASCII beats
            if (grabber.tries > 120)
                grabber.stop();
        }
    }

    // ───────────── the opening ─────────────

    Rectangle {
        id: seed
        readonly property real d: Math.max(4, Math.round(8 * intro.unit))
        x: Math.round(intro.width / 2 - seed.d / 2)
        y: Math.round(intro.height / 2 - seed.d / 2)
        width: seed.d
        height: seed.d
        radius: seed.d / 2
        color: Lithic.fg
        visible: intro.pulse > 0 && intro.pulse < 1 && !intro._soft
        opacity: intro.pulse < 0.2 ? intro.pulse / 0.2 : 1 - Math.max(0, (intro.pulse - 0.6) / 0.4)
        scale: 1 + 0.9 * Math.sin(Math.min(1, intro.pulse / 0.6) * Math.PI)
    }

    // the reveal's front: a ring sweeping out from the centre with the field
    Item {
        id: ringBox
        readonly property real reach: Math.sqrt(intro.width * intro.width + intro.height * intro.height)
        visible: intro.ring > 0 && intro.ring < 1 && !intro._soft
        anchors.centerIn: parent
        width: Math.max(1, ringBox.reach * intro.ring)
        height: width
        opacity: 1 - Math.pow(intro.ring, 3)

        Rectangle {
            anchors.fill: parent
            anchors.margins: -Math.round(6 * intro.unit)
            radius: width / 2
            color: "transparent"
            border.width: Math.round(12 * intro.unit)
            border.color: Lithic.alpha(Lithic.sel, 0.12)
        }
        Rectangle {
            anchors.fill: parent
            radius: width / 2
            color: "transparent"
            border.width: Math.max(1, Math.round(1.5 * intro.unit))
            border.color: Lithic.sel
        }
    }

    // ───────────── the chronicle: 新 紀 元 ─────────────

    Item {
        id: chronicle
        anchors.fill: parent
        opacity: intro._soft ? 1 - intro.liteCross : 1

        Repeater {
            id: glyphs
            model: 3

            Item {
                id: cell
                required property int index
                readonly property real cx: intro.glyphX(cell.index)
                opacity: intro._liteFade(cell.index * 0.5)
                property bool grabbed: false
                property bool asked: false
                // the ink's box in this cell, centred
                readonly property rect tight: intro.tights[cell.index]
                readonly property rect ink: intro.inkOf(cell.index)

                x: cell.cx - intro.box / 2
                y: intro.rowY - intro.box / 2
                width: intro.box
                height: intro.box

                function grab() {
                    const dpr = source.Screen.devicePixelRatio > 0 ? source.Screen.devicePixelRatio : 1;
                    if (source.Window.window === null || source.width <= 0)
                        return;
                    cell.asked = source.grabToImage(result => {
                        lens.source = result.url;
                        cell.grabbed = true;
                        intro._grabs++;
                    }, Qt.size(Math.round(intro.box * dpr), Math.round(intro.box * dpr)));
                }
                // slower than the Lens's own resolve, so each glyph can be watched settling
                function resolve() {
                    lens.mode = 2;
                    resolving.restart();
                }
                // the glyph turns to a dither at about the ASCII's brightness, then its grain
                // thins away
                function dissolve() {
                    lens.mode = 1;
                    lens.levels = Qt.vector3d(0, 2.4, 1);
                    thinning.restart();
                }

                NumberAnimation {
                    id: thinning
                    target: lens
                    property: "reveal"
                    to: 0
                    duration: 420
                    easing.type: Easing.InOutQuad
                }

                NumberAnimation {
                    id: resolving
                    target: lens
                    property: "reveal"
                    from: 0
                    to: 1
                    duration: 1100
                    easing.type: Easing.OutCubic
                }

                // the glyph as the lens's source, in the lens's ink: lens.frag reads tone toward
                // its ink, so an ink-coloured glyph lands on the dense characters. Covered by
                // ground until it is grabbed, then gone; software rendering shows it as it is
                Item {
                    id: source
                    width: intro.box
                    height: intro.box
                    visible: !cell.grabbed

                    Text {
                        id: glyph
                        text: intro.kanji[cell.index]
                        color: Lithic.fg
                        textFormat: Text.PlainText
                        font.family: intro.cjkFamily
                        font.weight: Font.Bold
                        font.pixelSize: intro.glyphPx
                        x: Math.round(intro.box / 2 - (cell.tight.x + cell.tight.width / 2))
                        y: Math.round(intro.box / 2 - glyph.baselineOffset - (cell.tight.y + cell.tight.height / 2))
                    }
                }
                Rectangle {
                    anchors.fill: source
                    visible: source.visible && !intro._soft
                    color: Lithic.ground
                }

                Lens {
                    id: lens
                    anchors.fill: parent
                    visible: !intro._soft
                    mode: 2
                    unit: intro.unit
                    cell: lens.mode === 2 ? intro.asciiCell : Math.max(2, Math.round(3 * intro.unit))
                    reveal: 0
                    lensRadius: 0
                    interactive: false
                }
            }
        }

        Scramble {
            id: line
            x: Math.round(intro.width / 2 - line.implicitWidth / 2)
            y: intro.lineY
            text: "Shinkigen: the start of a new era"
            autoPlay: false
            color: Lithic.fg
            accent: Lithic.sel
            font.pixelSize: intro.linePx
            lineHeight: Math.round(intro.linePx * 1.4)
            elide: Text.ElideNone
            opacity: intro._soft ? intro._liteFade(3.5) : 0
            Behavior on opacity {
                enabled: line.opacity > 0 && !intro._soft
                NumberAnimation { duration: 230; easing.type: Easing.BezierSpline; easing.bezierCurve: intro.curveExit }
            }
        }

        // the glosses, as the dictionary splits the word: a bracket under each word's glyphs
        // (紀 and 元 under one), its reading and meaning centred under the bracket, and one
        // callout a word, its label to the word's right, so no leader crosses a glyph
        Repeater {
            id: glossItems
            model: intro.glosses

            Item {
                id: gloss
                required property var modelData
                required property int index
                readonly property rect span: intro.spanOf(gloss.modelData)
                // the bracket's draw, from its centre out
                property real drawn: intro._soft ? 1 : 0
                opacity: intro._liteFade(2 + gloss.index * 0.5)

                anchors.fill: parent

                function play() {
                    opening.restart();
                }
                function quiet() {
                    opening.stop();
                    words.opacity = 0;
                }
                function lock() {
                    callout.active = true;
                    callout.lock();
                }
                function unlock() {
                    callout.active = false;
                }

                SequentialAnimation {
                    id: opening
                    NumberAnimation {
                        target: gloss
                        property: "drawn"
                        from: 0
                        to: 1
                        duration: 360
                        easing.type: Easing.BezierSpline
                        easing.bezierCurve: intro.curveMove
                    }
                    ScriptAction {
                        script: {
                            reading.opacity = 1;
                            reading.play();
                        }
                    }
                    PauseAnimation { duration: 90 }
                    ScriptAction {
                        script: {
                            meaning.opacity = 1;
                            meaning.play();
                        }
                    }
                }

                Item {
                    id: words
                    anchors.fill: parent
                    Behavior on opacity {
                        NumberAnimation { duration: 230; easing.type: Easing.BezierSpline; easing.bezierCurve: intro.curveExit }
                    }

                    // the bracket: a rule under the glyphs with a tick up at each end
                    Rectangle {
                        id: rule
                        visible: gloss.drawn > 0
                        x: Math.round(gloss.span.x + gloss.span.width * (1 - gloss.drawn) / 2)
                        y: intro.ruleY
                        width: Math.max(1, Math.round(gloss.span.width * gloss.drawn))
                        height: 1
                        color: Lithic.fg2
                    }
                    Rectangle {
                        visible: rule.visible
                        x: rule.x
                        y: intro.ruleY - intro.tick + 1
                        width: 1
                        height: intro.tick
                        color: Lithic.fg2
                    }
                    Rectangle {
                        visible: rule.visible
                        x: rule.x + rule.width - 1
                        y: intro.ruleY - intro.tick + 1
                        width: 1
                        height: intro.tick
                        color: Lithic.fg2
                    }

                    Scramble {
                        id: reading
                        x: Math.round(gloss.span.x + gloss.span.width / 2 - reading.implicitWidth / 2)
                        y: intro.glossY
                        text: gloss.modelData.reading
                        autoPlay: false
                        mono: true
                        color: Lithic.fg3
                        accent: Lithic.sel
                        font.pixelSize: intro.readingPx
                        lineHeight: Math.round(intro.readingPx * 1.4)
                        elide: Text.ElideNone
                        opacity: intro._soft ? 1 : 0
                    }
                    Scramble {
                        id: meaning
                        x: Math.round(gloss.span.x + gloss.span.width / 2 - meaning.implicitWidth / 2)
                        y: reading.y + intro.glossStep
                        text: gloss.modelData.meaning
                        autoPlay: false
                        color: Lithic.fg2
                        accent: Lithic.sel
                        font.pixelSize: intro.meaningPx
                        lineHeight: Math.round(intro.meaningPx * 1.4)
                        elide: Text.ElideNone
                        opacity: intro._soft ? 1 : 0
                    }
                }

                Callouts {
                    id: callout
                    anchors.fill: parent
                    visible: !intro._soft
                    unit: intro.unit
                    ambient: !Lithic.reduceMotion
                    area: gloss.span
                    side: "right"
                    column: Math.round(gloss.span.x + gloss.span.width + 32 * intro.unit)
                    active: false
                    blobs: [{ x: 0, y: 0, w: 1, h: 1, tag: gloss.modelData.tag }]
                }
            }
        }
    }

    // ───────────── the lockup: 力 RYOKU 2 Hyperion ─────────────

    Item {
        id: lockup
        anchors.fill: parent
        visible: !intro._soft || intro.liteCross > 0
        opacity: intro._soft ? intro.liteCross : 1

        // the match cut: at arrive 1.86 the mark stands where 紀 stood, at its size
        readonly property real mcx: intro.markX + intro.markW / 2
        readonly property real mcy: intro.markY + intro.markH / 2
        readonly property real travel: (intro.arrive - 1) / 0.86
        transform: [
            Scale {
                origin.x: lockup.mcx
                origin.y: lockup.mcy
                // the dive is log-space: equal steps of dive multiply the scale equally
                xScale: intro.arrive * intro.creep * Math.pow(20, intro.dive)
                yScale: xScale
            },
            Translate {
                x: (intro.glyphX(1) - lockup.mcx) * lockup.travel
                y: (intro.rowY - lockup.mcy) * lockup.travel
            }
        ]

        Item {
            id: markBox
            x: intro.markX
            y: intro.markY
            width: intro.markW
            height: intro.markH

            // the mark as the lens's source, at the lens's exact size and place, grabbed once,
            // in the lens's ink. Covered by ground until the grab, then gone
            RyokuMark {
                id: markSource
                property bool grabbed: false
                property bool asked: false
                width: intro.markW
                height: intro.markH
                visible: !markSource.grabbed && !intro._soft
                ink: Lithic.fg
                accent: Lithic.sel

                function grab() {
                    if (markSource.Window.window === null || markSource.width <= 0)
                        return;
                    // at the match cut's scale, so the ASCII samples the mark at full detail
                    const dpr = markSource.Screen.devicePixelRatio > 0 ? markSource.Screen.devicePixelRatio : 1;
                    markSource.asked = markSource.grabToImage(result => {
                        markLens.source = result.url;
                        markSource.grabbed = true;
                        intro._grabs++;
                    }, Qt.size(Math.round(intro.markW * dpr * 1.86), Math.round(intro.markH * dpr * 1.86)));
                }
            }
            Rectangle {
                anchors.fill: markSource
                visible: markSource.visible
                color: Lithic.ground
            }

            // the draw-on: two squares turned 45 degrees. In one, a clipped strip widening
            // across the box carries the clean mark turned back upright; in the other, the rest
            // of the box carries the ASCII lens, so the front wipes one into the other. Both
            // stay inside the mark's box, gold front included
            Item {
                id: wipeBox
                width: markBox.width
                height: markBox.height
                clip: intro.draw > 0 && intro.draw < 1

                Item {
                    id: lensWiper
                    readonly property real d: Math.ceil(Math.sqrt(intro.markW * intro.markW + intro.markH * intro.markH)) + 4
                    x: (markBox.width - lensWiper.d) / 2
                    y: (markBox.height - lensWiper.d) / 2
                    width: lensWiper.d
                    height: lensWiper.d
                    rotation: 45
                    transformOrigin: Item.Center
                    visible: !intro._soft && intro.draw < 1

                    Item {
                        id: lensStrip
                        x: lensWiper.d * intro.draw
                        width: lensWiper.d * (1 - intro.draw)
                        height: lensWiper.d
                        clip: intro.draw > 0

                        Lens {
                            id: markLens
                            x: (lensWiper.d - intro.markW) / 2 - lensStrip.x
                            y: (lensWiper.d - intro.markH) / 2
                            width: intro.markW
                            height: intro.markH
                            rotation: -45
                            transformOrigin: Item.Center
                            mode: 2
                            unit: intro.unit
                            // the kanji's grain once the camera's 1.86x is applied
                            cell: Math.max(3, intro.asciiCell / 1.86)
                            reveal: 0
                            lensRadius: 0
                            interactive: false
                        }
                    }
                }

                Item {
                    id: wiper
                    readonly property real d: lensWiper.d
                    x: lensWiper.x
                    y: lensWiper.y
                    width: wiper.d
                    height: wiper.d
                    rotation: 45
                    transformOrigin: Item.Center

                    Item {
                        id: strip
                        width: wiper.d * intro.draw
                        height: wiper.d
                        clip: true

                        RyokuMark {
                            x: (wiper.d - intro.markW) / 2
                            y: (wiper.d - intro.markH) / 2
                            width: intro.markW
                            height: intro.markH
                            rotation: -45
                            transformOrigin: Item.Center
                            ink: Lithic.fg
                            accent: Lithic.sel
                        }
                    }

                    Rectangle {
                        visible: intro.draw > 0 && intro.draw < 1
                        x: strip.width
                        width: Math.max(1, 1.5 * intro.unit)
                        height: wiper.d
                        color: Lithic.gold
                    }
                }
            }
        }

        // the strokes of 力, labelled to the left so no leader crosses the mark
        Callouts {
            id: markCallouts
            anchors.fill: parent
            visible: !intro._soft
            unit: intro.unit
            ambient: !Lithic.reduceMotion
            area: Qt.rect(intro.markX, intro.markY, intro.markW, intro.markH)
            side: "left"
            column: Math.round(intro.markX - 40 * intro.unit)
            active: false
            blobs: [
                { x: 0.45, y: 0.0, w: 0.2, h: 0.19, tag: "TOP" },
                { x: 0.26, y: 0.2, w: 0.65, h: 0.12, tag: "BAR" },
                { x: 0.02, y: 0.62, w: 0.28, h: 0.36, tag: "SWEEP" }
            ]
        }

        // RYOKU, typed in as a dot matrix
        Item {
            id: wordmark
            x: intro.wordX
            y: intro.wordY
            width: intro.wordW
            height: 7 * intro.dot

            Repeater {
                model: intro.dots

                Rectangle {
                    id: dotItem
                    required property var modelData
                    readonly property bool on: dotItem.modelData.letter < intro.typed
                    // the newest letter lands in accent while the word still types
                    readonly property bool fresh: dotItem.modelData.letter === intro.typed - 1
                        && intro.typed < intro.word.length
                    x: dotItem.modelData.col * intro.dot + (intro.dot - intro.dotSize) / 2
                    y: dotItem.modelData.row * intro.dot + (intro.dot - intro.dotSize) / 2
                    width: intro.dotSize
                    height: intro.dotSize
                    radius: intro.dotSize / 2
                    color: dotItem.fresh ? Lithic.sel : Lithic.fg
                    opacity: dotItem.on ? 1 : 0
                    scale: dotItem.on ? 1 : 0.3
                    Behavior on scale {
                        enabled: !intro._soft
                        NumberAnimation { duration: 160; easing.type: Easing.BezierSpline; easing.bezierCurve: intro.curveEnter }
                    }
                }
            }
        }

        // the baseline of a line of the lockup's type, to set the words on the dots' baseline
        Label {
            id: capRef
            visible: false
            text: "H"
            font.family: Lithic.font.sans
            font.weight: Font.Medium
            font.pixelSize: intro.capPx
            lineHeight: Math.round(intro.capPx * 1.25)
        }

        Scramble {
            id: major
            x: intro.wordX + intro.wordW + intro.wordSpace
            y: intro.baseY - capRef.baselineOffset
            text: Look.major
            autoPlay: false
            color: Lithic.fg
            accent: Lithic.sel
            numeric: true
            font.family: Lithic.font.sans
            font.weight: Font.Medium
            font.pixelSize: intro.capPx
            lineHeight: Math.round(intro.capPx * 1.25)
            elide: Text.ElideNone
            opacity: 0
        }

        Scramble {
            id: codename
            x: major.x + major.implicitWidth + intro.nameSpace
            y: major.y
            text: Look.codename
            autoPlay: false
            color: Lithic.fg2
            accent: Lithic.sel
            font.family: Lithic.font.sans
            font.weight: Font.Medium
            font.pixelSize: intro.capPx
            lineHeight: Math.round(intro.capPx * 1.25)
            elide: Text.ElideNone
            opacity: 0
        }

        Scramble {
            id: subtitle
            x: intro.wordX
            y: intro.baseY + Math.round(18 * intro.unit)
            text: "the Shinkigen installer"
            autoPlay: false
            color: Lithic.fg3
            accent: Lithic.sel
            font.pixelSize: Math.max(10, Math.round(12 * intro.unit))
            lineHeight: Math.round(Math.max(10, 12 * intro.unit) * 1.4)
            elide: Text.ElideNone
            opacity: 0
        }
    }

    // ───────────── the film ─────────────

    ParallelAnimation {
        id: film

        // 0-1100: the seed pulses, the ring sweeps out with the field
        NumberAnimation {
            target: intro
            property: "pulse"
            from: 0
            to: 1
            duration: 1100
        }
        SequentialAnimation {
            PauseAnimation { duration: 250 }
            ParallelAnimation {
                NumberAnimation {
                    target: intro.field
                    property: "reveal"
                    from: 0
                    to: 1
                    duration: 900
                    easing.type: Easing.BezierSpline
                    easing.bezierCurve: intro.curveEnter
                }
                NumberAnimation {
                    target: intro
                    property: "ring"
                    from: 0
                    to: 1
                    duration: 900
                    easing.type: Easing.BezierSpline
                    easing.bezierCurve: intro.curveEnter
                }
            }
        }

        // 1000-3300: the kanji resolve, 600 ms apart, each over 1.1 s
        SequentialAnimation {
            PauseAnimation { duration: 1000 }
            ScriptAction { script: intro._resolve(0) }
            PauseAnimation { duration: 600 }
            ScriptAction { script: intro._resolve(1) }
            PauseAnimation { duration: 600 }
            ScriptAction { script: intro._resolve(2) }
        }
        // 2300: shin / new under 新; 3400: kigen / era under 紀元. Both hold to 8600
        SequentialAnimation {
            PauseAnimation { duration: 2300 }
            ScriptAction { script: intro._gloss(0) }
            PauseAnimation { duration: 1100 }
            ScriptAction { script: intro._gloss(1) }
        }

        // 5000: the line, read for about 3 s
        SequentialAnimation {
            PauseAnimation { duration: 5000 }
            ScriptAction {
                script: {
                    line.opacity = 1;
                    line.play();
                }
            }
        }

        // 6000: the callouts lock on the two words, 60 ms apart
        SequentialAnimation {
            PauseAnimation { duration: 6000 }
            ScriptAction { script: intro._lockWord(0) }
            PauseAnimation { duration: 60 }
            ScriptAction { script: intro._lockWord(1) }
        }

        // 8600-9800: the words leave, the row dissolves edges first, 力 resolves where 紀 stood
        SequentialAnimation {
            PauseAnimation { duration: 8600 }
            ScriptAction {
                script: {
                    line.opacity = 0;
                    for (let i = 0; i < glossItems.count; i++) {
                        const g = glossItems.itemAt(i);
                        if (g) {
                            g.unlock();
                            g.quiet();
                        }
                    }
                    intro._dissolve(0);
                    intro._dissolve(2);
                }
            }
            PauseAnimation { duration: 200 }
            ScriptAction { script: intro._dissolve(1) }
            PauseAnimation { duration: 150 }
            NumberAnimation {
                target: markLens
                property: "reveal"
                from: 0
                to: 1
                duration: 900
                easing.type: Easing.OutCubic
            }
            ScriptAction { script: chronicle.visible = false }
        }

        // 10300-10900: the gold front wipes the ASCII into the clean mark; 10750-11450 it arrives
        SequentialAnimation {
            PauseAnimation { duration: 10300 }
            NumberAnimation {
                target: intro
                property: "draw"
                from: 0
                to: 1
                duration: 600
                easing.type: Easing.BezierSpline
                easing.bezierCurve: intro.curveMove
            }
        }
        SequentialAnimation {
            PauseAnimation { duration: 10750 }
            NumberAnimation {
                target: intro
                property: "arrive"
                from: 1.86
                to: 1
                duration: 700
                easing.type: Easing.BezierSpline
                easing.bezierCurve: intro.curveEnter
            }
        }

        // 11100-12600: RYOKU types as the mark settles, the version and the codename decode
        SequentialAnimation {
            PauseAnimation { duration: 11100 }
            // a letter every 100 ms, the first at once
            NumberAnimation {
                target: intro
                property: "typing"
                from: 0.999
                to: intro.word.length
                duration: 400
            }
            PauseAnimation { duration: 120 }
            ScriptAction {
                script: {
                    major.opacity = 1;
                    major.play();
                }
            }
            PauseAnimation { duration: 60 }
            ScriptAction {
                script: {
                    codename.opacity = 1;
                    codename.play();
                }
            }
            PauseAnimation { duration: 180 }
            ScriptAction {
                script: {
                    subtitle.opacity = 1;
                    subtitle.play();
                }
            }
            PauseAnimation { duration: 840 }
            ScriptAction {
                script: {
                    markCallouts.active = true;
                    markCallouts.lock();
                }
            }
        }

        // 12600-15600: the lockup holds about 3 s, alive; 15600-16300 the dive, cut at full speed
        SequentialAnimation {
            PauseAnimation { duration: 12600 }
            NumberAnimation {
                target: intro
                property: "creep"
                from: 1.008
                to: 1.001
                duration: 3000
                easing.type: Easing.OutCubic
            }
            ScriptAction { script: markCallouts.active = false }
            NumberAnimation {
                target: intro
                property: "dive"
                from: 0
                to: 1
                duration: 700
                easing.type: Easing.InCubic
            }
            ScriptAction { script: intro._end() }
        }
    }

    function _lockWord(i) {
        const g = glossItems.itemAt(i);
        if (g)
            g.lock();
    }

    // the cheap film: opacity only. The kanji, the glosses and the line fade in (2.25 s) and
    // hold to 6 s, the row cross-fades into the still lockup (700 ms), which holds about 4 s
    function _liteStart() {
        chronicle.visible = true;
        if (intro.field)
            intro.field.reveal = 1;
        intro.arrive = 1;
        intro.creep = 1;
        intro.draw = 1;
        intro.typing = intro.word.length;
        major.opacity = 1;
        codename.opacity = 1;
        subtitle.opacity = 1;
        intro.liteStep = 0;
        intro.liteCross = 0;
        softwareFilm.began = Date.now();
        softwareFilm.start();
    }

    // on a coarse clock, not an animation: about 15 steps a second while something fades and
    // no new frame while it holds (an animation repaints the whole window every frame, which
    // is what costs on a software renderer)
    Timer {
        id: softwareFilm
        property real began: 0
        interval: 66
        repeat: true
        onTriggered: {
            const t = Date.now() - softwareFilm.began;
            const step = Math.min(4.5, t / 500);
            if (step !== intro.liteStep)
                intro.liteStep = step;
            const cross = Math.max(0, Math.min(1, (t - 6000) / 700));
            if (cross !== intro.liteCross)
                intro.liteCross = cross;
            if (cross >= 1 && chronicle.visible)
                chronicle.visible = false;
            if (t >= 10700) {
                softwareFilm.stop();
                intro._end();
            }
        }
    }
}
