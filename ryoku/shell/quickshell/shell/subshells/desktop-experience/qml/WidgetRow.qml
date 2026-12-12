pragma ComponentBehavior: Bound
import QtQuick
import QtQuick.Controls
import Quickshell
import shell.services

ListView {
    id: root
    required property var desk
    readonly property int slots: Math.max(1, Math.min(count, Math.floor((width + spacing) / (Preferences.get("width") * 0.82 + spacing))))
    readonly property int tile: Math.min(count > slots ? width : Preferences.get("width"), Math.floor((width + spacing) / slots - spacing))
    readonly property string owner: "desktop-experience-" + desk.output
    orientation: ListView.Horizontal
    model: visible ? desk.layout.widgets : []
    spacing: 14
    leftMargin: Math.max(0, (width - count * (tile + spacing) + spacing) * Preferences.get("widgetAlign") / 2)
    clip: true
    snapMode: ListView.SnapToItem
    onTileChanged: positionViewAtBeginning()
    onCountChanged: positionViewAtBeginning()
    boundsBehavior: Flickable.StopAtBounds
    ScrollBar.horizontal: ScrollBar {}
    WheelHandler {
        enabled: root.count > root.slots
        onWheel: event => {
            if (!event.angleDelta.y)
                return;
            const index = Math.round(root.contentX / (root.tile + root.spacing));
            root.positionViewAtIndex(Math.min(root.count - root.slots, Math.max(0, index - Math.sign(event.angleDelta.y))), ListView.Beginning);
            event.accepted = true;
        }
    }
    SystemClock {
        id: clock
        precision: SystemClock.Minutes
    }
    delegate: Plate {
        id: card
        required property string modelData
        readonly property string kind: modelData
        width: root.tile
        height: root.height
        Loader {
            anchors.fill: parent
            active: Preferences.quality === 2 && card.width > 0 && card.height > 0
            sourceComponent: Lens {
                sample: root.desk.background
                curve: card.radius
                scrollX: root.contentX + card.x + root.desk.revealScale
                opacity: 1 - Preferences.get("opacity") / 160
            }
        }
        Component.onCompleted: {
            if (kind === "System" || kind === "Storage")
                Sysinfo.setActive(root.owner + kind, true);
            if (kind === "Clipboard")
                Clipboard.wake();
        }
        Component.onDestruction: if (kind === "System" || kind === "Storage")
            Sysinfo.setActive(root.owner + kind, false)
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
                return ["Notes", root.desk.layout.notes || "Click to edit"];
            case "Shortcuts":
                return ["Launch group", root.desk.layout.workflow.length + " apps"];
            case "Photo":
                return ["Photo", "Choose an image"];
            default:
                return ["", ""];
            }
        }
        Column {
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
            anchors.fill: parent
            anchors.margins: 6
            source: card.kind === "Photo" && root.desk.layout.photo.startsWith("/") ? "file://" + root.desk.layout.photo : ""
            fillMode: Image.PreserveAspectFit
            asynchronous: true
            sourceSize.width: card.width * 2
        }
        TapHandler {
            onTapped: {
                switch (card.kind) {
                case "Music":
                    root.desk.page = "Music";
                    break;
                case "Weather":
                    Weather.retry();
                    break;
                case "Timer":
                    Chronometer.toggle();
                    break;
                case "Shortcuts":
                    if (root.desk.layout.workflow.length)
                        root.desk.launchGroup();
                    else
                        root.desk.page = "Spaces";
                    break;
                case "Clipboard":
                    if (Clipboard.entries.length)
                        Clipboard.copy(Clipboard.entries[0].id);
                    break;
                default:
                    root.desk.page = "Widgets";
                }
            }
        }
    }
}
