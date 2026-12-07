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
    <div class="l-placard l-cut" id="pinned" data-l-autoclose hidden>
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
<div class="l-popover l-menu l-cut" role="listbox" aria-label="Paper" id="paper">
  <button type="button" class="l-menu-item" role="option" aria-selected="true">Stone</button>
  <button type="button" class="l-menu-item" role="option" aria-selected="false">Bone</button>
  <button type="button" class="l-menu-item" role="option" aria-selected="false">Ink</button>
</div>` },
  { id: 'drawer', group: 'Surfaces', name: 'Drawer', description: 'Bring related detail in from the side without navigating away. Escape returns you to the opener.', family: 'overlays', native: false, html: `
<button type="button" class="l-plaque l-line" data-l-dialog="drawer">Inspect paper</button>
<dialog class="l-dialog l-cut l-drawer" id="drawer" aria-labelledby="drawer-title">
  <h2 class="l-dialog-title" id="drawer-title">Paper</h2>
  <div class="l-dialog-body">The ground is the sheet. Raised planes and fields borrow from the same tonal ladder.</div>
  <div class="l-dialog-actions"><button class="l-plaque l-quiet" data-l-dialog-close="done">Done</button></div>
</dialog>` },
  { id: 'list', group: 'Surfaces', name: 'Liquid list', description: 'Move one chamfered fill between rows. The words and their hitboxes do not move.', family: 'lists', html: `
<div class="l-row-list" aria-label="Print stock">
  <div class="l-row-list__items">
    <article class="l-tablet" role="option" aria-selected="true" data-value="stone"><span class="l-tablet__mark"></span><span class="l-tablet__copy"><span class="l-tablet__title">Stone</span><span class="l-tablet__facts">The ground and raised planes</span></span><span class="l-tablet__trailing"></span></article>
    <article class="l-tablet" role="option" aria-selected="false" data-value="bone"><span class="l-tablet__mark"></span><span class="l-tablet__copy"><span class="l-tablet__title">Bone</span><span class="l-tablet__facts">The ink a selection takes</span></span><span class="l-tablet__trailing"></span></article>
    <article class="l-tablet" role="option" aria-selected="false" data-value="ink"><span class="l-tablet__mark"></span><span class="l-tablet__copy"><span class="l-tablet__title">Ink</span><span class="l-tablet__facts">Words at full contrast</span></span><span class="l-tablet__trailing"></span></article>
  </div>
</div>` },
  { id: 'radio', group: 'Controls', name: 'Radio group', description: 'Keep short alternatives visible, with one value checked. Uses native radio keyboard behavior.', family: 'controls', native: false, html: `
<style>
.radio-group { border: 0; padding: 0; display: grid; gap: var(--lithic-space-s2); }
.radio-group legend { margin-bottom: var(--lithic-space-s2); color: var(--lithic-fg2); }
.radio-group label { display: flex; align-items: center; gap: var(--lithic-space-s2); min-height: 36px; cursor: pointer; }
.radio-group input { accent-color: var(--lithic-gold); margin: 0; width: 20px; height: 20px; }
.radio-group input:checked { animation: radio-settle 180ms cubic-bezier(.2, 0, 0, 1); }
@keyframes radio-settle { 0%, 100% { transform: scale(1); } 34% { transform: scale(.83); } }
</style>
<fieldset class="radio-group">
  <legend>Print finish</legend>
  <label><input type="radio" name="finish" value="matte" checked> Matte</label>
  <label><input type="radio" name="finish" value="satin"> Satin</label>
  <label><input type="radio" name="finish" value="gloss"> Gloss</label>
</fieldset>` },
  { id: 'slider', group: 'Controls', name: 'Slider', description: 'Adjust a value directly. The band swells with the gesture and settles without delaying the value.', family: 'controls', html: `
<label style="display: flex; align-items: center; gap: var(--lithic-space-s3)">
  <span>Ink level</span>
  <span class="l-slider-field"><input class="l-slider" type="range" min="0" max="100" value="40" aria-label="Ink level"><span class="l-slider-rail"><span class="l-slider-fill"></span></span></span>
  <output data-l-slider-value>40</output>
</label>` },
  { id: 'dial', group: 'Controls', name: 'Dial', description: 'Use a rotary readout for a value with a meaningful angle. Drag the range or use arrow keys to turn it.', family: 'controls', native: false, html: `
<style>
.dial-value { display: grid; grid-template-columns: 1fr auto; gap: var(--lithic-space-s2); width: min(19rem, 100%); }
.dial-value output { font-variant-numeric: tabular-nums; color: var(--lithic-fg2); }
.dial-value input { grid-column: 1 / -1; width: 100%; margin: 0; min-height: 32px; accent-color: var(--lithic-gold); cursor: ew-resize; }
.dial { grid-column: 1 / -1; display: grid; place-items: center; justify-self: center; width: 88px; aspect-ratio: 1; margin-bottom: var(--lithic-space-s2); background: var(--lithic-stone4); clip-path: polygon(29% 0, 71% 0, 100% 29%, 100% 71%, 71% 100%, 29% 100%, 0 71%, 0 29%); }
.dial span { width: 4px; height: 64px; background: linear-gradient(var(--lithic-gold) 12px, transparent 12px); transform: rotate(var(--angle, 0deg)); }
</style>
<div class="dial-value">
  <div class="dial" aria-hidden="true"><span></span></div>
  <label for="angle">Cut angle</label><output for="angle" id="angle-value">45°</output>
  <input type="range" id="angle" min="0" max="90" value="45" aria-valuetext="45 degrees">
</div>
<script type="module">
const input = document.querySelector('#angle');
const dial = document.querySelector('.dial');
const reading = document.querySelector('#angle-value');
input.addEventListener('input', () => {
  dial.style.setProperty('--angle', (3 * input.value - 135) + 'deg');
  reading.value = input.value + '°';
  input.setAttribute('aria-valuetext', input.value + ' degrees');
});
</script>` },
  { id: 'loader', group: 'Controls', name: 'Loader', description: 'A moving blade signals that work is pending. Reduced motion leaves the same status without motion.', family: 'lists', html: `
<button type="button" class="l-plaque l-line" id="load">Run sample</button>
<p role="status" id="load-state" style="display: flex; align-items: center; gap: var(--lithic-space-s2); color: var(--lithic-fg2)"><span class="l-working" aria-hidden="true" aria-busy="false"></span><span>Ready</span></p>
<div class="l-blade l-blade-progress" role="progressbar" aria-label="Printing sample" data-indeterminate="true" aria-busy="false" style="width: min(18rem, 100%)"></div>
<script type="module">
const button = document.querySelector('#load');
const status = document.querySelector('#load-state');
const busy = [status.querySelector('.l-working'), document.querySelector('.l-blade-progress')];
button.addEventListener('click', () => {
  button.disabled = true;
  status.lastElementChild.textContent = 'Printing sample';
  busy.forEach(element => element.setAttribute('aria-busy', 'true'));
  setTimeout(() => {
    busy.forEach(element => element.setAttribute('aria-busy', 'false'));
    status.lastElementChild.textContent = 'Sample printed';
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
