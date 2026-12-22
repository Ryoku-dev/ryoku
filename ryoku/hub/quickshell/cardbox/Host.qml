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
    visible: true
    color: "black"

    function give(item) {
        const given = {
            time: clock, loop: job.loop, playing: !render, colors: job.colors,
            card: ({ name: job.card.name, width: designW, height: designH })
        }
        for (const key in given)
            if (key in item) item[key] = given[key]
    }

    function fail(code) {
        console.log("HOSTFAIL", code)
        Qt.exit(3)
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
        onTriggered: root.shot("poster.png", root.next)
    }
}
