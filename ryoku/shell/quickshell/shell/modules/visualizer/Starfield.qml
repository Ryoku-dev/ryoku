pragma ComponentBehavior: Bound
import QtQuick
import "lib/stars.js" as StarsMath

// A full-screen night sky rendered in one GPU ShaderEffect pass: still stars
// that breathe with the music, a faint constellation drawn one at a time, a
// slow drift and the occasional shooting star. Transparent by design so the
// user's wallpaper shows through. Rests on silence once active fades settle,
// and stops outright when the screen is dark, the PC is idle, or reduced
// motion is enabled.
Item {
    id: root

    property var levels: []
    property real energy: 0
    property real fade: 1
    property real phase: 0
    property bool demo: false
    property bool musicActive: false
    property bool dark: false
    property bool frozen: false
    property int fps: 30
    property bool active: true
    property bool reduceMotion: false
    property real bloom: 0.65
    // Steady luminance of the sky at rest (0..2).
    property real brightness: 1.0
    // How prominently the stars flash and lift with the music (0..2.5).
    property real glow: 1.35
    // "random" for gently wandering shapes, "signs" for the zodiac + Ryoku set.
    property string constellations: "random"
    property real drift: 0.6
    property real shooting: 0.6
    // Multiplier over the default star count (0.2..2.5).
    property real density: 1.0
    property bool haze: false
    property color starColor: "#e8f0ff"
    property color accentColor: "#a7c080"

    readonly property real music: {
        var e = Math.max(0, Math.min(1, root.energy));
        var lv = root.levels;
        if (lv && lv.length > 0) {
            var n = Math.min(lv.length, 32);
            var s = 0;
            for (var i = 0; i < n; i++)
                s += (lv[i] || 0);
            e = Math.max(e, s / Math.max(1, n));
        }
        return Math.max(0, Math.min(1, e));
    }

    // Brightness scales the whole sky (stars, constellation and haze together).
    // At rest the sky holds a calm faint starfield and lifts with the music.
    readonly property real restFade: root.musicActive || root.demo ? root.fade : 0
    readonly property real veil: StarsMath.skyVeil(root.restFade, root.brightness)

    property var constellation: ({ nodes: [], lines: [], alpha: 0, life: 0, ttl: 0, fading: false, box: { minX: 0, minY: 0, maxX: 0, maxY: 0 } })
    property var shower: []
    property real t: 0
    property real nextIn: 2.0
    property real nextShoot: 2.5
    property int lastSign: -1
    property real rng: 0.4317

    // Packed GPU uniforms for the active constellation and shooting stars.
    property vector4d cBoxVec: Qt.vector4d(0, 0, 0, 0)
    property int cNodeCount: 0
    property int cLineCount: 0
    property real cAlphaVal: 0
    property vector4d cn0: Qt.vector4d(0, 0, 0, 0)
    property vector4d cn1: Qt.vector4d(0, 0, 0, 0)
    property vector4d cn2: Qt.vector4d(0, 0, 0, 0)
    property vector4d cn3: Qt.vector4d(0, 0, 0, 0)
    property vector4d cn4: Qt.vector4d(0, 0, 0, 0)
    property vector4d cn5: Qt.vector4d(0, 0, 0, 0)
    property vector4d cn6: Qt.vector4d(0, 0, 0, 0)
    property vector4d cn7: Qt.vector4d(0, 0, 0, 0)
    property vector4d cn8: Qt.vector4d(0, 0, 0, 0)
    property vector4d cn9: Qt.vector4d(0, 0, 0, 0)
    property vector4d cn10: Qt.vector4d(0, 0, 0, 0)
    property vector4d cn11: Qt.vector4d(0, 0, 0, 0)
    property vector4d cn12: Qt.vector4d(0, 0, 0, 0)
    property vector4d cl0: Qt.vector4d(0, 0, 0, 0)
    property vector4d cl1: Qt.vector4d(0, 0, 0, 0)
    property vector4d cl2: Qt.vector4d(0, 0, 0, 0)
    property vector4d cl3: Qt.vector4d(0, 0, 0, 0)
    property vector4d cl4: Qt.vector4d(0, 0, 0, 0)
    property vector4d cl5: Qt.vector4d(0, 0, 0, 0)
    property vector4d cl6: Qt.vector4d(0, 0, 0, 0)
    property vector4d cl7: Qt.vector4d(0, 0, 0, 0)
    property vector4d cl8: Qt.vector4d(0, 0, 0, 0)
    property vector4d cl9: Qt.vector4d(0, 0, 0, 0)
    property vector4d cl10: Qt.vector4d(0, 0, 0, 0)
    property vector4d cl11: Qt.vector4d(0, 0, 0, 0)
    property int mCountVal: 0
    property vector4d ms0: Qt.vector4d(0, 0, 0, 0)
    property vector4d ms1: Qt.vector4d(0, 0, 0, 0)
    property vector4d ms2: Qt.vector4d(0, 0, 0, 0)
    property vector4d ms3: Qt.vector4d(0, 0, 0, 0)
    property vector4d ms4: Qt.vector4d(0, 0, 0, 0)
    property vector4d mAlphaAVal: Qt.vector4d(0, 0, 0, 0)
    property vector4d mAlphaBVal: Qt.vector4d(0, 0, 0, 0)

    readonly property bool hasTransient: root.cAlphaVal > 0.008 || root.shower.length > 0
    readonly property bool animating: StarsMath.shouldAnimate(
        root.visible, root.active, root.dark, root.frozen, root.reduceMotion,
        root.demo, root.musicActive, root.hasTransient)

    function nextRand() {
        root.rng = (root.rng * 16807.0) % 2147483647.0;
        return root.rng / 2147483647.0;
    }

    function bandSlot(base) {
        var lv = root.levels;
        if (!lv || lv.length === 0 || (!root.musicActive && !root.demo))
            return Qt.vector4d(0, 0, 0, 0);
        var n = lv.length;
        var out = [0, 0, 0, 0];
        for (var i = 0; i < 4; i++) {
            var idx = Math.min(n - 1, Math.floor((base + i) * n / 16));
            out[i] = Math.max(0, Math.min(1, lv[idx] || 0));
        }
        return Qt.vector4d(out[0], out[1], out[2], out[3]);
    }

    function uploadConstellation(c) {
        var nodes = c.nodes || [];
        var lines = c.lines || [];
        var nLen = Math.min(StarsMath.MAX_NODES, nodes.length);
        var lLen = Math.min(StarsMath.MAX_LINES, lines.length);
        root.cNodeCount = nLen;
        root.cLineCount = lLen;
        root.cBoxVec = c.box
            ? Qt.vector4d(c.box.minX, c.box.minY, c.box.maxX, c.box.maxY)
            : Qt.vector4d(0, 0, 0, 0);
        var z = Qt.vector4d(0, 0, 0, 0);
        for (var i = 0; i < StarsMath.MAX_NODES; i++)
            root["cn" + i] = i < nLen ? Qt.vector4d(nodes[i].x, nodes[i].y, nodes[i].r || 1.2, 0) : z;
        for (var j = 0; j < StarsMath.MAX_LINES; j++) {
            if (j < lLen) {
                var la = nodes[lines[j][0]];
                var lb = nodes[lines[j][1]];
                root["cl" + j] = (la && lb) ? Qt.vector4d(la.x, la.y, lb.x, lb.y) : z;
            } else {
                root["cl" + j] = z;
            }
        }
    }

    function clearTransients() {
        root.constellation = { nodes: [], lines: [], alpha: 0, life: 0, ttl: 0, fading: false, box: { minX: 0, minY: 0, maxX: 0, maxY: 0 } };
        root.cAlphaVal = 0;
        root.cNodeCount = 0;
        root.cLineCount = 0;
        root.cBoxVec = Qt.vector4d(0, 0, 0, 0);
        root.shower = [];
        root.mCountVal = 0;
        root.mAlphaAVal = Qt.vector4d(0, 0, 0, 0);
        root.mAlphaBVal = Qt.vector4d(0, 0, 0, 0);
    }

    function uploadMeteors(alive, w, h) {
        var n = Math.min(StarsMath.MAX_METEORS, alive.length);
        var minWH = Math.min(w, h);
        var alphas = [0, 0, 0, 0, 0];
        var z = Qt.vector4d(0, 0, 0, 0);
        for (var i = 0; i < StarsMath.MAX_METEORS; i++) {
            if (i < n) {
                var m = alive[i];
                var progress = m.life / m.ttl;
                var fade = Math.sin(Math.PI * Math.min(1, Math.max(0, progress)));
                alphas[i] = Math.min(1, fade * (0.65 + root.music * 0.35) * root.veil);
                var mag = Math.sqrt(m.vx * m.vx + m.vy * m.vy) || 1;
                var tailX = m.x - (m.vx / mag) * m.len * minWH;
                var tailY = m.y - (m.vy / mag) * m.len * minWH;
                root["ms" + i] = Qt.vector4d(m.x / w, m.y / h, tailX / w, tailY / h);
            } else {
                root["ms" + i] = z;
            }
        }
        root.mCountVal = n;
        root.mAlphaAVal = Qt.vector4d(alphas[0], alphas[1], alphas[2], alphas[3]);
        root.mAlphaBVal = Qt.vector4d(alphas[4], 0, 0, 0);
    }

    function pickConstellation() {
        var w = Math.max(1, root.width);
        var h = Math.max(1, root.height);
        if (root.constellations === "signs") {
            var cat = StarsMath.SIGNS;
            var idx = Math.floor(root.nextRand() * cat.length);
            if (idx === root.lastSign)
                idx = (idx + 1) % cat.length;
            root.lastSign = idx;
            var placed = StarsMath.placeSign(cat[idx], w, h, root.nextRand(), root.nextRand());
            root.constellation = {
                name: placed.name,
                nodes: placed.nodes,
                lines: placed.lines,
                box: placed.box,
                alpha: 0,
                life: 0,
                ttl: 10 + root.nextRand() * 7,
                fading: false
            };
            root.uploadConstellation(root.constellation);
            return;
        }
        var chain = StarsMath.randomChain(3 + Math.floor(root.nextRand() * 3), function () { return root.nextRand(); });
        root.constellation = {
            nodes: chain.nodes,
            lines: chain.lines,
            box: StarsMath.computeBox(chain.nodes, w, h),
            alpha: 0,
            life: 0,
            ttl: 9 + root.nextRand() * 8,
            fading: false
        };
        root.uploadConstellation(root.constellation);
    }

    function spawnShooting() {
        var w = Math.max(1, root.width);
        var h = Math.max(1, root.height);
        var angle = root.nextRand() * Math.PI * 2;
        var speed = Math.min(w, h) * (0.45 + root.nextRand() * 0.35);
        return {
            x: root.nextRand() * w,
            y: root.nextRand() * h,
            vx: Math.cos(angle) * speed,
            vy: Math.sin(angle) * speed,
            life: 0,
            ttl: 1.1 + root.nextRand() * 0.5,
            len: 0.12 + root.nextRand() * 0.1
        };
    }

    function step(dt) {
        root.t += dt;
        var allowSpawn = root.demo || (!root.frozen && root.musicActive);

        var c = root.constellation;
        var pts = c.nodes || [];
        if (pts.length < 3) {
            if (allowSpawn) {
                root.nextIn -= dt;
                if (root.nextIn <= 0) {
                    root.pickConstellation();
                    root.nextIn = 7 + root.nextRand() * 9;
                }
            }
        } else {
            c.life += dt;
            if (!allowSpawn || (!c.fading && c.life > c.ttl))
                c.fading = true;
            var goal = c.fading ? 0 : 1;
            var rate = allowSpawn ? 0.45 : 1.4;
            c.alpha += (goal - c.alpha) * Math.min(1, dt * rate);
            root.cAlphaVal = c.alpha;
            if (c.fading && c.alpha < 0.01) {
                root.constellation = { nodes: [], lines: [], alpha: 0, life: 0, ttl: 0, fading: false, box: { minX: 0, minY: 0, maxX: 0, maxY: 0 } };
                root.cAlphaVal = 0;
                root.cNodeCount = 0;
                root.cLineCount = 0;
                root.nextIn = 5 + root.nextRand() * 9;
            }
        }

        var sh = root.shower.slice();
        var sRate = Math.max(0, Math.min(1, root.shooting));
        var target = allowSpawn ? StarsMath.shootingTarget(sRate) : 0;
        if (target > 0 && sh.length < target) {
            root.nextShoot -= dt;
            if (root.nextShoot <= 0) {
                sh.push(root.spawnShooting());
                root.nextShoot = 0.08 + (1 - sRate) * (1 - sRate) * (1.5 + root.nextRand() * 1.5);
            }
        }
        var alive = [];
        var w = Math.max(1, root.width);
        var h = Math.max(1, root.height);
        for (var q = 0; q < sh.length; q++) {
            var m = sh[q];
            m.life += dt;
            m.x += m.vx * dt;
            m.y += m.vy * dt;
            if (m.life < m.ttl && m.x > -w * 0.25 && m.x < w * 1.25
                && m.y > -h * 0.25 && m.y < h * 1.25)
                alive.push(m);
        }
        root.shower = alive;
        if (alive.length > 0 || root.mCountVal > 0)
            root.uploadMeteors(alive, w, h);
    }

    Timer {
        id: ticker
        interval: Math.max(16, Math.round(1000 / Math.min(60, Math.max(20, root.fps))))
        running: root.animating
        repeat: true
        property real last: 0
        onRunningChanged: if (!ticker.running) ticker.last = 0
        onTriggered: {
            var now = Date.now();
            var raw = ticker.last > 0 ? (now - ticker.last) / 1000 : ticker.interval / 1000;
            ticker.last = now;
            root.step(Math.min(0.05, raw));
        }
    }

    onDarkChanged: if (root.dark) root.clearTransients()
    onFrozenChanged: if (root.frozen && !root.demo) root.clearTransients()
    onReduceMotionChanged: if (root.reduceMotion) root.clearTransients()
    onConstellationsChanged: {
        root.constellation = { nodes: [], lines: [], alpha: 0, life: 0, ttl: 0, fading: false, box: { minX: 0, minY: 0, maxX: 0, maxY: 0 } };
        root.cAlphaVal = 0;
        root.cNodeCount = 0;
        root.cLineCount = 0;
    }

    ShaderEffect {
        id: fx
        anchors.fill: parent
        visible: root.active && !root.dark && width > 1 && height > 1
        blending: true
        fragmentShader: Qt.resolvedUrl("shaders/stars.frag.qsb")

        property vector2d resolution: Qt.vector2d(width, height)
        property vector4d paramsA: Qt.vector4d(root.t, root.veil, root.musicActive || root.demo ? root.music : 0, root.glow)
        property vector4d paramsB: Qt.vector4d(root.bloom, root.density, root.drift, root.haze ? 1 : 0)
        property vector4d paramsC: Qt.vector4d(root.cAlphaVal, root.cNodeCount, root.cLineCount, root.mCountVal)
        property vector4d cBox: root.cBoxVec
        property vector4d starColor: Qt.vector4d(root.starColor.r, root.starColor.g, root.starColor.b, 1)
        property vector4d accentColor: Qt.vector4d(root.accentColor.r, root.accentColor.g, root.accentColor.b, 1)
        property vector4d bandsA: root.bandSlot(0)
        property vector4d bandsB: root.bandSlot(4)
        property vector4d bandsC: root.bandSlot(8)
        property vector4d bandsD: root.bandSlot(12)
        property vector4d n0: root.cn0
        property vector4d n1: root.cn1
        property vector4d n2: root.cn2
        property vector4d n3: root.cn3
        property vector4d n4: root.cn4
        property vector4d n5: root.cn5
        property vector4d n6: root.cn6
        property vector4d n7: root.cn7
        property vector4d n8: root.cn8
        property vector4d n9: root.cn9
        property vector4d n10: root.cn10
        property vector4d n11: root.cn11
        property vector4d n12: root.cn12
        property vector4d l0: root.cl0
        property vector4d l1: root.cl1
        property vector4d l2: root.cl2
        property vector4d l3: root.cl3
        property vector4d l4: root.cl4
        property vector4d l5: root.cl5
        property vector4d l6: root.cl6
        property vector4d l7: root.cl7
        property vector4d l8: root.cl8
        property vector4d l9: root.cl9
        property vector4d l10: root.cl10
        property vector4d l11: root.cl11
        property vector4d m0: root.ms0
        property vector4d m1: root.ms1
        property vector4d m2: root.ms2
        property vector4d m3: root.ms3
        property vector4d m4: root.ms4
        property vector4d mAlphaA: root.mAlphaAVal
        property vector4d mAlphaB: root.mAlphaBVal
    }
}
