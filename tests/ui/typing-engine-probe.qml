import QtQuick
import Quickshell
import "typing" as Typing

ShellRoot {
    id: root

    readonly property var target: ["the", "quick", "brown", "fox", "jumps", "over", "the", "lazy",
        "dog", "while", "seven", "small", "birds", "sing"]

    Typing.TypingTestEngine {
        id: engine
        mode: "words"
        wordLimit: 100
        languagePack: ({ id: "probe", words: ["probe"] })
        onInputRejected: field.text = engine.inputText
    }

    TextInput {
        id: field
        onTextChanged: engine.updateInput(text)
    }

    function require(condition, label) {
        if (!condition)
            throw new Error("TYPING-ENGINE-PROBE-FAIL " + label);
    }

    function fresh(stopOnError) {
        engine.stopOnError = stopOnError;
        engine.reset(true);
        engine.applyTarget(root.target);
        field.text = "";
    }

    function typeOut(text) {
        root.fresh(false);
        for (let length = 1; length <= text.length; length++)
            engine.updateInput(text.slice(0, length));
        console.log("TYPING-ENGINE-PROBE accuracy " + engine.accuracy.toFixed(1)
            + "% wrong " + engine.incorrectInputEvents + " for \"" + text.split(" ")[1] + "\"");
        return engine.accuracy;
    }

    function typed(slip) {
        return root.target.map((word, index) => index === 1 ? slip : word).join(" ");
    }

    Timer {
        interval: 0
        running: true
        onTriggered: {
            root.require(root.target.join(" ").length >= 70, "target is about 70 characters");
            root.require(root.typeOut(root.target.join(" ")) === 100, "a perfect run scores 100%");
            root.require(root.typeOut(root.typed("quack")) >= 95, "one substitution stays above 95%");
            root.require(root.typeOut(root.typed("quck")) >= 95, "one dropped letter stays above 95%");
            root.require(root.typeOut(root.typed("quicck")) >= 95, "one extra letter stays above 95%");

            root.fresh(false);
            engine.updateInput("the qu");
            root.require(engine.nextExpectedChar === "i", "next key follows the current word");
            engine.updateInput("the quck");
            root.require(engine.nextExpectedChar === "k", "next key ignores a dropped letter elsewhere");
            engine.updateInput("the quick");
            root.require(engine.nextExpectedChar === " ", "a finished word expects a space");

            root.fresh(true);
            field.insert(field.cursorPosition, "the q");
            root.require(engine.inputText === "the q" && engine.incorrectInputEvents === 0, "correct letters are typed");
            field.insert(field.cursorPosition, "x");
            root.require(field.text === "the q" && engine.inputText === "the q", "a wrong letter is held back");
            root.require(engine.incorrectInputEvents === 1, "a held-back letter still counts as an error");
            field.insert(field.cursorPosition, "u");
            root.require(field.text === "the qu" && engine.incorrectInputEvents === 1, "the right letter goes through");
            field.insert(field.cursorPosition, " ");
            root.require(field.text === "the qu", "an unfinished word cannot be skipped");
            field.insert(field.cursorPosition, "ixck");
            root.require(field.text === "the qui" && engine.incorrectInputEvents === 3, "a paste stops at its first wrong letter");

            // Typing over a selection arrives as one text change: "qui" -> "x".
            root.fresh(true);
            field.text = "the quick";
            field.text = "the xck";
            root.require(field.text === "the quick" && engine.inputText === "the quick",
                "a rejected replacement keeps the selected letters");
            field.text = "the qxick";
            root.require(field.text === "the quick" && engine.inputText === "the quick",
                "a rejected pasted replacement keeps the selected letters");
            console.log("TYPING-ENGINE-PROBE-PASS");
            Qt.quit();
        }
    }
}
