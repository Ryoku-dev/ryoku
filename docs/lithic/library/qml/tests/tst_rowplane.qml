import QtQuick
import QtTest
import Lithic

Item {
    width: 300
    height: 120

    RowPlane { id: still; width: 280; height: 56 }
    RowPlane { id: focused; y: 60; width: 280; height: 56; focused: true }
    Tablet { id: idleTablet; y: 120; width: 280; text: "ubuntu" }
    Tablet { id: focusTablet; y: 200; width: 280; text: "alpine"; previewState: "focus" }

    TestCase {
        name: "RowPlane"
        when: windowShown

        // Material marks keyboard focus with a 0.10 layer as well as the ring; the other
        // styles mark it with the ring alone, so their plane stays as it was
        function test_focusLayerOnlyWhereTheStyleHasOne() {
            const layer = Lithic.style.alpha.focusFill;
            if (Lithic.style.id === "material")
                compare(layer, 0.1);
            else
                compare(layer, 0);
            if (layer > 0)
                verify(!Qt.colorEqual(focused.fill, still.fill), "a focused row shows a layer");
            else
                verify(Qt.colorEqual(focused.fill, still.fill), "a focused row keeps its plane");
        }

        // the shared state layer takes focus the same way, for buttons, chips, tabs and rails
        function test_stateFillTakesFocus() {
            const base = Lithic.stone3;
            const ink = Lithic.fg;
            const focusedFill = Lithic.stateFill(base, ink, false, false, true);
            if (Lithic.style.alpha.focusFill > 0)
                verify(!Qt.colorEqual(focusedFill, base), "focus shows a layer");
            else
                verify(Qt.colorEqual(focusedFill, base), "focus leaves the fill");
            verify(Qt.colorEqual(Lithic.stateFill(base, ink, false, false), base), "rest stays the base");
            verify(Qt.colorEqual(Lithic.stateFill(base, ink, true, false, false), Lithic.stateFill(base, ink, true, false)),
                   "hover alone is unchanged");
        }

        // a tablet takes the same focus layer as a row, as the Go tablet does
        function test_tabletFocusLayer() {
            const rest = idleTablet.background.fill, lit = focusTablet.background.fill;
            if (Lithic.style.alpha.focusFill > 0)
                verify(!Qt.colorEqual(lit, rest), "a focused tablet shows a layer");
            else
                verify(Qt.colorEqual(lit, rest), "a focused tablet keeps its plane");
        }
    }
}
