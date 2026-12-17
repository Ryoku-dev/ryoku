import QtQuick
import QtTest
import Lithic

// the segments sit inside the track's rim and apart by the style's gap; a press on the rim or a
// gap used to do nothing, a fifth of a 36 high control
Item {
    id: host
    width: 500
    height: 200

    Segmented {
        id: control
        x: 20
        y: 20
        width: 360
        height: 40
        model: ["Live", "1 min", "3 min"]
        currentIndex: 1
    }

    TestCase {
        name: "SegmentedEdges"
        when: windowShown

        function test_rimAndGapsChooseTheNearestSegment() {
            const inset = Lithic.style.size.segmentInset;
            const gap = Lithic.style.size.segmentGap;
            if (gap >= 1) {
                const segment = (control.width - inset * 2 - gap * 2) / 3;
                control.currentIndex = 2;
                mouseClick(control, inset + segment + gap / 2, control.height / 2);
                verify(control.currentIndex < 2, "the gap between two segments chooses one of them");
            }
            if (inset < 1)
                return;
            mouseClick(control, 1, 1);
            compare(control.currentIndex, 0, "the top left rim chooses the first segment");
            mouseClick(control, control.width - 1, control.height - 1);
            compare(control.currentIndex, 2, "the bottom right rim chooses the last");
            mouseClick(control, control.width / 2, 1);
            compare(control.currentIndex, 1, "the top rim over the middle chooses the middle");
        }
    }
}
