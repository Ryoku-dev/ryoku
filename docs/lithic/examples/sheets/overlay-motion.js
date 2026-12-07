import {applyRoles, rolesFromPalette} from '../../library/web/palette.js';
import {liquidMark} from '../../library/web/spatial.js';
import tokens from '../../library/web/tokens.js';
import {mountReview} from './motion-review.js';

const mode = document.querySelector('#mode');
const compare = document.querySelector('#compare');
const reduce = document.querySelector('#reduce');
const slow = document.querySelector('#slow');
const placement = document.querySelector('#placement');
const systemMotion = matchMedia('(prefers-reduced-motion: reduce)');
const check = '<svg viewBox="0 0 20 20" aria-hidden="true"><path d="m4 10 4 4 8-8"/></svg>';
const studies = {
  drawer: ['Slide and fade', 'Swells out, then pulls in to close', 'Watch the centre retreat before the shoulders. The panel stays attached to the frame.'],
  dropdown: ['Fade in place', 'Unfurls from the trigger, then curls back', 'Use Simulate bottom edge to flip the reveal. The option rows stay still.'],
  dialog: ['Appears in place', 'Grows from its opener and returns to it', 'Open both for the comparison, or choose either Review key button. Escape can reverse the motion before it finishes.'],
  list: ['Selection snaps to the next row', 'The front pulls away; the tail snaps into place', 'Try the next row, then jump across the list. Watch the trailing edge hold, stretch and catch up.'],
};
let study = 'drawer';
let nearEdge = false;
let manualReduce = false;
let specimens = [];
let selectedRow = 0;
let listSelection;
const review = mountReview({reduced: () => reduce.checked, rate: motionRate});

function setMode(value) {
  applyRoles(rolesFromPalette({}, {mode: value}));
  mode.textContent = value === 'dark' ? 'Light mode' : 'Dark mode';
}

function syncCompare() {
  const open = specimens.some(specimen => specimen.open);
  compare.textContent = open ? 'Close both' : 'Open both';
}

function motionRate() {
  return slow.checked ? 1 / 3 : 1;
}

function mountList() {
  const list = document.querySelector('#after .study-list');
  const mark = liquidMark(list.querySelector('.list-ink'), {cut: tokens.cut.overlay, rate: motionRate, reduced: () => reduce.checked});
  const place = (row, animate = true) => mark.place({x: row.offsetLeft, y: row.offsetTop, width: row.offsetWidth, height: row.offsetHeight}, row, {animate});
  listSelection = {settle: mark.settle, pace: mark.pace};
  const groups = [...document.querySelectorAll('.study-list')].map(group => [...group.querySelectorAll('.list-row')]);
  place(groups[1][selectedRow], false);
  function select(index) {
    selectedRow = index;
    for (const rows of groups) rows.forEach((row, i) => row.setAttribute('aria-pressed', String(i === index)));
    place(groups[1][index]);
  }
  for (const rows of groups) rows.forEach((row, i) => {
    row.addEventListener('click', () => { if (i !== selectedRow) select(i); });
    row.addEventListener('keydown', event => {
      const next = {ArrowDown: (i + 1) % rows.length, ArrowUp: (i + rows.length - 1) % rows.length, Home: 0, End: rows.length - 1}[event.key];
      if (next === undefined) return;
      event.preventDefault();
      rows[next].focus();
      if (next !== selectedRow) select(next);
    });
  });
  return () => select((selectedRow + 1) % groups[1].length);
}

