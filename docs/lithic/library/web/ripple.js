import {register} from './core.js';
import {styleOf} from './design.js';
import {reducedMotion} from './spatial.js';

const PRESSED = '.l-plaque, .l-icon-plaque, .l-segment, .l-filter, .l-tab, .l-menu-item, .l-new-plaque, .l-rail-destination, .l-tablet, .l-setting-row[data-l-activatable], .l-design-tile, .l-section-index__item, .l-recipe-press';
// a quick tap still shows its spread
const SHORTEST = 225;

// Spreads a press from where it landed over the part's own shape, and fades once it is let go.
function spread(part, at, style) {
  const box = part.getBoundingClientRect();
  const x = at ? at.x - box.left : box.width / 2;
  const y = at ? at.y - box.top : box.height / 2;
  const reach = Math.hypot(Math.max(x, box.width - x), Math.max(y, box.height - y));
  const layer = part.ownerDocument.createElement('span');
  layer.className = 'l-ripple';
  layer.setAttribute('aria-hidden', 'true');
  const drop = part.ownerDocument.createElement('span');
  Object.assign(drop.style, {left: `${x - reach}px`, top: `${y - reach}px`, width: `${2 * reach}px`, height: `${2 * reach}px`});
  layer.append(drop);
  part.append(layer);
  const {rippleGrow, rippleFade, curve} = style.motion;
  const grow = drop.animate({transform: ['scale(0.2)', 'scale(1.25)']}, {duration: rippleGrow, easing: `cubic-bezier(${curve})`, fill: 'forwards'});
  let gone = false;
  return () => {
    if (gone) return;
    gone = true;
    const left = Math.max(0, SHORTEST - (grow.currentTime ?? 0));
    layer.animate({opacity: [1, 0]}, {delay: left, duration: rippleFade, fill: 'both'}).finished.then(() => layer.remove(), () => layer.remove());
  };
}

register('ripple', root => {
  const usable = target => {
    const part = target.closest?.(PRESSED);
    if (!part || part.matches(':disabled, [aria-disabled="true"], [aria-busy="true"]')) return null;
    return styleOf(part).look.ripple && !reducedMotion(part) ? part : null;
  };
  root.addEventListener('pointerdown', event => {
    const part = event.button === 0 ? usable(event.target) : null;
    if (!part) return;
    const release = spread(part, {x: event.clientX, y: event.clientY}, styleOf(part));
    const view = part.ownerDocument.defaultView;
    const end = () => {
      release();
      for (const type of ['pointerup', 'pointercancel', 'dragend']) view.removeEventListener(type, end, true);
    };
    for (const type of ['pointerup', 'pointercancel', 'dragend']) view.addEventListener(type, end, true);
  });
  // a key press has no place of its own
  root.addEventListener('click', event => {
    const part = event.detail === 0 && event.isTrusted ? usable(event.target) : null;
    if (part) spread(part, null, styleOf(part))();
  });
});
