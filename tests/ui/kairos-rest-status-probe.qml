import QtQuick
import Quickshell
import "subshells/kairos/qml/components" as K
import "subshells/kairos/qml/quicksettings/Catalogue.js" as Catalogue

// The resting Kairos pill says how the network, sound and battery are, and
// takes no room when that is switched off.
ShellRoot {
    id: probe
    property bool ok: true
    function check(name, passed) {
        console.log((passed ? "ok  " : "FAIL ") + name);
        ok = ok && passed;
    }

    FloatingWindow {
        visible: true
        implicitWidth: 300
        implicitHeight: 60
        K.RestStatus { id: on }
        K.RestStatus { id: off; shown: false }
    }
    Timer {
        interval: 400
        running: true
        onTriggered: {
            const icons = on.children[0].children.filter(c => c.objectName);
            probe.check("network and sound are always drawn", icons.length === 3
                && icons[0].visible && icons[0].name !== "" && icons[1].visible && icons[1].name !== "");
            probe.check("the pill makes room for them", on.width > 2 * icons[0].width);
            probe.check("switched off it takes no room", off.width === 0 && !off.visible);
            probe.check("a stronger signal fills the glyph", Catalogue.signalGlyph(90) === "signal_wifi_4_bar"
                && Catalogue.signalGlyph(0) === "signal_wifi_0_bar");
            if (probe.ok)
                console.log("KAIROS-REST-STATUS-PROBE-PASS");
            Qt.quit();
        }
    }
}
