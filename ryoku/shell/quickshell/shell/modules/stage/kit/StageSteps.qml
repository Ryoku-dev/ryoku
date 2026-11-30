pragma ComponentBehavior: Bound

import QtQuick
import Lithic

// The readiness line, top to bottom: each step done, running, waiting, out of
// date, or waiting on a download. The rail between two steps fills as the
// first one finishes.
Column {
    id: steps

    property var model: []
    property real progress: 0

    spacing: 0

    component Node: CutRect {
        id: node
        property string state2: "todo"
        width: 24
        height: 24
        cut: LithicTokens.cut.token + 1
        fill: node.state2 === "done" ? Lithic.jade
            : node.state2 === "run" ? Lithic.gold
            : node.state2 === "need" ? Lithic.alpha(Lithic.amber, 0.18)
            : node.state2 === "stale" ? Lithic.alpha(Lithic.amber, 0.18)
            : "transparent"
        strokeWidth: node.state2 === "todo" || node.state2 === "need" || node.state2 === "stale" ? 1.5 : 0
        strokeColor: node.state2 === "todo" ? Lithic.edge : Lithic.amber
        ChiselColorBehavior on fill { duration: LithicTokens.motion.select }

        Glyph {
            id: nodeGlyph
            anchors.centerIn: parent
            size: 15
            name: node.state2 === "done" ? "check" : node.state2 === "run" ? "progress_activity"
                : node.state2 === "need" ? "download" : node.state2 === "stale" ? "update" : ""
            ink: node.state2 === "need" || node.state2 === "stale" ? Lithic.amber : Lithic.inkOn(node.fill)
            RotationAnimator on rotation {
                from: 0
                to: 360
                duration: LithicTokens.motion.working
                loops: Animation.Infinite
                running: node.state2 === "run" && node.visible && !Lithic.reduceMotion
            }
        }
    }

    Repeater {
        model: steps.model

        Item {
            id: row
            required property var modelData
            required property int index
            readonly property string state2: String(row.modelData.state || "todo")
            readonly property bool last: row.index === steps.model.length - 1

            width: steps.width
            height: Math.max(46, text.implicitHeight + LithicTokens.space.s3)

            Rectangle {
                visible: !row.last
                x: 11
                y: 28
                width: 2
                height: row.height - 30
                color: Lithic.vein
                Rectangle {
                    width: parent.width
                    height: row.state2 === "done" ? parent.height : 0
                    color: Lithic.alpha(Lithic.jade, 0.8)
                    ChiselNumberBehavior on height { duration: LithicTokens.motion.select }
                }
            }
            Node {
                state2: row.state2
            }
            Column {
                id: text
                x: 38
                width: row.width - 38
                spacing: 2
                Item {
                    width: parent.width
                    height: title.implicitHeight
                    Label {
                        id: title
                        width: parent.width - meta.implicitWidth - LithicTokens.space.s2
                        typeRole: "row"
                        font.weight: Font.DemiBold
                        inkRole: row.state2 === "todo" ? "fg2" : "fg"
                        elide: Text.ElideRight
                        text: String(row.modelData.title || "")
                    }
                    Label {
                        id: meta
                        anchors.right: parent.right
                        anchors.baseline: title.baseline
                        typeRole: "monoSm"
                        inkRole: "fg3"
                        text: String(row.modelData.meta || "")
                    }
                }
                Label {
                    visible: text !== ""
                    width: parent.width
                    typeRole: "detail"
                    wrapMode: Text.WordWrap
                    text: String(row.modelData.detail || "")
                }
                BladeProgress {
                    visible: row.state2 === "run"
                    width: parent.width
                    active: visible
                    indeterminate: row.modelData.indeterminate === true
                    value: steps.progress
                }
            }
        }
    }
}
