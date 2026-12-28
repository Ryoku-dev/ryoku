// Main's words as I18n.qml finds them: the folder holding langs.json, shell.json's language
// folded through the table (else the system locale, else English), the generated catalogue over
// the shipped one, and every change followed live. Nothing here reads the owner's files.
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { mkdir, mkdtemp, rename, rm, writeFile } from "node:fs/promises";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { test } from "node:test";
import { setTimeout as sleep } from "node:timers/promises";
import { fold, registerWords, tr, type Words } from "../electron/i18n.mts";
import { fileFilter } from "../electron/files.mts";

const shipped = JSON.parse(readFileSync(new URL("../../../ryoku/i18n/langs.json", import.meta.url), "utf8"));
// the shipped table plus made-up rows for the languages these checks are written against
const table = JSON.stringify({
  ...shipped,
  languages: [...shipped.languages,
    { code: "ar", name: "Arabic", native: "العربية", dir: "rtl" },
    { code: "he", name: "Hebrew", native: "עברית", dir: "rtl" },
    { code: "fa", name: "Persian", native: "فارسی", dir: "rtl" },
    { code: "ja", name: "Japanese", native: "日本語", dir: "ltr" },
    { code: "zh_CN", name: "Chinese (Simplified)", native: "简体中文", dir: "ltr" }],
});
const langs = JSON.parse(table).languages;

// a machine of temporary folders: the catalogue, the data and config homes, a locale
async function machine(t: { after(fn: () => unknown): void }, env: Record<string, string> = {}) {
  const root = await mkdtemp(join(tmpdir(), "card-studio-i18n-"));
  t.after(() => rm(root, { recursive: true, force: true }));
  const place = { catalogue: join(root, "catalogue"), config: join(root, "config", "ryoku"), data: join(root, "data") };
  await mkdir(place.catalogue);
  await mkdir(place.config, { recursive: true });
  await mkdir(place.data);
  await writeFile(join(place.catalogue, "langs.json"), table);
  for (const name of ["LC_ALL", "LC_MESSAGES", "LANG", "LANGUAGE"]) delete process.env[name];
  Object.assign(process.env, { RYOKU_I18N_DIR: place.catalogue, XDG_CONFIG_HOME: join(root, "config"), XDG_DATA_HOME: place.data, ...env });
  return place;
}

// writes as the settings daemon does: a temporary file renamed over the real one
async function put(path: string, value: unknown) {
  await writeFile(`${path}.part`, JSON.stringify(value));
  await rename(`${path}.part`, path);
}

// registerWords with a stand-in for main's IPC: what studio:words:get answers, and what
// studio:words:changed carried
function start(t: { after(fn: () => unknown): void }) {
  let answer: () => unknown = () => undefined;
  const sent: Words[] = [];
  const stop = registerWords({
    handle(channel, fn) { assert.equal(channel, "studio:words:get"); answer = fn; },
    send(channel, words) { assert.equal(channel, "studio:words:changed"); sent.push(words); },
  });
  t.after(stop);
  return { now: () => answer() as Words, sent, stop };
}

async function until<T>(read: () => T, what: string): Promise<T> {
  for (const end = Date.now() + 3000; ; await sleep(25)) {
    const value = read();
    if (value) return value;
    if (Date.now() > end) throw new Error(`timed out waiting for ${what}`);
  }
}

test("a stored language is a code, an English or native name, or a regional spelling", () => {
  const cases: [string, string][] = [
    ["es", "es"], ["pt_BR", "pt_BR"], ["Spanish", "es"], ["Español", "es"], ["العربية", "ar"],
    ["Portuguese (Brazil)", "pt_BR"], ["Português (BR)", "pt_BR"], ["pt-BR", "pt_BR"], ["zh-CN", "zh_CN"],
    ["es-ES", "es"], ["es_MX", "es"], ["pt-PT", "pt_BR"], ["de_AT", "de"],
    // auto, nothing, a language Ryoku does not ship and a spelling I18n.qml does not match: ""
    ["auto", ""], ["Auto", ""], ["", ""], ["Klingon", ""], ["xx_YY", ""], ["spanish", ""], ["constructor", ""],
  ];
  for (const [stored, code] of cases) assert.equal(fold(stored, langs), code, stored);
  // the shipped table alone: the other Portuguese spellings mean the Brazilian row,
  // and a dropped language folds to nothing
  for (const [stored, code] of [["pt", "pt_BR"], ["pt-PT", "pt_BR"], ["Português", "pt_BR"], ["pl", ""], ["Polski", ""]] as [string, string][]) {
    assert.equal(fold(stored, shipped.languages), code, stored);
  }
  assert.equal(fold("es", []), "", "no table, no language");
});

