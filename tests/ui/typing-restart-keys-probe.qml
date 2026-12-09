import QtQuick
import QtTest
import Quickshell
import "typing" as Typing

ShellRoot {
    id: root

    property var values: ({ "typing.mode": "words", "typing.words": 10, "typing.sounds.enabled": false,
        "typing.history.enabled": false })
    property int escapes: 0
    property int step: 0

    QtObject {
        id: kitStub
        function get(key, fallback) { return root.values[key] !== undefined ? root.values[key] : fallback; }
        function set(key, value) { root.values[key] = value; }
    }

    FloatingWindow {
        implicitWidth: 1100
        implicitHeight: 800
        visible: true

        Item {
            anchors.fill: parent
            // Stands in for Kit's frame: an Escape the test does not consume ends up here.
            Keys.onPressed: event => {
                if (event.key === Qt.Key_Escape) {
                    root.escapes++;
                    event.accepted = true;
                }
            }

            TextInput {
                id: elsewhere
                width: 100
                height: 20
            }

            Typing.TypingContent {
                id: content
                anchors.fill: parent
                kit: kitStub
                current: true
                section: "test"
            }
        }
    }

    TestEvent {
        id: keys
    }

    function require(condition, label) {
        if (!condition)
            throw new Error("TYPING-RESTART-PROBE-FAIL " + label);
    }

    function find(item, matches) {
        if (matches(item))
            return item;
        for (let index = 0; index < item.children.length; index++) {
            const found = root.find(item.children[index], matches);
            if (found)
                return found;
        }
        return null;
    }

    function type(text) {
        for (const character of text)
            keys.keyClickChar(character, Qt.NoModifier, -1);
    }

    function press(key, modifiers) {
        keys.keyClick(key, modifiers ?? Qt.NoModifier, -1);
    }

    Timer {
        interval: 300
        repeat: true
        running: true
        onTriggered: {
            const view = root.find(content, item => item.objectName === "typing-test");
            const engine = view ? root.find(view, item => item.engine !== undefined && item.personalBest !== undefined)?.engine : null;
            if (!engine || engine.state === "loading")
                return;
            switch (root.step++) {
            case 0:
                root.press(Qt.Key_Return);
                root.require(engine.isReady, "Enter before typing leaves the test ready");
                root.type(view.targetText.slice(0, 4));
                root.require(engine.isRunning, "typing starts the test");
                root.press(Qt.Key_Return);
                root.require(engine.isReady && engine.inputText === "", "Enter mid-test restarts");
                root.type(view.targetText.slice(0, 4));
                root.press(Qt.Key_Escape);
                root.require(root.escapes === 1 && engine.isRunning, "Escape mid-test reaches Kit");
                view.restart(false);
                break;
            case 1:
                root.type(view.targetText);
                root.require(engine.isFinished, "a words test finishes");
                root.press(Qt.Key_Escape);
                root.require(root.escapes === 2 && engine.isFinished, "Escape on the results reaches Kit");
                root.press(Qt.Key_Return);
                root.require(engine.isReady, "Enter on the results starts the next test");
                break;
            case 2:
                root.type(view.targetText);
                elsewhere.forceActiveFocus();
                content.focusPulse++;
                break;
            case 3:
                root.press(Qt.Key_Return);
                root.require(engine.isReady, "Enter still restarts after the page takes focus again");
                view.store.quickRestart = true;
                root.type(view.targetText);
                root.press(Qt.Key_Tab);
                root.require(engine.isReady, "Quick restart's Tab works on the results");
                view.store.quickRestart = false;
                view.store.mode = "zen";
                break;
            case 4:
                root.type("free text");
                root.require(engine.isRunning && engine.mode === "zen", "zen starts");
                root.press(Qt.Key_Return);
                root.require(engine.isRunning && engine.inputText === "free text", "Enter leaves a zen session alone");
                root.press(Qt.Key_Return, Qt.ControlModifier);
                root.require(engine.isFinished, "Ctrl+Enter finishes zen");
                root.press(Qt.Key_Return);
                root.require(engine.isReady, "Enter on the zen results starts again");
                console.log("TYPING-RESTART-PROBE-PASS");
                Qt.quit();
                break;
            }
        }
    }
}
