.pragma library

// one exact step of a damped spring at mass 1: position, speed, target, damping ratio,
// stiffness and seconds in, position and speed out. Any frame length gives the same path
// (docs/material/motion.md, "The maths")
function step(x, v, target, z, k, t) {
    const w = Math.sqrt(k), e = x - target;
    if (z >= 1) {
        const b = v + w * e, d = Math.exp(-w * t);
        return [target + (e + b * t) * d, (b - w * (e + b * t)) * d];
    }
    const s = z * w, q = w * Math.sqrt(1 - z * z), b = (v + s * e) / q;
    const d = Math.exp(-s * t), c = Math.cos(q * t), n = Math.sin(q * t);
    return [target + d * (e * c + b * n), d * ((b * q - s * e) * c - (e * q + s * b) * n)];
}
