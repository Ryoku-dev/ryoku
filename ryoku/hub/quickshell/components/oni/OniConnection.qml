pragma ComponentBehavior: Bound

import QtQuick
import Lithic
import Ryoku.Ui.Singletons
import "../../Singletons"
import "../ryoku-account"

Column {
    id: root
    width: parent ? parent.width : 0
    spacing: LithicTokens.space.s3
    AccountStatus { width: parent.width }
    Label {
        width: parent.width
        text: I18n.tr("Oni runs on the harness you select in Settings. Your requests go to that harness's own model; Ryoku does not route them through a separate subscription.")
        typeRole: "detail"
        inkRole: "fg2"
        wrapMode: Text.Wrap
        elide: Text.ElideNone
    }
}
