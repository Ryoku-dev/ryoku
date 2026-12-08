pragma Singleton

import QtQuick
import Quickshell

// where the pointer is, for everyone. Qt 6 gives hover to the topmost item under the
// pointer and its ancestors only, never to an overlapping sibling below it, so art effects
// (lens, callouts, the dot field, the rulers) never own a HoverHandler: they read this. The
// frame's root HoverHandler writes x, y and inside; interactive controls claim themselves
// through a Magnet so the Reticle can bracket them; a Lens under the pointer claims itself
// as the art being surveyed
Singleton {
    id: root

    // window px
    property real x: -1
    property real y: -1
    property bool inside: false
    // px per second, smoothed
    property real vx: 0
    property real vy: 0
    // the interactive control under the pointer, and what to call it
    property Item target: null
    property string targetLabel: ""
    // where the Reticle prints the label: "auto" (beside short targets, above tall ones),
    // "right", "left", "above" or "none"
    property string targetSide: "auto"
    // the art the pointer is surveying (a Lens), or null
    property Item art: null
    // the camera is panning: what lies under the pointer is changing under a still pointer,
    // so the Reticle shows neither art nor brackets until it settles
    property bool moving: false

    // the world moved under a still pointer (a pan ended): everything that maps the pointer
    // into itself (Lens, Callouts, DotField) re-reads it, as if the pointer had moved
    function resettle() {
        root.xChanged();
        root.yChanged();
    }

    property real _t: 0

    // the frame writes every pointer move here
    function move(px, py) {
        const now = Date.now();
        const dt = root._t > 0 ? Math.max(1, now - root._t) / 1000 : 0;
        if (dt > 0 && dt < 0.25) {
            // about half the change each 16 ms: smooth, never runaway
            const k = Math.min(1, dt * 30);
            root.vx += ((px - root.x) / dt - root.vx) * k;
            root.vy += ((py - root.y) / dt - root.vy) * k;
        } else {
            root.vx = 0;
            root.vy = 0;
        }
        root._t = now;
        root.x = px;
        root.y = py;
    }

    function leave() {
        root.inside = false;
        root.vx = 0;
        root.vy = 0;
        root._t = 0;
    }

    function claim(item, label, side) {
        if (!item)
            return;
        root.target = item;
        root.targetLabel = String(label || "");
        root.targetSide = side ? String(side) : "auto";
    }

    function release(item) {
        if (root.target === item) {
            root.target = null;
            root.targetLabel = "";
            root.targetSide = "auto";
        }
    }

    function claimArt(item) {
        if (item)
            root.art = item;
    }

    function releaseArt(item) {
        if (root.art === item)
            root.art = null;
    }
}
