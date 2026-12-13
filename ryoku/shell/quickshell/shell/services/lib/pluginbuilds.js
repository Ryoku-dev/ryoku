// One rebuild notice per compositor version: a plugin stops loading when the
// window manager it was built against moves on, and the shell says so once
// rather than on every restart while the rebuild waits.

// what was last announced: the version and the exact set of stale plugins, in
// a stable order, so a set that changes on the same version speaks again
function signature(value) {
    if (!value || value.pending !== true)
        return "";
    var names = (Array.isArray(value.plugins) ? value.plugins : [])
        .map(function (n) { return String(n || "").trim(); })
        .filter(function (n) { return n.length > 0; })
        .sort();
    if (names.length === 0)
        return "";
    return String(value.compositor || "") + "|" + names.join(",");
}

function shouldNotify(stored, value) {
    var now = signature(value);
    return now.length > 0 && now !== String(stored || "");
}

// skip: this set was already announced.
// post: nothing is on screen.
// replace: an older notice is still open and this set is different, so the
// new one has to be posted without waiting for the old one to be dismissed.
function announceAction(running, stored, value) {
    if (!shouldNotify(stored, value))
        return "skip";
    if (running)
        return "replace";
    return "post";
}

// "Hyprdrive", "Hyprdrive and Hyprglass", "Hyprdrive, Hyprglass and Keysounds"
function names(list) {
    var all = (Array.isArray(list) ? list : []).filter(function (n) {
        return String(n || "").trim().length > 0;
    });
    if (all.length <= 1)
        return all.join("");
    return all.slice(0, -1).join(", ") + " and " + all[all.length - 1];
}
