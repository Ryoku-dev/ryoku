.pragma library

// the catalogue's gate for one part of an item when that part cannot run here, else null;
// kind "bar" under the item's own id is its bar and full desktop
function partGate(owner, kind, id) {
    var gates = owner && Array.isArray(owner.partGates) ? owner.partGates : [];
    return gates.find(function (gate) { return gate && gate.unavailable === true && gate.kind === kind && gate.id === id; }) || null;
}

// a part written for another window manager reads like an item that is
function gated(card, gate) {
    return gate ? Object.assign(card, {unavailable: true, unavailableEdition: false,
        unavailableReason: gate.unavailableReason || "", requiredWindowManager: gate.requiredWindowManager || ""}) : card;
}

// a gallery card whose bar cannot run here; its parts stay offered from the owner
function barGated(card) {
    var gate = partGate(card, "bar", card.id);
    return gate ? gated(Object.assign({}, card), gate) : card;
}

// the widgets a desktop widget set brings: the catalogue's roster labels describe a set
// not installed yet, the installed roster one that is
function widgetsOf(owner, local, id) {
    var listed = owner && owner.widgets && Array.isArray(owner.widgets[id]) ? owner.widgets[id] : null;
    var roster = listed || (local && Array.isArray(local.roster) ? local.roster : []);
    return roster.filter(function (w) { return w && (w.label || w.id); })
        .map(function (w) { return {id: String(w.id || ""), label: String(w.label || w.id), icon: String(w.icon || "")}; });
}

// the part keys the owner's receipt names, or null when the whole item is installed (or none of it)
function installedPartsOf(owner) {
    return owner && owner.installed === true && Array.isArray(owner.installedParts) ? owner.installedParts.slice() : null;
}

// a part of an item installed in parts can be added on its own; an item installed whole
// without it is an older version, which an update brings it with
function partInstallable(card) {
    if (!card || card.componentInstalled)
        return false;
    if (!card.installed)
        return true;
    return Array.isArray(card.installedParts) && card.installedParts.indexOf(card.partKey) < 0;
}

// only a part installed on its own comes off on its own; a whole item comes off as one
function partRemovable(card) {
    return !!card && card.componentInstalled === true && Array.isArray(card.installedParts)
        && card.installedParts.indexOf(card.partKey) >= 0;
}

// an item installed in parts draws no bar until its bar part is on disk: the index lists
// its parts without "bar", or, prepared, leaves its entry empty
function barMissing(record) {
    if (!record)
        return false;
    if (Array.isArray(record.parts))
        return record.parts.indexOf("bar") < 0;
    return record.prepared === true && !record.entry;
}

// the part a pick in the bar or Subshells gallery has to install first, "" when the pick
// runs as installed: a full desktop is never on disk in a split install, and a bar may not be
function missingPart(card, mode) {
    if (!card || !card.installed)
        return "";
    if (mode === "subshells" && !card.componentsOnly)
        return Array.isArray(card.installedParts) ? "desktop" : "";
    return card.barMissing === true ? "bar" : "";
}

// the one action a part card offers. state: busy (any run going), blocked (a reason it
// cannot run here), updatable, wearable (installed and runnable), bound (its kind is
// chosen by a setting) and current (it is the one chosen). A chosen kind offers Use; a
// kind never chosen, like desktop widget sets, sits installed side by side and offers Remove
function partAction(card, state) {
    var s = state || {};
    if (!card || s.busy || s.blocked) return "";
    if (s.updatable) return "update";
    if (s.wearable) {
        if (s.bound) return s.current ? "" : "use";
        return partRemovable(card) ? "remove" : "";
    }
    return partInstallable(card) ? "install" : "";
}

// a chosen kind's card keeps Use; the removal of a part not in use waits beside it in the detail
function extraPartAction(card, state) {
    var s = state || {};
    if (!card || !s.bound || s.busy || s.blocked || s.current || !s.wearable) return "";
    return partRemovable(card) ? "remove" : "";
}

function cards(items, installed, kind) {
    var out = [], seen = {};
    (items || []).forEach(function(owner) {
        var previews = (owner.previews || []).filter(function(p) { return p.kind === kind; });
        var ids = ((owner.provides || {})[kind] || []).map(function(p) { return typeof p === "string" ? p : p.id; });
        previews.forEach(function(p) { if (ids.indexOf(p.id) < 0) ids.push(p.id); });
        ids.forEach(function(id) {
            var local = (installed || []).find(function(p) { return p.itemId === owner.id && p.id === id; });
            var preview = previews.find(function(p) { return p.id === id; });
            var shots = preview && Array.isArray(preview.screenshots) ? preview.screenshots : [];
            var key = kind + "/" + id;
            var part = owner.parts && owner.parts[key] ? owner.parts[key] : null;
            var card = gated(Object.assign({}, owner, {
                id: owner.category + "/" + owner.id + "/" + id,
                category: kind,
                componentId: id,
                componentInstalled: !!local,
                ownerId: owner.id,
                ownerCategory: owner.category,
                partKey: key,
                partBytes: part ? Math.max(0, Number(part.bytes) || 0) : 0,
                installedParts: installedPartsOf(owner),
                widgets: widgetsOf(owner, local, id),
                name: preview && preview.name || local && local.name || part && part.name || id,
                summary: owner.name,
                screenshots: shots,
                art: shots.length ? shots[0] : ""
            }), partGate(owner, kind, id));
            seen[owner.id + "/" + id] = true;
            out.push(card);
        });
    });
    (installed || []).forEach(function(part) {
        if (seen[part.itemId + "/" + part.id]) return;
        var category = part.record && part.record.category || "subshells";
        out.push({id: category + "/" + part.itemId + "/" + part.id, category: kind,
            componentId: part.id, componentInstalled: true, installed: true,
            ownerId: part.itemId, ownerCategory: category, source: part.itemSource || "store",
            partKey: kind + "/" + part.id, partBytes: 0, installedParts: null, widgets: widgetsOf(null, part, part.id),
            name: part.name || part.id, summary: part.itemName || part.itemId, screenshots: [], art: ""});
    });
    return out.sort(function(a,b) { return a.name.localeCompare(b.name); });
}

// the ryostore arguments naming parts of an item, each by its own --part
function partArgs(parts) {
    var out = [];
    (parts || []).forEach(function (key) {
        if (typeof key === "string" && key !== "")
            out.push("--part", key);
    });
    return out;
}

// the install, update or removal command for an item: named parts go alone, and an update
// of an item installed in parts refetches those parts, never the whole item
function storeCommand(verb, category, id, parts, installedParts) {
    var named = Array.isArray(parts) && parts.length > 0 ? parts
        : verb === "update" && Array.isArray(installedParts) ? installedParts : [];
    return ["ryostore", verb === "remove" ? "remove" : "install", category, id].concat(partArgs(named));
}

// the first few widget labels of a set and how many more it brings, so a set of a
// hundred faces still reads in one line
function widgetPreview(card, max) {
    var all = card && Array.isArray(card.widgets) ? card.widgets.map(function (w) { return w.label; }) : [];
    var n = Math.max(1, Math.floor(Number(max) || 6));
    return {shown: all.slice(0, n), more: Math.max(0, all.length - n), count: all.length};
}
