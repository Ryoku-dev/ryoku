import {register} from './core.js';
import {styleOf} from './design.js';

// The outline of a page and of its cards lights in the accent around the pointer (.l-edge-light).
// Any cut plane may ask for it with data-l-lit; nothing runs while the pointer is still.
const LIT = '.l-work-pane, .l-slab:not([data-tone]:not([data-tone="idle"])), [data-l-lit]';

register('edgelight', root => {
  const documentRoot = root.nodeType === 9 ? root : root.ownerDocument;
  const put = (sheet, x, y) => {
    const {edgeLight: reach} = styleOf(sheet).size;
    const box = sheet.getBoundingClientRect();
    const near = reach > 0 && x > box.left - reach && x < box.right + reach && y > box.top - reach && y < box.bottom + reach;
    sheet.toggleAttribute('data-l-light', near);
    if (!near) return;
    if (!sheet.querySelector(':scope > .l-edge-light')) {
      const light = documentRoot.createElement('span');
      light.className = 'l-edge-light';
      light.setAttribute('aria-hidden', 'true');
      sheet.append(light);
    }
    sheet.style.setProperty('--l-light-x', `${x - box.left}px`);
    sheet.style.setProperty('--l-light-y', `${y - box.top}px`);
  };
  documentRoot.addEventListener('pointermove', event => {
    if (event.pointerType === 'touch') return;
    for (const sheet of root.querySelectorAll(LIT)) put(sheet, event.clientX, event.clientY);
  }, {passive: true});
  documentRoot.documentElement.addEventListener('pointerleave', () => {
    for (const sheet of root.querySelectorAll('[data-l-light]')) sheet.removeAttribute('data-l-light');
  });
});
