.pragma library

// Motion presets for Card Studio layers. Every preset is periodic in the project's loop
// (speed is whole cycles per loop), so frame round(loop*12) is frame 0 again and a baked
// loop never jumps. Pure and deterministic: the editor preview and the bake agree frame
// for frame.

var FPS = 12;

// label is the English name, translated where it is shown
var presets = [
    { id: "spin", label: "Spin", axis: "rotation" },
    { id: "puppet", label: "Puppet", axis: "rotation" },
    { id: "sway", label: "Sway", axis: "rotation" },
    { id: "pulse", label: "Pulse", axis: "scale" },
    { id: "bob", label: "Bob", axis: "position" },
    { id: "drift", label: "Drift", axis: "position" },
    { id: "orbit", label: "Orbit", axis: "position" },
    { id: "wobble", label: "Wobble", axis: "skew" },
    { id: "flicker", label: "Flicker", axis: "opacity" },
    { id: "blink", label: "Blink", axis: "opacity" },
    { id: "shimmer", label: "Shimmer", axis: "opacity" },
    { id: "bounce", label: "Bounce", axis: "position" },
    { id: "float", label: "Float", axis: "position" },
    { id: "morph", label: "SVG morph", axis: "path" }
];

function frac(x) {
    return x - Math.floor(x);
}

function clamp(v, lo, hi) {
    return v < lo ? lo : (v > hi ? hi : v);
}

// 32-bit integer hash to [0, 1), the same in every JavaScript engine
function hash(n) {
    var h = n | 0;
    h = Math.imul(h ^ (h >>> 16), 0x45d9f3b);
    h = Math.imul(h ^ (h >>> 16), 0x45d9f3b);
    h ^= h >>> 16;
    return (h >>> 0) / 4294967296;
}

function rest() {
    return { dx: 0, dy: 0, rotation: 0, scale: 1, skewX: 0, opacity: 1 };
}

function apply(out, m, t, loop) {
    var amount = m.amount === undefined ? 1 : Number(m.amount);
    var speed = Math.max(1, Math.round(Number(m.speed) || 1));
    var phase = Number(m.phase) || 0;
    // the loop position is taken modulo 1 before the speed, so t = loop lands exactly on t = 0
    var p = frac(t / loop);
    var u = frac(p * speed + phase);
    var a = 2 * Math.PI * u;
    switch (m.preset) {
    case "morph":
        out.morph = clamp(amount, 0, 1) * (1 - Math.cos(a)) / 2;
        break;
    case "spin":
        // whole turns only, so the last frame meets the first
        out.rotation += 360 * Math.round(amount) * u;
        break;
    case "puppet":
        // The second harmonic gives the pull of a gust and a slower return.
        out.rotation += amount * (16 * Math.sin(a) + 3 * Math.sin(2 * a));
        break;
    case "sway":
        out.rotation += 25 * amount * Math.sin(a);
        break;
    case "pulse":
        out.scale *= 1 + 0.15 * amount * Math.sin(a);
        break;
    case "bob":
        out.dy -= 0.06 * amount * Math.sin(a);
        break;
    case "drift":
        out.dx += 0.06 * amount * Math.sin(a);
        break;
    case "orbit":
        // a circle through the rest position, so adding the motion does not move the layer
        out.dx += 0.05 * amount * Math.sin(a);
        out.dy -= 0.05 * amount * (1 - Math.cos(a));
        break;
    case "wobble":
        out.skewX += 12 * amount * Math.sin(a);
        break;
    case "flicker": {
        var frames = Math.max(1, Math.round(loop * FPS));
        // faster flickers change every frame, slower ones hold a value for a few
        var hold = 5 - Math.min(4, speed);
        var f = ((Math.round(t * FPS) % frames) + frames) % frames;
        var n = hash(Math.floor(f / hold) * 7919 + Math.round(phase * 997));
        out.opacity *= clamp(1 - Math.min(1, amount) * (n < 0.3 ? 0.7 : 0.1 * n), 0, 1);
        break;
    }
    case "blink":
        if (u >= 0.85)
            out.opacity *= 1 - Math.min(1, amount);
        break;
    case "shimmer":
        out.opacity *= 1 - 0.5 * amount * (1 - Math.cos(a)) / 2;
        break;
    case "bounce":
        out.dy -= 0.08 * amount * Math.abs(Math.sin(Math.PI * u));
        break;
    case "float":
        out.dy -= 0.04 * amount * Math.sin(a);
        out.rotation += 4 * amount * Math.sin(a);
        break;
    }
}

