const dialog = document.querySelector('#review-dialog');
const grid = dialog.querySelector('.review-grid');
const sheet = dialog.querySelector('.review-morph');
const label = sheet.querySelector('span');
const template = document.querySelector('#review-card-template');
const duration = 560;

export function mountReview({reduced, rate}) {
  const cards = ['before', 'after'].map(side => {
    const card = template.content.firstElementChild.cloneNode(true);
    card.dataset.review = side;
    card.querySelector('.review-caption').textContent = side === 'before' ? 'Before · Appears in place' : 'After · Grows from Review key';
    grid.append(card);
    return card;
  });
  const [before, after] = cards;
  const face = after.querySelector('.review-card');
  let anchor, restore, animation, closing;

  function setMoving(moving) {
    dialog.toggleAttribute('data-moving', moving);
    face.classList.toggle('l-spatial-shape', moving);
    grid.inert = moving;
  }

  function focusDone() {
    (after.hidden ? before : after).querySelector('[data-close]').focus({preventScroll: true});
  }

  function release() {
    animation?.cancel();
    animation = undefined;
    setMoving(false);
  }

  function finish() {
    if (closing) {
      dialog.close();
      release();
      anchor?.removeAttribute('data-morph-source');
      closing = false;
      restore.focus({preventScroll: true});
    } else {
      setMoving(false);
      focusDone();
    }
  }

  function begin(atEnd = false) {
    const from = anchor.getBoundingClientRect(), to = face.getBoundingClientRect();
    const source = getComputedStyle(anchor);
    for (const [name, value] of Object.entries({
      'from-x': from.left, 'from-y': from.top, 'from-right': from.right, 'from-bottom': from.bottom,
      'from-cut': parseFloat(source.getPropertyValue('--l-cut')),
      dx: to.left - from.left, dy: to.top - from.top, dr: to.right - from.right, db: to.bottom - from.bottom,
      dc: parseFloat(getComputedStyle(face).getPropertyValue('--l-cut')) - parseFloat(source.getPropertyValue('--l-cut')),
    })) dialog.style.setProperty(`--${name}`, `${value}px`);
    sheet.style.setProperty('--source-fill', getComputedStyle(anchor, '::before').backgroundColor);
    sheet.style.setProperty('--source-ink', source.color);
    label.textContent = anchor.textContent;
    anchor.setAttribute('data-morph-source', '');
    setMoving(true);
    const active = dialog.animate([{'--morph': 0}, {'--morph': 1}], {
      id: 'review-morph', duration, easing: 'cubic-bezier(.28,.11,.22,1)', fill: 'both',
    });
    active.playbackRate = rate();
    if (atEnd) active.currentTime = duration;
    animation = active;
    active.onfinish = () => { if (animation === active) finish(); };
  }

  function open(side, opener, source) {
    if (dialog.open) return;
    restore = opener;
    anchor = source;
    before.hidden = side === 'after';
    after.hidden = side === 'before';
    dialog.toggleAttribute('data-compare', side === 'both');
    if (!after.hidden && !reduced()) grid.inert = true;
    dialog.showModal();
    if (!after.hidden && !reduced()) begin();
    else focusDone();
  }

  function close() {
    if (closing) return;
    closing = true;
    if (after.hidden || reduced()) finish();
    else {
      if (!animation) begin(true);
      else if (animation.playState === 'finished') animation.playbackRate = rate();
      setMoving(true);
      animation.reverse();
    }
  }

  function settle() {
    if (!dialog.open) return;
    if (closing) finish();
    else if (animation) {
      release();
      anchor.removeAttribute('data-morph-source');
      focusDone();
    }
  }

  dialog.addEventListener('cancel', event => { event.preventDefault(); close(); });
  dialog.addEventListener('click', event => {
    if (event.target === dialog || event.target.closest('[data-close]')) close();
  });
  addEventListener('resize', settle);
  return {
    open, settle,
    pace() {
      if (animation?.playState === 'running') animation.updatePlaybackRate((closing ? -1 : 1) * rate());
    },
  };
}
