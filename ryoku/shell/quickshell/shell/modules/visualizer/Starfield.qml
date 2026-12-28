pragma ComponentBehavior: Bound
import QtQuick

// A full-screen night sky: still stars that breathe with the music, a faint
// constellation drawn one at a time, a slow drift and the occasional shooting
// star. Geometry only; the shared Motion hands it eased bands, energy and fade,
// and VisualizerView hands it a wallpaper-lit palette and the sky's rect, so the
// sky follows the same colour and audio policy as every other look. Transparent
// by design: the user's wallpaper is the sky. One Canvas pass at a gentle
// cadence keeps a 4K desktop light.
Item {
    id: root

    property var levels: []
    property real energy: 0
    property real fade: 1
    property real phase: 0
    property bool demo: false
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
    // Multiplier over the screen-area star count (1 = default).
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
    // The sky never goes completely dark between songs: at rest it holds a faint
    // field of stars, and the music lifts them toward full brightness.
    readonly property real veil: (0.35 + 0.65 * Math.max(0, Math.min(1, root.fade)))
        * Math.max(0, root.brightness)

    // Real zodiac asterisms plus the Ryoku 力 mark, in a unit box. Coordinates
    // follow the recognizable stick-figure of each sign rather than star charts.
    readonly property var signs: [
        { name: "Aries", nodes: [
            [0.50,0.68,1.4],[0.42,0.52],[0.30,0.42],[0.18,0.30],[0.10,0.14,1.2],
            [0.58,0.52],[0.70,0.42],[0.82,0.30],[0.90,0.14,1.2]
          ], lines: [[0,1],[1,2],[2,3],[3,4],[0,5],[5,6],[6,7],[7,8]] },
        { name: "Taurus", nodes: [
            [0.08,0.12,1.2],[0.28,0.34],[0.50,0.28,1.5],[0.72,0.34],[0.92,0.12,1.2],
            [0.50,0.52],[0.38,0.62],[0.62,0.62],[0.50,0.78,1.3],
            [0.82,0.76],[0.90,0.84],[0.76,0.86]
          ], lines: [[0,1],[1,2],[2,3],[3,4],[2,5],[5,6],[5,7],[6,8],[7,8],[9,10],[10,11],[11,9]] },
        { name: "Gemini", nodes: [
            [0.30,0.12,1.4],[0.70,0.12,1.4],[0.28,0.30],[0.72,0.30],
            [0.18,0.52],[0.82,0.52],[0.34,0.52],[0.66,0.52],
            [0.22,0.86],[0.42,0.88],[0.58,0.88],[0.78,0.86]
          ], lines: [[0,2],[2,4],[2,6],[6,8],[6,9],[1,3],[3,5],[3,7],[7,10],[7,11],[2,3]] },
        { name: "Cancer", nodes: [
            [0.50,0.42,1.5],[0.50,0.72],[0.34,0.32],[0.16,0.20,1.2],[0.10,0.34],
            [0.66,0.32],[0.84,0.20,1.2],[0.90,0.34],[0.30,0.68],[0.70,0.68]
          ], lines: [[0,1],[0,2],[2,3],[2,4],[0,5],[5,6],[5,7],[1,8],[1,9]] },
        { name: "Leo", nodes: [
            [0.44,0.16,1.5],[0.32,0.22],[0.24,0.34],[0.28,0.46],[0.40,0.52,1.4],
            [0.56,0.54],[0.74,0.48,1.3],[0.86,0.56],[0.90,0.74],[0.64,0.80],[0.46,0.80]
          ], lines: [[0,1],[1,2],[2,3],[3,4],[4,5],[5,6],[6,7],[7,8],[6,9],[5,10],[0,5]] },
        { name: "Virgo", nodes: [
            [0.34,0.14,1.3],[0.46,0.32],[0.62,0.22],[0.74,0.34],[0.66,0.48],
            [0.46,0.52,1.5],[0.30,0.62],[0.46,0.74],[0.28,0.90],[0.64,0.88]
          ], lines: [[0,1],[1,2],[2,3],[3,4],[1,5],[5,6],[5,7],[7,8],[7,9]] },
        { name: "Libra", nodes: [
            [0.50,0.12,1.4],[0.50,0.34,1.3],[0.16,0.30],[0.84,0.30],
            [0.16,0.58],[0.06,0.72],[0.28,0.72],[0.84,0.58],[0.72,0.72],[0.94,0.72]
          ], lines: [[0,1],[1,2],[1,3],[2,4],[4,5],[4,6],[5,6],[3,7],[7,8],[7,9],[8,9]] },
        { name: "Scorpius", nodes: [
            [0.16,0.14,1.2],[0.32,0.24],[0.22,0.34],[0.48,0.34,1.4],
            [0.68,0.24],[0.84,0.14,1.2],[0.78,0.34],[0.50,0.48,1.5],
            [0.46,0.62],[0.52,0.76],[0.68,0.84],[0.84,0.78],[0.88,0.66]
          ], lines: [[0,1],[2,1],[1,3],[3,4],[4,5],[4,6],[3,7],[7,8],[8,9],[9,10],[10,11],[11,12]] },
        { name: "Sagittarius", nodes: [
            [0.22,0.22],[0.12,0.52],[0.22,0.82],[0.62,0.52,1.4],
            [0.90,0.26,1.5],[0.44,0.40],[0.44,0.64],[0.60,0.80],[0.30,0.78]
          ], lines: [[0,1],[1,2],[0,4],[2,4],[5,6],[5,3],[6,3],[6,7],[6,8]] },
        { name: "Capricornus", nodes: [
            [0.12,0.20,1.2],[0.34,0.24],[0.52,0.42,1.4],[0.84,0.22],[0.90,0.60],
            [0.66,0.78],[0.44,0.82],[0.30,0.58]
          ], lines: [[0,1],[1,2],[2,3],[3,4],[4,5],[5,6],[6,7],[7,1],[2,7]] },
        { name: "Aquarius", nodes: [
            [0.26,0.14,1.3],[0.32,0.34],[0.14,0.46],[0.52,0.32],
            [0.64,0.46],[0.58,0.62],[0.74,0.74],[0.86,0.86],
            [0.30,0.62],[0.20,0.86],[0.44,0.86]
          ], lines: [[0,1],[1,2],[1,3],[1,8],[3,4],[4,5],[5,6],[6,7],[8,9],[8,10]] },
        { name: "Pisces", nodes: [
            [0.14,0.18,1.3],[0.34,0.30],[0.44,0.48],[0.28,0.62],[0.14,0.72],
            [0.86,0.28,1.3],[0.66,0.42],[0.58,0.60],[0.72,0.76],[0.86,0.86],
            [0.50,0.50,1.4]
          ], lines: [[0,1],[1,2],[2,3],[3,4],[5,6],[6,7],[7,8],[8,9],[2,10],[10,7]] },
        { name: "Ryoku", nodes: [
            [0.16,0.20,1.2],[0.44,0.18,1.5],[0.72,0.20,1.2],[0.58,0.44],
            [0.42,0.68,1.4],[0.22,0.90],[0.46,0.38],[0.68,0.54],[0.86,0.70],[0.82,0.88]
          ], lines: [[0,1],[1,2],[2,3],[3,4],[4,5],[6,7],[7,8],[8,9]] }
    ]

    property var stars: []
    property var constellation: ({ nodes: [], lines: [], alpha: 0, life: 0, ttl: 0, fading: false })
    property var shower: []
    property real t: 0
    property real nextIn: 3
    property real nextShoot: 4
    property int lastSign: -1
    property real rng: 0.4317

    function rand(seed) {
        var x = Math.sin(seed * 127.1 + 311.7) * 43758.5453;
        return x - Math.floor(x);
    }

    function nextRand() {
        root.rng = (root.rng * 16807.0) % 2147483647.0;
        return root.rng / 2147483647.0;
    }

    function buildStars() {
        var w = Math.max(1, root.width);
        var h = Math.max(1, root.height);
        var count = Math.max(40, Math.min(420, Math.round(w * h / 9500 * Math.max(0.2, Math.min(2.5, root.density)))));
        var out = [];
        for (var i = 0; i < count; i++) {
            var angle = root.rand(i + 61.3) * Math.PI * 2;
            var speed = 0.0007 + root.rand(i + 73.9) * 0.0018;
            out.push({
                x: root.rand(i + 1.3),
                y: root.rand(i + 5.7),
                vx: Math.cos(angle) * speed,
                vy: Math.sin(angle) * speed * 0.6,
                r: 0.65 + root.rand(i + 9.1) * 1.55,
                base: 0.14 + root.rand(i + 13.4) * 0.34,
                tw: 0.35 + root.rand(i + 21.2) * 1.35,
                ph: root.rand(i + 33.8) * Math.PI * 2,
                band: Math.floor(root.rand(i + 47.6) * 32)
            });
        }
        root.stars = out;
        root.constellation = { nodes: [], lines: [], alpha: 0, life: 0, ttl: 0, fading: false };
        root.shower = [];
        root.nextIn = 1.5 + root.nextRand() * 2.5;
        root.nextShoot = 2 + root.nextRand() * 4;
        if (sky) sky.requestPaint();
    }

    function pickConstellation() {
        var w = Math.max(1, root.width);
        var h = Math.max(1, root.height);
        if (root.constellations === "signs") {
            var cat = root.signs;
            var idx = Math.floor(root.nextRand() * cat.length);
            if (idx === root.lastSign) idx = (idx + 1) % cat.length;
            root.lastSign = idx;
            var sign = cat[idx];
            var scale = Math.min(w * 0.72, h * 0.72);
            var ox = root.nextRand() * Math.max(0, w - scale);
            var oy = root.nextRand() * Math.max(0, h - scale);
            var nodes = [];
            for (var n = 0; n < sign.nodes.length; n++)
                nodes.push({ x: Math.min(0.98, Math.max(0.02, (ox + sign.nodes[n][0] * scale) / w)),
                             y: Math.min(0.98, Math.max(0.02, (oy + sign.nodes[n][1] * scale) / h)),
                             r: 1.2 + (sign.nodes[n][2] || 0) * 0.6 });
            root.constellation = {
                name: sign.name,
                nodes: nodes,
                lines: sign.lines,
                alpha: 0,
                life: 0,
                ttl: 10 + root.nextRand() * 7,
                fading: false
            };
            return;
        }

        var s = root.stars;
        if (!s || s.length < 6) return;
        var start = Math.floor(root.nextRand() * s.length);
        var pts = [start];
        var target = 3 + Math.floor(root.nextRand() * 3);
        var minDist = Math.min(w, h) * 0.07;
        var maxDist = Math.min(w, h) * 0.24;
        for (var k = 0; k < target - 1; k++) {
            var last = s[pts[pts.length - 1]];
            var best = -1;
            var bestScore = 1e12;
            for (var i = 0; i < s.length; i++) {
                if (pts.indexOf(i) >= 0) continue;
                var cand = s[i];
                var dx = (cand.x - last.x) * w;
                var dy = (cand.y - last.y) * h;
                var d = Math.sqrt(dx * dx + dy * dy);
                if (d < minDist || d > maxDist) continue;
                var score = d + root.nextRand() * 55;
                if (score < bestScore) {
                    bestScore = score;
                    best = i;
                }
            }
            if (best < 0) break;
            pts.push(best);
        }
        if (pts.length < 3) {
            root.constellation = { nodes: [], lines: [], alpha: 0, life: 0, ttl: 0, fading: false };
            return;
        }
        var links = [];
        for (var j = 0; j < pts.length - 1; j++)
            links.push([j, j + 1]);
        var chain = [];
        for (var m = 0; m < pts.length; m++)
            chain.push({ x: s[pts[m]].x, y: s[pts[m]].y, r: s[pts[m]].r });
        root.constellation = {
            nodes: chain,
            lines: links,
            alpha: 0,
            life: 0,
            ttl: 9 + root.nextRand() * 8,
            fading: false
        };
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
        var drift = root.drift;
        var s = root.stars;
        if (drift > 0.001 && s) {
            for (var i = 0; i < s.length; i++) {
                var st = s[i];
                st.x = (st.x + st.vx * dt * drift + 1) % 1;
                st.y = (st.y + st.vy * dt * drift + 1) % 1;
            }
        }
        var c = root.constellation;
        var pts = c.nodes || [];
        if (pts.length < 3) {
            root.nextIn -= dt;
            if (root.nextIn <= 0) {
                root.pickConstellation();
                root.nextIn = 7 + root.nextRand() * 9;
            }
        } else {
            c.life += dt;
            var goal = c.fading ? 0 : 1;
            c.alpha += (goal - c.alpha) * Math.min(1, dt * 0.45);
            if (!c.fading && c.life > c.ttl) c.fading = true;
            if (c.fading && c.alpha < 0.01) {
                root.constellation = { nodes: [], lines: [], alpha: 0, life: 0, ttl: 0, fading: false };
                root.nextIn = 5 + root.nextRand() * 9;
            }
        }
        var sh = root.shower.slice();
        var rate = Math.max(0, Math.min(1, root.shooting));
        var target = Math.round(5 * (Math.exp(2.2 * rate) - 1) / (Math.exp(2.2) - 1));
        if (target > 0 && sh.length < target) {
            root.nextShoot -= dt;
            if (root.nextShoot <= 0) {
                sh.push(root.spawnShooting());
                root.nextShoot = 0.08 + (1 - rate) * (1 - rate) * (1.5 + root.nextRand() * 1.5);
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
        sky.requestPaint();
    }

    Timer {
        id: ticker
        interval: Math.max(20, Math.round(1000 / Math.min(60, Math.max(20, root.fps))))
        running: root.visible && root.active && !root.reduceMotion
        onRunningChanged: if (!ticker.running) sky.requestPaint()
        repeat: true
        onTriggered: {
            var dt = Math.min(0.05, ticker.interval / 1000);
            root.step(dt);
        }
    }

    onWidthChanged: root.buildStars()
    onHeightChanged: root.buildStars()
    onDensityChanged: root.buildStars()
    onActiveChanged: if (sky) sky.requestPaint()
    onReduceMotionChanged: if (sky) sky.requestPaint()
    onConstellationsChanged: {
        root.constellation = { nodes: [], lines: [], alpha: 0, life: 0, ttl: 0, fading: false };
        if (sky) sky.requestPaint();
    }
    Connections {
        target: root
        function onBrightnessChanged() { if (sky) sky.requestPaint() }
        function onGlowChanged() { if (sky) sky.requestPaint() }
        function onBloomChanged() { if (sky) sky.requestPaint() }
        function onHazeChanged() { if (sky) sky.requestPaint() }
        function onStarColorChanged() { if (sky) sky.requestPaint() }
        function onAccentColorChanged() { if (sky) sky.requestPaint() }
        function onLevelsChanged() { if (sky) sky.requestPaint() }
        function onEnergyChanged() { if (sky) sky.requestPaint() }
        function onFadeChanged() { if (sky) sky.requestPaint() }
    }
    Component.onCompleted: root.buildStars()

    Canvas {
        id: sky
        anchors.fill: parent
        renderStrategy: Canvas.Cooperative

        onPaint: {
            var ctx = getContext("2d");
            var w = width;
            var h = height;
            ctx.clearRect(0, 0, w, h);
            if (!root.stars || root.stars.length === 0) return;

            var veil = root.veil;
            var music = root.music;
            var glow = root.glow;
            var sr = Math.round(root.starColor.r * 255);
            var sg = Math.round(root.starColor.g * 255);
            var sb = Math.round(root.starColor.b * 255);
            var ar = Math.round(root.accentColor.r * 255);
            var ag = Math.round(root.accentColor.g * 255);
            var ab = Math.round(root.accentColor.b * 255);
            var lv = root.levels;
            var t = root.t;
            var starRgb = "rgba(" + sr + "," + sg + "," + sb + ",";
            var accentRgb = "rgba(" + ar + "," + ag + "," + ab + ",";
            var minWH = Math.min(w, h);

            // Optional faint accent haze; off by default so the wallpaper shows
            // through untouched behind the stars.
            if (root.haze) {
                var haze = ctx.createRadialGradient(w * 0.5, h * 0.78, 0, w * 0.5, h * 0.78, Math.max(w, h) * 0.65);
                haze.addColorStop(0, accentRgb + ((0.025 + music * 0.03 * glow) * veil).toFixed(4) + ")");
                haze.addColorStop(1, accentRgb + "0)");
                ctx.fillStyle = haze;
                ctx.fillRect(0, 0, w, h);
            }

            // One faint constellation at a time: a soft halo line, a crisp core
            // line, and a bright node with a small cross flare for major stars.
            var c = root.constellation;
            var nodes = c.nodes || [];
            var lines = c.lines || [];
            if (nodes.length > 1 && c.alpha > 0.01) {
                var ca = c.alpha * (0.16 + music * 0.08 * glow) * veil;
                ctx.lineCap = "round";
                ctx.beginPath();
                for (var p = 0; p < lines.length; p++) {
                    var la = nodes[lines[p][0]], lb = nodes[lines[p][1]];
                    if (!la || !lb) continue;
                    ctx.moveTo(la.x * w, la.y * h);
                    ctx.lineTo(lb.x * w, lb.y * h);
                }
                ctx.strokeStyle = starRgb + Math.min(0.22, ca * 0.38).toFixed(4) + ")";
                ctx.lineWidth = 3.2;
                ctx.stroke();
                ctx.strokeStyle = starRgb + Math.min(0.65, ca * 1.3).toFixed(4) + ")";
                ctx.lineWidth = 0.9;
                ctx.stroke();

                for (var n = 0; n < nodes.length; n++) {
                    var nd = nodes[n];
                    var nx = nd.x * w, ny = nd.y * h;
                    var nr = nd.r || 1.2;
                    var na = c.alpha * (0.30 + music * 0.08 * glow) * veil;
                    var halo = ctx.createRadialGradient(nx, ny, 0, nx, ny, nr * 5.5);
                    halo.addColorStop(0, accentRgb + Math.min(0.55, na * 0.6).toFixed(4) + ")");
                    halo.addColorStop(1, accentRgb + "0)");
                    ctx.fillStyle = halo;
                    ctx.beginPath();
                    ctx.arc(nx, ny, nr * 5.5, 0, Math.PI * 2);
                    ctx.fill();

                    ctx.fillStyle = starRgb + Math.min(1, na * 1.5).toFixed(4) + ")";
                    ctx.beginPath();
                    ctx.arc(nx, ny, nr * 0.95, 0, Math.PI * 2);
                    ctx.fill();

                    if (nr > 1.5) {
                        var flare = nr * 3.2;
                        ctx.strokeStyle = starRgb + Math.min(0.5, na * 0.55).toFixed(4) + ")";
                        ctx.lineWidth = 0.8;
                        ctx.beginPath();
                        ctx.moveTo(nx - flare, ny); ctx.lineTo(nx + flare, ny);
                        ctx.moveTo(nx, ny - flare); ctx.lineTo(nx, ny + flare);
                        ctx.stroke();
                    }
                }
            }

            // Brightness scales the whole sky through veil; glow is how hard each
            // star lifts with its band and the music on top of its steady twinkle.
            var bloom = root.bloom;
            var g = Math.max(0, glow);
            var starHalo = bloom > 0.01 ? bloom * (0.45 + 0.55 * g) : 0;
            for (var i = 0; i < root.stars.length; i++) {
                var s = root.stars[i];
                var tw = 0.62 + 0.38 * Math.sin(t * s.tw + s.ph);
                var band = (lv && s.band < lv.length) ? (lv[s.band] || 0) : 0;
                var idle = s.base * tw;
                var react = (music * 0.55 + band * 0.75) * g;
                var a = Math.min(1, (idle + react) * veil);
                if (a < 0.004) continue;
                var x = s.x * w;
                var y = s.y * h;
                var r = s.r * (0.88 + Math.min(1.6, react) * 0.55 + music * g * 0.10);

                var coreA = Math.min(1, a * 1.18);
                var haloR = r * (starHalo > 0.01 ? (1.5 + 1.6 * starHalo) : 1.6);
                var coreStop = Math.min(0.6, (r / haloR) * 0.9);
                var starGrad = ctx.createRadialGradient(x, y, 0, x, y, haloR);
                starGrad.addColorStop(0, starRgb + coreA.toFixed(4) + ")");
                starGrad.addColorStop(coreStop, starRgb + (coreA * 0.72).toFixed(4) + ")");
                starGrad.addColorStop(Math.min(0.92, coreStop + 0.28), starRgb + (coreA * Math.max(0.06, 0.22 * starHalo)).toFixed(4) + ")");
                starGrad.addColorStop(1, starRgb + "0)");
                ctx.fillStyle = starGrad;
                ctx.beginPath();
                ctx.arc(x, y, haloR, 0, Math.PI * 2);
                ctx.fill();
            }

            // One or two shooting stars at a time: a tapered luminous tail.
            for (var q = 0; q < root.shower.length; q++) {
                var m = root.shower[q];
                var progress = m.life / m.ttl;
                var fade = Math.sin(Math.PI * Math.min(1, Math.max(0, progress)));
                var sa = Math.min(1, fade * (0.65 + music * 0.35) * veil);
                var mag = Math.sqrt(m.vx * m.vx + m.vy * m.vy) || 1;
                var tailX = m.x - (m.vx / mag) * m.len * minWH;
                var tailY = m.y - (m.vy / mag) * m.len * minWH;
                var tail = ctx.createLinearGradient(m.x, m.y, tailX, tailY);
                tail.addColorStop(0, starRgb + sa.toFixed(4) + ")");
                tail.addColorStop(1, starRgb + "0)");
                ctx.strokeStyle = tail;
                ctx.lineWidth = 1.8;
                ctx.beginPath();
                ctx.moveTo(m.x, m.y);
                ctx.lineTo(tailX, tailY);
                ctx.stroke();

                ctx.fillStyle = starRgb + Math.min(1, sa * 1.2).toFixed(4) + ")";
                ctx.beginPath();
                ctx.arc(m.x, m.y, 1.6, 0, Math.PI * 2);
                ctx.fill();
            }
        }
    }
}
