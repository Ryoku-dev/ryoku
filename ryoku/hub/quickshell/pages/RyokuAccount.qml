import QtQuick
import Lithic
import Ryoku.Ui.Singletons
import "../Singletons"
import "../components"
import "../components/ryoku-account"
import "../components/oni"
import "../schema/ryoku-account.js" as Schema

// the account owns identity and card linking; Ember status comes from the same signed-in account
Item {
    id: root

    required property var hub

    readonly property var status: CardAccount.status
    readonly property string phase: String(root.status.state || "unread")
    readonly property bool signedIn: CardAccount.signedIn
    readonly property var creator: root.signedIn ? (root.status.creator || null) : null
    OniStore { id: oniStore }
    // the account and online-card terms both accepted on the website, which linking needs
    readonly property bool cardTermsAccepted: root.signedIn && !!root.status.consent
        && !!root.status.consent.account && root.status.consent.account.accepted === true
        && !!root.status.consent.cards && root.status.consent.cards.accepted === true
    readonly property bool linked: root.signedIn && String(root.status.cardID || "") !== ""
        && !!root.status.devices && (root.status.devices.devices || []).some(d => d.cardID === root.status.cardID && d.revokedAt === null)
    readonly property bool creatorActive: !!root.creator && root.creator.active === true
    // a team badge on a linked computer includes Creator, so this machine's own badge is how it
    // starts: until the link, Creator reads inactive and buying it would be pointless
    readonly property bool teamPending: !!Badge.ownBadge && !root.linked && !root.creatorActive

    readonly property var schema: ({
        title: Schema.title,
        lead: Schema.lead,
        sections: Schema.sections,
        related: Schema.related,
        rows: Schema.rows
    })

    readonly property string stateLine: root.phase === "signed_in"
        ? (root.status.username ? I18n.tr("Signed in as %1").replace("%1", String(root.status.username)) : I18n.tr("Signed in"))
        : root.phase === "pending" ? I18n.tr("Waiting for your browser")
        : root.phase === "signed_out" ? I18n.tr("Not signed in")
        : ""

    function focusRow(rowId) {
        page.focusRow(rowId);
    }
    function visit(path) {
        Spawn.runApp(Schema.visit(path), { label: "browser" });
    }
    function refreshEmber() {
        if (root.visible)
            oniStore.refresh();
    }

    // refresh after returning from sign-in, billing, or card linking
    function revisited() {
        if (root.visible && !CardAccount.busy && !CardAccount.pending)
            CardAccount.refresh();
        root.refreshEmber();
    }
    readonly property bool windowActive: root.Window.active
    onWindowActiveChanged: if (root.windowActive) root.revisited()
    onVisibleChanged: CardAccount.active = root.visible
    Component.onCompleted: {
        CardAccount.active = root.visible;
        if (!CardAccount.busy)
            CardAccount.refresh();
    }
    Component.onDestruction: CardAccount.active = false
    Connections {
        target: CardAccount
        function onStatusChanged() { root.refreshEmber(); }
    }
    Timer {
        interval: 15000
        repeat: true
        running: root.visible && root.signedIn
        onTriggered: root.refreshEmber()
    }

    SettingsPage {
        id: page
        anchors.fill: parent
        hub: root.hub
        pageId: "ryoku-account"
        schema: root.schema
        stateLine: root.stateLine
        slabBodies: ({ account: statusBody })
        controls: ({ "live-card": cardControl, creator: creatorControl, "this-computer": computerControl, "ember-subscription": emberControl })
    }

    Component {
        id: statusBody
        AccountStatus {}
    }

    Component {
        id: cardControl
        Plaque {
            property var row: null
            function activate() {
                root.hub.customiseHome("share");
            }
            kind: "line"
            small: true
            glyph: "style"
            text: I18n.tr("Your card")
            onClicked: activate()
        }
    }

    Component {
        id: creatorControl
        Row {
            property var row: null
            readonly property bool team: root.creatorActive && root.creator.source === "team"
            function activate() {
                if (root.teamPending)
                    root.focusRow("this-computer");
                else if (!root.creatorActive)
                    root.visit("/account/billing");
            }
            spacing: LithicTokens.space.s3
            Label {
                anchors.verticalCenter: parent.verticalCenter
                visible: root.signedIn || root.teamPending
                readonly property string until: root.creatorActive && root.creator.until ? new Date(Number(root.creator.until)).toLocaleDateString(Qt.locale(), Locale.ShortFormat) : ""
                text: parent.team ? I18n.tr("Included with your team badge")
                    : root.creatorActive && root.creator.granted === true ? (until ? I18n.tr("Included until %1").replace("%1", until) : I18n.tr("Included"))
                    : root.creatorActive ? (until ? I18n.tr("Active until %1").replace("%1", until) : I18n.tr("Active"))
                    : root.teamPending ? I18n.tr("Included once this computer is linked")
                    : !root.creator ? I18n.tr("Reading")
                    : I18n.tr("Not active")
                typeRole: "label"
                inkRole: root.creatorActive ? "fg" : "fg2"
            }
            Plaque {
                anchors.verticalCenter: parent.verticalCenter
                visible: !root.creatorActive && !root.teamPending
                kind: "line"
                small: true
                glyph: "open_in_new"
                text: I18n.tr("Explore Ember")
                onClicked: parent.activate()
            }
        }
    }

    // this computer's card linked to the account in one click, signing in first when needed;
    // a link only shows the card live while Creator is active, so it waits for Creator, except
    // on a computer with a team badge, whose link is what turns Creator on; unlinking asks first
    Component {
        id: computerControl
        Row {
            property var row: null
            readonly property bool waitsForCreator: root.signedIn && !root.linked && !root.creatorActive && !Badge.ownBadge
            function activate() {
                if (CardAccount.busy || CardAccount.pending)
                    return;
                if (!root.signedIn)
                    CardAccount.signIn();
                else if (waitsForCreator || !root.cardTermsAccepted)
                    root.visit("/account/cards");
                else if (!root.linked)
                    CardAccount.linkNow();
            }
            spacing: LithicTokens.space.s3
            Label {
                anchors.verticalCenter: parent.verticalCenter
                visible: root.signedIn && root.linked
                text: I18n.tr("Linked")
                typeRole: "label"
            }
            Label {
                anchors.verticalCenter: parent.verticalCenter
                visible: parent.waitsForCreator
                text: I18n.tr("Needs Creator")
                typeRole: "label"
                inkRole: "fg2"
            }
            Plaque {
                anchors.verticalCenter: parent.verticalCenter
                visible: !root.linked && !parent.waitsForCreator
                kind: !root.signedIn || root.cardTermsAccepted ? "gold" : "line"
                small: true
                glyph: !root.signedIn ? "login" : !root.cardTermsAccepted ? "open_in_new" : "link"
                text: !root.signedIn ? I18n.tr("Sign in to link") : !root.cardTermsAccepted ? I18n.tr("Accept card terms") : I18n.tr("Link")
                busy: CardAccount.job.indexOf("link") === 0 || CardAccount.job === "signin"
                enabled: !CardAccount.busy && !CardAccount.pending
                onClicked: parent.activate()
            }
            Plaque {
                anchors.verticalCenter: parent.verticalCenter
                visible: root.signedIn && root.linked
                kind: "quiet"
                small: true
                text: I18n.tr("Unlink")
                enabled: !CardAccount.busy
                onClicked: root.hub.confirm({
                    title: I18n.tr("Unlink this computer?"),
                    text: I18n.tr("Its card stops updating for your friends until you link it again. Unlinking deletes nothing: the card stays on this computer and in your friends' binders. To remove it from their binders, delete your card from friends in the card studio, or delete your Ryoku Account."),
                    actionText: I18n.tr("Unlink")
                }, () => CardAccount.unlink(String(root.status.accountID || ""), String(root.status.cardID || "")))
            }
        }
    }

    Component {
        id: emberControl
        Row {
            property var row: null
            function activate() { root.visit("/account/billing"); }
            spacing: LithicTokens.space.s3
            Label {
                anchors.verticalCenter: parent.verticalCenter
                text: oniStore.state === "ready" ? I18n.tr("Active · %1% used").arg(Number(oniStore.usage).toFixed(1)) :
                      oniStore.state === "limit" ? I18n.tr("Limit reached") :
                      oniStore.state === "consent_required" ? I18n.tr("Terms need review") :
                      oniStore.state === "account_on_hold" ? I18n.tr("On hold") :
                      oniStore.state === "not_entitled" ? I18n.tr("Not active") :
                      oniStore.state === "account" ? I18n.tr("Sign in to check") :
                      oniStore.state === "unavailable" ? I18n.tr("Unavailable") : I18n.tr("Checking…")
                typeRole: "label"
                inkRole: "fg2"
            }
            Plaque {
                anchors.verticalCenter: parent.verticalCenter
                kind: "line"
                small: true
                glyph: "open_in_new"
                text: oniStore.state === "not_entitled" ? I18n.tr("Subscribe") : I18n.tr("Manage")
                onClicked: parent.activate()
            }
        }
    }
}
