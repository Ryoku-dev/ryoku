pragma ComponentBehavior: Bound

import QtQuick
import Lithic
import "../core"
import "../parts"
import "../parts/accounts.js" as Accounts

// chapter 10, 人, optional: everyone else who will use this machine. On the left a blank
// identity card in the Account card's language, written in place: full name, account name,
// a role (Administrator can change the system with sudo, Standard cannot) and a password
// twice, then added to the roster. On the right the roster as small ID cards, the first
// administrator from the Account chapter first; a card's role tag flips the role, its cross
// removes it. Under the roster the root account: locked (administrators use sudo) or its own
// password. Answers: people [{username, fullName, role, password}], rootMode, rootPassword
Item {
    id: page

    required property var host
    required property int panelIndex
    property string kanji: "人"
    property string title: T.tr("People")
    property string lead: T.tr("Everyone else who will use this machine")
    // an optional chapter: Skip until something was done here
    readonly property string nextLabel: page.engaged ? T.tr("Continue") : T.tr("Skip")
    property bool ownsNext: false
    property string art: ""

    focus: true

    readonly property real u: page.host.unit
    readonly property var a: Installer.answers || ({})
    readonly property var f: Installer.facts || ({})
    readonly property var tr: s => T.tr(s)
    readonly property real minPassword: page.f.limits && page.f.limits.minPassword ? page.f.limits.minPassword : 0
    readonly property var people: Accounts.people(page.a)
    readonly property string mainName: String(page.a.username || "")
    readonly property string rootMode: String(page.a.rootMode || "locked") === "password" ? "password" : "locked"
    // the card holds at most twelve: the first administrator and eleven more
    readonly property int maxPeople: 11

    // ───────────── the draft card ─────────────

    property string draftFullName: ""
    property string draftUser: ""
    property bool draftUserOwn: false
    property string draftRole: "standard"
    property string draftPass: ""
    property string draftAgain: ""
    property var dirty: ({})
    property string focusKey: ""
    // the root password's second field
    // starts as the stored password (a page reloaded after both fields matched), then the
    // reader's own: never a binding, or typing the first would fill the second
    property string rootAgain: ""
    property bool rootDirty: false

    readonly property bool draftStarted: page.draftFullName.length > 0 || page.draftUser.length > 0
        || page.draftPass.length > 0 || page.draftAgain.length > 0
    readonly property var takenNames: [page.mainName].concat(page.people.map(p => String(p.username || "")))
    readonly property string fullNameError: Accounts.fullNameError(page.draftFullName, page.tr)
    readonly property string userError: Accounts.usernameError(page.draftUser, page.takenNames, page.tr)
    readonly property string passError: Accounts.passwordError(page.draftPass, page.minPassword, page.tr)
    readonly property string againError: page.passError.length === 0
        ? Accounts.confirmError(page.draftPass, page.draftAgain, page.tr) : ""
    readonly property string draftProblem: page.people.length >= page.maxPeople
        ? T.tr("Twelve people is the most the installer adds; add more after the install.")
        : page.fullNameError || page.userError || page.passError || page.againError
    readonly property bool canAdd: page.draftProblem.length === 0

    readonly property string rootError: page.rootMode !== "password" ? ""
        : Accounts.passwordError(page.a.rootPassword, page.minPassword, page.tr)
            || Accounts.confirmError(page.a.rootPassword, page.rootAgain, page.tr)

    readonly property bool engaged: page.people.length > 0 || page.rootMode === "password" || page.draftStarted

    readonly property string problem: page.draftStarted
        ? T.tr("Add this person, or clear the card.")
        : page.rootError.length > 0 ? T.tr("Root password: ") + page.rootError : ""

    onProblemChanged: page._publish()
    Component.onCompleted: {
        page.rootAgain = String(page.a.rootPassword || "");
        page._publish();
    }

    function _publish() {
        page.host.blockNext = page.problem.length > 0;
        page.host.nextHint = page.problem;
    }

    function enter() {
        page._publish();
        head.enter();
        arrive.restart();
        if (Lithic.reduceMotion)
            arrive.complete();
    }

    function leave() {
    }

    function beforeNext() {
        page.rootDirty = true;
        return page.problem.length === 0;
    }

    function shown(key, error) {
        return page.dirty[key] === true ? error : "";
    }

    function touch(key) {
        if (page.dirty[key] === true)
            return;
        const next = Object.assign({}, page.dirty);
        next[key] = true;
        page.dirty = next;
    }

    function setFullName(text) {
        page.touch("fullName");
        page.draftFullName = text;
        if (!page.draftUserOwn)
            page.draftUser = Accounts.suggest(text);
    }

    function setUser(text) {
        page.touch("user");
        page.draftUserOwn = text.length > 0;
        page.draftUser = text;
    }

    function clearDraft() {
        page.draftFullName = "";
        page.draftUser = "";
        page.draftUserOwn = false;
        page.draftPass = "";
        page.draftAgain = "";
        page.draftRole = "standard";
        page.dirty = ({});
    }

    function add() {
        if (!page.canAdd) {
            page.dirty = { fullName: true, user: true, pass: true, again: true };
            return;
        }
        const next = page.people.slice();
        next.push({
            username: page.draftUser,
            fullName: page.draftFullName.trim(),
            role: page.draftRole === "admin" ? "admin" : "standard",
            password: page.draftPass
        });
        Installer.set("people", next);
        page.clearDraft();
        fullNameField.focusField();
    }

    function remove(i) {
        const next = page.people.slice();
        next.splice(i, 1);
        Installer.set("people", next);
    }

    function flipRole(i) {
        const next = page.people.slice();
        const p = Object.assign({}, next[i]);
        p.role = p.role === "admin" ? "standard" : "admin";
        next[i] = p;
        Installer.set("people", next);
    }

    function setRootMode(mode) {
        Installer.set("rootMode", mode);
        if (mode !== "password") {
            Installer.set("rootPassword", "");
            page.rootAgain = "";
            page.rootDirty = false;
        } else {
            Qt.callLater(() => rootPassField.focusField());
        }
    }

    readonly property string help: {
        switch (page.focusKey) {
        case "fullName":
            return T.tr("Shown on the login screen. Optional.");
        case "user":
            return T.tr("Their login: lowercase letters, digits, _ and -, starting with a letter.");
        case "pass":
            return T.tr("They can change it after the first login.");
        case "again":
            return T.tr("The same password again.");
        case "root":
            return T.tr("Root logs in only for rescue; everyday changes go through sudo.");
        }
        return page.draftRole === "admin"
            ? T.tr("An administrator can install software and change the system with sudo.")
            : T.tr("A standard account uses the machine but cannot change the system.");
    }

    // ───────────── the grid ─────────────

    readonly property real cardW: page.host.span(1, 5)
    readonly property real cardH: Math.round(370 * page.u)
    readonly property real rowH: Math.round(34 * page.u)
    readonly property real cardTop: {
        const step = page.host.baseStep;
        return Math.round((head.y + head.height + 48 * page.u) / step) * step;
    }

    // ───────────── arrival ─────────────

    property real cardIn: Lithic.reduceMotion ? 1 : 0
    property real rosterIn: Lithic.reduceMotion ? 1 : 0
    property real rootIn: Lithic.reduceMotion ? 1 : 0

    ParallelAnimation {
        id: arrive
        SequentialAnimation {
            PropertyAction { target: page; property: "cardIn"; value: 0 }
            PauseAnimation { duration: 120 }
            NumberAnimation {
                target: page; property: "cardIn"; to: 1; duration: 420
                easing.type: Easing.BezierSpline; easing.bezierCurve: [0.16, 1, 0.3, 1, 1, 1]
            }
        }
        SequentialAnimation {
            PropertyAction { target: page; property: "rosterIn"; value: 0 }
            PauseAnimation { duration: 180 }
            NumberAnimation {
                target: page; property: "rosterIn"; to: 1; duration: 640
                easing.type: Easing.Linear
            }
        }
        SequentialAnimation {
            PropertyAction { target: page; property: "rootIn"; value: 0 }
            PauseAnimation { duration: 290 }
            NumberAnimation {
                target: page; property: "rootIn"; to: 1; duration: 420
                easing.type: Easing.BezierSpline; easing.bezierCurve: [0.16, 1, 0.3, 1, 1, 1]
            }
        }
    }

    // ───────────── left: the head and the blank card ─────────────

    ChapterHead {
        id: head
        x: page.host.col(1)
        y: page.host.safeTop
        width: page.host.span(1, 6)
        unit: page.u
        number: page.panelIndex + 1
        kanji: page.kanji
        title: page.title
        lead: page.lead
    }

    IdCard {
        id: card
        x: page.host.col(1)
        y: page.cardTop + Math.round((1 - page.cardIn) * 16 * page.u)
        width: page.cardW
        height: page.cardH
        opacity: page.cardIn
        unit: page.u
        ambient: page.host.ambient
        initials: Accounts.initials(page.draftFullName, page.draftUser)
        tag: page.draftRole === "admin" ? T.tr("ADMINISTRATOR") : T.tr("STANDARD")
        tagAccent: page.draftRole === "admin"
        serial: T.tr("CARD") + " " + ("0" + (page.people.length + 2)).slice(-2)
        line1: "RYK<<" + (page.draftFullName.trim().length > 0
            ? page.draftFullName.trim().split(/\s+/).join("<<") : page.draftUser)
        line2: [page.draftUser, String(page.a.hostname || "ryoku"),
            page.draftRole === "admin" ? "ADMIN" : "STANDARD",
            String(Look.version).replace(/\./g, "<")].join("<<")

        Column {
            id: fields
            width: parent.width
            // three 48u rows in the 160u beside the photo slot
            spacing: Math.round(8 * page.u)

            InlineField {
                id: fullNameField
                width: fields.width
                unit: page.u
                label: T.tr("Full name")
                placeholder: "Grace Hopper"
                pixelSize: Math.round(22 * page.u)
                text: page.draftFullName
                error: page.fullNameError
                onEdited: text => page.setFullName(text)
                onAccepted: userField.focusField()
                onEditingChanged: if (editing) page.focusKey = "fullName"
            }

            Row {
                width: fields.width
                spacing: Math.round(20 * page.u)

                InlineField {
                    id: userField
                    width: Math.round((fields.width - parent.spacing) / 2)
                    unit: page.u
                    label: page.draftUserOwn ? T.tr("Username") : T.tr("Username, from the name")
                    placeholder: "grace"
                    mono: true
                    maximumLength: 32
                    text: page.draftUser
                    error: page.draftUser.length > 0 ? page.userError : page.shown("user", page.userError)
                    onEdited: text => page.setUser(text)
                    onAccepted: passField.focusField()
                    onEditingChanged: {
                        if (editing)
                            page.focusKey = "user";
                        else if (page.draftStarted)
                            page.touch("user");
                    }
                }

                // the role: two cells on one 34u line under its name
                Item {
                    id: roleBox
                    width: fields.width - userField.width - parent.spacing
                    height: userField.height

                    Text {
                        height: Math.round(14 * page.u)
                        text: T.tr("Role")
                        color: Lithic.fg3
                        font.family: Lithic.font.sans
                        font.pixelSize: Math.round(10 * page.u)
                        renderType: Text.NativeRendering
                    }

                    Row {
                        y: Math.round(14 * page.u) + Math.round(4 * page.u)
                        width: roleBox.width
                        height: page.rowH - Math.round(8 * page.u)
                        spacing: Math.round(6 * page.u)

                        Repeater {
                            model: [
                                { id: "admin", label: T.tr("Administrator") },
                                { id: "standard", label: T.tr("Standard") }
                            ]

                            Item {
                                id: cell
                                required property var modelData
                                readonly property bool on: page.draftRole === cell.modelData.id
                                width: Math.round((roleBox.width - Math.round(6 * page.u)) / 2)
                                height: parent.height

                                Magnet {
                                    id: cellMagnet
                                    label: ""
                                }
                                TapHandler {
                                    onTapped: page.draftRole = cell.modelData.id
                                }

                                CutRect {
                                    anchors.fill: parent
                                    cut: Math.round(5 * page.u)
                                    fill: cell.on ? Lithic.alpha(Lithic.sel, 0.16) : "transparent"
                                    strokeWidth: 1
                                    strokeColor: cell.on ? Lithic.sel : cellMagnet.hovered ? Lithic.fg3 : Lithic.vein
                                }
                                Text {
                                    anchors.centerIn: parent
                                    text: cell.modelData.label
                                    color: cell.on ? Lithic.sel : cellMagnet.hovered ? Lithic.fg : Lithic.fg2
                                    font.family: Lithic.font.sans
                                    font.pixelSize: Math.round(12 * page.u)
                                    renderType: Text.NativeRendering
                                }
                            }
                        }
                    }
                }
            }

            Row {
                width: fields.width
                spacing: Math.round(20 * page.u)

                InlineField {
                    id: passField
                    width: Math.round((fields.width - parent.spacing) / 2)
                    unit: page.u
                    label: T.tr("Password")
                    secret: true
                    text: page.draftPass
                    error: page.shown("pass", page.passError)
                    onEdited: text => {
                        page.touch("pass");
                        page.draftPass = text;
                    }
                    onAccepted: againField.focusField()
                    onEditingChanged: if (editing) page.focusKey = "pass"
                }

                InlineField {
                    id: againField
                    width: fields.width - passField.width - parent.spacing
                    unit: page.u
                    label: T.tr("Again")
                    secret: true
                    text: page.draftAgain
                    error: page.shown("again", page.againError)
                    onEdited: text => {
                        page.draftAgain = text;
                        if (text === page.draftPass)
                            page.touch("again");
                    }
                    onAccepted: {
                        page.touch("again");
                        page.add();
                    }
                    onEditingChanged: {
                        if (editing)
                            page.focusKey = "again";
                        else if (page.draftAgain.length > 0)
                            page.touch("again");
                    }
                }
            }
        }
    }

    // under the card: add it, or clear it, and what the field being written is for
    Row {
        id: actions
        x: page.host.col(1)
        y: card.y + card.height + Math.round(24 * page.u)
        height: page.rowH
        spacing: Math.round(18 * page.u)
        opacity: page.cardIn

        Item {
            id: addButton
            width: addLabel.implicitWidth + Math.round(40 * page.u)
            height: page.rowH
            opacity: page.canAdd ? 1 : 0.5

            Magnet {
                id: addMagnet
                label: ""
            }
            TapHandler {
                onTapped: page.add()
            }

            CutRect {
                anchors.fill: parent
                cut: Math.round(6 * page.u)
                fill: Lithic.alpha(Lithic.sel, addMagnet.hovered && page.canAdd ? 0.16 : 0)
                strokeWidth: 1
                strokeColor: Lithic.sel
            }
            Text {
                id: addLabel
                anchors.centerIn: parent
                text: T.tr("Add to this machine")
                color: Lithic.sel
                font.family: Lithic.font.sans
                font.pixelSize: Math.round(13 * page.u)
                font.weight: Font.Medium
                renderType: Text.NativeRendering
            }
        }

        Item {
            id: clearButton
            visible: page.draftStarted
            width: clearLabel.implicitWidth + Math.round(12 * page.u)
            height: page.rowH

            Magnet {
                id: clearMagnet
                label: ""
            }
            TapHandler {
                onTapped: page.clearDraft()
            }
            Text {
                id: clearLabel
                anchors.centerIn: parent
                text: T.tr("Clear the card")
                color: clearMagnet.hovered ? Lithic.fg : Lithic.fg2
                font.family: Lithic.font.sans
                font.pixelSize: Math.round(13 * page.u)
                renderType: Text.NativeRendering
            }
        }
    }

    Text {
        x: page.host.col(1)
        y: actions.y + actions.height + Math.round(12 * page.u)
        width: page.cardW
        opacity: page.cardIn
        text: page.help
        color: Lithic.fg2
        font.family: Lithic.font.sans
        font.pixelSize: Math.round(13 * page.u)
        wrapMode: Text.Wrap
        renderType: Text.NativeRendering
    }

    // ───────────── right: the roster ─────────────

    readonly property int slots: page.people.length + 1 <= 8 ? 8 : 12
    readonly property int rosterColumns: page.slots === 8 ? 2 : 3
    readonly property real slotGap: Math.round(12 * page.u)
    readonly property real slotW: Math.floor((page.host.span(7, 12) - page.slotGap * (page.rosterColumns - 1)) / page.rosterColumns)
    readonly property real slotH: Math.floor((page.cardH - page.slotGap * 3) / 4)
    readonly property int admins: 1 + page.people.filter(p => p.role === "admin").length

    Item {
        id: rosterHead
        x: page.host.col(7)
        y: page.cardTop - Math.round(28 * page.u)
        width: page.host.span(7, 12)
        height: Math.round(16 * page.u)
        opacity: Math.min(1, page.rosterIn * 3)

        Text {
            anchors.verticalCenter: parent.verticalCenter
            text: T.tr("On this machine")
            color: Lithic.fg3
            font.family: Lithic.font.sans
            font.pixelSize: Math.round(12 * page.u)
            renderType: Text.NativeRendering
        }
        Text {
            anchors.right: parent.right
            anchors.verticalCenter: parent.verticalCenter
            text: (page.people.length + 1) + " " + (page.people.length === 0 ? T.tr("PERSON") : T.tr("PEOPLE"))
                + "   " + page.admins + " " + T.tr("ADMIN")
            color: Lithic.fg2
            font.family: Lithic.font.mono
            font.pixelSize: Math.round(10 * page.u)
            font.letterSpacing: Math.round(1 * page.u)
            renderType: Text.NativeRendering
        }
    }

    Item {
        id: roster
        x: page.host.col(7)
        y: page.cardTop
        width: page.host.span(7, 12)
        height: page.cardH

        Repeater {
            model: page.slots

            Item {
                id: slot
                required property int index
                // 0 is the first administrator, then the people, then empty places
                readonly property bool isMain: slot.index === 0
                readonly property var person: slot.index > 0 && slot.index <= page.people.length
                    ? page.people[slot.index - 1] : null
                readonly property bool filled: slot.isMain || slot.person !== null
                readonly property string username: slot.isMain ? page.mainName : slot.person ? String(slot.person.username || "") : ""
                readonly property string fullName: slot.isMain ? String(page.a.fullName || "").trim()
                    : slot.person ? String(slot.person.fullName || "").trim() : ""
                readonly property bool admin: slot.isMain || (slot.person !== null && slot.person.role === "admin")
                readonly property real shown: Math.max(0, Math.min(1, (page.rosterIn - slot.index * 0.045) / 0.5))

                x: (slot.index % page.rosterColumns) * (page.slotW + page.slotGap)
                y: Math.floor(slot.index / page.rosterColumns) * (page.slotH + page.slotGap)
                width: page.slotW
                height: page.slotH
                opacity: slot.filled ? 1 - Math.pow(1 - slot.shown, 3) : slot.shown * 0.9

                // an empty place: faint brackets, the first one says so
                Brackets {
                    visible: !slot.filled
                    anchors.fill: parent
                    arm: Math.round(8 * page.u)
                    line: 1
                    color: Lithic.vein
                }
                Text {
                    visible: !slot.filled && slot.index === page.people.length + 1
                    anchors.centerIn: parent
                    text: page.people.length === 0 ? T.tr("No one else yet") : T.tr("Room for more")
                    color: Lithic.fg3
                    font.family: Lithic.font.sans
                    font.pixelSize: Math.round(12 * page.u)
                    renderType: Text.NativeRendering
                }

                // a filled place: a small ID card
                CutRect {
                    visible: slot.filled
                    anchors.fill: parent
                    cut: Math.round(10 * page.u)
                    fill: Lithic.planes().card
                    strokeWidth: 1
                    strokeColor: Lithic.vein
                }

                Item {
                    id: face
                    visible: slot.filled
                    x: Math.round(14 * page.u)
                    anchors.verticalCenter: parent.verticalCenter
                    width: Math.round(44 * page.u)
                    height: Math.round(52 * page.u)

                    Brackets {
                        anchors.fill: parent
                        arm: Math.round(6 * page.u)
                        line: 1
                        color: Lithic.fg3
                    }
                    DotText {
                        anchors.centerIn: parent
                        text: Accounts.initials(slot.fullName, slot.username) || "?"
                        pixelSize: Math.round(20 * page.u)
                        pitch: Math.max(1.5, Math.round(2 * page.u))
                        ink: Lithic.fg
                        accent: Lithic.sel
                    }
                }

                Column {
                    visible: slot.filled
                    x: face.x + face.width + Math.round(14 * page.u)
                    anchors.verticalCenter: parent.verticalCenter
                    width: slot.width - x - Math.round(40 * page.u)
                    spacing: Math.round(4 * page.u)

                    Text {
                        width: parent.width
                        text: slot.fullName.length > 0 ? slot.fullName : slot.username
                        color: Lithic.fg
                        font.family: Lithic.font.sans
                        font.pixelSize: Math.round(13 * page.u)
                        font.weight: Font.Medium
                        elide: Text.ElideRight
                        renderType: Text.NativeRendering
                    }
                    Text {
                        width: parent.width
                        text: slot.username + (slot.isMain ? "  ·  " + T.tr("first administrator") : "")
                        color: Lithic.fg3
                        font.family: Lithic.font.mono
                        font.pixelSize: Math.round(10 * page.u)
                        elide: Text.ElideRight
                        renderType: Text.NativeRendering
                    }

                    // the role, a stamp; on an added person it flips the role
                    Item {
                        id: roleTag
                        width: roleText.implicitWidth + Math.round(10 * page.u)
                        height: Math.round(16 * page.u)

                        Magnet {
                            id: roleMagnet
                            enabled: !slot.isMain && slot.person !== null
                            label: slot.admin ? T.tr("Make standard") : T.tr("Make administrator")
                        }
                        TapHandler {
                            enabled: !slot.isMain && slot.person !== null
                            onTapped: page.flipRole(slot.index - 1)
                        }

                        Rectangle {
                            anchors.fill: parent
                            color: roleMagnet.hovered ? Lithic.alpha(Lithic.sel, 0.12) : "transparent"
                            border.width: 1
                            border.color: slot.admin ? Lithic.alpha(Lithic.sel, 0.7) : Lithic.vein
                        }
                        Text {
                            id: roleText
                            anchors.centerIn: parent
                            text: slot.admin ? T.tr("ADMINISTRATOR") : T.tr("STANDARD")
                            color: slot.admin ? Lithic.sel : Lithic.fg2
                            font.family: Lithic.font.mono
                            font.pixelSize: Math.round(9 * page.u)
                            font.letterSpacing: Math.round(1 * page.u)
                            renderType: Text.NativeRendering
                        }
                    }
                }

                // remove an added person; the first administrator goes back to Account instead
                Item {
                    id: endMark
                    visible: slot.filled
                    anchors.right: parent.right
                    anchors.rightMargin: Math.round(8 * page.u)
                    anchors.top: parent.top
                    anchors.topMargin: Math.round(6 * page.u)
                    width: Math.round(26 * page.u)
                    height: Math.round(26 * page.u)

                    Magnet {
                        id: endMagnet
                        enabled: endMark.visible
                        label: slot.isMain ? T.tr("Change on Account") : T.tr("Remove")
                    }
                    TapHandler {
                        onTapped: {
                            if (slot.isMain)
                                page.host.go(page.host.pageIds.indexOf("account"));
                            else
                                page.remove(slot.index - 1);
                        }
                    }
                    Text {
                        anchors.centerIn: parent
                        text: slot.isMain ? "edit" : "close"
                        color: endMagnet.hovered ? (slot.isMain ? Lithic.sel : Lithic.jasper) : Lithic.fg3
                        font.family: Lithic.font.icons
                        font.pixelSize: Math.round(15 * page.u)
                        renderType: Text.NativeRendering
                    }
                }
            }
        }
    }

    // ───────────── right, under the roster: the root account ─────────────

    Column {
        id: rootBlock
        x: page.host.col(7)
        y: page.cardTop + page.cardH + Math.round(24 * page.u) + Math.round((1 - page.rootIn) * 12 * page.u)
        width: page.host.span(7, 12)
        opacity: page.rootIn

        Item {
            width: rootBlock.width
            height: Math.round(22 * page.u)

            Text {
                anchors.verticalCenter: parent.verticalCenter
                text: T.tr("Root account")
                color: Lithic.fg3
                font.family: Lithic.font.sans
                font.pixelSize: Math.round(12 * page.u)
                renderType: Text.NativeRendering
            }
        }

        Rectangle {
            width: rootBlock.width
            height: 1
            color: Lithic.vein
        }

        Repeater {
            model: [
                { id: "locked", label: T.tr("Locked"), detail: T.tr("recommended: administrators use sudo") },
                { id: "password", label: T.tr("Its own password"), detail: T.tr("for rescue logins as root") }
            ]

            Item {
                id: option
                required property var modelData
                readonly property bool on: page.rootMode === option.modelData.id
                width: rootBlock.width
                height: page.rowH

                Magnet {
                    id: optionMagnet
                    label: ""
                }
                TapHandler {
                    onTapped: page.setRootMode(option.modelData.id)
                }

                Rectangle {
                    anchors.fill: parent
                    anchors.bottomMargin: 1
                    color: Lithic.alpha(Lithic.fg, optionMagnet.hovered ? 0.05 : 0)
                }

                Rectangle {
                    x: Math.round(4 * page.u)
                    anchors.verticalCenter: parent.verticalCenter
                    width: Math.round(6 * page.u)
                    height: width
                    radius: width / 2
                    color: option.on ? Lithic.sel : "transparent"
                    border.width: option.on ? 0 : 1
                    border.color: optionMagnet.hovered ? Lithic.fg2 : Lithic.fg3
                }
                Text {
                    id: optionLabel
                    x: Math.round(22 * page.u)
                    anchors.verticalCenter: parent.verticalCenter
                    text: option.modelData.label
                    color: option.on ? Lithic.sel : Lithic.fg
                    font.family: Lithic.font.sans
                    font.pixelSize: Math.round(13 * page.u)
                    renderType: Text.NativeRendering
                }
                Text {
                    anchors.left: optionLabel.right
                    anchors.leftMargin: Math.round(12 * page.u)
                    anchors.verticalCenter: parent.verticalCenter
                    text: option.modelData.detail
                    color: Lithic.fg3
                    font.family: Lithic.font.sans
                    font.pixelSize: Math.round(12 * page.u)
                    renderType: Text.NativeRendering
                }
                Rectangle {
                    anchors.bottom: parent.bottom
                    width: parent.width
                    height: 1
                    color: Lithic.vein
                }
            }
        }

        Item {
            width: rootBlock.width
            height: Math.round(10 * page.u)
            visible: page.rootMode === "password"
        }

        Row {
            visible: page.rootMode === "password"
            width: rootBlock.width
            spacing: Math.round(20 * page.u)

            InlineField {
                id: rootPassField
                width: Math.round((rootBlock.width - parent.spacing) / 2)
                unit: page.u
                label: T.tr("Root password")
                secret: true
                text: String(page.a.rootPassword || "")
                error: page.rootDirty ? Accounts.passwordError(page.a.rootPassword, page.minPassword, page.tr) : ""
                onEdited: text => Installer.set("rootPassword", text)
                onAccepted: rootAgainField.focusField()
                onEditingChanged: if (editing) page.focusKey = "root"
            }
            InlineField {
                id: rootAgainField
                width: rootBlock.width - rootPassField.width - parent.spacing
                unit: page.u
                label: T.tr("Again")
                secret: true
                text: page.rootAgain
                error: page.rootDirty && String(page.a.rootPassword || "").length > 0
                    ? Accounts.confirmError(page.a.rootPassword, page.rootAgain, page.tr) : ""
                onEdited: text => page.rootAgain = text
                onAccepted: page.rootDirty = true
                onEditingChanged: {
                    if (editing)
                        page.focusKey = "root";
                    else if (page.rootAgain.length > 0)
                        page.rootDirty = true;
                }
            }
        }
    }
}
