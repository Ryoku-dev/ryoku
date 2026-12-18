import QtQuick
import QtTest
import Lithic

// Run by shinkigen-formats-picker.sh. The installer's keyboard page lays its Formats trigger
// over a hidden Picker; a click on the trigger also reached the Picker, which closed the menu
// the trigger had just opened (#1160). The trigger's TapHandler is read from the page itself.
Item {
    id: page
    width: 800
    height: 600

    Item {
        x: 100
        y: 500
        width: 300
        height: 34

        Picker {
            id: picker
            x: trigger.x
            y: trigger.height - LithicTokens.size.pickerHeight
            width: trigger.width
            opacity: 0
            activeFocusOnTab: false
            options: ["es_CO.UTF-8", "es_ES.UTF-8", "en_US.UTF-8"]
            currentIndex: 0
            overlayParent: page
        }
        Item {
            id: trigger
            x: 50
            width: 240
            height: parent.height
        }
    }

    TestCase {
        name: "ShinkigenFormatsPicker"
        when: windowShown

        function initTestCase() {
            const xhr = new XMLHttpRequest();
            xhr.open("GET", Qt.resolvedUrl("../installation/shinkigen/gui/pages/Keyboard.qml"), false);
            xhr.send();
            const handler = /id: trigger[\s\S]*?(TapHandler\s*\{[^{}]*\})/.exec(xhr.responseText);
            verify(handler, "the keyboard page has a Formats trigger with a TapHandler");
            Qt.createQmlObject("import QtQuick\n" + handler[1], trigger);
        }

        function test_clickOpensThenCloses() {
            verify(!picker.opened);
            mouseClick(trigger);
            tryVerify(() => picker.opened, 1000, "one click opens the Formats list");
            wait(300);
            verify(picker.opened, "the list stays open after the click");
            mouseClick(trigger);
            tryVerify(() => !picker.opened, 1000, "a second click closes it");
        }
    }
}
