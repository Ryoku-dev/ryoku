import {register} from './core.js';
import {liquidMark} from './spatial.js';
import tokens from './tokens.js';

const KEYS = new Set(['ArrowLeft', 'ArrowUp', 'ArrowRight', 'ArrowDown', 'Home', 'End']);
const marks = new WeakMap();

function all(root, selector) {
  const matches = [...root.querySelectorAll(selector)];
  if (root.nodeType === Node.ELEMENT_NODE && root.matches(selector)) matches.unshift(root);
  return matches;
}

function emit(element, type) {
  element.dispatchEvent(new Event(type, {bubbles: true}));
}

function segmentsOf(group) {
  return [...group.querySelectorAll(':scope > .l-segment')];
}

function enabled(segment) {
  return !segment.matches(':disabled, [aria-disabled="true"]');
}

function blocked(group) {
  return group.matches('[aria-disabled="true"], [data-disabled="true"]');
}

// two inks split at the plane's edge, so every label stays readable while it glides
function splitInks(group, box) {
  for (const segment of segmentsOf(group)) {
    const from = Math.max(0, Math.min(segment.offsetWidth, box.x - segment.offsetLeft));
    const to = Math.max(from, Math.min(segment.offsetWidth, box.x + box.width - segment.offsetLeft));
    segment.style.setProperty('--l-ink-from', `${from}px`);
    segment.style.setProperty('--l-ink-to', `${to}px`);
  }
}

function markOf(group) {
  let mark = marks.get(group);
  if (mark) return mark;
  let thumb = group.querySelector(':scope > .l-segmented-thumb');
  if (!thumb) {
    thumb = group.ownerDocument.createElement('span');
    thumb.className = 'l-segmented-thumb l-cut l-place-chip';
    thumb.setAttribute('aria-hidden', 'true');
    group.prepend(thumb);
  }
  mark = liquidMark(thumb, {vertical: false, cut: tokens.cut.segment, paint: box => splitInks(group, box)});
  marks.set(group, mark);
  return mark;
}

function placeThumb(group, animate = true) {
  const segment = group.querySelector(':scope > .l-segment[aria-checked="true"]');
  if (!segment || !segment.offsetWidth) return;
  markOf(group).place({x: segment.offsetLeft, y: segment.offsetTop, width: segment.offsetWidth, height: segment.offsetHeight}, segment, {animate});
}

export function selectSegment(group, segment, {notify = true, focus = false} = {}) {
  const segments = segmentsOf(group);
  const index = segments.indexOf(segment);
  if (index < 0) return;
  segments.forEach((candidate, position) => {
    candidate.setAttribute('aria-checked', String(position === index));
    candidate.tabIndex = position === index ? 0 : -1;
  });
  group.style.setProperty('--l-segment-count', String(segments.length));
  group.style.setProperty('--l-segment-index', String(index));
  group.dataset.value = segment.dataset.value || segment.textContent.trim();
  placeThumb(group, notify);
  if (focus) segment.focus();
  if (!notify) return;
  group.dataset.lSelectionReady = 'true';
  emit(group, 'input');
  emit(group, 'change');
}

function nextSegment(group, current, key) {
  const segments = segmentsOf(group).filter(enabled);
  if (!segments.length) return null;
  if (key === 'Home') return segments[0];
  if (key === 'End') return segments.at(-1);
  const step = key === 'ArrowLeft' || key === 'ArrowUp' ? -1 : 1;
  const index = segments.indexOf(current);
  return segments[(index + step + segments.length) % segments.length];
}

register('segmented', root => {
  const groups = all(root, '.l-segmented');
  groups.forEach(group => {
    if (!group.hasAttribute('role')) group.setAttribute('role', 'radiogroup');
    segmentsOf(group).forEach(segment => {
      if (!segment.hasAttribute('role')) segment.setAttribute('role', 'radio');
    });
    markOf(group);
    const segments = segmentsOf(group);
    const initial = segments.find(segment => segment.getAttribute('aria-checked') === 'true') || segments[0];
    if (initial) selectSegment(group, initial, {notify: false});
  });

  // a segment's width is only true once the faces have loaded and the group has its size
  const documentRoot = root.nodeType === Node.DOCUMENT_NODE ? root : root.ownerDocument;
  const Resize = documentRoot.defaultView?.ResizeObserver;
  if (Resize) {
    const observer = new Resize(entries => entries.forEach(entry => placeThumb(entry.target)));
    groups.forEach(group => observer.observe(group));
  }
  documentRoot.fonts?.ready.then(() => groups.forEach(group => placeThumb(group)));
  root.addEventListener('lithic:design', () => groups.forEach(group => placeThumb(group, false)));

  root.addEventListener('click', event => {
    const segment = event.target.closest('.l-segment');
    const group = segment?.closest('.l-segmented');
    if (!group || blocked(group) || !enabled(segment) || segment.getAttribute('aria-checked') === 'true') return;
    selectSegment(group, segment);
  });

  root.addEventListener('keydown', event => {
    if (!KEYS.has(event.key)) return;
    const segment = event.target.closest('.l-segment');
    const group = segment?.closest('.l-segmented');
    if (!group || blocked(group)) return;
    const next = nextSegment(group, segment, event.key);
    event.preventDefault();
    if (next && next !== segment) selectSegment(group, next, {focus: true});
  });
});
