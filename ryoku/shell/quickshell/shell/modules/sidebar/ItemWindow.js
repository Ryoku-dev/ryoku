// Whether a store sidebar draws outside the sidebar, in a window of its own: it
// is loaded and puts nothing of any size inside itself.
function drawsItself(item) {
    return !!item && item.childrenRect.width <= 0 && item.childrenRect.height <= 0;
}
