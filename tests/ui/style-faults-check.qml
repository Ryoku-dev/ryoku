import QtQuick
import "style-faults.js" as Faults

// The checker's own check: a row scrolled out of its list is under nothing, so a line pinned
// below the list must not be blamed on it, while words that do leave their shape still are.
Item {
    id: root
    width: 300
    height: 200
    component Shape: Item {
        property real cutTopLeft: 4
        property real cutTopRight: 4
        property real cutBottomRight: 4
        property real cutBottomLeft: 4
        property color fill: "black"
        property bool rounded: true
        property real strokeWidth: 0
        property color strokeColor: "black"
        function _radius(v) { return v; }
    }
    // a row half scrolled away behind the pinned line below it
    Item {
        width: 300; height: 100; clip: true
        Shape { y: 80; width: 248; height: 40 }
    }
    Shape { y: 80; width: 248; height: 52; Text { x: 20; y: 28; text: "Updates"; font.pixelSize: 16 } }
    // words that really leave their shape
    Shape { y: 160; width: 90; height: 24; Text { x: 4; y: 4; text: "much too long for it"; font.pixelSize: 14 } }
    // a name with no room at all, and one whose parent folded away
    Item { width: 100; height: 20; Text { width: 0; text: "gone"; font.pixelSize: 14 } }
    Item { width: -20; height: 20; Text { width: parent.width; text: "crossed"; elide: Text.ElideRight; font.pixelSize: 14 } }
    Item { width: 0; height: 20; Text { width: 0; text: "folded"; font.pixelSize: 14 } }
    Component.onCompleted: {
        const found = JSON.stringify(Faults.faults(root).faults.map(f => f.words + ": " + f.kind));
        const want = JSON.stringify(["gone: has no room", "crossed: has no room", "much too long for it: leaves its shape"]);
        console.log(found === want ? "STYLE-FAULTS-CHECK-PASS" : "STYLE-FAULTS-CHECK-FAIL " + found);
        Qt.quit();
    }
}
