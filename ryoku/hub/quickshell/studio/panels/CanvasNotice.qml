import QtQuick
import Lithic
import Ryoku.Ui.Singletons
import "../../components"

// what went wrong, over the top of the canvas: the project's last error, or QML of the reader's
// own that does not load, in Qt's own words. Also that a picture is still on its way
CutRect {
    id: root
    property var project: null
    property var canvas: null
    readonly property var broken: root.canvas && root.canvas.problems.length > 0 ? root.canvas.problems[0] : null
    readonly property var culprit: root.broken && root.broken.layer !== "" && root.project ? root.project.layer(root.broken.layer) : null
    readonly property bool conflict: !!root.project && root.project.conflict
    readonly property bool arriving: !!root.project && root.project.error === "" && !root.conflict && root.project.arriving > 0
    readonly property string text: root.project && root.project.error !== "" ? root.project.error
        : root.conflict ? I18n.tr("This design changed elsewhere. Save a copy or reload their version.")
        : root.arriving ? I18n.tr("Preparing picture…")
        : !root.broken ? "" : (root.culprit ? I18n.tr("%1 does not load:").replace("%1", root.culprit.name) : I18n.tr("The card's own QML does not load, so Ryoku draws it:"))
            + " " + root.broken.problem

    height: said.implicitHeight + 2 * LithicTokens.space.s3 + (choices.visible ? choices.implicitHeight + choices.spacing : 0)
    part: "menu"
    shadow: "menu"
    fill: Lithic.paint("menu")
    strokeColor: root.arriving ? Lithic.paint("menuStroke") : Lithic.jasper
    strokeWidth: Lithic.style.size.hairline
    MouseArea { anchors.fill: parent }
    Label {
        id: said
        x: LithicTokens.space.s3
        y: LithicTokens.space.s3
        width: parent.width - 2 * x - (gone.visible ? gone.width : 0)
        text: root.text
        typeRole: "detail"
        textFormat: Text.PlainText
        wrapMode: Text.Wrap
        elide: Text.ElideNone
        maximumLineCount: 5
    }
    Flow {
        id: choices
        visible: root.conflict
        enabled: root.conflict && !root.project.saving && !root.project.busy
        x: said.x
        y: said.y + said.implicitHeight + spacing
        width: said.width
        spacing: LithicTokens.space.s2
        Plaque {
            kind: "gold"
            small: true
            text: root.project?.deleted ? I18n.tr("Save as a new design") : I18n.tr("Save mine as a copy")
            onClicked: root.project.save(true)
        }
        Plaque {
            kind: "line"
            small: true
            visible: !root.project?.deleted
            text: I18n.tr("Reload theirs")
            onClicked: root.project.reloadTheirs()
        }
    }
    IconButton {
        id: gone
        visible: !root.conflict && !!root.project && root.project.error !== ""
        anchors.right: parent.right
        anchors.top: parent.top
        anchors.margins: LithicTokens.space.s1
        glyph: "close"
        accessibleName: I18n.tr("Dismiss")
        onClicked: root.project.error = ""
    }
}
