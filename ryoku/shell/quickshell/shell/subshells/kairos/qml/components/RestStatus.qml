import QtQuick
import Quickshell.Services.Pipewire
import shell.services
import "../kit"
import "../quicksettings/Catalogue.js" as Catalogue

// what the resting pill says beside the time: the network, the sound and the battery.
// The launcher draws the same row, since its pill starts out as this one.
Item {
    id: status

    property real uiScale: 1
    property bool shown: true
    readonly property real gap: 10 * status.uiScale
    readonly property var audio: Audio.sink ? Audio.sink.audio : null

    visible: status.shown && status.opacity > 0.01
    // the room it takes in the pill, the gap to the clock included
    width: status.shown ? status.gap + row.width : 0
    height: row.height

    PwObjectTracker { objects: Audio.sink ? [Audio.sink] : [] }

    Row {
        id: row
        x: status.gap
        spacing: 5 * status.uiScale

        Icon {
            objectName: "network"
            size: Math.round(16 * status.uiScale)
            filled: true
            color: Network.connection.online === true ? Md.inkMuted : Md.inkFaint
            name: Network.kind === "ethernet" ? "lan"
                : !Network.wifiRadio ? "wifi_off"
                : Network.wifiConnectivity === "Connected" ? Catalogue.signalGlyph(Network.wifi.strength)
                : "signal_wifi_0_bar"
        }
        Icon {
            objectName: "sound"
            size: Math.round(16 * status.uiScale)
            filled: true
            color: Md.inkMuted
            name: !status.audio || status.audio.muted || status.audio.volume <= 0.001 ? "volume_off"
                : status.audio.volume < 0.5 ? "volume_down" : "volume_up"
        }
        BatteryIcon {
            objectName: "battery"
            visible: Battery.present
            size: Math.round(16 * status.uiScale)
        }
    }
}
