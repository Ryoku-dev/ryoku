// The window's words: what main answers on studio:words is in force, a missing word is its
// English key, the arguments land where the translation puts them, and a change main sends
// later switches the words, the direction and the page's lang and dir at once.
import assert from "node:assert/strict";
import { test } from "node:test";
import { setImmediate as tick } from "node:timers/promises";

// a stand-in for the preload's window.studio and for the page's root element
const heard = new Map<string, (payload: unknown) => void>();
const page = { lang: "en", dir: "ltr" };
const spanish = { lang: "es", dir: "ltr", words: { Save: "Guardar", "%1 of %2": "%2 de %1", "Ready in %1 minutes": "Listo en %1 minutos" } };
Object.assign(globalThis, {
  document: { documentElement: page },
  window: {
    studio: {
      on(channel: string, receive: (payload: unknown) => void) {
        heard.set(channel, receive);
        return () => heard.delete(channel);
      },
      async invoke(channel: string) {
        assert.ok(heard.has("studio:words"), "it listens before it asks");
        return channel === "studio:words" ? { ok: true, value: spanish } : { ok: false, error: { kind: "error", message: "no" } };
      },
    },
  },
});
const { tr, wordsDir } = await import("../src/shared/i18n.ts");

test("the words main answers are in force once it answers", async () => {
  await tick();
  assert.equal(tr("Save"), "Guardar");
  assert.equal(wordsDir(), "ltr");
  assert.deepEqual(page, { lang: "es", dir: "ltr" });
});

test("a missing word is its English key; %1..%9 are the arguments, in the translation's order", () => {
  assert.equal(tr("Open"), "Open");
  assert.equal(tr("constructor"), "constructor");
  assert.equal(tr("Ready in %1 minutes", 5), "Listo en 5 minutos");
  assert.equal(tr("%1 of %2", 3, 7), "7 de 3");
  // an argument is never read again for placeholders, and a missing one stays as written
  assert.equal(tr("%1 of %2", "%2", "x"), "x de %2");
  assert.equal(tr("%1 and %3 of %9", "a"), "a and %3 of %9");
});

test("a language change from main switches the words, the direction and the page", () => {
  heard.get("studio:words")!({ lang: "ar", dir: "rtl", words: { Save: "حفظ" } });
  assert.equal(tr("Save"), "حفظ");
  assert.equal(tr("%1 of %2", 3, 7), "3 of 7");
  assert.equal(wordsDir(), "rtl");
  assert.deepEqual(page, { lang: "ar", dir: "rtl" });
  heard.get("studio:words")!({ lang: "pt_BR", dir: "ltr", words: {} });
  assert.deepEqual(page, { lang: "pt-BR", dir: "ltr" });
  assert.equal(tr("Save"), "Save");
});
