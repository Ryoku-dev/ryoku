pragma ComponentBehavior: Bound

import QtQuick
import Lithic
import Ryoku.Ui.Singletons
import "../../Singletons"
import "../editor"
import "PlaneNames.js" as PlaneNames

// bakes the design into a design pack, shows how much of the online size it takes, then wears
// it on this machine's card or hands it to Submit to publish for friends
Dialog {
    id: root

    property var project: null
    property var canvas: null
    // Wear starts as soon as the bake succeeds: "Use on my card"
    property bool wearAfter: false
    property var outcome: null
    property string failure: ""
    // this panel started the wear, so the badge tool's answer is its to show
    property bool wearing: false
    property bool worn: false

    signal publishRequested(string pack)

    readonly property bool baked: !!root.outcome && root.outcome.ok === true
    readonly property bool creator: CardAccount.signedIn && !!CardAccount.status.creator && CardAccount.status.creator.active === true

    title: I18n.tr("Bake your design")
    dialogWidth: 640
    actions: [{ text: I18n.tr("Close"), kind: "quiet" }]

    function start(wear) {
        root.wearAfter = wear;
        root.open();
        if (!baker.running)
            root.bake();
        // whether Creator is active decides what friends see; the account says
        CardAccount.refresh();
    }
    function bake() {
        root.outcome = null;
        root.failure = "";
        root.worn = false;
        // the bake would be refused for its pixels anyway; say so before drawing every frame
        if (budget.over) {
            root.failure = I18n.tr("This design has too much motion to bake. %1. Use fewer moving layers or a shorter loop.").replace("%1", budget.hint);
            return;
        }
        baker.bake();
    }
    function wear() {
        // Badge.wear does nothing while another job runs; say so instead of waiting for
        // that job to clear and reading it as the wear's own answer
        if (Badge.job !== "" || !root.outcome || !root.outcome.pack)
            return;
        root.worn = false;
        root.wearing = true;
        Badge.wear(root.outcome.pack);
    }
    function publish() {
        root.publishRequested(root.outcome.pack);
        root.close();
    }
    // under a megabyte reads in whole kilobytes, so a small plane never shows as 0.0 MB
    function sizeText(bytes) {
        const n = Number(bytes || 0);
        if (n < 1048576)
            return I18n.tr("%1 KB").replace("%1", Math.max(n > 0 ? 1 : 0, Math.round(n / 1024)));
        return I18n.tr("%1 MB").replace("%1", (n / 1048576).toFixed(1));
    }

    Connections {
        target: Badge
        function onJobChanged() {
            if (root.wearing && Badge.job === "") {
                root.wearing = false;
                root.worn = Badge.errorFrom !== "wear";
            }
        }
    }

    Column {
        width: parent.width
        spacing: LithicTokens.space.s4

        // the bake: every animated plane drawn frame by frame, then packed by ryoku-hub
        Column {
            width: parent.width
            visible: baker.running
            spacing: LithicTokens.space.s2
            Label {
                text: I18n.tr("Baking %1%").replace("%1", Math.round(baker.progress * 100))
                typeRole: "label"
            }
            BladeProgress {
                width: parent.width
                value: baker.progress
                active: baker.running
            }
        }

        BudgetMeter {
            id: budget
            width: parent.width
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

        Label {
            width: parent.width
            visible: text !== ""
            text: root.failure !== "" ? root.failure : root.outcome && !root.outcome.ok ? (root.outcome.error || I18n.tr("The design could not be baked. Try again.")) : ""
            typeRole: "detail"
            ink: Lithic.jasper
            textFormat: Text.PlainText
            wrapMode: Text.Wrap
            elide: Text.ElideNone
        }

        Flow {
            width: parent.width
            visible: root.baked
            spacing: LithicTokens.space.s2
            Plaque {
                kind: "gold"
                glyph: "style"
                text: I18n.tr("Wear on my card")
                busy: Badge.job === "wear"
                enabled: Badge.job === ""
                onClicked: root.wear()
            }
            Plaque {
                kind: "line"
                glyph: "publish"
                text: I18n.tr("Publish for friends")
                onClicked: root.publish()
            }
        }
        Plaque {
            visible: !baker.running && !root.baked
            kind: "quiet"
            small: true
            glyph: "refresh"
            text: I18n.tr("Bake again")
            onClicked: root.bake()
        }

        Label {
            width: parent.width
            visible: text !== ""
            text: root.worn ? I18n.tr("Worn on your card.")
                : !root.wearing && Badge.errorFrom === "wear" ? Badge.error : ""
            typeRole: "detail"
            ink: root.worn ? Lithic.fg2 : Lithic.jasper
            textFormat: Text.PlainText
            wrapMode: Text.Wrap
            elide: Text.ElideNone
        }

        Label {
            width: parent.width
            text: root.creator
                ? I18n.tr("You have Creator: once published and approved, friends see your design moving and kept up to date.")
                : I18n.tr("Anyone can wear their design. Friends see it still, in the card picture you share, and it doesn't update for them; with Creator, publishing makes it move and stay up to date.")
            typeRole: "caption"
            inkRole: "fg3"
            wrapMode: Text.Wrap
            elide: Text.ElideNone
        }
    }

    Baker {
        id: baker
        project: root.project
        canvas: root.canvas
        onDone: result => {
            root.outcome = result;
            if (result.ok && root.wearAfter)
                root.wear();
        }
        onFailed: message => root.failure = message
    }
}
