pragma ComponentBehavior: Bound
import QtQuick
import QtQuick.Controls
import Quickshell
import shell.services

Plate {
    id: card
    required property string kind
    required property string owner
    required property var layout
    required property var clock
    signal openPage(string name)
    signal runGroup
    Component.onCompleted: {
        if (kind === "System" || kind === "Storage")
            Sysinfo.setActive(card.owner + kind, true);
        if (kind === "Clipboard")
            Clipboard.wake();
    }
    Component.onDestruction: if (kind === "System" || kind === "Storage")
        Sysinfo.setActive(card.owner + kind, false)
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
        visible: card.kind !== "Calendar" && picture.status !== Image.Ready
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
            color: Theme.onSurfaceVariant
            wrapMode: Text.Wrap
            maximumLineCount: 2
        }
    }
    Loader {
        z: 1
        anchors.centerIn: parent
        active: card.kind === "Calendar"
        sourceComponent: MonthGrid {
            width: card.width - 14
            height: card.height - 14
            delegate: LabelText {
                required property var model
                text: model.day
                horizontalAlignment: Text.AlignHCenter
                font.pixelSize: Math.min(12, Math.max(8, Math.floor(card.width / 13)))
                elide: Text.ElideNone
                color: model.today ? Theme.primary : Theme.onSurface
                opacity: model.month === clock.date.getMonth() ? 1 : 0.4
            }
        }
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
