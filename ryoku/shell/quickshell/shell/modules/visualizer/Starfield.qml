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
    // The sky never goes completely dark between songs: at rest it holds a faint
    // field of stars, and the music lifts them toward full brightness.
    readonly property real veil: 0.35 + 0.65 * Math.max(0, Math.min(1, root.fade))

    // Real zodiac asterisms plus the Ryoku 力 mark, in a unit box. Coordinates
    // follow the recognizable stick-figure of each sign rather than star charts.
    readonly property var signs: [
        { name: "Aries", nodes: [[0.10,0.30],[0.46,0.34],[0.82,0.52]],
          lines: [[0,1],[1,2]] },
        { name: "Taurus", nodes: [[0.12,0.18],[0.34,0.44],[0.56,0.50],[0.80,0.18],[0.90,0.66],[0.44,0.86]],
          lines: [[0,1],[1,2],[2,3],[2,4],[1,5]] },
        { name: "Gemini", nodes: [[0.18,0.14],[0.30,0.38],[0.24,0.76],[0.50,0.86],[0.76,0.76],[0.70,0.38],[0.82,0.14],[0.50,0.34]],
          lines: [[0,1],[1,2],[2,3],[3,4],[4,5],[5,6],[7,1],[7,5],[3,7]] },
        { name: "Cancer", nodes: [[0.50,0.14],[0.50,0.46],[0.20,0.66],[0.80,0.60]],
          lines: [[0,1],[1,2],[1,3]] },
        { name: "Leo", nodes: [[0.14,0.56],[0.24,0.28],[0.40,0.18],[0.46,0.40],[0.30,0.56],[0.60,0.56],[0.86,0.44],[0.70,0.82]],
          lines: [[0,1],[1,2],[2,3],[3,4],[4,0],[4,5],[5,6],[6,7],[7,5]] },
        { name: "Virgo", nodes: [[0.18,0.18],[0.44,0.30],[0.70,0.24],[0.86,0.44],[0.54,0.56],[0.34,0.82],[0.76,0.86]],
          lines: [[0,1],[1,2],[2,3],[1,4],[4,5],[4,6]] },
        { name: "Libra", nodes: [[0.24,0.24],[0.70,0.20],[0.82,0.64],[0.34,0.76],[0.54,0.46]],
          lines: [[0,1],[1,2],[2,3],[3,0],[0,4],[4,2]] },
        { name: "Scorpius", nodes: [[0.12,0.18],[0.28,0.24],[0.44,0.30],[0.50,0.46],[0.54,0.66],[0.70,0.82],[0.86,0.76],[0.90,0.58]],
          lines: [[0,1],[1,2],[2,3],[3,4],[4,5],[5,6],[6,7]] },
        { name: "Sagittarius", nodes: [[0.24,0.24],[0.54,0.18],[0.74,0.40],[0.64,0.72],[0.34,0.76],[0.18,0.50],[0.86,0.24]],
          lines: [[0,1],[1,2],[2,3],[3,4],[4,5],[5,0],[1,4],[2,6]] },
        { name: "Capricornus", nodes: [[0.10,0.28],[0.34,0.24],[0.60,0.30],[0.86,0.24],[0.70,0.72],[0.40,0.82]],
          lines: [[0,1],[1,2],[2,3],[3,4],[4,5],[5,0]] },
        { name: "Aquarius", nodes: [[0.18,0.20],[0.38,0.30],[0.60,0.18],[0.76,0.34],[0.50,0.50],[0.34,0.72],[0.60,0.82],[0.82,0.66]],
          lines: [[0,1],[1,2],[2,3],[1,4],[4,5],[4,6],[6,7]] },
        { name: "Pisces", nodes: [[0.14,0.20],[0.30,0.40],[0.24,0.66],[0.50,0.50],[0.76,0.34],[0.70,0.60],[0.86,0.80]],
          lines: [[0,1],[1,2],[2,3],[3,4],[4,5],[5,6]] },
        { name: "Ryoku", nodes: [[0.16,0.20],[0.44,0.18],[0.72,0.20],[0.58,0.44],[0.42,0.68],[0.22,0.90],[0.46,0.38],[0.68,0.54],[0.86,0.70],[0.82,0.88]],
          lines: [[0,1],[1,2],[2,3],[3,4],[4,5],[6,7],[7,8],[8,9]] }
    ]

    property var stars: []
    property var constellation: ({ nodes: [], lines: [], alpha: 0, life: 0, ttl: 0, fading: false })
    property var shower: []
    property real t: 0
    property real nextIn: 3
    property real nextShoot: 4
    property int lastSign: -1

    function rand(seed) {
        var x = Math.sin(seed * 127.1 + 311.7) * 43758.5453;
        return x - Math.floor(x);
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
        root.nextIn = 1.5 + root.rand(root.t + 3.1) * 2.5;
        root.nextShoot = 2 + root.rand(root.t + 9.7) * 4;
    }

    function pickConstellation() {
        var w = Math.max(1, root.width);
        var h = Math.max(1, root.height);
        if (root.constellations === "signs") {
            var cat = root.signs;
            var idx = Math.floor(root.rand(root.t + 2.3) * cat.length);
            if (idx === root.lastSign) idx = (idx + 1) % cat.length;
            root.lastSign = idx;
            var sign = cat[idx];
            var scale = Math.min(w * 0.52, h * 0.72);
            var ox = root.rand(root.t + 4.1) * Math.max(0, w - scale);
            var oy = root.rand(root.t + 6.3) * Math.max(0, h - scale);
            var nodes = [];
            for (var n = 0; n < sign.nodes.length; n++)
                nodes.push({ x: (ox + sign.nodes[n][0] * scale) / w,
                             y: (oy + sign.nodes[n][1] * scale) / h,
                             r: 1.2 });
            root.constellation = {
                nodes: nodes,
                lines: sign.lines,
                alpha: 0,
                life: 0,
                ttl: 10 + root.rand(root.t + 19.4) * 7,
                fading: false
            };
            return;
        }

        var s = root.stars;
        if (!s || s.length < 6) return;
        var start = Math.floor(root.rand(root.t + 1.7) * s.length);
        var pts = [start];
        var target = 3 + Math.floor(root.rand(root.t + 7.3) * 3);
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
                var score = d + root.rand(i * 3.1 + k * 11.7 + root.t) * 55;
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
            ttl: 9 + root.rand(root.t + 19.4) * 8,
            fading: false
        };
    }

    function spawnShooting() {
        var w = Math.max(1, root.width);
        var h = Math.max(1, root.height);
        var dir = root.rand(root.t + 31.7) < 0.5 ? 1 : -1;
        var angle = (0.28 + root.rand(root.t + 37.1) * 0.32) * Math.PI;
        var speed = Math.min(w, h) * (0.45 + root.rand(root.t + 41.3) * 0.35);
        var startX = dir > 0 ? -0.05 * w : 1.05 * w;
        var startY = root.rand(root.t + 53.9) * h * 0.7;
        return {
            x: startX,
            y: startY,
            vx: dir * Math.cos(angle) * speed,
            vy: Math.sin(angle) * speed,
            life: 0,
            ttl: 1.1 + root.rand(root.t + 59.3) * 0.5,
            len: 0.12 + root.rand(root.t + 67.7) * 0.1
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
                root.nextIn = 7 + root.rand(root.t + 5.9) * 9;
            }
        } else {
            c.life += dt;
            var goal = c.fading ? 0 : 1;
            c.alpha += (goal - c.alpha) * Math.min(1, dt * 0.45);
            if (!c.fading && c.life > c.ttl) c.fading = true;
            if (c.fading && c.alpha < 0.01) {
                root.constellation = { nodes: [], lines: [], alpha: 0, life: 0, ttl: 0, fading: false };
                root.nextIn = 5 + root.rand(root.t + 8.3) * 9;
            } else {
                root.constellation = c;
            }
        }
        var sh = root.shower.slice();
        var rate = root.shooting;
        if (rate > 0.01 && sh.length < 2) {
            root.nextShoot -= dt * (0.4 + rate);
            if (root.nextShoot <= 0) {
                sh.push(root.spawnShooting());
                root.nextShoot = (5 + root.rand(root.t + 71.1) * 9) / (0.4 + rate);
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
            if (m.life < m.ttl && m.x > -w * 0.2 && m.x < w * 1.2 && m.y < h * 1.2)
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
    onConstellationsChanged: root.constellation = { nodes: [], lines: [], alpha: 0, life: 0, ttl: 0, fading: false }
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
            var brightness = root.brightness;
            var sr = Math.round(root.starColor.r * 255);
            var sg = Math.round(root.starColor.g * 255);
            var sb = Math.round(root.starColor.b * 255);
            var ar = Math.round(root.accentColor.r * 255);
            var ag = Math.round(root.accentColor.g * 255);
            var ab = Math.round(root.accentColor.b * 255);
            var lv = root.levels;
            var t = root.t;

            // Optional faint accent haze; off by default so the wallpaper shows
            // through untouched behind the stars.
            if (root.haze) {
                var haze = ctx.createRadialGradient(w * 0.5, h * 0.78, 0, w * 0.5, h * 0.78, Math.max(w, h) * 0.65);
                haze.addColorStop(0, "rgba(" + ar + "," + ag + "," + ab + "," + ((0.025 * brightness + music * 0.03 * glow) * veil).toFixed(4) + ")");
                haze.addColorStop(1, "rgba(" + ar + "," + ag + "," + ab + ",0)");
                ctx.fillStyle = haze;
                ctx.fillRect(0, 0, w, h);
            }

            // One faint constellation at a time, joined with hairline segments.
            var c = root.constellation;
            var nodes = c.nodes || [];
            var lines = c.lines || [];
            if (nodes.length > 1 && c.alpha > 0.01) {
                var ca = c.alpha * (0.14 * brightness + music * 0.08 * glow) * veil;
                ctx.strokeStyle = "rgba(" + sr + "," + sg + "," + sb + "," + Math.min(0.5, ca).toFixed(4) + ")";
                ctx.lineWidth = 1;
                ctx.lineCap = "round";
                ctx.beginPath();
                for (var p = 0; p < lines.length; p++) {
                    var a = nodes[lines[p][0]], b = nodes[lines[p][1]];
                    if (!a || !b) continue;
                    ctx.moveTo(a.x * w, a.y * h);
                    ctx.lineTo(b.x * w, b.y * h);
                }
                ctx.stroke();

                for (var n = 0; n < nodes.length; n++) {
                    var nd = nodes[n];
                    ctx.fillStyle = "rgba(" + ar + "," + ag + "," + ab + ","
                        + (c.alpha * 0.14 * brightness * veil).toFixed(4) + ")";
                    ctx.beginPath();
                    ctx.arc(nd.x * w, nd.y * h, (nd.r || 1.2) * 4.2, 0, Math.PI * 2);
                    ctx.fill();
                }
            }

            // Brightness sets the steady sky; glow is how hard each star lifts
            // with its band and the music, so the two controls stay independent.
            var bloom = root.bloom;
            var g = Math.max(0, glow);
            var b = Math.max(0, brightness);
            for (var i = 0; i < root.stars.length; i++) {
                var s = root.stars[i];
                var tw = 0.62 + 0.38 * Math.sin(t * s.tw + s.ph);
                var band = (lv && s.band < lv.length) ? (lv[s.band] || 0) : 0;
                var idle = s.base * tw * b;
                var react = (music * 0.55 + band * 0.75) * g;
                var a = Math.max(0.005, Math.min(1, (idle + react) * veil));
                var x = s.x * w;
                var y = s.y * h;
                var r = s.r * (0.88 + Math.min(1.6, react) * 0.55 + music * g * 0.10);

                if (bloom > 0.01) {
                    var halo = bloom * (0.45 + 0.55 * g);
                    ctx.fillStyle = "rgba(" + sr + "," + sg + "," + sb + "," + (a * 0.13 * halo).toFixed(4) + ")";
                    ctx.beginPath();
                    ctx.arc(x, y, r * (1.5 + 1.6 * halo), 0, Math.PI * 2);
                    ctx.fill();

                    ctx.fillStyle = "rgba(" + sr + "," + sg + "," + sb + "," + (a * 0.30 * halo).toFixed(4) + ")";
                    ctx.beginPath();
                    ctx.arc(x, y, r * (1.2 + 0.5 * halo), 0, Math.PI * 2);
                    ctx.fill();
                }

                ctx.fillStyle = "rgba(" + sr + "," + sg + "," + sb + "," + Math.min(1, a * 1.18).toFixed(4) + ")";
                ctx.beginPath();
                ctx.arc(x, y, r, 0, Math.PI * 2);
                ctx.fill();
            }

            // One or two shooting stars at a time: a tapered luminous tail.
            for (var q = 0; q < root.shower.length; q++) {
                var m = root.shower[q];
                var progress = m.life / m.ttl;
                var fade = Math.sin(Math.PI * Math.min(1, Math.max(0, progress)));
                var sa = Math.min(1, fade * (0.65 + music * 0.35) * veil);
                var mag = Math.sqrt(m.vx * m.vx + m.vy * m.vy) || 1;
                var tailX = m.x - (m.vx / mag) * m.len * Math.min(w, h);
                var tailY = m.y - (m.vy / mag) * m.len * Math.min(w, h);
                var tail = ctx.createLinearGradient(m.x, m.y, tailX, tailY);
                tail.addColorStop(0, "rgba(" + sr + "," + sg + "," + sb + "," + sa.toFixed(4) + ")");
                tail.addColorStop(1, "rgba(" + sr + "," + sg + "," + sb + ",0)");
                ctx.strokeStyle = tail;
                ctx.lineWidth = 1.8;
                ctx.beginPath();
                ctx.moveTo(m.x, m.y);
                ctx.lineTo(tailX, tailY);
                ctx.stroke();

                ctx.fillStyle = "rgba(" + sr + "," + sg + "," + sb + "," + Math.min(1, sa * 1.2).toFixed(4) + ")";
                ctx.beginPath();
                ctx.arc(m.x, m.y, 1.6, 0, Math.PI * 2);
                ctx.fill();
            }
        }
    }
}
