pragma ComponentBehavior: Bound

import QtQuick
import "../components"

// The recording indicator on one output: the selected recording contribution,
// else Ryoku's record island. The Recorder service keeps the capture; either
// one only draws its state and calls its stop.
ComponentHost {
    id: host

    required property var modelData

    kind: "recording"
    props: ({ screen: host.modelData })
    builtin: Component {
        RecordIsland {
            modelData: host.modelData
        }
    }
}
