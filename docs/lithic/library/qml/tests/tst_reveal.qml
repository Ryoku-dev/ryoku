import QtQuick
import QtTest
import Lithic

Item {
    width: 200
    height: 200

    Rectangle { id: box; width: 40; height: 40 }
    Reveal { id: rise; item: box; order: 1 }

    TestCase {
        name: "Reveal"
        when: windowShown

        // The rise comes from the style: Material's first screen travels further and slower
        function test_risesByTheStyle() {
            if (Lithic.reduceMotion) skip("reduced motion shows the item at once");
            rise.play();
            compare(rise.shift.y, Lithic.style.size.workPaneRise);
            compare(box.opacity, 0);
            if (Lithic.style.id === "material") {
                compare(Lithic.style.size.workPaneRise, 28);
                compare(Lithic.style.motion.reveal, 446);
            } else if (Lithic.style.id === "lithic") {
                compare(Lithic.style.size.workPaneRise, 13);
                compare(Lithic.style.motion.reveal, 300);
            }
            tryCompare(rise.shift, "y", 0, 3000);
            tryCompare(box, "opacity", 1, 3000);
        }
    }
}
