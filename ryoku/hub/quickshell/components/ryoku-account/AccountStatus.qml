pragma ComponentBehavior: Bound

import QtQuick
import Lithic
import Ryoku.Ui.Singletons
import "../../Singletons"
import "../../registry/registry.js" as Registry

// who is signed in to the Ryoku Account, or the way in. Signing in opens the system browser on
// a code and waits for it to be approved there; the tokens stay with ryoku-hub, never here
Column {
    id: root

    readonly property var status: CardAccount.status
    readonly property string phase: String(root.status.state || "unread")
    readonly property string shownName: String(root.status.username || "")
    readonly property string expiry: root.phase === "pending"
        ? new Date(Number(root.status.expiresAt || 0) * 1000).toLocaleTimeString(Qt.locale(), Locale.ShortFormat) : ""
    // the account ID stays hidden until asked for, so a screenshot does not hand it to someone
    // who would quote it to support as theirs
    property bool idShown: false

    spacing: LithicTokens.space.s3

    SettingRow {
        width: parent.width
        first: true
        title: root.phase === "signed_in" ? (root.shownName || I18n.tr("Signed in"))
            : root.phase === "pending" ? I18n.tr("Waiting for your browser")
            : root.phase === "unconfigured" ? I18n.tr("The account service address is not valid")
            : root.phase === "unavailable" ? I18n.tr("Could not reach your account")
            : root.phase === "unread" ? I18n.tr("Checking your account")
            : I18n.tr("Not signed in")
        detail: root.phase === "signed_in" ? (root.idShown ? I18n.tr("Ryoku Account %1").replace("%1", String(root.status.accountID || "")) : I18n.tr("Account ID hidden"))
            : root.phase === "pending" ? I18n.tr("Approve the code below in the browser before %1.").replace("%1", root.expiry)
            : root.phase === "unconfigured" ? I18n.tr("RYOKU_ACCOUNTS_URL must be an https:// origin, or unset to use ai.ryoku.dev.")
            : root.phase === "unavailable" ? I18n.tr("Check your connection and try again.")
            : root.phase === "unread" ? ""
            : Registry.accountPaused ? "" : I18n.tr("Sign in with your browser. This computer keeps the sign-in in your keyring.")

        Row {
            spacing: LithicTokens.space.s2

            Working {
                anchors.verticalCenter: parent.verticalCenter
                visible: CardAccount.busy
                active: visible
            }
            Plaque {
                anchors.verticalCenter: parent.verticalCenter
                visible: root.phase === "unavailable"
                kind: "line"
                small: true
                text: I18n.tr("Retry")
                enabled: !CardAccount.busy
                onClicked: CardAccount.refresh()
            }
            Plaque {
                anchors.verticalCenter: parent.verticalCenter
                visible: root.phase === "signed_out" && !Registry.accountPaused
                kind: "gold"
                small: true
                glyph: "login"
                text: I18n.tr("Sign in")
                enabled: !CardAccount.busy
                onClicked: CardAccount.signIn()
            }
            Plaque {
                anchors.verticalCenter: parent.verticalCenter
                visible: root.phase === "pending"
                kind: "line"
                small: true
                text: I18n.tr("Cancel")
                enabled: !CardAccount.busy
                onClicked: CardAccount.cancel()
            }
            Plaque {
                anchors.verticalCenter: parent.verticalCenter
                visible: root.phase === "signed_in"
                kind: "quiet"
                small: true
                glyph: root.idShown ? "visibility_off" : "visibility"
                text: root.idShown ? I18n.tr("Hide ID") : I18n.tr("Show ID")
                onClicked: root.idShown = !root.idShown
            }
            Plaque {
                anchors.verticalCenter: parent.verticalCenter
                visible: root.phase === "signed_in"
                kind: "quiet"
                small: true
                glyph: "logout"
                text: I18n.tr("Sign out")
                enabled: !CardAccount.busy
                onClicked: CardAccount.signOut()
            }
        }
    }

    // the code, large enough to hold beside the browser's
    Row {
        visible: root.phase === "pending"
        spacing: LithicTokens.space.s4

        Label {
            anchors.verticalCenter: parent.verticalCenter
            text: String(root.status.userCode || "")
            typeRole: "mono"
            font.pixelSize: 24
            font.letterSpacing: 3
            textFormat: Text.PlainText
        }
        Plaque {
            anchors.verticalCenter: parent.verticalCenter
            kind: "quiet"
            small: true
            glyph: "open_in_new"
            text: I18n.tr("Open the browser again")
            enabled: String(root.status.verification || "").indexOf("https://") === 0
            onClicked: Spawn.runApp(["xdg-open", String(root.status.verification)], { label: "browser" })
        }
    }

    Label {
        width: parent.width
        visible: CardAccount.error !== ""
        text: CardAccount.error
        typeRole: "detail"
        ink: Lithic.jasper
        textFormat: Text.PlainText
        wrapMode: Text.Wrap
        elide: Text.ElideNone
    }
    Label {
        width: parent.width
        visible: CardAccount.message !== ""
        text: CardAccount.message
        typeRole: "detail"
        inkRole: "fg2"
        textFormat: Text.PlainText
        wrapMode: Text.Wrap
        elide: Text.ElideNone
    }
}
