import QtQuick
import Quickshell
import Ryoku.Ui.Singletons

ShellRoot {
    Hub { id: hub }

    Connections {
        target: Version
        function onRawVersionChanged() {
            if (Version.rawVersion === "v1.1.1") {
                Qt.callLater(() => { hub.pageId = "about"; });
                return;
            }
            if (Version.rawVersion !== "v2.0.0" || Version.editionSummary !== "UNSTABLE · abc1234") {
                console.error("VERSION-PROBE-FAIL", Version.rawVersion, Version.editionSummary);
                Qt.quit();
                return;
            }
            for (const [tag, branch, name, build] of [
                ["v2.0.0.dev.1063+gabc1234", "unstable", "UNSTABLE", "1063"],
                ["v2.0.0-beta.1.dev.77+gabc1234", "", "UNSTABLE", "77"],
                ["v1.1.0", "main · abc1234", "STABLE", ""],
                ["v2.0.0", "stable", "STABLE", ""],
                ["v2.0.0-rc.2", "stable", "RC", "2"]
            ]) {
                const value = Version.parseVersion(tag, branch);
                if (value.index !== name || value.number !== build) {
                    console.error("VERSION-PROBE-FAIL", tag, value.index, value.number, "expected", name, build);
                    Qt.quit();
                    return;
                }
            }
            console.log("VERSION-PROBE-PASS");
            Qt.quit();
        }
    }
}
