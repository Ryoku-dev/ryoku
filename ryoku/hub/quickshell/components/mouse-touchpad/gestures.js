.pragma library

// touchpad gestures as the window manager stores them: one trigger (fingers,
// direction) and one action per entry; tested by gestures.test.mjs

var directions = ["horizontal", "vertical", "left", "right", "up", "down", "swipe", "pinch", "pinchin", "pinchout"];
var actions = ["workspace", "special", "move", "resize", "close", "float", "fullscreen", "cursor_zoom", "scroll_move", "volume"];
var modes = {
    float: ["toggle", "float", "tile"],
    fullscreen: ["fullscreen", "maximize"],
    cursor_zoom: ["live", "toggle", "mult"],
    volume: ["up", "down", "both", "speakers", "microphone", "speakers+microphone"]
};

// a store that still has only the old workspace-swipe switch shows that swipe
// as the first gesture until the list is edited
function list(gestures, workspaceSwipe, swipeFingers) {
    if (Array.isArray(gestures) && gestures.length > 0)
        return gestures;
    if (workspaceSwipe === true) {
        var n = swipeFingers === 4 ? 4 : 3;
        return [{ enabled: true, fingers: n, direction: "horizontal", action: "workspace", mode: "", workspaceName: "", zoomLevel: "" }];
    }
    return [];
}

function workspaceOn(gestures, workspaceSwipe) {
    if (workspaceSwipe === true)
        return true;
    return Array.isArray(gestures) && gestures.some(g => g && g.enabled && g.action === "workspace");
}

function blank() {
    return { enabled: true, fingers: 3, direction: "", action: "", mode: "", workspaceName: "", zoomLevel: "" };
}

function fingers(g) {
    return !g.fingers || g.fingers < 3 ? 3 : g.fingers;
}

function axis(direction) {
    if (direction === "left" || direction === "right" || direction === "horizontal")
        return "horizontal";
    if (direction === "up" || direction === "down" || direction === "vertical")
        return "vertical";
    if (direction === "pinch" || direction === "pinchin" || direction === "pinchout")
        return "pinch";
    return direction || "";
}

// the window manager runs the first gesture that matches, so a later one on
// the same trigger never runs, and Hyprland stops reading its config at it
function overshadows(earlier, later) {
    if (!earlier.enabled || !later.enabled || fingers(earlier) !== fingers(later))
        return false;
    if (earlier.direction === later.direction)
        return true;
    if (earlier.direction === "swipe")
        return axis(later.direction) !== "pinch";
    if (earlier.direction === "horizontal")
        return later.direction === "left" || later.direction === "right";
    if (earlier.direction === "vertical")
        return later.direction === "up" || later.direction === "down";
    if (earlier.direction === "pinch")
        return later.direction === "pinchin" || later.direction === "pinchout";
    return false;
}

// the entries that would run before Hyprdrive's three-finger up/down pair,
// which the plugin writes into user.lua after this list
function shadowsSwipe(g) {
    if (!g || !g.enabled)
        return false;
    return overshadows(g, { enabled: true, fingers: 3, direction: "up" })
        || overshadows(g, { enabled: true, fingers: 3, direction: "down" });
}

// one line for a gesture. the Hyprdrive page and its shortcut both use this.
// tr is I18n.tr. the placeholders are filled here, so the line does not need Qt's arg.
function describe(g, tr) {
    var labels = {
        horizontal: tr("left and right"), vertical: tr("up and down"),
        left: tr("left"), right: tr("right"), up: tr("up"), down: tr("down"),
        swipe: tr("any swipe"), pinch: tr("a pinch"),
        pinchin: tr("a pinch in"), pinchout: tr("a pinch out")
    };
    var way = labels[g.direction] || tr("on no direction");
    return tr("%1 fingers %2").replace("%1", String(fingers(g))).replace("%2", way);
}

// turning the overview swipe on clears the old workspace-swipe switch.
// an empty list plus that switch is the sideways swipe, so that swipe is
// written into the list before the switch goes off. a stored list already wins.
function swipeHandoff(gestures, workspaceSwipe, swipeFingers) {
    var on = workspaceSwipe === true;
    var stored = Array.isArray(gestures) && gestures.length > 0;
    return {
        clearSwitch: on,
        gestures: on && !stored ? list([], true, swipeFingers) : null
    };
}

// with the mode an action takes by default, and the fields of other actions cleared
function changed(g, updates) {
    var next = Object.assign({}, g, updates);
    if (updates.action !== undefined) {
        next.mode = updates.mode || (modes[updates.action] || [""])[0];
        if (updates.action !== "cursor_zoom")
            next.zoomLevel = "";
        if (updates.action !== "special")
            next.workspaceName = "";
    }
    return next;
}

// what keeps g from being written, "" when nothing; above are the gestures before it
function problem(g, above) {
    if (!g.enabled)
        return "";
    if (g.action === "cursor_zoom" && g.mode && g.mode !== "live") {
        var level = String(g.zoomLevel || "").trim();
        var z = /^[+-]?(\d+\.?\d*|\.\d+)([eE][+-]?\d+)?$/.test(level) ? Number(level) : NaN;
        if (!isFinite(z) || z <= 0)
            return "zoom-level";
        if (g.mode === "toggle" && z <= 1)
            return "toggle-zoom";
        if (g.mode === "mult" && g.direction === "pinch" && z > 1)
            return "mult-pinch";
    }
    if (!g.direction || !g.action)
        return "incomplete";
    if (g.action === "volume" && (!g.mode || g.mode === "both") && g.direction !== "vertical" && g.direction !== "pinch")
        return "volume-direction";
    if ((above || []).some(o => overshadows(o, g)))
        return "taken";
    return "";
}

// another enabled gesture on the same axis with the other finger count; the
// touchpad locks onto the first count it sees, so the two can run each other
function sharesAxis(g, all) {
    if (!g.enabled || !g.direction)
        return false;
    return (all || []).some(o => o !== g && o && o.enabled && o.direction
        && fingers(o) !== fingers(g) && axis(o.direction) === axis(g.direction));
}
