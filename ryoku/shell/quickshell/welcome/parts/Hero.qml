pragma ComponentBehavior: Bound

import QtQuick
import Lithic
import "art.js" as Art

// a cutout figure standing in its registered box: it develops upward out of the floor,
// follows the pointer a few pixels, and is crossed by the tour's scan while the window is
// focused. The credit its licence asks for sits under the box, inside this item's bounds
Item {
    id: root

    property string figure: "hannya"
    property real depth: 16
    property point pointer: Qt.point(0, 0)
    property real scan: -1
    property bool creditShown: true

    readonly property var art: Art.figure(root.figure)
    readonly property bool _credited: root.creditShown && root.art !== null
    // 0 below the floor, 1 standing; standing unless an arrival is playing
    property real _arrive: 1
    property bool _pending: false

    implicitWidth: 420
    implicitHeight: 560

    function develop() {
        arrival.stop();
        root._pending = false;
        if (Lithic.reduceMotion) {
            root._arrive = 1;
            return;
        }
        root._arrive = 0;
        if (figureImage.status === Image.Ready)
            arrival.start();
        else
            root._pending = true;
    }

    Chase {
        id: chaseX
        target: Lithic.reduceMotion ? 0 : root.pointer.x
    }
    Chase {
        id: chaseY
        target: Lithic.reduceMotion ? 0 : root.pointer.y
    }

    NumberAnimation {
        id: arrival
        target: root
        property: "_arrive"
        from: 0
        to: 1
        duration: Lithic.duration(1100)
        easing.type: Easing.OutCubic
    }

    component Tick: Item {
        id: tick
        property bool atRight: false
        property bool atBottom: false
        width: 10
        height: 10

        Rectangle {
            y: tick.atBottom ? tick.height - 1 : 0
            width: tick.width
            height: 1
            color: Lithic.edge
        }
        Rectangle {
            x: tick.atRight ? tick.width - 1 : 0
            width: 1
            height: tick.height
            color: Lithic.edge
        }
    }

    Item {
        id: frame
        anchors.left: parent.left
        anchors.right: parent.right
        anchors.top: parent.top
        anchors.bottom: credit.visible ? credit.top : parent.bottom
        anchors.bottomMargin: credit.visible ? 6 : 0

        readonly property real hidden: (1 - root._arrive) * frame.height

        // the aperture slides up out of the floor while its content stays put: a clip
        // that rises, moved by transforms only
        Item {
            id: aperture
            width: frame.width
            height: frame.height
            clip: true
            transform: Translate { y: frame.hidden }

            Item {
                width: frame.width
                height: frame.height
                transform: Translate { y: -frame.hidden }

                Image {
                    id: figureImage
                    // the figure stands a little above the floor so the parallax never crops it
                    y: root.depth
                    width: frame.width
                    height: Math.max(0, frame.height - root.depth * 3)
                    source: root.art ? Qt.resolvedUrl("../art/" + root.art.file) : ""
                    asynchronous: true
                    mipmap: true
                    smooth: true
                    fillMode: Image.PreserveAspectFit
                    horizontalAlignment: Image.AlignHCenter
                    verticalAlignment: Image.AlignBottom
                    sourceSize.height: Math.min(1200, Math.max(256, Math.round(frame.height * 2)))
                    opacity: Math.min(1, root._arrive * 1.6)
                    transform: Translate {
                        x: Lithic.reduceMotion ? 0 : chaseX.value * root.depth
                        y: (Lithic.reduceMotion ? 0 : chaseY.value * root.depth) + (1 - root._arrive) * 18
                    }

                    onStatusChanged: {
                        if (figureImage.status === Image.Ready && root._pending) {
                            root._pending = false;
                            arrival.start();
                        }
                    }
                }

                // the scan: a band of light trailing a hairline down the box
                Item {
                    visible: root.scan >= 0 && !Lithic.reduceMotion
                    y: root.scan * frame.height
                    width: frame.width
                    height: 1

                    Rectangle {
                        y: -24
                        width: parent.width
                        height: 24
                        color: Lithic.alpha(Lithic.fg, 0.05)
                    }
                    Rectangle {
                        width: parent.width
                        height: 1
                        color: Lithic.sel
                    }
                }
            }
        }

        // the edge the figure develops behind
        Rectangle {
            visible: arrival.running
            y: Math.min(frame.height - 1, frame.hidden)
            width: frame.width
            height: 1
            color: Lithic.sel
        }

        Tick { x: 0; y: 0 }
        Tick { x: frame.width - width; y: 0; atRight: true }
        Tick { x: 0; y: frame.height - height; atBottom: true }
        Tick { x: frame.width - width; y: frame.height - height; atRight: true; atBottom: true }
    }

    // the licence's credit, data from art.js rather than a phrase to translate
    Label {
        id: credit
        visible: root._credited
        anchors.left: parent.left
        anchors.right: parent.right
        anchors.bottom: parent.bottom
        text: root.art ? root.art.credit : ""
        typeRole: "monoSm"
        ink: Lithic.fg3
        font.pixelSize: 9
        lineHeight: 12
        // two lines always held below the box, so the figure never sits on the credit;
        // an ellipsis only if a third line would be needed
        height: 24
        wrapMode: Text.Wrap
        maximumLineCount: 2
        verticalAlignment: Text.AlignTop
        elide: Text.ElideRight
    }
}
