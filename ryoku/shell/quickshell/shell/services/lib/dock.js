function classes(clients) {
    const seen = {};
    const result = [];
    for (const client of Array.isArray(clients) ? clients : []) {
        const className = client && typeof client.className === "string" ? client.className : "";
        if (className && !seen[className]) {
            seen[className] = true;
            result.push(className);
        }
    }
    return result;
}

function pin(pinned, className) {
    const result = Array.isArray(pinned) ? pinned.filter(value => typeof value === "string" && value) : [];
    return typeof className === "string" && className && !result.includes(className) ? result.concat(className) : result;
}

function unpin(pinned, className) {
    return (Array.isArray(pinned) ? pinned : []).filter(value => value !== className);
}

function plainId(value) {
    return String(value ?? "").trim().replace(/\.desktop$/i, "");
}

/** Quickshell desktop ids drop one `.desktop` from the file name, so an app
 * installed as `ai.opencode.desktop.desktop` has the id `ai.opencode.desktop`.
 * Look up the value as given first, then toggle the suffix so both that id and
 * a stored pin stripped to `ai.opencode` still find the entry. */
function entryIdCandidates(value) {
    const raw = String(value ?? "").trim();
    if (!raw) return [];
    if (/\.desktop$/i.test(raw)) {
        const bare = raw.replace(/\.desktop$/i, "");
        return bare ? [raw, bare] : [raw];
    }
    return [raw, raw + ".desktop"];
}


function findEntry(value, lookup) {
    if (typeof lookup !== "function") return null;
    for (const id of entryIdCandidates(value)) {
        const entry = lookup(id);
        if (entry) return entry;
    }
    return null;
}

function canonicalId(value, lookup) {
    const raw = String(value ?? "").trim();
    if (!raw) return "";
    const entry = findEntry(raw, lookup);
    return entry && entry.id ? String(entry.id) : plainId(raw).toLowerCase();
}

function resolve(pinned, activeClients) {
    const active = classes(activeClients);
    const configured = Array.isArray(pinned) ? pinned.filter(value => typeof value === "string" && value) : [];
    const result = [];
    for (const className of configured)
        if (!result.includes(className)) result.push(className);
    for (const className of active)
        if (!result.includes(className)) result.push(className);
    return result;
}

function dockRevealed(state) {
    if (state.stageEditing)
        return true;
    if (state.autohide && state.fullscreen)
        return state.pointerInside || state.popoutHeld;
    return !state.autohide || state.pointerInside || state.workspaceEmpty
        || !state.anyFocused || state.dragging || state.menuHere || state.popoutHeld;
}

/** The dock identity of a window. Ryoku's own Quickshell apps carry a stable
 * app id (`//@ pragma AppId`), so they resolve by that id whatever the locale
 * says their title is. A foreign Quickshell client (Ryotunes) has no app id
 * of its own and falls back to the title map. */
function classOf(appId, title, titleMap) {
    const id = typeof appId === "string" ? appId.trim() : "";
    if (id === "ryoku-card-classic")
        return "ryoku-card-studio";
    if (id && id !== "org.quickshell")
        return id;
    const map = titleMap && typeof titleMap === "object" ? titleMap : {};
    const mapped = typeof title === "string" ? map[title] : "";
    return mapped || id;
}

if (typeof module !== "undefined" && module && module.exports) module.exports = {
    pin, unpin, resolve, dockRevealed, classOf, plainId, entryIdCandidates, findEntry, canonicalId
};
