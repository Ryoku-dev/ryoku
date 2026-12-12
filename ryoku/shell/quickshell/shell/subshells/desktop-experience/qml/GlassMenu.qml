import QtQuick
import QtQuick.Controls

Menu {
    id: root
    property Item sample: null
    padding: 6
    popupType: Popup.Item
    background: GlassPanel {
        sample: root.sample
        radius: 15
        tint: .43
    }
    enter: Transition {
        NumberAnimation { property: "opacity"; from: 0; to: 1; duration: Preferences.ms(180) }
    }
    exit: Transition {
        NumberAnimation { property: "opacity"; from: 1; to: 0; duration: Preferences.ms(130) }
    }
}
