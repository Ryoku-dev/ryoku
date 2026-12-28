import QtQuick
import Lithic
import Ryoku.Ui.Singletons
import "../Singletons"
import "../components"
import "../components/ryoku-account"
import "../schema/ryoku-account.js" as Schema

// the account owns sign-in; Ember status and usage come from the same signed-in account
Item {
    id: root

    required property var hub

    readonly property var status: CardAccount.status
    readonly property string phase: String(root.status.state || "unread")
    readonly property bool signedIn: CardAccount.signedIn
    readonly property var ember: root.signedIn ? (root.status.ember || null) : null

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
    // refresh after returning from sign-in or billing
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
        controls: ({ "ember-subscription": emberControl })
    }

    Component {
        id: statusBody
        AccountStatus {}
    }

    Component {
        id: emberControl
        Row {
            property var row: null
            // only when the terms are what is missing; not known, the account page is the better place
            readonly property bool reviewTerms: root.signedIn && !!CardAccount.emberUsage && CardAccount.emberUsage.reason === "consent_required"
            // signed out, the account pages are only a sign-in wall: show what the plan gives instead
            function activate() { root.visit(reviewTerms ? "/account/terms" : root.signedIn ? "/account/billing" : "/pricing"); }
            spacing: LithicTokens.space.s3
            Label {
                anchors.verticalCenter: parent.verticalCenter
                text: !root.signedIn ? I18n.tr("Sign in to check")
                    : !root.ember ? I18n.tr("Status unavailable")
                    : CardAccount.emberUsage && CardAccount.emberUsage.reason === "unsupported_country" ? I18n.tr("Ember isn't available in your country yet.")
                    : !root.ember.entitlement ? I18n.tr("Not active")
                    : !root.ember.available ? I18n.tr("Access paused")
                    // only the assistant's own answer knows the country, so without it nothing is called available
                    : !CardAccount.emberRead ? I18n.tr("Checking…")
                    : !CardAccount.emberUsage || (!CardAccount.emberUsage.connected && !CardAccount.emberUsage.reason) ? I18n.tr("Status unavailable")
                    : CardAccount.emberUsage.active ? I18n.tr("Available") : I18n.tr("Access paused")
                typeRole: "label"
                inkRole: "fg2"
            }
            // how much of this month's assistant allowance is spent, as the website shows it
            BladeMeter {
                readonly property var usage: CardAccount.emberUsage
                visible: !!usage && usage.connected === true && usage.active === true && !usage.asks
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
                    // without the plan, a number of free asks, and when the next one comes back
                    : usage.reason === "free_asks_paused" ? I18n.tr("Free asks are used up for everyone right now")
                    : usage.asks ? freeAsks(Number(usage.asks.left), Number(usage.asks.limit), askTime(usage.asks.nextAt))
                    : (usage.reason === "limit_reached" ? I18n.tr("Used up, resets %1") : I18n.tr("%2% used, resets %1"))
                        .replace("%1", resetDay).replace("%2", Math.round(Number(usage.usedPercent || 0)))
                typeRole: "label"
                numeric: true
                function freeAsks(left, limit, next) {
                    if (left < 1)
                        return next ? I18n.tr("No free asks left, next one %1").arg(next) : I18n.tr("No free asks left");
                    return next ? I18n.tr("%1 of %2 free asks left, next one %3").arg(left).arg(limit).arg(next)
                        : I18n.tr("%1 of %2 free asks left").arg(left).arg(limit);
                }
                // "today at 19:00", "tomorrow at 01:00" or "on 30 December at 01:00" here; "" when none is missing
                function askTime(ms) {
                    const then = new Date(Number(ms) || 0), now = new Date();
                    if (!(then > now))
                        return "";
                    const tomorrow = new Date();
                    tomorrow.setDate(now.getDate() + 1);
                    const time = Qt.formatTime(then, "HH:mm");
                    if (then.toDateString() === now.toDateString())
                        return I18n.tr("today at %1").arg(time);
                    if (then.toDateString() === tomorrow.toDateString())
                        return I18n.tr("tomorrow at %1").arg(time);
                    return I18n.tr("on %1 at %2").arg(then.toLocaleDateString(Qt.locale(I18n.lang), "d MMMM")).arg(time);
                }
                inkRole: visible && (usage.asks ? usage.asks.left < 1 || usage.reason === "free_asks_paused" : usage.usedPercent >= 85) ? "amber" : "fg2"
            }
            Plaque {
                anchors.verticalCenter: parent.verticalCenter
                kind: "line"
                small: true
                glyph: "open_in_new"
                text: parent.reviewTerms ? I18n.tr("Review terms") : root.signedIn ? I18n.tr("Manage") : I18n.tr("What you get")
                onClicked: parent.activate()
            }
        }
    }
}
