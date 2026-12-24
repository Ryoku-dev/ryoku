// The window's words: what main answers on studio:words:get is in force, a missing word is its
// English key, the arguments land where the translation puts them, and a change main sends on
// studio:words:changed switches the words, the direction and the page's lang and dir at once,
// and draws again every component that calls useWords.
import assert from "node:assert/strict";
import { readdirSync, readFileSync } from "node:fs";
import { test } from "node:test";
import { setImmediate as tick } from "node:timers/promises";

// the preload's own channel check, read from it: a name it would refuse is refused here too
const preload = readFileSync(new URL("../electron/preload.cts", import.meta.url), "utf8");
const CHANNEL = new RegExp(/const CHANNEL = \/(.+)\/;/.exec(preload)![1]);
function named(channel: string): string {
  if (!CHANNEL.test(channel)) throw new Error(`Not a Card Studio channel: ${channel}`);
  return channel;
}

// a stand-in for the preload's window.studio and for the page's root element
const heard = new Map<string, (payload: unknown) => void>();
const page = { lang: "en", dir: "ltr" };
const spanish = { lang: "es", dir: "ltr", words: { Save: "Guardar", Home: "Carpeta personal", "Home\u0004page": "Inicio", "%1 of %2": "%2 de %1", "Ready in %1 minutes": "Listo en %1 minutos" } };
Object.assign(globalThis, {
  document: { documentElement: page },
  window: {
    // react-dom reads it once it commits; nothing else of a page is needed below
    HTMLIFrameElement: class {},
    studio: {
      on(channel: string, receive: (payload: unknown) => void) {
        heard.set(named(channel), receive);
        return () => heard.delete(channel);
      },
      async invoke(channel: string) {
        assert.ok(heard.has("studio:words:changed"), "it listens before it asks");
        return named(channel) === "studio:words:get" ? { ok: true, value: spanish } : { ok: false, error: { kind: "error", message: "no" } };
      },
    },
  },
});
const { tr, useWords, wordsDir } = await import("../src/shared/i18n.ts");
const change = (words: unknown) => heard.get("studio:words:changed")!(words);

test("the words main answers are in force once it answers", async () => {
  await tick();
  assert.equal(tr("Save"), "Guardar");
  assert.equal(wordsDir(), "ltr");
  assert.deepEqual(page, { lang: "es", dir: "ltr" });
});

test("a missing word is its English key; %1..%9 are the arguments, in the translation's order", () => {
  assert.equal(tr("Open"), "Open");
  assert.deepEqual([tr("Home\u0004page"), tr("Save\u0004verb"), tr("Open\u0004state")], ["Inicio", "Guardar", "Open"], "one sense of a word, then the plain word");
  assert.equal(tr("constructor"), "constructor");
  assert.equal(tr("Ready in %1 minutes", 5), "Listo en 5 minutos");
  assert.equal(tr("%1 of %2", 3, 7), "7 de 3");
  // an argument is never read again for placeholders, and a missing one stays as written
  assert.equal(tr("%1 of %2", "%2", "x"), "x de %2");
  assert.equal(tr("%1 and %3 of %9", "a"), "a and %3 of %9");
});

test("a language change from main switches the words, the direction and the page", () => {
  change({ lang: "ar", dir: "rtl", words: { Save: "حفظ" } });
  assert.equal(tr("Save"), "حفظ");
  assert.equal(tr("%1 of %2", 3, 7), "3 of 7");
  assert.equal(wordsDir(), "rtl");
  assert.deepEqual(page, { lang: "ar", dir: "rtl" });
  change({ lang: "pt_BR", dir: "ltr", words: {} });
  assert.deepEqual(page, { lang: "pt-BR", dir: "ltr" });
  assert.equal(tr("Save"), "Save");
});

test("a component that calls useWords draws again on a language change, until it unmounts", async () => {
  const { act, createElement } = await import("react");
  const { createRoot } = await import("react-dom/client");
  Object.assign(globalThis, { IS_REACT_ACT_ENVIRONMENT: true });
  const drawn: string[] = [];
  function Label() {
    useWords();
    drawn.push(tr("Save"));
    return null;
  }
  change(spanish);
  // a component that draws no elements needs only these of the element it mounts in
  const root = createRoot({
    nodeType: 1, tagName: "DIV", namespaceURI: "http://www.w3.org/1999/xhtml", ownerDocument: null,
    addEventListener() {}, removeEventListener() {},
  } as unknown as Element);
  await act(() => root.render(createElement(Label)));
  await act(() => change({ lang: "de", dir: "ltr", words: { Save: "Speichern" } }));
  await act(() => root.unmount());
  await act(() => change(spanish));
  assert.deepEqual(drawn, ["Guardar", "Speichern"]);
});

test("a preload that refuses the words' channels leaves English, not a page that fails to load", async () => {
  const studio = window.studio;
  const refuse = (channel: string) => { throw new Error(`Not a Card Studio channel: ${channel}`); };
  Object.assign(window, { studio: { on: refuse, invoke: async (channel: string) => refuse(channel) } });
  try {
    // a fresh copy of the module, as a page loads it
    const fresh: typeof import("../src/shared/i18n.ts") = await import(new URL("../src/shared/i18n.ts?refused", import.meta.url).href);
    await tick();
    assert.equal(fresh.tr("Save"), "Save");
    assert.equal(fresh.wordsDir(), "ltr");
  } finally {
    Object.assign(window, { studio });
  }
});

// The rail draws each section's title as it is, so a plain string stays English in every language,
// and sync.py extract finds only literal tr("...") calls.
test("every section names its title through a literal tr() call", () => {
  const sections = new URL("../src/sections/", import.meta.url);
  for (const entry of readdirSync(sections, { withFileTypes: true }).filter(entry => entry.isDirectory())) {
    const text = readFileSync(new URL(`${entry.name}/index.tsx`, sections), "utf8");
    assert.match(text, /\bget title\(\)\s*\{\s*return tr\("[^"]+"\)/, entry.name);
  }
});
