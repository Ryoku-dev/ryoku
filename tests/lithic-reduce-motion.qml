import QtQuick
import QtTest
import Lithic

// Run by lithic-reduce-motion.sh, which writes the desktop's shell.json for each case.
TestCase {
    name: "LithicReduceMotion"

    function test_followsTheDesktop() {
        tryVerify(() => Lithic.paletteReady);
        const want = Lithic.environment("REDUCE_WANT") === "1";
        compare(Lithic.reduceMotion, want, "reduceMotion");
        compare(Lithic.duration(200), want ? 0 : 200, "a 200 ms move");
    }
}
