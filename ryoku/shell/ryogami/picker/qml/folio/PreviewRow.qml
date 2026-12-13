pragma ComponentBehavior: Bound
import QtQuick
import Lithic
import Ryoku.Ui.Singletons

// Stepped by a timer at transition.previewFps, and only while visible.
Item {
    id: row

    property var control: ({})
    property var state
    property var options
    property real reveal: 1

    implicitHeight: col.implicitHeight

    SettingValue { id: shader; key: "transition.shader" }
    SettingValue { id: duration; key: "transition.durationMs" }
    SettingValue { id: presetTiming; key: "transition.presetTiming" }
    SettingValue { id: previewFps; key: "transition.previewFps" }
    SettingValue { id: maxFps; key: "general.maxFps" }
    SettingValue { id: quality; key: "transition.sandQuality" }
    SettingValue { id: sharp; key: "transition.sandSharp" }

    readonly property var _catalog: shader.spec.transitions || []
    property int _index: 0
    readonly property var _pick: {
        if (!shader.value || shader.value === "random")
            return row._catalog[row._index];
        for (const opt of row._catalog) {
            if (opt.id === shader.value)
                return opt;
        }
        return null;
    }
    readonly property var _spec: {
        const opt = row._pick;
        if (!opt)
            return null;
        if (opt.reveal)
            return opt.reveal;
        const sand = opt.family === "sand" ? { style: opt.sandStyle || 0, quality: quality.value, sharp: sharp.value } : null;
        return { shader: opt.id, sand: sand, seed: 0.5 };
    }
    readonly property int _duration: {
        const opt = row._pick;
        if (opt?.reveal)
            return opt.reveal.durationMs;
        if (opt?.presetMs && presetTiming.value)
            return opt.presetMs;
        return Math.max(opt?.family === "sand" ? 4000 : 50, Number(duration.value) || 900);
    }
    readonly property int _fps: Math.max(1, Math.min(Number(previewFps.value) || 30, Number(maxFps.value) || 120))
    property real _progress: 0
    property double _started: 0
    property bool _reverse: false
    on_PickChanged: restart()
    on_DurationChanged: restart()

    function restart() {
        row._started = Date.now();
        row._progress = 0;
    }

    // Sample the same cubic curve as the desktop animation, only on preview
    // ticks. The timer can sleep completely when the folio is hidden.
    function eased(t) {
        const curve = row._spec?.bezier;
        if (!curve || t <= 0 || t >= 1)
            return t;
        function cubic(u, a, b) {
            return 3 * u * (1 - u) * ((1 - u) * a + u * b) + u * u * u;
        }
        let lo = 0, hi = 1;
        for (let i = 0; i < 12; i++) {
            const m = (lo + hi) / 2;
            if (cubic(m, curve[0], curve[2]) < t)
                lo = m;
            else
                hi = m;
        }
        return cubic((lo + hi) / 2, curve[1], curve[3]);
    }

    LibraryView {
        id: thumbs
        collection: "wallpapers"
    }
    readonly property url _thumbA: thumbs.count > 0 ? Library.fileUrl(thumbs.get(0).thumb || thumbs.get(0).path || "") : ""
    readonly property url _thumbB: thumbs.count > 1 ? Library.fileUrl(thumbs.get(1).thumb || thumbs.get(1).path || "") : row._thumbA

    Timer {
        interval: Math.round(1000 / row._fps)
        repeat: true
        running: effect.visible && !Lithic.reduceMotion
        onRunningChanged: row.restart()
        onTriggered: {
            const elapsed = Date.now() - row._started;
            if (elapsed >= row._duration + 350) {
                row._reverse = !row._reverse;
                const count = row._catalog.length;
                if (shader.value === "random" && count > 1)
                    row._index = (row._index + 1 + Math.floor(Math.random() * (count - 1))) % count;
                row.restart();
            } else {
                row._progress = row.eased(Math.max(0, Math.min(1, elapsed / row._duration)));
            }
        }
    }

    Column {
        id: col
        width: row.width
        spacing: 8 * Theme.scale

        Text {
            width: parent.width
            text: row._pick && row.options
                ? I18n.tr("%1 · %2 ms").arg(row.options.transitionName(row._pick.id)).arg(row._duration)
                : I18n.tr("Preview")
            elide: Text.ElideRight
            font.family: Theme.sans
            font.weight: Font.Medium
            font.pixelSize: Theme.fontField
            color: Theme.withAlpha(Theme.surfaceText, row.reveal)
            renderType: Text.NativeRendering
        }

        Rectangle {
            id: stage
            width: Math.min(parent.width, 520 * Theme.scale)
            height: width * 9 / 16
            color: Theme.withAlpha(Theme.background, 0.9)
            border.width: 1
            border.color: Theme.withAlpha(Theme.outline, 0.4)
            clip: true

            Image {
                id: imgA
                anchors.fill: parent
                source: row._thumbA
                sourceSize: Qt.size(
                    Math.max(1, Math.ceil(width * Screen.devicePixelRatio)),
                    Math.max(1, Math.ceil(height * Screen.devicePixelRatio)))
                fillMode: Image.PreserveAspectCrop
                asynchronous: true
                cache: false
                onStatusChanged: if (status === Image.Ready) a.scheduleUpdate()
            }
            Image {
                id: imgB
                anchors.fill: parent
                source: row._thumbB
                sourceSize: Qt.size(
                    Math.max(1, Math.ceil(width * Screen.devicePixelRatio)),
                    Math.max(1, Math.ceil(height * Screen.devicePixelRatio)))
                fillMode: Image.PreserveAspectCrop
                asynchronous: true
                cache: false
                onStatusChanged: if (status === Image.Ready) b.scheduleUpdate()
            }

            ShaderEffectSource {
                id: a
                sourceItem: imgA
                hideSource: true
                live: false
            }
            ShaderEffectSource {
                id: b
                sourceItem: imgB
                hideSource: true
                live: false
            }
            Loader {
                id: effect
                anchors.fill: parent
                visible: imgA.status === Image.Ready && imgB.status === Image.Ready && !!row._spec
                Component.onCompleted: setSource("qrc:/ryogami/wallpaper/WallpaperReveal.qml", {
                    oldTex: Qt.binding(() => row._reverse ? b : a),
                    newTex: Qt.binding(() => row._reverse ? a : b),
                    progress: Qt.binding(() => Lithic.reduceMotion ? 1 : row._progress),
                    spec: Qt.binding(() => row._spec)
                })
            }

            Text {
                anchors.centerIn: parent
                visible: !effect.visible
                text: I18n.tr("Add wallpapers to preview transitions")
                font.family: Theme.sans
                font.weight: Font.Normal
                font.pixelSize: Theme.fontBody
                color: Theme.withAlpha(Theme.surfaceText, 0.5)
                renderType: Text.NativeRendering
            }
        }
    }
}
