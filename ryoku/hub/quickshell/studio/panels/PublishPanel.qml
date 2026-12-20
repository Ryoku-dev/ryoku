pragma ComponentBehavior: Bound

import QtQuick
import Lithic
import Ryoku.Ui.Singletons
import "../../Singletons"
import "../editor"
import "PlaneNames.js" as PlaneNames

// gets the open design ready for friends: checks it against what the card service takes, draws
// every plane into pictures, shows how much of the size it uses, then hands it to Submit
Dialog {
    id: root

    property var project: null
    property var canvas: null
    readonly property bool baking: baker.running
    property var outcome: null
    property string failure: ""
    // what the service would refuse, each {problem, fix}; the same list `ryoku-hub studio check` gives
    property var problems: []

    signal publishRequested(string pack)

    readonly property bool baked: !!root.outcome && root.outcome.ok === true

    title: I18n.tr("Get your design ready for friends")
    dialogWidth: 640
    actions: [{ text: I18n.tr("Close"), kind: "quiet" }]

    function start() {
        if (root.baking)
            return;
        root.open();
        root.check();
        // whether Creator is active decides what friends see; the account says
        CardAccount.refresh();
    }
    function check() {
        root.outcome = null;
        root.failure = "";
        root.problems = [];
        root.project.flush(function (ok) {
            if (!ok) {
                root.failure = root.project.error;
                return;
            }
            Changes.run(["ryoku-hub", "studio", "check", root.project.projectId], function (ok, out, err) {
                var said = null;
                try { said = JSON.parse(out); } catch (e) {}
                if (!said || !Array.isArray(said.problems)) {
                    root.failure = I18n.tr("The design could not be checked. Try again.");
                    return;
                }
                root.problems = said.problems;
                if (said.problems.length === 0)
                    baker.bake();
            }, { timeout: 30000 });
        });
    }
    // under a megabyte reads in whole kilobytes, so a small plane never shows as 0.0 MB
    function sizeText(bytes) {
        const n = Number(bytes || 0);
        if (n < 1048576)
            return I18n.tr("%1 KB").replace("%1", Math.max(n > 0 ? 1 : 0, Math.round(n / 1024)));
        return I18n.tr("%1 MB").replace("%1", (n / 1048576).toFixed(1));
    }

    component Words: Label {
        width: parent ? parent.width : 0
        typeRole: "detail"
        inkRole: "fg2"
        textFormat: Text.PlainText
        wrapMode: Text.Wrap
        elide: Text.ElideNone
    }

    Column {
        width: parent.width
        spacing: LithicTokens.space.s4

        Words {
            visible: !!(root.project && root.project.data && root.project.data.card.sticker?.enabled)
            text: I18n.tr("Creator updates use Classic. An empty background takes a still of your world. Use Share for a playable edition.")
        }
        Words {
            text: I18n.tr("A person at Ryoku looks at every design before friends see it. It passes when everything on it is yours or free to use, nothing on it is unsafe for work or aimed at someone, and the words are easy to read.")
        }

        Repeater {
            model: root.problems
            delegate: Slab {
                required property var modelData
                width: parent ? parent.width : 0
                tone: "attention"
                Column {
                    width: parent.width
                    spacing: LithicTokens.space.s1
                    Words {
                        text: modelData.problem
                        typeRole: "row"
                        inkRole: "fg"
                    }
                    Words { text: modelData.fix }
                }
            }
        }

        // every moving plane drawn frame by frame, then packed by ryoku-hub
        Column {
            width: parent.width
            visible: baker.running
            spacing: LithicTokens.space.s2
            Label {
                text: I18n.tr("Drawing %1%").replace("%1", Math.round(baker.progress * 100))
                typeRole: "label"
            }
            BladeProgress {
                width: parent.width
                value: baker.progress
                active: baker.running
            }
        }

        BudgetMeter {
            width: parent.width
            visible: fraction > 0.5
            project: root.project
        }

        // the stored size against what the card service keeps
        Column {
            width: parent.width
            visible: !!root.outcome && root.outcome.limit > 0
            spacing: LithicTokens.space.s2
            Label {
                width: parent.width
                text: root.outcome ? I18n.tr("%1 of %2").replace("%1", root.sizeText(root.outcome.stored)).replace("%2", root.sizeText(root.outcome.limit)) : ""
                typeRole: "label"
            }
            BladeMeter {
                width: parent.width
                value: root.outcome && root.outcome.limit > 0 ? root.outcome.stored / root.outcome.limit : 0
                bladeInk: root.outcome && root.outcome.stored > root.outcome.limit ? Lithic.jasper : Lithic.fg2
            }
            Repeater {
                model: root.outcome && root.outcome.planes ? Object.keys(root.outcome.planes) : []
                delegate: Row {
                    id: plane
                    required property string modelData
                    readonly property var info: root.outcome.planes[plane.modelData]
                    width: parent.width
                    spacing: LithicTokens.space.s2
                    Label {
                        width: Math.max(0, plane.width - sizeLabel.width - plane.spacing)
                        text: PlaneNames.label(plane.modelData, I18n.tr) + " · "
                            + (plane.info.frames > 1 ? I18n.tr("%1 frames").replace("%1", plane.info.frames) : I18n.tr("Still"))
                        typeRole: "detail"
                        inkRole: "fg2"
                        elide: Text.ElideRight
                    }
                    Label {
                        id: sizeLabel
                        text: root.sizeText(plane.info.bytes)
                        typeRole: "monoSm"
                        inkRole: "fg2"
                    }
                }
            }
        }

        Words {
            visible: text !== ""
            text: root.failure !== "" ? root.failure : root.outcome && !root.outcome.ok ? (root.outcome.error || I18n.tr("The design could not be drawn. Try again.")) : ""
            inkRole: "jasper"
        }

        Flow {
            width: parent.width
            visible: !root.baking
            spacing: LithicTokens.space.s2
            Plaque {
                visible: root.baked
                kind: "gold"
                glyph: "publish"
                text: I18n.tr("Continue to submission")
                onClicked: {
                    root.publishRequested(root.outcome.pack);
                    root.close();
                }
            }
            Plaque {
                visible: !root.baked
                kind: "line"
                glyph: "refresh"
                text: I18n.tr("Check again")
                onClicked: root.check()
            }
        }

        Words {
            text: CardAccount.creator
                ? I18n.tr("You have Ryoku Ember. Once approved, friends see your design moving and kept up to date.")
                : I18n.tr("Submitting needs a Ryoku account with Ryoku Ember. Without it you can still wear the design and share it as a picture or a GIF.")
            typeRole: "caption"
            inkRole: "fg3"
        }
    }

    Baker {
        id: baker
        project: root.project
        canvas: root.canvas
        onDone: result => root.outcome = result
        onFailed: message => root.failure = message
    }
}
