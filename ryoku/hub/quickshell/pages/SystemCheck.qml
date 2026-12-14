pragma ComponentBehavior: Bound

import QtQuick
import Lithic
import Ryoku.Ui.Singletons
import "../Singletons"
import "../components"
import "../components/check"
import "../schema/system-check.js" as Schema

// what `ryoku doctor` found, repaired from here or worked through with Doctor in Ryoni
Item {
    id: root

    required property var hub

    CheckRun { id: run }

    function focusRow(rowId) {
        if (page.sectionOfRow(rowId)) {
            page.focusRow(rowId);
            return;
        }
        var row = Schema.rows.find(r => r.id === rowId);
        page.focusRow(row ? row.section : rowId);
    }

    // a result from days ago says little, so opening the page looks again
    Connections {
        target: run
        function onLoadedChanged() {
            if (Date.now() - run.at > 24 * 3600 * 1000)
                run.check();
        }
    }

    property double now: Date.now()
    Timer {
        interval: 30000
        repeat: true
        running: root.visible
        triggeredOnStart: true
        onTriggered: root.now = Date.now()
    }
    function ago(ms) {
        var m = Math.floor((Math.max(root.now, ms) - ms) / 60000);
        if (m < 1)
            return I18n.tr("just now");
        if (m < 60)
            return m === 1 ? I18n.tr("a minute ago") : I18n.tr("%1 minutes ago").arg(m);
        var h = Math.floor(m / 60);
        if (h < 24)
            return h === 1 ? I18n.tr("an hour ago") : I18n.tr("%1 hours ago").arg(h);
        var d = Math.floor(h / 24);
        return d === 1 ? I18n.tr("a day ago") : I18n.tr("%1 days ago").arg(d);
    }

    readonly property string headline: run.running ? (run.repairing ? I18n.tr("Repairing.") : I18n.tr("Looking over this computer."))
        : run.at === 0 ? I18n.tr("This computer has not been checked yet.")
        : run.open.length === 0 ? I18n.tr("Everything looks fine.")
        : run.open.length === 1 ? I18n.tr("One thing needs a look.")
        : I18n.tr("%1 things need a look.").arg(run.open.length)
    readonly property string proof: run.at === 0 ? ""
        : I18n.tr("%1 checks. Checked %2.").arg(run.findings.length).arg(root.ago(run.at))
    readonly property string outcome: run.running || run.repaired + run.remaining === 0 ? ""
        : run.remaining === 0 ? I18n.tr("Repaired: %1.").arg(run.repaired)
        : I18n.tr("Repaired: %1. Still open: %2.").arg(run.repaired).arg(run.remaining)

    SettingsPage {
        id: page
        anchors.fill: parent
        hub: root.hub
        pageId: "system-check"
        schema: ({
            title: Schema.title, lead: Schema.lead, sections: Schema.sections, related: Schema.related,
            rows: Schema.rows.map(r => r.id !== "report" ? r : Object.assign({}, r, {
                command: ["kitty", "--class=dev.ryoku.check", "-e", "sh", "-c",
                    "ryoku doctor --report; printf '\\n%s ' \"$1\"; read -r _", "sh", I18n.tr("Press Enter to close.")]
            }))
        })
        bodies: Object.assign({ status: statusBody }, run.open.length > 0 ? { open: openBody } : {},
            run.findings.length > 0 ? { rest: restBody } : {})
    }

    Component {
        id: statusBody

        Slab {
            Column {
                width: parent.width
                spacing: LithicTokens.space.s3

                Label {
                    width: parent.width
                    text: root.headline
                    typeRole: "sentence"
                    wrapMode: Text.Wrap
                    elide: Text.ElideNone
                }
                Label {
                    width: parent.width
                    visible: text !== "" && !run.running
                    text: root.proof
                    typeRole: "body"
                    inkRole: "fg2"
                    wrapMode: Text.Wrap
                    elide: Text.ElideNone
                }
                Label {
                    width: parent.width
                    visible: text !== ""
                    text: root.outcome
                    typeRole: "detail"
                    ink: run.remaining > 0 ? Lithic.amber : Lithic.fg2
                    wrapMode: Text.Wrap
                    elide: Text.ElideNone
                }

                BladeProgress {
                    width: parent.width
                    visible: run.running
                    active: run.running && !run.asking
                    value: run.total > 0 ? run.step / run.total : 0
                    // one long repair has no steps to count
                    indeterminate: run.total <= 1
                }
                Label {
                    width: parent.width
                    visible: run.running && !run.asking
                    text: run.repairing && run.line !== "" ? run.line : run.currentName
                    typeRole: "monoSm"
                    inkRole: "fg3"
                }

                // a repair that changes the system asks for the password here
                Column {
                    id: auth
                    width: parent.width
                    visible: run.asking
                    spacing: LithicTokens.space.s3
                    onVisibleChanged: if (visible) password.forceActiveFocus()

                    function submit() {
                        if (password.text === "")
                            return;
                        run.answer(password.text);
                        password.text = "";
                    }

                    Label {
                        width: parent.width
                        text: I18n.tr("This repair changes system files, so it needs your password.")
                        typeRole: "body"
                        inkRole: "fg2"
                        wrapMode: Text.Wrap
                        elide: Text.ElideNone
                    }
                    TextField {
                        id: password
                        width: Math.min(parent.width, Lithic.style.size.settingsControlMax)
                        label: I18n.tr("Password")
                        placeholderText: I18n.tr("Your password")
                        secret: true
                        errorText: run.refused ? I18n.tr("That password was not accepted.") : ""
                        onAccepted: auth.submit()
                    }
                    Row {
                        spacing: LithicTokens.space.s2
                        Plaque {
                            kind: "gold"
                            text: I18n.tr("Continue")
                            enabled: password.text !== ""
                            onClicked: auth.submit()
                        }
                        Plaque {
                            kind: "quiet"
                            text: I18n.tr("Cancel")
                            onClicked: {
                                password.text = "";
                                run.answer("");
                            }
                        }
                    }
                }

                Flow {
                    width: parent.width
                    visible: !run.asking
                    spacing: LithicTokens.space.s2

                    Plaque {
                        visible: run.repairable.length > 0
                        kind: "gold"
                        glyph: "build"
                        text: run.repairable.length === 1 ? I18n.tr("Repair one problem") : I18n.tr("Repair %1 problems").arg(run.repairable.length)
                        enabled: !run.running
                        onClicked: run.repair(run.repairable.map(f => f.id))
                    }
                    AskDoctor {
                        id: ask
                        hub: root.hub
                        visible: run.open.length > 0
                        enabled: !run.running
                    }
                    Plaque {
                        kind: "tonal"
                        glyph: "refresh"
                        text: run.at === 0 ? I18n.tr("Check now") : I18n.tr("Check again")
                        busy: run.running && !run.repairing
                        enabled: !run.repairing || !run.running
                        onClicked: run.check()
                    }
                }
                Label {
                    width: parent.width
                    visible: text !== ""
                    text: run.error || ask.error
                    typeRole: "detail"
                    ink: Lithic.jasper
                    wrapMode: Text.Wrap
                    elide: Text.ElideNone
                }
            }
        }
    }

    Component {
        id: openBody

        Slab {
            Column {
                id: openList
                width: parent.width
                spacing: LithicTokens.space.s4

                Repeater {
                    model: run.open
                    delegate: FindingRow {
                        id: entry
                        width: openList.width
                        working: run.running && run.repairing && run.current === modelData.id
                        Plaque {
                            visible: entry.modelData.status === "todo"
                            kind: "line"
                            small: true
                            text: I18n.tr("Repair")
                            accessibleName: I18n.tr("Repair") + ", " + entry.modelData.name
                            busy: entry.working
                            enabled: !run.running
                            onClicked: run.repair([entry.modelData.id])
                        }
                        // a failure cannot be ignored: doctor refuses it too
                        Plaque {
                            visible: entry.modelData.status !== "fail"
                            kind: "quiet"
                            small: true
                            text: I18n.tr("Ignore")
                            accessibleName: I18n.tr("Ignore") + ", " + entry.modelData.name
                            enabled: !run.running
                            onClicked: run.ignore(entry.modelData.id, true)
                        }
                    }
                }
            }
        }
    }

    Component {
        id: restBody

        Column {
            id: rest
            spacing: LithicTokens.space.s2

            Disclosure {
                width: rest.width
                visible: run.ignored.length > 0
                text: I18n.tr("Ignored: %1").arg(run.ignored.length)
                Repeater {
                    model: run.ignored
                    delegate: FindingRow {
                        id: hidden
                        width: rest.width
                        Plaque {
                            kind: "quiet"
                            small: true
                            text: I18n.tr("Show again")
                            accessibleName: I18n.tr("Show again") + ", " + hidden.modelData.name
                            enabled: !run.running
                            onClicked: run.ignore(hidden.modelData.id, false)
                        }
                    }
                }
            }
            Disclosure {
                id: passed
                width: rest.width
                text: I18n.tr("Nothing to do: %1").arg(run.quiet.length)
                Repeater {
                    // two hundred rows, so only while they show
                    model: passed.open ? run.quiet : []
                    delegate: FindingRow { width: rest.width }
                }
            }
        }
    }

    // one check: how it stands, what it saw, what to do about it
    component FindingRow: Item {
        id: row
        required property var modelData
        property bool working: false
        default property alias actions: buttons.data
        readonly property string status: row.modelData.status

        height: Math.max(words.implicitHeight, buttons.implicitHeight)

        Flake {
            id: flake
            y: Math.max(0, (name.height - height) / 2)
            tone: row.working ? "becoming" : row.status === "fail" ? "failed" : row.status === "todo" || row.status === "warn" ? "attention"
                : row.status === "ok" || row.status === "fixed" ? "alive" : "idle"
        }
        Column {
            id: words
            anchors.left: flake.right
            anchors.leftMargin: LithicTokens.space.s3
            anchors.right: buttons.left
            anchors.rightMargin: LithicTokens.space.s3
            spacing: LithicTokens.space.s1

            Label {
                id: name
                width: parent.width
                text: row.modelData.name.charAt(0).toUpperCase() + row.modelData.name.slice(1)
                typeRole: "row"
                wrapMode: Text.Wrap
                elide: Text.ElideNone
            }
            Label {
                width: parent.width
                visible: text !== ""
                text: row.modelData.detail
                typeRole: "detail"
                inkRole: "fg2"
                wrapMode: Text.Wrap
                elide: Text.ElideNone
            }
            // the Repair button is the remedy of a todo
            Label {
                width: parent.width
                visible: text !== "" && (row.status === "fail" || row.status === "warn")
                text: (row.modelData.remedy || "").replace(/`/g, "")
                typeRole: "monoSm"
                inkRole: "fg3"
                wrapMode: Text.Wrap
                elide: Text.ElideNone
            }
        }
        Row {
            id: buttons
            anchors.right: parent.right
            spacing: LithicTokens.space.s1
        }
    }
}
