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

// Hyprdrive's three-finger up/down pair is written after this list, so any
// enabled entry on the same trigger runs first and takes the swipe
eq(G.shadowsSwipe(g(3, "up", "float")), true, "3 up shadows the swipe");
eq(G.shadowsSwipe(g(3, "down", "close")), true, "3 down shadows the swipe");
eq(G.shadowsSwipe(g(3, "vertical", "close")), true, "3 vertical covers up and down");
eq(G.shadowsSwipe(g(3, "swipe", "move")), true, "3 any-swipe covers up and down");
eq(G.shadowsSwipe(g(4, "up", "float")), false, "4 fingers leave the 3-finger swipe alone");
eq(G.shadowsSwipe(g(3, "horizontal", "workspace")), false, "3 left and right leave the swipe alone");
eq(G.shadowsSwipe(g(3, "left", "workspace")), false, "3 left alone leaves the swipe alone");
eq(G.shadowsSwipe(g(3, "pinch", "cursor_zoom")), false, "a pinch leaves the swipe alone");
eq(G.shadowsSwipe(g(3, "up", "float", { enabled: false })), false, "a disabled entry never shadows the swipe");

function tr(s) { return s; }
eq(G.describe(g(3, "horizontal", "workspace"), tr), "3 fingers left and right", "a sideways swipe reads as three fingers left and right");
eq(G.describe(g(4, "up", "close"), tr), "4 fingers up", "four fingers up names the direction");
eq(G.describe(g(3, "", "close"), tr), "3 fingers on no direction", "a missing direction says so");
eq(G.describe({ enabled: true, direction: "pinch" }, tr), "3 fingers a pinch", "a missing finger count is three");

const kept = G.swipeHandoff([], true, 3);
eq(kept.clearSwitch, true, "the old switch is cleared");
eq(kept.gestures, [g(3, "horizontal", "workspace")], "an empty list keeps the sideways swipe");
eq(G.shadowsSwipe(kept.gestures[0]), false, "the kept sideways swipe does not take the overview");
eq(G.swipeHandoff(null, true, 4).gestures.map(x => x.fingers), [4], "four fingers stay four");
eq(G.swipeHandoff([g(3, "up", "close")], true, 3), { clearSwitch: true, gestures: null },
    "a stored list already wins, so only the switch clears");
eq(G.swipeHandoff([], false, 3), { clearSwitch: false, gestures: null },
    "a switch that is already off writes nothing");

for (const level of ["1.5x", "NaN", "Infinity", "1e999", "0x10"]) {
    const zoom = g(3, "pinch", "cursor_zoom", { mode: "toggle", zoomLevel: level });
    eq(G.problem(zoom, []), "zoom-level", "reject malformed zoom " + level);
    eq(G.problem({ ...zoom, enabled: false }, []), "", "an invalid row can still be disabled");
}
eq(G.problem(g(3, "left", "volume", { mode: "both" }), []), "volume-direction", "two-way volume needs a two-way direction");
eq(G.problem(g(3, "pinch", "volume", { mode: "both" }), []), "", "pinch can control both directions");
eq(G.problem(g(3, "down", "volume", { mode: "up" }), []), "", "one-way volume keeps its selected command");
eq(G.changed(g(3, "down", "volume", { mode: "up" }), { direction: "left" }).mode, "up", "direction changes keep the explicit command");

if (failed > 0) {
    console.log(failed + " failed");
    process.exit(1);
}