test("the language is shell.json's, else the system locale's, else English", async t => {
  const cases: [unknown, Record<string, string>, string][] = [
    ["Español", { LANG: "ar_SA.UTF-8" }, "es"],
    ["zh-CN", {}, "zh_CN"],
    ["auto", { LANG: "pt_BR.UTF-8" }, "pt_BR"],
    ["Auto", { LANG: "es_MX.UTF-8@euro" }, "es"],
    ["", { LANG: "ar_SA.UTF-8" }, "ar"],
    [7, { LANG: "ar_SA.UTF-8" }, "ar"],
    ["Klingon", { LANG: "de_AT.UTF-8" }, "de"],
    // LC_ALL, then LC_MESSAGES, then LANG, as docs/i18n.md and the Go runtime read them; Go
    // does not read LANGUAGE either
    ["auto", { LC_ALL: "fr_FR.UTF-8", LC_MESSAGES: "de_DE.UTF-8", LANG: "es_ES.UTF-8" }, "fr"],
    ["auto", { LC_MESSAGES: "de_DE.UTF-8", LANG: "es_ES.UTF-8" }, "de"],
    ["auto", { LC_ALL: "", LANG: "es_ES.UTF-8" }, "es"],
    ["auto", { LANG: "es_ES.UTF-8", LANGUAGE: "de" }, "es"],
    ["auto", { LANG: "C.UTF-8" }, "en"],
    ["auto", { LC_ALL: "C", LANG: "es_ES.UTF-8" }, "en"],
    ["auto", {}, "en"],
  ];
  for (const [stored, env, lang] of cases) {
    const place = await machine(t, env);
    await put(join(place.config, "shell.json"), { language: stored, theme: "dark" });
    const { now, stop } = start(t);
    assert.equal(now().lang, lang, `${JSON.stringify(stored)} ${JSON.stringify(env)}`);
    stop();
  }
  // no shell.json at all
  await machine(t, { LANG: "es_ES.UTF-8" });
  assert.equal(start(t).now().lang, "es");
});

test("the generated catalogue wins over the shipped one; a missing word is its English key", async t => {
  const place = await machine(t);
  await put(join(place.config, "shell.json"), { language: "es" });
  await put(join(place.catalogue, "es.json"), {
    Save: "Guardar", Open: "Abrir", Blank: "", "Ready in %1 minutes": "Listo en %1 minutos", "%1 of %2": "%2 de %1", Odd: 5,
  });
  await mkdir(join(place.config, "i18n"));
  await put(join(place.config, "i18n", "es.json"), { Open: "Abre", Save: "" });
  const { now } = start(t);
  assert.equal(now().lang, "es");
  assert.equal(now().dir, "ltr");
  assert.deepEqual(now().words, { Save: "Guardar", Open: "Abre", "Ready in %1 minutes": "Listo en %1 minutos", "%1 of %2": "%2 de %1" });
  assert.equal(tr("Open"), "Abre");
  assert.equal(tr("Blank"), "Blank");
  assert.equal(tr("Not in the catalogue"), "Not in the catalogue");
  assert.equal(tr("constructor"), "constructor");
  assert.equal(tr("Ready in %1 minutes", 5), "Listo en 5 minutos");
  // the arguments land where the translation puts them; a missing one stays as it is
  assert.equal(tr("%1 of %2", 3, 7), "7 de 3");
  assert.equal(tr("%1 of %2", "%2"), "%2 de %2");
});

test("English reads no shipped catalogue but still takes the generated one; ar reads right to left", async t => {
  const place = await machine(t);
  await put(join(place.config, "shell.json"), { language: "en" });
  await put(join(place.catalogue, "en.json"), { Save: "Save", Open: "Not read" });
  await mkdir(join(place.config, "i18n"));
  await put(join(place.config, "i18n", "en.json"), { Save: "Keep" });
  assert.deepEqual(start(t).now(), { lang: "en", dir: "ltr", words: { Save: "Keep" } });

  await put(join(place.config, "shell.json"), { language: "Arabic" });
  await put(join(place.catalogue, "ar.json"), { Save: "حفظ" });
  const ar = start(t).now();
  assert.equal(ar.dir, "rtl");
  assert.equal(ar.words.Save, "حفظ");
  for (const [code, dir] of [["he", "rtl"], ["fa", "rtl"], ["ja", "ltr"]]) {
    await put(join(place.config, "shell.json"), { language: code });
    assert.equal(start(t).now().dir, dir, code);
  }
});

