import QtQuick
import QtTest
import Lithic

// Right to left the glyph moves to the right and the hint or clear button to the left,
// with the text keeping its room between them; left to right nothing moved.
Item {
    id: host
    width: 700
    height: 320

    Search {
        id: plain
        x: 20
        y: 20
        width: 340
        shortcutHint: "/"
        placeholderText: "Search settings"
    }
    Search {
        id: plainTyped
        x: 20
        y: 90
        width: 340
        text: "wallpaper"
    }
    Item {
        x: 20
        y: 160
        width: 340
        height: plain.height
        LayoutMirroring.enabled: true
        LayoutMirroring.childrenInherit: true
        Search {
            id: mirrored
            width: parent.width
            shortcutHint: "/"
            placeholderText: "Search settings"
        }
    }
    Item {
        x: 20
        y: 230
        width: 340
        height: plain.height
        LayoutMirroring.enabled: true
        LayoutMirroring.childrenInherit: true
        Search {
            id: mirroredTyped
            width: parent.width
            text: "wallpaper"
        }
    }

    TestCase {
        name: "SearchMirror"
        when: windowShown

        function named(item, prop, value) {
            let found = null;
            (function walk(node) {
                for (let i = 0; i < node.children.length && !found; i++) {
                    const child = node.children[i];
                    if (child[prop] === value)
                        found = child;
                    else
                        walk(child);
                }
            })(item);
            return found;
        }

        function box(item, origin) {
            return item.mapToItem(origin, 0, 0, item.width, item.height);
        }

        function strip(search) {
            return { left: search.leftPadding, right: search.width - search.rightPadding };
        }

        function standsClear(a, b, note) {
            verify(a.right <= b.left + 0.5 || b.right <= a.left + 0.5, note);
        }

        function test_leftToRightUnchanged() {
            const inset = plain._s.size.searchIconInset;
            fuzzyCompare(box(named(plain, "name", "search"), plain).x, inset, 0.5, "the glyph stands where it did");
            compare(plain.leftPadding, plain._s.size.searchLeading);
            compare(plain.rightPadding, named(plain, "text", "/").implicitWidth + inset);
            compare(plainTyped.rightPadding,
                    LithicTokens.size.searchClear + plainTyped._s.size.searchClearInset * 2,
                    "a typed search keeps its room for the clear button");
        }

        function test_leftToRightStandClear() {
            standsClear(box(named(plain, "name", "search"), plain), strip(plain), "the glyph clears the text");
            standsClear(strip(plain), box(named(plain, "text", "/"), plain), "the text clears the hint");
            standsClear(box(named(plainTyped, "name", "search"), plainTyped), strip(plainTyped), "the glyph clears the text");
            standsClear(strip(plainTyped), box(named(plainTyped, "glyph", "close"), plainTyped), "the text clears the button");
        }

        function test_mirroredEmptyStandClear() {
            const hint = named(mirrored, "text", "/");
            const inset = mirrored._s.size.searchIconInset;
            fuzzyCompare(box(named(mirrored, "name", "search"), mirrored).right, mirrored.width - inset, 0.5,
                         "the glyph moved to the right");
            compare(mirrored.rightPadding, mirrored._s.size.searchLeading, "and took its room with it");
            compare(mirrored.leftPadding, hint.implicitWidth + inset, "the hint's room moved left");
            standsClear(box(named(mirrored, "name", "search"), mirrored), strip(mirrored), "the glyph clears the text");
            standsClear(strip(mirrored), box(hint, mirrored), "the text clears the hint");
        }

        function test_mirroredTypedStandClear() {
            const clear = box(named(mirroredTyped, "glyph", "close"), mirroredTyped);
            fuzzyCompare(clear.left, mirroredTyped._s.size.searchClearInset, 0.5, "the clear button moved left");
            compare(mirroredTyped.leftPadding,
                    LithicTokens.size.searchClear + mirroredTyped._s.size.searchClearInset * 2);
            compare(mirroredTyped.rightPadding, mirroredTyped._s.size.searchLeading);
            standsClear(box(named(mirroredTyped, "name", "search"), mirroredTyped), strip(mirroredTyped),
                        "the glyph clears the text");
            standsClear(strip(mirroredTyped), clear, "the text clears the button");
        }
    }
}
