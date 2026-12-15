import QtQuick
import QtTest
import Lithic

Item {
    width: 300
    height: 120

    RowPlane { id: still; width: 280; height: 56 }
    RowPlane { id: focused; y: 60; width: 280; height: 56; focused: true }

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
    }
}
