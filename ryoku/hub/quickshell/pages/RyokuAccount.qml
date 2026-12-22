import QtQuick
import Lithic
import Ryoku.Ui.Singletons
import "../Singletons"
import "../components"
import "../components/ryoku-account"
import "../registry/registry.js" as Registry
import "../schema/ryoku-account.js" as Schema

// the account owns identity and card linking; Ember status comes from the same signed-in account
Item {
    id: root

    required property var hub

    readonly property var status: CardAccount.status
    readonly property string phase: String(root.status.state || "unread")
    readonly property bool signedIn: CardAccount.signedIn
    readonly property var creator: root.signedIn ? (root.status.creator || null) : null
    readonly property var ember: root.signedIn ? (root.status.ember || null) : null
    // the account and online-card terms both accepted on the website, which linking needs
    readonly property bool accountTermsAccepted: root.signedIn && !!root.status.consent
        && !!root.status.consent.account && root.status.consent.account.accepted === true
    readonly property bool cardTermsAccepted: root.accountTermsAccepted
        && !!root.status.consent.cards && root.status.consent.cards.accepted === true
    readonly property bool linked: root.signedIn && String(root.status.cardID || "") !== ""
        && !!root.status.devices && (root.status.devices.devices || []).some(d => d.cardID === root.status.cardID && d.revokedAt === null)
    readonly property bool creatorActive: !!root.creator && root.creator.active === true
    // The account service checks the original roster after the device proves its key.
    readonly property bool teamPending: !!Badge.ownBadge && !root.linked && !root.creatorActive

    readonly property var shown: Schema.paused(Registry.accountPaused)
    readonly property var schema: ({
        title: Schema.title,
        lead: root.shown.lead,
        sections: root.shown.sections,
        related: Schema.related,
        rows: root.shown.rows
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
    // refresh after returning from sign-in, billing, or card linking
    function revisited() {
        if (root.visible && !CardAccount.busy && !CardAccount.pending)
            CardAccount.refresh();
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
                    root.visit(root.signedIn ? "/account/billing" : "/pricing");
            }
            spacing: LithicTokens.space.s3
            Label {
                anchors.verticalCenter: parent.verticalCenter
                visible: root.signedIn || root.teamPending
                readonly property string until: root.creatorActive && root.creator.until ? new Date(Number(root.creator.until)).toLocaleDateString(Qt.locale(), Locale.ShortFormat) : ""
                text: parent.team && until ? I18n.tr("Member access until %1").replace("%1", until)
                    : root.creatorActive && root.creator.granted === true ? (until ? I18n.tr("Included until %1").replace("%1", until) : I18n.tr("Included"))
                    : root.creatorActive ? (until ? I18n.tr("Active until %1").replace("%1", until) : I18n.tr("Active"))
                    : root.teamPending ? I18n.tr("Link to check member access")
                    : !root.creator ? I18n.tr("Reading")
                    : I18n.tr("Not active")
                typeRole: "label"
                inkRole: root.creatorActive ? "fg" : "fg2"
            }
            Plaque {
                anchors.verticalCenter: parent.verticalCenter
                visible: !root.creatorActive
                kind: "line"
                small: true
                glyph: "open_in_new"
                text: root.teamPending ? I18n.tr("Go to linking") : I18n.tr("View Ryoku Ember")
                onClicked: parent.activate()
            }
        }
    }

    // A badge holder needs to be able to link before the account can confirm membership.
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
                else if (!root.accountTermsAccepted)
                    root.visit("/account/terms");
                else if (waitsForCreator)
                    root.visit("/account/billing");
                else if (!root.cardTermsAccepted)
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
            Plaque {
                anchors.verticalCenter: parent.verticalCenter
                visible: !root.linked || !root.cardTermsAccepted
                kind: !root.signedIn || (root.cardTermsAccepted && !parent.waitsForCreator) ? "gold" : "line"
                small: true
                glyph: !root.signedIn ? "login" : parent.waitsForCreator || !root.cardTermsAccepted ? "open_in_new" : "link"
                text: !root.signedIn ? I18n.tr("Sign in to link")
                    : !root.accountTermsAccepted ? I18n.tr("Review account terms")
                    : parent.waitsForCreator ? I18n.tr("Get Ryoku Ember")
                    : !root.cardTermsAccepted ? I18n.tr("Review card terms")
                    : I18n.tr("Link")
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
            readonly property bool reviewTerms: root.signedIn && !root.accountTermsAccepted
            // signed out, the account pages are only a sign-in wall: show what the plan gives instead
            function activate() { root.visit(reviewTerms ? "/account/terms" : root.signedIn ? "/account/billing" : "/pricing"); }
            spacing: LithicTokens.space.s3
            Label {
                anchors.verticalCenter: parent.verticalCenter
                visible: root.signedIn || !Registry.accountPaused
                text: !root.signedIn ? I18n.tr("Sign in to check")
                    : !root.ember ? I18n.tr("Status unavailable")
                    : !root.ember.entitlement ? I18n.tr("Not active")
                    : root.ember.available ? I18n.tr("Available") : I18n.tr("Access paused")
                typeRole: "label"
                inkRole: "fg2"
            }
            // how much of this month's assistant allowance is spent, as the website shows it
            BladeMeter {
                readonly property var usage: CardAccount.emberUsage
                visible: !!usage && usage.connected === true && usage.active === true
                anchors.verticalCenter: parent.verticalCenter
                width: 120
                value: visible ? Math.min(1, Number(usage.usedPercent || 0) / 100) : 0
                alertAt: 0.85
            }
            Label {
                readonly property var usage: CardAccount.emberUsage
                visible: !!usage && usage.connected === true && usage.active === true
                anchors.verticalCenter: parent.verticalCenter
                // the month is counted in UTC, so the date is read in UTC too, or it shows the day before
                readonly property var resets: visible && usage.resetsAt ? new Date(Number(usage.resetsAt)) : null
                readonly property string resetDay: resets ? Qt.locale().monthName(resets.getUTCMonth(), Locale.ShortFormat) + " " + resets.getUTCDate() : ""
                text: !visible ? ""
                    : (usage.reason === "limit_reached" ? I18n.tr("Used up, resets %1") : I18n.tr("%2% used, resets %1"))
                        .replace("%1", resetDay).replace("%2", Math.round(Number(usage.usedPercent || 0)))
                typeRole: "label"
                numeric: true
                inkRole: visible && usage.usedPercent >= 85 ? "amber" : "fg2"
            }
            Plaque {
                anchors.verticalCenter: parent.verticalCenter
                visible: root.signedIn || !Registry.accountPaused
                kind: "line"
                small: true
                glyph: "open_in_new"
                text: parent.reviewTerms ? I18n.tr("Review terms") : root.signedIn ? I18n.tr("Manage") : I18n.tr("What you get")
                onClicked: parent.activate()
            }
        }
    }
}
