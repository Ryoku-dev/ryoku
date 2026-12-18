pragma ComponentBehavior: Bound

import QtQuick
import QtQuick.Shapes
import Lithic
import "../core"
import "../parts"

// chapter 5, 機: the machine. On the right a survey drawing of a board: the processor
// socket with its maker set as type, the memory slots, a graphics chip per GPU (vendor marks
// drawn as type, never logos), the firmware chip and the Secure Boot lock, traced together
// in hairlines. On entering, a scan line runs down the board and lights each part the
// installer found. On the left, under the chapter head, what would stop the install
// (legacy BIOS, Secure Boot) or needs care (BitLocker) said here rather than at Review,
// then the hardware profile (drivers and packages) and, on a machine with two graphics
// chips, how they share the work. A profile under the pointer lights the parts it serves
Item {
    id: page

    required property var host
    required property int panelIndex

    property string kanji: "機"
    readonly property string title: T.tr("Hardware")
    readonly property string lead: T.tr("Drivers and settings for this machine")
    property string nextLabel: ""
    property bool ownsNext: false
    property string art: ""

    focus: true

    readonly property real u: page.host.unit
    readonly property var facts: Installer.facts || ({})
    readonly property var hw: page.facts.hardware && typeof page.facts.hardware === "object" ? page.facts.hardware : ({})
    readonly property bool known: page.facts.hardware !== undefined && page.facts.hardware !== null

    readonly property string cpu: String(page.hw.cpu || "")
    readonly property string cpuVendor: /\bAMD\b/i.test(page.cpu) ? "amd" : /\bintel\b/i.test(page.cpu) ? "intel" : "other"
    readonly property var gpus: Array.isArray(page.hw.gpus) ? page.hw.gpus : []
    readonly property real ramGiB: typeof page.hw.ramBytes === "number" && page.hw.ramBytes > 0
        ? page.hw.ramBytes / 1073741824 : 0
    readonly property string firmware: String(page.hw.firmware || page.facts.firmware || "")
    readonly property bool secureBoot: page.hw.secureBoot === true || page.facts.secureBoot === true
    readonly property bool vm: page.hw.vm === true || String(page.facts.profileGuess || "") === "vm"
    readonly property bool bitlocker: page.hw.bitlocker === true
    readonly property bool voidEdition: String(page.facts.variant || "") === "void"
    // the NixOS offline image's prebuilt system boots in UEFI mode only
    readonly property bool biosBlocks: page.firmware === "bios" && !page.voidEdition
        && (!Installer.nixos || page.facts.offline === true)

    readonly property var gpuModes: Array.isArray(page.facts.gpuModes) ? page.facts.gpuModes : []
    readonly property bool hybrid: page.gpuModes.length > 0
    readonly property string gpuChosen: String(Installer.answers.gpu || "")
    readonly property int gpuIndex: page.indexOf(page.gpuModes, page.gpuChosen)

    // the TUI's profiles, from the facts once the bridge sends them; the same four ids until
    // then, so the picker is never empty
    readonly property var profiles: {
        if (Installer.nixos)
            return [];
        const given = Array.isArray(page.facts.profiles) && page.facts.profiles.length > 0 ? page.facts.profiles : null;
        const ids = given ? given.map(p => String(p.id)) : ["amd-nvidia", "amd", "intel", "vm"];
        return ids.map((id, i) => ({
            id: id,
            label: page.profileName(id, given ? String(given[i].label || id) : id),
            detail: page.profileDetail(id) || (given && given[i].detail ? String(given[i].detail) : "")
        }));
    }
    readonly property string guess: String(page.facts.profileGuess || "")
    readonly property string profile: String(Installer.answers.profile || "")
    // the profile under the pointer, or the chosen one: the board lights the parts it serves
    property string hoverProfile: ""
    readonly property string shownProfile: page.hoverProfile.length > 0 ? page.hoverProfile : page.profile

    // 0..1: the scan line running down the board on entering
    property real scan: 0

    readonly property var warnings: {
        const out = [];
        if (page.biosBlocks)
            out.push({ tone: "jasper", tag: T.tr("Blocks the install"),
                text: T.tr("This machine started in legacy BIOS mode. Ryoku installs in UEFI mode only: turn on UEFI boot in the firmware settings, then start the installer again.") });
        if (page.secureBoot)
            out.push({ tone: "jasper", tag: T.tr("Blocks the install"),
                text: T.tr("Secure Boot is on. Ryoku's bootloader is not signed yet: turn Secure Boot off in the firmware settings, then start the installer again.") });
        if (page.bitlocker)
            out.push({ tone: "gold", tag: T.tr("Take care"),
                text: T.tr("A disk here is locked with BitLocker. Keep its recovery key at hand before installing beside Windows: Windows may ask for it afterwards.") });
        return out;
    }

    function indexOf(list, id) {
        for (let i = 0; i < list.length; i++) {
            if (String(list[i].id) === id)
                return i;
        }
        return -1;
    }

    function profileName(id, fallback) {
        switch (id) {
        case "amd-nvidia": return T.tr("NVIDIA graphics");
        case "amd": return T.tr("AMD");
        case "intel": return T.tr("Intel");
        case "vm": return T.tr("Virtual machine");
        default: return fallback;
        }
    }

    function profileDetail(id) {
        switch (id) {
        case "amd-nvidia": return T.tr("An NVIDIA card, with an AMD or Intel processor");
        case "amd": return T.tr("AMD processor and graphics");
        case "intel": return T.tr("Intel processor and graphics");
        case "vm": return T.tr("Guest drivers for a virtual machine");
        default: return "";
        }
    }

    // which parts a profile serves: the processor, the graphics of its vendor, the board
    function serves(profileId, part) {
        if (profileId === "vm")
            return part === "board";
        if (part === "cpu")
            return profileId.length > 0;
        if (part.startsWith("gpu:")) {
            const vendor = part.slice(4);
            return profileId === "amd-nvidia" ? vendor === "nvidia" : vendor === profileId;
        }
        return false;
    }

    function _ensure() {
        const modes = page.gpuModes;
        if (modes.length > 0 && page.indexOf(modes, String(Installer.answers.gpu || "")) < 0)
            Installer.set("gpu", String(modes[0].id));
        if (!Installer.answers.profile && page.guess.length > 0)
            Installer.set("profile", page.guess);
    }
    onGpuModesChanged: Qt.callLater(page._ensure)
    onGuessChanged: Qt.callLater(page._ensure)
    function syncGate() {
        page.host.blockNext = page.biosBlocks || page.secureBoot;
        page.host.nextHint = page.host.blockNext ? page.warnings[0].text : "";
    }
    onWarningsChanged: page.syncGate()
    Component.onCompleted: {
        page._ensure();
        page.syncGate();
    }

    function enter() {
        page._ensure();
        head.enter();
        if (Lithic.reduceMotion || Look.lite) {
            page.scan = 1;
            return;
        }
        if (page.scan < 1) {
            page.scan = 0;
            scanRun.restart();
        }
    }

    function leave() {
    }

    function choose(id) {
        if (id && id !== page.profile)
            Installer.set("profile", id);
    }

    function step(by) {
        const n = page.profiles.length;
        if (n === 0)
            return;
        const from = Math.max(0, page.indexOf(page.profiles, page.profile));
        page.choose(String(page.profiles[Math.max(0, Math.min(n - 1, from + by))].id));
    }

    Keys.onPressed: event => {
        event.accepted = false;
        if (!page.host.current)
            return;
        if (event.key === Qt.Key_Up || event.key === Qt.Key_Down) {
            page.step(event.key === Qt.Key_Up ? -1 : 1);
            event.accepted = true;
        }
    }

    SequentialAnimation {
        id: scanRun
        PauseAnimation { duration: 260 }
        NumberAnimation {
            target: page
            property: "scan"
            from: 0
            to: 1
            duration: 1100
            easing.type: Easing.BezierSpline
            easing.bezierCurve: [0.65, 0, 0.35, 1, 1, 1]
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

    // ───────────── the left: what stops it, the profile, the graphics ─────────────

    Column {
        id: left
        x: page.host.col(1)
        y: head.y + head.height + Math.round(40 * page.u)
        width: page.host.span(1, 5)
        spacing: Math.round(28 * page.u)

        // what would stop the install or needs care, each one framed by its tone
        Column {
            width: left.width
            visible: page.warnings.length > 0
            spacing: Math.round(10 * page.u)

            Repeater {
                model: page.warnings

                Item {
                    id: warn
                    required property var modelData
                    readonly property color tone: warn.modelData.tone === "jasper" ? Lithic.jasper : Lithic.gold
                    width: left.width
                    height: warnText.y + warnText.height + Math.round(12 * page.u)

                    CutRect {
                        anchors.fill: parent
                        cut: Math.round(6 * page.u)
                        fill: Lithic.alpha(warn.tone, 0.06)
                        strokeWidth: 1
                        strokeColor: Lithic.alpha(warn.tone, 0.6)
                    }
                    Label {
                        id: warnTag
                        x: Math.round(14 * page.u)
                        y: Math.round(10 * page.u)
                        text: String(warn.modelData.tag).toUpperCase()
                        typeRole: "mono"
                        ink: warn.tone
                        font.pixelSize: Math.max(7, Math.round(9 * page.u))
                        font.letterSpacing: Math.round(12 * page.u) / 10
                        elide: Text.ElideNone
                    }
                    Label {
                        id: warnText
                        x: warnTag.x
                        y: warnTag.y + warnTag.height + Math.round(4 * page.u)
                        width: warn.width - x * 2
                        text: String(warn.modelData.text)
                        typeRole: "body"
                        inkRole: "fg"
                        font.pixelSize: Math.round(13 * page.u)
                        lineHeight: Math.round(19 * page.u)
                        wrapMode: Text.Wrap
                        elide: Text.ElideNone
                    }
                }
            }
        }

        // the hardware profile: which drivers and packages go in
        Column {
            width: left.width
            spacing: 0

            Item {
                width: left.width
                height: Math.round(30 * page.u)

                Label {
                    id: profileHeading
                    anchors.verticalCenter: parent.verticalCenter
                    text: Installer.nixos ? T.tr("NixOS detects drivers automatically") : T.tr("Hardware profile")
                    typeRole: "label"
                    inkRole: "fg3"
                    font.pixelSize: Math.round(12 * page.u)
                    elide: Text.ElideNone
                }
                Rectangle {
                    x: profileHeading.width + Math.round(12 * page.u)
                    anchors.verticalCenter: parent.verticalCenter
                    width: parent.width - x
                    height: 1
                    color: Lithic.vein
                }
            }

            Repeater {
                model: page.profiles

                Item {
                    id: row
                    required property var modelData
                    readonly property string pid: String(row.modelData.id)
                    readonly property bool chosen: row.pid === page.profile
                    readonly property bool hot: hover.hovered

                    width: left.width
                    height: Math.round(34 * page.u)

                    Magnet {
                        id: hover
                        label: String(row.modelData.label)
                        onHoveredChanged: {
                            if (hover.hovered)
                                page.hoverProfile = row.pid;
                            else if (page.hoverProfile === row.pid)
                                page.hoverProfile = "";
                        }
                    }
                    TapHandler {
                        onTapped: {
                            page.choose(row.pid);
                            page.forceActiveFocus();
                        }
                    }

                    Rectangle {
                        anchors.fill: parent
                        color: Lithic.alpha(Lithic.fg, row.hot ? 0.04 : 0)
                        Behavior on color { ColorAnimation { duration: Lithic.duration(160) } }
                    }

                    // the dot indicator
                    Rectangle {
                        x: Math.round(4 * page.u)
                        anchors.verticalCenter: parent.verticalCenter
                        width: Math.round(10 * page.u)
                        height: width
                        radius: width / 2
                        color: row.chosen ? Lithic.sel : "transparent"
                        border.width: 1
                        border.color: row.chosen ? Lithic.sel : Lithic.fg3
                    }

                    Label {
                        id: rowLabel
                        x: Math.round(26 * page.u)
                        anchors.verticalCenter: parent.verticalCenter
                        text: String(row.modelData.label)
                        typeRole: "body"
                        ink: row.chosen ? Lithic.fg : Lithic.fg2
                        font.pixelSize: Math.round(13 * page.u)
                        font.weight: row.chosen ? Font.Medium : Font.Normal
                        elide: Text.ElideNone
                    }
                    Label {
                        x: rowLabel.x + rowLabel.width + Math.round(14 * page.u)
                        width: Math.max(0, (guessTag.visible ? guessTag.x - Math.round(12 * page.u) : row.width) - x)
                        anchors.verticalCenter: parent.verticalCenter
                        text: String(row.modelData.detail)
                        typeRole: "body"
                        inkRole: "fg3"
                        font.pixelSize: Math.round(13 * page.u)
                    }
                    Label {
                        id: guessTag
                        visible: row.pid === page.guess
                        anchors.right: parent.right
                        anchors.verticalCenter: parent.verticalCenter
                        text: T.tr("Detected").toUpperCase()
                        typeRole: "mono"
                        ink: Lithic.sel
                        font.pixelSize: Math.max(7, Math.round(9 * page.u))
                        font.letterSpacing: Math.round(12 * page.u) / 10
                        elide: Text.ElideNone
                    }
                    Rectangle {
                        y: row.height - 1
                        width: row.width
                        height: 1
                        color: Lithic.alpha(Lithic.vein, 0.6)
                    }
                }
            }
        }

        // the graphics mode: only on a machine with two graphics chips
        Column {
            width: left.width
            visible: page.hybrid
            spacing: Math.round(10 * page.u)

            Item {
                width: left.width
                height: Math.round(30 * page.u)

                Label {
                    id: gpuHeading
                    anchors.verticalCenter: parent.verticalCenter
                    text: T.tr("Graphics")
                    typeRole: "label"
                    inkRole: "fg3"
                    font.pixelSize: Math.round(12 * page.u)
                    elide: Text.ElideNone
                }
                Rectangle {
                    x: gpuHeading.width + Math.round(12 * page.u)
                    anchors.verticalCenter: parent.verticalCenter
                    width: parent.width - x
                    height: 1
                    color: Lithic.vein
                }
            }

            Segmented {
                id: gpuSeg
                width: left.width
                height: Math.round(34 * page.u)
                model: page.gpuModes
                currentIndex: Math.max(0, page.gpuIndex)
                accessibleName: T.tr("Graphics")
                onActivated: index => Installer.set("gpu", String(page.gpuModes[index].id))

                Magnet {
                    label: T.tr("Graphics")
                    labelSide: "none"
                }
            }

            Label {
                width: left.width
                text: page.gpuIndex >= 0 ? String(page.gpuModes[page.gpuIndex].detail || "") : ""
                typeRole: "body"
                inkRole: "fg3"
                font.pixelSize: Math.round(13 * page.u)
                lineHeight: Math.round(18 * page.u)
                wrapMode: Text.Wrap
            }
        }
    }

    // ───────────── the right: the board ─────────────

    Item {
        id: board
        x: page.host.col(6)
        y: page.host.safeTop + Math.round(8 * page.u)
        width: page.host.span(6, 12)
        height: Math.max(0, page.host.safeBottom - y - Math.round(8 * page.u))

        readonly property real bw: board.width
        readonly property real bh: board.height
        // the pointer in board coordinates, for the parts to light under it (art reads
        // Pointer, it owns no hover)
        readonly property point pointer: {
            void Pointer.x;
            void Pointer.y;
            return Pointer.inside ? board.mapFromItem(null, Pointer.x, Pointer.y) : Qt.point(-1e4, -1e4);
        }
        readonly property bool hot: page.serves(page.shownProfile, "board") && page.hoverProfile.length > 0

        // the outline: a cut board edge, dashed for a virtual machine
        Shape {
            anchors.fill: parent
            preferredRendererType: Shape.CurveRenderer
            ShapePath {
                readonly property real c: Math.round(18 * page.u)
                readonly property real w: board.bw - 0.5
                readonly property real h: board.bh - 0.5
                strokeWidth: 1
                strokeColor: board.hot ? Lithic.sel : page.vm ? Lithic.fg3 : Lithic.alpha(Lithic.fg2, 0.8)
                fillColor: "transparent"
                strokeStyle: page.vm ? ShapePath.DashLine : ShapePath.SolidLine
                dashPattern: [4, 4]
                joinStyle: ShapePath.MiterJoin
                startX: 0.5 + c
                startY: 0.5
                PathLine { x: board.bw - 0.5 - 18 * page.u; y: 0.5 }
                PathLine { x: board.bw - 0.5; y: 0.5 + 18 * page.u }
                PathLine { x: board.bw - 0.5; y: board.bh - 0.5 }
                PathLine { x: 0.5; y: board.bh - 0.5 }
                PathLine { x: 0.5; y: 0.5 + 18 * page.u }
                PathLine { x: 0.5 + 18 * page.u; y: 0.5 }
            }
        }

        // mounting holes
        Repeater {
            model: [Qt.point(0.04, 0.035), Qt.point(0.96, 0.035), Qt.point(0.04, 0.965), Qt.point(0.96, 0.965)]

            Rectangle {
                required property point modelData
                readonly property real d: Math.round(12 * page.u)
                x: Math.round(modelData.x * board.bw - d / 2)
                y: Math.round(modelData.y * board.bh - d / 2)
                width: d
                height: d
                radius: d / 2
                color: "transparent"
                border.width: 1
                border.color: Lithic.alpha(Lithic.fg3, 0.6)
            }
        }

        // the traces: processor to memory, to the firmware and to each graphics chip
        Shape {
            anchors.fill: parent
            preferredRendererType: Shape.CurveRenderer
            opacity: page.scan > 0.2 ? 1 : 0
            Behavior on opacity { NumberAnimation { duration: Lithic.duration(300) } }

            ShapePath {
                strokeWidth: 1
                strokeColor: Lithic.alpha(Lithic.fg3, 0.55)
                fillColor: "transparent"
                joinStyle: ShapePath.MiterJoin
                PathPolyline {
                    path: [Qt.point(Math.round(cpuPart.x + cpuPart.width) + 0.5, Math.round(cpuPart.y + cpuPart.height * 0.3) + 0.5),
                        Qt.point(Math.round(ramPart.x) + 0.5, Math.round(cpuPart.y + cpuPart.height * 0.3) + 0.5)]
                }
            }
            // to the Secure Boot lock and the firmware: down out of the socket's foot, along
            // under the memory, up the gutter, into each chip; it never crosses another trace
            ShapePath {
                id: fwTrace
                readonly property real xs: Math.round(cpuPart.x + cpuPart.width * 0.88) + 0.5
                readonly property real yb: Math.round(cpuPart.y + cpuPart.height + 0.028 * board.bh) + 0.5
                readonly property real xg: Math.round((ramPart.x + ramPart.width + fwPart.x) / 2) + 0.5
                readonly property real ySb: Math.round(sbPart.y + sbPart.height / 2) + 0.5
                readonly property real yFw: Math.round(fwPart.y + fwPart.height / 2) + 0.5
                strokeWidth: 1
                strokeColor: Lithic.alpha(Lithic.fg3, 0.55)
                fillColor: "transparent"
                joinStyle: ShapePath.MiterJoin
                PathPolyline {
                    path: [Qt.point(fwTrace.xs, Math.round(cpuPart.y + cpuPart.height) + 0.5), Qt.point(fwTrace.xs, fwTrace.yb),
                        Qt.point(fwTrace.xg, fwTrace.yb), Qt.point(fwTrace.xg, fwTrace.ySb),
                        Qt.point(Math.round(sbPart.x) + 0.5, fwTrace.ySb)]
                }
            }
            ShapePath {
                strokeWidth: 1
                strokeColor: Lithic.alpha(Lithic.fg3, 0.55)
                fillColor: "transparent"
                joinStyle: ShapePath.MiterJoin
                PathPolyline {
                    path: [Qt.point(fwTrace.xg, fwTrace.ySb), Qt.point(fwTrace.xg, fwTrace.yFw),
                        Qt.point(Math.round(fwPart.x) + 0.5, fwTrace.yFw)]
                }
            }
        }

        Repeater {
            id: gpuTraces
            model: gpuChips.count

            Shape {
                id: trace
                required property int index
                readonly property Item chip: gpuChips.itemAt(trace.index)
                anchors.fill: parent
                preferredRendererType: Shape.CurveRenderer
                opacity: page.scan > 0.5 ? 1 : 0
                Behavior on opacity { NumberAnimation { duration: Lithic.duration(300) } }
                ShapePath {
                    strokeWidth: 1
                    strokeColor: trace.chip && trace.chip.hot ? Lithic.sel : Lithic.alpha(Lithic.fg3, 0.55)
                    fillColor: "transparent"
                    joinStyle: ShapePath.MiterJoin
                    PathPolyline {
                        path: {
                            const c = trace.chip;
                            if (!c)
                                return [];
                            const sx = Math.round(cpuPart.x + cpuPart.width * (0.3 + 0.4 * (trace.index + 1) / (gpuChips.count + 1))) + 0.5;
                            const sy = Math.round(cpuPart.y + cpuPart.height) + 0.5;
                            const ex = Math.round(gpuZone.x + c.x + c.width / 2) + 0.5;
                            const ey = Math.round(gpuZone.y + c.y) + 0.5;
                            // each later chip turns a step higher, so its drop never cuts the
                            // earlier chip's run
                            const my = Math.round((sy + ey) / 2 + 4 * page.u - trace.index * 10 * page.u) + 0.5;
                            return [Qt.point(sx, sy), Qt.point(sx, my), Qt.point(ex, my), Qt.point(ex, ey)];
                        }
                    }
                }
            }
        }

        // ── the processor socket ──
        Part {
            pageItem: page
            boardItem: board
            id: cpuPart
            x: Math.round(0.08 * board.bw)
            y: Math.round(0.07 * board.bh)
            width: Math.round(Math.min(0.34 * board.bw, 0.36 * board.bh))
            height: width
            partId: "cpu"
            tag: T.tr("Processor").toUpperCase()
            at: 0.12
            found: page.cpu.length > 0
            vendor: page.cpuVendor
            name: page.cpu.length > 0 ? page.cpu : page.known ? T.tr("Not reported") : T.tr("Reading")
            pins: true
        }

        // ── the memory slots ──
        Item {
            id: ramPart
            readonly property bool lit: page.scan >= 0.14 && page.ramGiB > 0
            readonly property bool hot: {
                const p = board.pointer;
                return p.x >= ramPart.x && p.x <= ramPart.x + ramPart.width && p.y >= ramPart.y && p.y <= ramPart.y + ramPart.height;
            }
            x: Math.round(0.52 * board.bw)
            y: cpuPart.y
            width: Math.round(0.16 * board.bw)
            height: cpuPart.height

            Label {
                id: ramTag
                text: T.tr("Memory").toUpperCase()
                typeRole: "mono"
                ink: ramPart.lit ? Lithic.fg2 : Lithic.fg3
                font.pixelSize: Math.max(7, Math.round(9 * page.u))
                font.letterSpacing: Math.round(12 * page.u) / 10
                elide: Text.ElideNone
            }

            Repeater {
                model: 4

                Rectangle {
                    required property int index
                    readonly property real slotW: Math.round(Math.max(6, (ramPart.width - 3 * 10 * page.u) / 4))
                    x: Math.round(index * (slotW + 10 * page.u))
                    y: ramTag.height + Math.round(10 * page.u)
                    width: slotW
                    height: ramPart.height - y - Math.round(40 * page.u)
                    color: ramPart.lit ? Lithic.alpha(ramPart.hot ? Lithic.sel : Lithic.fg, ramPart.hot ? 0.16 : 0.06) : "transparent"
                    border.width: 1
                    border.color: ramPart.hot ? Lithic.sel : ramPart.lit ? Lithic.fg2 : Lithic.alpha(Lithic.fg3, 0.6)
                    Behavior on color { ColorAnimation { duration: Lithic.duration(200) } }
                }
            }

            Label {
                anchors.bottom: parent.bottom
                text: page.ramGiB > 0 ? (page.ramGiB >= 10 ? Math.round(page.ramGiB) : page.ramGiB.toFixed(1)) + " GiB" : "-"
                typeRole: "mono"
                numeric: true
                ink: ramPart.lit ? Lithic.fg : Lithic.fg3
                font.pixelSize: Math.round(22 * page.u)
                elide: Text.ElideNone
            }
        }

        // ── the firmware chip and the Secure Boot lock ──
        Part {
            pageItem: page
            boardItem: board
            id: fwPart
            x: Math.round(0.75 * board.bw)
            y: cpuPart.y
            width: Math.round(0.19 * board.bw)
            height: Math.round(cpuPart.height * 0.44)
            partId: "firmware"
            tag: T.tr("Firmware").toUpperCase()
            at: 0.10
            found: page.firmware.length > 0
            alarm: page.biosBlocks
            word: page.firmware.length > 0 ? page.firmware.toUpperCase() : "-"
            name: page.firmware === "bios" ? T.tr("Legacy BIOS") : page.firmware === "uefi" ? T.tr("UEFI boot") : ""
        }
        Part {
            pageItem: page
            boardItem: board
            id: sbPart
            x: fwPart.x
            y: Math.round(cpuPart.y + cpuPart.height - height)
            width: fwPart.width
            height: fwPart.height
            partId: "secureboot"
            tag: T.tr("Secure Boot").toUpperCase()
            at: 0.16
            found: page.known || page.facts.secureBoot !== undefined
            alarm: page.secureBoot
            word: page.secureBoot ? T.tr("On") : T.tr("Off")
            glyph: page.secureBoot ? "lock" : "lock_open"
            name: page.secureBoot ? T.tr("Must be off to install") : T.tr("Ready")
        }

        // ── the graphics chips ──
        Item {
            id: gpuZone
            x: cpuPart.x
            y: Math.round(cpuPart.y + cpuPart.height + 0.12 * board.bh)
            width: Math.round(fwPart.x + fwPart.width - cpuPart.x)
            height: Math.round(Math.min(0.3 * board.bh, board.bh - y - 0.12 * board.bh))

            Label {
                y: -height - Math.round(8 * page.u)
                text: T.tr("Graphics").toUpperCase() + "   " + (page.gpus.length > 0 ? String(page.gpus.length).padStart(2, "0") : "--")
                typeRole: "mono"
                inkRole: "fg3"
                font.pixelSize: Math.max(7, Math.round(9 * page.u))
                font.letterSpacing: Math.round(12 * page.u) / 10
                elide: Text.ElideNone
            }

            Repeater {
                id: gpuChips
                model: page.gpus.length > 0 ? page.gpus : [{ vendor: "", name: "" }]

                Part {
                    pageItem: page
                    boardItem: board
                    required property int index
                    required property var modelData
                    readonly property int n: Math.max(1, gpuChips.count)
                    readonly property real gap: Math.round(24 * page.u)
                    x: Math.round(index * (width + gap))
                    width: Math.round(Math.min(gpuZone.width * 0.5, (gpuZone.width - gap * (n - 1)) / n))
                    height: gpuZone.height
                    partId: "gpu:" + String(modelData.vendor || "")
                    tag: T.tr("Graphics").toUpperCase() + " " + (index + 1)
                    at: 0.55 + index * 0.08
                    found: String(modelData.name || "").length > 0
                    vendor: String(modelData.vendor || "")
                    name: String(modelData.name || "") || (page.known ? T.tr("Not reported") : T.tr("Reading"))
                }
            }
        }

        // the board's own readout along its foot
        Label {
            x: Math.round(0.04 * board.bw + 18 * page.u)
            y: Math.round(board.bh - 0.035 * board.bh - height / 2)
            text: [page.vm ? T.tr("Virtual machine") : T.tr("Board"),
                "X86_64", page.firmware.length > 0 ? page.firmware.toUpperCase() : "",
                page.hybrid ? T.tr("Hybrid graphics") : ""].filter(s => s.length > 0).join("   ").toUpperCase()
            typeRole: "mono"
            inkRole: "fg3"
            font.pixelSize: Math.max(7, Math.round(9 * page.u))
            font.letterSpacing: Math.round(12 * page.u) / 10
            elide: Text.ElideNone
        }

        // the scan line: a sel hairline running down the board on entering
        Rectangle {
            visible: page.scan > 0 && page.scan < 1
            x: 0
            y: Math.round(page.scan * (board.bh - 1))
            width: board.bw
            height: 1
            color: Lithic.sel
        }
    }

    // a part on the board: a hairline cut footprint with its tag, its maker set as type (or a
    // word), the name it reported under it; it lights once the scan passes it, glows under
    // the pointer or the profile that serves it, and turns jasper when it blocks the install
    component Part: Item {
        id: part

        property var pageItem: null
        property Item boardItem: null
        property string partId: ""
        property string tag: ""
        property string vendor: ""
        property string word: ""
        property string glyph: ""
        property string name: ""
        property bool found: false
        property bool alarm: false
        property bool pins: false
        // where on the board the scan finds it, 0..1
        property real at: 0

        readonly property bool lit: part.found && part.pageItem.scan >= part.at
        readonly property bool hot: {
            if (part.pageItem.serves(part.pageItem.shownProfile, part.partId) && part.pageItem.hoverProfile.length > 0)
                return true;
            const p = part.mapFromItem(board, part.boardItem.pointer.x, part.boardItem.pointer.y);
            return p.x >= 0 && p.y >= 0 && p.x <= part.width && p.y <= part.height;
        }
        readonly property bool served: part.pageItem.serves(part.pageItem.profile, part.partId)
        readonly property color tone: part.alarm ? Lithic.jasper : Lithic.sel

        // the maker as type: each vendor's own setting, in the text roles
        readonly property var mark: {
            switch (part.vendor) {
            case "nvidia": return { text: "NVIDIA", weight: Font.Bold, spacing: 3, italic: false };
            case "amd": return { text: "AMD", weight: Font.Black, spacing: 1, italic: true };
            case "intel": return { text: "intel", weight: Font.Medium, spacing: 0, italic: false };
            case "other": return { text: "GPU", weight: Font.Medium, spacing: 2, italic: false };
            default: return { text: "", weight: Font.Medium, spacing: 0, italic: false };
            }
        }

        CutRect {
            anchors.fill: parent
            cut: Math.round(8 * part.pageItem.u)
            strokeWidth: 1
            strokeColor: part.alarm && part.lit ? Lithic.jasper : part.hot ? part.tone
                : part.lit ? Lithic.fg2 : Lithic.alpha(Lithic.fg3, 0.6)
            fill: part.hot ? Lithic.alpha(part.tone, 0.10) : part.alarm && part.lit ? Lithic.alpha(Lithic.jasper, 0.06)
                : part.lit ? Lithic.alpha(Lithic.fg, 0.03) : "transparent"
            Behavior on fill { ColorAnimation { duration: Lithic.duration(200) } }
        }

        // the processor's pin field
        Canvas {
            id: pinField
            visible: part.pins
            anchors.fill: parent
            anchors.margins: Math.round(22 * part.pageItem.u)
            opacity: part.lit ? 0.5 : 0.22
            Behavior on opacity { NumberAnimation { duration: Lithic.duration(300) } }
            readonly property color ink: Lithic.fg3
            onInkChanged: pinField.requestPaint()
            onWidthChanged: pinField.requestPaint()
            onHeightChanged: pinField.requestPaint()
            onPaint: {
                const ctx = pinField.getContext("2d");
                ctx.clearRect(0, 0, pinField.width, pinField.height);
                ctx.fillStyle = pinField.ink;
                const p = Math.max(5, Math.round(9 * part.pageItem.u));
                const r = Math.max(0.8, p * 0.14);
                ctx.beginPath();
                for (let y = p / 2; y < pinField.height; y += p)
                    for (let x = p / 2; x < pinField.width; x += p) {
                        ctx.moveTo(x + r, y);
                        ctx.arc(x, y, r, 0, Math.PI * 2);
                    }
                ctx.fill();
            }
        }

        // the lit footprint's corner brackets
        Brackets {
            anchors.fill: parent
            visible: part.lit
            arm: Math.round(8 * part.pageItem.u)
            line: Math.max(1, 1.25 * part.pageItem.u)
            color: part.alarm ? Lithic.jasper : part.served ? Lithic.sel : Lithic.fg2
            outset: Math.round(5 * part.pageItem.u)
        }

        Label {
            x: Math.round(12 * part.pageItem.u)
            y: Math.round(10 * part.pageItem.u)
            text: part.tag
            typeRole: "mono"
            ink: part.alarm && part.lit ? Lithic.jasper : part.lit ? Lithic.fg2 : Lithic.fg3
            font.pixelSize: Math.max(7, Math.round(9 * part.pageItem.u))
            font.letterSpacing: Math.round(12 * part.pageItem.u) / 10
            elide: Text.ElideNone
        }

        // the maker, the word, or the glyph, on a ground plate so the pins never run through it
        Rectangle {
            visible: centre.width > 0
            anchors.centerIn: centre
            width: centre.width + Math.round(16 * part.pageItem.u)
            height: centre.height + Math.round(6 * part.pageItem.u)
            color: Lithic.ground
            opacity: part.pins ? 1 : 0
        }
        Row {
            id: centre
            anchors.centerIn: parent
            anchors.verticalCenterOffset: -Math.round(8 * part.pageItem.u)
            spacing: Math.round(8 * part.pageItem.u)
            opacity: part.lit || !part.found ? 1 : 0.4
            Behavior on opacity { NumberAnimation { duration: Lithic.duration(300) } }

            Glyph {
                anchors.verticalCenter: parent.verticalCenter
                visible: part.glyph.length > 0
                name: part.glyph
                size: 22
                ink: part.alarm ? Lithic.jasper : Lithic.fg
            }
            Text {
                anchors.verticalCenter: parent.verticalCenter
                visible: text.length > 0
                text: part.mark.text.length > 0 ? part.mark.text : part.word
                color: part.alarm && part.lit ? Lithic.jasper : part.lit ? Lithic.fg : Lithic.fg3
                font.family: part.mark.text.length > 0 ? Lithic.font.sans : Lithic.font.mono
                font.pixelSize: Math.round((part.mark.text.length > 0 ? (part.pins ? 40 : 30) : 22) * part.pageItem.u)
                font.weight: part.mark.weight
                font.italic: part.mark.italic
                font.letterSpacing: part.mark.spacing * part.pageItem.u
                renderType: Text.QtRendering
            }
        }

        Label {
            anchors.horizontalCenter: parent.horizontalCenter
            anchors.bottom: parent.bottom
            anchors.bottomMargin: Math.round(12 * part.pageItem.u)
            width: Math.min(implicitWidth, part.width - Math.round(24 * part.pageItem.u))
            horizontalAlignment: Text.AlignHCenter
            text: part.name
            typeRole: "body"
            ink: part.alarm && part.lit ? Lithic.jasper : part.lit ? Lithic.fg2 : Lithic.fg3
            font.pixelSize: Math.round(12 * part.pageItem.u)
            maximumLineCount: 2
            wrapMode: Text.Wrap
        }
    }
}
