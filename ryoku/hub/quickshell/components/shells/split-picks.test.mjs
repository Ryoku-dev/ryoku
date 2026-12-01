import assert from "node:assert/strict";
import test from "node:test";
import fs from "node:fs";

const catalog = fs.readFileSync(new URL("ShellCatalog.qml", import.meta.url), "utf8");
const page = fs.readFileSync(new URL("../../pages/ShellDesignsPage.qml", import.meta.url), "utf8");

test("a missing bar reads Install bar, and the page routes it to the pick", () => {
    assert.match(catalog, /root\.missingPart\(c\) === "bar" \? "installbar" : "use"/);
    assert.match(catalog, /case "installbar": return I18n\.tr\("Install bar"\)/);
    assert.match(page, /action === "use" \|\| action === "installbar"\)\s*choices\.use\(id\)/);
});

test("a pick installs its missing part first and selects only once it succeeds", () => {
    assert.match(catalog, /root\.store\(id, "install", \[missing\], root\.pickAfter\(c\)\)/);
    assert.match(catalog, /if \(ok && run\.then\)\s*run\.then\(\);/);
    // the selection is never written before the install ends
    const use = catalog.slice(catalog.indexOf("function use(id)"), catalog.indexOf("function select(c)"));
    assert.doesNotMatch(use, /Changes\.set|shells", "apply/);
});

test("the shells index decides what a split install holds", () => {
    assert.match(catalog, /base\.installedParts = Array\.isArray\(entry\.parts\)/);
    assert.match(catalog, /base\.barMissing = Parts\.barMissing\(entry\)/);
});
