import QtQuick
import Lithic
import Ryoku.Ui.Singletons
import "keymap.js" as Keymap
import ".."

// the layouts after the second one: each with its style and a way out, and a button for one more
Column {
    id: more

    // the stored [{ code, variant }], and how a change goes back (RowControl sets both)
    property var value
    property var commit

    property var layouts: []
    // layouts chosen in the rows above, so none is offered twice
    property var taken: []
    property LayoutChooser picker: null
    // readVariants(code, done(found, failed)) and layoutName(code), from the page
    property var readVariants: null
    property var layoutName: code => code
    // layout code -> its styles, read once each
    property var styles: ({})

    readonly property var entries: {
        var out = [];
        for (var i = 0; more.value && i < more.value.length; i++)
            out.push({ code: String(more.value[i].code), variant: String(more.value[i].variant || "") });
        return out;
    }
    onEntriesChanged: more.entries.forEach(e => more.readStyles(e.code))

    function readStyles(code) {
        if (more.styles[code] || !more.readVariants)
            return;
        more.setStyles(code, []);
        more.readVariants(code, found => more.setStyles(code, found));
    }

    function setStyles(code, list) {
        var next = Object.assign({}, more.styles);
        next[code] = list;
        more.styles = next;
    }

    function add(opener) {
        var used = more.taken.concat(more.entries.map(e => e.code));
        more.picker.openWith(I18n.tr("Add a layout"), more.layouts.filter(l => used.indexOf(l.code) < 0), "",
                              code => more.commit(more.entries.concat([{ code: code, variant: "" }])), opener);
    }

    function restyle(index, opener) {
        var e = more.entries[index];
        more.picker.openWith(I18n.tr("Style of %1").arg(more.layoutName(e.code)),
                              [{ code: "", name: I18n.tr("Default") }].concat(more.styles[e.code] || []), e.variant,
                              code => more.commit(more.entries.map((x, i) => i === index ? { code: x.code, variant: code } : x)), opener);
    }

    spacing: LithicTokens.space.s2

    Repeater {
        model: more.entries
        delegate: Item {
            id: entry
            required property var modelData
            required property int index
            readonly property string name: more.layoutName(entry.modelData.code)
            width: more.width
            implicitHeight: buttons.implicitHeight

            Label {
                anchors.verticalCenter: parent.verticalCenter
                width: parent.width - buttons.width - LithicTokens.space.s3
                text: entry.name
                typeRole: "body"
            }
            Row {
                id: buttons
                anchors.right: parent.right
                spacing: LithicTokens.space.s2
                Plaque {
                    id: styleButton
                    visible: (more.styles[entry.modelData.code] || []).length > 0
                    kind: "tonal"
                    small: true
                    text: entry.modelData.variant ? Keymap.nameOf(more.styles[entry.modelData.code], entry.modelData.variant) : I18n.tr("Default")
                    accessibleName: I18n.tr("Style of %1, %2. Choose another").arg(entry.name).arg(styleButton.text)
                    onClicked: more.restyle(entry.index, styleButton)
                }
                Plaque {
                    kind: "quiet"
                    small: true
                    glyph: "close"
                    text: I18n.tr("Remove")
                    accessibleName: I18n.tr("Remove %1").arg(entry.name)
                    onClicked: more.commit(more.entries.filter((x, i) => i !== entry.index))
                }
            }
        }
    }

    Plaque {
        id: addButton
        visible: more.entries.length < Keymap.maxLayouts - 2
        kind: "tonal"
        small: true
        glyph: "add"
        text: I18n.tr("Add a layout")
        onClicked: more.add(addButton)
    }
}
