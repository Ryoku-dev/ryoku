import QtQuick
import Quickshell.Io
import Lithic
import Ryoku.Ui.Singletons
import "../../Singletons"

// hands what is wrong to Doctor, the bot Ryoni ships for this desktop; without Ryoni
// it leads to the page that installs it
Plaque {
    id: ask

    required property var hub
    // "" for the open findings, "update" after a failed update
    property string about: ""
    property string error: ""
    property bool here: true

    kind: "tonal"
    glyph: ask.here ? "stethoscope" : "deployed_code"
    text: ask.here ? I18n.tr("Ask Doctor") : I18n.tr("Get Ryoni to ask Doctor")
    accessibleName: ask.text
    onClicked: {
        if (!ask.here) {
            ask.hub.navigate("ryoku-apps");
            return;
        }
        ask.busy = true;
        ask.error = "";
        Changes.run(["ryoku", "doctor", "--ask"].concat(ask.about === "" ? [] : [ask.about]), function (ok, out, err) {
            ask.busy = false;
            var why = String(err).trim().split("\n").pop().replace(/^ryoku: /, "");
            ask.error = ok ? "" : why !== "" ? why.charAt(0).toUpperCase() + why.slice(1)
                : I18n.tr("Ryoni did not answer. Open Ryoni, then try again.");
        }, { timeout: 60000, env: Spawn.env });
    }

    Process {
        running: true
        command: ["sh", "-c", "command -v ryoku-ryoni-engine >/dev/null"]
        onExited: code => ask.here = code === 0
    }
}
