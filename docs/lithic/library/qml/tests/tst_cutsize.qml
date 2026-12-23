import QtQuick
import QtTest
import Lithic

// Lithic.cutSize is design.CutSize in Go, with the same table: an app names one cut and a
// small control wears less of it than a panel. The round styles still read their own steps.
TestCase {
    name: "CutSize"

    CutRect {
        id: named
        width: 120
        height: 36
        part: "button"
    }

    CutRect {
        id: raw
        width: 120
        height: 32
        cut: 8
    }

    function test_the_shape_sets_the_cut() {
        for (var row of [[8, 32, 4], [8, 48, 4.5], [8, 64, 8], [8, 320, 12], [8, 2000, 14], [16, 320, 16],
                         [3, 20, 3], [5, 28, 4], [12, 10, 4], [16, 64, 4], [12, 48, 4], [0, 100, 0], [-2, 100, 0]]) {
            compare(Lithic.cutSize(row[0], row[1], 4000), row[2], "cut " + row[0] + " on " + row[1]);
            compare(Lithic.cutSize(row[0], 4000, row[1]), row[2]);
        }
    }

    function test_only_lithic_fits_it() {
        compare(Lithic.cornerRadius(8, 120, 32, "lithic"), 4);
        compare(Lithic.cornerRadius(8, 120, 40, "material"), 12);
        compare(Lithic.cornerRadius(8, 120, 40, "adwaita"), 12);
        compare(Lithic.cornerRadius(8, 120, 40, "fluent"), 8);
    }

    CutClip { id: clip; width: 400; height: 560; part: "card" }
    CutClip { id: clipNamed; width: 400; height: 560; cut: 8 }

    // a picture clipped to a part has that part's outline round it, so both take one corner
    function test_a_clip_takes_the_part_corner() {
        compare(clip._cut, Lithic.style.corner.card);
        compare(clipNamed._cut, Lithic.cutSize(8, 400, 560));
    }

    // a part's number is already right for the part
    function test_a_part_is_never_fitted() {
        if (Lithic.shape.shape === "round")
            skip("run with LITHIC_DESIGN=lithic");
        compare(named._radius(named.cut), LithicStyles.lithic.corner.button);
        compare(raw._radius(raw.cut), 4);
    }
}
