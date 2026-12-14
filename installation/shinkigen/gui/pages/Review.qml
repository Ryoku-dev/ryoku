pragma ComponentBehavior: Bound

import QtQuick
import Lithic
import "../core"
import "../parts"
import "../parts/accounts.js" as Accounts

// chapter 11, 審: the last calm look before anything is written. A manifest of every answer,
// one 38u row per chapter on hairlines, each ending in Change, which pans the scroll back
// to that chapter; the disk carries a jasper line when the install will erase on it.
// Caracalla stands at the right in dots under survey callouts. Nothing installs until the
// gold seal under the manifest has been held: it owns Continue
Item {
    id: page

    required property var host
    required property int panelIndex
    property string kanji: "審"
    property string title: T.tr("Review")
    property string lead: T.tr("Check your choices before installing")
    property string nextLabel: T.tr("Install")
    property bool ownsNext: true
    property string art: "caracalla"

    focus: true

    readonly property real u: page.host.unit
    readonly property var f: Installer.facts || ({})
    readonly property var a: Installer.answers || ({})
    readonly property real rowH: Math.round(38 * page.u)

    // ───────────── what the answers say ─────────────

    function find(list, id) {
        const items = Array.isArray(list) ? list : [];
        return items.find(item => item && String(item.id) === String(id)) || null;
    }

    function labelOf(list, id) {
        const item = page.find(list, id);
        return item ? String(item.label || item.id) : String(id || "");
    }

    function choiceLabel(key, id) {
        return page.labelOf(page.f.choices ? page.f.choices[key] : [], id);
    }

    function bytes(n) {
        const value = Number(n) || 0;
        if (value >= 1e12)
            return (value / 1e12).toFixed(1).replace(/\.0$/, "") + " TB";
        return Math.max(0, Math.round(value / 1e9)) + " GB";
    }

    function zone(id) {
        const tz = String(id || "");
        if (tz === "auto")
            return T.tr("Detect automatically");
        const offset = /^Etc\/GMT([+-])(\d+)$/.exec(tz);
        if (offset)
            return "UTC" + (offset[1] === "-" ? "+" : "-") + offset[2];
        return tz.replace(/_/g, " ");
    }

    function change(id) {
        const i = page.host.pageIds.indexOf(id);
        if (i >= 0)
            page.host.go(i);
    }

    function joined(parts) {
        return parts.filter(p => p && String(p).length > 0).join("  ·  ");
    }

    // disks carry `dev`, not `id`
    readonly property var disk: (Array.isArray(page.f.disks) ? page.f.disks : [])
        .find(d => d && String(d.dev) === String(page.a.disk || "")) || null
    readonly property string diskName: page.disk
        ? String(page.disk.model || page.disk.dev) : String(page.a.disk || "")
    readonly property bool whole: String(page.a.strategy || "whole") !== "alongside"

    readonly property var extras: {
        const chosen = page.a.components || {};
        const out = [];
        for (const c of (Array.isArray(page.f.components) ? page.f.components : [])) {
            if (c && chosen[c.id] === true && c.available !== false && c.locked !== true)
                out.push(String(c.label || c.id));
        }
        if (page.a.gaming === true && page.f.gaming && page.f.gaming.offered === true)
            out.push(String(page.f.gaming.label || T.tr("Gaming")));
        return out;
    }

    // whether the bridge will ask for the erase confirmation: the disk says per strategy
    // (facts.disks[].ack); without it, a whole disk always asks, alongside never
    readonly property bool needsAck: {
        if (!page.disk)
            return false;
        const ack = page.disk.ack;
        if (ack && typeof ack === "object")
            return page.whole ? ack.whole === true : ack.alongside === true;
        return page.whole;
    }

    // the hardware profile and graphics
    readonly property string profileLine: {
        const id = String(page.a.profile || page.f.profileGuess || "");
        const list = Array.isArray(page.f.profiles) ? page.f.profiles : [];
        return list.length > 0 ? page.labelOf(list, id) : id;
    }
    readonly property string hardwareDetail: {
        const hw = page.f.hardware || {};
        const gpus = hw.gpus ? Array.from(hw.gpus).map(g => String(g && g.name || "")).filter(n => n.length > 0) : [];
        return page.joined([String(page.a.gpu || "").length > 0 ? page.labelOf(page.f.gpuModes, page.a.gpu) : "",
            String(hw.cpu || ""), gpus.join(", ")]);
    }

    // the layout, only once it was changed
    readonly property var layout: page.a.layout && typeof page.a.layout === "object" ? page.a.layout : null
    readonly property string layoutLine: {
        const l = page.layout;
        if (!l)
            return "";
        // alongside keeps the existing boot partition: the bridge ignores espGiB there
        return page.joined([l.espGiB !== undefined && page.whole ? T.tr("boot %1 GiB").arg(l.espGiB) : "",
            l.swapGiB !== undefined ? (Number(l.swapGiB) > 0 ? T.tr("swap %1 GiB").arg(l.swapGiB) : T.tr("no swap")) : ""]);
    }
    readonly property string layoutDetail: {
        const l = page.layout;
        if (!l)
            return "";
        const subs = [];
        if (l.snapshots === true)
            subs.push(T.tr("snapshots"));
        if (l.home === true)
            subs.push(T.tr("home"));
        if (l.backups === true)
            subs.push(T.tr("backups"));
        return subs.length > 0 ? T.tr("subvolumes: %1").arg(subs.join(", ")) : T.tr("no extra subvolumes");
    }

    // the media and key check, only once it ran
    readonly property var check: page.a.verify && typeof page.a.verify === "object" && page.a.verify.ran === true
        ? page.a.verify : null
    readonly property var checkFailed: page.check && page.check.results
        ? Array.from(page.check.results).filter(r => r && r.state === "failed") : []

    // the people beside the first administrator
    readonly property var people: Accounts.people(page.a)
    readonly property int peopleAdmins: page.people.filter(p => p.role === "admin").length
    readonly property string rootMode: String(page.a.rootMode || "locked") === "password" ? "password" : "locked"

    readonly property string networkLine: page.f.online === true ? T.tr("Online")
        : page.f.offline === true ? T.tr("Offline: everything installs from this USB")
        : T.tr("No network yet")

    // the manifest, in chapter order: {key, id (the chapter), value, detail, mono, count,
    // erase, warn}; optional chapters show only once they hold something
    readonly property var manifest: {
        const rows = [];
        rows.push({
            key: T.tr("Language"), id: "welcome",
            value: page.labelOf(page.f.languages, page.a.lang),
            detail: String(page.a.lang || "")
        });
        rows.push({
            key: T.tr("Keyboard"), id: "keyboard",
            value: page.labelOf(page.f.keymaps, page.a.keymap),
            detail: page.labelOf(page.f.locales, page.a.locale)
        });
        if (page.check)
            rows.push({
                key: T.tr("Check"), id: "check",
                value: page.checkFailed.length > 0 ? T.tr("A check failed")
                    : page.check.cancelled === true ? T.tr("Check stopped before the end")
                    : T.tr("Media and keys verified"),
                detail: page.checkFailed.map(r => String(r.label || r.id)).join(", "),
                warn: page.checkFailed.length > 0
            });
        rows.push({
            key: T.tr("Network"), id: "network",
            value: page.networkLine,
            detail: ""
        });
        if (page.f.universal) {
            const selected = (page.f.targets || []).find(t => t.id === page.a.target);
            rows.push({ key: T.tr("System"), id: "target",
                value: selected ? selected.distro + " · " + selected.kernelLabel : "",
                detail: selected ? selected.detail : "" });
        }
        rows.push({
            key: T.tr("Hardware"), id: "hardware",
            value: !Installer.nixos && page.profileLine.length > 0 ? page.profileLine : T.tr("Detected automatically"),
            detail: page.hardwareDetail
        });
        rows.push({
            key: T.tr("Disk"), id: "disk",
            value: page.disk ? page.joined([page.diskName, String(page.disk.sizeLabel || "")]) : T.tr("No disk chosen"),
            detail: page.joined([String(page.a.disk || ""),
                page.whole ? T.tr("whole disk")
                    : T.tr("alongside, %1 free").arg(page.bytes(page.disk && page.disk.alongside ? page.disk.alongside.freeBytes : 0)),
                page.a.encrypt === true ? T.tr("encrypted") : "",
                Installer.signsBoot && page.a.secureBoot === true ? T.tr("signed for Secure Boot") : ""]),
            erase: page.disk !== null && (page.whole || page.needsAck)
        });
        if (!Installer.nixos && page.layout)
            rows.push({
                key: T.tr("Layout"), id: "disk",
                value: page.layoutLine,
                detail: page.layoutDetail
            });
        rows.push({
            key: T.tr("Desktop"), id: "desktop",
            value: page.choiceLabel("compositor", page.a.compositor),
            detail: ""
        });
        rows.push({
            key: T.tr("Apps"), id: "apps",
            value: page.joined([page.choiceLabel("browser", page.a.browser),
                page.choiceLabel("login-shell", page.a.loginShell),
                page.choiceLabel("file-manager", page.a.fileManager)]),
            detail: page.extras.join(", "),
            count: page.extras.length
        });
        rows.push({
            key: T.tr("Account"), id: "account",
            value: String(page.a.username || "?") + "@" + String(page.a.hostname || "ryoku"),
            mono: true,
            detail: page.joined([T.tr("first administrator"), String(page.a.fullName || "").trim(), page.zone(page.a.timezone)])
        });
        if (Installer.nixos)
            return rows;
        rows.push({
            key: T.tr("People"), id: "people",
            value: page.people.length === 0 ? T.tr("Only you")
                : page.people.length === 1 ? T.tr("1 more person") : T.tr("%1 more people").arg(page.people.length),
            detail: page.people.map(p => String(p.username || "") + " "
                + (p.role === "admin" ? T.tr("(administrator)") : T.tr("(standard)"))).join(", ")
        });
        rows.push({
            key: T.tr("Root"), id: "people",
            value: page.rootMode === "password" ? T.tr("Its own password") : T.tr("Locked"),
            detail: page.rootMode === "password" ? T.tr("root can log in for rescue") : T.tr("administrators use sudo")
        });
        return rows;
    }

    // the bridge's own refusals (installation/tui/bridge.go installModel), caught here first
    readonly property string problem: {
        if (!Installer.ready)
            return T.tr("Reading this machine");
        if (Installer.pendingKeyboard || Installer.keyboardError)
            return Installer.keyboardError || T.tr("Applying the keyboard layout");
        if (String(page.a.disk || "").length === 0)
            return T.tr("Pick a disk to install onto.");
        // the Disk chapter's hold confirms the erase; it is never saved, so a relaunch asks again
        if (page.f.universal && (Installer.selecting || !page.a.target || page.a.target !== page.f.target))
            return T.tr("Choose a distribution and kernel.");
        if (Installer.nixos ? page.a.confirmDisk !== page.a.disk : page.needsAck && page.a.wipeConfirmed !== true)
            return T.tr("Confirm the erase on the Disk page.");
        if (String(page.a.username || "").trim().length === 0)
            return T.tr("Choose a user name.");
        if (String(page.a.password || "").length === 0)
            return T.tr("Choose a password.");
        if (page.a.encrypt === true && String(page.a.luksPassphrase || "").length === 0)
            return T.tr("Choose a passphrase for disk encryption.");
        if (page.people.some(p => String(p.password || "").length === 0))
            return T.tr("Someone on the People page has no password.");
        if (Installer.passwordAgain !== String(page.a.password || ""))
            return T.tr("Confirm your password on the Account page.");
        if (page.a.encrypt && Installer.passphraseAgain !== String(page.a.luksPassphrase || ""))
            return T.tr("Confirm the passphrase on the Disk page.");
        if (page.rootMode === "password" && Installer.rootAgain !== String(page.a.rootPassword || ""))
            return T.tr("Confirm the root password on the People page.");
        if (page.rootMode === "password" && String(page.a.rootPassword || "").length === 0)
            return T.tr("Choose a root password, or lock the root account.");
        return "";
    }

    onProblemChanged: page._publish()
    Component.onCompleted: page._publish()

    function _publish() {
        page.host.blockNext = page.problem.length > 0;
        page.host.nextHint = page.problem;
    }

    function enter() {
        page._publish();
        hold.done = false;
        head.enter();
        arrive.restart();
        if (Lithic.reduceMotion)
            arrive.complete();
        // lite (slow graphics): the bust stands resolved, the callouts lock at once
        if (page.host.lite) {
            callouts.active = true;
            callouts.lock();
        } else {
            lens.play();
        }
        if (page.problem.length === 0)
            hold.forceActiveFocus(Qt.OtherFocusReason);
    }

    function leave() {
        callouts.active = false;
    }

    // Return never installs on a tap: it is the hold, wherever the focus is on this page
    Keys.onPressed: event => {
        if (!page.host.current)
            return;
        if (event.key === Qt.Key_Return || event.key === Qt.Key_Enter || event.key === Qt.Key_Space) {
            event.accepted = true;
            if (!event.isAutoRepeat) {
                hold.forceActiveFocus(Qt.OtherFocusReason);
                hold.press();
            }
        }
    }
    Keys.onReleased: event => {
        if (event.key === Qt.Key_Return || event.key === Qt.Key_Enter || event.key === Qt.Key_Space) {
            event.accepted = true;
            if (!event.isAutoRepeat)
                hold.release();
        }
    }

    // ───────────── arrival ─────────────

    property real rowsIn: Lithic.reduceMotion ? 1 : 0
    property real holdIn: Lithic.reduceMotion ? 1 : 0

    ParallelAnimation {
        id: arrive
        SequentialAnimation {
            PropertyAction { target: page; property: "rowsIn"; value: 0 }
            PauseAnimation { duration: 100 }
            NumberAnimation {
                target: page; property: "rowsIn"; to: 1; duration: 760
                easing.type: Easing.Linear
            }
        }
        SequentialAnimation {
            PropertyAction { target: page; property: "holdIn"; value: 0 }
            PauseAnimation { duration: 520 }
            NumberAnimation {
                target: page; property: "holdIn"; to: 1; duration: 420
                easing.type: Easing.BezierSpline; easing.bezierCurve: [0.16, 1, 0.3, 1, 1, 1]
            }
        }
    }

    // ───────────── the relic: Caracalla in dots, at the right ─────────────

    // the label column at the right margin; the bust as tall as the safe band allows (or as
    // wide as fits between that column and the manifest), its marble centred in the band. The
    // marble's box inside the square cutout is its full alpha box (art/caracalla/statue-1024:
    // x 302-967, y 150-1024 of 1024); the lens's own matteBox is a coarser half-alpha probe
    // that misses the dots drawn on the soft edges
    readonly property real labelColumn: page.width - page.host.margin - Math.round(132 * page.u)
    readonly property real figureRight: page.labelColumn - Math.round(52 * page.u)
    readonly property rect matte: Qt.rect(302 / 1024, 150 / 1024, 665 / 1024, 874 / 1024)
    readonly property real bandTop: page.host.safeTop
    readonly property real bandHeight: page.host.safeBottom - page.host.safeTop
    readonly property real figureSize: Math.max(1, Math.min(page.bandHeight / page.matte.height,
        (page.figureRight - page.host.col(8) - page.host.gutter) / page.matte.width))
    // the art travels at 0.85x the camera
    readonly property real drift: -0.15 * page.host.offset()

    Lens {
        id: lens
        x: Math.round(page.figureRight - (page.matte.x + page.matte.width) * page.figureSize + page.drift)
        y: Math.round(page.bandTop + (page.bandHeight - page.matte.height * page.figureSize) / 2
            - page.matte.y * page.figureSize)
        width: Math.round(page.figureSize)
        height: Math.round(page.figureSize)
        source: Look.art("caracalla")
        mode: 3
        lensMode: 0
        levels: Look.levels("caracalla")
        unit: page.u
        ambient: page.host.ambient && page.host.current
        // lite: no pointer lens either, the dots only
        interactive: !page.host.lite
        onResolved: {
            callouts.active = true;
            callouts.lock();
        }
    }

    // the callouts survey the statue's own box, so their leaders turn in the gutter right of
    // the marble rather than right of the picture's empty margin
    Callouts {
        id: callouts
        anchors.fill: parent
        unit: page.u
        ambient: page.host.ambient
        blobs: {
            const m = page.matte;
            return Array.from(Look.blobs("caracalla") || []).map(b => ({
                x: (b.x - m.x) / m.width, y: (b.y - m.y) / m.height,
                w: b.w / m.width, h: b.h / m.height, tag: b.tag
            }));
        }
        area: Qt.rect(lens.x + lens.paintedRect.x + page.matte.x * lens.paintedRect.width,
            lens.y + lens.paintedRect.y + page.matte.y * lens.paintedRect.height,
            page.matte.width * lens.paintedRect.width, page.matte.height * lens.paintedRect.height)
        side: "right"
        column: page.labelColumn
    }

    // ───────────── the manifest ─────────────

    ChapterHead {
        id: head
        x: page.host.col(1)
        y: page.host.safeTop
        width: page.host.span(1, 7)
        unit: page.u
        number: page.panelIndex + 1
        kanji: page.kanji
        title: page.title
        lead: page.lead
    }

    Column {
        id: rows
        x: page.host.col(1)
        y: Math.round((head.y + head.height + 48 * page.u) / page.host.baseStep) * page.host.baseStep
        width: page.host.span(1, 7)

        Rectangle {
            width: rows.width
            height: 1
            color: Lithic.vein
            opacity: Math.min(1, page.rowsIn * 4)
        }

        Repeater {
            model: page.manifest

            Item {
                id: row
                required property int index
                required property var modelData
                readonly property bool erase: row.modelData.erase === true
                readonly property bool hot: rowMagnet.hovered
                // each row arrives in turn, unevenly
                readonly property real shown: Math.max(0, Math.min(1,
                    (page.rowsIn - row.index * 0.045 - (row.index % 3) * 0.012) / 0.4))
                readonly property real eased: 1 - Math.pow(1 - row.shown, 3)
                width: rows.width
                height: page.rowH + (row.erase ? Math.round(30 * page.u) : 0)
                opacity: row.eased

                // the row is the control: anywhere on it pans back to its chapter
                Item {
                    id: hit
                    width: row.width
                    height: page.rowH

                    Magnet {
                        id: rowMagnet
                        // the row's own Change lights in sel: the reticle only brackets it
                        label: ""
                    }
                    TapHandler {
                        onTapped: page.change(row.modelData.id)
                    }
                }

                Rectangle {
                    width: row.width
                    height: page.rowH - 1
                    color: Lithic.alpha(Lithic.fg, row.hot ? 0.045 : 0)
                    Behavior on color { ColorAnimation { duration: Lithic.duration(160) } }
                }

                Item {
                    id: line
                    x: Math.round((1 - row.eased) * 18 * page.u)
                    width: row.width
                    height: page.rowH

                    Text {
                        id: keyText
                        x: 0
                        width: Math.round(132 * page.u)
                        anchors.verticalCenter: parent.verticalCenter
                        text: row.modelData.key
                        color: Lithic.fg3
                        font.family: Lithic.font.sans
                        font.pixelSize: Math.round(12 * page.u)
                        renderType: Text.NativeRendering
                    }

                    Text {
                        id: valueText
                        x: keyText.width
                        width: Math.min(valueText.implicitWidth,
                            line.width - keyText.width - changeText.width - Math.round(140 * page.u))
                        anchors.verticalCenter: parent.verticalCenter
                        text: row.modelData.value
                        color: row.modelData.warn === true ? Lithic.jasper : Lithic.fg
                        font.family: row.modelData.mono === true ? Lithic.font.mono : Lithic.font.sans
                        font.pixelSize: Math.round(13 * page.u)
                        font.weight: Font.Medium
                        elide: Text.ElideRight
                        renderType: Text.NativeRendering
                    }

                    // the count of extras, a small sel tag
                    Rectangle {
                        id: countTag
                        visible: (row.modelData.count || 0) > 0
                        anchors.left: valueText.right
                        anchors.leftMargin: Math.round(12 * page.u)
                        anchors.verticalCenter: parent.verticalCenter
                        width: visible ? countText.implicitWidth + Math.round(10 * page.u) : 0
                        height: Math.round(16 * page.u)
                        color: "transparent"
                        border.width: 1
                        border.color: Lithic.alpha(Lithic.sel, 0.7)

                        Text {
                            id: countText
                            anchors.centerIn: parent
                            text: "+" + (row.modelData.count || 0)
                            color: Lithic.sel
                            font.family: Lithic.font.mono
                            font.pixelSize: Math.round(10 * page.u)
                            renderType: Text.NativeRendering
                        }
                    }

                    Text {
                        anchors.left: countTag.visible ? countTag.right : valueText.right
                        anchors.leftMargin: Math.round(12 * page.u)
                        anchors.right: changeText.left
                        anchors.rightMargin: Math.round(16 * page.u)
                        anchors.verticalCenter: parent.verticalCenter
                        text: row.modelData.detail
                        color: Lithic.fg3
                        font.family: Lithic.font.mono
                        font.pixelSize: Math.round(10 * page.u)
                        elide: Text.ElideRight
                        renderType: Text.NativeRendering
                    }

                    Text {
                        id: changeText
                        anchors.right: parent.right
                        anchors.rightMargin: Math.round(4 * page.u)
                        anchors.verticalCenter: parent.verticalCenter
                        text: T.tr("Change")
                        color: row.hot ? Lithic.sel : Lithic.fg2
                        font.family: Lithic.font.sans
                        font.pixelSize: Math.round(12 * page.u)
                        renderType: Text.NativeRendering
                        Behavior on color { ColorAnimation { duration: Lithic.duration(160) } }
                    }
                }

                // the disk's warning: what the hold will erase
                Item {
                    visible: row.erase
                    x: keyText.width + line.x
                    y: page.rowH - Math.round(6 * page.u)
                    width: row.width - keyText.width
                    height: Math.round(30 * page.u)

                    Rectangle {
                        id: eraseTag
                        anchors.verticalCenter: parent.verticalCenter
                        width: eraseWord.implicitWidth + Math.round(10 * page.u)
                        height: Math.round(16 * page.u)
                        color: Lithic.alpha(Lithic.jasper, 0.12)
                        border.width: 1
                        border.color: Lithic.jasper

                        Text {
                            id: eraseWord
                            anchors.centerIn: parent
                            text: T.tr("ERASE")
                            color: Lithic.jasper
                            font.family: Lithic.font.mono
                            font.pixelSize: Math.round(9 * page.u)
                            font.letterSpacing: Math.round(1 * page.u)
                            renderType: Text.NativeRendering
                        }
                    }

                    Text {
                        anchors.left: eraseTag.right
                        anchors.leftMargin: Math.round(10 * page.u)
                        anchors.verticalCenter: parent.verticalCenter
                        text: page.whole ? T.tr("Everything on %1 will be erased").arg(page.diskName)
                            : T.tr("Leftover Ryoku partitions on %1 will be cleared").arg(page.diskName)
                        color: Lithic.jasper
                        font.family: Lithic.font.sans
                        font.pixelSize: Math.round(13 * page.u)
                        renderType: Text.NativeRendering
                    }
                }

                Rectangle {
                    anchors.bottom: parent.bottom
                    width: row.width
                    height: 1
                    color: Lithic.vein
                }
            }
        }
    }

    // ───────────── the seal ─────────────

    HoldButton {
        id: hold
        x: page.host.col(1)
        y: rows.y + rows.height + Math.round(40 * page.u) + Math.round((1 - page.holdIn) * 12 * page.u)
        width: Math.max(implicitWidth, page.host.span(1, 3))
        opacity: page.holdIn * (hold.enabled ? 1 : 0.45)
        unit: page.u
        tone: "gold"
        text: T.tr("Hold to install Ryoku")
        holdingText: T.tr("Keep holding")
        doneText: T.tr("Installing")
        enabled: page.problem.length === 0
        onCompleted: page.host.next(true)
    }

    Text {
        // under the seal, clear of the reticle's label beside it
        x: hold.x
        y: hold.y + hold.height + Math.round(12 * page.u)
        width: page.host.span(1, 7)
        opacity: page.holdIn
        text: page.problem.length > 0 ? page.problem
            : Installer.dryRun ? T.tr("Dry run: nothing will be written")
            : T.tr("Nothing is written until the hold completes")
        color: page.problem.length > 0 ? Lithic.jasper : Lithic.fg2
        font.family: Lithic.font.sans
        font.pixelSize: Math.round(13 * page.u)
        wrapMode: Text.Wrap
        renderType: Text.NativeRendering
    }
}
