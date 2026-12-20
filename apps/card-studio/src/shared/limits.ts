// What the app was built for, from `ryoku-hub studio schema`. The shell compares it with the
// installed ryoku-hub at start and says so loudly when they differ; test/limits.test.ts pins it.

export const SCHEMA = {
  limits: {
    framesPerSecond: 12, layers: 64, pictures: 64, qmlBytes: 524288,
    submission: { contrast: 4.5, pixels: 64000000, storedBytes: 8388608 },
  },
  effects: ["aurora", "circuit", "diamond", "embers", "foil", "glitch", "hexgrid", "scan", "sweep"],
  kinds: ["icon", "image", "path", "qml", "shape", "text"],
  motions: ["blink", "bob", "bounce", "drift", "flicker", "float", "morph", "orbit", "pulse", "puppet", "shimmer", "spin", "sway", "wobble"],
  motionRanges: { amount: "0..2", phase: "0..1", speed: "1..4 whole turns a loop" },
  planes: {
    background: { size: [1260, 1760], movingSize: [630, 880] },
    frame: { size: [1260, 1760], movingSize: [630, 880] },
    emblem: { size: [512, 512], movingSize: [256, 256] },
    art0: { size: [1120, 780], movingSize: [560, 390] },
    art1: { size: [1120, 780], movingSize: [560, 390] },
    art2: { size: [1120, 780], movingSize: [560, 390] },
    art3: { size: [1120, 780], movingSize: [560, 390] },
  },
};
export const LIMITS = SCHEMA.limits;

// "path: expected X, ryoku-hub says Y" for every value that differs; lists compare whole
export function checkSchema(schema: unknown): string[] {
  const problems: string[] = [];
  const walk = (want: unknown, got: unknown, path: string) => {
    if (want && typeof want === "object" && !Array.isArray(want)) {
      for (const [key, value] of Object.entries(want)) walk(value, (got as Record<string, unknown> | undefined)?.[key], path ? `${path}.${key}` : key);
    } else if (JSON.stringify(want) !== JSON.stringify(got)) {
      problems.push(`${path}: expected ${JSON.stringify(want)}, ryoku-hub says ${JSON.stringify(got)}`);
    }
  };
  walk(SCHEMA, schema, "");
  return problems;
}
