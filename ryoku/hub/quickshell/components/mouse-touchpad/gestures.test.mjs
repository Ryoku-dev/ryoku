import fs from "node:fs";
import vm from "node:vm";
import path from "node:path";
import { fileURLToPath } from "node:url";

const here = path.dirname(fileURLToPath(import.meta.url));
const ctx = vm.createContext({});
vm.runInContext(fs.readFileSync(path.join(here, "gestures.js"), "utf8").replace(/^\.pragma .*$/m, ""), ctx);
const G = ctx;

let failed = 0;
function eq(actual, expected, msg) {
    const a = JSON.stringify(actual);
    const e = JSON.stringify(expected);
    if (a === e) {
        console.log("PASS " + msg);
    } else {
        failed++;
        console.log("FAIL " + msg + "\n  expected " + e + "\n  got      " + a);
    }
}

const g = (fingers, direction, action, extra) => Object.assign({ enabled: true, fingers, direction, action, mode: "", workspaceName: "", zoomLevel: "" }, extra || {});

eq(G.list(null, true, 4).map(x => [x.fingers, x.direction, x.action]), [[4, "horizontal", "workspace"]],
    "the old swipe switch reads as one gesture");
eq(G.list([], false, 3), [], "no switch and no list is no gesture");
eq(G.list([g(3, "up", "close")], true, 3).length, 1, "a list wins over the old switch");

eq(G.workspaceOn([g(3, "left", "workspace", { enabled: false })], false), false, "a disabled workspace gesture is not a swipe");
eq(G.workspaceOn([g(4, "horizontal", "workspace")], false), true, "an enabled workspace gesture is a swipe");

eq(G.problem(g(3, "", "close"), []), "incomplete", "a gesture needs a direction");
eq(G.problem(g(3, "left", "close"), [g(3, "horizontal", "workspace")]), "taken", "left and right overshadow left");
eq(G.problem(g(4, "left", "close"), [g(3, "horizontal", "workspace")]), "", "another finger count is free");
eq(G.problem(g(3, "pinch", "close"), [g(3, "swipe", "move")]), "", "any swipe leaves pinches free");
eq(G.problem(g(3, "up", "close", { enabled: false }), [g(3, "up", "move")]), "", "a disabled gesture is never in the way");
eq(G.problem(g(3, "pinch", "cursor_zoom", { mode: "toggle", zoomLevel: "1" }), []), "toggle-zoom", "toggle zoom needs a level above 1");
eq(G.problem(g(3, "pinch", "cursor_zoom", { mode: "mult", zoomLevel: "" }), []), "zoom-level", "multiply needs a level");
eq(G.problem(g(3, "pinch", "cursor_zoom", { mode: "mult", zoomLevel: "2" }), []), "mult-pinch", "multiplying a pinch above 1 only zooms in");
eq(G.problem(g(3, "pinch", "cursor_zoom", { mode: "live" }), []), "", "following the fingers takes no level");

eq(G.changed(g(3, "pinch", "cursor_zoom", { mode: "live", zoomLevel: "2" }), { action: "float" }),
    g(3, "pinch", "float", { mode: "toggle" }), "a new action takes its first mode and drops the zoom level");
eq(G.sharesAxis(g(4, "left", "close"), [g(3, "right", "workspace"), g(4, "left", "close")]), true,
    "3 and 4 fingers on one axis are flagged");

if (failed > 0) {
    console.log(failed + " failed");
    process.exit(1);
}
