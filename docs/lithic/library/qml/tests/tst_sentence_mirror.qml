import QtQuick
import QtTest
import Lithic

// A mirrored window mirrors the flow only when the counted words (no mono
// codes, no names) lean right to left; an English one keeps running left to
// right and stands at the right edge.
Item {
    id: host
    width: 1100
    height: 470

    property var english: [{ text: "the " }, { text: "quick " }, { text: "fox" }]
    property var hebrew: [{ text: "של " }, { text: "עולם" }]
    property var mixedRelease: [
        { text: "85713af ", mono: true },
        { text: "replaces " },
        { text: "Ryoku Hyperion ", name: true },
        { text: "21f4a58. ", mono: true },
        { text: "One " },
        { text: "change. " },
        { text: "Follows " },
        { text: "unstable ", mono: true },
        { text: "updates. " },
        { text: "Checked " },
        { text: "זה " },
        { text: "עתה." }
    ]
    property var hebrewNamed: [
        { text: "בדיקה " },
        { text: "Ryoku Hyperion ", name: true },
        { text: "עודכן" }
    ]
    property var longEnglish: [
        { text: "localization " },
        { text: "arranges " },
        { text: "every " },
        { text: "sentence" }
    ]

    Sentence {
        id: plain
        x: 20
        y: 20
        width: 340
        spans: english
    }
    Item {
        x: 20
        y: 90
        width: 340
        height: 60
        LayoutMirroring.enabled: true
        LayoutMirroring.childrenInherit: true
        Sentence {
            id: mirroredEnglish
            width: parent.width
            spans: english
        }
    }
    Item {
        x: 20
        y: 160
        width: 340
        height: 60
        LayoutMirroring.enabled: true
        LayoutMirroring.childrenInherit: true
        Sentence {
            id: mirroredHebrew
            width: parent.width
            spans: hebrew
        }
    }
    Item {
        x: 20
        y: 230
        width: 160
        height: 90
        LayoutMirroring.enabled: true
        LayoutMirroring.childrenInherit: true
        Sentence {
            id: mirroredLongEnglish
            width: parent.width
            spans: longEnglish
        }
    }
    Item {
        x: 20
        y: 330
        width: 1060
        height: 60
        LayoutMirroring.enabled: true
        LayoutMirroring.childrenInherit: true
        Sentence {
            id: mirroredMixed
            width: parent.width
            spans: mixedRelease
        }
    }
    Item {
        x: 20
        y: 400
        width: 340
        height: 60
        LayoutMirroring.enabled: true
        LayoutMirroring.childrenInherit: true
        Sentence {
            id: mirroredHebrewNamed
            width: parent.width
            spans: hebrewNamed
        }
    }

    TestCase {
        name: "SentenceMirror"
        when: windowShown

        function boxes(sentence) {
            // the Repeater is a child of the Flow too
            const drawn = [...sentence.children[0].children].filter(child => child.modelData !== undefined);
            compare(drawn.length, sentence.spans.length, "one box per span");
            const words = [];
            for (let i = 0; i < drawn.length; i++) {
                const box = drawn[i];
                const origin = box.mapToItem(sentence, 0, 0);
                words.push({ left: origin.x, right: origin.x + box.implicitWidth, top: origin.y });
            }
            return words;
        }

        function test_englishInPlainWindowRunsRight() {
            const words = boxes(plain);
            fuzzyCompare(words[0].left, 0, 0.5, "the sentence starts at the left edge");
            compare(words[0].top, words[1].top, "the whole sentence fits one line");
            for (let i = 1; i < words.length; i++)
                verify(words[i].left >= words[i - 1].right - 0.5, "each word stands right of the last");
        }

        function test_englishInMirroredWindowStillRunsRight() {
            const words = boxes(mirroredEnglish);
            verify(words[1].left > words[0].left, "the second word stands right of the first");
            for (let i = 1; i < words.length; i++)
                verify(words[i].left > words[i - 1].left, "the sentence reads left to right");
            fuzzyCompare(words[words.length - 1].right, mirroredEnglish.width, 0.5,
                         "and the whole sentence ends at the right edge");
        }

        function test_hebrewInMirroredWindowRunsLeft() {
            const words = boxes(mirroredHebrew);
            fuzzyCompare(words[0].right, mirroredHebrew.width, 0.5,
                         "the first word ends at the right edge");
            verify(words[1].left < words[0].left, "the second word stands left of the first");
        }

        function test_englishTooLongWrapsAtTheLeft() {
            const words = boxes(mirroredLongEnglish);
            verify(words[words.length - 1].top > words[0].top, "the sentence wraps");
            fuzzyCompare(words[0].left, 0, 0.5, "and its first word starts the line at the left");
        }

        function test_mixedReleaseInMirroredWindowRunsRight() {
            const words = boxes(mirroredMixed);
            compare(words[0].top, words[words.length - 1].top, "the whole sentence fits one line");
            for (let i = 1; i < words.length; i++)
                verify(words[i].left > words[i - 1].left, "the English sentence with a Hebrew phrase reads left to right");
        }

        function test_hebrewAroundNameInMirroredWindowRunsLeft() {
            const words = boxes(mirroredHebrewNamed);
            fuzzyCompare(words[0].right, mirroredHebrewNamed.width, 0.5,
                         "the first word ends at the right edge");
            verify(words[1].left < words[0].left, "the name span stands left of the first word");
            verify(words[2].left < words[1].left, "the last word stands left of the name");
        }
    }
}
