// Points for the scene harness (harness.ts), kept apart so a test can load them without the registry.
/** N synthetic points as Cosmos.cloud reads them: 8 base64 characters each, three position bytes
 *  and three colour bytes, on a fixed shell with a warm to cool gradient. Always the same. */
export function syntheticCloud(count: number): string {
  const n = Math.min(4096, Math.max(1, Math.floor(count) || 0));
  let seed = 12345, out = "";
  const next = () => (seed = (seed * 1664525 + 1013904223) >>> 0) / 4294967296;
  for (let i = 0; i < n; i++) {
    const z = next() * 2 - 1, angle = next() * Math.PI * 2, ring = Math.sqrt(1 - z * z), reach = 0.35 + next() * 0.65;
    const byte = (v: number) => Math.round(127.5 + 127 * v);
    const bytes = [byte(ring * Math.cos(angle) * reach), byte(z * reach), byte(ring * Math.sin(angle) * reach),
      Math.round(80 + 175 * (z + 1) / 2), Math.round(120 + 100 * next()), Math.round(255 - 175 * (z + 1) / 2)];
    const bits = bytes.reduce((all, b) => all * 256 + b, 0); // 48 bits, exact in a double
    for (let k = 7; k >= 0; k--) out += ALPHABET[Math.floor(bits / 2 ** (6 * k)) % 64];
  }
  return out;
}
const ALPHABET = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789+/";
