// Tray pins follow the app's StatusNotifier id, which stays the same when the
// app reconnects. The D-Bus service name changes with the connection and is
// only used to route actions. Every Electron app registers as
// chrome_status_icon_N, so those also carry the tooltip title, as Waybar does.

function key(value) {
    if (typeof value === "string")
        return value.trim();
    if (!value)
        return "";
    const id = String(value.id || "").trim();
    if (id.indexOf("chrome_status_icon_") === 0) {
        const title = String(value.tooltip && value.tooltip.title || value.title || "").trim();
        if (title)
            return id + ":" + title;
    }
    return id || String(value.service || "").trim();
}

function isPinned(value, pinned) {
    const id = key(value);
    return id.length > 0 && Array.isArray(pinned) && pinned.indexOf(id) >= 0;
}

function nextPinned(value, pinned) {
    const id = key(value);
    const next = Array.isArray(pinned) ? pinned.slice() : [];
    if (!id)
        return next;
    const index = next.indexOf(id);
    if (index >= 0)
        next.splice(index, 1);
    else
        next.push(id);
    return next;
}

function displayName(item, fallback) {
    if (!item)
        return fallback;
    let name = String(item.title || "").trim();
    if (!name)
        name = String(item.tooltip && item.tooltip.title || "").trim();
    if (!name)
        name = String(item.id || "").trim();
    const slash = name.lastIndexOf("/");
    if (slash >= 0 && slash < name.length - 1)
        name = name.substring(slash + 1);
    name = name.replace(/^org\.(kde|ayatana|freedesktop)\./i, "")
        .replace(/[_-]+/g, " ");
    return name || fallback;
}

if (typeof module !== "undefined" && module.exports)
    module.exports = { key, isPinned, nextPinned, displayName };
