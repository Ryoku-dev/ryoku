pragma ComponentBehavior: Bound
import QtQuick
import QtQuick.Controls
import QtMultimedia
import Quickshell
import Quickshell.Widgets
import shell.services
import "Catalogue.js" as C
import "../../../utils/artcolor.js" as ArtColor

ClippingRectangle {
    id: tile
    required property var instance
    required property var clock
    property var layout: ({})
    property var style: ({})
    property bool preview: false
    property bool sampleData: false
    property bool spacious: false
    property string surface: "dock"
    property string folderEdge: "bottom"
    property point folderOrigin: mapToItem(null,0,0)
    property bool externalBacking: false
    readonly property string material: C.material(design, options, style, surface)
    property string output: ""
    property string owner: "experience-" + output + "-" + instance.id
    readonly property var design: C.descriptor(instance.key)
    readonly property var options: instance.options
    readonly property string family: design.group
    readonly property int variant: design.style
    readonly property bool media: family === "Music"
    readonly property bool vinyl: media && ((variant >= 7 && variant <= 12) || [15,17,18].includes(variant))
    readonly property bool small: width < height * 1.58
    readonly property color paint: C.fill(design, options, style)
    readonly property bool solid: material === "solid"
    readonly property color ink: options.ink || (solid && paint.r * .3 + paint.g * .59 + paint.b * .11 > .57 ? "#19191b" : "#f6f6f9")
    signal openMusic
    signal edit
    signal contextRequested(point position)
    signal openGallery
    signal folderVisibility(bool opened)
    radius: Math.max(3, Math.min(18, Math.min(width,height) * .23))
    readonly property bool clearTile: material === "clear"
    readonly property bool glassTile: material === "glass" && !externalBacking
    color: "transparent"
    border.width: 0
    Rectangle {
        anchors.fill: parent
        radius: tile.radius
        visible: !tile.externalBacking && (tile.material === "solid" || tile.material === "frost")
        color: Qt.alpha(tile.paint, (tile.options.opacity ?? (tile.solid ? 100 : 48)) / 100)
        border.width: 0
    }
    GlassPanel {
        anchors.fill: parent
        visible: tile.preview && tile.glassTile
        radius: tile.radius
    }
    HoverHandler { id: hover }
    TapHandler {
        acceptedButtons: Qt.RightButton
        enabled: !tile.preview
        onTapped: event => tile.contextRequested(event.position)
    }
    Loader {
        anchors.fill: parent
        enabled: !tile.preview
        sourceComponent: {
            if (tile.family === "Business")
                return inactive;
            if (tile.family === "GIF")
                return gif;
            if (tile.family === "Mindfulness")
                return sounds;
            if (tile.family === "Tool Bar")
                return tools;
            if (tile.family === "Wallpaper")
                return glow;
            if (tile.media)
                return tile.spacious || tile.vinyl || tile.variant >= 13 ? launchMusic : playback;
            if (tile.family === "Items")
                return extras;
            if (tile.instance.key === "Clock:0")
                return classic;
            return instrument;
        }
    }
    Component {
        id: instrument
        Item {
            Rectangle {
                anchors.fill: parent
                visible: tile.family === "Weather" && tile.variant === 10
                gradient: Gradient {
                    GradientStop {
                        position: 0
                        color: gauge.weather?.current?.isDay ? "#508aca" : "#242943"
                    }
                    GradientStop {
                        position: 1
                        color: tile.variant === 10 ? "#7baad8" : "#f48b55"
                    }
                }
            }
            Instrument {
                id: gauge
                anchors.fill: parent
                tile: parent.tileRoot
            }
            Loader {
                anchors.fill:parent
                active:tile.family==="Weather"&&![11,12].includes(tile.variant)
                sourceComponent:WeatherFace {weather:gauge.weather;options:tile.options;variant:tile.variant;ink:tile.ink}
            }
            Loader {
                anchors.fill:parent
                active:tile.family==="Weather"&&[11,12].includes(tile.variant)
                sourceComponent:HorizonWeather {weather:gauge.weather;options:tile.options}
            }
            Loader {
                anchors.fill:parent
                active:tile.family==="Clock"&&[1,2,3,4,6,16].includes(tile.variant)
                sourceComponent:DigitalClock {date:gauge.date;options:tile.options;variant:tile.variant;ink:tile.ink}
            }
            Loader {
                anchors.fill:parent
                active:tile.family==="Clock"&&[17,18].includes(tile.variant)
                sourceComponent:NumeralClock {date:gauge.date;wide:tile.variant===18}
            }
            readonly property var tileRoot: tile
            TapHandler {
                onTapped: event => {
                    if (tile.family === "Calendar" && gauge.navigate(event.position.x, event.position.y))
                        return
                    if (tile.family === "Weather")
                        gauge.refresh();
                }
            }
        }
    }
    Component {
        id: classic
        StyledModule {
            kind: tile.instance.key === "Clock:0" ? "Pomodoro" : tile.instance.key
            clock: tile.clock
            layout: Object.assign({}, tile.layout, {
                dockFolder: tile.options.folder || tile.layout.dockFolder
            })
            owner: tile.owner
            preview: tile.preview
        }
    }
    Component {
        id: extras
        Loader {
            sourceComponent: tile.instance.key === "App Folder" ? appFolder : other
            Component {
                id: appFolder
                AppFolderTile {
                    options:tile.options
                    edge:tile.surface==="launcher"?"launcher":tile.folderEdge
                    output:tile.output
                    origin:tile.surface==="launcher"?tile.mapToItem(null,0,0):tile.folderOrigin
                    layout:tile.layout
                    preview:tile.preview
                    sampleData:tile.sampleData
                    ink:tile.ink
                    tileRadius:tile.radius
                    onEdit:tile.edit()
                    onFolderOpened:opened=>tile.folderVisibility(opened)
                }
            }
            Component {
                id: other
                Item {
                    Rectangle {
                        visible: tile.instance.key === "Separator"
                        width: 1
                        height: parent.height * .7
                        anchors.centerIn: parent
                        color: "#80ffffff"
                    }
                    Loader {
                        anchors.fill: parent
                        active: ["Battery", "System", "Network", "Storage", "Timer"].includes(tile.instance.key)
                        sourceComponent: WidgetCard {
                            kind: tile.instance.key
                            clock: tile.clock
                            owner: tile.owner
                            layout: tile.layout
                            presentation: "dock"
                            glass: true
                            color: "transparent"
                            border.width: 0
                            sheen: false
                        }
                    }
                    Image {
                        id: folderIcon
                        anchors.centerIn: parent
                        width: Math.min(parent.width, parent.height) * .78
                        height: width
                        property string icon: ({
                                "Downloads": "folder-download",
                                "Folder": "folder",
                                "Files": "system-file-manager",
                                "Trash": "user-trash"
                            })[tile.instance.key] || ""
                        source: icon ? Quickshell.iconPath(icon, true) : ""
                        sourceSize: Qt.size(128, 128)
                        fillMode: Image.PreserveAspectFit
                    }
                    Item {
                        visible: folderIcon.status !== Image.Ready && !!folderIcon.icon
                        anchors.centerIn: parent
                        width: Math.min(parent.width, parent.height) * .78
                        height: width
                        readonly property bool trash: tile.instance.key === "Trash"
                        Rectangle {
                            x: parent.width * .09
                            y: height * .33
                            width: parent.width * .49
                            height: parent.height * .44
                            visible: !parent.trash
                            radius: width * .18
                            color: "#39a6eb"
                        }
                        Rectangle {
                            anchors.horizontalCenter: parent.horizontalCenter
                            y: parent.height * .26
                            width: parent.width * (parent.trash ? .66 : .92)
                            height: parent.height * .67
                            radius: width * .13
                            gradient: Gradient {
                                GradientStop {
                                    position: 0
                                    color: tile.instance.key === "Trash" ? "#e8ecee" : "#89dbff"
                                }
                                GradientStop {
                                    position: 1
                                    color: tile.instance.key === "Trash" ? "#828e9d" : "#298fef"
                                }
                            }
                        }
                        Rectangle {
                            visible: parent.trash
                            anchors.horizontalCenter: parent.horizontalCenter
                            y: parent.height * .11
                            width: parent.width * .76
                            height: parent.height * .1
                            radius: 2
                            color: "#e1e4ec"
                        }
                        LabelText {
                            visible: tile.instance.key === "Downloads"
                            text: "↓"
                            anchors.centerIn: parent
                            font.bold: true
                            color: "#204a72"
                            font.pixelSize: parent.width * .56
                        }
                    }
                    LabelText {
                        visible: !folderIcon.icon
                        anchors.centerIn: parent
                        width: parent.width
                        horizontalAlignment: Text.AlignHCenter
                        font.pixelSize: parent.height * .48
                        text: ({
                                "Downloads": "↓",
                                "Files": "▥",
                                "Trash": "⌫",
                                "Folder": "▣",
                                "Workflow": "▷",
                                "Launcher": "⠿",
                                "Apps": "•••"
                            })[tile.instance.key] || ""
                        color: tile.ink
                    }
                    TapHandler {
                        enabled: ["Downloads", "Folder", "Workflow", "Files", "Trash"].includes(tile.instance.key)
                        onTapped: {
                            if (tile.instance.key === "Trash") {
                                Quickshell.execDetached(["gio", "open", "trash:///"]);
                                return;
                            }
                            const path = tile.instance.key === "Files" ? Quickshell.env("HOME") : tile.instance.key === "Downloads" ? Quickshell.env("HOME") + "/Downloads" : tile.options.path;
                            if (tile.instance.key === "Workflow")
                                Preferences.launchGroup(tile.layout, tile.output);
                            else if (path?.startsWith("/"))
                                Qt.openUrlExternally("file://" + path.split("/").map(encodeURIComponent).join("/"));
                            else
                                tile.edit();
                        }
                    }
                }
            }
        }
    }
    Component {
        id: inactive
        LabelText {
            text: "Account required"
            color: "#b5b5ba"
            horizontalAlignment: Text.AlignHCenter
            font.pixelSize: 12
        }
    }
    Component {
        id: gif
        Item {
            AnimatedImage {
                id: animation
                width: parent.width * (tile.options.fit === 2 ? 1.6 : 1)
                x: (parent.width - width) * ((tile.options.pan ?? 50) / 100)
                height: parent.height
                cache: false
                sourceSize: Qt.size(640, 320)
                asynchronous: true
                source: tile.options.path?.startsWith("/") ? "file://" + tile.options.path.split("/").map(encodeURIComponent).join("/") : ""
                fillMode: tile.options.fit === 1 ? Image.PreserveAspectFit : Image.PreserveAspectCrop
                playing: !tile.preview && !Preferences.reduced && visible
            }
            LabelText {
                anchors.centerIn: parent
                visible: animation.status !== Image.Ready
                text: "GIF"
                color: tile.ink
            }
            TapHandler {
                onTapped: tile.edit()
            }
        }
    }
    Component {
        id: sounds
        Item {
            Loader {
                id: audio
                active: false
                sourceComponent: MediaPlayer {
                    source: Qt.resolvedUrl(tile.options.sound ? "wind.ogg" : "rain.ogg")
                    loops: MediaPlayer.Infinite
                    audioOutput: AudioOutput {
                        volume: (tile.options.volume ?? 35) / 100
                    }
                    Component.onCompleted: play()
                }
            }
            Row {
                anchors.centerIn: parent
                spacing: 8
                Chip {
                    width: 34
                    height: 34
                    text: audio.item?.playing ? "Ⅱ" : "▶"
                    onClicked: {
                        if (!audio.active)
                            audio.active = true;
                        else if (audio.item.playing)
                            audio.item.pause();
                        else
                            audio.item.play();
                    }
                }
                Column {
                    LabelText {
                        text: tile.options.sound ? "Wind" : "Rain"
                        color: tile.ink
                    }
                    RangeControl {
                        width: Math.min(120, tile.width * .58)
                        height: 16
                        from: 0
                        to: 1
                        value: audio.item?.audioOutput.volume ?? .35
                        enabled: !!audio.item
                        onMoved: audio.item.audioOutput.volume = value
                    }
                }
            }
        }
    }
    Component {
        id: tools
        Row {
            Repeater {
                model: ["−", "◖", "+", "Mic", "♫", "⊞"]
                delegate: Chip {
                    required property int index
                    required property string modelData
                    width: tile.width / 6
                    height: tile.height
                    text: modelData
                    padding: 0
                    ToolTip.visible: hovered
                    ToolTip.text: ["Quieter", "Toggle mute", "Louder", "Toggle microphone", "Player", "Widgets"][index]
                    opacity: tile.sampleData ? 1 : enabled ? 1 : .42
                    property var device: index === 3 ? Audio.source?.audio : Audio.sink?.audio
                    enabled: index >= 4 || !!device
                    onClicked: {
                        if (index === 4)
                            tile.openMusic();
                        else if (index === 5)
                            tile.openGallery();
                        else if (index === 1 || index === 3)
                            device.muted = !device.muted;
                        else
                            device.volume = Math.min(1, Math.max(0, device.volume + (index === 0 ? -.05 : .05)));
                    }
                }
            }
        }
    }
    Component {
        id: glow
        Rectangle {
            color: "#140d32"
            TapHandler {
                enabled: !tile.preview
                onTapped: tile.edit()
            }
            Rectangle {
                width: parent.width
                height: parent.height * 3
                radius: height / 2
                gradient: Gradient {
                    GradientStop {
                        position: 0
                        color: "#fa8696"
                    }
                    GradientStop {
                        position: .35
                        color: "#8551ec"
                    }
                    GradientStop {
                        position: 1
                        color: "#1c5679"
                    }
                }
                anchors.centerIn: parent
                RotationAnimator on rotation {
                    from: 0
                    to: 360
                    loops: Animation.Infinite
                    duration: 18000
                    running: !tile.preview && !Preferences.reduced && Preferences.quality === 2
                }
            }
        }
    }
    Component {
        id: launchMusic
        LaunchMusic {module: tile}
    }
    Component {
        id: playback
        Item {
            id: music
            readonly property bool sample: !!tile?.sampleData
            readonly property string art: music.sample ? "" : Music.coverFor(Media.player)
            readonly property real elapsed: music.sample ? 52 : Music.elapsed
            readonly property real duration: music.sample ? 133 : Music.length
            readonly property bool controls: !tile.small && (![2, 3].includes(tile.variant) || !music.sample && hover.hovered)
            readonly property bool cover: [4, 5].includes(tile.variant)
            readonly property bool adaptive: [7, 8, 9].includes(tile.variant)
            property string subscription: ""
            Component.onCompleted: if (!tile.preview) {
                subscription = tile.owner;
                Music.holdClock(subscription, true);
            }
            Component.onDestruction: if (subscription)
                Music.holdClock(subscription, false)
            ArtworkPalette {
                id: quant
                artwork: (music.cover || music.adaptive) && !tile.preview ? music.art : ""
            }
            Rectangle {
                anchors.fill: parent
                visible: music.cover
                color: music.sample ? "#72554c" : ArtColor.plateOf(ArtColor.accentOf(quant.colors, Theme.primary), "#19191a")
            }
            ClippingRectangle {
                id: record
                x: tile.small ? 0 : 5
                anchors.verticalCenter: parent.verticalCenter
                width: Math.min(parent.height - (tile.small ? 0 : 10), parent.width)
                height: width
                radius: tile.vinyl ? width / 2 : 8
                color: "#385e626c"
                Rectangle {
                    anchors.fill: parent
                    visible: music.sample
                    gradient: Gradient {
                        GradientStop { position: 0; color: "#b9876c" }
                        GradientStop { position: .48; color: "#59516e" }
                        GradientStop { position: 1; color: "#263e53" }
                    }
                    Rectangle { width: parent.width*.68; height: width; radius: width/2; anchors.centerIn: parent; color: "#b0f0c6a0" }
                    Rectangle { width: parent.width*.9; height: parent.height*.33; rotation: -24; anchors.centerIn: parent; color: "#74564372" }
                }
                Repeater {
                    model: 0
                    Rectangle {
                        required property int index
                        anchors.centerIn: parent
                        width: parent.width * (.98 - index * .06)
                        height: width
                        radius: width / 2
                        color: "transparent"
                        border.color: "#39ffffff"
                    }
                }
                VinylRecord {
                    anchors.fill:parent
                    visible:tile.vinyl
                    artwork:tile.variant>=10&&tile.options.path?.startsWith("/")?"file://"+tile.options.path:music.art
                    patterned:[8,9,11,12].includes(tile.variant)
                    sampleData:music.sample
                    spinning:!tile.preview
                }
                Image {
                    anchors.centerIn: parent
                    visible:!tile.vinyl
                    width: parent.width * (tile.vinyl ? .49 : 1)
                    height: width
                    sourceSize: Qt.size(200, 200)
                    source: tile.variant >= 10 && tile.options.path?.startsWith("/") ? "file://" + tile.options.path : music.art
                    fillMode: Image.PreserveAspectCrop
                    asynchronous: true
                    RotationAnimator on rotation {
                        from: 0
                        to: 360
                        duration: 12000
                        loops: Animation.Infinite
                        running: !tile.preview && tile.vinyl && !!music.art && Media.playing && !Preferences.reduced
                    }
                }
                LabelText {
                    anchors.centerIn: parent
                    text: "♫"
                    visible: !music.art && !music.sample
                    font.pixelSize: 18
                }
                TapHandler {
                    onTapped: tile.openMusic()
                }
            }
            Column {
                x: record.width + 11
                width: Math.max(1, parent.width - x - (buttons.visible ? buttons.width + 10 : 6))
                visible: !tile.small
                anchors.verticalCenter: parent.verticalCenter
                spacing: 2
                LabelText {
                    width: parent.width
                    text: music.sample ? "Night drive" : Music.title || "Music"
                    font.pixelSize: Math.max(9, Math.min(22,tile.height * .215))
                    font.weight: Font.DemiBold
                    color: music.cover ? "white" : tile.ink
                }
                LabelText {
                    width: parent.width
                    text: music.sample ? "Example artist" : Music.artist || "No player"
                    font.pixelSize: Math.max(8, Math.min(15,tile.height * .17))
                    color: Qt.alpha(music.cover ? "white" : tile.ink, .78)
                }
                Row {
                    width: parent.width
                    LabelText { width: parent.width / 2; height:16; text: Music.stamp(music.elapsed); font.pixelSize: Math.max(7, Math.min(12,tile.height * .125)); color: Qt.alpha(tile.ink,.78) }
                    LabelText { width: parent.width / 2; height:16; text: Music.stamp(music.duration); font.pixelSize: Math.max(7, Math.min(12,tile.height * .125)); horizontalAlignment: Text.AlignRight; color: Qt.alpha(tile.ink,.78) }
                }
                Rectangle {
                    width: parent.width
                    height: 3
                    radius: 2
                    color: Qt.alpha(tile.ink,.30)
                    Rectangle {
                        height: 3
                        radius: 2
                        color: tile.ink
                        width: Math.round(parent.width * Math.max(0, Math.min(1, music.elapsed / Math.max(1, music.duration))))
                    }
                    MouseArea {
                        anchors.fill: parent
                        anchors.margins: -4
                        enabled: !!Media.player?.canSeek
                        onClicked: e => Music.seek(Music.length * Math.max(0, Math.min(1, (e.x - 4) / parent.width)))
                    }
                }
            }
            Grid {
                id: buttons
                anchors.right: parent.right
                anchors.rightMargin: 5
                anchors.verticalCenter: parent.verticalCenter
                columns: 2
                spacing: 2
                visible: music.controls && tile.width >= tile.height * 2.65
                Repeater {
                    model: ["⤨", music.sample || Media.playing ? "Ⅱ" : "▶", "⏮", "⏭"]
                    delegate: Chip {
                        required property int index
                        required property string modelData
                        width: Math.min(28, tile.height * .39)
                        height: width
                        padding: 0
                        text: modelData
                        contentItem: LabelText {
                            text: parent.text
                            color: music.cover ? "white" : tile.ink
                            horizontalAlignment: Text.AlignHCenter
                            font.pixelSize: Math.max(8, parent.height * .54)
                        }
                        background: Rectangle {
                            radius: width / 2
                            color: Qt.alpha(music.cover ? "white" : tile.ink, parent.hovered ? .32 : .12)
                        }
                        opacity: music.sample ? 1 : enabled ? 1 : .42
                        enabled: !music.sample && !!Media.player && [Media.player?.shuffleSupported, Media.player?.canControl, Media.player?.canGoPrevious, Media.player?.canGoNext][index]
                        onClicked: {
                            if (index === 0)
                                Media.player.shuffle = !Media.player.shuffle;
                            else if (index === 1)
                                Media.toggle();
                            else if (index === 2)
                                Media.player.previous();
                            else
                                Media.player.next();
                        }
                    }
                }
            }
        }
    }
}
