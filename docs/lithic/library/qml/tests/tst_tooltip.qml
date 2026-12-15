import QtQuick
import QtTest
import Lithic

Item {
    width: 300
    height: 200

    Rectangle { id: anchor; x: 100; y: 120; width: 60; height: 24 }
    Tooltip { id: tip; anchorItem: anchor; text: "Copy the path" }

    TestCase {
        name: "Tooltip"
        when: windowShown

        // its enter slide reads the scope's look; a missing scope once threw on every open
        function test_opensWithoutErrors() {
            failOnWarning(/TypeError|undefined/);
            tip.open();
            tryCompare(tip, "opened", true, 3000);
            tip.close();
        }
    }
}
