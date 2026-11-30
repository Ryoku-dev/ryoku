import QtQuick
import Quickshell
import "../components"

// The overview on one monitor: the overview chosen in Hub (kind `overview`),
// else Ryoku's own OverviewPanel. The shell builds this when the monitor's
// overviewOpen flag first rises and drops it after the close, so neither costs
// anything while closed. A chosen overview is a controller: it opens on this
// monitor while `active`, and its own dismiss resets the flag. The compositor's
// native overview is the shell's route, not this file's.
Scope {
    id: root

    property var screen: null
    property bool active: false

    signal requestClose()

    function sync() {
        if (!host.usingContribution)
            return;
        if (root.active)
            host.show(root.screen ? root.screen.name : "");
        else
            host.hide();
    }

    onActiveChanged: root.sync()

    ComponentHost {
        id: host
        kind: "overview"
        onUsingContributionChanged: root.sync()
        builtin: Component {
            OverviewPanel {
                screen: root.screen
                active: root.active
                onRequestClose: root.requestClose()
            }
        }
    }

    Connections {
        target: host
        function onShownChanged() {
            if (host.usingContribution && !host.shown && root.active)
                root.requestClose();
        }
    }
}
