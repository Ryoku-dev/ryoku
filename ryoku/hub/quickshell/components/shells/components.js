.pragma library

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
            var card = Object.assign({}, owner, {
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
            });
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