// the layer's offset from its resting pose at t seconds: dx/dy as fractions of the plane,
// rotation and skewX in degrees, scale and opacity as multipliers
function at(layer, t, loop) {
    var out = rest();
    var motion = layer && Array.isArray(layer.motion) ? layer.motion : [];
    var period = loop > 0 ? loop : 1;
    for (var i = 0; i < motion.length; i++)
        apply(out, motion[i], Number(t) || 0, period);
    out.opacity = clamp(out.opacity, 0, 1);
    return out;
}

function animated(layer, assetInfo) {
    if (layer && Array.isArray(layer.motion) && layer.motion.length > 0)
        return true;
    return !!assetInfo && assetInfo.frames > 1;
}

// the frame of an animated picture at t seconds, by its own frame durations, wrapping at
// its own length; info is {frames, durations} or the durations alone. GIFs that ask for
// no delay play at 100 ms, as browsers do
function assetFrame(info, t) {
    var durations = Array.isArray(info) ? info : (info && Array.isArray(info.durations) ? info.durations : []);
    var count = Array.isArray(info) ? info.length : (info ? Math.max(Number(info.frames) || 0, durations.length) : 0);
    if (count <= 1)
        return 0;
    var steps = [];
    var total = 0;
    for (var i = 0; i < count; i++) {
        var d = Number(durations[i]) > 0 ? Number(durations[i]) : 100;
        steps.push(d);
        total += d;
    }
    // The project clock can land a few femtoseconds before a frame boundary.
    var ms = (Number(t) || 0) * 1000 + 1e-6;
    ms = ms - Math.floor(ms / total) * total;
    for (var j = 0; j < count; j++) {
        if (ms < steps[j])
            return j;
        ms -= steps[j];
    }
    return count - 1;
}

// Pose the part in its own joint, then carry it through the joints above it.
// Parents transfer rigid motion only. A pulse, skew, mask or fade remains local.
function joint(layer, motion, parts, w, h, t, loop) {
    var x = layer.x * w, y = layer.y * h, degrees = 0;
    var part = layer, m = motion;
    for (var i = 0; part && i < 64; i++) {
        if (m.rotation) {
            // Transform the local anchor through the part's resting pose.
            var py = ((part.pivotY ?? .5) - .5) * part.h * h * (part.flipY ? -1 : 1);
            var px = ((part.pivotX ?? .5) - .5) * part.w * w * (part.flipX ? -1 : 1)
                + Math.tan(part.skewX * Math.PI / 180) * py;
            var base = part.rotation * Math.PI / 180;
            var ax = part.x * w + px * Math.cos(base) - py * Math.sin(base);
            var ay = part.y * h + px * Math.sin(base) + py * Math.cos(base);
            var angle = m.rotation * Math.PI / 180;
            var dx = x - ax, dy = y - ay;
            x = ax + dx * Math.cos(angle) - dy * Math.sin(angle);
            y = ay + dx * Math.sin(angle) + dy * Math.cos(angle);
            degrees += m.rotation;
        }
        x += m.dx * w;
        y += m.dy * h;
        part = parts && part.parentPart ? parts[part.parentPart] : null;
        if (part)
            m = at(part, t, loop);
    }
    return { x: x, y: y, rotation: degrees };
}
