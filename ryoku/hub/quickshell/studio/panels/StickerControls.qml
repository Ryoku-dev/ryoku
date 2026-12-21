pragma ComponentBehavior: Bound

import QtQuick
import Lithic
import Ryoku.Ui.Singletons

Column {
    id: root
    required property var project
    required property var swatches
    property Item overlayParent: null
    readonly property var sticker: root.project.data.card.sticker || ({})
    spacing: LithicTokens.space.s3

    Segmented {
        visible: !root.project.video
        width: parent.width
        accessibleName: I18n.tr("Card layout")
        model: [I18n.tr("Classic"), I18n.tr("Free canvas")]
        Binding on currentIndex { value: root.sticker.enabled ? 1 : 0 }
        onActivated: index => {
            root.project.previewBack = false;
            var patch = { enabled: index === 1 };
            if (patch.enabled && !root.sticker.finish && !root.sticker.x && !root.sticker.y)
                Object.assign(patch, { finish: "orbit", back: true, x: .5, y: .5 });
            root.project.setCard({ sticker: patch }, "");
        }
    }
    Label {
        width: parent.width
        visible: !root.project.video
        text: root.sticker.enabled
            ? I18n.tr("The code carries your profile and hardware on either side. Drag to place it or use the sliders.")
            : I18n.tr("Free canvas replaces the fixed stats and code rows with a movable system sticker.")
        typeRole: "detail"
        inkRole: "fg2"
        wrapMode: Text.Wrap
        elide: Text.ElideNone
    }
    Column {
        width: parent.width
        visible: !!root.sticker.enabled
        spacing: LithicTokens.space.s3
        Label {
            width: parent.width
            text: I18n.tr("System code")
            typeRole: "label"
        }
        Segmented {
            width: parent.width
            accessibleName: I18n.tr("System code")
            model: [I18n.tr("Back"), I18n.tr("Front")]
            Binding on currentIndex { value: root.sticker.back || root.sticker.hidden ? 0 : 1 }
            onActivated: index => {
                root.project.setCard({ sticker: { back: index === 0, hidden: false } }, "");
                root.project.previewBack = index === 0;
            }
        }
        Plaque {
            small: true
            kind: "line"
            text: root.project.previewBack ? I18n.tr("Show front") : I18n.tr("Show back")
            onClicked: root.project.previewBack = !root.project.previewBack
        }
        Segmented {
            width: parent.width
            accessibleName: I18n.tr("Sticker finish")
            model: [I18n.tr("Foil"), I18n.tr("Prism"), I18n.tr("Orbit"), I18n.tr("Plain")]
            id: finish
            readonly property var finishes: ["foil", "prism", "orbit", "plain"]
            Binding on currentIndex { value: Math.max(0, finish.finishes.indexOf(root.sticker.finish)) }
            onActivated: index => root.project.setCard({ sticker: { finish: finish.finishes[index] } }, "")
        }
        Segmented {
            width: parent.width
            accessibleName: I18n.tr("Sticker size")
            model: [I18n.tr("Compact"), I18n.tr("Large")]
            Binding on currentIndex { value: root.sticker.large ? 1 : 0 }
            onActivated: index => root.project.setCard({ sticker: { large: index === 1 } }, "")
        }
        Segmented {
            width: parent.width
            accessibleName: I18n.tr("Sticker details")
            model: [I18n.tr("Code only"), I18n.tr("With specs")]
            Binding on currentIndex { value: root.sticker.details ? 1 : 0 }
            onActivated: index => root.project.setCard({ sticker: { details: index === 1 } }, "")
        }
        ColourRow {
            width: parent.width
            title: I18n.tr("Sticker trim")
            swatches: root.swatches
            overlayParent: root.overlayParent
            value: root.sticker.color || root.project.data.card.palette.accent
            onPicked: hex => root.project.setCard({ sticker: { color: hex } }, "")
        }
        Repeater {
            model: ["x", "y"]
            delegate: SliderRow {
                required property string modelData
                width: root.width
                title: modelData === "x" ? I18n.tr("Horizontal position") : I18n.tr("Vertical position")
                from: 0
                to: 1
                stepSize: 0.01
                value: root.sticker[modelData] || 0
                shown: Math.round(value * 100) + "%"
                onMoved: (v, key) => root.project.setCard({ sticker: { [modelData]: v } }, key)
            }
        }
    }
}
