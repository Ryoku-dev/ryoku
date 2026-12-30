import QtQuick
import QtTest
import Lithic

// A blade grows from the side its scale starts on: mirrored, a quarter fills at the right
// end and stands empty at the left, and left to right nothing moved.
Item {
    id: host
    width: 700
    height: 400

    Rectangle { anchors.fill: parent; color: Lithic.stone2 }

    BladeMeter { id: meter; x: 20; y: 20; width: 300; height: 8; value: 0.25 }
    Item {
        x: 20; y: 60; width: 300; height: 8
        LayoutMirroring.enabled: true
        LayoutMirroring.childrenInherit: true
        BladeMeter { id: meterMirrored; width: parent.width; height: parent.height; value: 0.25 }
    }
    DesignScope {
        lithicDesign: "material"
        x: 20; y: 110; width: 300; height: 8
        BladeMeter { id: meterRound; width: parent.width; height: parent.height; value: 0.25 }
    }
    DesignScope {
        lithicDesign: "material"
        LayoutMirroring.enabled: true
        LayoutMirroring.childrenInherit: true
        x: 20; y: 150; width: 300; height: 8
        BladeMeter { id: meterRoundMirrored; width: parent.width; height: parent.height; value: 0.25 }
    }
    BladeProgress { id: run; x: 20; y: 210; width: 300; height: 8; value: 0.25 }
    Item {
        x: 20; y: 250; width: 300; height: 8
        LayoutMirroring.enabled: true
        LayoutMirroring.childrenInherit: true
        BladeProgress { id: runMirrored; width: parent.width; height: parent.height; value: 0.25 }
    }
    DesignScope {
        lithicDesign: "material"
        x: 20; y: 300; width: 300; height: 8
        BladeProgress { id: runRound; width: parent.width; height: parent.height; value: 0.25 }
    }
    DesignScope {
        lithicDesign: "material"
        LayoutMirroring.enabled: true
        LayoutMirroring.childrenInherit: true
        x: 20; y: 340; width: 300; height: 8
        BladeProgress { id: runRoundMirrored; width: parent.width; height: parent.height; value: 0.25 }
    }

    TestCase {
        id: cases
        name: "BladeMirror"
        when: windowShown

        readonly property var blades: [
            { b: meter, name: "meter", mirrored: false },
            { b: meterMirrored, name: "meter mirrored", mirrored: true },
            { b: meterRound, name: "meter round", mirrored: false },
            { b: meterRoundMirrored, name: "meter round mirrored", mirrored: true },
            { b: run, name: "progress", mirrored: false },
            { b: runMirrored, name: "progress mirrored", mirrored: true },
            { b: runRound, name: "progress round", mirrored: false },
            { b: runRoundMirrored, name: "progress round mirrored", mirrored: true }
        ]
        // a probe clear of a cut or rounded end, a gap and the stop dot
        readonly property int room: 12

        function fillColour(b) {
            return b.fill !== undefined ? b.fill : Lithic.paint("progress", b._s);
        }

        // the blade turns itself round, so its place is taken through its parent
        function frame(b) {
            const at = b.parent.mapToItem(host, b.x, b.y);
            return { x: at.x, y: at.y, width: b.width, height: b.height };
        }

        function pixel(image, box, fromRight, inset) {
            const x = fromRight ? box.x + box.width - inset : box.x + inset;
            return image.pixel(Math.round(x), Math.round(box.y + box.height / 2));
        }

        function test_the_wrapper_mirrors_the_blade() {
            for (const f of blades)
                compare(f.b._mirrored, f.mirrored, f.name + " follows its wrapper");
        }

        function test_a_quarter_fills_from_the_scale_start() {
            for (const f of blades) {
                waitForRendering(f.b);
                const image = grabImage(host);
                const colour = fillColour(f.b);
                const box = frame(f.b);
                const start = pixel(image, box, f.mirrored, room);
                const far = pixel(image, box, !f.mirrored, room);
                verify(Qt.colorEqual(start, colour),
                       f.name + " is filled at the end its scale starts on, saw " + start);
                verify(!Qt.colorEqual(far, colour),
                       f.name + " is empty at the other end, saw " + far);
                let n = room;
                while (n < box.width - room && Qt.colorEqual(pixel(image, box, f.mirrored, n), colour))
                    n++;
                verify(Math.abs(n - box.width / 4) <= box.width * 0.06,
                       f.name + " fills a quarter: " + n + " of " + box.width);
            }
        }
    }
}
