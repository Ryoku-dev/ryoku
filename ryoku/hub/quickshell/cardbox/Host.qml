import QtQuick

// The trusted host of the locked box. Only this file and the card's own files exist in the box.
// It gives the card data and nothing else: no shell objects, no Quickshell import, no file or
// process access. The job is one JSON argument written by ryoku-hub, never by the card.
Window {
    id: root

    readonly property var job: JSON.parse(Qt.application.arguments[Qt.application.arguments.length - 1])
    readonly property bool render: job.mode === "render"
    readonly property real designW: job.card.width
    readonly property real designH: job.card.height
    readonly property int bar: render ? 0 : 28
    property real clock: 0
    property int frame: 0
    property bool failed: false

    width: job.width
    height: job.height
    visible: true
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
        visible: false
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
        y: root.bar
        width: root.width
        height: root.height - root.bar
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

    Rectangle {
        visible: !root.render
        width: root.width
        height: root.bar
        color: "#b3261e"
        Text {
            anchors.centerIn: parent
            textFormat: Text.PlainText
            color: "white"
            font.pixelSize: 14
            font.bold: true
            text: "Untrusted card: " + root.job.card.name
            elide: Text.ElideRight
            width: parent.width - 16
            horizontalAlignment: Text.AlignHCenter
        }
    }
    Rectangle {
        visible: !root.render
        anchors.fill: parent
        color: "transparent"
        border.color: "#b3261e"
        border.width: 3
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
