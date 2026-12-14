import QtQuick
import Lithic
import Ryoku.Ui.Singletons

// what went wrong reading a list, with Retry
Row {
    id: errorLine

    property string text: ""
    signal retry()

    width: parent ? parent.width : 0
    visible: errorLine.text.length > 0
    spacing: LithicTokens.space.s3

    Label {
        anchors.verticalCenter: parent.verticalCenter
        width: Math.min(implicitWidth, errorLine.width - retryPlaque.width - errorLine.spacing)
        text: errorLine.text
        typeRole: "detail"
        ink: Lithic.jasper
        wrapMode: Text.Wrap
        elide: Text.ElideNone
    }
    Plaque {
        id: retryPlaque
        anchors.verticalCenter: parent.verticalCenter
        kind: "quiet"
        small: true
        glyph: "refresh"
        text: I18n.tr("Retry")
        onClicked: errorLine.retry()
    }
}
