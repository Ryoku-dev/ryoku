pragma ComponentBehavior: Bound

import QtQuick
import Lithic
import Ryoku.Ui.Singletons
import "Singletons" as StageCfg
import "kit"

CutRect {
    id: card
    required property var scene
    required property bool expanded
    signal detailsRequested()
    readonly property string monitor: StageCfg.StageSession.monitor
    readonly property bool canPreview: scene.live && (scene.mode === "spatial" || scene.mode === "parallax")
        && !Lithic.reduceMotion && scene.cfg.followMouse(scene.mode) && !StageCfg.StageSession.xray
    onCanPreviewChanged: if (!card.canPreview) sweep.stop()

    NumberAnimation {
        id: sweep
        target: card.scene.backend
        property: "previewPhase"
        from: 0
        to: 1
        duration: Lithic.duration(3200)
        easing.type: Easing.InOutSine
        onStarted: card.scene.backend.previewScreen = card.monitor
        onStopped: card.scene.backend.previewScreen = ""
    }
    Connections {
        target: card.scene.backend
        function onPreviewScreenChanged() {
            if (card.scene.backend.previewScreen !== card.monitor)
                sweep.stop();
        }
    }
    Component.onDestruction: sweep.stop()

    readonly property var action: scene.action
    readonly property bool processing: scene.phase === "working" || scene.phase === "stopping"
    readonly property var downloads: scene.live ? scene.missingModels(true) : scene.missing
    readonly property var planes: Lithic.planes()
    implicitHeight: body.implicitHeight + LithicTokens.space.s3 * 2
    cut: LithicTokens.cut.mid
    fill: planes.card
    strokeWidth: Lithic.style.size.hairline
    strokeColor: planes.cardStroke ?? Lithic.vein

    Column {
        id: body
        x: LithicTokens.space.s3
        y: LithicTokens.space.s3
        width: card.width - 2 * x
        spacing: LithicTokens.space.s2

        Item {
            width: parent.width
            height: Math.max(title.implicitHeight, mark.implicitHeight)
            Label {
                id: title
                anchors.verticalCenter: parent.verticalCenter
                width: parent.width - mark.width - LithicTokens.space.s2
                typeRole: "title"
                elide: Text.ElideRight
                text: card.scene.modeLabel(card.scene.mode)
            }
            StageChip {
                id: mark
                anchors.verticalCenter: parent.verticalCenter
                anchors.right: parent.right
                visible: text !== ""
                text: card.scene.status.text
                tone: card.scene.status.tone
                glyph: card.scene.status.glyph
                solid: card.scene.live
            }
        }
        Label {
            width: parent.width
            typeRole: "detail"
            wrapMode: Text.Wrap
            maximumLineCount: 3
            elide: Text.ElideRight
            text: card.scene.line
        }
        Column {
            visible: card.scene.planReady && !card.processing && !card.scene.downloading && card.downloads.length > 0
            width: parent.width
            spacing: LithicTokens.space.s1
            Repeater {
                model: card.downloads
                Label {
                    required property var modelData
                    width: parent.width
                    typeRole: "caption"
                    inkRole: "fg2"
                    wrapMode: Text.Wrap
                    text: [modelData.label, modelData.size, modelData.licence].filter(Boolean).join(" · ")
                }
            }
        }
        BladeProgress {
            visible: card.processing || card.scene.phase === "downloading"
            width: parent.width
            active: visible
            indeterminate: true
        }
        Label {
            visible: text !== ""
            width: parent.width
            typeRole: "detail"
            wrapMode: Text.Wrap
            text: card.scene.steps.some(step => step.want === card.scene.backend.installErrorModel)
                ? card.scene.backend.installError : ""
        }
        Flow {
            width: parent.width
            spacing: LithicTokens.space.s2
            Plaque {
                visible: card.canPreview
                kind: "tonal"
                glyph: sweep.running ? "stop" : "play_arrow"
                text: sweep.running ? I18n.tr("Stop") : I18n.tr("Test motion")
                onClicked: sweep.running ? sweep.stop() : sweep.start()
            }
            Plaque {
                visible: !!card.action
                kind: card.action?.kind ?? "line"
                glyph: card.action?.glyph ?? ""
                text: card.action?.text ?? ""
                enabled: card.processing || card.scene.phase === "downloading" || !card.scene.modelBusy
                onClicked: card.scene.act(card.action.verb)
            }
            Plaque {
                visible: card.scene.phase === "working"
                kind: "quiet"
                glyph: "stop"
                text: I18n.tr("Force stop")
                onClicked: card.scene.act("force")
            }
            Plaque {
                visible: !card.processing && !card.scene.live && card.scene.rows.length > 0
                kind: "quiet"
                glyph: card.expanded ? "expand_less" : "expand_more"
                text: I18n.tr("Steps")
                onClicked: card.detailsRequested()
            }
        }
    }
}
