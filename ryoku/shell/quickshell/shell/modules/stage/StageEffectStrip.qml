pragma ComponentBehavior: Bound

import QtQuick
import QtQuick.Layouts
import Lithic
import Ryoku.Ui as Rui
import Ryoku.Ui.Singletons
import "kit"

// The mode stays within reach even when the inspector is deep in its settings.
RowLayout {
    id: strip
    required property var scene
    signal selected(string mode)
    signal layersRequested()

    readonly property var cfg: strip.scene.cfg
    readonly property string mode: strip.scene.mode
    readonly property bool depth: strip.mode === "depth"
    readonly property bool wide: strip.width >= 1110
    spacing: LithicTokens.space.s2

    Repeater {
        model: strip.cfg.modes
        StageModeCard {
            id: option
            required property string modelData
            Layout.fillWidth: true
            Layout.preferredWidth: 1
            Layout.minimumWidth: 0
            Layout.fillHeight: true
            mode: option.modelData
            title: strip.scene.modeLabel(mode)
            line: strip.scene.description(mode)
            selected: strip.mode === mode
            enabled: selected || (!strip.scene.wallJob && !strip.scene.downloading)
            status: strip.scene.modeStatus(mode)
            wallUrl: "file://" + strip.scene.wall
            subjectUrl: strip.scene.backend.layerUrlFor(strip.scene.wall, 0)
            backgroundUrl: strip.scene.backend.backgroundUrlFor(strip.scene.wall)
            depthUrl: strip.scene.backend.depthUrlFor(strip.scene.wall)
            onChosen: strip.selected(mode)
        }
    }

    Column {
        id: tune
        visible: strip.wide
        Layout.preferredWidth: Math.min(strip.width * 0.25, 332)
        Layout.leftMargin: LithicTokens.space.s2
        Layout.rightMargin: LithicTokens.space.s2
        spacing: LithicTokens.space.s2

        Label {
            id: title
            width: parent.width
            typeRole: "label"
            text: strip.mode === "off" ? I18n.tr("Plain wallpaper")
                : strip.depth ? I18n.tr("Edge softness · %1%").arg(Math.round(strip.cfg.edge("depth") * 100))
                : strip.mode === "spatial" ? I18n.tr("Camera movement") : I18n.tr("Layer movement")
        }
        Label {
            visible: strip.mode === "off"
            width: parent.width
            typeRole: "detail"
            maximumLineCount: 2
            wrapMode: Text.WordWrap
            text: strip.scene.description("off")
        }
        Rui.Slid {
            visible: strip.depth
            width: parent.width
            from: 0
            to: 1
            value: strip.cfg.edge("depth")
            onModified: value => strip.cfg.setEdge("depth", value)
        }
        Segmented {
            visible: !strip.depth && strip.mode !== "off"
            width: parent.width
            accessibleName: title.text
            readonly property var amounts: ["subtle", "normal", "strong"]
            model: [I18n.tr("Subtle"), I18n.tr("Normal"), I18n.tr("Strong")]
            currentIndex: amounts.indexOf(strip.cfg.motionOf(strip.mode).amount)
            onActivated: index => strip.cfg.setMotion(strip.mode, "amount", amounts[index])
        }
    }

    Plaque {
        small: true
        kind: "line"
        glyph: "stacks"
        text: I18n.tr("Layers")
        onClicked: strip.layersRequested()
    }
}
