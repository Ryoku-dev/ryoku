import QtQuick
import Ryoku.Ui.Singletons
import "Singletons"

// where a product comes from, as hairline tags beside its other facts: UPSTREAM when the
// store's bot keeps it in step with its upstream project, then OFFICIAL or COMMUNITY by
// who made its Ryoku side. A catalogue too old to say who made it shows nothing
Column {
    id: root

    property var item: null
    // spell out what each tag means under the tags
    property bool glossed: false

    readonly property var entries: {
        const c = root.item;
        if (!c || typeof c.official !== "boolean")
            return [];
        const out = [];
        if (c.upstreamTracked === true)
            out.push({ id: "upstream", mark: I18n.tr("UPSTREAM"), gloss: I18n.tr("Kept in step with its upstream project") });
        out.push(c.official
            ? { id: "official", mark: I18n.tr("OFFICIAL"), gloss: I18n.tr("Made by the Ryoku team") }
            : { id: "community", mark: I18n.tr("COMMUNITY"), gloss: I18n.tr("Made by someone outside the Ryoku team") });
        return out;
    }
    readonly property bool community: root.entries.some(e => e.id === "community")
    readonly property string glossText: root.entries.map(e => e.gloss).join(". ")

    visible: root.entries.length > 0
    spacing: Tokens.s1

    Accessible.role: Accessible.StaticText
    Accessible.name: root.entries.map(e => e.mark).join(", ")
    Accessible.description: root.glossText

    Flow {
        width: parent.width
        spacing: Tokens.s1

        Repeater {
            model: root.entries

            Rectangle {
                required property var modelData
                objectName: "ryostore-provenance-" + modelData.id
                width: Math.min(parent.width, label.implicitWidth + Tokens.s2 * 2)
                height: label.implicitHeight + Tokens.s1 * 2
                radius: Tokens.radius
                color: "transparent"
                border.width: Tokens.border
                border.color: Tokens.line

                Text {
                    id: label
                    anchors.centerIn: parent
                    width: Math.min(implicitWidth, root.width - Tokens.s2 * 2)
                    text: modelData.mark
                    color: Tokens.inkDim
                    font.family: Tokens.mono
                    font.pixelSize: Tokens.fMicro
                    font.letterSpacing: Tokens.trackLabel
                    elide: Text.ElideRight
                }
            }
        }
    }

    Text {
        width: parent.width
        visible: root.glossed
        text: root.glossText.length > 0 ? root.glossText + "." : ""
        color: Tokens.inkMuted
        font.family: Tokens.ui
        font.pixelSize: Tokens.fSmall
        wrapMode: Text.Wrap
    }
}
