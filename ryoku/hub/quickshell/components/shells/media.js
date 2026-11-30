.pragma library

function screenshots(item, mode) {
    if (!item) return [];
    if (mode === "bar") {
        var parts = Array.isArray(item.previews) ? item.previews : [];
        var bar = parts.find(p => p.kind === "bar" && p.id === item.id);
        if (bar) return bar.screenshots || [];
    }
    return Array.isArray(item.screenshots) ? item.screenshots : [];
}

function groups(items) {
    var out = [];
    (items || []).forEach(item => {
        (item.previews || []).forEach(preview => out.push(preview));
    });
    return out;
}

function component(groups, kind, id) {
    var preview = (groups || []).find(p => p.kind === kind && p.id === id);
    return preview && Array.isArray(preview.screenshots) ? preview.screenshots : [];
}
