pragma ComponentBehavior: Bound

import QtQuick
import "Morph.js" as Morph

// Recompute the correspondence only when either SVG path changes. Scrubbing
// the timeline, resizing or exporting frames reuses the same matched points.
QtObject {
    id: root
    required property string start
    required property string end

    component Contour: Path {
        id: curve
        required property string data
        property var points: []
        function measure() {
            points = data ? Morph.sample(curve, Morph.closed(data)) : [];
        }
        PathSvg { path: curve.data }
        onChanged: measure()
        Component.onCompleted: measure()
    }

    readonly property Contour origin: Contour { data: root.start }
    readonly property Contour target: Contour { data: root.end }
    readonly property var match: Morph.pair(origin.points, target.points, Morph.closed(start))
}
