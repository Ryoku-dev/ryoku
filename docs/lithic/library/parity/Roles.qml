import QtQuick
import Lithic

Item {
    readonly property var roleNames: ["ground", "stone1", "stone2", "stone3", "stone4", "slab", "field", "vein", "edge", "fg", "fg2", "fg3", "sel", "onSel", "onSel2", "gold", "onGold", "goldInk", "jade", "lapis", "amber", "jasper", "scrim", "container", "secondary", "secondaryInk", "accentContainer", "accentContainerInk", "primaryContainer", "inverse", "inverseInk", "inverseAccent", "white"]

    function hex(c) {
        var hexByte = function(v) {
            var s = Math.round(v * 255).toString(16);
            return s.length < 2 ? "0" + s : s;
        };
        return "#" + hexByte(c.r) + hexByte(c.g) + hexByte(c.b) + hexByte(c.a);
    }

    function report() {
        Lithic.contrast = Lithic.environment("LITHIC_CONTRAST") || "standard";
        Lithic.tint = Lithic.environment("LITHIC_TINT") || "off";
        var out = { source: Lithic.source };
        for (var i = 0; i < roleNames.length; ++i)
            out[roleNames[i]] = hex(Lithic[roleNames[i]]);
        // Go names the ink on the container onContainer, Lithic.qml containerInk
        out.onContainer = hex(Lithic.containerInk);
        console.log("ROLES " + JSON.stringify(out));
        Qt.quit();
    }

    Connections {
        target: Lithic
        function onPaletteReadyChanged() {
            if (Lithic.paletteReady)
                report();
        }
    }

    Component.onCompleted: if (Lithic.paletteReady) report()
}
