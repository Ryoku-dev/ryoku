import QtQuick
import Lithic as L

L.Segmented {
    id: root

    property var value

    signal picked(var value)

    readonly property int activeIndex: model ? model.findIndex(entry => entry.value === value) : -1

    currentIndex: activeIndex
    onActivated: index => {
        picked(model[index].value);
        currentIndex = Qt.binding(() => activeIndex);
    }
}
