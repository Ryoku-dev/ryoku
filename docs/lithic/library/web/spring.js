// Where a damped spring is after `t` seconds, as [position, speed]. See docs/material/motion.md.
export function springAt(x, v, target, damping, stiffness, t) {
  const w = Math.sqrt(stiffness);
  const e = x - target;
  if (damping >= 1) {
    const b = v + w * e;
    const d = Math.exp(-w * t);
    return [target + (e + b * t) * d, (b - w * (e + b * t)) * d];
  }
  const s = damping * w;
  const q = w * Math.sqrt(1 - damping * damping);
  const b = (v + s * e) / q;
  const d = Math.exp(-s * t);
  const c = Math.cos(q * t);
  const n = Math.sin(q * t);
  return [target + d * (e * c + b * n), d * ((b * q - s * e) * c - (e * q + s * b) * n)];
}

// A move that can be sent elsewhere halfway and keeps its speed, which a CSS transition does not.
// It samples the spring into keyframes, so nothing runs on the page's own frames or at rest.
export class SpringTo {
  constructor(element, {spring: [damping, stiffness], css, rest = 0.5, from = 0}) {
    Object.assign(this, {element, damping, stiffness, css, rest, x: from, v: 0, target: from, run: null});
  }

  now() {
    if (!this.run) return [this.x, 0];
    return springAt(this.x, this.v, this.target, this.damping, this.stiffness, (this.run.currentTime ?? 0) / 1000);
  }

  // Lands at once with `still`, for reduced motion and for a first place. Resolves when it rests.
  to(target, still = false) {
    const [x, v] = this.now();
    this.run?.cancel();
    this.run = null;
    Object.assign(this, {x, v, target});
    Object.assign(this.element.style, this.css(target));
    if (still || !this.element.animate || (x === target && v === 0)) {
      this.x = target;
      this.v = 0;
      return Promise.resolve();
    }
    const step = 1 / 120;
    const slow = this.rest * Math.sqrt(this.stiffness);
    const frames = [];
    for (let i = 0; i < 600; i += 1) {
      const [a, b] = springAt(x, v, target, this.damping, this.stiffness, i * step);
      frames.push(this.css(a));
      if (Math.abs(a - target) < this.rest && Math.abs(b) < slow) break;
    }
    frames.push(this.css(target));
    const run = this.element.animate(frames, {duration: (frames.length - 1) * step * 1000, easing: 'linear'});
    this.run = run;
    return run.finished.then(() => {
      if (this.run !== run) return;
      Object.assign(this, {run: null, x: target, v: 0});
    }, () => {});
  }
}
