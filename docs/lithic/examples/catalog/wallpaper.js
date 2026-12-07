const bins = 36;
const linear = Array.from({length: 256}, (_, i) => {
  const s = i / 255;
  return s <= .04045 ? s / 12.92 : ((s + .055) / 1.055) ** 2.4;
});

export function extractSeed(pixels) {
  const scores = new Float64Array(bins);
  const samples = new Int32Array(bins).fill(-1);
  const sampleQuality = new Float64Array(bins);
  let visible = 0;
  for (let i = 0; i < pixels.length; i += 4) {
    if (pixels[i + 3] < 192) continue;
    visible++;
    const r = linear[pixels[i]], g = linear[pixels[i + 1]], b = linear[pixels[i + 2]];
    const l = Math.cbrt(.4122214708*r + .5363325363*g + .0514459929*b);
    const m = Math.cbrt(.2119034982*r + .6806995451*g + .1073969566*b);
    const s = Math.cbrt(.0883024619*r + .2817188376*g + .6299787005*b);
    const L = .2104542553*l + .793617785*m - .0040720468*s;
    const a = 1.9779984951*l - 2.428592205*m + .4505937099*s;
    const v = .0259040371*l + .7827717662*m - .808675766*s;
    const chroma = Math.hypot(a,v);
    if (chroma < .035 || L < .16 || L > .98) continue;
    const hue = (Math.atan2(v,a) * bins / (2*Math.PI) + bins) % bins;
    const bin = Math.floor(hue);
    const quality = Math.min(chroma, .14) * (1 - .35 * Math.abs(L - .65));
    scores[bin] += .5 + quality / .28;
    if (quality > sampleQuality[bin]) {
      samples[bin] = i;
      sampleQuality[bin] = quality;
    }
  }
  let winner = 0, weight = 0;
  for (let i = 0; i < bins; i++) {
    const score = scores[i] + .6 * (scores[(i+1)%bins] + scores[(i+bins-1)%bins]);
    if (score > weight) { weight = score; winner = i; }
  }
  if (weight < .035 * visible || weight === 0) return null;
  const best = [winner, (winner+1)%bins, (winner+bins-1)%bins].reduce((a,b) => scores[a] >= scores[b] ? a : b);
  const offset = samples[best];
  return '#' + Array.from(pixels.subarray(offset, offset + 3), v => v.toString(16).padStart(2,'0')).join('');
}

export async function sampleWallpaper(file) {
  if (!file.type.startsWith('image/') || file.size > 20 * 1024 * 1024) throw new Error('Choose an image under 20 MB.');
  const image = await createImageBitmap(file);
  try {
    const scale = Math.min(1, 128 / Math.max(image.width, image.height));
    const canvas = document.createElement('canvas');
    canvas.width = Math.max(1, Math.round(image.width * scale));
    canvas.height = Math.max(1, Math.round(image.height * scale));
    const ctx = canvas.getContext('2d');
    ctx.drawImage(image, 0, 0, canvas.width, canvas.height);
    return extractSeed(ctx.getImageData(0, 0, canvas.width, canvas.height).data);
  } finally { image.close(); }
}
