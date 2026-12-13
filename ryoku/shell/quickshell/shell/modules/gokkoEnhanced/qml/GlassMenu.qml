import QtQuick
import QtQuick.Controls

Menu {
    id: root
    padding: 6
    popupType: Popup.Item
    background: GlassPanel {
        radius: 15
    }
    enter: Transition {
        NumberAnimation { property: "opacity"; from: 0; to: 1; duration: Preferences.ms(180) }
    }
    exit: Transition {
        NumberAnimation { property: "opacity"; from: 1; to: 0; duration: Preferences.ms(130) }
    }
}
