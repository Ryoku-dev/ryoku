pragma ComponentBehavior: Bound

import QtQuick
import Lithic
import Ryoku.Ui as Rui
import Ryoku.Ui.Singletons

Column {
    id: root
    required property var scene
    signal modelChosen()
    readonly property var cfg: scene.cfg
    readonly property bool parallax: scene.mode === "parallax"
    readonly property bool editable: !scene.modelBusy && !scene.backend.busy
    readonly property bool dual: root.parallax && root.cfg.depthBackdrop
    property bool editingMap: false
    spacing: LithicTokens.space.s3

    Rui.SettingCard {
        visible: root.scene.cutMode
        width: parent.width
        title: I18n.tr("Generation settings")
        collapsible: false

        Rui.SettingRow {
            visible: root.parallax
            enabled: root.editable
            width: parent.width
            label: I18n.tr("3D backdrop")
            desc: I18n.tr("Add a depth map behind the moving subject. Turn off for a lighter effect.")
            Rui.Sw {
                on: root.cfg.depthBackdrop
                onToggled: value => root.cfg.setDepthBackdrop(value)
            }
        }
        Rui.SettingRow {
            enabled: root.editable
            width: parent.width
            divider: root.parallax
            label: I18n.tr("Refine edges")
            desc: I18n.tr("Take more time to cut around fine hair and edges.")
            Rui.Sw {
                on: root.cfg.cutMatting(root.scene.mode)
                onToggled: value => root.cfg.setCutMatting(root.scene.mode, value)
            }
        }
    }
    Segmented {
        visible: root.dual
        width: parent.width
        accessibleName: I18n.tr("Select model type")
        model: [I18n.tr("Subject"), I18n.tr("Backdrop")]
        currentIndex: root.editingMap ? 1 : 0
        onActivated: index => root.editingMap = index === 1
    }
    StageModelPicker {
        width: parent.width
        scene: root.scene
        onChosen: root.modelChosen()
        spatial: root.scene.mode === "spatial" || root.dual && root.editingMap
    }
}
