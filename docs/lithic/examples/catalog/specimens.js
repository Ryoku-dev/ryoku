import qmlControls from '../qml/pages/Controls.qml?raw';
import qmlLists from '../qml/pages/Lists.qml?raw';
import qmlOverlays from '../qml/pages/Overlays.qml?raw';
import gioControls from '../gio/page_controls.go?raw';
import gioLists from '../gio/page_lists.go?raw';
import gioOverlays from '../gio/page_overlays.go?raw';
import terminal from '../term/main.go?raw';

export const entries = [
  { id: 'placard', group: 'Surfaces', name: 'Placard', description: 'Confirm a change without interrupting the work. Keep Undo close to the message.', family: 'overlays', html: `
<button type="button" class="l-plaque l-gold" id="pin">Pin sampler</button>
<div class="specimen-notices" aria-live="polite">
  <div class="l-placard-stack">
    <div class="l-placard l-cut l-spatial-placard" id="pinned" data-l-autoclose hidden>
      <span class="l-placard-message">Sampler pinned</span>
      <button type="button" class="l-placard-action l-cut" data-l-placard-close="undo">Undo</button>
      <span class="l-placard-blade" aria-hidden="true"></span>
    </div>
  </div>
</div>
<script type="module">
const trigger = document.querySelector('#pin');
trigger.addEventListener('click', () => {
  trigger.disabled = true;
  trigger.textContent = 'Pinned';
  trigger.dispatchEvent(new CustomEvent('lithic:placard-show', {bubbles: true, detail: {target: 'pinned'}}));
});
document.querySelector('#pinned').addEventListener('lithic:placard-dismiss', ({detail}) => {
  if (detail.reason !== 'action') return;
  trigger.disabled = false;
  trigger.textContent = 'Pin sampler';
  trigger.focus();
});
</script>` },
  { id: 'picker', group: 'Surfaces', name: 'Dropdown', description: 'Unfold a short list at its trigger. Use the arrow keys to move and Enter to choose.', family: 'overlays', html: `
<button type="button" class="l-picker l-cut" data-l-popover="paper">
  <span class="l-picker-label">Paper</span>
  <span class="l-picker-value">Stone</span>
  <span class="l-glyph" aria-hidden="true">expand_more</span>
</button>
<div class="l-popover l-menu l-cut l-spatial-popover" role="listbox" aria-label="Paper" id="paper">
  <button type="button" class="l-menu-item" role="option" aria-selected="true">Stone</button>
  <button type="button" class="l-menu-item" role="option" aria-selected="false">Bone</button>
  <button type="button" class="l-menu-item" role="option" aria-selected="false">Ink</button>
</div>` },
  { id: 'drawer', group: 'Surfaces', name: 'Drawer', description: 'Bring related detail in from the side without navigating away. Escape returns you to the opener.', family: 'overlays', native: false, html: `
<button type="button" class="l-plaque l-line" data-l-dialog="drawer">Inspect paper</button>
<dialog class="l-dialog l-cut l-spatial-drawer" id="drawer" aria-labelledby="drawer-title">
  <h2 class="l-dialog-title" id="drawer-title">Paper</h2>
  <div class="l-dialog-body">The ground is the sheet. Raised planes and fields borrow from the same tonal ladder.</div>
  <div class="l-dialog-actions"><button class="l-plaque l-quiet" data-l-dialog-close="done">Done</button></div>
</dialog>` },
  { id: 'list', group: 'Surfaces', name: 'Liquid list', description: 'Move one chamfered fill between rows. The words and their hitboxes do not move.', family: 'lists', native: false, html: `
<div class="l-spatial-list" role="group" aria-label="Print stock">
  <div class="l-spatial-selection l-spatial-shape" aria-hidden="true"></div>
  <button type="button" aria-pressed="true">Stone</button>
  <button type="button" aria-pressed="false">Bone</button>
  <button type="button" aria-pressed="false">Ink</button>
</div>
<script type="module">
import {createSpatialSelection} from '/library/web/spatial-selection.js';
const list = document.querySelector('.l-spatial-list');
const reduced = matchMedia('(prefers-reduced-motion: reduce)');
const motion = createSpatialSelection(list, list.firstElementChild, () => reduced.matches || document.documentElement.hasAttribute('data-l-reduce'));
reduced.addEventListener('change', motion.settle);
list.addEventListener('click', event => {
  const next = event.target.closest('button');
  if (!next || next.getAttribute('aria-pressed') === 'true') return;
  list.querySelector('[aria-pressed="true"]').setAttribute('aria-pressed', 'false');
  next.setAttribute('aria-pressed', 'true');
  motion.select(next);
});
</script>` },
  { id: 'radio', group: 'Controls', name: 'Radio group', description: 'Keep short alternatives visible, with one value checked. Uses native radio keyboard behavior.', family: 'controls', native: false, html: `
<fieldset class="l-spatial-radio">
  <legend>Print finish</legend>
  <label><input type="radio" name="finish" value="matte" checked> Matte</label>
  <label><input type="radio" name="finish" value="satin"> Satin</label>
  <label><input type="radio" name="finish" value="gloss"> Gloss</label>
</fieldset>` },
  { id: 'slider', group: 'Controls', name: 'Slider', description: 'Adjust a value directly. The handle reacts to the gesture without delaying the value.', family: 'controls', html: `
<div class="l-spatial-value">
  <label for="level">Ink level</label><output for="level" id="reading">40%</output>
  <input type="range" id="level" min="0" max="100" value="40">
</div>
<script type="module">
const input = document.querySelector('#level');
const reading = document.querySelector('#reading');
input.addEventListener('input', () => { reading.value = input.value + '%'; });
</script>` },
  { id: 'dial', group: 'Controls', name: 'Dial', description: 'Use a rotary readout for a value with a meaningful angle. Drag the range or use arrow keys to turn it.', family: 'controls', native: false, html: `
<div class="l-spatial-value">
  <div class="l-spatial-dial" aria-hidden="true"><span></span></div>
  <label for="angle">Cut angle</label><output for="angle" id="angle-value">45°</output>
  <input type="range" id="angle" min="0" max="90" value="45" aria-valuetext="45 degrees">
</div>
<script type="module">
const input = document.querySelector('#angle');
const dial = document.querySelector('.l-spatial-dial');
const reading = document.querySelector('#angle-value');
input.addEventListener('input', () => {
  dial.style.setProperty('--angle', (3 * input.value - 135) + 'deg');
  reading.value = input.value + '°';
  input.setAttribute('aria-valuetext', input.value + ' degrees');
});
</script>` },
  { id: 'loader', group: 'Controls', name: 'Loader', description: 'A moving blade signals that work is pending. Reduced motion leaves the same status without motion.', family: 'lists', html: `
<button type="button" class="l-plaque l-line" id="load">Run sample</button>
<div class="l-spatial-loader" role="status" id="load-state">Ready</div>
<script type="module">
const button = document.querySelector('#load');
const status = document.querySelector('#load-state');
button.addEventListener('click', () => {
  button.disabled = true;
  status.textContent = 'Printing sample';
  status.dataset.working = '';
  setTimeout(() => {
    delete status.dataset.working;
    status.textContent = 'Sample printed';
    button.disabled = false;
  }, 1800);
});
</script>` },
];

export const platforms = ['Web', 'QML', 'Gio', 'Terminal'];
const families = {
  QML: {overlays: qmlOverlays, controls: qmlControls, lists: qmlLists},
  Gio: {overlays: gioOverlays, controls: gioControls, lists: gioLists},
};
export function nativeSource(platform, entry) {
  return platform === 'Terminal' ? terminal : families[platform][entry.family];
}
