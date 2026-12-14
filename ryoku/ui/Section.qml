import QtQuick
import Lithic as L
import Ryoku.Ui.Singletons

// A named group of cards. The section owns packing: cells declare a span and
// Flow places them, so nothing here knows where a cell goes.
Column {
    id: sect

    property string title: ""
    property int gutter: Tokens.s2
    default property alias cells: flow.data

    readonly property real colWidth: (width - (Spans.cols - 1) * gutter) / Spans.cols
    // a span is a request, not a sentence: below ~300px a cell truncates its
    // own label, so narrow sheets re-wrap at a usable minimum instead.
    function span(n) { return Math.min(width, Math.max(n * colWidth + (n - 1) * gutter, 290)) }

    spacing: Tokens.s3

    L.Label {
        width: parent.width
        text: Tokens.sentence(sect.title)
        typeRole: L.Lithic.styleOf(sect).look.layer ? "title" : "section"
    }
    Flow {
        id: flow
        width: parent.width
        spacing: sect.gutter
    }
}
