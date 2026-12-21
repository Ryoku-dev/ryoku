// The app carries its own copies of Lithic's faces so it builds alone; they must stay the same files.
import assert from "node:assert/strict";
import { existsSync, readFileSync } from "node:fs";
import { join } from "node:path";
import { test } from "node:test";

const lithic = join(import.meta.dirname, "../../../docs/lithic/library/go/fonts");
const fonts = ["Geologica-Regular.ttf", "Geologica-Medium.ttf", "Geologica-Bold.ttf", "MartianMono-Regular.ttf", "MartianMono-Bold.ttf"];

test("the bundled fonts and their licenses match docs/lithic", { skip: !existsSync(lithic) && "no desktop checkout" }, () => {
  for (const font of fonts) assert.ok(readFileSync(join(import.meta.dirname, "../public/fonts", font)).equals(readFileSync(join(lithic, font))), font);
  for (const license of ["Geologica-OFL.txt", "MartianMono-OFL.txt"]) {
    assert.ok(readFileSync(join(import.meta.dirname, "../licenses", license)).equals(readFileSync(join(lithic, license))), license);
  }
});

// Geologica has no Arabic or Hebrew, and fontconfig's fallback for Arabic and Persian is Noto
// Nastaliq Urdu, too tall for the rail: every stack that starts with Geologica names these next.
test("the text stacks fall back to Noto Sans Arabic and Noto Sans Hebrew, not fontconfig's pick", () => {
  const css = readFileSync(join(import.meta.dirname, "../src/styles.css"), "utf8");
  const stacks = [...css.matchAll(/(?:font-family|--font-sans):\s*("Geologica",[^;]*);/g)].map(match => match[1]);
  assert.equal(stacks.length, 2);
  for (const stack of stacks) assert.match(stack, /^"Geologica", "Noto Sans Arabic", "Noto Sans Hebrew", /, stack);
});
