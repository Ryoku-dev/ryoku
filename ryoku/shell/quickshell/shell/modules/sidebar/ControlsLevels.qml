pragma ComponentBehavior: Bound

import QtQuick
import Quickshell.Io
import Lithic
import Ryoku.Ui.Singletons
import shell.services
import "../ask/look"

Item {
    id: root

    required property real s
    required property var screen
    required property bool active
    readonly property bool showVolume: SidebarState.elementVisible("volume")
    readonly property bool showBrightness: SidebarState.elementVisible("brightness")
    property bool volumeOpen: false
    property bool brightnessOpen: false
    property int externalBrightness: -1
    property real pendingBrightness: -1
    readonly property real rowGap: Math.round((QsLook.lithic ? 4 : QsLook.material ? 8 : 6) * root.s)
    readonly property string outputName: screen && screen.name ? String(screen.name) : Wm.focusedOutput
    readonly property string ddcBus: {
        const displays = Devices.ddcMonitors || [];
        for (let i = 0; i < displays.length; ++i) {
            if (String(displays[i].label) === root.outputName)
                return String(displays[i].bus);
        }
        return "";
    }
    readonly property bool brightnessAvailable: ddcBus !== "" ? externalBrightness >= 0 : Devices.backlightAvailable
    readonly property real brightnessValue: pendingBrightness >= 0 ? pendingBrightness
        : ddcBus !== "" ? Math.max(0, externalBrightness) / 100
        : Math.max(0, Devices.backlightPct) / 100
    readonly property bool volumeAvailable: !!(Audio.sink && Audio.sink.audio)
    readonly property bool volumeMuted: volumeAvailable && Audio.sink.audio.muted
    readonly property real volumeValue: volumeAvailable ? Math.min(1, Audio.sink.audio.volume) : 0

    implicitHeight: stack.implicitHeight

    function syncActive(): void {
        if (root.active && root.showBrightness) {
            Devices.startProbes(root);
            externalReadDelay.restart();
        } else {
            externalReadDelay.stop();
            root.volumeOpen = false;
            root.brightnessOpen = false;
            root.writeBrightness();
            externalRead.running = false;
            Devices.stopProbes(root);
        }
    }

    function readExternalBrightness(): void {
        if (!root.active || !root.showBrightness || root.ddcBus === "" || externalRead.running)
            return;
        externalRead.command = ["timeout", "3", "ddcutil", "getvcp", "10", "--brief", "--bus", root.ddcBus];
        externalRead.running = true;
    }

    function setBrightness(value): void {
        root.pendingBrightness = Math.max(root.ddcBus !== "" ? 0.05 : 0.01, Math.min(1, value));
        if (root.ddcBus !== "")
            root.externalBrightness = Math.round(root.pendingBrightness * 100);
        else
            Devices.backlightPct = Math.round(root.pendingBrightness * 100);
        brightnessWrite.restart();
    }

    function writeBrightness(): void {
        if (root.pendingBrightness < 0)
            return;
        const percent = Math.round(root.pendingBrightness * 100);
        if (root.ddcBus !== "") {
            Devices.setBrightness(root.ddcBus, percent);
            root.externalBrightness = percent;
        } else if (Devices.backlightAvailable) {
            Devices.setBacklight(percent);
        }
        root.pendingBrightness = -1;
        brightnessWrite.stop();
    }

    onActiveChanged: root.syncActive()
    onShowBrightnessChanged: root.syncActive()
    onShowVolumeChanged: if (!root.showVolume) root.volumeOpen = false
    onDdcBusChanged: {
        root.externalBrightness = -1;
        root.readExternalBrightness();
    }
    Component.onCompleted: root.syncActive()
    Component.onDestruction: {
        root.writeBrightness();
        Devices.stopProbes(root);
    }

    Process {
        id: externalRead
        stdout: StdioCollector {
            onStreamFinished: {
                const value = Devices.parseBrightness(text);
                if (root.active && value >= 0)
                    root.externalBrightness = value;
            }
        }
    }

    // A DDC/CI read that overlaps the panel's layers mapping stalled every
    // output's frames for 45-200 ms on each open (seen on NVIDIA I2C); from
    // 100 ms on there were none, so the live level is read after the map.
    Timer {
        id: externalReadDelay
        interval: 250
        onTriggered: root.readExternalBrightness()
    }

    Timer {
        id: brightnessWrite
        interval: 90
        onTriggered: root.writeBrightness()
    }

    // the body stays live until the fold has closed so it never empties mid-fold
    component Fold: Item {
        id: fold

        property real s: 1
        property bool open: false
        property real bodyHeight: 0
        readonly property bool showing: fold.open || fold.height > 0
        default property alias content: holder.data
        readonly property real gap: Math.round((QsLook.lithic ? 4 : 6) * fold.s)
        readonly property real inset: Math.round(12 * fold.s)

        height: fold.open ? fold.gap + fold.bodyHeight + fold.inset * 2 : 0
        visible: fold.height > 0
        clip: true
        opacity: fold.open ? 1 : 0
        Behavior on height {
            NumberAnimation {
                duration: QsLook.dur(QsLook.unfoldMs)
                easing.type: Easing.BezierSpline
                easing.bezierCurve: QsLook.unfold
            }
        }
        Behavior on opacity {
            NumberAnimation { duration: QsLook.dur(Math.round(QsLook.unfoldMs * 0.7)); easing.type: Easing.OutQuad }
        }

        Plate {
            y: fold.gap
            width: fold.width
            height: fold.bodyHeight + fold.inset * 2
            s: fold.s

            Item {
                id: holder
                x: fold.inset
                y: fold.inset
                width: parent.width - fold.inset * 2
                height: fold.bodyHeight
            }
        }
    }

    Column {
        id: stack
        width: parent.width

        LevelSlider {
            id: volume
            visible: root.showVolume
            width: parent.width
            s: root.s
            label: I18n.tr("Volume")
            glyph: root.volumeMuted ? "volume_off" : value <= 0 ? "volume_mute" : value < 0.5 ? "volume_down" : "volume_up"
            value: root.volumeValue
            available: root.volumeAvailable
            muted: root.volumeMuted
            muteEnabled: true
            expanded: root.volumeOpen
            onAdjusted: value => {
                if (!root.volumeAvailable)
                    return;
                Audio.setNodeVolume(Audio.sink, value);
                if (value > 0)
                    Audio.sink.audio.muted = false;
            }
            onMuteRequested: if (root.volumeAvailable) Audio.sink.audio.muted = !Audio.sink.audio.muted
            onExpandedRequested: expanded => {
                root.volumeOpen = expanded;
                if (expanded)
                    root.brightnessOpen = false;
            }
        }

        Fold {
            id: mixerFold
            width: parent.width
            s: root.s
            open: root.volumeOpen
            bodyHeight: mixer.implicitHeight

            MixerDrawer {
                id: mixer
                width: parent.width
                s: root.s
                active: root.active && mixerFold.showing
            }
        }

        Item {
            width: parent.width
            height: root.rowGap
            visible: root.showVolume && root.showBrightness
        }

        LevelSlider {
            id: brightness
            visible: root.showBrightness
            width: parent.width
            s: root.s
            label: I18n.tr("Brightness")
            glyph: value < 0.34 ? "brightness_low" : value < 0.67 ? "brightness_medium" : "brightness_high"
            value: root.brightnessValue
            from: root.ddcBus !== "" ? 0.05 : 0.01
            available: root.brightnessAvailable
            expanded: root.brightnessOpen
            onAdjusted: value => root.setBrightness(value)
            onExpandedRequested: expanded => {
                root.brightnessOpen = expanded;
                if (expanded)
                    root.volumeOpen = false;
            }
        }

        Fold {
            id: displaysFold
            width: parent.width
            s: root.s
            open: root.brightnessOpen
            bodyHeight: displays.implicitHeight

            BrightnessDrawer {
                id: displays
                width: parent.width
                s: root.s
                screen: root.screen
                active: root.active && displaysFold.showing
                onLevelChanged: (name, percent) => {
                    if (name === root.outputName)
                        root.externalBrightness = percent;
                }
            }
        }
    }
}
