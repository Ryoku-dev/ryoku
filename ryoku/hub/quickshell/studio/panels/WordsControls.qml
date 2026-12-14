pragma ComponentBehavior: Bound

import QtQuick
import Lithic
import Ryoku.Ui.Singletons
import "../../components"
import "../../components/app-rules"
import "../editor/Studio.js" as Studio

// a text layer's words and how they are set: the card's three letterings, or any font on this
// computer. A baked card carries the words as a picture, so the font need not be on the other end
Column {
    id: root
    property var edit: null
    property Item overlayParent: null
    readonly property var roles: ["display", "text", "mono"]
    readonly property var roleNames: [I18n.tr("Display"), I18n.tr("Text"), I18n.tr("Mono")]
    readonly property var family: root.edit.common(l => l.family || "")
    readonly property var role: root.edit.common(l => l.font)
    readonly property var weights: [{ w: 300, label: I18n.tr("Light") }, { w: 400, label: I18n.tr("Regular") }, { w: 700, label: I18n.tr("Bold") }, { w: 900, label: I18n.tr("Black") }]

    spacing: LithicTokens.space.s3

    TextField {
        id: words
        width: parent.width
        visible: root.edit.one
        readonly property string stored: root.edit.one ? root.edit.first.text || "" : ""
        // a second line is typed on the card itself, with a double-click
        readonly property bool lines: stored.indexOf("\n") >= 0
        enabled: !lines
        text: lines ? stored.replace(/\n/g, " / ") : stored
        maximumLength: Studio.LIMITS.text
        placeholderText: I18n.tr("Your words")
        Accessible.name: I18n.tr("Words")
        onTextEdited: if (text.trim() !== "") root.edit.set({ text: text }, "words-field")
        onEditingFinished: text = Qt.binding(() => words.lines ? words.stored.replace(/\n/g, " / ") : words.stored)
    }
    Label {
        visible: words.visible
        width: parent.width
        text: I18n.tr("Double-click the words on the card to edit them there, with more lines")
        typeRole: "caption"
        inkRole: "fg3"
        wrapMode: Text.Wrap
        elide: Text.ElideNone
    }
    Plaque {
        id: fontPlaque
        width: parent.width
        kind: "line"
        glyph: "text_fields"
        text: root.family === undefined || root.role === undefined ? I18n.tr("Mixed") : root.family || root.roleNames[root.roles.indexOf(root.role)] || I18n.tr("Display")
        accessibleName: I18n.tr("Font: %1").replace("%1", fontPlaque.text)
        onClicked: fonts.toggle()
        ChooserPopover {
            id: fonts
            parent: root.overlayParent
            anchorItem: fontPlaque
            opener: fontPlaque
            entries: root.roles.map((r, i) => ({ label: root.roleNames[i], id: I18n.tr("the card's"), role: r }))
                .concat(Qt.fontFamilies().filter(f => /^[\p{L}\p{N} ._+&'()-]{1,64}$/u.test(f)).map(f => ({ label: f, id: "" })))
            onChosen: entry => root.edit.set(entry.role ? { font: entry.role, family: "" } : { family: entry.label })
        }
    }
    Segmented {
        id: weight
        width: parent.width
        // words nobody weighted wear their role's own weight, which may stand between two of these
        readonly property var now: root.edit.common(l => l.weight || Lithic.type[l.font === "display" ? "name" : l.font === "mono" ? "mono" : "body"].weight)
        model: root.weights.map(w => w.label)
        accessibleName: I18n.tr("Weight")
        Binding on currentIndex {
            value: weight.now ? root.weights.reduce((best, w, i, all) => Math.abs(w.w - weight.now) < Math.abs(all[best].w - weight.now) ? i : best, 0) : -1
        }
        onActivated: index => root.edit.set({ weight: root.weights[index].w })
    }
    Row {
        spacing: LithicTokens.space.s1
        Repeater {
            model: [
                { align: "left", glyph: "format_align_left", label: I18n.tr("Set left") },
                { align: "center", glyph: "format_align_center", label: I18n.tr("Set centred") },
                { align: "right", glyph: "format_align_right", label: I18n.tr("Set right") }
            ]
            delegate: IconButton {
                required property var modelData
                kind: root.edit.common(l => l.align || "center") === modelData.align ? "on" : "quiet"
                glyph: modelData.glyph
                accessibleName: modelData.label
                onClicked: root.edit.set({ align: modelData.align === "center" ? "" : modelData.align })
            }
        }
        IconButton {
            readonly property bool on: root.edit.common(l => l.italic === true) === true
            kind: on ? "on" : "quiet"
            glyph: "format_italic"
            accessibleName: I18n.tr("Italic")
            onClicked: root.edit.set({ italic: !on })
        }
    }
    SliderRow {
        width: parent.width
        title: I18n.tr("Space between letters")
        from: Studio.LIMITS.spacingMin
        to: Studio.LIMITS.spacingMax
        value: root.edit.first && root.edit.first.spacing || 0
        shown: Math.round(value * 100) + "%"
        onMoved: (v, key) => root.edit.set({ spacing: v }, key)
    }
}
