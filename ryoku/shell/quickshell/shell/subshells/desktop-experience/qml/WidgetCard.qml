pragma ComponentBehavior: Bound
import QtQuick
import QtQuick.Controls
import Quickshell
import Quickshell.Widgets
import shell.services
import "Layouts.js" as L

Plate {
    id: card
    required property string kind
    required property string owner
    required property var layout
    required property var clock
    signal openPage(string name)
    signal runGroup
    property string presentation: "cover"
    property bool glass: false
    readonly property bool styled: L.isStyle(kind)
    readonly property real unit: Math.max(0.75, Math.min(width / 170, height / 145))
    readonly property bool compact: height < 125
    readonly property string artwork: Music.coverFor(Media.player)
    color: Qt.rgba(.20, .22, .25, glass ? .34 : .45)
    border.color: "#40ffffff"
    border.width: 1
    sheen: true
    Component.onCompleted: {
        if (enabled && (kind === "System" || kind === "Storage"))
            Sysinfo.setActive(card.owner + kind, true);
        if (enabled && kind === "Clipboard")
            Clipboard.wake();
        if (enabled && kind === "Music")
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
        case "Affirmation":
            return [card.layout.notes || "One thing at a time", ""];
        case "Notes":
            return ["Notes", card.layout.notes || "Click to edit"];
        case "Shortcuts":
            return ["Launch group", card.layout.workflow.length + " apps"];
        case "Photo Shape":
        case "Photo":
            return ["Photo", "Choose an image"];
        default:
            return ["", ""];
        }
    }
    Column {
        z: 1
        anchors.centerIn: parent
        width: parent.width - (card.presentation === "dock" ? 14 : 28)
        spacing: card.presentation === "dock" ? 2 : 6
        visible: !card.styled && (!["Calendar", "Time", "Weather", "Music"].includes(card.kind) || card.kind === "Time" && card.presentation === "dock") && picture.status !== Image.Ready
        LabelText {
            width: parent.width
            text: card.info[0]
            font.pixelSize: card.presentation === "dock" ? Math.max(10, Math.min(16, card.height * 0.25)) : card.kind === "Time" ? 44 : 24
            font.weight: Font.DemiBold
            minimumPixelSize: card.presentation === "dock" ? 8 : 15
            fontSizeMode: Text.HorizontalFit
        }
        LabelText {
            width: parent.width
            text: card.info[1]
            color: "#bbbcc8"
            font.pixelSize: card.presentation === "dock" ? 10 : Preferences.get("type")
            wrapMode: Text.Wrap
            maximumLineCount: 2
        }
    }
    Loader {
        z: 1
        anchors.fill: parent
        active: card.kind === "Time" && card.presentation !== "analog" && card.presentation !== "dock"
        sourceComponent: Item {
            LabelText {
                x: 16
                y: 12
                width: parent.width - 32
                text: Qt.formatDateTime(card.clock.date, parent.width > 140 ? "dddd" : "ddd").toUpperCase()
                color: "#ff817b"
                font.weight: Font.DemiBold
                font.pixelSize: Math.max(11, Math.min(16, parent.width*.095))
            }
            LabelText {
                anchors.left: parent.left
                anchors.leftMargin: 16
                anchors.bottom: parent.bottom
                anchors.bottomMargin: 12
                width: parent.width - 32
                text: Qt.formatDateTime(card.clock.date, parent.width > 135 ? "MMMM yyyy" : "MMM yyyy")
                font.pixelSize: Math.max(10, Math.min(14, parent.width*.085))
                color: "#d6d8dc"
                font.weight: Font.Medium
            }
            LabelText {
                anchors.centerIn: parent
                anchors.verticalCenterOffset: 1
                text: Qt.formatDateTime(card.clock.date, "dd")
                font.family: "Inter"
                font.pixelSize: Math.min(parent.width * 0.52, parent.height * 0.56)
                font.weight: Font.Medium
            }
            LabelText {
                anchors.horizontalCenter: parent.horizontalCenter
                anchors.bottom: parent.bottom
                anchors.bottomMargin: 11
                text: Qt.formatDateTime(card.clock.date, "HH:mm")
                visible: false
                color: "#c9c9d1"
                font.pixelSize: 13
            }
        }
    }
    Loader {
        z: 1
        anchors.fill: parent
        active: card.kind === "Time" && card.presentation === "analog"
        sourceComponent: Item {
            Rectangle {
                id: dial
                anchors.centerIn: parent
                width: Math.min(parent.width, parent.height) - 8
                height: width
                radius: width / 2
                color: "#20201e"
                Repeater {
                    model: 12
                    delegate: LabelText {
                        required property int index
                        readonly property real angle: index * Math.PI / 6
                        text: index === 0 ? "12" : String(index)
                        font.pixelSize: dial.width * 0.17
                        font.weight: Font.Bold
                        color: "#f1eee2"
                        x: dial.width / 2 + Math.sin(angle) * dial.width * 0.36 - width / 2
                        y: dial.height / 2 - Math.cos(angle) * dial.height * 0.36 - height / 2
                    }
                }
                Rectangle {
                    width: 4
                    height: dial.height * 0.25
                    radius: 2
                    color: "#f4f1e8"
                    x: dial.width / 2 - width / 2
                    y: dial.height / 2 - height
                    transformOrigin: Item.Bottom
                    rotation: (card.clock.date.getHours() % 12 + card.clock.date.getMinutes() / 60) * 30
                }
                Rectangle {
                    width: 3
                    height: dial.height * 0.37
                    radius: 2
                    color: "#f4f1e8"
                    x: dial.width / 2 - width / 2
                    y: dial.height / 2 - height
                    transformOrigin: Item.Bottom
                    rotation: card.clock.date.getMinutes() * 6
                }
                Rectangle {
                    anchors.centerIn: parent
                    width: 7
                    height: 7
                    radius: 4
                    color: "#ff726e"
                }
            }
        }
    }
    Loader {
        z: 1
        anchors.fill: parent
        active: card.kind === "Weather" && card.glass
        sourceComponent: Item {
            Column {
                anchors.fill: parent
                anchors.margins: 14
                spacing: Math.max(2, parent.height*.025)
                LabelText { width: parent.width; text: Weather.city || "Weather"; font.pixelSize: Math.min(17, parent.width*.14); font.weight: Font.Medium }
                LabelText { width: parent.width; text: Weather.hasData ? Weather.temp : "–"; font.pixelSize: Math.min(parent.height*.38, parent.width*.45); font.weight: Font.Medium }
                LabelText { width: parent.width; text: Weather.hasData ? Weather.condition : "Unavailable"; font.pixelSize: Math.min(15, parent.width*.13); color: "#e4e5e7" }
                LabelText { width: parent.width; visible: Weather.hasData && parent.height > 115; text: "H: " + (Weather.current?.high || "–") + "  L: " + (Weather.current?.low || "–"); font.pixelSize: Math.min(13, parent.width*.11); color: "#cdd1d8" }
            }
        }
    }
    Loader {
        z: 1
        anchors.fill: parent
        active: card.kind === "Weather" && !card.glass
        sourceComponent: ClippingRectangle {
            radius: card.radius
            color: "transparent"
            Rectangle {
                anchors.fill: parent
                gradient: Gradient {
                    GradientStop { position: 0; color: Weather.isDay ? "#253c61" : "#15171e" }
                    GradientStop { position: 1; color: Weather.isDay ? "#4d7198" : "#252733" }
                }
            }
            Rectangle {
                width: Math.min(parent.width, parent.height) * 0.40
                height: width
                radius: width / 2
                x: parent.width * 0.46 - width / 2
                y: parent.height * (card.presentation === "dock" ? 0.90 : 0.56) - height / 2
                color: Weather.isDay ? "#ffc173" : "#d6dbf3"
                opacity: card.presentation === "dock" ? 0.65 : 1
                visible: Weather.hasData
            }
            Rectangle {
                width: parent.width * 1.55
                height: parent.height * 0.92
                radius: height / 2
                x: -parent.width * 0.37
                y: parent.height * 0.67
                rotation: -7
                gradient: Gradient {
                    GradientStop { position: 0; color: Weather.isDay ? "#8498b0" : "#626677" }
                    GradientStop { position: 1; color: "#252d48" }
                }
            }
            LabelText {
                x: 15
                y: card.presentation === "dock" ? 6 : 12
                width: parent.width * 0.52
                text: Weather.isDay ? "Day" : "Night"
                font.pixelSize: 14
                font.weight: Font.DemiBold
            }
            LabelText {
                x: 15
                y: card.presentation === "dock" ? 25 : 33
                width: parent.width * 0.57
                text: Weather.hasData ? Weather.condition : "Unavailable"
                elide: Text.ElideRight
                color: "#dce3f3"
                font.pixelSize: 12
            }
            LabelText {
                anchors.right: parent.right
                anchors.rightMargin: 15
                y: 9
                text: Weather.hasData ? Weather.temp : "–"
                font.pixelSize: Math.min(card.presentation === "dock" ? 23 : 32, parent.width * 0.18)
                font.weight: Font.DemiBold
            }
            LabelText {
                anchors.left: parent.left
                anchors.leftMargin: 15
                anchors.bottom: parent.bottom
                anchors.bottomMargin: 10
                width: parent.width - 30
                text: Weather.city || "Weather"
                visible: card.presentation !== "dock"
                color: "#f0f3ff"
                font.pixelSize: 12
            }
        }
    }
    Loader {
        z: 1
        anchors.fill: parent
        active: card.kind === "Music" && card.presentation !== "vinyl" && card.presentation !== "dock"
        sourceComponent: ClippingRectangle {
            radius: card.radius
            color: card.glass ? "transparent" : "#161322"
            Image {
                anchors.fill: parent
                source: card.artwork
                asynchronous: true
                sourceSize.width: Math.min(640, Math.ceil(parent.width * 2))
                fillMode: Image.PreserveAspectCrop
                opacity: 1
            }
            Rectangle {
                anchors.fill: parent
                gradient: Gradient {
                    GradientStop { position: 0; color: "#00100d20" }
                    GradientStop { position: 0.45; color: "#33100d20" }
                    GradientStop { position: 1; color: "#9a101018" }
                }
            }
            MouseArea {
                anchors.fill: parent
                onClicked: card.openPage("Music")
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
                    font.pixelSize: Math.max(12, 16 * card.unit)
                    font.weight: Font.DemiBold
                }
                LabelText {
                    width: parent.width
                    text: Music.artist || "Open music player"
                    font.pixelSize: Math.max(10, 12 * card.unit)
                    color: "#d2cbdc"
                }
                Rectangle {
                    width: parent.width
                    height: 3
                    radius: 2
                    color: "#55ffffff"
                    visible: Music.length > 0
                    MouseArea {
                        anchors.fill: parent
                        enabled: !!Media.player?.canSeek
                        onClicked: mouse => Music.seek(Music.length * mouse.x / width)
                    }
                    Rectangle {
                        width: Math.round(parent.width * Math.max(0, Math.min(1, Music.elapsed / Math.max(1, Music.length))))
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
                        implicitHeight: 22
                        implicitWidth: 30
                        enabled: !!Media.player?.canGoPrevious
                        onClicked: Media.player.previous()
                    }
                    Chip {
                        text: Media.playing ? "Ⅱ" : "▶"
                        implicitHeight: 22
                        implicitWidth: 30
                        enabled: !!Media.player
                        onClicked: Media.toggle()
                    }
                    Chip {
                        text: "⏭"
                        implicitHeight: 22
                        implicitWidth: 30
                        enabled: !!Media.player?.canGoNext
                        onClicked: Media.player.next()
                    }
                }
            }
        }
    }
    Loader {
        z: 1
        anchors.fill: parent
        active: card.kind === "Music" && card.presentation === "dock"
        sourceComponent: ClippingRectangle {
            radius: card.radius
            color: "transparent"
            ClippingRectangle {
                id: dockCover
                x: 4
                y: 4
                height: parent.height - 8
                width: height
                radius: 10
                color: "#312a3d"
                Image {
                    anchors.fill: parent
                    source: card.artwork
                    asynchronous: true
                    fillMode: Image.PreserveAspectCrop
                }
                TapHandler { onTapped: card.openPage("Music") }
            }
            Column {
                anchors.left: dockCover.right
                anchors.leftMargin: 7
                anchors.right: transport.left
                anchors.rightMargin: 6
                anchors.verticalCenter: parent.verticalCenter
                spacing: 2
                LabelText { width: parent.width; text: Music.title || "Music"; font.pixelSize: 12; font.weight: Font.DemiBold }
                LabelText { width: parent.width; text: Music.artist || "No active player"; font.pixelSize: 10; color: "#bcb8c5" }
                Rectangle {
                    width: parent.width
                    height: 3
                    radius: 2
                    color: "#50ffffff"
                    Rectangle { height: parent.height; width: Math.round(parent.width * Math.min(1, Math.max(0, Music.elapsed / Math.max(1, Music.length)))); radius: 2; color: "#ffffff" }
                }
            }
            Grid {
                id: transport
                anchors.right: parent.right
                anchors.rightMargin: 4
                anchors.verticalCenter: parent.verticalCenter
                columns: 2
                spacing: 2
                Chip { text: Media.playing ? "Ⅱ" : "▶"; width: 23; height: 23; padding: 0; enabled: !!Media.player; onClicked: Media.toggle() }
                Chip { text: "↗"; width: 23; height: 23; padding: 0; onClicked: card.openPage("Music") }
                Chip { text: "⏮"; width: 23; height: 23; padding: 0; enabled: !!Media.player?.canGoPrevious; onClicked: Media.player.previous() }
                Chip { text: "⏭"; width: 23; height: 23; padding: 0; enabled: !!Media.player?.canGoNext; onClicked: Media.player.next() }
            }
        }
    }
    Loader {
        z: 1
        anchors.fill: parent
        active: card.kind === "Music" && card.presentation === "vinyl"
        sourceComponent: Item {
            Rectangle {
                id: record
                anchors.horizontalCenter: parent.horizontalCenter
                y: parent.height * 0.055
                width: Math.min(parent.width * 0.86, parent.height * 0.61, Math.max(32, parent.height - 82))
                height: width
                radius: width / 2
                color: "#e9e6df"
                border.color: "#f8f6f1"
                border.width: 2
                Repeater {
                    model: 24
                    delegate: Rectangle {
                        required property int index
                        anchors.centerIn: parent
                        width: record.width * (0.96 - index * 0.025)
                        height: width
                        radius: width / 2
                        color: "transparent"
                        border.width: 1
                        border.color: index % 3 === 0 ? "#16000000" : "#08ffffff"
                    }
                }
                ClippingRectangle {
                    anchors.centerIn: parent
                    width: parent.width * 0.35
                    height: width
                    radius: width / 2
                    color: "#9f9d97"
                    Image {
                        anchors.fill: parent
                        source: card.artwork
                        asynchronous: true
                        fillMode: Image.PreserveAspectCrop
                    }
                    Rectangle {
                        anchors.centerIn: parent
                        width: 4
                        height: 4
                        radius: 2
                        color: "#f6f4ef"
                    }
                    RotationAnimator on rotation {
                        from: 0
                        to: 360
                        duration: 12000
                        loops: Animation.Infinite
                        running: card.enabled && !!card.artwork && Media.playing && !Preferences.reduced && Preferences.quality > 0
                    }
                }
                TapHandler { onTapped: card.openPage("Music") }
            }
            Column {
                anchors.top: record.bottom
                anchors.topMargin: 7
                anchors.horizontalCenter: parent.horizontalCenter
                width: parent.width - 18
                spacing: 2
                LabelText {
                    width: parent.width
                    text: Music.title || "Music"
                    horizontalAlignment: Text.AlignHCenter
                    font.pixelSize: Math.max(12, 16 * card.unit)
                    font.weight: Font.DemiBold
                }
                LabelText {
                    width: parent.width
                    text: Music.artist || "No active player"
                    horizontalAlignment: Text.AlignHCenter
                    font.pixelSize: Math.max(10, 12 * card.unit)
                    color: "#b9b9bf"
                }
                Row {
                    anchors.horizontalCenter: parent.horizontalCenter
                    spacing: 6
                    Chip { text: "⏮"; implicitHeight: 22; implicitWidth: 28; enabled: !!Media.player?.canGoPrevious; onClicked: Media.player.previous() }
                    Chip { text: Media.playing ? "Ⅱ" : "▶"; implicitHeight: 22; implicitWidth: 28; enabled: !!Media.player; onClicked: Media.toggle() }
                    Chip { text: "⏭"; implicitHeight: 22; implicitWidth: 28; enabled: !!Media.player?.canGoNext; onClicked: Media.player.next() }
                }
            }
        }
    }
    Loader {
        z: 1
        anchors.fill: parent
        active: card.kind === "Calendar" && card.presentation === "dots"
        sourceComponent: Item {
            readonly property int days: new Date(card.clock.date.getFullYear(), card.clock.date.getMonth() + 1, 0).getDate()
            Grid {
                id: dots
                columns: 7
                spacing: Math.max(3, Math.min(parent.width, parent.height) * 0.033)
                anchors.horizontalCenter: parent.horizontalCenter
                anchors.top: parent.top
                anchors.topMargin: parent.height * 0.12
                Repeater {
                    model: dots.parent.days
                    delegate: Rectangle {
                        required property int index
                        width: Math.max(4, Math.min((dots.parent.width - 24 - dots.spacing * 6) / 7, dots.parent.height * 0.085))
                        height: width
                        radius: width / 2
                        color: index + 1 === card.clock.date.getDate() ? "#ff665f" : index < card.clock.date.getDate() ? "#f3f3f4" : "#45454a"
                    }
                }
            }
            LabelText {
                anchors.left: parent.left
                anchors.right: parent.right
                anchors.bottom: parent.bottom
                anchors.margins: 9
                text: Qt.formatDateTime(card.clock.date, "MMMM") + "  ·  " + (parent.days - card.clock.date.getDate()) + " days left"
                font.pixelSize: Math.max(9, 11 * card.unit)
                color: "#b8b8bf"
            }
        }
    }
    Loader {
        z: 1
        anchors.fill: parent
        active: card.kind === "Calendar" && card.presentation === "agenda"
        sourceComponent: Item {
            id: agenda
            readonly property string today: Qt.formatDateTime(card.clock.date, "yyyy-MM-dd")
            readonly property var upcoming: Events.events.filter(e => (e.endDate || e.date) >= today).sort((a,b) => (a.date + a.time).localeCompare(b.date + b.time)).slice(0, 3)
            Column {
                anchors.fill: parent
                anchors.margins: 8
                spacing: 3
                LabelText {
                    width: parent.width
                    text: Qt.formatDateTime(card.clock.date, "MMM yyyy")
                    font.pixelSize: Math.max(10, 12 * card.unit)
                    font.weight: Font.DemiBold
                }
                Row {
                    width: parent.width
                    Repeater {
                        model: 7
                        delegate: Rectangle {
                            required property int index
                            readonly property date day: new Date(card.clock.date.getFullYear(), card.clock.date.getMonth(), card.clock.date.getDate() - card.clock.date.getDay() + index)
                            width: (parent.width - 2) / 7
                            height: width
                            radius: width / 2
                            color: index === card.clock.date.getDay() ? "#db4848" : "transparent"
                            LabelText {
                                anchors.centerIn: parent
                                text: parent.day.getDate()
                                font.pixelSize: Math.max(9, 10 * card.unit)
                            }
                        }
                    }
                }
                Repeater {
                    model: agenda.upcoming
                    delegate: Row {
                        required property var modelData
                        width: parent.width
                        spacing: 5
                        Rectangle { width: 3; height: 18; radius: 2; color: "#82adff" }
                        Column {
                            width: parent.width - 8
                            spacing: 0
                            LabelText {
                                width: parent.width
                                text: modelData.text
                                font.pixelSize: Math.max(9, 11 * card.unit)
                            }
                            LabelText {
                                width: parent.width
                                text: modelData.date === agenda.today ? modelData.time || "All day" : modelData.date.slice(5)
                                color: "#9d9da4"
                                font.pixelSize: Math.max(8, 9 * card.unit)
                            }
                        }
                    }
                }
                LabelText {
                    width: parent.width
                    visible: !agenda.upcoming.length
                    text: "No upcoming events"
                    color: "#9d9da4"
                    font.pixelSize: Math.max(9, 11 * card.unit)
                }
            }
        }
    }
    Loader {
        z: 1
        anchors.centerIn: parent
        anchors.verticalCenterOffset: 9
        active: card.kind === "Calendar" && card.presentation !== "dots" && card.presentation !== "agenda"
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
        visible: card.kind === "Calendar" && card.presentation !== "dots" && card.presentation !== "agenda"
        anchors.top: parent.top
        anchors.topMargin: 6
        anchors.horizontalCenter: parent.horizontalCenter
        text: Qt.formatDateTime(card.clock.date, "MMM yyyy")
        font.pixelSize: 11
        font.weight: Font.DemiBold
    }
    ClippingRectangle {
        anchors.fill:parent
        anchors.margins:6
        z:1
        radius:card.kind==="Photo Shape"?Math.min(width,height)/2:10
        color:"transparent"
        Image {
        id: picture
        z: 1
        anchors.fill: parent
        anchors.margins: 6
        source: ["Photo","Photo Shape"].includes(card.kind) && card.layout.photo.startsWith("/") ? "file://" + card.layout.photo : ""
        fillMode: card.kind==="Photo Shape"?Image.PreserveAspectCrop:Image.PreserveAspectFit
        asynchronous: true
        sourceSize.width: card.width * 2
        }
    }
    Loader {
        anchors.fill: parent
        z: 2
        active: card.styled
        sourceComponent: StyledModule {
            kind: card.kind
            clock: card.clock
            layout: card.layout
            owner: card.owner
            preview: !card.enabled
            onOpenMusic: card.openPage("Music")
        }
    }
    TapHandler {
        enabled: !card.styled && card.kind !== "Music"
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
