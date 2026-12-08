pragma ComponentBehavior: Bound

import QtQuick
import Lithic
import "look"

// A Markdown table: the header row on a tone of its own, the rows ruled
// apart, each column as wide as its longest cell asks, every cell wrapping
// inside its column.
Shape {
    id: root
    readonly property real s: Lithic.scaleOf(root)
    property var head: []
    property var rows: []
    property var align: []
    property var weights: []
    readonly property real pad: Math.round(10 * root.s)
    readonly property var widths: {
        const n = Math.max(1, root.head.length);
        let total = 0;
        for (let i = 0; i < n; i++) total += Number(root.weights[i] || 4);
        const room = Math.max(0, root.width - 2);
        const out = [];
        let used = 0;
        for (let i = 0; i < n; i++) {
            const w = i === n - 1 ? room - used : Math.floor(room * Number(root.weights[i] || 4) / total);
            out.push(w);
            used += w;
        }
        return out;
    }
    function alignOf(i) {
        const a = root.align[i] || "left";
        return a === "center" ? Text.AlignHCenter : a === "right" ? Text.AlignRight : Text.AlignLeft;
    }

    cutSize: Look.cutRow
    implicitHeight: col.implicitHeight + 2
    height: implicitHeight
    fill: Look.tableFill
    strokeColor: Look.tableStroke
    strokeWidth: 1

    component Cell: Text {
        required property int column
        required property string html
        property bool header: false
        width: root.widths[column] || 0
        leftPadding: root.pad
        rightPadding: root.pad
        topPadding: Math.round(7 * root.s)
        bottomPadding: Math.round(7 * root.s)
        text: html
        textFormat: Text.RichText
        wrapMode: Text.Wrap
        horizontalAlignment: root.alignOf(column)
        color: Lithic.fg
        font.family: Look.sans
        font.pixelSize: Math.round(13 * root.s)
        font.weight: header ? Font.DemiBold : Font.Normal
        renderType: Text.NativeRendering
    }

    Column {
        id: col
        x: 1
        y: 1
        width: root.width - 2
        Shape {
            width: parent.width
            height: headRow.height
            cutSize: root.cutSize
            cutBottomLeft: 0
            cutBottomRight: 0
            fill: Look.tableHead
            Row {
                id: headRow
                Repeater {
                    model: root.head
                    delegate: Cell {
                        required property var modelData
                        required property int index
                        column: index
                        html: String(modelData)
                        header: true
                    }
                }
            }
        }
        Repeater {
            model: root.rows
            delegate: Column {
                id: line
                required property var modelData
                width: col.width
                Rule { width: parent.width }
                Row {
                    Repeater {
                        model: line.modelData
                        delegate: Cell {
                            required property var modelData
                            required property int index
                            column: index
                            html: String(modelData)
                        }
                    }
                }
            }
        }
    }
}