function mount(stage) {
  mountTemplate(stage);
  const drawer = study === 'drawer';
  const surface = stage.querySelector('.surface');
  const trigger = stage.querySelector('.trigger');
  const scene = stage.querySelector('.scene');
  const shade = stage.querySelector('.shade');
  const options = [...surface.querySelectorAll('.choice')];
  let animation;
  let open = false;
  let focusTarget;
  let selected = 0;

  surface.id = `${stage.id}-surface`;
  trigger.setAttribute('aria-controls', surface.id);
  if (drawer) {
    surface.querySelector('h3').id = `${stage.id}-details`;
    surface.setAttribute('aria-labelledby', `${stage.id}-details`);
  }
  surface.inert = true;

  function select(index) {
    selected = index;
    options.forEach((option, i) => {
      option.setAttribute('aria-selected', String(i === selected));
      option.querySelector('svg')?.remove();
      if (i === selected) option.insertAdjacentHTML('beforeend', check);
    });
    const label = options[index].textContent;
    trigger.querySelector('span').textContent = label;
    trigger.setAttribute('aria-label', `Print finish: ${label}`);
  }
  if (options.length) select(0);

  function finish() {
    animation?.cancel();
    animation = undefined;
    if (open) {
      surface.inert = false;
      if (document.activeElement === trigger) focusTarget?.focus({preventScroll: true});
      if (drawer) scene.inert = true;
      focusTarget = undefined;
    } else {
      surface.hidden = true;
      if (shade) shade.hidden = true;
    }
  }

  function setOpen(value, target) {
    if (value === open) return;
    open = value;
    focusTarget = target;
    trigger.setAttribute('aria-expanded', String(open));
    if (open) {
      surface.hidden = false;
      if (shade) shade.hidden = false;
      if (!drawer && !animation) {
        const bounds = trigger.getBoundingClientRect();
        const stageBounds = stage.getBoundingClientRect();
        surface.toggleAttribute('data-up', stageBounds.bottom - bounds.bottom < surface.offsetHeight + 2 && bounds.top - stageBounds.top > stageBounds.bottom - bounds.bottom);
      }
    } else {
      scene.inert = false;
      if (surface.contains(document.activeElement)) trigger.focus({preventScroll: true});
      surface.inert = true;
    }
    syncCompare();
    if (reduce.checked) {
      finish();
      return;
    }

    const style = animation ? getComputedStyle(stage) : null;
    const after = stage.id === 'after';
    const from = style ? Number(style.getPropertyValue('--reveal')) : Number(!open);
    const direction = open ? 1 : -1;
    const bend = after && style ? Number(style.getPropertyValue('--bend')) : direction;
    const to = Number(open);
    const distance = Math.abs(to - from);
    animation?.cancel();
    animation = undefined;
    if (distance === 0) {
      finish();
      return;
    }

    const duration = drawer ? (open ? 540 : 480) : (open ? 440 : 380);
    const frames = [{'--reveal': from}];
    if (after) {
      frames[0]['--bend'] = bend;
      if (bend !== direction) frames.push({offset: .24, '--bend': direction});
    }
    frames.push({'--reveal': to, ...(after && {'--bend': direction})});
    animation = stage.animate(frames, {
      id: `${stage.id}-overlay`,
      duration: duration * Math.sqrt(distance),
      easing: open ? 'cubic-bezier(.23,.72,.28,1)' : 'cubic-bezier(.55,.02,.72,.55)',
      fill: 'both',
    });
    animation.playbackRate = motionRate();
    const active = animation;
    animation.onfinish = () => {
      if (animation === active) finish();
    };
  }

  trigger.addEventListener('click', () => setOpen(!open, drawer ? surface.querySelector('.close') : options[selected]));
  trigger.addEventListener('keydown', event => {
    if (!drawer && ['ArrowDown', 'ArrowUp'].includes(event.key)) {
      event.preventDefault();
      const next = event.key === 'ArrowUp' ? options.at(-1) : options[selected];
      if (open && !surface.inert) next.focus({preventScroll: true});
      else if (open) focusTarget = next;
      else setOpen(true, next);
    }
  });
  if (drawer) {
    shade.addEventListener('click', () => setOpen(false));
    surface.querySelectorAll('.close').forEach(button => button.addEventListener('click', () => setOpen(false)));
  } else {
    options.forEach((option, i) => option.addEventListener('click', () => {
      select(i);
      setOpen(false);
    }));
    surface.addEventListener('keydown', event => {
      const index = options.indexOf(document.activeElement);
      const next = {ArrowDown: (index + 1) % options.length, ArrowUp: (index + options.length - 1) % options.length, Home: 0, End: options.length - 1}[event.key];
      if (next !== undefined) {
        event.preventDefault();
        options[next].focus({preventScroll: true});
      }
    });
    surface.addEventListener('focusout', event => {
      if (event.relatedTarget && !surface.contains(event.relatedTarget) && event.relatedTarget !== trigger) setOpen(false);
    });
  }
  return {
    stage, setOpen, get open() { return open; },
    pace() { if (animation?.playState === 'running') animation.updatePlaybackRate(motionRate()); },
    settle() { animation?.cancel(); animation = undefined; finish(); },
    discard() { animation?.cancel(); },
  };
}
function mountTemplate(stage) {
  stage.replaceChildren(document.querySelector(`#${study}-template`).content.cloneNode(true));
}


