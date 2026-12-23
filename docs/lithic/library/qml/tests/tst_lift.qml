import QtQuick
import QtTest
import Lithic

// a tile answers the pointer and a sheet's outline lights under it, in Lithic alone
Item {
    id: root
    width: 600
    height: 400

    Lift {
        id: tile
        width: 100
        height: 100
        glow: "#e9bd6a"
        Rectangle { id: picture; anchors.fill: parent; scale: tile.zoom }
    }
    DesignScope {
        id: other
        lithicDesign: "material"
        anchors.fill: parent
        Lift { id: still; width: 100; height: 100; Rectangle { anchors.fill: parent } }
    }
    CutRect { id: sheet; x: 250; y: 50; width: 300; height: 300; part: "pane"; lit: true; fill: Lithic.stone2 }

    TestCase {
        name: "Lift"
        when: windowShown

        function init() {
            tile.hovered = still.hovered = tile.pressed = false;
            tryCompare(tile, "zoom", 1);
        }

        function test_it_lifts_zooms_and_presses() {
            if (Lithic.reduceMotion) skip("reduced motion holds a tile still");
            const art = picture.parent;
            tile.hovered = true;
            tryCompare(art, "y", -4);
            tryCompare(picture, "scale", 1.045);
            tile.pressed = true;
            tryCompare(art, "y", 0);
            tryCompare(art, "scale", 0.97);
        }

        function test_other_styles_keep_still() {
            still.hovered = true;
            compare(still.zoom, 1);
            wait(50);
            compare(still.children[1].y, 0);
        }

        function findLight(item) {
            for (const child of item.children) {
                if (child.reach !== undefined && child._on !== undefined)
                    return child;
                const inner = findLight(child);
                if (inner) return inner;
            }
            return null;
        }

        function test_the_outline_lights_near_the_pointer_and_goes_out() {
            const light = findLight(sheet);
            verify(light);
            mouseMove(root, 5, 395);
            tryCompare(light, "_on", 0);
            // outside the sheet and within reach of its edge
            mouseMove(root, 230, 200);
            tryVerify(() => light._on === 1);
            compare(Math.round(light._at.x), -20);
            compare(light.reach, 190);
            mouseMove(root, 5, 395);
            tryCompare(light, "_on", 0);
        }
    }
}
