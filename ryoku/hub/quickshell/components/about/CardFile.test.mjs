import assert from "node:assert/strict";
import fs from "node:fs";
import path from "node:path";
import test from "node:test";

const here = new URL("./", import.meta.url).pathname;
const root = path.resolve(here, "../..");
const read = name => fs.readFileSync(path.join(here, name), "utf8");
function qmlFiles(dir) {
    return fs.readdirSync(dir, { withFileTypes: true }).flatMap(e =>
        e.isDirectory() ? qmlFiles(path.join(dir, e.name)) : e.name.endsWith(".qml") ? [path.join(dir, e.name)] : []);
}

// The parts that show a card from someone else. None of them may run its code.
const received = ["Binder.qml", "BinderCard.qml", "SealedCard.qml", "CardFileOpen.qml", "CardFileSheet.qml", "CardChecks.qml"];

test("no path loads a received card's QML into the Hub", () => {
    for (const file of received) {
        const text = read(file);
        for (const word of ["createQmlObject", "createComponent", "Qt.include", "liveDesign", "LiveWear", "ownFace"])
            assert.ok(!text.includes(word), file + " must not use " + word);
        // a Loader may only load this repo's own components, never a path out of an entry
        for (const m of text.matchAll(/Loader\s*\{[^}]*?\bsource\s*:\s*([^\n]+)/g))
            assert.match(m[1], /resolvedUrl|"[^"]*\.qml"/, file + " loads a Loader source that is not a fixed file: " + m[1]);
    }
    // the card's own pictures are the only files taken out of an entry
    const sealed = read("SealedCard.qml");
    const sources = [...sealed.matchAll(/source:\s*([^\n]+)/g)].map(m => m[1]);
    assert.ok(sources.length >= 2);
    for (const s of sources)
        assert.match(s, /entry\.(poster|loop)|^""/, "SealedCard source: " + s);
    assert.ok(!/\bFileView\b|\bProcess\b/.test(sealed));
});

test("liveDesign cannot be set from an entry", () => {
    const card = read("TradingCard.qml");
    // the only thing a card's liveDesign follows is the studio's own LiveWear, which a traded card never loads
    assert.match(card, /property var liveDesign: liveWear\.item \? liveWear\.item\.design : null/);
    assert.match(card, /id: liveWear\s+active: card\.wearsLive && !card\.traded /);
    // every place that hands a liveDesign to a card is the studio's or the owner's own export,
    // and none of them reads an entry
    const setters = [];
    for (const file of qmlFiles(root)) {
        const text = fs.readFileSync(file, "utf8");
        if (/^\s*liveDesign\s*:|property:\s*"liveDesign"|Binding on liveDesign/m.test(text))
            setters.push(path.relative(root, file));
    }
    assert.deepEqual(setters.sort(), [
        "components/about/CardShare.qml", "studio/editor/Canvas.qml", "studio/panels/StudioPreview.qml"
    ]);
    for (const file of setters) {
        const text = fs.readFileSync(path.join(root, file), "utf8");
        for (const m of text.matchAll(/liveDesign[^\n]*/g))
            assert.ok(!/\b(entry|traded|modelData|selected)\b/.test(m[0]), file + " sets liveDesign from " + m[0]);
    }
});

test("a received card has no Edit or Wear, and only points a traded design at the Studio's binder", () => {
    for (const file of received.concat(["CardFileMake.qml"])) {
        const text = read(file).replaceAll('["ryoku-shell", "studio", "open", "binder"]', "[]");
        for (const argv of ['"studio", "open"', '"studio", "wear"', '"design", "wear"', "Open in Studio", "Wear this"])
            assert.ok(!text.includes(argv), file + " offers " + argv);
    }
    const detail = read("Binder.qml").match(/id: sealedDetail[^]*?\n    Component \{\n        id: detail/)[0];
    const buttons = [...detail.matchAll(/Plaque \{[^}]*text: I18n\.tr\("([^"]+)"\)/g)].map(m => m[1]).filter(t => t !== "Back");
    assert.deepEqual(buttons, ["Play", "Use the design", "Remove"]);
    assert.match(detail, /Plaque \{ visible: root\.selected\.usable === true; [^}]*text: I18n\.tr\("Use the design"\)/);
});

test("the page names a played card's window as it is, in every language, and promises no title bar", () => {
    const said = read("Binder.qml").match(/I18n\.tr\("(Playing opens the card[^"]+)"\)/)[1];
    const box = fs.readFileSync(path.join(root, "../backend/cardbox.go"), "utf8");
    const name = box.match(/cardboxWestonTitle = "WL ([^"]+)"/)[1];
    assert.doesNotMatch(said, /title bar/i);
    const dir = path.join(root, "../../i18n/catalog");
    for (const file of fs.readdirSync(dir).filter(f => f.endsWith(".json")))
        assert.ok(JSON.parse(fs.readFileSync(path.join(dir, file), "utf8"))[said]?.includes(name), file);
});

test("the QR text never goes into argv", () => {
    for (const file of ["CardFileOpen.qml", "CardFileMake.qml"]) {
        const text = read(file);
        for (const m of text.matchAll(/(?:command|argv)\s*[=:]\s*\[([^\]]*)\]/g))
            assert.ok(!/root\.qr(Text)?\b/.test(m[1]), file + " puts the QR in a command line: " + m[1]);
    }
    assert.match(read("CardFileOpen.qml"), /checker\.write\(root\.qr/);
});

test("the sheet adds only with the hash of the report it showed", () => {
    const open = read("CardFileOpen.qml");
    assert.match(open, /"accept", "--hash", String\(root\.report\.sha256\)/);
});

test("the warning sheet carries the owner's words", () => {
    const sheet = read("CardFileSheet.qml");
    assert.ok(sheet.includes("Only add cards from people you trust"));
    assert.ok(sheet.includes("This card contains code. Ryoku runs it in a locked box, which lowers the risk but can't remove it. The Ryoku team isn't responsible for damage from a malicious card."));
    assert.match(sheet, /Keys\.onEscapePressed/);
    assert.match(sheet, /id: cancelButton[^]*?focus: true/);
    assert.ok(!/\u2014/.test(sheet), "no em dash");
});