function showStudy() {
  for (const specimen of specimens) specimen.discard();
  specimens = [];
  listSelection?.settle();
  listSelection = undefined;
  const [before, after, note] = studies[study];
  document.querySelector('#before-summary').textContent = before;
  document.querySelector('#after-summary').textContent = after;
  document.querySelector('#study-note').textContent = note;
  placement.hidden = study !== 'dropdown';
  placement.setAttribute('aria-pressed', String(nearEdge));
  const stages = [...document.querySelectorAll('.stage')];
  for (const stage of stages) stage.toggleAttribute('data-near-edge', study === 'dropdown' && nearEdge);
  if (study === 'dialog' || study === 'list') {
    for (const stage of stages) mountTemplate(stage);
    if (study === 'dialog') {
      for (const stage of stages) {
        const trigger = stage.querySelector('.trigger');
        trigger.addEventListener('click', () => review.open(stage.id, trigger, trigger));
      }
      compare.textContent = 'Compare dialogs';
      compare.onclick = () => review.open('both', compare, stages[1].querySelector('.trigger'));
    } else {
      selectedRow = 0;
      compare.textContent = 'Select next on both';
      compare.onclick = mountList();
    }
    return;
  }
  specimens = stages.map(mount);
  compare.onclick = () => {
    const open = !specimens.some(specimen => specimen.open);
    for (const specimen of specimens) specimen.setOpen(open);
  };
  syncCompare();
}

function syncReducedMotion() {
  reduce.disabled = systemMotion.matches;
  reduce.checked = manualReduce || systemMotion.matches;
  slow.disabled = reduce.checked;
  if (reduce.checked) {
    specimens.forEach(specimen => specimen.settle());
    listSelection?.settle();
    review.settle();
  }
}

mode.addEventListener('click', () => setMode(document.documentElement.dataset.lMode === 'dark' ? 'light' : 'dark'));
reduce.addEventListener('change', () => { manualReduce = reduce.checked; syncReducedMotion(); });
slow.addEventListener('change', () => {
  specimens.forEach(specimen => specimen.pace());
  listSelection?.pace();
  review.pace();
});
systemMotion.addEventListener('change', syncReducedMotion);
for (const button of document.querySelectorAll('[data-study]')) {
  button.addEventListener('click', () => {
    if (study === button.dataset.study) return;
    study = button.dataset.study;
    document.querySelectorAll('[data-study]').forEach(item => item.setAttribute('aria-pressed', String(item === button)));
    showStudy();
  });
}
placement.addEventListener('click', () => { nearEdge = !nearEdge; showStudy(); });
document.addEventListener('keydown', event => {
  if (event.key !== 'Escape') return;
  const local = specimens.find(({stage}) => stage.contains(event.target));
  const open = (local?.open ? [local] : specimens).filter(specimen => specimen.open);
  if (!open.length) return;
  event.preventDefault();
  for (const specimen of open) specimen.setOpen(false);
});
document.addEventListener('pointerdown', event => {
  if (study !== 'dropdown' || event.target.closest('.study-controls, .preferences')) return;
  if (!event.target.closest('.picker')) {
    for (const specimen of specimens) specimen.setOpen(false);
  }
});

setMode('dark');
showStudy();
syncReducedMotion();
