pragma ComponentBehavior: Bound

import QtQuick
import Lithic
import Ryoku.Ui as Rui
import Ryoku.Ui.Singletons

Column {
    id: picker
    required property var scene
    required property bool spatial
    signal chosen()
    readonly property var backend: scene.backend
    readonly property var cfg: scene.cfg
    readonly property var models: spatial ? backend.spatialModels : backend.models
    readonly property string selected: spatial ? cfg.spatialModel : cfg.cutModel(scene.mode)
    readonly property bool installed: spatial ? scene.spatialInstalled(selected) : backend.cutModelInstalled(selected)
    readonly property bool installing: spatial ? backend.spatialInstalling : backend.installing
    readonly property bool removing: spatial ? backend.spatialRemoving : backend.removing
    readonly property bool editable: !scene.modelBusy && !backend.busy
    spacing: LithicTokens.space.s2

    function useNote(id) {
        switch (id) {
        case "u2netp": return I18n.tr("Quick cuts on low-memory devices");
        case "silueta": return I18n.tr("Simple shapes and clear outlines");
        case "isnet-anime": return I18n.tr("Anime characters and illustrations");
        case "birefnet-general-lite": return I18n.tr("Everyday photos and detailed edges");
        case "birefnet-general": return I18n.tr("Complex subjects and fine detail");
        case "birefnet-portrait": return I18n.tr("Portraits and fine hair");
        case "small": return I18n.tr("Fastest depth map, smallest download");
        case "base": return I18n.tr("More detail, non-commercial use");
        case "large": return I18n.tr("Most memory, non-commercial use");
        default: return "";
        }
    }

    Rui.SettingCard {
        width: parent.width
        title: picker.spatial ? I18n.tr("Depth map model") : I18n.tr("Cut-out model")
        collapsible: false

        Rui.Empty {
            visible: picker.models.length === 0
            width: parent.width
            caption: I18n.tr("Checking available models…")
        }
        Repeater {
            model: picker.models
            SettingRow {
                id: row
                required property var modelData
                required property int index
                readonly property string modelId: String(modelData.id)
                readonly property bool chosen: picker.selected === modelId
                width: parent.width
                first: index === 0
                title: I18n.tr(String(modelData.label || modelId))
                detail: picker.useNote(modelId) + "\n" + [modelData.size, modelData.licence,
                    modelData.installed ? I18n.tr("Installed") : ""].filter(Boolean).join(" · ")
                Accessible.role: Accessible.RadioButton
                Accessible.checked: chosen
                activatable: picker.editable && !chosen
                onActivated: {
                    if (picker.spatial)
                        picker.cfg.setSpatialModel(modelId);
                    else
                        picker.cfg.setCutModel(picker.scene.mode, modelId);
                    picker.chosen();
                }
                Glyph {
                    name: row.chosen ? "radio_button_checked" : "radio_button_unchecked"
                    size: Lithic.style.size.plaqueIcon
                    ink: row.chosen ? Lithic.gold : Lithic.fg3
                }
            }
        }
    }
    Flow {
        width: parent.width
        spacing: LithicTokens.space.s2
        Plaque {
            visible: picker.installing
            kind: "line"
            small: true
            text: I18n.tr("Cancel download")
            onClicked: picker.scene.act("cancelDownload")
        }
        Plaque {
            visible: !picker.installing && !picker.installed
            enabled: picker.editable && picker.models.length > 0
            kind: "line"
            small: true
            glyph: "download"
            text: I18n.tr("Download only")
            onClicked: {
                if (picker.spatial) picker.backend.installSpatialModel(picker.selected);
                else picker.backend.install(picker.selected);
            }
        }
        Plaque {
            visible: !picker.installing && picker.installed
            enabled: picker.editable
            small: true
            kind: "quiet"
            glyph: "delete"
            text: picker.removing ? I18n.tr("Removing…") : I18n.tr("Remove model")
            onClicked: {
                if (picker.spatial) picker.backend.removeSpatialModel(picker.selected);
                else picker.backend.remove(picker.selected);
            }
        }
    }
}
