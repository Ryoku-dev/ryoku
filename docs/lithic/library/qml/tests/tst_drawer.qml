import QtQuick
import QtTest
import Lithic

Item {
    id: host
    width: 800
    height: 540

    Plaque {
        id: trigger
        text: "Open drawer"
    }

    Drawer {
        id: drawer
        drawerWidth: 404
        opener: trigger
        onOpened: field.forceActiveFocus()

        TextField {
            id: field
            x: 24
            y: 32
        }
    }

    TestCase {
        name: "DrawerMotion"
        when: windowShown
        property bool originalReduceMotion

        function init() {
            originalReduceMotion = Lithic.reduceMotion;
            Lithic.reduceMotion = false;
            trigger.forceActiveFocus(Qt.TabFocusReason);
        }

        function cleanup() {
            drawer.close();
            tryCompare(drawer, "visible", false);
            Lithic.reduceMotion = originalReduceMotion;
        }

        function test_fixedLayoutAndSettledFocus() {
            if (Lithic.style.look.layer)
                skip("Lithic's own look");
            drawer.open();
            tryVerify(() => drawer._reveal > 0 && drawer._reveal < 1);
            const position = field.mapToItem(host, 0, 0);
            compare(drawer.x + drawer.width, host.width);
            verify(field.enabled);
            mouseClick(field, field.width / 2, field.height / 2);
            keyClick(Qt.Key_Tab);
            verify(!field.activeFocus);
            verify(drawer._bend > 0);

            tryCompare(drawer, "opened", true);
            compare(field.mapToItem(host, 0, 0), position);
            verify(field.activeFocus);
            verify(!drawer._moving);

            keyClick(Qt.Key_Escape);
            tryVerify(() => drawer._reveal < 1 && drawer._reveal > 0);
            verify(drawer._bend < 0);
            compare(field.mapToItem(host, 0, 0), position);
            verify(field.enabled);
            verify(!field.activeFocus);
            tryCompare(drawer, "visible", false);
            verify(trigger.activeFocus);
        }

        function test_reversalKeepsTheVisibleOutline() {
            drawer.open();
            tryVerify(() => drawer._reveal > 0 && drawer._reveal < 1);
            const outline = drawer._outline;
            drawer.close();
            compare(drawer._outline, outline);
            tryVerify(() => drawer._bend < 0 && drawer._reveal > 0);

            const retreating = drawer._outline;
            drawer.open();
            compare(drawer._outline, retreating);
            tryCompare(drawer, "opened", true);
        }

        function test_reducedMotionSettlesAtTheSameEdge() {
            Lithic.reduceMotion = true;
            drawer.edge = Qt.LeftEdge;
            try {
                drawer.open();
                tryCompare(drawer, "opened", true);
                compare(drawer.x, 0);
                compare(drawer._reveal, 1);
                verify(!drawer._moving);
                verify(field.activeFocus);
                mouseClick(host, host.width - 5, 5);
                tryCompare(drawer, "visible", false);
                verify(trigger.activeFocus);
            } finally {
                drawer.edge = Qt.RightEdge;
            }
        }
    }
}
