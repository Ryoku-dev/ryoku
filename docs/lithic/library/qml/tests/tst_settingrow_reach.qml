import QtQuick
import QtTest
import Lithic

// a row draws its plane past its own sides, into a row group's inset or Lithic's hover margin;
// that strip lit up under the pointer and did nothing when pressed
Item {
    id: host
    width: 600
    height: 300

    Slab {
        x: 40
        y: 20
        width: 500
        group: true
        Column {
            width: parent.width
            SettingRow { id: row; width: parent.width; first: true; title: "Processor"; activatable: true }
            SettingRow { width: parent.width; title: "Graphics"; activatable: true }
        }
    }

    SignalSpy { id: spy; target: row; signalName: "activated" }

    TestCase {
        name: "SettingRowReach"
        when: windowShown

        function test_theDrawnPlaneTakesThePress() {
            const reach = row._reach;
            if (reach < 1)
                skip("this style draws the row within its own width");
            spy.clear();
            mouseClick(row, -reach + 1, row.height / 2);
            compare(spy.count, 1, "the left edge of the drawn plane activates the row");
            mouseClick(row, row.width + reach - 1, row.height / 2);
            compare(spy.count, 2, "and so does the right edge");
            mouseClick(row, -reach - 2, row.height / 2);
            compare(spy.count, 2, "past the plane nothing happens");
        }
    }
}
