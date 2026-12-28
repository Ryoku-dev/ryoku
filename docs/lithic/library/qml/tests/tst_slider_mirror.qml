import QtQuick
import QtTest
import Lithic

// A mirrored window's scale starts at the right, so a slider at a quarter fills from the
// right, its handle stands where a press puts that value, and Left and Right turn round.
Item {
    id: host
    width: 700
    height: 490

    Rectangle { anchors.fill: parent; color: Lithic.stone2 }

    // no hover: its colour would be read as another fill
    Slider { id: wake; x: 20; y: 20; width: 280; value: 25; hoverEnabled: false }
    Item {
        x: 20; y: 70; width: 280; height: 40
        LayoutMirroring.enabled: true
        LayoutMirroring.childrenInherit: true
        Slider { id: wakeMirrored; width: parent.width; value: 25; hoverEnabled: false }
    }
    DesignScope {
        lithicDesign: "material"
        x: 20; y: 130; width: 280; height: 44
        Slider { id: bar; width: parent.width; value: 25; hoverEnabled: false }
    }
    DesignScope {
        lithicDesign: "material"
        LayoutMirroring.enabled: true
        LayoutMirroring.childrenInherit: true
        x: 20; y: 190; width: 280; height: 44
        Slider { id: barMirrored; width: parent.width; value: 25; hoverEnabled: false }
    }
    DesignScope {
        lithicDesign: "adwaita"
        x: 20; y: 250; width: 280; height: 44
        Slider { id: adwaita; width: parent.width; value: 25; hoverEnabled: false }
    }
    DesignScope {
        lithicDesign: "adwaita"
        LayoutMirroring.enabled: true
        LayoutMirroring.childrenInherit: true
        x: 20; y: 310; width: 280; height: 44
        Slider { id: adwaitaMirrored; width: parent.width; value: 25; hoverEnabled: false }
    }
    DesignScope {
        lithicDesign: "fluent"
        x: 20; y: 370; width: 280; height: 44
        Slider { id: fluent; width: parent.width; value: 25; hoverEnabled: false }
    }
    DesignScope {
        lithicDesign: "fluent"
        LayoutMirroring.enabled: true
        LayoutMirroring.childrenInherit: true
        x: 20; y: 430; width: 280; height: 44
        Slider { id: fluentMirrored; width: parent.width; value: 25; hoverEnabled: false }
    }

    TestCase {
        id: cases
        name: "SliderMirror"
        when: windowShown

        readonly property var faces: [
            { s: wake, name: "wake", mirrored: false },
            { s: wakeMirrored, name: "wake mirrored", mirrored: true },
            { s: bar, name: "bar", mirrored: false },
            { s: barMirrored, name: "bar mirrored", mirrored: true },
            { s: adwaita, name: "adwaita", mirrored: false },
            { s: adwaitaMirrored, name: "adwaita mirrored", mirrored: true },
            { s: fluent, name: "fluent", mirrored: false },
            { s: fluentMirrored, name: "fluent mirrored", mirrored: true }
        ]
        // a probe clear of a rounded end, a hairline and the stop dot
        readonly property int room: 10

        function fillColour(s) {
            return s._s.look.slider === "wake" ? Lithic.sel : Lithic.paint("sliderFill", s._s);
        }

        function seen(image, s, x) {
            const at = s.mapToItem(host, s.leftPadding + x, s.height / 2);
            return image.pixel(Math.round(at.x), Math.round(at.y));
        }

        function side(image, s, f, fromStart) {
            const span = s.availableWidth;
            const right = f.mirrored ? fromStart : !fromStart;
            return seen(image, s, right ? span - room : room);
        }

        // how far the fill reaches from the side the scale starts on
        function reach(image, s, f) {
            const colour = fillColour(s);
            const span = s.availableWidth;
            let n = room;
            while (n < span - room) {
                if (!Qt.colorEqual(seen(image, s, f.mirrored ? span - 1 - n : n), colour))
                    break;
                n++;
            }
            return n;
        }

        function settle(s) {
            s.value = 25;
            tryCompare(s, "_energy", 0, 4000); // the wake swells the band while it runs
            waitForRendering(s);
        }

        // the face's own drawing, which is where the handle and the ring are placed
        function drawer(s) {
            for (const child of s.background.children) {
                if (child.item && child.item._at !== undefined)
                    return child.item;
            }
            return null;
        }

        function ring(s) {
            for (const child of s.background.children) {
                if (child.keyboardFocusVisible !== undefined)
                    return child;
            }
            return null;
        }

        function test_the_wrapper_mirrors_the_control() {
            for (const f of faces)
                compare(f.s.mirrored, f.mirrored, f.name + " follows its wrapper");
        }

        function test_a_quarter_fills_from_the_scale_start() {
            for (const f of faces) {
                const s = f.s;
                settle(s);
                const image = grabImage(host);
                const colour = fillColour(s);
                const span = s.availableWidth;
                verify(Qt.colorEqual(side(image, s, f, true), colour),
                       f.name + " is filled at the side its scale starts on, saw " + side(image, s, f, true));
                verify(!Qt.colorEqual(side(image, s, f, false), colour),
                       f.name + " is empty at the other end, saw " + side(image, s, f, false));
                const n = reach(image, s, f);
                verify(Math.abs(n - span / 4) <= span * 0.1 + 6,
                       f.name + " fills a quarter: " + n + " of " + span);
                // reach stops at the knob, so a fill that runs on behind it is looked for here
                verify(!Qt.colorEqual(seen(image, s, span / 2), colour), f.name + " is empty half way");
            }
        }

        function test_the_handle_stands_where_a_press_puts_the_value() {
            for (const f of faces) {
                const s = f.s;
                if (s._s.look.slider === "wake")
                    continue; // no handle to stand anywhere
                const face = s.background;
                const drawn = drawer(s);
                verify(drawn !== null, f.name + " draws a face");
                settle(s);
                const handle = face.mapToItem(s, drawn._at, face.height / 2);
                // looked at above the knob's middle, where Fluent puts a second colour
                const seat = s.mapToItem(host, handle.x, handle.y - s._s.size.sliderHandleWidth * 0.4);
                const drawnThere = grabImage(host).pixel(Math.round(seat.x), Math.round(seat.y));
                verify(Qt.colorEqual(drawnThere, Lithic.paint("sliderHandle", s._s)),
                       f.name + " draws its handle where a press puts the value, saw " + drawnThere);
                mouseClick(s, handle.x, handle.y);
                verify(Math.abs(s.value - 25) <= 3, f.name + " keeps 25 where its handle stands, got " + s.value);
                s.value = 25;
                const hoop = ring(s).mapToItem(s, ring(s).width / 2, ring(s).height / 2);
                verify(Math.abs(hoop.x - handle.x) <= 1, f.name + " rings the handle where it stands");
                mouseClick(s, hoop.x, hoop.y);
                verify(Math.abs(s.value - 25) <= 3, f.name + " keeps 25 where its ring stands, got " + s.value);
            }
        }

        function test_a_press_near_an_end_reads_the_scale() {
            for (const f of faces) {
                const s = f.s;
                s.value = 50;
                mouseClick(s, f.mirrored ? s.width - 6 : 6, s.height / 2);
                verify(s.value < 10, f.name + " reads low at the side its scale starts on, got " + s.value);
                s.value = 50;
                mouseClick(s, f.mirrored ? 6 : s.width - 6, s.height / 2);
                verify(s.value > 90, f.name + " reads high at the other end, got " + s.value);
            }
        }

        function test_the_keys_follow_the_scale() {
            for (const f of faces) {
                const s = f.s;
                s.value = 50;
                s.forceActiveFocus(Qt.MouseFocusReason);
                keyClick(f.mirrored ? Qt.Key_Right : Qt.Key_Left);
                verify(s.value < 50, f.name + ": the key away from the start lowers it, got " + s.value);
                const lowered = s.value;
                keyClick(f.mirrored ? Qt.Key_Left : Qt.Key_Right);
                verify(s.value > lowered, f.name + ": the key along the scale raises it, got " + s.value);
                const raised = s.value;
                keyClick(Qt.Key_Down);
                verify(s.value < raised, f.name + ": Down still lowers it, got " + s.value);
                keyClick(Qt.Key_Up);
                compare(Math.round(s.value), Math.round(raised), f.name + ": Up still raises it");
                keyClick(Qt.Key_Home);
                compare(s.value, 0, f.name + ": Home goes to the start");
                keyClick(Qt.Key_End);
                compare(s.value, 100, f.name + ": End goes to the end");
            }
        }

        // the wake is left at the value the move started from, not at the new one
        function test_the_wake_starts_where_the_value_was() {
            const was = Lithic.reduceMotion;
            Lithic.reduceMotion = false;
            for (const f of [ { s: wake, name: "wake", mirrored: false },
                              { s: wakeMirrored, name: "wake mirrored", mirrored: true } ]) {
                const s = f.s;
                settle(s);
                const far = f.mirrored ? 6 : s.width - 6;
                const near = f.mirrored ? s.width - 6 : 6;
                mousePress(s, far, s.height / 2);
                compare(s._direction, 1, f.name + ": a press up the scale runs the wake forward");
                verify(Math.abs(s._wakeX - 0.25) < 0.1, f.name + ": the wake starts where the value was, at " + s._wakeX);
                mouseRelease(s, far, s.height / 2);
                mousePress(s, near, s.height / 2);
                compare(s._direction, -1, f.name + ": the way back turns the wake round");
                mouseRelease(s, near, s.height / 2);
            }
            Lithic.reduceMotion = was;
        }
    }
}
