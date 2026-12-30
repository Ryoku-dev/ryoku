import QtQuick
import Lithic
import Ryoku.Ui.Singletons
import "../../Singletons"
import "../editor/Lettering.js" as Lettering

// the words the card itself draws, and the badge seal's
Column {
    id: root
    property var project: null
    property var swatches: []
    property Item overlayParent: null
    readonly property var card: root.project.data.card
    readonly property var sticker: root.card.sticker || ({})

    component Words: TextField {
        id: field
        property string stored: ""
        signal written(string text)
        width: root.width
        text: field.stored
        Accessible.name: field.label
        onEditingFinished: {
            // maximumLength counts UTF-16 units: drop any lone high surrogate it cut off
            const text = field.text.replace(/[\ud800-\udbff](?![\udc00-\udfff])/g, "");
            if (text !== field.stored)
                field.written(text);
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
    Column {
        width: parent.width
        visible: !!root.sticker.enabled
        spacing: LithicTokens.space.s3
        Label {
            width: parent.width
            text: I18n.tr("Team pin")
            typeRole: "label"
        }
        Label {
            width: parent.width
            text: Badge.ownBadge
                ? I18n.tr("Drag your pin on the front. Edit its centre on the Emblem plane.")
                : I18n.tr("Preview a pin while you edit. Only team members with an issued badge can wear it.")
            typeRole: "detail"
            inkRole: "fg2"
            wrapMode: Text.Wrap
            elide: Text.ElideNone
        }
        Plaque {
            visible: !Badge.ownBadge
            small: true
            kind: "line"
            text: root.project.previewPin ? I18n.tr("Hide pin preview") : I18n.tr("Preview pin")
            onClicked: {
                root.project.previewBack = false;
                root.project.previewPin = !root.project.previewPin;
            }
        }
        Segmented {
            id: mount
            width: parent.width
            readonly property var styles: ["seal", "halo", "crest"]
            accessibleName: I18n.tr("Pin style")
            model: [I18n.tr("Seal"), I18n.tr("Halo"), I18n.tr("Crest")]
            Binding on currentIndex { value: Math.max(0, mount.styles.indexOf(root.sticker.pinStyle)) }
            onActivated: index => {
                root.project.previewBack = false;
                root.project.previewPin = true;
                root.project.setCard({ sticker: { pinStyle: mount.styles[index] } }, "");
            }
        }
        SliderRow {
            width: parent.width
            title: I18n.tr("Pin size")
            from: .6
            to: 1.4
            stepSize: .05
            value: root.sticker.pinSize || 1
            shown: Math.round(value * 100) + "%"
            onMoved: (v, key) => root.project.setCard({ sticker: { pinSize: v } }, key)
        }
        Repeater {
            model: ["pinX", "pinY"]
            delegate: SliderRow {
                required property string modelData
                width: root.width
                title: modelData === "pinX" ? I18n.tr("Horizontal position") : I18n.tr("Vertical position")
                from: 0
                to: 1
                stepSize: .01
                value: root.sticker.pinMoved ? root.sticker[modelData] || 0 : modelData === "pinX" ? .95 : .04
                shown: Math.round(value * 100) + "%"
                onMoved: (v, key) => {
                    var patch = root.sticker.pinMoved ? {} : { pinX: .95, pinY: .04 };
                    patch.pinMoved = true;
                    patch[modelData] = v;
                    root.project.setCard({ sticker: patch }, key);
                }
            }
        }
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
        // four code points, never half a flag. The Hub drops U+200D on save, so without it a
        // family is its people instead of one letter too wide to fit
        onWritten: text => {
            const head = Lettering.head(text.replace(/\u200d/g, ""), 4);
            if (text && !head) {
                errorText = I18n.tr("That does not fit in four characters. The old badge stays.");
                return;
            }
            root.project.setCard({ badge: { kanji: head } }, "");
        }
        onTextEdited: errorText = ""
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
