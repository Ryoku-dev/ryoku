import assert from "node:assert/strict";
import fs from "node:fs";
import test from "node:test";
import { createRequire } from "node:module";
const require = createRequire(import.meta.url);
const { labelFor } = require("./weather.js");

// The kairos glance showed the raw English label and an untranslated
// "%1 in %2" (#1170). The shared service owns the translated word, so
// surfaces must bind conditionText, never the raw condition key.
const service = fs.readFileSync(new URL("../Weather.qml", import.meta.url), "utf8");
const glance = fs.readFileSync(new URL("../../subshells/kairos/qml/components/Glance.qml", import.meta.url), "utf8");

test("kairos glance binds the translated condition", () => {
    assert.match(glance, /Weather\.conditionText/);
    assert.doesNotMatch(glance, /Weather\.condition\b/);
});

test("service conditionText sends every weather label through I18n.tr", () => {
    const block = service.match(/property string conditionText: \{[\s\S]*?\n    \}/);
    assert.ok(block, "services/Weather.qml defines conditionText");
    const labels = new Set();
    for (let code = -1; code <= 100; code++) labels.add(labelFor(code));
    for (const label of labels)
        assert.match(block[0], new RegExp(`case "${label}": return I18n\\.tr\\(`), label);
    // "Clear" alone is the button word (delete); the sky needs its own key
    assert.match(block[0], /case "Clear": return I18n\.tr\("Clear sky"\)/);
    assert.match(block[0], /case "Thunder": return I18n\.tr\("Thunderstorm"\)/);
});