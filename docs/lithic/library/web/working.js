import {styleOf} from './design.js';
import {loadingMorphs} from './loading-shapes.js';
import {reducedMotion} from './spatial.js';

// Below this the shapes blur into a dot, so Material shows the ring
const SMALLEST_SHAPE = 38;
// 426 ms to the next shape and 224 ms on it, a quarter turn each; a full turn besides in 4666 ms
const MORPH = 426;
const STEP = 650;
const TURN = 4666;

function outline(cubics, end, size) {
  // the shape is 38 inside a 48 box
  const scale = size * 38 / 48;
  const pad = (size - scale) / 2;
  const at = (cubic, i) => (pad + cubic[end][i] * scale).toFixed(2);
  return `path("M${at(cubics[0], 0)} ${at(cubics[0], 1)}${cubics.map(cubic => `C${[2, 3, 4, 5, 6, 7].map(i => at(cubic, i)).join(' ')}`).join('')}Z")`;
}

function shapes(element, size, style) {
  const holder = element.ownerDocument.createElement('span');
  holder.className = 'l-working__shape';
  const shape = element.ownerDocument.createElement('span');
  shape.style.clipPath = outline(loadingMorphs[0], 0, size);
  holder.append(shape);
  const count = loadingMorphs.length;
  const spring = `cubic-bezier(${style.motion.curveMark})`;
  const frames = loadingMorphs.flatMap((cubics, i) => [
    {offset: i / count, clipPath: outline(cubics, 0, size), easing: spring},
    {offset: (i + MORPH / STEP) / count, clipPath: outline(cubics, 1, size), easing: 'linear'},
    {offset: (i + 1) / count, clipPath: outline(cubics, 1, size), easing: 'linear'},
  ]);
  const turns = [0, 1, 2, 3].flatMap(i => [
    {offset: i / 4, rotate: `${i * 90}deg`, easing: spring},
    {offset: (i + MORPH / STEP) / 4, rotate: `${(i + 1) * 90}deg`, easing: 'linear'},
  ]).concat({offset: 1, rotate: '360deg'});
  return {
    holder,
    run: () => [
      shape.animate(frames, {duration: STEP * count, iterations: Infinity}),
      shape.animate(turns, {duration: STEP * 4, iterations: Infinity}),
      holder.animate({rotate: ['0deg', '360deg']}, {duration: TURN, iterations: Infinity}),
    ],
  };
}

function ring(element, size, style) {
  const svg = element.ownerDocument.createElementNS('http://www.w3.org/2000/svg', 'svg');
  svg.setAttribute('class', 'l-working__ring');
  const circle = element.ownerDocument.createElementNS('http://www.w3.org/2000/svg', 'circle');
  const stroke = Math.max(1.5, Math.min(style.size.workingStroke, size / 8));
  for (const [name, value] of Object.entries({cx: size / 2, cy: size / 2, r: (size - stroke) / 2, pathLength: 100})) circle.setAttribute(name, value);
  svg.setAttribute('viewBox', `0 0 ${size} ${size}`);
  svg.style.strokeWidth = `${stroke}px`;
  svg.append(circle);
  return {holder: svg, run: () => []};
}

const faces = new WeakMap();

// Draws the mark a style waits with. Lithic's seal is CSS alone and takes nothing from here.
// A mark inside something hidden has no size yet, so it is drawn when it gets one.
export function syncWorking(element, active) {
  const Resize = element.ownerDocument.defaultView?.ResizeObserver;
  if (!faces.has(element)) {
    faces.set(element, {});
    if (Resize) new Resize(() => syncWorking(element, element.dataset.lActive === 'true')).observe(element);
  }
  const style = styleOf(element);
  const size = element.offsetWidth;
  const kind = style.look.working === 'seal' ? 'seal' : style.look.working === 'shapes' && size >= SMALLEST_SHAPE ? 'shapes' : 'ring';
  const key = `${style.id} ${kind} ${size}`;
  let face = faces.get(element);
  if (size > 0 && face.key !== key) {
    face.holder?.remove();
    face = kind === 'seal' ? {} : (kind === 'shapes' ? shapes : ring)(element, size, style);
    Object.assign(face, {key, runs: []});
    faces.set(element, face);
    if (face.holder) {
      face.holder.setAttribute('aria-hidden', 'true');
      element.append(face.holder);
    }
  }
  if (!face.run) return;
  const moves = active && !reducedMotion(element);
  if (moves && !face.runs.length) face.runs = face.run();
  if (!moves) {
    face.runs.forEach(run => run.cancel());
    face.runs = [];
  }
}
