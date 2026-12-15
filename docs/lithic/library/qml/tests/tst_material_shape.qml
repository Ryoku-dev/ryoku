import QtQuick
import QtTest
import Lithic

Item {
    width: 120
    height: 120

    MaterialShape { id: cookie; width: 40; height: 40; shape: MaterialShape.Cookie9 }
    MaterialShape { id: wrapped; width: 40; height: 40; shape: 7 }
    MaterialShape { id: burst; width: 40; height: 40; shape: MaterialShape.SoftBurst }

    TestCase {
        name: "MaterialShape"
        when: windowShown

        // a still shape is one closed outline of cubics inside its box, and an index past the
        // set wraps instead of drawing nothing
        function test_outlineFillsItsBox() {
            const path = cookie.outline;
            verify(/^M[-0-9.]+ [-0-9.]+C/.test(path), path.slice(0, 40));
            verify(path.endsWith("Z"));
            const numbers = path.replace(/[MCZ]/g, " ").trim().split(/\s+/).map(Number);
            verify(numbers.every(n => n > -2 && n < 42), "every point stays near the 40 box");
            compare(wrapped.outline, burst.outline);
        }

        function test_shapesDiffer() {
            const sunny = Qt.createQmlObject('import Lithic; MaterialShape { width: 40; height: 40; shape: MaterialShape.Sunny }', cookie.parent);
            verify(sunny.outline !== cookie.outline);
            sunny.destroy();
        }
    }
}
