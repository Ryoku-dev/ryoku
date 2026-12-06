export function createSpatialSelection(list, selectionInk, reduced, {
  rate = () => 1,
  duration = distance => Math.min(320, 220 + distance / 2),
  sticky = false,
} = {}) {
  let glide;
  function settleSelection() {
    glide?.cancel();
    glide = undefined;
    list.removeAttribute('data-gliding');
  }
  function moveSelection(row) {
    const style = getComputedStyle(selectionInk);
    const from = style.transform === 'none' ? new DOMMatrixReadOnly() : new DOMMatrixReadOnly(style.transform);
    const liquid = style.getPropertyValue('--liquid');
    const to = row.offsetTop;
    selectionInk.style.height = `${row.offsetHeight}px`;
    selectionInk.style.transform = `translateY(${to}px)`;
    settleSelection();
    const distance = to - from.f;
    if (reduced()) return;
    const start = {transform: from.toString(), '--liquid': liquid};
    const end = {transform: `translateY(${to}px)`, '--liquid': 0};
    if (Math.abs(distance) < 1 && (!sticky || Math.abs(from.d - 1) < .01)) return;
    const frames = sticky
      ? rubberFrames(start, end, from, to, row.offsetHeight)
      : [
        {...start, easing: 'cubic-bezier(.22,.55,.33,1)'},
        {transform: `translateY(${from.f + distance * .48}px) scale(.94, ${Math.min(1.65, 1.22 + Math.abs(distance) / 400)})`, '--liquid': 1, offset: .36, easing: 'cubic-bezier(.15,.55,.28,1)'},
        end,
      ];
    list.setAttribute('data-gliding', '');
    glide = selectionInk.animate(frames, {id: 'lithic-selection', duration: duration(Math.abs(distance))});
    glide.playbackRate = rate();
    const active = glide;
    active.onfinish = () => { if (active === glide) settleSelection(); };
  }
  return {
    select: moveSelection,
    settle: settleSelection,
    pace() { if (glide?.playState === 'running') glide.updatePlaybackRate(rate()); },
  };
}

function rubberFrames(start, end, from, to, height) {
  const distance = to - from.f;
  if (Math.abs(distance) < 1) return [start, end];
  const down = distance > 0;
  const travel = Math.abs(distance);
  const lead = down ? from.f + from.d * height : from.f;
  const tail = down ? from.f : from.f + from.d * height;
  const landing = down ? to + height : to;
  const trailing = down ? to : to + height;
  const sign = down ? 1 : -1;
  const frame = (front, back, width, liquid, offset, easing) => ({
    transform: `translateY(${down ? back : front}px) scale(${width}, ${Math.abs(front - back) / height})`,
    '--liquid': liquid, offset, easing,
  });
  // Pull the front loose first, then let the tail catch up after the front lands.
  return [
    {...start, easing: 'cubic-bezier(.24,0,.3,1)'},
    frame(lead + (landing - lead) * Math.min(.82, 48 / travel), tail + sign * 2, .95, 1, .28, 'cubic-bezier(.36,.03,.33,1)'),
    frame(landing, trailing - sign * Math.min(24, travel * .45), .97, .68, .62, 'cubic-bezier(.15,.72,.34,1)'),
    frame(landing, trailing + sign * 5, 1, .22, .84, 'cubic-bezier(.22,0,.36,1)'),
    end,
  ];
}
