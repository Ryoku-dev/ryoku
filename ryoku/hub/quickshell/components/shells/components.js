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
            var card = gated(Object.assign({}, owner, {
                id: owner.category + "/" + owner.id + "/" + id,
                category: kind,
                componentId: id,
                componentInstalled: !!local,
                ownerId: owner.id,
                ownerCategory: owner.category,
                name: preview && preview.name || local && local.name || id,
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
            name: part.name || part.id, summary: part.itemName || part.itemId, screenshots: [], art: ""});
    });
    return out.sort(function(a,b) { return a.name.localeCompare(b.name); });
}
