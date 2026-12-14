import QtQuick
import Lithic
import Ryoku.Ui.Singletons

// the words the card itself draws, and the badge seal's
Column {
    id: root
    property var project: null
    property var swatches: []
    property Item overlayParent: null
    readonly property var card: root.project.data.card

    component Words: TextField {
        id: field
        property string stored: ""
        signal written(string text)
        width: root.width
        text: field.stored
        Accessible.name: field.label
        onEditingFinished: {
            if (field.text !== field.stored)
                field.written(field.text);
            field.text = Qt.binding(() => field.stored);
        }
    }

    spacing: LithicTokens.space.s3

    Words {
        label: I18n.tr("Line under the name")
        stored: root.card.words.tagline
        maximumLength: 36
        placeholderText: I18n.tr("For the sake of power and beauty.")
        onWritten: text => root.project.setCard({ words: { tagline: text } }, "")
    }
    Words {
        label: I18n.tr("Big word behind the figure")
        stored: root.card.words.epithet
        maximumLength: 12
        placeholderText: "Ryoku"
        onWritten: text => root.project.setCard({ words: { epithet: text } }, "")
    }
    Words {
        label: I18n.tr("Badge title")
        stored: root.card.badge.title
        maximumLength: 12
        onWritten: text => root.project.setCard({ badge: { title: text } }, "")
    }
    Words {
        label: I18n.tr("Badge kanji, up to four")
        stored: root.card.badge.kanji
        placeholderText: "力"
        // four characters, not four UTF-16 units: a kanji outside the BMP is one
        onWritten: text => root.project.setCard({ badge: { kanji: Array.from(text).slice(0, 4).join("") } }, "")
    }
    ColourRow {
        width: parent.width
        title: I18n.tr("Badge colour")
        swatches: root.swatches
        overlayParent: root.overlayParent
        value: root.card.badge.accent
        onPicked: hex => root.project.setCard({ badge: { accent: hex } }, "")
    }
}
