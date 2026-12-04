pragma ComponentBehavior: Bound

import QtQuick
import Lithic
import Ryoku.Ui.Singletons
import "../../Singletons"
import "../ryoku-account"

Column {
    id: root
    required property var store
    width: parent ? parent.width : 0
    spacing: LithicTokens.space.s3
    AccountStatus { width: parent.width }

    SettingRow {
        width: parent.width
        title: I18n.tr("Ryoku Ember")
        detail: root.store.state === "ready" ? I18n.tr("Oni is included with your Ryoku Ember subscription.") :
                root.store.state === "limit" ? I18n.tr("Oni's usage limit has been reached for this billing period.") :
                root.store.state === "account_on_hold" ? I18n.tr("Oni access is on hold. Contact Ryoku support.") :
                root.store.state === "consent_required" ? I18n.tr("Review and accept the current terms in your Ryoku Account to use Oni.") :
                root.store.state === "not_entitled" ? I18n.tr("This account does not have Oni access.") :
                root.store.state === "account" ? I18n.tr("Connect your Ryoku Account to use Oni.") :
                root.store.state === "unavailable" ? I18n.tr("Oni status is unavailable. Try again later.") :
                I18n.tr("Checking Oni access…")
        Plaque {
            small: true
            kind: "line"
            text: root.store.state === "not_entitled" ? I18n.tr("Subscribe") : I18n.tr("Manage Ember")
            onClicked: Spawn.runApp(["xdg-open", "https://ai.ryoku.dev/account/billing"], { label: "browser" })
        }
    }
    Label {
        width: parent.width
        visible: root.store.usage !== null && (root.store.state === "ready" || root.store.state === "limit")
        text: root.store.periodEndsAt
            ? I18n.tr("Usage this period: %1% · resets %2").arg(Number(root.store.usage).toFixed(1)).arg(new Date(root.store.periodEndsAt).toLocaleDateString(Qt.locale(), Locale.ShortFormat))
            : I18n.tr("Usage this period: %1%").arg(Number(root.store.usage).toFixed(1))
        typeRole: "detail"
        inkRole: "fg2"
    }
}
