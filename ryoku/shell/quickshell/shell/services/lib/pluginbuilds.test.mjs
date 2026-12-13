import fs from "node:fs";
import vm from "node:vm";
import path from "node:path";
import { fileURLToPath } from "node:url";

const here = path.dirname(fileURLToPath(import.meta.url));
const ctx = vm.createContext({});
vm.runInContext(fs.readFileSync(path.join(here, "pluginbuilds.js"), "utf8"), ctx);
const P = ctx;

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

const pending = (compositor, plugins) => ({ pending: true, compositor, plugins });

eq(P.signature(null), "", "nothing pending has no signature");
eq(P.signature({ pending: false, compositor: "0.57.2", plugins: ["Hyprdrive"] }), "",
    "a healthy roster has no signature");
eq(P.signature(pending("0.57.2", [])), "", "pending with no names has no signature");
eq(P.signature(pending("0.57.2", ["Hyprdrive"])), "0.57.2|Hyprdrive", "one plugin signs");
eq(P.signature(pending("0.57.2", ["Hyprglass", "Hyprdrive"])),
    P.signature(pending("0.57.2", ["Hyprdrive", "Hyprglass"])),
    "the signature does not depend on roster order");

eq(P.shouldNotify("", pending("0.57.2", ["Hyprdrive"])), true, "a first notice speaks");
eq(P.shouldNotify("0.57.2|Hyprdrive", pending("0.57.2", ["Hyprdrive"])), false,
    "the same version and set stay quiet");
eq(P.shouldNotify("0.56.1|Hyprdrive", pending("0.57.2", ["Hyprdrive"])), true,
    "a new compositor version speaks again");
eq(P.shouldNotify("0.57.2|Hyprdrive", pending("0.57.2", ["Hyprdrive", "Hyprglass"])), true,
    "a new stale plugin speaks again");
eq(P.shouldNotify("0.57.2|Hyprdrive", { pending: false }), false, "nothing pending never speaks");

eq(P.announceAction(false, "", pending("0.57.2", ["Hyprdrive"])), "post",
    "a first notice is posted");
eq(P.announceAction(true, "0.57.2|Hyprdrive", pending("0.57.2", ["Hyprdrive"])), "skip",
    "an open notice for the same set stays as it is");
eq(P.announceAction(true, "0.57.2|Hyprdrive", pending("0.57.2", ["Hyprdrive", "Hyprglass"])), "replace",
    "an open notice does not block a different set");
eq(P.announceAction(true, "", pending("0.57.2", ["Hyprdrive"])), "replace",
    "a set that went stale again replaces the notice left open");

eq(P.names([]), "", "no names is an empty phrase");
eq(P.names(["Hyprdrive"]), "Hyprdrive", "one name stands alone");
eq(P.names(["Hyprdrive", "Hyprglass"]), "Hyprdrive and Hyprglass", "two names join with and");
eq(P.names(["Hyprdrive", "Hyprglass", "Keysounds"]),
    "Hyprdrive, Hyprglass and Keysounds", "three names take a series comma");
eq(P.names(["Hyprdrive", " ", ""]), "Hyprdrive", "blank names are dropped");

if (failed > 0) {
    console.log(failed + " swallowed");
    process.exit(1);
}
