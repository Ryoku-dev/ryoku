pragma ComponentBehavior: Bound

import QtQuick
import Lithic
import "../core"
import "../parts"

// chapter 3, 証, optional: check this installer. One press runs the bridge's `verify`: the
// stick is read back against its checksum, its signature checked, the package keyring and
// the release key it carries looked at, the release it holds read out. On the right the four
// checks stand as an instrument, one channel each with a hairline track (the media hash fills
// it by bytes read) and its state; under them the release key's fingerprint set large in
// groups of four, with where to compare it. On the left, the honest scope: this finds read
// errors and checks the keys on the stick, it does not stand in for checking the ISO's
// signature before the stick was written. Skipping is fine; the seal reads Skip until a check
// ran (`used`)
Item {
    id: page

    required property var host
    required property int panelIndex

    property string kanji: "証"
    readonly property string title: T.tr("Check this installer")
    readonly property string lead: T.tr("Read the stick back and check the keys it carries")
    property string nextLabel: ""
    property bool ownsNext: false
    property string art: ""
    // the frame reads it: an optional chapter's seal says Skip until something happened here
    readonly property bool used: page.running || !!(Installer.answers.verify && Installer.answers.verify.ran === true)

    focus: true

    readonly property real u: page.host.unit

    // the checks in the bridge's order, with what each one does
    readonly property var catalogue: [
        { id: "media", label: T.tr("Installer image"),
            what: T.tr("Reads the whole live image back and compares it with the checksum beside it") },
        { id: "signature", label: T.tr("Image signature"),
            what: T.tr("Checks the image's signature against the Ryoku release key on the stick") },
        { id: "keyring", label: T.tr("Package keys"),
            what: T.tr("Checks the package keyring is ready and the release key is the pinned one") },
        { id: "release", label: T.tr("Release"),
            what: T.tr("Reads the release, edition and commit this stick was built from") }
    ]

    // id -> {state, detail, progress}; state: waiting | running | ok | failed | skipped | stopped
    property var status: ({})
    property bool running: false
    property bool ran: false
    property bool cancelled: false
    property string error: ""
    property string fingerprint: ""
    property string verifyUrl: "https://ryoku.dev/download#verify"

    readonly property var groups: page.fingerprint.length > 0
        ? page.fingerprint.trim().split(/\s+/)
        : ["----", "----", "----", "----", "----", "----", "----", "----", "----", "----"]
    readonly property int failedCount: page.countOf("failed")
    readonly property int okCount: page.countOf("ok")

    function countOf(state) {
        let n = 0;
        for (const c of page.catalogue) {
            const s = page.status[c.id];
            if (s && s.state === state)
                n++;
        }
        return n;
    }

    function stateOf(id) {
        const s = page.status[id];
        return s ? s : { state: page.running ? "waiting" : "idle", detail: "", progress: 0 };
    }

    function _put(id, patch) {
        const next = Object.assign({}, page.status);
        next[id] = Object.assign({ state: "waiting", detail: "", progress: 0 }, next[id] || {}, patch);
        page.status = next;
    }

    function run() {
        if (page.running)
            return;
        page.running = true;
        page.ran = true;
        page.cancelled = false;
        page.error = "";
        const fresh = {};
        for (const c of page.catalogue)
            fresh[c.id] = { state: "waiting", detail: "", progress: 0 };
        page.status = fresh;
        Installer.call("verify", {}, (ok, result, error) => {
            page.running = false;
            const r = result || {};
            if (Array.isArray(r.results)) {
                for (const each of r.results) {
                    if (each && each.id)
                        page._put(String(each.id), { state: String(each.state || "failed"),
                            detail: String(each.detail || ""), progress: each.state === "ok" ? 1 : page.stateOf(String(each.id)).progress });
                }
            }
            if (typeof r.fingerprint === "string" && r.fingerprint.length > 0)
                page.fingerprint = r.fingerprint;
            if (typeof r.verifyUrl === "string" && r.verifyUrl.length > 0)
                page.verifyUrl = r.verifyUrl;
            // whatever never reported stopped where it stood
            for (const c of page.catalogue) {
                const s = page.status[c.id];
                if (s && (s.state === "waiting" || s.state === "running"))
                    page._put(c.id, { state: page.cancelled ? "stopped" : "skipped" });
            }
            if (!ok && !page.cancelled)
                page.error = error.length > 0 ? error : T.tr("The checks could not run.");
            // the outcome for Review, and what marks this optional chapter as used
            if (ok) {
                const cancelled = r.cancelled === true || page.cancelled;
                Installer.set("verify", {
                    ran: true,
                    ok: r.ok === true && !cancelled,
                    cancelled: cancelled,
                    results: page.catalogue.map(c => ({ id: c.id, label: c.label,
                        state: String(page.stateOf(c.id).state), detail: String(page.stateOf(c.id).detail || "") })),
                    fingerprint: page.fingerprint
                });
            }
        });
    }

    // a run kept in the answers (a keyboard relaunch comes back here) shows again as it ended
    function _restore() {
        const v = Installer.answers.verify;
        if (!v || v.ran !== true || page.ran)
            return;
        page.ran = true;
        page.cancelled = v.cancelled === true;
        if (typeof v.fingerprint === "string")
            page.fingerprint = v.fingerprint;
        const next = {};
        for (const each of (v.results || []))
            next[String(each.id)] = { state: String(each.state), detail: String(each.detail || ""),
                progress: each.state === "ok" || each.state === "failed" ? 1 : 0 };
        page.status = next;
    }
    Component.onCompleted: page._restore()

    function cancel() {
        if (!page.running)
            return;
        page.cancelled = true;
        Installer.call("verify.cancel", {}, null);
    }

    function enter() {
        head.enter();
        stage.play();
    }

    // reading the whole stick is no work to leave running behind the reader's back
    function leave() {
        page.cancel();
    }

    Connections {
        target: Installer
        function onBridgeEvent(e) {
            if (!e || e.event !== "verify" || !e.id)
                return;
            const patch = { state: String(e.state || "running"), detail: String(e.detail || "") };
            if (typeof e.progress === "number")
                patch.progress = Math.max(0, Math.min(1, e.progress));
            else if (e.state === "ok")
                patch.progress = 1;
            // under lite the running reports (up to one per percent) are drawn four times a
            // second; a verdict is drawn at once
            if (Look.lite && patch.state === "running") {
                const held = Object.assign({}, page._held);
                held[String(e.id)] = patch;
                page._held = held;
                if (!flushHeld.running)
                    flushHeld.start();
                return;
            }
            if (page._held[String(e.id)]) {
                const held = Object.assign({}, page._held);
                delete held[String(e.id)];
                page._held = held;
            }
            page._put(String(e.id), patch);
        }
    }

    property var _held: ({})
    Timer {
        id: flushHeld
        interval: 250
        onTriggered: {
            const held = page._held;
            page._held = {};
            for (const id in held)
                page._put(id, held[id]);
        }
    }

    Keys.onPressed: event => {
        event.accepted = false;
        if (!page.host.current)
            return;
        if (event.key === Qt.Key_Space) {
            if (page.running)
                page.cancel();
            else
                page.run();
            event.accepted = true;
        }
    }

    ChapterHead {
        id: head
        x: page.host.col(1)
        y: page.host.safeTop
        width: page.host.span(1, 5)
        number: page.panelIndex + 1
        kanji: page.kanji
        title: page.title
        lead: page.lead
        unit: page.u
    }

    // ───────────── the left: what this is, and the press ─────────────

    Column {
        id: left
        x: page.host.col(1)
        y: head.y + head.height + Math.round(40 * page.u)
        width: page.host.span(1, 4)
        spacing: Math.round(14 * page.u)

        Label {
            width: left.width
            text: T.tr("This finds read errors on the stick and checks the keys it carries.")
            typeRole: "body"
            inkRole: "fg"
            font.pixelSize: Math.round(13 * page.u)
            lineHeight: Math.round(20 * page.u)
            wrapMode: Text.Wrap
            elide: Text.ElideNone
        }
        Label {
            width: left.width
            text: T.tr("A stick can only vouch for itself. It does not replace checking the ISO's signature on another computer before you wrote it: compare the fingerprint here with the one at the address under it.")
            typeRole: "body"
            inkRole: "fg2"
            font.pixelSize: Math.round(13 * page.u)
            lineHeight: Math.round(20 * page.u)
            wrapMode: Text.Wrap
            elide: Text.ElideNone
        }

        Item {
            width: left.width
            height: Math.round(10 * page.u)
        }

        Row {
            spacing: Math.round(18 * page.u)

            Press {
                id: start
                unit: page.u
                text: page.running ? T.tr("Checking") : page.ran ? T.tr("Check again") : T.tr("Run the checks")
                busy: page.running
                enabled: !page.running
                onActivated: page.run()
            }
            TextLink {
                anchors.verticalCenter: start.verticalCenter
                visible: page.running
                enabled: !page.cancelled
                text: page.cancelled ? T.tr("Stopping") : T.tr("Cancel")
                unit: page.u
                onActivated: page.cancel()
            }
        }

        // the outcome, once there is one
        Label {
            width: left.width
            visible: text.length > 0
            text: page.error.length > 0 ? page.error
                : page.running || !page.ran ? ""
                : page.cancelled ? T.tr("Stopped. Nothing was changed.")
                : page.failedCount > 0 ? (page.failedCount === 1 ? T.tr("One check failed. Write the stick again from a download you verified, then start over.")
                    : T.tr("Some checks failed. Write the stick again from a download you verified, then start over."))
                : page.countOf("skipped") > 0 ? T.tr("Nothing failed, but not every check could run here. Each one says why.")
                : T.tr("All four checks passed.")
            typeRole: "body"
            ink: page.error.length > 0 || page.failedCount > 0 ? Lithic.jasper : Lithic.fg2
            font.pixelSize: Math.round(13 * page.u)
            lineHeight: Math.round(20 * page.u)
            wrapMode: Text.Wrap
            elide: Text.ElideNone
        }
    }

    // ───────────── the right: the instrument ─────────────

    Item {
        id: stage
        x: page.host.col(6)
        y: page.host.safeTop
        width: page.host.span(6, 12)
        height: Math.max(0, page.host.safeBottom - page.host.safeTop)

        property real _in: 1

        function play() {
            if (Lithic.reduceMotion) {
                stage._in = 1;
                return;
            }
            stage._in = 0;
            stageIn.restart();
        }

        NumberAnimation {
            id: stageIn
            target: stage
            property: "_in"
            from: 0
            to: 1
            duration: 900
            easing.type: Easing.Linear
        }

        Column {
            id: channels
            width: stage.width
            spacing: 0

            Repeater {
                model: page.catalogue

                Item {
                    id: channel
                    required property int index
                    required property var modelData
                    readonly property var st: page.stateOf(String(channel.modelData.id))
                    readonly property string state: String(channel.st.state)
                    readonly property real progress: Number(channel.st.progress || 0)
                    readonly property bool isMedia: channel.modelData.id === "media"
                    readonly property color tone: channel.state === "failed" ? Lithic.jasper
                        : channel.state === "ok" ? Lithic.sel
                        : channel.state === "running" ? Lithic.sel : Lithic.fg3
                    // its own beat in the staged entrance
                    readonly property real shown: Math.max(0, Math.min(1, (stage._in - channel.index * 0.12) / 0.5))

                    width: channels.width
                    // the four channels share the room above the key, never tighter than 104u
                    height: Math.round(Math.max(104 * page.u, Math.min(168 * page.u,
                        (stage.height - keyBlock.height - 64 * page.u) / page.catalogue.length)))
                    opacity: channel.shown
                    transform: Translate { y: Math.round((1 - channel.shown) * 12 * page.u) }

                    // the channel's head line: number, name, state
                    Label {
                        id: number
                        y: Math.round(6 * page.u)
                        text: "0" + (channel.index + 1)
                        typeRole: "mono"
                        numeric: true
                        inkRole: "fg3"
                        font.pixelSize: Math.max(7, Math.round(10 * page.u))
                        elide: Text.ElideNone
                    }
                    Label {
                        id: name
                        x: Math.round(40 * page.u)
                        anchors.baseline: number.baseline
                        text: String(channel.modelData.label)
                        typeRole: "title"
                        ink: channel.state === "failed" ? Lithic.jasper : Lithic.fg
                        font.pixelSize: Math.round(22 * page.u)
                        font.weight: Font.Medium
                        elide: Text.ElideNone
                    }
                    Row {
                        anchors.right: parent.right
                        anchors.verticalCenter: name.verticalCenter
                        spacing: Math.round(10 * page.u)

                        Label {
                            anchors.verticalCenter: parent.verticalCenter
                            text: {
                                switch (channel.state) {
                                case "running":
                                    return channel.progress > 0
                                        ? T.tr("Reading") + "  " + Math.floor(channel.progress * 100) + "%" : T.tr("Running");
                                case "ok": return T.tr("Passed");
                                case "failed": return T.tr("Failed");
                                case "skipped": return T.tr("Skipped");
                                case "stopped": return T.tr("Stopped");
                                case "waiting": return T.tr("Waiting");
                                default: return T.tr("Not run");
                                }
                            }
                            typeRole: "mono"
                            numeric: true
                            ink: channel.tone
                            font.pixelSize: Math.max(7, Math.round(10 * page.u))
                            font.letterSpacing: Math.round(12 * page.u) / 10
                            font.capitalization: Font.AllUppercase
                            elide: Text.ElideNone
                        }
                        // the state's dot: ring while waiting, filled once it has a verdict
                        Rectangle {
                            anchors.verticalCenter: parent.verticalCenter
                            width: Math.round(10 * page.u)
                            height: width
                            radius: width / 2
                            color: channel.state === "ok" || channel.state === "failed" ? channel.tone : "transparent"
                            border.width: 1
                            border.color: channel.tone
                            opacity: channel.state === "running" ? beat.value : 1

                            QtObject {
                                id: beat
                                property real value: 1
                            }
                            SequentialAnimation {
                                running: channel.state === "running" && !Lithic.reduceMotion && !Look.lite
                                loops: Animation.Infinite
                                onRunningChanged: if (!running) beat.value = 1
                                NumberAnimation { target: beat; property: "value"; to: 0.25; duration: 420; easing.type: Easing.InOutSine }
                                NumberAnimation { target: beat; property: "value"; to: 1; duration: 420; easing.type: Easing.InOutSine }
                            }
                        }
                    }

                    // the track: a hairline, its fill riding on it, ticks every tenth for the media
                    Item {
                        id: track
                        x: name.x
                        y: Math.round(52 * page.u)
                        width: channel.width - x
                        height: Math.round(8 * page.u)

                        Rectangle {
                            y: 0
                            width: track.width
                            height: 1
                            color: channel.state === "skipped" || channel.state === "stopped" ? Lithic.alpha(Lithic.vein, 0.5) : Lithic.vein
                        }
                        Repeater {
                            model: channel.isMedia ? 11 : 0

                            Rectangle {
                                required property int index
                                x: Math.round(index * (track.width - 1) / 10)
                                y: 1
                                width: 1
                                height: Math.round((index % 5 === 0 ? 6 : 3) * page.u)
                                color: Lithic.fg3
                                opacity: 0.6
                            }
                        }
                        // the fill: bytes read for the media, the whole track for a verdict
                        Rectangle {
                            y: -1
                            height: 2
                            width: {
                                if (channel.state === "ok" || channel.state === "failed")
                                    return track.width;
                                if (channel.state === "running" || channel.state === "stopped")
                                    return Math.round(track.width * channel.progress);
                                return 0;
                            }
                            color: channel.tone
                            // under lite the fill steps with each report instead of easing between
                            // them: a frame per report, not sixty a second
                            Behavior on width {
                                enabled: !Look.lite
                                NumberAnimation { duration: Lithic.duration(240); easing.type: Easing.OutCubic }
                            }
                        }
                        // a check with no measure of its own: a short segment sweeping while it runs
                        Rectangle {
                            id: sweep
                            visible: channel.state === "running" && !(channel.progress > 0)
                            y: -1
                            width: Math.round(track.width * 0.16)
                            height: 2
                            color: Lithic.sel
                            property real t: 0
                            x: Math.round((track.width - width) * sweep.t)
                            SequentialAnimation on t {
                                running: sweep.visible && !Lithic.reduceMotion && !Look.lite
                                loops: Animation.Infinite
                                NumberAnimation { from: 0; to: 1; duration: 900; easing.type: Easing.InOutSine }
                                NumberAnimation { from: 1; to: 0; duration: 900; easing.type: Easing.InOutSine }
                            }
                        }
                    }

                    // the detail: what it found, or what it does before it ran
                    Label {
                        x: name.x
                        y: track.y + Math.round(18 * page.u)
                        width: channel.width - x
                        text: String(channel.st.detail || "").length > 0 ? String(channel.st.detail) : String(channel.modelData.what)
                        typeRole: String(channel.st.detail || "").length > 0 ? "mono" : "body"
                        ink: channel.state === "failed" ? Lithic.jasper : String(channel.st.detail || "").length > 0 ? Lithic.fg2 : Lithic.fg3
                        font.pixelSize: Math.round((String(channel.st.detail || "").length > 0 ? 11 : 13) * page.u)
                        maximumLineCount: 2
                        wrapMode: Text.Wrap
                    }
                }
            }
        }

        // the release key, set to be read aloud against another screen
        Item {
            id: keyBlock
            y: stage.height - height
            width: stage.width
            height: keyTag.height + Math.round(14 * page.u) + keyGrid.height + Math.round(18 * page.u) + compare.height
            opacity: Math.max(0, Math.min(1, (stage._in - 0.5) / 0.5))

            Rectangle {
                y: -Math.round(22 * page.u)
                width: keyBlock.width
                height: 1
                color: Lithic.vein
            }

            Label {
                id: keyTag
                text: T.tr("Release key fingerprint").toUpperCase()
                typeRole: "mono"
                inkRole: "fg3"
                font.pixelSize: Math.max(7, Math.round(9 * page.u))
                font.letterSpacing: Math.round(12 * page.u) / 10
                elide: Text.ElideNone
            }

            Grid {
                id: keyGrid
                y: keyTag.height + Math.round(14 * page.u)
                columns: 5
                columnSpacing: Math.round(26 * page.u)
                rowSpacing: Math.round(6 * page.u)

                Repeater {
                    model: page.groups

                    Text {
                        required property string modelData
                        text: modelData
                        color: page.fingerprint.length > 0 ? Lithic.fg : Lithic.fg3
                        font.family: Lithic.font.mono
                        font.pixelSize: Math.round(32 * page.u)
                        font.weight: Font.Medium
                        font.letterSpacing: Math.round(2 * page.u)
                        renderType: Text.QtRendering
                    }
                }
            }

            Row {
                id: compare
                y: keyGrid.y + keyGrid.height + Math.round(18 * page.u)
                spacing: Math.round(12 * page.u)

                Label {
                    anchors.verticalCenter: parent.verticalCenter
                    text: page.fingerprint.length > 0 ? T.tr("Compare it with the one at") : T.tr("Run the checks to read the key on this stick")
                    typeRole: "body"
                    inkRole: "fg2"
                    font.pixelSize: Math.round(13 * page.u)
                    elide: Text.ElideNone
                }
                Label {
                    anchors.verticalCenter: parent.verticalCenter
                    visible: page.fingerprint.length > 0
                    text: page.verifyUrl.replace(/^https?:\/\//, "")
                    typeRole: "mono"
                    ink: Lithic.sel
                    font.pixelSize: Math.round(13 * page.u)
                    elide: Text.ElideNone
                }
            }
        }
    }

    // a compact press: a 34u hairline cut frame in the accent, its words in the middle; a
    // click, Space or Return activates it. While busy a dot runs along its foot
    component Press: Item {
        id: press

        property string text: ""
        property real unit: 1
        property bool busy: false

        signal activated()

        implicitWidth: Math.max(Math.round(180 * press.unit), pressLabel.implicitWidth + Math.round(48 * press.unit))
        implicitHeight: Math.round(34 * press.unit)
        activeFocusOnTab: true

        Keys.onPressed: event => {
            if (event.key === Qt.Key_Space || event.key === Qt.Key_Return || event.key === Qt.Key_Enter) {
                event.accepted = true;
                if (press.enabled)
                    press.activated();
            } else {
                event.accepted = false;
            }
        }

        Magnet {
            id: pressHover
            label: press.text
            labelSide: "none"
            enabled: press.enabled
        }
        TapHandler {
            enabled: press.enabled
            onTapped: press.activated()
        }

        CutRect {
            anchors.fill: parent
            cut: Lithic.cut.small
            strokeWidth: 1
            strokeColor: press.enabled ? Lithic.sel : Lithic.alpha(Lithic.sel, 0.5)
            fill: pressHover.hovered && press.enabled ? Lithic.alpha(Lithic.sel, 0.12) : "transparent"
            Behavior on fill { ColorAnimation { duration: Lithic.duration(160) } }
        }
        Label {
            id: pressLabel
            anchors.centerIn: parent
            text: press.text
            typeRole: "label"
            ink: press.enabled ? Lithic.fg : Lithic.fg2
            font.pixelSize: Math.round(13 * press.unit)
            font.weight: Font.Medium
            elide: Text.ElideNone
        }
        Rectangle {
            id: runner
            visible: press.busy
            y: press.height - 3
            width: Math.round(18 * press.unit)
            height: 1
            color: Lithic.sel
            property real t: 0
            x: Math.round((press.width - width) * runner.t)
            SequentialAnimation on t {
                running: runner.visible && !Lithic.reduceMotion && !Look.lite
                loops: Animation.Infinite
                NumberAnimation { from: 0; to: 1; duration: 760; easing.type: Easing.InOutSine }
                NumberAnimation { from: 1; to: 0; duration: 760; easing.type: Easing.InOutSine }
            }
        }
    }
}
