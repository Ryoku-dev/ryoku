pragma ComponentBehavior: Bound
import QtQuick
import QtQuick.Controls
import Quickshell
import Quickshell.Widgets
import shell.services

Plate {
    id: card
    required property string kind
    required property string owner
    required property var layout
    required property var clock
    signal openPage(string name)
    signal runGroup
    readonly property bool compact: height < 125
    readonly property string artwork: Music.coverFor(Media.player)
    color: kind === "Weather" ? "#e91a2943" : kind === "Music" ? "#ed17131f" : kind === "Time" ? "#e91b1b25" : Qt.rgba(0.055, 0.055, 0.085, Preferences.get("opacity") / 100)
    Component.onCompleted: {
        if (kind === "System" || kind === "Storage")
            Sysinfo.setActive(card.owner + kind, true);
        if (kind === "Clipboard")
            Clipboard.wake();
        if (kind === "Music")
            Music.holdClock(card.owner + kind, true);
    }
    Component.onDestruction: {
        if (kind === "System" || kind === "Storage")
            Sysinfo.setActive(card.owner + kind, false);
        if (kind === "Music")
            Music.holdClock(card.owner + kind, false);
    }
    readonly property var info: {
        switch (kind) {
        case "Time":
            return [Qt.formatDateTime(clock.date, "HH:mm"), Qt.formatDateTime(clock.date, "dddd, d MMM")];
        case "Weather":
            return Weather.hasData ? [Weather.temp, Weather.city + "  ·  " + Weather.condition] : ["Weather", Weather.errorText || "Click to refresh"];
        case "Music":
            return [Music.title || "Music", Music.artist || "Open player"];
        case "Network":
            return [Network.activeSsid || Network.kind || "Network", Network.connectivity];
        case "Battery":
            return Battery.present ? [Battery.pct + "%", Battery.stateLabel] : ["Power", "No battery"];
        case "System":
            return [Math.round(Sysinfo.cpu * 100) + "% CPU", Math.round(Sysinfo.mem * 100) + "% memory"];
        case "Storage":
            return [Math.round(Sysinfo.monitor.storageUsedGiB) + " GiB", "of " + Math.round(Sysinfo.monitor.storageTotalGiB) + " GiB"];
        case "Clipboard":
            return ["Clipboard", Clipboard.entries[0]?.preview || Clipboard.entries[0]?.kind || "Empty"];
        case "Timer":
            return [Chronometer.remaining, Chronometer.finish ? "Cancel" : "Start timer"];
        case "Notes":
            return ["Notes", card.layout.notes || "Click to edit"];
        case "Shortcuts":
            return ["Launch group", card.layout.workflow.length + " apps"];
        case "Photo":
            return ["Photo", "Choose an image"];
        default:
            return ["", ""];
        }
    }
    Column {
        z: 1
        anchors.centerIn: parent
        width: parent.width - 28
        spacing: 6
        visible: !["Calendar", "Time", "Weather", "Music"].includes(card.kind) && picture.status !== Image.Ready
        LabelText {
            width: parent.width
            text: card.info[0]
            font.pixelSize: card.kind === "Time" ? 44 : 24
            font.weight: Font.DemiBold
            minimumPixelSize: 15
            fontSizeMode: Text.HorizontalFit
        }
        LabelText {
            width: parent.width
            text: card.info[1]
            color: "#bbbcc8"
            wrapMode: Text.Wrap
            maximumLineCount: 2
        }
    }
    Loader {
        z: 1
        anchors.fill: parent
        active: card.kind === "Time"
        sourceComponent: Item {
            LabelText {
                x: 16
                y: 12
                width: parent.width - 32
                text: Qt.formatDateTime(card.clock.date, "ddd")
                color: "#ff716e"
                font.weight: Font.DemiBold
                font.pixelSize: 14
            }
            LabelText {
                anchors.right: parent.right
                anchors.rightMargin: 16
                y: 12
                text: Qt.formatDateTime(card.clock.date, "MMM")
                color: "#c9c9d1"
                font.pixelSize: 14
            }
            LabelText {
                anchors.centerIn: parent
                anchors.verticalCenterOffset: 1
                text: Qt.formatDateTime(card.clock.date, "dd")
                font.family: "Inter Display"
                font.pixelSize: Math.min(parent.width * 0.48, parent.height * 0.56)
                font.weight: Font.DemiBold
            }
            LabelText {
                anchors.horizontalCenter: parent.horizontalCenter
                anchors.bottom: parent.bottom
                anchors.bottomMargin: 11
                text: Qt.formatDateTime(card.clock.date, "HH:mm")
                color: "#c9c9d1"
                font.pixelSize: 13
            }
        }
    }
    Loader {
        z: 1
        anchors.fill: parent
        active: card.kind === "Weather"
        sourceComponent: ClippingRectangle {
            radius: card.radius
            color: "transparent"
            Rectangle {
                anchors.fill: parent
                gradient: Gradient {
                    GradientStop { position: 0; color: Weather.isDay ? "#253c61" : "#111a35" }
                    GradientStop { position: 1; color: Weather.isDay ? "#4d7198" : "#333957" }
                }
            }
            Rectangle {
                width: Math.min(parent.width, parent.height) * 0.40
                height: width
                radius: width / 2
                x: parent.width * 0.46 - width / 2
                y: parent.height * 0.56 - height / 2
                color: Weather.isDay ? "#ffc173" : "#d6dbf3"
                visible: Weather.hasData
            }
            Rectangle {
                width: parent.width * 1.5
                height: parent.height * 0.78
                radius: height / 2
                x: -parent.width * 0.36
                y: parent.height * 0.76
                rotation: 7
                gradient: Gradient {
                    GradientStop { position: 0; color: Weather.isDay ? "#8498b0" : "#535e7e" }
                    GradientStop { position: 1; color: "#252d48" }
                }
            }
            LabelText {
                x: 15
                y: 12
                width: parent.width * 0.52
                text: Weather.isDay ? "Day" : "Night"
                font.pixelSize: 14
                font.weight: Font.DemiBold
            }
            LabelText {
                x: 15
                y: 33
                width: parent.width * 0.57
                text: Weather.hasData ? Weather.condition : "Unavailable"
                color: "#dce3f3"
                font.pixelSize: 12
            }
            LabelText {
                anchors.right: parent.right
                anchors.rightMargin: 15
                y: 9
                text: Weather.hasData ? Weather.temp : "–"
                font.pixelSize: Math.min(32, parent.width * 0.18)
                font.weight: Font.DemiBold
            }
            LabelText {
                anchors.left: parent.left
                anchors.leftMargin: 15
                anchors.bottom: parent.bottom
                anchors.bottomMargin: 10
                width: parent.width - 30
                text: Weather.city || "Weather"
                color: "#f0f3ff"
                font.pixelSize: 12
            }
        }
    }
    Loader {
        z: 1
        anchors.fill: parent
        active: card.kind === "Music"
        sourceComponent: ClippingRectangle {
            radius: card.radius
            color: "#161322"
            Image {
                anchors.fill: parent
                source: card.artwork
                asynchronous: true
                sourceSize.width: Math.min(640, Math.ceil(parent.width * 2))
                fillMode: Image.PreserveAspectCrop
                opacity: 0.8
            }
            Rectangle {
                anchors.fill: parent
                gradient: Gradient {
                    GradientStop { position: 0; color: "#35100d20" }
                    GradientStop { position: 0.45; color: "#55100d20" }
                    GradientStop { position: 1; color: "#f0100d20" }
                }
            }
            MouseArea {
                anchors.fill: parent
                onClicked: card.openPage("Music")
            }
            LabelText {
                x: 12
                y: 10
                width: parent.width - 24
                text: "♪  Now playing"
                font.pixelSize: 12
                color: "#f4edf9"
                font.weight: Font.Medium
            }
            Column {
                x: 12
                anchors.bottom: parent.bottom
                anchors.bottomMargin: 10
                width: parent.width - 24
                spacing: 3
                LabelText {
                    width: parent.width
                    text: Music.title || "No active player"
                    font.pixelSize: card.compact ? 14 : 17
                    font.weight: Font.DemiBold
                }
                LabelText {
                    width: parent.width
                    text: Music.artist || "Open music player"
                    font.pixelSize: 12
                    color: "#d2cbdc"
                }
                Rectangle {
                    width: parent.width
                    height: 3
                    radius: 2
                    color: "#55ffffff"
                    visible: Music.length > 0
                    Rectangle {
                        width: parent.width * Math.max(0, Math.min(1, Music.elapsed / Math.max(1, Music.length)))
                        height: parent.height
                        radius: 2
                        color: "#ffffff"
                    }
                }
                Row {
                    spacing: 6
                    anchors.horizontalCenter: parent.horizontalCenter
                    Chip {
                        text: "⏮"
                        implicitHeight: 28
                        implicitWidth: 34
                        enabled: !!Media.player?.canGoPrevious
                        onClicked: Media.player.previous()
                    }
                    Chip {
                        text: Media.playing ? "Ⅱ" : "▶"
                        implicitHeight: 28
                        implicitWidth: 34
                        enabled: !!Media.player
                        onClicked: Media.toggle()
                    }
                    Chip {
                        text: "⏭"
                        implicitHeight: 28
                        implicitWidth: 34
                        enabled: !!Media.player?.canGoNext
                        onClicked: Media.player.next()
                    }
                }
            }
        }
    }
    Loader {
        z: 1
        anchors.centerIn: parent
        anchors.verticalCenterOffset: 9
        active: card.kind === "Calendar"
        sourceComponent: MonthGrid {
            width: card.width - 18
            height: card.height - 35
            delegate: LabelText {
                required property var model
                text: model.day
                horizontalAlignment: Text.AlignHCenter
                font.pixelSize: Math.min(12, Math.max(8, Math.floor(card.width / 13)))
                elide: Text.ElideNone
                color: model.today ? "#ff716e" : "#f5f5f7"
                opacity: model.month === clock.date.getMonth() ? 1 : 0.4
            }
        }
    }
    LabelText {
        z: 2
        visible: card.kind === "Calendar"
        anchors.top: parent.top
        anchors.topMargin: 6
        anchors.horizontalCenter: parent.horizontalCenter
        text: Qt.formatDateTime(card.clock.date, "MMM yyyy")
        font.pixelSize: 11
        font.weight: Font.DemiBold
    }
    Image {
        id: picture
        z: 1
        anchors.fill: parent
        anchors.margins: 6
        source: card.kind === "Photo" && card.layout.photo.startsWith("/") ? "file://" + card.layout.photo : ""
        fillMode: Image.PreserveAspectFit
        asynchronous: true
        sourceSize.width: card.width * 2
    }
    TapHandler {
        enabled: card.kind !== "Music"
        gesturePolicy: TapHandler.DragThreshold
        onTapped: {
            switch (card.kind) {
            case "Music":
                card.openPage("Music");
                break;
            case "Weather":
                Weather.retry();
                break;
            case "Timer":
                Chronometer.toggle();
                break;
            case "Shortcuts":
                if (card.layout.workflow.length)
                    card.runGroup();
                else
                    card.openPage("Spaces");
                break;
            case "Clipboard":
                if (Clipboard.entries.length)
                    Clipboard.copy(Clipboard.entries[0].id);
                break;
            default:
                card.openPage("Widgets");
            }
        }
    }
}
