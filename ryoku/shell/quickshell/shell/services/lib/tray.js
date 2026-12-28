function action(item, button) {
    if (!item || !item.service)
        return "";
    if (button === "middle")
        return "secondaryActivate";
    if (button === "right" || item.itemIsMenu)
        return item.menu ? "menu" : "contextMenu";
    return "activate";
}

function scroll(angle, pixel) {
    const delta = angle.x || angle.y ? angle : pixel;
    if (!delta.x && !delta.y)
        return null;
    return Math.abs(delta.y) >= Math.abs(delta.x)
        ? { delta: delta.y, orientation: "vertical" }
        : { delta: delta.x, orientation: "horizontal" };
}

function submenu(node) {
    return !!node && node.type !== "separator"
        && (node.submenu === true || (Array.isArray(node.children) && node.children.length > 0));
}

function mark(node) {
    if (!node.toggleType)
        return "";
    if (node.toggleState === -1)
        return "indeterminate_check_box";
    if (node.toggleType === "radio")
        return node.toggleState === 1 ? "radio_button_checked" : "radio_button_unchecked";
    return node.toggleState === 1 ? "check_box" : "check_box_outline_blank";
}

function label(node) {
    const text = String(node.label || "").replace(/__|_/g, match => match === "__" ? "_" : "");
    return node.shortcut ? text + "    " + node.shortcut : text;
}

if (typeof module !== "undefined" && module && module.exports)
    module.exports = { action, scroll, submenu, mark, label };
