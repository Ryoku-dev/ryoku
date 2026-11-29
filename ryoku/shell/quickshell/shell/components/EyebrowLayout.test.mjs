import test from "node:test";
import assert from "node:assert/strict";
import fs from "node:fs";

const eyebrow = fs.readFileSync(new URL("./Eyebrow.qml", import.meta.url), "utf8");
const popout = fs.readFileSync(
    new URL("../modules/bar/popouts/MusicHoverPopout.qml", import.meta.url),
    "utf8"
);
const es = JSON.parse(
    fs.readFileSync(new URL("../../../../i18n/catalog/es.json", import.meta.url), "utf8")
);

test("Eyebrow keeps its natural width by default and only elides when capped", () => {
    assert.match(eyebrow, /property real maxWidth: 0/);
    assert.match(eyebrow, /elide: Text\.ElideRight/);
});

test("the label width is capped by the caller budget minus the measured lead", () => {
    assert.match(
        eyebrow,
        /readonly property real leadWidth: tickBar\.width \+ eye\.spacing\s*\+ \(seal\.visible \? seal\.width \+ eye\.spacing : 0\)/
    );
    assert.match(
        eyebrow,
        /width: eye\.maxWidth > 0\s*\?[\s\S]*?Math\.min\(implicitWidth,[\s\S]*?Math\.max\(0, eye\.maxWidth - eye\.leadWidth\)\)[\s\S]*?: implicitWidth/
    );
});

test("the now-playing eyebrow is capped to the record column", () => {
    assert.match(popout, /Eyebrow \{[\s\S]*?maxWidth: recCol\.width[\s\S]*?\}/);
});

test("the reported Spanish label exceeds the cap, so the row cannot spill into the spectrum column", () => {
    const s = 1;
    const recColWidth = 196 * s - 2 * 12 * s; // recW - two pad margins
    const lead = (20 + 9 + 13 + 9) * s;       // tick + gap + seal + gap
    const labelCap = recColWidth - lead;

    assert.equal(recColWidth, 172);
    assert.equal(lead, 51);
    assert.equal(labelCap, 121);
    assert.ok(labelCap > 0, "the cap leaves room for a label");

    assert.equal(es["Now Playing"], "Reproduciendo ahora");
    const label = es["Now Playing"].toUpperCase();
    // deterministic model of the component's mono face: ~0.6em advance plus
    // the declared 2.6px tracking at 9.5px. no font metrics needed.
    const advance = 0.6 * 9.5 + 2.6;
    assert.ok(label.length * advance > labelCap,
        `${label} needs more than the ${labelCap}px available, so ElideRight engages`);
});
