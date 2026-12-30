import QtQuick

// The host of the locked box. Only this file and the card's own files exist in the box. It gives
// the card data and nothing else: no shell objects, no Quickshell import, no file or process
// access. The card runs in this scene and can reach every item here, so nothing here is trusted
// to tell the user what they are looking at: the window title is set outside, by weston's output name.
Window {
    id: root

    readonly property var job: JSON.parse(Qt.application.arguments[Qt.application.arguments.length - 1])
    readonly property bool render: job.mode === "render"
    readonly property real designW: job.card.width
    readonly property real designH: job.card.height
    property real clock: 0
    property int frame: 0

    width: job.width
    height: job.height
    visibility: render ? Window.Windowed : Window.FullScreen // full screen of the box's own window, never of the desktop
    color: "black"

    // The plane pictures of a Studio card, by name, as the items a face wraps in a ShaderEffectSource.
    property var planeItems: ({})
    onPlaneItemsChanged: if (loader.item) give(loader.item)

    // The card's data. Only these values reach a face: see cardboxFaceFields in cardboxdata.go.
    // The machine's own figures are zero, never read from here.
    function give(item) {
        const given = {
            time: clock, loop: job.loop, playing: !render, colors: job.colors, planes: planeItems,
            card: ({
                name: job.card.name, tagline: job.card.tagline, epithet: job.card.epithet, width: designW, height: designH,
                power: 0, threads: 0, ramGb: 0, typeLine: "", tier: ({ name: "" }), foil: Qt.vector2d(0, 0)
            })
        }
        for (const key in given)
            if (key in item) item[key] = given[key]
    }

    function fail(code) {
        console.log("HOSTFAIL", code)
        Qt.exit(3)
    }

    Item {
        id: planeLayer
        opacity: 0
        Repeater {
            model: Object.keys(root.job.planes || ({}))
            delegate: PlaneImage {
                required property string modelData
                name: modelData
                file: "file:///card/" + root.job.planes[modelData]
                time: root.clock
                loop: root.job.loop
            }
            onItemAdded: (index, item) => {
                const all = Object.assign({}, root.planeItems)
                all[item.name] = item
                root.planeItems = all
            }
        }
    }

    Item {
        id: stage
        width: root.width
        height: root.height
        clip: true

        Loader {
            id: loader
            width: root.designW
            height: root.designH
            scale: Math.min(stage.width / root.designW, stage.height / root.designH)
            transformOrigin: Item.TopLeft
            x: (stage.width - root.designW * scale) / 2
            y: (stage.height - root.designH * scale) / 2
            source: "file:///card/" + root.job.entry
            onLoaded: root.give(item)
            onStatusChanged: if (status === Loader.Error) root.fail("load")
        }
    }

    // Play: real time, wrapped over the loop. Render: one fixed step per grabbed frame.
    Timer {
        interval: 16
        repeat: true
        running: !root.render && loader.status === Loader.Ready
        property real last: Date.now()
        onTriggered: {
            const now = Date.now()
            root.clock = (root.clock + (now - last) / 1000) % root.job.loop
            last = now
            root.give(loader.item)
        }
    }

    function shot(name, done) {
        stage.grabToImage(function (result) {
            if (!result.saveToFile("/out/" + name)) root.fail("save")
            else done()
        })
    }

    function next() {
        if (frame >= job.frames) return Qt.quit()
        clock = frame * job.loop / job.frames
        give(loader.item)
        shot("frame-" + String(frame).padStart(3, "0") + ".png", function () { frame++; next() })
    }

    Timer {
        interval: root.job.settle
        running: root.render && loader.status === Loader.Ready
        onTriggered: { root.give(loader.item); root.shot("poster.png", root.next) }
    }
}
