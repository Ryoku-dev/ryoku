import QtQuick
import QtTest
import Quickshell
import Lithic
import "modules/overview" as O

// The overview's desktop strip: in Material the dot of the space you are on stretches into a
// short pill, as Material's pager dots do; the other styles keep round dots of one size.
ShellRoot {
    FloatingWindow {
        visible: true
        implicitWidth: 400
        implicitHeight: 200
        color: "black"

        O.DesktopStrip {
            id: strip
            ov: QtObject {
                readonly property var deskList: [0]
                readonly property int activeDesktop: 0
                property int viewedDesktop: 0
                function deskDots(d) { return [{ busy: true, here: false }, { busy: true, here: true }, { busy: false, here: false }]; }
            }
        }

        TestCase {
            id: tests
            name: "OverviewStrip"
            when: ready
            property bool ready: false
            property Timer settle: Timer { running: true; interval: 500; onTriggered: tests.ready = true }

            function dots(item, out) {
                if (item.modelData !== undefined && item.modelData.here !== undefined)
                    out.push(item);
                for (let i = 0; i < item.children.length; i++)
                    dots(item.children[i], out);
                return out;
            }

            function test_hereDotStretchesInMaterial() {
                const found = dots(strip, []);
                compare(found.length, 3);
                const material = Lithic.design === "material";
                tryVerify(() => found[1].width === (material ? found[0].width * 16 / 6 : found[0].width), 2000);
                compare(found[2].width, found[0].width);
            }

            function cleanupTestCase() {
                console.log(qtest_results.failCount === 0 ? "OVERVIEW-STRIP-PROBE-PASS" : "OVERVIEW-STRIP-PROBE-FAIL");
            }
        }
    }
}
