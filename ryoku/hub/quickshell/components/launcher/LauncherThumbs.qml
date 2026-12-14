import QtQuick
import Lithic

// a still of each launcher's own preview for its tile: the previews that come with a launcher
// are drawn once out of sight, grabbed as pictures and let go. A change of style or colours
// draws them again
Item {
    id: root

    // the launcher list, whose tiles show what this makes
    required property var shelf
    required property var settings

    readonly property var wanted: root.shelf.cards.filter(c => !c.art && String(c.previewUrl || "") !== "")
    // what a still shows: a change here makes them out of date
    readonly property string look: [root.wanted.map(c => c.id + c.previewUrl).join(), Lithic.design, Lithic.fg, Lithic.slab, Lithic.sel].join("|")

    // the grabbed pictures live as long as their results are held
    property var results: ({})

    // out of sight but still drawn, which a grab needs
    height: 0
    clip: true
    onLookChanged: redraw.restart()
    Component.onCompleted: redraw.restart()

    Timer {
        id: redraw
        interval: 60
        onTriggered: {
            stages.model = [];
            stages.model = root.wanted;
            settle.restart();
        }
    }
    // previews open with a short move and load their pictures as they go
    Timer {
        id: settle
        interval: 900
        onTriggered: {
            var left = 0, out = {};
            var done = () => {
                if (--left > 0)
                    return;
                var urls = {};
                Object.keys(out).forEach(id => urls[id] = String(out[id].url));
                root.shelf.thumbs = urls;
                root.results = out;
                stages.model = [];
            };
            var ready = [];
            for (var i = 0; i < stages.count; i++)
                if (stages.itemAt(i) && stages.itemAt(i).ready)
                    ready.push(stages.itemAt(i));
            left = ready.length;
            ready.forEach(stage => {
                var id = stage.modelData.id;
                var asked = stage.grabToImage(result => {
                    out[id] = result;
                    done();
                }, Qt.size(stage.width * 2, stage.height * 2));
                if (!asked)
                    done();
            });
        }
    }

    Repeater {
        id: stages
        delegate: Rectangle {
            id: stage
            required property var modelData
            readonly property bool ready: preview.status === Loader.Ready
            width: Lithic.style.size.catalogueTileWidthMax
            height: Math.round(width / Lithic.style.size.designPreviewRatio)
            color: Lithic.field
            clip: true

            Loader {
                id: preview
                anchors.centerIn: parent
                asynchronous: true
                source: stage.modelData.previewUrl
                width: item ? item.implicitWidth : 0
                height: item ? item.implicitHeight : 0
                scale: item && item.implicitWidth > 0 && item.implicitHeight > 0
                    ? Math.min(stage.width / item.implicitWidth, stage.height / item.implicitHeight) * 0.94 : 1
                onLoaded: if ("settings" in item) item.settings = Qt.binding(() => root.settings)
            }
        }
    }
}