test("a folder without langs.json is passed over for the next one, as in I18n.qml", async t => {
  const place = await machine(t, { LANG: "es_ES.UTF-8" });
  const installed = join(place.data, "ryoku", "i18n");
  await mkdir(installed, { recursive: true });
  await writeFile(join(installed, "langs.json"), table);
  await put(join(installed, "es.json"), { Save: "Guardar" });
  // the override folder has a catalogue but no table: it is not the catalogue folder
  await rm(join(place.catalogue, "langs.json"));
  await put(join(place.catalogue, "es.json"), { Save: "Wrong" });
  assert.equal(start(t).now().words.Save, "Guardar");
  // a table that does not parse still settles the folder, and leaves no languages
  await writeFile(join(place.catalogue, "langs.json"), "{");
  assert.deepEqual(start(t).now(), { lang: "en", dir: "ltr", words: {} });
});

test("a shell.json caught half written, or gone, keeps the language in force, as the daemon does", async t => {
  const place = await machine(t, { LANG: "es_ES.UTF-8" });
  const settings = join(place.config, "shell.json");
  await put(settings, { language: "ar" });
  await put(join(place.catalogue, "ar.json"), { Save: "حفظ" });
  const { now, sent } = start(t);
  assert.equal(now().lang, "ar");
  // written in place, as an editor does, so the half there does not parse; then not an object
  for (const text of ['{"language": "العر', "[]", ""]) {
    await writeFile(settings, text);
    await sleep(300);
  }
  await rm(settings);
  await sleep(300);
  assert.equal(sent.length, 0);
  assert.equal(now().lang, "ar");
  // a whole file is read as ever
  await put(settings, { language: "es" });
  await until(() => sent.length, "the change to Spanish");
  assert.equal(sent[0].lang, "es");
});

test("a language change reaches the window live, once, and so do generated words", async t => {
  const place = await machine(t);
  await put(join(place.config, "shell.json"), { language: "es" });
  await put(join(place.catalogue, "es.json"), { Save: "Guardar" });
  await put(join(place.catalogue, "ar.json"), { Save: "حفظ" });
  const { now, sent, stop } = start(t);
  assert.equal(now().words.Save, "Guardar");

  await put(join(place.config, "shell.json"), { language: "ar" });
  await until(() => sent.length, "the change to Arabic");
  assert.deepEqual(sent, [{ lang: "ar", dir: "rtl", words: { Save: "حفظ" } }]);
  assert.deepEqual(now(), sent[0]);
  assert.equal(tr("Save"), "حفظ");

  // other settings and the files the shell writes beside shell.json are no news
  await put(join(place.config, "shell.json"), { language: "Arabic", theme: "light" });
  await put(join(place.config, "theme.json"), { accent: "jade" });
  await sleep(400);
  assert.equal(sent.length, 1);

  // a generated folder that appears after the start is followed, removed, and made again
  await mkdir(join(place.config, "i18n"));
  await put(join(place.config, "i18n", "ar.json"), { Save: "احفظ" });
  await until(() => sent.length === 2, "the generated word");
  assert.equal(sent[1].words.Save, "احفظ");
  await rm(join(place.config, "i18n"), { recursive: true });
  await until(() => sent.length === 3, "the generated folder going");
  assert.equal(sent[2].words.Save, "حفظ");
  await mkdir(join(place.config, "i18n"));
  await put(join(place.config, "i18n", "ar.json"), { Save: "احفظوا" });
  await until(() => sent.length === 4, "the generated folder again");
  assert.equal(sent[3].words.Save, "احفظوا");
  // the folder made again is watched itself, not only seen appearing
  await put(join(place.config, "i18n", "ar.json"), { Save: "احفظي" });
  await until(() => sent.length === 5, "an edit in the folder made again");
  assert.equal(sent[4].words.Save, "احفظي");

  // a shipped catalogue replaced by an update is read again
  await put(join(place.catalogue, "ar.json"), { Save: "حفظ", Open: "فتح" });
  await until(() => sent.length === 6, "the updated catalogue");
  assert.deepEqual(sent[5].words, { Save: "احفظي", Open: "فتح" });

  // back to a language read before: parsed again, since only the language in force is kept
  await put(join(place.config, "shell.json"), { language: "es" });
  await until(() => sent.length === 7, "the change back to Spanish");
  assert.deepEqual(sent[6], { lang: "es", dir: "ltr", words: { Save: "Guardar" } });

  stop();
  await put(join(place.config, "shell.json"), { language: "ar" });
  await sleep(400);
  assert.equal(sent.length, 7);
});

test("a file dialog's filters are named in the words in force when it opens", async t => {
  // the dialog module loaded above, before these words existed; main loads it the same way
  const place = await machine(t);
  await put(join(place.config, "shell.json"), { language: "es" });
  await put(join(place.catalogue, "es.json"), { Pictures: "Imágenes" });
  const { sent } = start(t);
  assert.equal(fileFilter("picture").name, "Imágenes");
  await put(join(place.config, "shell.json"), { language: "en" });
  await until(() => sent.length, "the change to English");
  assert.equal(fileFilter("picture").name, "Pictures");
});
