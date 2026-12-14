import QtQuick
import QtTest
import Lithic

Item {
    id: host
    width: 400
    height: 200

    Working {
        id: spinner
        x: 40
        y: 20
        active: true
        size: 24
    }

    Plaque {
        id: glyphPlaque
        y: 80
        text: "Apply"
        glyph: "check"
    }

    SplitPlaque {
        id: split
        y: 140
        text: "Update"
        glyph: "download"
    }

    TestCase {
        name: "Working"
        when: windowShown

        function test_theSealTurnsOnlyWhileWorkIsLive() {
            if (Lithic.style.look.layer)
                skip("Lithic's own look");
            if (Lithic.reduceMotion)
                skip("reduced motion holds a still seal");
            const before = spinner._phase;
            wait(120);
            verify(spinner._phase !== before, "the seal turns while the work is live");
            spinner.active = false;
            const stopped = spinner._phase;
            wait(120);
            compare(spinner._phase, stopped, "the seal stands still once the work ends");
            spinner.active = true;
        }

        function test_aBusyPlaqueKeepsItsWidth() {
            const plaqueIdle = glyphPlaque.width;
            glyphPlaque.busy = true;
            compare(glyphPlaque.width, plaqueIdle, "a busy plaque keeps the glyph's slot");
            glyphPlaque.busy = false;
            const splitIdle = split.width;
            split.busy = true;
            compare(split.width, splitIdle, "a busy split plaque keeps its width");
            split.busy = false;
        }
    }
}
