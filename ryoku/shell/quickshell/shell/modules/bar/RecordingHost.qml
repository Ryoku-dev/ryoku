pragma ComponentBehavior: Bound

import QtQuick
import "../components"

// The recording indicator on one output: the selected recording contribution,
// else Ryoku's record island. The Recorder service keeps the capture; either
// one only draws its state and calls its stop. `dockHost` is this output's
// UniversalDockHost, so the island can keep clear of whichever dock is drawn.
ComponentHost {
    id: host

    required property var modelData
    property var dockHost: null

    kind: "recording"
    props: ({ screen: host.modelData })
    builtin: Component {
        RecordIsland {
            modelData: host.modelData
            dockSurface: host.dockHost ? (host.dockHost.item ?? null) : null
        }
    }
}
