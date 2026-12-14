pragma ComponentBehavior: Bound

import QtQuick
import Lithic
import "../core"
import "../parts"

// the disk as a survey sheet: first the drives this machine has, each a card to choose
// (model, size, bus, what is on it, and why one cannot take Ryoku); then the chosen drive's
// space as two thick capacity bars, what is on it now and what the install leaves after;
// then how Ryoku takes it (the whole disk, or alongside what is there in its free space;
// nothing is ever shrunk), its layout folded under one control, the encryption switch
// with its passphrase pair, and when the bridge asks for it an erase held to confirm.
// The anytos head stands in dither at the right edge, its callouts in the gap beside it.
// Jasper on this page belongs to the erase alone
Item {
    id: page

    focus: true

    required property var host
    required property int panelIndex
    property string kanji: "盤"
    property string title: T.tr("Disk")
    property string lead: T.tr("The disk Ryoku installs on")
    property string nextLabel: ""
    property bool ownsNext: false
    property string art: "anytos"

    readonly property real u: page.host.unit
    readonly property var facts: Installer.facts
    readonly property var disks: page.facts && page.facts.disks && page.facts.disks.length !== undefined
        ? Array.from(page.facts.disks) : []
    readonly property string chosenDev: String(Installer.answers.disk || "")
    readonly property var disk: {
        for (const d of page.disks)
            if (String(d.dev) === page.chosenDev)
                return d;
        return null;
    }
    readonly property var existing: page.disk && page.disk.existing && page.disk.existing.length !== undefined
        ? Array.from(page.disk.existing) : []
    readonly property string diskName: page.disk ? String(page.disk.model || page.disk.dev) : ""
    readonly property bool alongsidePossible: page.disk && page.disk.alongside
        ? page.disk.alongside.possible === true : false
    readonly property string alongsideReason: page.disk && page.disk.alongside && page.disk.alongside.reason
        ? String(page.disk.alongside.reason) : T.tr("Not enough free space")
    readonly property string strategy: String(Installer.answers.strategy || "")
    readonly property bool encrypt: Installer.answers.encrypt === true
    readonly property string passphrase: String(Installer.answers.luksPassphrase || "")
    readonly property bool wipeConfirmed: Installer.answers.wipeConfirmed === true
    // which strategies the bridge will only run after the erase is held; without the fact
    // (an older bridge) the whole disk asks and alongside does not
    readonly property var ack: page.disk && page.disk.ack ? page.disk.ack : null
    readonly property bool needsAck: page.ack ? page.ack[page.strategy] === true : page.strategy === "whole"
    // the layout the bridge offers for this disk and strategy, or null
    readonly property var layouts: page.disk && page.disk.layouts && page.disk.layouts[page.strategy]
        ? page.disk.layouts[page.strategy] : null
    readonly property var layoutAnswer: Installer.answers.layout && typeof Installer.answers.layout === "object"
        ? Installer.answers.layout : null
    readonly property var espRange: page.layouts && page.layouts.esp ? page.layouts.esp : null
    readonly property var swapRange: page.layouts && page.layouts.swap ? page.layouts.swap : null
    readonly property real espGiB: page.espRange ? page._clamp(page._pick("espGiB", page.espRange.def), page.espRange)
        : page.strategy === "whole" ? 1 : 0
    readonly property real swapGiB: page.swapRange ? page._clamp(page._pick("swapGiB", page.swapRange.def), page.swapRange) : 0
    readonly property bool snapshots: page._pick("snapshots", page.layouts ? page.layouts.snapshots === true : true) === true
    readonly property bool sepHome: page._pick("home", page.layouts ? page.layouts.home === true : true) === true
    readonly property bool backups: page._pick("backups", page.layouts ? page.layouts.backups === true : false) === true
    property bool layoutOpen: false

    // the second passphrase is the reader's check, never an answer
    // bumped on every enter: the After bars draw themselves in again
    property int replay: 0

    readonly property string passError: page.encrypt && page.passphrase.length > 0 && page.passphrase.length < 8
        ? T.tr("At least 8 characters") : ""
    readonly property string confirmError: page.encrypt && Installer.passphraseAgain.length > 0
        && Installer.passphraseAgain !== page.passphrase ? T.tr("Does not match") : ""

    readonly property string problem: {
        if (!page.facts)
            return T.tr("Reading the disks");
        if (page.disks.length === 0)
            return T.tr("No disk to install on");
        if (!page.disk || page.disk.tooSmall === true)
            return T.tr("Choose a disk");
        if (Installer.nixos)
            return Installer.answers.confirmDisk === page.chosenDev ? "" : T.tr("Type the exact disk path to confirm erasure.");
        if (page.strategy !== "whole" && !(page.strategy === "alongside" && page.alongsidePossible))
            return T.tr("Choose how to install");
        if (page.encrypt && page.passphrase.length < 8)
            return T.tr("The passphrase needs 8 characters");
        if (page.encrypt && Installer.passphraseAgain !== page.passphrase)
            return T.tr("The passphrases do not match");
        if (page.needsAck && !page.wipeConfirmed)
            return page.strategy === "whole" ? T.tr("Hold to confirm the erase")
                : T.tr("Hold to free the earlier Ryoku partitions");
        return "";
    }

    // ───────────── layout ─────────────
    readonly property real leftX: page.host.col(1)
    readonly property real leftW: page.host.span(1, 8)
    readonly property real halfW: page.host.span(1, 4)
    readonly property real rightX: page.host.col(5)
    readonly property real rowH: Math.round(34 * page.u)

    function enter() {
        page._sync();
        head.enter();
        // the lite film shows the art already resolved, without its pointer lens
        if (Look.lite)
            callouts.lock();
        else
            lens.play();
        page.replay++;
        if (!page.disk)
            page.focusDrive(0, 1);
    }

    function focusDrive(start, stride) {
        for (let i = start; i >= 0 && i < cards.count; i += stride) {
            const card = cards.itemAt(i);
            if (card && !card.small) {
                card.forceActiveFocus(Qt.TabFocusReason);
                break;
            }
        }
    }

    function leave() {
    }

    function chooseDisk(dev) {
        if (!dev || dev === page.chosenDev)
            return;
        Installer.set("confirmDisk", "");
        Installer.set("layout", undefined);
        Installer.set("disk", String(dev));
        Installer.set("wipeConfirmed", false);
        const next = page.disks.find(d => String(d.dev) === String(dev));
        const along = next && next.alongside && next.alongside.possible === true;
        if (page.strategy !== "whole" && !along)
            Installer.set("strategy", "whole");
    }

    function chooseStrategy(id) {
        if (id === page.strategy)
            return;
        Installer.set("layout", undefined);
        Installer.set("strategy", id);
        Installer.set("wipeConfirmed", false);
    }

    // the reader's own layout value for `key` when they changed it, else the default
    function _pick(key, fallback) {
        const a = page.layoutAnswer;
        return a && a[key] !== undefined && a[key] !== null ? a[key] : fallback;
    }

    function _clamp(v, range) {
        const lo = Number(range.min) || 0, hi = Number(range.max);
        const n = Number(v);
        return Math.max(lo, Math.min(isFinite(hi) ? hi : n, isFinite(n) ? n : lo));
    }

    // a change writes the whole layout as it stands; until then the answer stays absent so
    // the bridge's own defaults hold
    function setLayout(key, value) {
        const next = {
            espGiB: page.espGiB,
            swapGiB: page.swapGiB,
            snapshots: page.snapshots,
            home: page.sepHome,
            backups: page.backups
        };
        if (!page.espRange)
            delete next.espGiB;
        next[key] = value;
        Installer.set("layout", next);
    }

    function stepLayout(key, range, by) {
        const step = Math.max(1, Number(range.step) || 1);
        const now = key === "espGiB" ? page.espGiB : page.swapGiB;
        page.setLayout(key, page._clamp(now + by * step, range));
    }

    function setEncrypt(on) {
        Installer.set("encrypt", on === true);
        if (on !== true) {
            Installer.set("luksPassphrase", "");
            Installer.passphraseAgain = "";
        } else {
            Qt.callLater(() => passField.focusField());
        }
    }

    // a phrase from the bridge (partition names) opening a sentence
    function sentence(s) {
        const t = String(s || "");
        return t.length > 0 ? t.charAt(0).toUpperCase() + t.slice(1) : t;
    }

    function bytes(n) {
        const v = Number(n) || 0;
        if (v >= 1e12)
            return (v / 1e12).toFixed(v >= 1e13 ? 0 : 1) + " TB";
        if (v >= 1e9)
            return Math.round(v / 1e9) + " GB";
        return Math.max(0, Math.round(v / 1e6)) + " MB";
    }

    function _sync() {
        page.host.blockNext = page.problem.length > 0;
        page.host.nextHint = page.problem;
    }

    onProblemChanged: page._sync()
    onWipeConfirmedChanged: erase.done = page.wipeConfirmed
    Component.onCompleted: {
        page._sync();
    }

    // ───────────── the art ─────────────

    // the art's block: the callout labels stand in a column from column 9, their edge at
    // labelEdge; the head fills what is left up to the right margin, sized by its matte
    // (the cutout's own box inside the square picture) and as tall as the safe band allows,
    // centred in it. The block drifts with the camera at 0.85x and never with the pointer
    readonly property real labelEdge: page.host.col(9) + Math.round(150 * page.u)
    readonly property real artLeft: page.labelEdge + Math.round(44 * page.u)
    readonly property real artRight: page.width - page.host.margin
    // the cutout's alpha box in art/anytos/statue-1024.webp (310..831 x 151..1024 of 1024),
    // measured from the file, so the head stands still from the first frame (the Lens'
    // own probe answers only after the picture loads, and moved the head when it did)
    readonly property rect matte: Qt.rect(0.303, 0.147, 0.509, 0.853)
    readonly property real artSize: Math.round(Math.min(
        (page.host.safeBottom - page.host.safeTop) / Math.max(0.2, page.matte.height),
        (page.artRight - page.artLeft) / Math.max(0.2, page.matte.width)))

    Item {
        id: artLayer
        anchors.fill: parent
        transform: Translate {
            x: Math.round(-0.15 * page.host.offset(page.panelIndex))
        }

        Lens {
            id: lens
            x: Math.round(page.artLeft - page.matte.x * page.artSize)
            // the matte, not the square, is centred in the safe band
            y: Math.round((page.host.safeTop + page.host.safeBottom) / 2
                - (page.matte.y + page.matte.height / 2) * page.artSize)
            width: page.artSize
            height: page.artSize
            source: Look.art("anytos")
            levels: Look.levels("anytos")
            mode: 1
            lensMode: 0
            unit: page.u
            interactive: !Look.lite
            ambient: page.host.ambient && page.host.current
            onResolved: callouts.lock()
        }

        // the callouts see only the matte's columns of the picture (its blobs remapped to
        // them), so their gutter hugs the head rather than the picture's empty margin
        Callouts {
            id: callouts
            readonly property real cut: page.matte.x
            readonly property real keep: Math.max(0.2, 1 - callouts.cut)
            x: lens.x
            y: lens.y
            width: lens.width
            height: lens.height
            area: Qt.rect(lens.paintedRect.x + callouts.cut * lens.paintedRect.width, lens.paintedRect.y,
                callouts.keep * lens.paintedRect.width, lens.paintedRect.height)
            blobs: Look.blobs("anytos").map(b => ({ x: (b.x - callouts.cut) / callouts.keep, y: b.y,
                w: b.w / callouts.keep, h: b.h, tag: b.tag }))
            side: "left"
            column: page.labelEdge - lens.x
            unit: page.u
            active: page.host.current && lens.ready
            ambient: page.host.ambient
        }
    }

    // ───────────── the chapter ─────────────

    ChapterHead {
        id: head
        x: page.leftX
        y: page.host.safeTop
        width: page.leftW
        number: page.panelIndex + 1
        kanji: page.kanji
        title: page.title
        lead: page.lead
    }

    // ───────────── the drives ─────────────

    // the section's head: how many drives there are, on a hairline
    Item {
        id: drivesHead
        x: page.leftX
        y: Math.round(head.y + head.height + 32 * page.u)
        width: page.leftW
        height: Math.round(16 * page.u)

        Text {
            id: drivesTag
            anchors.verticalCenter: parent.verticalCenter
            text: (!page.facts ? T.tr("Reading the drives")
                : page.disks.length === 1 ? T.tr("1 drive found")
                : T.tr("%1 drives found").arg(page.disks.length)).toUpperCase()
            color: Lithic.fg3
            font.family: Lithic.font.mono
            font.pixelSize: Math.max(7, Math.round(10 * page.u))
            font.letterSpacing: 0.8 * page.u
        }
        Rectangle {
            x: Math.round(drivesTag.width + 12 * page.u)
            y: Math.round(parent.height / 2)
            width: Math.max(0, parent.width - x)
            height: 1
            color: Lithic.vein
        }
    }

    Flow {
        id: drives
        readonly property int perRow: page.disks.length <= 2 ? 2 : page.disks.length === 3 ? 3 : 4
        readonly property real cardW: Math.floor((page.leftW - (drives.perRow - 1) * page.host.gutter) / drives.perRow)
        x: page.leftX
        y: Math.round(drivesHead.y + drivesHead.height + 12 * page.u)
        width: page.leftW
        spacing: page.host.gutter

        Repeater {
            id: cards
            model: page.disks

            DriveCard {
                required property var modelData
                width: drives.cardW
                drive: modelData
            }
        }
    }

    Label {
        x: page.leftX
        y: drives.y
        visible: page.facts !== null && page.disks.length === 0
        text: T.tr("No disk to install on")
        typeRole: "body"
        ink: Lithic.jasper
        font.pixelSize: Math.round(13 * page.u)
    }

    // ───────────── the chosen drive's space ─────────────

    Column {
        x: page.leftX
        y: map.y
        width: page.leftW
        visible: Installer.nixos && page.disk !== null
        spacing: Math.round(20 * page.u)
        Label {
            width: parent.width
            text: T.tr("NixOS erases the entire disk, including every partition and operating system on %1.").arg(page.chosenDev)
            inkRole: "jasper"
            font.pixelSize: Math.round(18 * page.u)
            wrapMode: Text.Wrap
            elide: Text.ElideNone
        }
        InlineField {
            id: diskConfirmation
            unit: page.u
            width: parent.width
            mono: true
            label: T.tr("Type %1 exactly to confirm erasure").arg(page.chosenDev)
            text: String(Installer.answers.confirmDisk || "")
            onEdited: value => Installer.set("confirmDisk", value)
            onAccepted: page.host.next()
        }
    }

    DiskMap {
        id: map
        x: page.leftX
        y: Math.round(drives.y + drives.height + 32 * page.u)
        width: page.leftW
        visible: page.disk !== null && !Installer.nixos
        disk: page.disk
        strategy: page.strategy
        encrypt: page.encrypt
        erased: page.wipeConfirmed && page.needsAck
        reclaim: page.strategy === "alongside" && page.needsAck
        espBytes: page.espGiB * 1073741824
        swapBytes: page.swapGiB * 1073741824
        replay: page.replay
        unit: page.u
    }

    // ───────────── how ─────────────

    Item {
        id: controls
        x: page.leftX
        y: Math.round(map.y + map.height + 28 * page.u)
        width: page.leftW
        height: column.height
        visible: page.disk !== null && !Installer.nixos

        Column {
            id: column
            width: controls.width
            spacing: Math.round(16 * page.u)

            // the whole disk or alongside, and what that means
            Item {
                width: column.width
                height: page.rowH

                Choice {
                    id: how
                    width: page.halfW
                    height: page.rowH
                }
                Label {
                    x: page.rightX - page.leftX
                    anchors.verticalCenter: parent.verticalCenter
                    width: column.width - x
                    text: page.strategy === "alongside" && page.alongsidePossible
                        ? T.tr("Keeps what is there, uses %1 free").arg(page.bytes(page.disk.alongside.freeBytes))
                        : page.alongsidePossible ? T.tr("Only Ryoku, on a clean disk")
                        : T.tr("Only Ryoku, on a clean disk. Alongside: %1").arg(page.alongsideReason)
                    typeRole: "detail"
                    ink: Lithic.fg2
                    font.pixelSize: Math.round(13 * page.u)
                    elide: Text.ElideRight
                }
            }

            // the layout, folded under one control; its summary reads beside it
            Item {
                id: layoutRow
                visible: page.layouts !== null
                width: column.width
                height: page.rowH

                TextLink {
                    anchors.verticalCenter: parent.verticalCenter
                    unit: page.u
                    glyph: page.layoutOpen ? "expand_less" : "expand_more"
                    text: T.tr("Layout")
                    onActivated: page.layoutOpen = !page.layoutOpen
                }
                Text {
                    x: page.rightX - page.leftX
                    anchors.verticalCenter: parent.verticalCenter
                    width: column.width - x
                    elide: Text.ElideRight
                    text: [page.layoutAnswer ? T.tr("Custom") : T.tr("Default"),
                        page.espRange ? T.tr("Boot %1 GiB").arg(page.espGiB) : "",
                        page.swapGiB > 0 ? T.tr("Swap %1 GiB").arg(page.swapGiB) : T.tr("No swap"),
                        page.snapshots ? T.tr("Snapshots") : "",
                        page.sepHome ? T.tr("Home") : "",
                        page.backups ? T.tr("Backups") : ""].filter(s => s.length > 0).join("  ·  ").toUpperCase()
                    color: Lithic.fg3
                    font.family: Lithic.font.mono
                    font.pixelSize: Math.max(7, Math.round(10 * page.u))
                    font.letterSpacing: 0.4 * page.u
                }
            }

            Item {
                id: layoutPanel
                visible: page.layouts !== null && page.layoutOpen
                width: column.width
                height: Math.max(sizes.height, subvols.height)

                Column {
                    id: sizes
                    width: page.halfW
                    spacing: Math.round(8 * page.u)

                    Stepper {
                        visible: page.espRange !== null
                        label: T.tr("Boot partition")
                        value: page.espGiB
                        range: page.espRange
                        key: "espGiB"
                    }
                    Stepper {
                        visible: page.swapRange !== null
                        label: T.tr("Swap")
                        value: page.swapGiB
                        range: page.swapRange
                        key: "swapGiB"
                        noneText: T.tr("None")
                    }
                }
                Column {
                    id: subvols
                    x: page.rightX - page.leftX

                    Switch {
                        text: T.tr("Snapshots")
                        detail: T.tr("Roll back after a bad update")
                        checked: page.snapshots
                        onToggled: page.setLayout("snapshots", !page.snapshots)
                    }
                    Switch {
                        text: T.tr("Separate home")
                        detail: T.tr("Keeps /home on its own")
                        checked: page.sepHome
                        onToggled: page.setLayout("home", !page.sepHome)
                    }
                    Switch {
                        text: T.tr("Backups")
                        detail: T.tr("A subvolume for backups")
                        checked: page.backups
                        onToggled: page.setLayout("backups", !page.backups)
                    }
                }
            }

            // encryption, and the boot files signed for Secure Boot
            Item {
                width: column.width
                height: page.rowH

                Switch {
                    id: encryptSwitch
                    text: T.tr("Encrypt the disk")
                    detail: T.tr("A passphrase at every start")
                    checked: page.encrypt
                    onToggled: page.setEncrypt(!page.encrypt)
                }
                Switch {
                    x: page.rightX - page.leftX
                    visible: Installer.signsBoot
                    text: T.tr("Prepare Secure Boot")
                    detail: T.tr("Signs the boot files")
                    checked: Installer.answers.secureBoot === true
                    onToggled: Installer.set("secureBoot", Installer.answers.secureBoot !== true)
                }
            }

            Item {
                id: passRow
                visible: page.encrypt
                width: column.width
                height: page.rowH + (passHint.visible ? passHint.height + Math.round(6 * page.u) : 0)

                LineField {
                    id: passField
                    width: page.halfW
                    height: page.rowH
                    unit: page.u
                    placeholder: T.tr("Passphrase")
                    secret: true
                    invalid: page.passError.length > 0
                    text: page.passphrase
                    onEdited: text => Installer.set("luksPassphrase", text)
                    onAccepted: confirmField.focusField()
                }
                LineField {
                    id: confirmField
                    x: page.rightX - page.leftX
                    width: page.host.span(5, 8)
                    height: page.rowH
                    unit: page.u
                    placeholder: T.tr("Once more")
                    secret: true
                    invalid: page.confirmError.length > 0
                    text: Installer.passphraseAgain
                    onEdited: text => Installer.passphraseAgain = text
                    onAccepted: page.host.next()
                }
                Label {
                    id: passHint
                    y: page.rowH + Math.round(6 * page.u)
                    width: column.width
                    visible: text.length > 0
                    text: [page.passError, page.confirmError].filter(s => s.length > 0).join(". ")
                    typeRole: "detail"
                    ink: Lithic.jasper
                    font.pixelSize: Math.round(12 * page.u)
                }
            }

            // the erase, held to confirm, whenever the bridge asks for it: the whole disk
            // when something is on it, alongside when an earlier Ryoku left partitions
            Item {
                id: eraseRow
                visible: page.needsAck
                width: column.width
                height: page.rowH

                HoldButton {
                    id: erase
                    width: Math.max(page.halfW, implicitWidth)
                    height: page.rowH
                    unit: page.u
                    tone: "jasper"
                    duration: 1400
                    text: page.strategy === "whole" ? T.tr("Hold to erase %1").arg(page.diskName)
                        : T.tr("Hold to free the earlier Ryoku partitions")
                    holdingText: T.tr("Keep holding")
                    doneText: page.strategy === "whole" ? T.tr("Everything on %1 will be erased").arg(page.diskName)
                        : T.tr("The earlier Ryoku partitions will be freed")
                    done: page.wipeConfirmed
                    onCompleted: {
                        Installer.set("wipeConfirmed", true);
                        // Return goes on from here: the page holds the keys again
                        page.forceActiveFocus();
                    }
                }
                TextLink {
                    x: Math.max(page.rightX - page.leftX, erase.width + Math.round(16 * page.u))
                    anchors.verticalCenter: parent.verticalCenter
                    unit: page.u
                    visible: page.wipeConfirmed
                    glyph: "undo"
                    text: T.tr("Undo")
                    onActivated: Installer.set("wipeConfirmed", false)
                }
                Label {
                    x: Math.max(page.rightX - page.leftX, erase.width + Math.round(16 * page.u))
                    anchors.verticalCenter: parent.verticalCenter
                    width: column.width - x
                    visible: !page.wipeConfirmed
                    text: page.strategy !== "whole" ? T.tr("Left behind by an earlier Ryoku install")
                        : page.existing.length > 0 ? T.tr("Erased: %1").arg(page.existing.join(", "))
                        : T.tr("Everything on it is erased")
                    typeRole: "detail"
                    ink: Lithic.fg3
                    font.pixelSize: Math.round(12 * page.u)
                    elide: Text.ElideRight
                }
            }
        }
    }

    // ───────────── controls ─────────────

    // two choices on one hairline, a sel plate gliding to the chosen one
    component Choice: Item {
        id: choice

        readonly property var options: [
            { id: "whole", label: T.tr("The whole disk"), ok: true },
            { id: "alongside", label: T.tr("Alongside"), ok: page.alongsidePossible }
        ]
        readonly property int current: page.strategy === "alongside" && page.alongsidePossible ? 1 : 0
        readonly property real cell: Math.floor(choice.width / 2)

        CutRect {
            anchors.fill: parent
            fill: "transparent"
            strokeWidth: 1
            strokeColor: Lithic.vein
            cut: Math.round(6 * page.u)
        }
        CutRect {
            x: choice.current * choice.cell + Math.round(3 * page.u)
            y: Math.round(3 * page.u)
            width: choice.cell - Math.round(6 * page.u)
            height: choice.height - Math.round(6 * page.u)
            fill: Lithic.sel
            cut: Math.round(4 * page.u)
            Behavior on x {
                NumberAnimation {
                    duration: Lithic.duration(360)
                    easing.type: Easing.BezierSpline
                    easing.bezierCurve: [0.65, 0, 0.35, 1, 1, 1]
                }
            }
        }
        Repeater {
            model: choice.options

            Item {
                id: cellItem
                required property var modelData
                required property int index
                readonly property bool picked: choice.current === cellItem.index

                x: cellItem.index * choice.cell
                width: choice.cell
                height: choice.height

                Magnet {
                    id: cellHover
                    label: cellItem.modelData.ok ? cellItem.modelData.label
                        : cellItem.modelData.label + "  " + page.alongsideReason
                }
                TapHandler {
                    enabled: cellItem.modelData.ok
                    onTapped: page.chooseStrategy(cellItem.modelData.id)
                }
                Label {
                    anchors.centerIn: parent
                    text: cellItem.modelData.label
                    typeRole: "label"
                    ink: cellItem.picked ? Lithic.onSel : !cellItem.modelData.ok ? Lithic.fg3
                        : cellHover.hovered ? Lithic.fg : Lithic.fg2
                    opacity: cellItem.modelData.ok ? 1 : 0.6
                    font.pixelSize: Math.round(13 * page.u)
                    font.weight: Font.Medium
                    elide: Text.ElideNone
                }
            }
        }
    }

    // a compact switch row, 34u: an 18u track, its words, and a quiet detail
    component Switch: Item {
        id: sw

        property string text: ""
        property string detail: ""
        property bool checked: false
        signal toggled()

        height: page.rowH
        width: swDetail.x + swDetail.width

        Magnet {
            id: swHover
            label: sw.text
        }
        TapHandler {
            onTapped: sw.toggled()
        }

        CutRect {
            id: track
            anchors.verticalCenter: parent.verticalCenter
            width: Math.round(32 * page.u)
            height: Math.round(18 * page.u)
            fill: sw.checked ? Lithic.sel : swHover.hovered ? Lithic.mix(Lithic.stone4, Lithic.fg, 0.08) : Lithic.stone4
            cut: Math.round(4 * page.u)
            Behavior on fill { ColorAnimation { duration: Lithic.duration(200) } }

            CutRect {
                anchors.verticalCenter: parent.verticalCenter
                width: Math.round(12 * page.u)
                height: width
                x: sw.checked ? track.width - width - Math.round(3 * page.u) : Math.round(3 * page.u)
                fill: sw.checked ? Lithic.onSel : Lithic.fg2
                cut: Math.round(3 * page.u)
                Behavior on x {
                    NumberAnimation {
                        duration: Lithic.duration(360)
                        easing.type: Easing.BezierSpline
                        easing.bezierCurve: [0.65, 0, 0.35, 1, 1, 1]
                    }
                }
            }
        }
        Label {
            id: swLabel
            x: Math.round(track.width + 14 * page.u)
            anchors.verticalCenter: parent.verticalCenter
            text: sw.text
            typeRole: "body"
            ink: Lithic.fg
            font.pixelSize: Math.round(13 * page.u)
            elide: Text.ElideNone
        }
        Label {
            id: swDetail
            x: Math.round(swLabel.x + swLabel.width + 14 * page.u)
            anchors.verticalCenter: parent.verticalCenter
            text: sw.detail
            typeRole: "detail"
            ink: Lithic.fg3
            font.pixelSize: Math.round(12 * page.u)
            elide: Text.ElideNone
        }
    }

    // one drive as a card to choose: a hairline frame, its model with the option's dot, the
    // device, size and bus in mono, what is on it (or why it cannot take Ryoku), and a thin
    // strip of how full it is. The chosen one carries tracking brackets
    component DriveCard: Item {
        id: dc

        required property int index
        property var drive: null
        activeFocusOnTab: !dc.small && page.host.current
        Accessible.role: Accessible.RadioButton
        Accessible.name: dc.drive ? dc.drive.dev + " " + (dc.drive.model || "") : ""
        Accessible.checked: dc.chosen
        Accessible.onPressAction: dc.choose()

        function choose() {
            if (dc.small || !dc.drive)
                return;
            page.chooseDisk(String(dc.drive.dev));
            if (Installer.nixos)
                diskConfirmation.focusField();
        }

        Keys.onPressed: event => {
            if (event.key === Qt.Key_Left || event.key === Qt.Key_Right) {
                const step = event.key === Qt.Key_Left ? -1 : 1;
                page.focusDrive(dc.index + step, step);
            } else if (event.key === Qt.Key_Return || event.key === Qt.Key_Enter || event.key === Qt.Key_Space) {
                if (!event.isAutoRepeat)
                    dc.choose();
            } else {
                return;
            }
            event.accepted = true;
        }

        readonly property bool chosen: dc.drive !== null && String(dc.drive.dev) === page.chosenDev
        readonly property bool small: dc.drive !== null && dc.drive.tooSmall === true
        readonly property bool locked: dc.drive !== null && dc.drive.bitlocker === true
        // USB enclosures report removable false, so the bridge's `external` decides; an
        // older bridge has only `removable`
        readonly property bool external: dc.drive !== null
            && (dc.drive.external !== undefined ? dc.drive.external === true : dc.drive.removable === true)
        readonly property var systems: dc.drive && dc.drive.existing && dc.drive.existing.length !== undefined
            ? Array.from(dc.drive.existing) : []
        readonly property real used: {
            if (!dc.drive || !dc.drive.parts)
                return 0;
            let s = 0;
            for (const p of Array.from(dc.drive.parts))
                s += Number(p.sizeBytes) || 0;
            return Math.max(0, Math.min(1, s / Math.max(1, Number(dc.drive.sizeBytes) || 0)));
        }
        readonly property string bus: dc.drive ? String(dc.drive.bus || dc.drive.tran || "") : ""
        readonly property real pad: Math.round(14 * page.u)

        height: Math.round(88 * page.u)

        Magnet {
            id: dcHover
            label: dc.small ? T.tr("Too small for Ryoku") : String(dc.drive ? dc.drive.model || dc.drive.dev : "")
            cursorShape: dc.small ? Qt.ArrowCursor : Qt.PointingHandCursor
        }
        TapHandler {
            enabled: !dc.small
            onTapped: dc.choose()
        }

        CutRect {
            anchors.fill: parent
            fill: "transparent"
            strokeWidth: 1
            strokeColor: dc.activeFocus ? Lithic.sel : dcHover.hovered && !dc.small ? Lithic.fg3 : Lithic.vein
            cut: Math.round(6 * page.u)
        }
        Brackets {
            anchors.fill: parent
            outset: Math.round(5 * page.u)
            arm: Math.round(10 * page.u)
            line: Math.max(1, Math.round(1.25 * page.u))
            color: Lithic.sel
            opacity: dc.chosen ? 1 : 0
            Behavior on opacity { NumberAnimation { duration: Lithic.duration(240) } }
        }

        Column {
            x: dc.pad
            y: Math.round(12 * page.u)
            width: dc.width - dc.pad * 2
            spacing: Math.round(5 * page.u)
            opacity: dc.small ? 0.55 : 1

            Item {
                width: parent.width
                height: Math.round(18 * page.u)

                Rectangle {
                    id: dcDot
                    anchors.verticalCenter: parent.verticalCenter
                    width: Math.round(8 * page.u)
                    height: width
                    radius: width / 2
                    color: dc.chosen ? Lithic.sel : "transparent"
                    border.width: 1
                    border.color: dc.chosen ? Lithic.sel : Lithic.fg3
                }
                Label {
                    x: Math.round(dcDot.width + 10 * page.u)
                    anchors.verticalCenter: parent.verticalCenter
                    width: parent.width - x
                    text: dc.drive ? String(dc.drive.model || dc.drive.dev) : ""
                    typeRole: "body"
                    ink: dc.chosen ? Lithic.fg : Lithic.fg2
                    font.pixelSize: Math.round(13 * page.u)
                    font.weight: Font.Medium
                    elide: Text.ElideRight
                }
            }
            Text {
                width: parent.width
                elide: Text.ElideRight
                text: dc.drive ? [String(dc.drive.dev || "").replace("/dev/", ""), String(dc.drive.sizeLabel || ""),
                    dc.bus, dc.external ? (dc.bus === "" || dc.bus.toLowerCase() === "usb" ? "USB" : T.tr("External")) : ""]
                    .map(s => s.toUpperCase())
                    .filter((s, i, all) => s.length > 0 && all.indexOf(s) === i).join("  ") : ""
                color: Lithic.fg3
                font.family: Lithic.font.mono
                font.pixelSize: Math.max(7, Math.round(10 * page.u))
            }
            Label {
                width: parent.width
                text: dc.small ? T.tr("Too small for Ryoku, it needs %1 GiB").arg(Installer.nixos ? 40 : 32)
                    : dc.locked ? T.tr("BitLocker is on. Keep its recovery key at hand")
                    : [dc.external ? T.tr("External drive") : "",
                        dc.systems.length > 0 ? page.sentence(dc.systems.join(", ")) : T.tr("Nothing on it yet")]
                        .filter(s => s.length > 0).join(". ")
                typeRole: "detail"
                ink: dc.small || dc.locked ? Lithic.amber : Lithic.fg3
                font.pixelSize: Math.round(12 * page.u)
                elide: Text.ElideRight
            }
        }

        // how full it is now
        Rectangle {
            x: dc.pad
            y: dc.height - Math.round(12 * page.u)
            width: dc.width - dc.pad * 2
            height: Math.max(2, Math.round(3 * page.u))
            color: Lithic.vein

            Rectangle {
                width: Math.round(parent.width * dc.used)
                height: parent.height
                color: dc.chosen ? Lithic.sel : Lithic.fg3
            }
        }
    }

    // a size with less and more on either side of its value, 34u
    component Stepper: Item {
        id: st

        property string label: ""
        property real value: 0
        property var range: null
        property string key: ""
        property string noneText: ""

        readonly property real lo: st.range ? Number(st.range.min) || 0 : 0
        readonly property real hi: st.range ? Number(st.range.max) || 0 : 0

        width: page.halfW
        height: page.rowH

        Label {
            anchors.verticalCenter: parent.verticalCenter
            text: st.label
            typeRole: "body"
            ink: Lithic.fg
            font.pixelSize: Math.round(13 * page.u)
            elide: Text.ElideNone
        }
        Item {
            id: box
            anchors.right: parent.right
            width: Math.round(160 * page.u)
            height: parent.height

            CutRect {
                anchors.fill: parent
                fill: "transparent"
                strokeWidth: 1
                strokeColor: Lithic.vein
                cut: Math.round(6 * page.u)
            }
            StepCell {
                glyph: "remove"
                label: T.tr("%1 smaller").arg(st.label)
                enabled: st.range !== null && st.value > st.lo
                onActivated: page.stepLayout(st.key, st.range, -1)
            }
            Text {
                anchors.centerIn: parent
                text: st.value === 0 && st.noneText.length > 0 ? st.noneText : st.value + " GiB"
                color: Lithic.fg
                font.family: Lithic.font.mono
                font.pixelSize: Math.max(8, Math.round(12 * page.u))
            }
            StepCell {
                anchors.right: parent.right
                glyph: "add"
                label: T.tr("%1 larger").arg(st.label)
                enabled: st.range !== null && st.value < st.hi
                onActivated: page.stepLayout(st.key, st.range, 1)
            }
        }
    }

    component StepCell: Item {
        id: cell
        property string glyph: ""
        property string label: ""
        signal activated()

        width: page.rowH
        height: page.rowH
        opacity: cell.enabled ? 1 : 0.35

        Magnet {
            id: cellHover
            label: cell.label
            enabled: cell.enabled
        }
        TapHandler {
            enabled: cell.enabled
            onTapped: cell.activated()
        }
        Glyph {
            anchors.centerIn: parent
            name: cell.glyph
            size: 16
            ink: cellHover.hovered ? Lithic.sel : Lithic.fg2
        }
    }
}
