import assert from "node:assert/strict";
import { createRequire } from "node:module";

const require = createRequire(import.meta.url);
const M = require("./model.js");
const now = 1800000000000;

for (const interval of [1, 1440]) {
    const row = M.initialContexts(now)[2];
    assert.equal(M.updateContext(row, { intervalMinutes: interval }, now), "", `interval ${interval} is accepted`);
    assert.equal(row.intervalMinutes, interval);
    assert.equal(row.nextCheckAt, now + interval * 60000, `interval ${interval} sets the requested preview deadline`);
}

for (const interval of [0, 1441, 1.5, NaN, Infinity, "10"]) {
    const fleet = M.initialContexts(now);
    const before = JSON.stringify(fleet);
    assert.notEqual(M.updateContext(fleet[2], { name: "Must not be applied", intervalMinutes: interval }, now), "",
        `invalid interval ${String(interval)} is rejected`);
    assert.equal(JSON.stringify(fleet), before, "a rejected edit changes no field, draft or other bot");
}

for (const name of ["", " \n\t "]) {
    const row = M.initialContexts(now)[1];
    const before = JSON.stringify(row);
    assert.notEqual(M.updateContext(row, { purpose: "Must not be applied", name }, now), "", "empty rename is rejected");
    assert.equal(JSON.stringify(row), before, "an empty rename does not partially apply its edit");
}

{
    const row = M.initialContexts(now)[2];
    assert.equal(M.updateContext(row, { scheduleEnabled: false }, now), "");
    assert.equal(row.nextCheckAt, 0, "pausing removes the preview deadline");
    assert.equal(row.scheduleEnabled, false);
    const resumedAt = now + 30000;
    assert.equal(M.updateContext(row, { scheduleEnabled: true }, resumedAt), "");
    assert.equal(row.nextCheckAt, resumedAt + row.intervalMinutes * 60000, "resuming sets a future preview deadline");
    assert.equal(row.scheduleEnabled, true);

    assert.equal(M.updateContext(row, { intervalMinutes: 15, scheduleEnabled: false }, resumedAt), "");
    assert.equal(row.nextCheckAt, 0, "an interval edit cannot arm a paused preview");
    assert.equal(M.updateContext(row, { intervalMinutes: 20, scheduleEnabled: true }, resumedAt), "");
    assert.equal(row.nextCheckAt, resumedAt + 20 * 60000, "combined edits use the newly requested interval");
}

{
    const fleet = M.initialContexts(now);
    fleet[1].draft = "Keep this unsent disk question";
    fleet[2].draft = "Keep this unsent memory question";
    const othersBefore = JSON.stringify(fleet.filter((_, i) => i !== 1));
    const row = fleet[1];
    const original = { ...row };
    assert.equal(M.updateContext(row, { name: "  My storage review  ", purpose: "  Ask before acting  " }, now), "");
    assert.equal(row.name, "My storage review");
    assert.equal(row.purpose, "Ask before acting");
    assert.deepEqual(row, { ...original, name: "My storage review", purpose: "Ask before acting" },
        "editing preserves the draft, proposed tasks, identity and preview schedule");
    assert.equal(JSON.stringify(fleet.filter((_, i) => i !== 1)), othersBefore, "editing one bot leaves every other bot and draft intact");

    row.nextCheckAt = now - 1000;
    assert.equal(M.updateContext(row, { name: "Due preview", intervalMinutes: row.intervalMinutes, scheduleEnabled: true }, now), "");
    assert.equal(row.nextCheckAt, now - 1000, "saving unchanged schedule fields cannot silently reschedule a due preview");
    assert.equal(row.lastResult, original.lastResult, "a due preview or metadata edit cannot fabricate a check result");
}

for (const patch of [{ draft: "overwrite" }, { demo: false }, { nextCheckAt: now }, { tasksJson: "[]" },
    { lastResult: "Executed" }, { contextId: "different" }, { controller: true }, { glyph: "delete" }]) {
    const row = M.initialContexts(now)[1];
    const before = JSON.stringify(row);
    assert.notEqual(M.updateContext(row, { name: "Must not be applied", ...patch }, now), "", "non-editable roles are rejected");
    assert.equal(JSON.stringify(row), before, "a rejected role edit is atomic");
}

{
    const row = M.createContext("draft:5", " My bot ", " Review something ");
    row.draft = "An unsent local note";
    assert.equal(M.updateContext(row, { purpose: "A revised purpose", intervalMinutes: 1, scheduleEnabled: true }, now), "");
    assert.equal(row.contextId, "draft:5", "editing a local draft keeps its search link stable");
    assert.equal(row.demo, false, "editing never relabels a local draft as demo data");
    assert.equal(row.draft, "An unsent local note");
    assert.equal(row.nextCheckAt, now + 60000);
}
