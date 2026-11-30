import QtQuick
import Lithic
import Ryoku.Ui.Singletons

// where a RyoStore item comes from, as marks beside its other facts: Upstream when the
// store's bot keeps it in step with its upstream project, then Official or Community by who
// made its Ryoku side. A catalogue too old to say who made it shows nothing
Column {
    id: root

    property var item: null
    // spell out what each mark means under the marks
    property bool glossed: false

    readonly property var entries: {
        var c = root.item;
        if (!c || typeof c.official !== "boolean")
            return [];
        var out = [];
        if (c.upstreamTracked === true)
            out.push({ mark: I18n.tr("Upstream"), gloss: I18n.tr("Kept in step with its upstream project") });
        out.push(c.official
            ? { mark: I18n.tr("Official"), gloss: I18n.tr("Made by the Ryoku team") }
            : { mark: I18n.tr("Community"), gloss: I18n.tr("Made by someone outside the Ryoku team") });
        return out;
    }
    readonly property string glossText: root.entries.map(e => e.gloss).join(". ")

    visible: root.entries.length > 0
    spacing: LithicTokens.space.s1

    Accessible.role: Accessible.StaticText
    Accessible.name: root.entries.map(e => e.mark).join(", ")
    Accessible.description: root.glossText

    Marks {
        traits: root.entries.map(e => e.mark)
    }

    Label {
        width: parent.width
        visible: root.glossed
        text: root.glossText.length > 0 ? root.glossText + "." : ""
        typeRole: "detail"
        inkRole: "fg3"
        wrapMode: Text.Wrap
        elide: Text.ElideNone
    }
}
