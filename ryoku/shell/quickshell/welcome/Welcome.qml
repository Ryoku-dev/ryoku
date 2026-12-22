pragma ComponentBehavior: Bound

import QtQuick
import Quickshell
import Quickshell.Io
import Lithic
import Ryoku.Ui as RyokuUi
import Ryoku.Ui.Singletons

// the tour's frame and its host: masthead with the steps, the page stage, the footer with
// Back and Next, and the one notice. Pages receive this item as `host`
Item {
    id: root

    focus: true
    implicitWidth: 1180
    implicitHeight: 760

    // the host contract the pages bind to
    property int step: 0
    readonly property int count: 6
    readonly property string subshell: String(barStyleSetting.value || "")
    property string subshellBusy: ""
    readonly property string wallpaper: wallpaperState.text().trim()
    readonly property string design: Lithic.design
    readonly property string colours: String(coloursSetting.value || "wallpaper")
    readonly property point pointer: pointerHover.hovered && root.width > 0 && root.height > 0
        ? Qt.point(root._clamp((pointerHover.point.position.x - root.width / 2) / (root.width / 2)),
                   root._clamp((pointerHover.point.position.y - root.height / 2) / (root.height / 2)))
        : Qt.point(0, 0)
    readonly property bool ambient: (Window.window ? Window.window.active : true) && !Lithic.reduceMotion
    property real scan: -1

    readonly property var pageNames: ["Hello", "Subshell", "Wallpaper", "Style", "Keys", "Ready"]
    readonly property var steps: [
        I18n.tr("Hello"), I18n.tr("Subshell"), I18n.tr("Wallpaper"),
        I18n.tr("Style"), I18n.tr("Keys"), I18n.tr("Ready")
    ]
    readonly property var nextLabels: [
        I18n.tr("Begin"), I18n.tr("Next"), I18n.tr("Next"),
        I18n.tr("Next"), I18n.tr("Next"), I18n.tr("Finish")
    ]
    readonly property var subshellNames: ({ kairos: "Kairos", orpheus: "Orpheus" })
    readonly property var designNames: ({ lithic: "Lithic", material: "Material", adwaita: "Adwaita", fluent: "Fluent" })

    // the window's own entrance: the chrome fades in, then the first page enters
    property real chrome: 0
    property bool _started: false
    property int _shownStep: -1
    property real _slideFrom: 0
    property var _notice: null

    function go(i) {
        const target = Math.max(0, Math.min(root.count - 1, i));
        if (target !== root.step)
            root.step = target;
    }

    function next() {
        if (root.step < root.count - 1)
            root.step++;
        else
            root.finish();
    }

    function back() {
        if (root.step > 0)
            root.step--;
    }

    // the subshell switch already committed through the daemon; leaving keeps it
    function finish() {
        Qt.quit();
    }

    function run(argv) {
        if (!argv || argv.length === 0)
            return;
        if (argv[0] === "ryoku-shell")
            Bus.run(argv.slice(1).join(" "));
        else if (argv[0] === "ryostore" || argv[0] === "ryoku-app")
            Spawn.runApp(argv, { label: argv[0] });
        else
            Spawn.run(argv);
    }

    // the whole desktop, launcher included; Undo may lead back to a bar style, which has only the bar
    function subshellCommand(id) {
        return (root.subshellNames[id] ? "shells apply " : "barstyle ") + id;
    }

    function chooseSubshell(id) {
        if (!id || id === root.subshell || root.subshellBusy !== "")
            return;
        const previous = root.subshell;
        const name = root.subshellNames[id] || id;
        root.subshellBusy = id;
        Bus.run(root.subshellCommand(id), (ok, output, error) => {
            root.subshellBusy = "";
            if (!ok) {
                root.notify(I18n.tr("Could not switch the subshell"));
                return;
            }
            root.notify(I18n.tr("%1 is your desktop now").arg(name),
                        previous ? () => root.chooseSubshell(previous) : null);
        });
    }

    function chooseDesign(id) {
        if (!id || id === Lithic.design)
            return;
        const previous = Lithic.design;
        const label = root.designNames[id] || id;
        ShellSettings.patch("theme.design", id);
        root.notify(I18n.tr("Style set to %1").arg(label),
                    () => ShellSettings.patch("theme.design", previous));
    }

    function chooseColours(id) {
        if (!id || id === root.colours)
            return;
        const previous = root.colours;
        root._setColours(id);
        root.notify(id === "wallpaper" ? I18n.tr("Colours follow your wallpaper") : I18n.tr("Ryoku's colours"),
                    () => root._setColours(previous));
    }

    function chooseWallpaper(path) {
        if (!path || path === root.wallpaper)
            return;
        const previous = root.wallpaper;
        root._setWallpaper(path);
        root.notify(I18n.tr("Wallpaper changed"), previous ? () => root._setWallpaper(previous) : null);
    }

    function _setWallpaper(path) {
        // the tour's own picture joins the library first, so it stays in the list
        Spawn.run(["ryogami", "wallpaper", path.startsWith(Quickshell.shellDir + "/") ? "import" : "set", path]);
    }

    // Ryogami owns the choice: writing only its mirror in shell.json lasts until the next wallpaper
    function _setColours(id) {
        Spawn.run(["ryogami", "settings", "set", "theme.policy", id]);
    }

    // one notice at a time: a new one swells in where the last one curls away
    function notify(text, undoFn) {
        const previous = root._notice;
        const card = noticeComponent.createObject(noticeHost, {
            parent: noticeHost,
            message: text,
            actionText: undoFn ? I18n.tr("Undo") : "",
            undo: undoFn || null
        });
        root._notice = card;
        if (previous)
            previous.close();
        card.open();
    }

    function _clamp(v) {
        return Math.max(-1, Math.min(1, v));
    }

    function _show() {
        const target = root.step;
        root._slideFrom = Lithic.reduceMotion ? 0 : (target >= root._shownStep ? 14 : -14);
        root._shownStep = target;
        pageLoader.setSource(Qt.resolvedUrl("pages/" + root.pageNames[target] + ".qml"), { host: root });
    }

    onStepChanged: {
        if (root._started)
            swap.restart();
    }

    onAmbientChanged: {
        if (!root.ambient) {
            sweep.stop();
            root.scan = -1;
        }
    }

    Component.onCompleted: {
        root.forceActiveFocus();
        entrance.start();
    }

    Keys.onEscapePressed: root.finish()
    Keys.onLeftPressed: root.back()
    Keys.onRightPressed: root.next()
    Keys.onReturnPressed: root.next()
    Keys.onEnterPressed: root.next()

    RyokuUi.ShellSetting {
        id: barStyleSetting
        path: "barStyle"
        fallback: ""
    }

    RyokuUi.ShellSetting {
        id: coloursSetting
        path: "theme.colours"
        fallback: "wallpaper"
    }

    // Ryogami writes the wallpaper it shows here
    FileView {
        id: wallpaperState
        path: (Quickshell.env("XDG_STATE_HOME") || (Quickshell.env("HOME") + "/.local/state")) + "/ryoku-wallpaper"
        watchChanges: true
        printErrors: false
        onFileChanged: reload()
    }

    HoverHandler {
        id: pointerHover
    }

    // life at rest: every 11 s a scan crosses the figures, only while the tour is focused
    // and motion is allowed; between scans nothing moves
    Timer {
        interval: 11000
        repeat: true
        running: root.ambient
        onTriggered: sweep.restart()
    }

    SequentialAnimation {
        id: sweep
        NumberAnimation {
            target: root
            property: "scan"
            from: 0
            to: 1
            duration: Lithic.duration(2200)
            easing.type: Easing.InOutSine
        }
        PropertyAction {
            target: root
            property: "scan"
            value: -1
        }
    }

    SequentialAnimation {
        id: entrance
        NumberAnimation {
            target: root
            property: "chrome"
            from: 0
            to: 1
            duration: Lithic.duration(300)
            easing.type: Easing.BezierSpline
            easing.bezierCurve: Lithic.curve
        }
        ScriptAction {
            script: {
                root._started = true;
                root._show();
            }
        }
    }

    // the page leaving goes fast; the next one is chosen when it has gone, so a run of
    // quick steps retargets to the last one
    SequentialAnimation {
        id: swap
        ScriptAction { script: pageIn.stop() }
        NumberAnimation {
            target: pageLoader
            property: "opacity"
            to: 0
            duration: Lithic.duration(120)
            easing.type: Easing.OutCubic
        }
        ScriptAction { script: root._show() }
    }

    ParallelAnimation {
        id: pageIn
        NumberAnimation {
            target: pageLoader
            property: "opacity"
            from: 0
            to: 1
            duration: Lithic.duration(240)
            easing.type: Easing.OutCubic
        }
        NumberAnimation {
            target: pageShift
            property: "x"
            from: root._slideFrom
            to: 0
            duration: Lithic.duration(300)
            easing.type: Easing.OutCubic
        }
    }

    component Tick: Item {
        id: tick
        property bool atRight: false
        property bool atBottom: false
        width: 10
        height: 10

        Rectangle {
            y: tick.atBottom ? tick.height - 1 : 0
            width: tick.width
            height: 1
            color: Lithic.edge
        }
        Rectangle {
            x: tick.atRight ? tick.width - 1 : 0
            width: 1
            height: tick.height
            color: Lithic.edge
        }
    }

    // masthead
    Item {
        id: masthead
        anchors.left: parent.left
        anchors.right: parent.right
        anchors.top: parent.top
        height: 56
        opacity: root.chrome

        Row {
            anchors.left: parent.left
            anchors.leftMargin: 28
            anchors.verticalCenter: parent.verticalCenter
            spacing: 12

            RyokuMark {
                anchors.verticalCenter: parent.verticalCenter
                height: 24
                width: Math.round(24 * 556 / 482)
                ink: Lithic.fg
                accent: Lithic.sel
            }

            Column {
                anchors.verticalCenter: parent.verticalCenter
                spacing: 2

                Label {
                    text: I18n.tr("RYOKU")
                    typeRole: "mono"
                    ink: Lithic.fg
                    font.pixelSize: 11
                    font.weight: Font.DemiBold
                    font.letterSpacing: 3.2
                    lineHeight: 14
                }
                Label {
                    text: I18n.tr("First run")
                    typeRole: "monoSm"
                    ink: Lithic.fg3
                    font.pixelSize: 9
                    font.letterSpacing: 1.2
                    lineHeight: 12
                }
            }
        }

        Row {
            id: stepRow
            anchors.right: parent.right
            anchors.rightMargin: 28
            anchors.verticalCenter: parent.verticalCenter
            spacing: 22

            Repeater {
                id: stepRepeater
                model: root.steps

                Item {
                    id: stepItem
                    required property int index
                    required property string modelData
                    readonly property bool current: root.step === stepItem.index
                    readonly property bool visited: stepItem.index < root.step

                    width: stepLabel.implicitWidth
                    height: 24

                    Label {
                        id: stepLabel
                        anchors.top: parent.top
                        text: ("0" + (stepItem.index + 1)).slice(-2) + "  " + stepItem.modelData
                        typeRole: "monoSm"
                        numeric: true
                        font.pixelSize: 10
                        font.letterSpacing: 0.4
                        lineHeight: 14
                        ink: stepItem.current ? Lithic.fg
                            : stepItem.visited || stepHover.hovered ? Lithic.fg2 : Lithic.fg3

                        ChiselColorBehavior on ink {
                            duration: LithicTokens.motion.select
                        }
                    }

                    HoverHandler {
                        id: stepHover
                        cursorShape: Qt.PointingHandCursor
                    }
                    TapHandler {
                        onTapped: root.go(stepItem.index)
                    }
                }
            }
        }

        // the one mark under the current step, gliding front first to the next
        LiquidMark {
            key: root.step
            vertical: false
            cut: 0
            fill: Lithic.sel
            targetX: {
                const count = stepRepeater.count;
                const item = root.step < count ? stepRepeater.itemAt(root.step) : null;
                return item ? stepRow.x + item.x : 0;
            }
            targetWidth: {
                const count = stepRepeater.count;
                const item = root.step < count ? stepRepeater.itemAt(root.step) : null;
                return item ? item.width : 0;
            }
            targetY: stepRow.y + stepRow.height - 2
            targetHeight: 2
        }

        Rectangle {
            anchors.left: parent.left
            anchors.right: parent.right
            anchors.bottom: parent.bottom
            height: 1
            color: Lithic.vein
        }
    }

    // stage
    Item {
        id: stage
        anchors.left: parent.left
        anchors.right: parent.right
        anchors.top: masthead.bottom
        anchors.bottom: footer.top
        anchors.leftMargin: 40
        anchors.rightMargin: 40
        anchors.topMargin: 20
        anchors.bottomMargin: 20

        Loader {
            id: pageLoader
            anchors.fill: parent
            opacity: 0
            transform: Translate { id: pageShift }
            onLoaded: {
                pageIn.restart();
                if (pageLoader.item && typeof pageLoader.item.enter === "function")
                    pageLoader.item.enter();
            }
        }
    }

    // footer
    Item {
        id: footer
        anchors.left: parent.left
        anchors.right: parent.right
        anchors.bottom: parent.bottom
        height: 72
        opacity: root.chrome

        Rectangle {
            anchors.left: parent.left
            anchors.right: parent.right
            anchors.top: parent.top
            height: 1
            color: Lithic.vein
        }

        Plaque {
            id: backPlaque
            anchors.left: parent.left
            anchors.leftMargin: 28
            anchors.verticalCenter: parent.verticalCenter
            kind: "quiet"
            text: root.step === 0 ? I18n.tr("Skip") : I18n.tr("Back")
            onClicked: root.step === 0 ? root.finish() : root.back()
        }

        BladeProgress {
            anchors.centerIn: parent
            width: 280
            value: (root.step + 1) / root.count
        }

        Row {
            id: forwardRow
            anchors.right: parent.right
            anchors.rightMargin: 28
            anchors.verticalCenter: parent.verticalCenter
            spacing: 16

            Label {
                anchors.verticalCenter: parent.verticalCenter
                text: ("0" + (root.step + 1)).slice(-2) + " / " + ("0" + root.count).slice(-2)
                typeRole: "monoSm"
                ink: Lithic.fg3
                numeric: true
            }

            Plaque {
                anchors.verticalCenter: parent.verticalCenter
                kind: "gold"
                text: root.nextLabels[root.step] || I18n.tr("Next")
                onClicked: root.next()
            }
        }

        // the notice lives in the footer band, between Back and the counter, over the
        // progress blade, so it never covers the page
        Item {
            id: noticeHost
            anchors.left: backPlaque.right
            anchors.right: forwardRow.left
            anchors.top: parent.top
            anchors.bottom: parent.bottom
            anchors.leftMargin: 16
            anchors.rightMargin: 16
        }
    }

    Component {
        id: noticeComponent

        Placard {
            id: card
            property var undo: null
            autoDismiss: true
            width: Math.max(0, Math.min(LithicTokens.size.placardWidthMax, noticeHost.width))
            height: Math.max(0, Math.min(LithicTokens.size.placardHeight, noticeHost.height - 16))
            x: Math.round((noticeHost.width - card.width) / 2)
            y: Math.round((noticeHost.height - card.height) / 2)
            onActionTriggered: {
                if (card.undo)
                    card.undo();
            }
            onClosed: {
                if (root._notice === card)
                    root._notice = null;
                card.destroy();
            }
        }
    }

    // registration ticks at the window's corners
    Tick { x: 12; y: 12 }
    Tick { x: root.width - width - 12; y: 12; atRight: true }
    Tick { x: 12; y: root.height - height - 12; atBottom: true }
    Tick { x: root.width - width - 12; y: root.height - height - 12; atRight: true; atBottom: true }
}
