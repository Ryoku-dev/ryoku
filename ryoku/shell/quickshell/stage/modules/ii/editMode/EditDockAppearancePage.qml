import QtQuick
import QtQuick.Layouts
import Quickshell
import stage.modules.common
import stage.modules.common.widgets
import stage.services
import shell.services as ShellServices

StyledFlickable {
    id: root

    contentHeight: column.implicitHeight
    clip: true

    // Optional designs provide their own deeper pages.
    signal pageRequested(string page)

    readonly property string design: ShellServices.Dock.design
    readonly property bool sharedPlacement: root.design !== "none" && optionsLoader.item?.ownsPlacement !== true
    function cfg(key, fallback) { return ShellServices.Dock.cfg(key, fallback) }
    function setCfg(key, value) { ShellServices.Dock.setCfg(key, value) }
    function designCfg(key, fallback) { return ShellServices.Dock.designCfg(root.design, key, fallback) }
    function setDesignCfg(key, value) { ShellServices.Dock.setDesignCfg(root.design, key, value) }
    function stepped(key, fallback, delta, min, max) {
        const next = Math.round((Number(root.designCfg(key, fallback)) + delta) * 100) / 100;
        root.setDesignCfg(key, Math.max(min, Math.min(max, next)));
    }

    readonly property var contribution: ShellServices.Shells.contributions("dock")
        .find(choice => choice.id === root.design) ?? null

    ColumnLayout {
        id: column
        width: root.width
        spacing: 4

        EditPanelRow {
            visible: root.design === "none"
            Layout.fillWidth: true
            symbol: "palette"
            title: Translation.tr("Choose a dock design")
            subtitle: Translation.tr("Select a design to show the dock.")
            onActivated: root.pageRequested("appearance")
        }

        EditOptionChips {
            visible: root.sharedPlacement
            Layout.fillWidth: true
            label: Translation.tr("Screen edge")
            compact: false
            currentValue: root.cfg("edge", "auto")
            options: [
                { displayName: Translation.tr("Auto"), icon: "auto_awesome", value: "auto" },
                { displayName: Translation.tr("Bottom"), icon: "border_bottom", value: "bottom" },
                { displayName: Translation.tr("Top"), icon: "border_top", value: "top" },
                { displayName: Translation.tr("Left"), icon: "border_left", value: "left" },
                { displayName: Translation.tr("Right"), icon: "border_right", value: "right" }
            ]
            onSelected: value => root.setCfg("edge", value)
        }

        EditPanelRow {
            visible: root.sharedPlacement
            Layout.fillWidth: true
            first: true
            last: false
            symbol: "aspect_ratio"
            title: Translation.tr("Icon size")
            trailingKind: "stepper"
            valueText: Math.round(Number(root.cfg("size", 44))) + " px"
            stepDownEnabled: Number(root.cfg("size", 44)) > 28
            stepUpEnabled: Number(root.cfg("size", 44)) < 72
            onStepDown: root.setCfg("size", Math.max(28, Number(root.cfg("size", 44)) - 2))
            onStepUp: root.setCfg("size", Math.min(72, Number(root.cfg("size", 44)) + 2))
        }

        EditPanelRow {
            visible: root.sharedPlacement
            Layout.fillWidth: true
            first: false
            last: false
            symbol: "vertical_align_center"
            title: Translation.tr("Edge gap")
            subtitle: Translation.tr("Extra space from the screen edge")
            trailingKind: "stepper"
            valueText: Math.round(Number(root.cfg("edgeGap", 0))) + " px"
            stepDownEnabled: Number(root.cfg("edgeGap", 0)) > -24
            stepUpEnabled: Number(root.cfg("edgeGap", 0)) < 64
            onStepDown: root.setCfg("edgeGap", Math.max(-24, Number(root.cfg("edgeGap", 0)) - 1))
            onStepUp: root.setCfg("edgeGap", Math.min(64, Number(root.cfg("edgeGap", 0)) + 1))
        }

        EditPanelSectionLabel {
            visible: root.sharedPlacement
            text: Translation.tr("Behaviour")
        }

        EditPanelRow {
            visible: root.sharedPlacement
            Layout.fillWidth: true
            first: true
            last: false
            symbol: "visibility_off"
            title: Translation.tr("Automatically hide")
            trailingKind: "switch"
            switchChecked: root.cfg("autohide", false)
            onActivated: root.setCfg("autohide", !root.cfg("autohide", false))
        }

        EditPanelRow {
            visible: root.design === "ryoku"
            Layout.fillWidth: true
            first: false
            last: false
            symbol: "desktop_windows"
            title: Translation.tr("Show on empty workspaces")
            trailingKind: "switch"
            switchChecked: root.cfg("revealOnEmpty", true)
            onActivated: root.setCfg("revealOnEmpty", !root.cfg("revealOnEmpty", true))
        }

        EditPanelRow {
            visible: root.sharedPlacement
            Layout.fillWidth: true
            first: false
            last: true
            symbol: "zoom_out_map"
            title: Translation.tr("Magnify on hover")
            trailingKind: "switch"
            switchChecked: root.cfg("magnify", true)
            onActivated: root.setCfg("magnify", !root.cfg("magnify", true))
        }

        EditPanelSectionLabel {
            visible: root.design === "ryoku"
            text: Translation.tr("Ryoku design")
        }

        EditOptionChips {
            visible: root.design === "ryoku"
            Layout.fillWidth: true
            label: Translation.tr("Shape")
            currentValue: root.cfg("style", "islands")
            options: ShellServices.Dock.styleOptions.map(option => ({
                displayName: option.label, value: option.key, icon: option.key === "rail" ? "view_week" : "dock"
            }))
            onSelected: value => root.setCfg("style", value)
        }

        Repeater {
            model: root.design === "ryoku" ? [
                { key: "frost", title: Translation.tr("Frosted surface"), symbol: "blur_on", fallback: true },
                { key: "shadow", title: Translation.tr("Depth shadow"), symbol: "layers", fallback: true },
                { key: "labels", title: Translation.tr("Hover labels"), symbol: "label", fallback: true },
                { key: "media", title: Translation.tr("Now playing card"), symbol: "music_note", fallback: false },
                { key: "windowPreviews", title: Translation.tr("Window previews"), symbol: "preview", fallback: true }
            ] : []
            delegate: EditPanelRow {
                required property var modelData
                required property int index
                Layout.fillWidth: true
                first: index === 0
                last: index === 4
                symbol: modelData.symbol
                title: modelData.title
                trailingKind: "switch"
                switchChecked: root.cfg(modelData.key, modelData.fallback)
                onActivated: root.setCfg(modelData.key, !root.cfg(modelData.key, modelData.fallback))
            }
        }

        EditPanelSectionLabel {
            visible: root.design === "shima"
            text: Translation.tr("Shima design")
        }

        EditOptionChips {
            visible: root.design === "shima"
            Layout.fillWidth: true
            label: Translation.tr("Shape")
            currentValue: root.designCfg("shape", "auto")
            options: [
                { displayName: Translation.tr("Auto"), icon: "auto_awesome", value: "auto" },
                { displayName: Translation.tr("Round"), icon: "circle", value: "round" },
                { displayName: Translation.tr("Squircle"), icon: "rounded_corner", value: "squircle" },
                { displayName: Translation.tr("Square"), icon: "square", value: "square" }
            ]
            onSelected: value => root.setDesignCfg("shape", value)
        }

        EditOptionChips {
            visible: root.design === "shima"
            Layout.fillWidth: true
            label: Translation.tr("Material")
            currentValue: root.designCfg("material", "inherit")
            options: [
                { displayName: Translation.tr("Shima"), icon: "auto_awesome", value: "inherit" },
                { displayName: Translation.tr("Solid"), icon: "square", value: "solid" },
                { displayName: Translation.tr("Glass"), icon: "blur_on", value: "glass" }
            ]
            onSelected: value => root.setDesignCfg("material", value)
        }

        Repeater {
            model: root.design === "shima" ? [
                { key: "notch", title: Translation.tr("Melt into the screen edge"), symbol: "line_curve", fallback: true },
                { key: "launcher", title: Translation.tr("Applications button"), symbol: "apps", fallback: true },
                { key: "reserveSpace", title: Translation.tr("Reserve room for windows"), symbol: "crop_free", fallback: true },
                { key: "revealOnEmpty", title: Translation.tr("Show on empty workspaces"), symbol: "desktop_windows", fallback: true },
                { key: "badges", title: Translation.tr("Notification badges"), symbol: "notifications", fallback: true }
            ] : []
            delegate: EditPanelRow {
                required property var modelData
                required property int index
                Layout.fillWidth: true
                first: index === 0
                last: index === 4
                symbol: modelData.symbol
                title: modelData.title
                trailingKind: "switch"
                switchChecked: root.designCfg(modelData.key, modelData.fallback)
                onActivated: root.setDesignCfg(modelData.key, !root.designCfg(modelData.key, modelData.fallback))
            }
        }

        EditPanelRow {
            visible: root.design === "shima" && root.cfg("magnify", true)
            Layout.fillWidth: true
            first: false
            last: true
            symbol: "zoom_in"
            title: Translation.tr("Magnification")
            trailingKind: "stepper"
            valueText: Math.round(Number(root.designCfg("magnifySize", 150))) + " %"
            stepDownEnabled: Number(root.designCfg("magnifySize", 150)) > 110
            stepUpEnabled: Number(root.designCfg("magnifySize", 150)) < 200
            onStepDown: root.setDesignCfg("magnifySize", Math.max(110, Number(root.designCfg("magnifySize", 150)) - 5))
            onStepUp: root.setDesignCfg("magnifySize", Math.min(200, Number(root.designCfg("magnifySize", 150)) + 5))
        }

        Loader {
            id: optionsLoader
            Layout.fillWidth: true
            source: root.contribution?.optionsUrl ?? ""
        }
        Connections {
            target: optionsLoader.item
            ignoreUnknownSignals: true
            function onPageRequested(page) { root.pageRequested("design:" + page); }
        }
    }
}
