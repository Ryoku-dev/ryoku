import QtQuick
import QtTest
import Lithic

// Older shell parts name Material roles directly. A round design must hand them its own
// roles, not Lithic's stones: the containers once came back as greys, so selected chips,
// tonal buttons and the third accent all lost their colour.
TestCase {
    name: "MaterialRoles"

    function test_round_design_wears_its_table() {
        if (Lithic.shape.palette !== "desktop")
            skip("run with LITHIC_DESIGN=material, adwaita or fluent");
        // the table is the fixed palette's; a reader who follows the wallpaper gets its colours,
        // so name the mode outright for this check and put theirs back after
        var mode = Lithic.mode;
        Lithic.mode = Lithic.dark ? "dark" : "light";
        try {
            var roles = Lithic.materialRoles;
            var key = (Lithic.dark ? "dark" : "light") + (Lithic.contrast === "high" ? "High" : "");
            var table = LithicStyles.colours[key];
            for (var role of ["surface", "surfaceContainer", "surfaceContainerHighest",
                              "secondaryContainer", "onSecondaryContainer", "tertiary",
                              "tertiaryContainer", "errorContainer", "primaryContainer"])
                verify(Qt.colorEqual(roles[role], table[role]), role + " is " + roles[role] + ", wants " + table[role]);
            verify(!Qt.colorEqual(roles.secondaryContainer, roles.surfaceContainer), "the selection is not a grey");
            verify(!Qt.colorEqual(roles.tertiary, roles.primary), "the third accent is its own");
        } finally {
            Lithic.mode = mode;
        }
    }

    // the ten tonal icon colours: each glyph reads on its circle, and no two hues come out alike
    function test_tonal_containers() {
        function luminance(c) {
            var lin = v => v <= 0.04045 ? v / 12.92 : Math.pow((v + 0.055) / 1.055, 2.4);
            return 0.2126 * lin(c.r) + 0.7152 * lin(c.g) + 0.0722 * lin(c.b);
        }
        var seen = [];
        for (var i = 0; i < Lithic.tonalHues.length; ++i) {
            var t = Lithic.tonal(i);
            var a = luminance(t.fill), b = luminance(t.ink);
            var ratio = (Math.max(a, b) + 0.05) / (Math.min(a, b) + 0.05);
            verify(ratio >= 4.5, "hue " + i + " reads at " + ratio.toFixed(2));
            for (var s of seen)
                verify(!Qt.colorEqual(s, t.fill), "hue " + i + " repeats another");
            seen.push(t.fill);
        }
        verify(Qt.colorEqual(Lithic.tonal(Lithic.tonalHues.length).fill, Lithic.tonal(0).fill), "the hues wrap round");
    }

    function test_lithic_names_none() {
        if (Lithic.shape.palette === "desktop")
            skip("run with LITHIC_DESIGN=lithic");
        compare(Object.keys(Lithic.materialRoles).length, 0);
    }
}
