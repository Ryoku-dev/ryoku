import QtQuick
import Lithic as L
import Ryoku.Ui.Singletons

// 2-4 exclusive named modes as one bar. Where the width it is given cannot hold
// the bar it becomes wrapping chips, so a long translation is never clipped.
// Spans.controlFor() still forbids five or more options here; this only draws.
Item {
    id: seg

    property var options: []
    // a stored value -> the words for it, so a compositor's numeric enum can show
    // "Two fingers" while still writing "1"
    property var labels: ({})
    property string current: ""
    signal chose(string key)

    function activate(i) { if (i >= 0 && i < options.length) chose(options[i]) }

    readonly property real _room: parent ? parent.width : 0
    readonly property bool _wraps: width > 0 && bar.implicitWidth > width + 0.5

    implicitWidth: bar.implicitWidth
    implicitHeight: _wraps ? chips.implicitHeight : bar.implicitHeight
    width: _room > 0 ? Math.min(bar.implicitWidth, _room) : bar.implicitWidth
    height: implicitHeight

    L.Segmented {
        id: bar
        visible: !seg._wraps
        width: parent.width
        model: seg.options.map(key => I18n.tr(seg.labels && seg.labels[key] !== undefined ? seg.labels[key] : key))
        currentIndex: seg.options.indexOf(seg.current)
        onActivated: index => {
            seg.chose(seg.options[index]);
            currentIndex = Qt.binding(() => seg.options.indexOf(seg.current));
        }
    }
    Chips {
        id: chips
        visible: seg._wraps
        width: parent.width
        options: seg.options
        labels: seg.labels
        current: seg.current
        onChose: key => seg.chose(key)
    }
}
